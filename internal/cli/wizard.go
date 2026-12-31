package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/kballard/go-shellquote"
	"github.com/spf13/cobra"
)

type wizard struct {
	*App
	dryRun bool
	shell  bool
}

var createKinds = []string{
	"deployment", "service", "configmap", "secret", "job", "cronjob",
	"namespace", "serviceaccount", "quota",
}

var createSubtypes = map[string][]string{
	"service": {"clusterip", "nodeport", "loadbalancer"},
	"secret":  {"generic", "docker-registry", "tls"},
}

var exposeKinds = []string{
	"deployment", "pod", "replicaset", "replicationcontroller", "service",
}

func completeCreate(_ *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	switch len(args) {
	case 0:
		kind, _, slash := strings.Cut(prefix, "/")
		if !slash {
			return completeValues(createKinds, prefix)
		}
		// In the kind/subtype form, the shell replaces the whole word.
		var choices []string
		for _, subtype := range createSubtypes[strings.ToLower(kind)] {
			choices = append(choices, kind+"/"+subtype)
		}
		return completeValues(choices, prefix)
	case 1:
		return completeValues(createSubtypes[strings.ToLower(args[0])], prefix)
	default:
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
}

// NewWizard builds the guided creation, pod and service workflows.
func NewWizard(a *App) *cobra.Command {
	w := &wizard{App: a}
	root := &cobra.Command{
		Use:   "wizard",
		Short: "Build a kubectl command interactively and review it before creating resources",
	}
	root.PersistentFlags().BoolVar(&w.dryRun, "dry-run", false, "Print YAML instead of creating resources")
	create := &cobra.Command{
		Use:   "create [kind [subtype]]",
		Short: "Create a resource from guided prompts",
		Long: "Choose a kind or specify one of " + strings.Join(createKinds, ", ") + ".\n" +
			"For services, choose one of " + strings.Join(createSubtypes["service"], ", ") + ".\n" +
			"For secrets, choose one of " + strings.Join(createSubtypes["secret"], ", ") + ".",
		Example:           "  kubectl wizard create deployment --dry-run\n  kubectl wizard create service clusterip -n demo",
		Args:              cobra.MaximumNArgs(2),
		ValidArgsFunction: completeCreate,
		RunE:              w.create,
	}
	run := &cobra.Command{
		Use:   "run",
		Short: "Configure and run a pod",
		Args:  cobra.NoArgs,
		RunE:  w.run,
	}
	run.Flags().BoolVar(&w.shell, "shell", false, "Wait for the new pod, then open /bin/sh")
	run.Flags().BoolP("stdin", "i", false, "Use with -t to open a shell after creation")
	run.Flags().BoolP("tty", "t", false, "Use with -i to open a shell after creation")
	run.MarkFlagsRequiredTogether("stdin", "tty")
	expose := &cobra.Command{
		Use:       "expose [kind]",
		Short:     "Select an existing workload or service and expose it as a service",
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: exposeKinds,
		RunE:      w.expose,
	}
	root.AddCommand(create, run, expose)
	a.Bind(root, false)
	return root
}

// A form stops asking questions after the first failure. Each workflow checks
// the error before previewing or executing any generated command.
type wizardForm struct {
	*App
	err error
}

func (f *wizardForm) ask(label, fallback string) string {
	if f.err != nil {
		return ""
	}
	var answer string
	answer, f.err = f.UI.Ask(label, fallback)
	return answer
}

func (f *wizardForm) required(label string) string {
	value := strings.TrimSpace(f.ask(label, ""))
	if f.err == nil && value == "" {
		f.err = fmt.Errorf("%s is required", label)
	}
	return value
}

func (f *wizardForm) name() string {
	name := f.required("Name")
	if strings.HasPrefix(name, "-") {
		f.err = errors.New("name cannot start with '-'")
	}
	return name
}

func (f *wizardForm) secret(label string) string {
	if f.err != nil {
		return ""
	}
	var value string
	value, f.err = f.UI.Secret(label)
	return value
}

func (f *wizardForm) choose(label string, options []string) string {
	if f.err != nil {
		return ""
	}
	var choice string
	choice, f.err = f.UI.Choose(label, options)
	return choice
}

func (f *wizardForm) kind(value, label string, allowed []string) string {
	if value == "" {
		return f.choose(label, allowed)
	}
	kind := strings.ToLower(value)
	if !slices.Contains(allowed, kind) {
		f.err = fmt.Errorf("unknown %s %q (choose from %s)", label, value, strings.Join(allowed, ", "))
	}
	return kind
}

func (f *wizardForm) image(ctx context.Context) string {
	if f.err != nil {
		return ""
	}
	// Local Docker images are optional suggestions. A stopped engine should
	// never prevent a user from typing a registry reference.
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "image", "ls", "--format", "{{.Repository}}:{{.Tag}}")
	cmd.WaitDelay = 250 * time.Millisecond
	if data, err := cmd.Output(); err == nil {
		images := strings.Fields(string(data))
		images = slices.DeleteFunc(images, func(s string) bool { return strings.Contains(s, "<none>") })
		if len(images) > 0 {
			slices.Sort(images)
			const custom = "Enter an image name"
			image := f.choose("Image", append([]string{custom}, slices.Compact(images)...))
			if image != custom {
				return image
			}
		}
	}
	return f.required("Image")
}

