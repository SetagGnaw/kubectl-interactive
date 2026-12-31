package cli

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestHelpAndVersionWithoutCluster(t *testing.T) {
	for _, makeCmd := range []func(*App) *cobra.Command{NewWizard, NewPick} {
		for _, flag := range []string{"--help", "--version"} {
			var out bytes.Buffer
			cmd := makeCmd(&App{Out: &out, ErrOut: &out, Version: "v1.2.3"})
			cmd.SetArgs([]string{flag})
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "kubectl "+cmd.Name()) {
				t.Fatalf("missing kubectl invocation in %q", out.String())
			}
			if flag == "--version" && !strings.Contains(out.String(), "v1.2.3") {
				t.Fatalf("missing version in %q", out.String())
			}
		}
	}
}

func TestResourceValidation(t *testing.T) {
	for _, kind := range []string{"all", "-f", "deploy/nginx", "pods,secrets", "pods --all"} {
		a := new(App)
		if _, err := a.Pick(kind, true); err == nil {
			t.Errorf("unexpectedly accepted %q", kind)
		}
	}
	for _, rows := range []string{"bad row\n", "one\t\t\t{}\n", "\t-f\t\t\n", "\tx\t\t\n\tx\t\t\n"} {
		p := &pickSession{rows: rows, confirm: true}
		if err := p.execute("delete", "pods"); err == nil || len(p.runs) > 0 || p.confirmations > 0 {
			t.Errorf("invalid output %q triggered deletion", rows)
		}
	}
}

func TestMenuHonorsFlags(t *testing.T) {
	s := &wizardSession{answers: []string{"", "namespace", "sandbox"}}
	if err := s.execute(t, "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if len(s.calls) != 1 || !slices.Contains(s.calls[0], "--dry-run=client") || s.confirms != 0 {
		t.Fatalf("menu dropped dry-run: %v", s.calls)
	}
}

func TestNamespaceFlagsConflict(t *testing.T) {
	s := &pickSession{}
	if err := s.execute("logs", "-A", "-n", "dev"); err == nil || !strings.Contains(err.Error(), "namespace all-namespaces") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestContextAndKubeconfig(t *testing.T) {
	p := &pickSession{}
	p.fetch = func(_ []byte, args []string) ([]byte, error) {
		if slices.Contains(args, "--minify") {
			return []byte("team"), nil
		}
		if strings.Join(args, " ") != "config view -o jsonpath={.current-context}" {
			return nil, fmt.Errorf("unexpected call %q", args)
		}
		return []byte("west"), nil
	}
	a := App{Kube: p, Kubeconfig: "folder/file with spaces"}
	if err := a.pinContext(); err != nil {
		t.Fatal(err)
	}
	if a.Namespace != "team" {
		t.Fatalf("unexpected namespace %q", a.Namespace)
	}
	got := a.commandArgs([]string{"exec", "pod", "--", "echo", "foo bar"})
	want := []string{"--kubeconfig=folder/file with spaces", "--context=west", "exec", "pod", "--", "echo", "foo bar"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	if got := a.commandArgs([]string{"neat"}); !slices.Equal(got, []string{"neat"}) {
		t.Fatalf("unexpected neat args %q", got)
	}
}

func TestResourceDiscovery(t *testing.T) {
	p := &pickSession{rows: "test\tapp\t\t{}\n"}
	p.fetch = func(_ []byte, args []string) ([]byte, error) {
		if !slices.Equal(args, []string{"api-resources", "--verbs=list,get", "-o", "name"}) {
			return nil, errors.New("unexpected call")
		}
		return []byte("widgets.example.org\n"), nil
	}
	if err := p.execute("describe", "-A"); err != nil {
		t.Fatal(err)
	}
	if len(p.runs) != 1 || !slices.Equal(p.runs[0], []string{"describe", "widgets.example.org", "app", "-n", "test"}) {
		t.Fatalf("unexpected calls %q", p.runs)
	}
}
