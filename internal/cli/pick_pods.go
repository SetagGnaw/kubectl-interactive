package cli

import (
	"errors"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// podCommand carries the selected namespace even when the listing used -A.
func (a *App) podCommand(verb, container string) ([]string, error) {
	r, err := a.pickOne("pods")
	if err != nil {
		return nil, err
	}
	if container == "" {
		names, err := a.Kube.Output(nil, resourceArgs("get", r, "-o", "jsonpath={.spec.containers[*].name}")...)
		if err != nil {
			return nil, err
		}
		options := strings.Fields(string(names))
		switch len(options) {
		case 0:
			return nil, errors.New("pod has no containers")
		case 1:
			container = options[0]
		default:
			container, err = a.UI.Choose("Container", options)
			if err != nil {
				return nil, err
			}
		}
	}
	args := append([]string{verb, r.Name}, r.Scope()...)
	return append(args, "-c", container), nil
}

func (a *App) pickLogs() *cobra.Command {
	var container, since string
	var follow, previous, timestamps bool
	var tail int64
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Stream logs from a pod and container",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			run, err := a.podCommand("logs", container)
			if err != nil {
				return err
			}
			if follow {
				run = append(run, "-f")
			}
			if previous {
				run = append(run, "-p")
			}
			if timestamps {
				run = append(run, "--timestamps")
			}
			if since != "" {
				run = append(run, "--since="+since)
			}
			if tail != -1 {
				run = append(run, "--tail="+strconv.FormatInt(tail, 10))
			}
			return a.Kube.Run(run...)
		},
	}
	flags := cmd.Flags()
	flags.StringVarP(&container, "container", "c", "", "Use this container instead of prompting")
	cmd.RegisterFlagCompletionFunc("container", a.completeContainers)
	flags.BoolVarP(&follow, "follow", "f", true, "Follow the log stream")
	flags.BoolVarP(&previous, "previous", "p", false, "Show logs from the previous container instance")
	flags.BoolVar(&timestamps, "timestamps", false, "Include timestamps")
	flags.StringVar(&since, "since", "", "Only show logs newer than this duration (e.g. 5m)")
	flags.Int64Var(&tail, "tail", -1, "Number of recent lines to display (-1 for all)")
	return cmd
}

func (a *App) pickExec() *cobra.Command {
	var container string
	var stdin, tty bool
	cmd := &cobra.Command{
		Use:                   "exec [flags] [-- COMMAND [ARG...]]",
		DisableFlagsInUseLine: true,
		Short:                 "Open a shell or execute a command in a pod",
		RunE: func(cmd *cobra.Command, args []string) error {
			run, err := a.podCommand("exec", container)
			if err != nil {
				return err
			}
			if stdin {
				run = append(run, "-i")
			}
			if tty {
				run = append(run, "-t")
			}
			if len(args) == 0 {
				args = []string{"sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi"}
			}
			run = append(run, "--")
			return a.Kube.Run(append(run, args...)...)
		},
	}
	cmd.Flags().StringVarP(&container, "container", "c", "", "Use this container instead of prompting")
	cmd.RegisterFlagCompletionFunc("container", a.completeContainers)
	cmd.Flags().BoolVarP(&stdin, "stdin", "i", true, "Pass stdin to the container")
	cmd.Flags().BoolVarP(&tty, "tty", "t", true, "Allocate a terminal")
	return cmd
}

func (a *App) pickDebug() *cobra.Command {
	var image string
	images := []string{"busybox", "nicolaka/netshoot", "alpine", "ubuntu", "curlimages/curl", "postgres", "bitnami/kubectl"}
	cmd := a.pickAction("debug", "pods", "Attach an ephemeral debug container to a pod", func(r Resource) error {
		debugImage := image
		if debugImage == "" {
			var err error
			debugImage, err = a.UI.Choose("Debug image", append(images, "Custom image"))
			if err != nil {
				return err
			}
			if debugImage == "Custom image" {
				debugImage, err = a.UI.Ask("Image", "")
				if err != nil {
					return err
				}
			}
		}
		if strings.TrimSpace(debugImage) == "" {
			return errors.New("a debug image is required")
		}
		args := append([]string{"debug", r.Name}, r.Scope()...)
		args = append(args, "-it", "--image="+debugImage, "--profile=general", "--", "sh")

		if err := a.Preview(args...); err != nil {
			return err
		}
		if err := a.confirmPick("Add an ephemeral debug container?"); err != nil {
			return err
		}
		return a.Kube.Run(args...)
	})
	cmd.Flags().StringVar(&image, "image", "", "Debug image to use instead of prompting")
	cmd.RegisterFlagCompletionFunc("image", completeChoices(images))
	return cmd
}
