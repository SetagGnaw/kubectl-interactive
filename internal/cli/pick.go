package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// NewPick builds the interactive resource browser and its actions.
func NewPick(a *App) *cobra.Command {
	root := &cobra.Command{
		Use:   "pick",
		Short: "Select Kubernetes resources and act on them",
		Example: `  kubectl pick logs -A --tail=50
  kubectl pick exec -n dev -- printenv HOME
  kubectl pick export deployments -A --neat -f deployments.yaml`,
	}

	var format string
	get := a.pickAction("get", "", "Print a resource as YAML or another kubectl output format", func(r Resource) error {
		return a.Kube.Run(resourceArgs("get", r, "-o", format)...)
	})
	get.Flags().StringVarP(&format, "output", "o", "yaml", "kubectl get output format")
	get.RegisterFlagCompletionFunc("output", completeChoices([]string{"yaml", "json", "name", "wide"}))

	root.AddCommand(get, a.pickLogs(), a.pickExec(), a.pickDebug(), a.pickCanI(),
		a.pickAction("describe", "", "Describe a resource", func(r Resource) error {
			return a.Kube.Run(resourceArgs("describe", r)...)
		}),
		a.pickAction("configmap", "configmaps", "Print a ConfigMap as YAML", func(r Resource) error {
			return a.Kube.Run(resourceArgs("get", r, "-o", "yaml")...)
		}),
		a.pickAction("secret", "secrets", "Decode and display a Secret after confirmation", a.decodeSecret),
		a.pickAction("label", "", "Add, update or remove a label", a.editLabel),
		a.pickMany("delete", "Delete selected resources after confirmation", a.deleteResources),
		a.pickExport(),
	)
	a.Bind(root, true)
	return root
}

func resourceArgs(verb string, r Resource, flags ...string) []string {
	args := append([]string{verb, r.Kind, r.Name}, r.Scope()...)
	return append(args, flags...)
}

func (a *App) pickOne(kind string) (Resource, error) {
	selected, err := a.Pick(kind, false)
	if err != nil {
		return Resource{}, err
	}
	if len(selected) != 1 {
		return Resource{}, ErrCanceled
	}
	return selected[0], nil
}

func (a *App) pickAction(name, kind, short string, run func(Resource) error) *cobra.Command {
	cmd := &cobra.Command{Use: name, Short: short, Args: cobra.NoArgs}
	if kind == "" {
		cmd.Use += " [resource]"
		cmd.Args = cobra.MaximumNArgs(1)
		cmd.ValidArgsFunction = a.completeResources
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		target := kind
		if len(args) != 0 {
			target = args[0]
		}
		r, err := a.pickOne(target)
		if err != nil {
			return err
		}
		return run(r)
	}
	return cmd
}

func (a *App) pickMany(name, short string, run func([]Resource) error) *cobra.Command {
	return &cobra.Command{
		Use:               name + " [resource]",
		Short:             short,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: a.completeResources,
		RunE: func(cmd *cobra.Command, args []string) error {
			var kind string
			if len(args) != 0 {
				kind = args[0]
			}
			selected, err := a.Pick(kind, true)
			if err != nil {
				return err
			}
			if len(selected) == 0 {
				return ErrCanceled
			}
			return run(selected)
		},
	}
}