func (f *wizardForm) pairs(label string) []string {
	var pairs []string
	for {
		pair := f.ask(label+" (key=value, blank to finish)", "")
		if f.err != nil || pair == "" {
			return pairs
		}
		if key, _, ok := strings.Cut(pair, "="); !ok || key == "" || strings.HasPrefix(key, "-") {
			f.err = errors.New("expected a key=value pair")
			return nil
		}
		pairs = append(pairs, pair)
	}
}

func (f *wizardForm) quota() string {
	keys, err := f.UI.Multi("Resources to limit", []string{
		"pods", "cpu", "requests.cpu", "limits.cpu", "memory", "requests.memory", "limits.memory",
		"services", "services.loadbalancers", "services.nodeports", "persistentvolumeclaims", "secrets", "configmaps",
	})
	if err != nil {
		f.err = err
		return ""
	}
	if len(keys) == 0 {
		f.err = errors.New("choose at least one resource to limit")
	}
	var hard []string
	for _, key := range keys {
		hard = append(hard, key+"="+f.required("Limit for "+key))
	}
	return strings.Join(hard, ",")
}

// Pipe credentials to kubectl on stdin, keeping values out of previews and
// process arguments. The generic secret uses one KEY=value per line.
func (f *wizardForm) secretFlags(subtype string) (flags []string, input []byte) {
	switch subtype {
	case "generic":
		var data bytes.Buffer
		for {
			key := f.ask("Secret key (blank to finish)", "")
			if f.err != nil || key == "" {
				break
			}
			if strings.ContainsAny(key, "=\r\n") || strings.HasPrefix(strings.TrimSpace(key), "#") {
				f.err = errors.New("invalid secret key")
				return nil, nil
			}
			value := f.secret("Value for " + key)
			if strings.ContainsAny(value, "\r\n") {
				f.err = errors.New("use a single line for each secret value")
				return nil, nil
			}
			fmt.Fprintf(&data, "%s=%s\n", key, value)
		}
		if f.err == nil && data.Len() == 0 {
			f.err = errors.New("enter at least one secret key")
		}
		return []string{"--from-env-file=/dev/stdin"}, data.Bytes()
	case "docker-registry":
		server := f.ask("Registry", "https://index.docker.io/v1/")
		user := f.required("Username")
		pass := f.secret("Password")
		email := f.ask("Email (optional)", "")
		if f.err != nil {
			return nil, nil
		}
		if pass == "" {
			f.err = errors.New("password is required")
			return nil, nil
		}
		creds := map[string]string{"auth": base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))}
		if email != "" {
			creds["email"] = email
		}
		input, f.err = json.Marshal(map[string]any{"auths": map[string]any{server: creds}})
		return []string{"--from-file=/dev/stdin"}, input
	default: // tls
		return []string{"--cert=" + f.required("Certificate file"), "--key=" + f.required("Private key file")}, nil
	}
}

