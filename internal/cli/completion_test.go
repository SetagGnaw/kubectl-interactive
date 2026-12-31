package cli

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Exercise Cobra's actual completion protocol. A nil UI makes any unexpected
// prompts fail, and the fake runner records all kubectl calls.
func requestCompletion(t *testing.T, a *App, build func(*App) *cobra.Command, words []string) string {
	t.Helper()
	var out bytes.Buffer
	a.Out, a.ErrOut = &out, io.Discard
	root := build(a)
	root.SetArgs(append([]string{cobra.ShellCompNoDescRequestCmd}, words...))
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestStaticCompletions(t *testing.T) {
	for _, tc := range []struct {
		build func(*App) *cobra.Command
		words []string
		want  string
	}{
		{NewWizard, []string{"cr"}, "create\n:4\n"},
		{NewWizard, []string{"create", "de"}, "deployment\n:4\n"},
		{NewWizard, []string{"create", "service", ""}, "clusterip\nnodeport\nloadbalancer\n:4\n"},
		{NewWizard, []string{"create", "secret", "--dry-run", "d"}, "docker-registry\n:4\n"},
		{NewWizard, []string{"create", "secret/t"}, "secret/tls\n:4\n"},
		{NewWizard, []string{"create", "service", "nodeport", ""}, ":4\n"},
		{NewWizard, []string{"create", "deployment", ""}, ":4\n"},
		{NewWizard, []string{"expose", "rep"}, "replicaset\nreplicationcontroller\n:4\n"},
		{NewWizard, []string{"run", "--dr"}, "--dry-run\n:4\n"},
		{NewWizard, []string{"--kubeconfig", ""}, ":0\n"},
		{NewPick, []string{"lo"}, "logs\n:4\n"},
		{NewPick, []string{"logs", "--ta"}, "--tail\n:4\n"},
		{NewPick, []string{"logs", "-A", "--name"}, ":4\n"},
		{NewPick, []string{"get", "pods", "-o", "j"}, "json\n:4\n"},
		{NewPick, []string{"debug", "--image=al"}, "alpine\n:4\n"},
		{NewPick, []string{"export", "-f", ""}, ":0\n"},
		{NewPick, []string{"delete", "pods", ""}, ":4\n"},
		{NewPick, []string{"secret", ""}, ":4\n"},
		{NewPick, []string{"exec", "--", "--con"}, ":4\n"},
	} {
		t.Run(strings.Join(tc.words, " "), func(t *testing.T) {
			// No runner is necessary for static completions.
			if got := requestCompletion(t, new(App), tc.build, tc.words); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestKubectlCompletions(t *testing.T) {
	for _, tc := range []struct {
		build func(*App) *cobra.Command
		words []string
		call  []string
		data  string
		want  string
	}{
		{NewWizard, []string{"--kubeconfig", "my config", "create", "--context", "we"},
			[]string{"--kubeconfig=my config", "config", "get-contexts", "-o", "name"},
			"east\nwest dev\nwest prod\nwest\tbad\n", "west dev\nwest prod\n:4\n"},
		{NewPick, []string{"logs", "--context=west", "-n", "de"},
			[]string{"--context=west", "get", "namespaces", "-o", `jsonpath={range .items[*]}{.metadata.name}{"\n"}{end}`},
			"qa\ndev\ndefault\n", "default\ndev\n:4\n"},
		{NewPick, []string{"get", "wid"},
			[]string{"api-resources", "--cached", "--verbs=list,get", "-o", "name"},
			"widgets.example.org\npods\n", "widgets.example.org\n:4\n"},
		{NewPick, []string{"export", "-A", ""},
			[]string{"api-resources", "--cached", "--verbs=list,get", "-o", "name"},
			"pods\nservices\n", "pods\nservices\n:4\n"},
		{NewPick, []string{"logs", "-n", "dev", "-c", ""},
			[]string{"get", "pods", "-n", "dev", "-o", `jsonpath={range .items[*].spec.containers[*]}{.name}{"\n"}{end}`},
			"sidecar\napp\napp\n", "app\nsidecar\n:4\n"},
		{NewPick, []string{"exec", "-A", "--container=app"},
			[]string{"get", "pods", "-A", "-o", `jsonpath={range .items[*].spec.containers[*]}{.name}{"\n"}{end}`},
			"web\napp\n", "app\n:4\n"},
	} {
		t.Run(strings.Join(tc.words, " "), func(t *testing.T) {
			s := &wizardSession{results: []string{tc.data}}
			a := &App{Kube: s}
			if got := requestCompletion(t, a, tc.build, tc.words); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if len(s.calls) != 1 || s.inputs[0] != nil || !slices.Equal(a.commandArgs(s.calls[0]), tc.call) {
				t.Fatalf("unexpected kubectl calls %q with inputs %q", s.calls, s.inputs)
			}
		})
	}
}

func TestCompletionIgnoresFailedDiscovery(t *testing.T) {
	a := &App{Kube: &wizardSession{failAt: 1}}
	if got := requestCompletion(t, a, NewPick, []string{"describe", ""}); got != ":4\n" {
		t.Fatalf("unexpected completions %q", got)
	}
}
