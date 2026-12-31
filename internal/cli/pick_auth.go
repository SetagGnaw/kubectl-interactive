package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

func (a *App) pickCanI() *cobra.Command {
	var as string
	cmd := &cobra.Command{
		Use:   "can-i",
		Short: "Check a permission as yourself or another identity",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			verb, err := a.UI.Choose("Action", []string{
				"get", "list", "watch", "create", "update", "patch", "delete",
				"deletecollection", "exec", "attach", "port-forward", "impersonate",
				"bind", "escalate", "*",
			})
			if err != nil {
				return err
			}
			check, err := a.authCheck(verb)
			if err != nil {
				return err
			}
			user := as
			if !cmd.Flags().Changed("as") {
				user, err = a.UI.Ask("Impersonate user (blank for current identity)", "")
				if err != nil {
					return err
				}
			}
			if user != "" {
				check = append(check, "--as="+user)
			}
			check = append(check, a.Scope()...)

			if err := a.Preview(check...); err != nil {
				return err
			}
			return a.Kube.Run(check...)
		},
	}
	cmd.Flags().StringVar(&as, "as", "", "Check as this identity instead of prompting")
	return cmd
}

func (a *App) authCheck(verb string) ([]string, error) {
	var options []string
	switch verb {
	case "exec", "attach", "port-forward":
		// These are pod subresources, not API verbs.
		sub := strings.ReplaceAll(verb, "-", "")
		return []string{"auth", "can-i", "create", "pods", "--subresource=" + sub}, nil
	case "impersonate":
		options = []string{"users", "groups", "serviceaccounts", "uids.authentication.k8s.io", "userextras.authentication.k8s.io"}
	case "bind", "escalate":
		options = []string{"roles.rbac.authorization.k8s.io", "clusterroles.rbac.authorization.k8s.io"}
	default:
		discover := []string{"api-resources", "-o", "name"}
		if verb == "*" {
			options = append(options, "*")
		} else {
			discover = append(discover, "--verbs="+verb)
		}
		data, err := a.Kube.Output(nil, discover...)
		if err != nil {
			return nil, err
		}
		options = append(options, strings.Fields(string(data))...)
	}
	resource, err := a.UI.Choose("Resource for "+verb, options)
	if err != nil {
		return nil, err
	}
	return []string{"auth", "can-i", verb, resource}, nil
}