func (a *App) pickExport() *cobra.Command {
	var neat bool
	var file string
	cmd := a.pickMany("export", "Export selected resources as multi-document YAML", func(selected []Resource) error {
		// Finish every fetch and conversion before touching the destination.
		var out bytes.Buffer
		for _, r := range selected {
			doc, err := a.Kube.Output(nil, resourceArgs("get", r, "-o", "yaml")...)
			if err != nil {
				return err
			}
			if neat {
				doc, err = a.Kube.Output(doc, "neat")
				if err != nil {
					return fmt.Errorf("kubectl neat failed (install with 'kubectl krew install neat'): %w", err)
				}
			}
			if len(bytes.TrimSpace(doc)) == 0 {
				return fmt.Errorf("empty YAML for %s/%s", r.Kind, r.Name)
			}
			if out.Len() != 0 && !bytes.HasPrefix(doc, []byte("---\n")) {
				out.WriteString("---\n")
			}
			out.Write(doc)
			if doc[len(doc)-1] != '\n' {
				out.WriteByte('\n')
			}
		}
		if file == "-" {
			_, err := out.WriteTo(a.Out)
			return err
		}
		// O_EXCL avoids following a symlink or clobbering an existing export.
		f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, writeErr := out.WriteTo(f)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			_ = os.Remove(file)
			return err
		}
		return nil
	})
	cmd.Flags().StringVarP(&file, "file", "f", "-", "Create a new file, or use - for stdout")
	cmd.RegisterFlagCompletionFunc("file", completeFiles)
	cmd.Flags().BoolVar(&neat, "neat", false, "Clean each manifest with the kubectl-neat plugin")
	return cmd
}

func (a *App) confirmPick(question string) error {
	ok, err := a.UI.Confirm(question)
	if err != nil {
		return err
	}
	if !ok {
		return ErrCanceled
	}
	return nil
}

func (a *App) deleteResources(selected []Resource) error {
	for _, r := range selected {

		if err := a.Preview(resourceArgs("delete", r, "--wait=false")...); err != nil {
			return err
		}
	}
	if err := a.confirmPick(fmt.Sprintf("Delete %d selected resource(s)?", len(selected))); err != nil {
		return err
	}
	for _, r := range selected {
		if err := a.Kube.Run(resourceArgs("delete", r, "--wait=false")...); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) decodeSecret(r Resource) error {
	if err := a.confirmPick(fmt.Sprintf("Print decoded values from Secret %s/%s?", r.Namespace, r.Name)); err != nil {
		return err
	}
	data, err := a.Kube.Output(nil, resourceArgs("get", r, "-o", "json")...)
	if err != nil {
		return err
	}
	var secret struct {
		Data map[string][]byte `json:"data"`
	}
	if err := json.Unmarshal(data, &secret); err != nil {
		return fmt.Errorf("decode secret: %w", err)
	}
	for _, key := range slices.Sorted(maps.Keys(secret.Data)) {
		// Quote binary data and terminal control characters.
		if _, err := fmt.Fprintf(a.Out, "%s: %q\n", key, secret.Data[key]); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) editLabel(r Resource) error {
	data, err := a.Kube.Output(nil, resourceArgs("get", r, "-o", "jsonpath={.metadata.labels}")...)
	if err != nil {
		return err
	}
	var labels map[string]string
	if len(data) != 0 {
		if err := json.Unmarshal(data, &labels); err != nil {
			return fmt.Errorf("read labels: %w", err)
		}
	}
	keys := slices.Sorted(maps.Keys(labels))
	for _, k := range keys {
		if _, err := fmt.Fprintf(a.ErrOut, "%s=%s\n", k, labels[k]); err != nil {
			return err
		}
	}

	args := resourceArgs("label", r)
	action := "Add or update"
	if len(keys) > 0 {
		action, err = a.UI.Choose("Label action", []string{action, "Remove"})
		if err != nil {
			return err
		}
	}
	if action == "Remove" {
		key, err := a.UI.Choose("Remove label", keys)
		if err != nil {
			return err
		}
		args = append(args, key+"-")
	} else {
		key, err := a.UI.Ask("Label key", "")
		if err != nil {
			return err
		}
		if key == "" || strings.HasPrefix(key, "-") || strings.Contains(key, "=") {
			return errors.New("invalid label key")
		}
		value, err := a.UI.Ask("Label value", "")
		if err != nil {
			return err
		}
		args = append(args, key+"="+value, "--overwrite")
	}

	if err := a.Preview(args...); err != nil {
		return err
	}
	if err := a.confirmPick("Update labels?"); err != nil {
		return err
	}
	return a.Kube.Run(args...)
}
