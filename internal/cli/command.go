package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/kballard/go-shellquote"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// Main is shared by the two plugin entry points.
func Main(newCommand func(*App) *cobra.Command, version string) int {
	a := &App{Version: version, Out: os.Stdout, ErrOut: os.Stderr}
	a.Kube = kubectl{a}
	a.UI = &terminal{}
	cmd := newCommand(a)
	cmd.PersistentPreRunE = func(_ *cobra.Command, _ []string) error {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return errors.New("interactive input requires a terminal on stdin")
		}
		return a.pinContext()
	}

	if err := cmd.Execute(); err != nil {
		if errors.Is(err, ErrCanceled) {
			return 130
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			if err != exit {
				_, _ = fmt.Fprintln(a.ErrOut, err)
			}
			// kubectl already printed its diagnostic. Preserve e.g. auth can-i's status.
			return exit.ExitCode()
		}
		_, _ = fmt.Fprintln(a.ErrOut, "Error:", err)
		return 1
	}
	return 0
}

// Bind installs shared flags and builds the action menu from the subcommands.
// Each action has the same defaults whether reached by name or by menu.
func (a *App) Bind(root *cobra.Command, all bool) {
	root.Annotations = map[string]string{cobra.CommandDisplayNameAnnotation: "kubectl " + root.Name()}
	root.SilenceUsage, root.SilenceErrors = true, true
	root.CompletionOptions.DisableDefaultCmd = true
	root.Version = a.Version
	root.SetOut(a.Out)
	root.SetErr(a.ErrOut)
	flags := root.PersistentFlags()
	flags.StringVarP(&a.Namespace, "namespace", "n", "", "Namespace (defaults to the current namespace)")
	flags.StringVar(&a.Context, "context", "", "Kubeconfig context")
	flags.StringVar(&a.Kubeconfig, "kubeconfig", "", "Path to the kubeconfig file")
	if all {
		flags.BoolVarP(&a.AllNamespaces, "all-namespaces", "A", false, "Select across namespaces")
		root.MarkFlagsMutuallyExclusive("namespace", "all-namespaces")
	}
	root.Args = cobra.NoArgs
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		var choices []string
		actions := make(map[string]*cobra.Command)
		for _, sub := range cmd.Commands() {
			if sub.Hidden || sub.Name() == "help" {
				continue
			}
			row := fmt.Sprintf("%-12s %s", sub.Name(), sub.Short)
			choices = append(choices, row)
			actions[row] = sub
		}
		selected, err := a.UI.Choose(cmd.CommandPath(), choices)
		if err != nil {
			return err
		}
		action := actions[selected]
		if action == nil {
			return ErrCanceled
		}
		action.SetContext(cmd.Context())
		return action.RunE(action, nil)
	}
}

// Pin the context across discovery, prompts and execution, even if a separate
// terminal switches the current context in the meantime. Only read names.
func (a *App) pinContext() error {
	if a.Context == "" {
		b, err := a.Kube.Output(nil, "config", "view", "-o", "jsonpath={.current-context}")
		if err != nil {
			return err
		}
		a.Context = string(b)
	}
	if a.Context != "" && a.Namespace == "" && !a.AllNamespaces {
		b, err := a.Kube.Output(nil, "config", "view", "--minify", "-o", "jsonpath={.contexts[0].context.namespace}")
		if err != nil {
			return err
		}
		a.Namespace = strings.TrimSpace(string(b))
		if a.Namespace == "" {
			a.Namespace = "default"
		}
	}
	return nil
}

func (a *App) commandArgs(args []string) []string {
	// Plugins receive their flags after their name. neat reads only stdin.
	if len(args) > 0 && args[0] == "neat" {
		return args
	}
	var flags []string
	if a.Kubeconfig != "" {
		flags = append(flags, "--kubeconfig="+a.Kubeconfig)
	}
	if a.Context != "" {
		flags = append(flags, "--context="+a.Context)
	}
	return append(flags, args...)
}

func (a *App) Preview(args ...string) error {
	_, err := fmt.Fprintln(a.ErrOut, "$ kubectl", shellquote.Join(a.commandArgs(args)...))
	return err
}

type kubectl struct{ *App }

func (k kubectl) command(stdin io.Reader, args []string) *exec.Cmd {
	cmd := exec.Command("kubectl", k.commandArgs(args)...)
	cmd.Stdin, cmd.Stderr = stdin, k.ErrOut
	return cmd
}

func (k kubectl) Run(args ...string) error {
	cmd := k.command(os.Stdin, args)
	cmd.Stdout = k.Out
	return cmd.Run()
}

func (k kubectl) Output(input []byte, args ...string) ([]byte, error) {
	var stdin io.Reader
	if input != nil {
		stdin = bytes.NewReader(input)
	}
	return k.command(stdin, args).Output()
}
