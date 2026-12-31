package cli

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// wizardSession feeds prompts and records kubectl calls without a terminal,
// local Docker installation or a cluster.
type wizardSession struct {
	answers   []string
	confirm   bool
	confirms  int
	calls     [][]string
	inputs    [][]byte
	results   []string
	failAt    int
	out, diag bytes.Buffer
}

func (s *wizardSession) Ask(label, fallback string) (string, error) {
	if len(s.answers) == 0 {
		return "", fmt.Errorf("unexpected prompt %q", label)
	}
	value := s.answers[0]
	s.answers = s.answers[1:]
	if value == "" {
		return fallback, nil
	}
	return value, nil
}

func (s *wizardSession) Secret(label string) (string, error) {
	return s.Ask(label, "")
}

func (s *wizardSession) Choose(label string, options []string) (string, error) {
	answer, err := s.Ask(label, options[0])
	if err == nil && !slices.Contains(options, answer) {
		return "", fmt.Errorf("%q is not a choice for %q", answer, label)
	}
	return answer, err
}

func (s *wizardSession) Multi(label string, _ []string) ([]string, error) {
	line, err := s.Ask(label, "")
	return strings.Fields(line), err
}

func (s *wizardSession) Confirm(string) (bool, error) {
	s.confirms++
	return s.confirm, nil
}

func (s *wizardSession) Output(input []byte, args ...string) ([]byte, error) {
	s.calls = append(s.calls, args)
	s.inputs = append(s.inputs, input)
	if len(s.calls) == s.failAt {
		return []byte("partial output"), errors.New("kubectl failed")
	}
	if len(s.results) >= len(s.calls) {
		return []byte(s.results[len(s.calls)-1]), nil
	}
	return []byte("kind: Example\n"), nil
}

func (s *wizardSession) Run(args ...string) error {
	_, err := s.Output(nil, args...)
	return err
}

func (s *wizardSession) execute(t *testing.T, args ...string) error {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	root := NewWizard(&App{UI: s, Kube: s, Out: &s.out, ErrOut: &s.diag})
	root.SetArgs(args)
	return root.Execute()
}

func TestWizardDryRun(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		answers []string
		want    []string
	}{
		{"deployment", []string{"web", "nginx", "2"}, []string{"--image=nginx", "--replicas=2"}},
		{"job", []string{"demo", "alpine"}, []string{"--image=alpine"}},
		{"cronjob", []string{"demo", "alpine", "0 * * * *"}, []string{"--schedule=0 * * * *"}},
		{"quota", []string{"small", "pods limits.memory", "2", "1Gi"}, []string{"--hard=pods=2,limits.memory=1Gi"}},
		{"configmap", []string{"app", "x=with spaces", "y=a=b", ""}, []string{"--from-literal=x=with spaces", "--from-literal=y=a=b"}},
		{"service", []string{"nodeport", "web", "80", "8080", ""}, []string{"nodeport", "--tcp=80:8080"}},
		{"serviceaccount", []string{"operator"}, []string{"operator"}},
		{"namespace", []string{"demo"}, []string{"demo"}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s := &wizardSession{answers: tc.answers}
			if err := s.execute(t, "create", tc.kind, "-n", "dev", "--dry-run"); err != nil {
				t.Fatal(err)
			}
			if len(s.calls) != 1 || s.confirms != 0 || s.out.String() != "kind: Example\n" {
				t.Fatalf("unexpected dry run: %+v", s)
			}
			args := s.calls[0]
			if slices.Contains(args, "-n") != (tc.kind != "namespace") {
				t.Fatalf("wrong namespace scope: %q", args)
			}
			for _, want := range append(tc.want, "create", tc.kind, "--dry-run=client", "-o", "yaml") {
				if !slices.Contains(args, want) {
					t.Fatalf("missing %q in %q", want, args)
				}
			}
		})
	}
}

func TestWizardCancelAndReject(t *testing.T) {
	s := &wizardSession{answers: []string{"demo"}}
	if err := s.execute(t, "create", "namespace"); !errors.Is(err, ErrCanceled) || len(s.calls) != 0 || s.confirms != 1 {
		t.Fatalf("unexpected confirmation outcome: %+v, %v", s, err)
	}
	for _, kind := range []string{"namespace", "unknown", "service", "secret"} {
		s := &wizardSession{answers: []string{"--dry-run=none"}, confirm: true}
		if err := s.execute(t, "create", kind, "--dry-run"); err == nil || len(s.calls) != 0 {
			t.Fatalf("invalid input for %q reached kubectl: %v", kind, s.calls)
		}
	}
}