func (w *wizard) create(cmd *cobra.Command, args []string) error {
	f := wizardForm{App: w.App}
	resource, subtype, _ := strings.Cut(strings.Join(args, "/"), "/")
	kind := f.kind(resource, "resource type", createKinds)
	if f.err != nil {
		return f.err
	}
	order := []string{"create", kind}
	if choices, ok := createSubtypes[kind]; ok {
		subtype = f.kind(subtype, kind+" type", choices)
	} else if subtype != "" {
		return fmt.Errorf("%s does not take a subtype", kind)
	}
	if subtype != "" {
		order = append(order, subtype)
	}
	order = append(order, f.name())
	if f.err != nil {
		return f.err
	}
	if kind != "namespace" {
		order = append(order, w.Scope()...)
	}
	var input []byte
	var selector string
	switch kind {
	case "deployment", "job", "cronjob":
		order = append(order, "--image="+f.image(cmd.Context()))
		if kind == "deployment" {
			order = append(order, "--replicas="+f.ask("Replicas", "1"))
		}
		if kind == "cronjob" {
			order = append(order, "--schedule="+f.required("Cron schedule"))
		}
	case "service":
		port := f.required("Service port")
		target := f.ask("Target port", port)
		order = append(order, "--tcp="+port+":"+target)
		selector = strings.Join(f.pairs("Selector"), ",")
	case "configmap":
		for _, pair := range f.pairs("ConfigMap entry") {
			order = append(order, "--from-literal="+pair)
		}
	case "secret":
		if w.dryRun {
			if _, err := fmt.Fprintln(w.ErrOut, "The dry-run YAML will contain secret data."); err != nil {
				return err
			}
		}
		flags, data := f.secretFlags(subtype)
		order = append(order, flags...)
		input = data
	case "quota":
		order = append(order, "--hard="+f.quota())
	}
	if f.err != nil {
		return f.err
	}
	if selector != "" {
		return w.serviceWithSelector(order, selector)
	}
	return w.execute(input, order)
}

func (w *wizard) run(cmd *cobra.Command, _ []string) error {
	interactive, _ := cmd.Flags().GetBool("stdin")
	tty, _ := cmd.Flags().GetBool("tty")
	shell := w.shell || (interactive && tty)
	f := wizardForm{App: w.App}
	name := f.name()
	order := []string{"run", name, "--image=" + f.image(cmd.Context())}
	order = append(order, w.Scope()...)
	if port := f.ask("Port (optional)", ""); port != "" {
		order = append(order, "--port="+port)
	}
	order = append(order, "--restart="+f.choose("Restart policy", []string{"Always", "OnFailure", "Never"}))
	if labels := f.ask("Labels (key=value,key=value, optional)", ""); labels != "" {
		order = append(order, "--labels="+labels)
	}
	for _, pair := range f.pairs("Non-sensitive environment variable") {
		order = append(order, "--env="+pair)
	}
	command := f.ask("Command override (optional, supports quoted arguments)", "")
	if f.err != nil {
		return f.err
	}
	var words []string
	if strings.TrimSpace(command) != "" {
		var err error
		words, err = shellquote.Split(command)
		if err != nil {
			return fmt.Errorf("command override: %w", err)
		}
	}
	if err := w.execute(nil, order, words...); err != nil || w.dryRun || !shell {
		return err
	}
	wait := append([]string{"wait", "pod", name, "--for=condition=Ready", "--timeout=60s"}, w.Scope()...)
	if err := w.Kube.Run(wait...); err != nil {
		return err
	}
	open := append([]string{"exec", "-it", name}, w.Scope()...)
	return w.Kube.Run(append(open, "--", "/bin/sh")...)
}

