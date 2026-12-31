package cli

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"
)

// A slow API server or credential helper must not hang the shell on Tab.
// Leave stdin disconnected and keep kubectl diagnostics out of the results.
type completionRunner struct{ *App }

func (r completionRunner) Output(_ []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", r.commandArgs(args)...)
	cmd.WaitDelay = 250 * time.Millisecond
	return cmd.Output()
}

func (completionRunner) Run(...string) error {
	return errors.New("cannot run interactive commands during completion")
}

var completeFiles = cobra.FixedCompletions(nil, cobra.ShellCompDirectiveDefault)

func completeValues(values []string, prefix string) ([]string, cobra.ShellCompDirective) {
	var matches []string
	for _, v := range values {
		if strings.HasPrefix(v, prefix) {
			matches = append(matches, v)
		}
	}
	return matches, cobra.ShellCompDirectiveNoFileComp
}

func completeChoices(values []string) cobra.CompletionFunc {
	return func(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
		return completeValues(values, prefix)
	}
}

func (a *App) completeNames(prefix string, args ...string) ([]string, cobra.ShellCompDirective) {
	out, err := a.Kube.Output(nil, args...)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	// Context names can include spaces. Tabs and newlines delimit Cobra's
	// completion descriptions and records.
	for line := range strings.Lines(string(out)) {
		name := strings.TrimSuffix(line, "\n")
		if name != "" && strings.IndexFunc(name, unicode.IsControl) < 0 {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return completeValues(slices.Compact(names), prefix)
}

func (a *App) completeContexts(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	return a.completeNames(prefix, "config", "get-contexts", "-o", "name")
}

func (a *App) completeNamespaces(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	return a.completeNames(prefix, "get", "namespaces", "-o", `jsonpath={range .items[*]}{.metadata.name}{"\n"}{end}`)
}

func (a *App) completeResources(_ *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return a.completeNames(prefix, "api-resources", "--cached", "--verbs=list,get", "-o", "name")
}

func (a *App) completeContainers(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
	args := append([]string{"get", "pods"}, a.Scope()...)
	return a.completeNames(prefix, append(args, "-o", `jsonpath={range .items[*].spec.containers[*]}{.name}{"\n"}{end}`)...)
}