func TestWizardSecretUsesStdin(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		answers []string
		want    string
	}{
		{"generic", []string{"demo", "token", "sensitive", ""}, "token=sensitive\n"},
		{"docker-registry", []string{"demo", "registry.local", "user", "sensitive", ""}, "registry.local"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s := &wizardSession{answers: tc.answers, confirm: true}
			if err := s.execute(t, "create", "secret", tc.kind); err != nil {
				t.Fatal(err)
			}
			if len(s.calls) != 1 || !strings.Contains(string(s.inputs[0]), tc.want) || s.confirms != 1 {
				t.Fatalf("expected one confirmed secret submission on stdin")
			}
			if strings.Contains(s.diag.String()+strings.Join(s.calls[0], " "), "sensitive") {
				t.Fatal("secret leaked into kubectl arguments or preview")
			}
		})
	}
}

func TestWizardCustomSelector(t *testing.T) {
	for _, tc := range []struct {
		name          string
		dry           bool
		failAt, calls int
	}{
		{"creation", false, 0, 3},
		{"preview", true, 0, 2},
		{"failed generation", false, 1, 1},
		{"failed selector", false, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &wizardSession{
				answers: []string{"web", "80", "", "app=demo", "tier=web", ""},
				confirm: true, failAt: tc.failAt, results: []string{"base", "with selector", "created"},
			}
			args := []string{"create", "service", "clusterip"}
			if tc.dry {
				args = append(args, "--dry-run")
			}
			err := s.execute(t, args...)
			if (err != nil) != (tc.failAt != 0) || len(s.calls) != tc.calls {
				t.Fatalf("got error %v and calls %v", err, s.calls)
			}
			if !slices.Contains(s.calls[0], "--dry-run=client") {
				t.Fatal("first call must never create the unmodified service")
			}
			if len(s.calls) >= 2 && (string(s.inputs[1]) != "base" || !slices.Contains(s.calls[1], "app=demo,tier=web")) {
				t.Fatal("selector stage did not use the requested labels and generated manifest")
			}
			if tc.dry && (s.out.String() != "with selector" || s.confirms != 0) {
				t.Fatal("dry run must output the updated manifest only")
			}
			if len(s.calls) == 3 && (string(s.inputs[2]) != "with selector" || s.confirms != 1) {
				t.Fatal("service creation must use the modified manifest after confirmation")
			}
		})
	}
}

func TestWizardRunShell(t *testing.T) {
	for _, tc := range []struct {
		name          string
		dry           bool
		failAt, calls int
	}{
		{"open shell", false, 0, 3},
		{"preview", true, 0, 1},
		{"failed run", false, 1, 1},
		{"failed readiness", false, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &wizardSession{
				answers: []string{"web", "alpine", "", "Never", "", "KEY=sensitive", "", "/bin/sh -c 'sleep 300'"},
				confirm: true, failAt: tc.failAt,
			}
			args := []string{"run", "-it", "-n", "dev"}
			if tc.dry {
				args = append(args, "--dry-run")
			}
			err := s.execute(t, args...)
			if (err != nil) != (tc.failAt != 0) || len(s.calls) != tc.calls {
				t.Fatalf("got error %v and calls %v", err, s.calls)
			}
			run := s.calls[0]
			if !slices.Equal(run[slices.Index(run, "--")+1:], []string{"/bin/sh", "-c", "sleep 300"}) {
				t.Fatalf("overridden command lost argument boundaries: %q", run)
			}
			if strings.Contains(s.diag.String(), "sensitive") || !slices.Contains(run, "--env=KEY=sensitive") {
				t.Fatal("environment value must only appear in kubectl arguments")
			}
			if slices.Contains(run, "--dry-run=client") != tc.dry {
				t.Fatal("unexpected dry run flag")
			}
			for i, call := range s.calls {
				if call[0] != []string{"run", "wait", "exec"}[i] || !slices.Contains(call, "dev") {
					t.Fatalf("unexpected command %q", call)
				}
			}
		})
	}
}

func TestWizardExpose(t *testing.T) {
	s := &wizardSession{
		answers: []string{"", "", "8080", "http", "NodePort", "TCP"},
		results: []string{"qa\tweb\tRunning\t{}\n", "kind: Service\n"},
	}
	if err := s.execute(t, "expose", "deployment", "-n", "qa", "--dry-run"); err != nil {
		t.Fatal(err)
	}
	if len(s.calls) != 2 || s.confirms != 0 || s.out.String() != "kind: Service\n" {
		t.Fatalf("unexpected flow: %+v", s)
	}
	order := s.calls[1]
	for _, want := range []string{"expose", "deployment", "web", "--name=web", "--port=8080", "--target-port=http", "--type=NodePort", "-n", "qa", "--dry-run=client"} {
		if !slices.Contains(order, want) {
			t.Fatalf("missing %q in %q", want, order)
		}
	}
}