func (w *wizard) expose(_ *cobra.Command, args []string) error {
	f := wizardForm{App: w.App}
	kind := f.kind(strings.Join(args, ""), "resource type", exposeKinds)
	if f.err != nil {
		return f.err
	}
	resources, err := w.Pick(kind, false)
	if err != nil {
		return err
	}
	if len(resources) != 1 {
		return ErrCanceled
	}
	target := resources[0]
	name := f.ask("Service name", target.Name)
	port := f.required("Service port")
	containerPort := f.ask("Target port", port)
	serviceType := f.choose("Service type", []string{"ClusterIP", "NodePort", "LoadBalancer"})
	protocol := f.choose("Protocol", []string{"TCP", "UDP", "SCTP"})
	if f.err != nil {
		return f.err
	}
	// kubectl expose derives the selector from the chosen object.
	order := []string{"expose", kind, target.Name, "--name=" + name, "--port=" + port,
		"--target-port=" + containerPort, "--type=" + serviceType, "--protocol=" + protocol}
	return w.execute(nil, append(order, target.Scope()...))
}

func (w *wizard) confirm() error {
	ok, err := w.UI.Confirm("Create this resource?")
	if err != nil {
		return err
	}
	if !ok {
		return ErrCanceled
	}
	return nil
}

func (w *wizard) execute(input []byte, order []string, command ...string) error {
	if w.dryRun {
		order = append(order, "--dry-run=client", "-o", "yaml")
	}
	// kubectl treats everything after -- as arguments to the container.
	if len(command) > 0 {
		order = append(order, "--command", "--")
		order = append(order, command...)
	}
	preview := slices.Clone(order)
	for i, value := range preview {
		if value == "--" {
			break
		}
		if strings.HasPrefix(value, "--env=") {
			key, _, _ := strings.Cut(strings.TrimPrefix(value, "--env="), "=")
			preview[i] = "--env=" + key + "=<redacted>"
		}
	}

	if err := w.Preview(preview...); err != nil {
		return err
	}
	if !w.dryRun {
		if err := w.confirm(); err != nil {
			return err
		}
		if input == nil {
			return w.Kube.Run(order...)
		}
	}
	return w.output(input, order)
}

func (w *wizard) output(input []byte, order []string) error {
	data, err := w.Kube.Output(input, order...)
	if err != nil {
		return err
	}
	_, err = w.Out.Write(data)
	return err
}

// kubectl create service does not accept --selector. Produce a local manifest,
// replace the selector and only submit a complete result after confirmation.
func (w *wizard) serviceWithSelector(order []string, selector string) error {
	generate := append(order, "--dry-run=client", "-o", "yaml")
	set := []string{"set", "selector", "--local", "-f", "-", selector, "-o", "yaml"}
	create := append([]string{"create", "-f", "-"}, w.Scope()...)

	if err := w.Preview(generate...); err != nil {
		return err
	}

	if err := w.Preview(set...); err != nil {
		return err
	}
	if !w.dryRun {

		if err := w.Preview(create...); err != nil {
			return err
		}
		if err := w.confirm(); err != nil {
			return err
		}
	}
	var manifest []byte
	for _, stage := range [][]string{generate, set} {
		var err error
		manifest, err = w.Kube.Output(manifest, stage...)
		if err != nil {
			return err
		}
		if len(bytes.TrimSpace(manifest)) == 0 {
			return errors.New("kubectl returned an empty service manifest")
		}
	}
	if w.dryRun {
		_, err := w.Out.Write(manifest)
		return err
	}
	return w.output(manifest, create)
}
