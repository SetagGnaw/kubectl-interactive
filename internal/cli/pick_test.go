package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// pickSession drives Cobra without a terminal, subprocess or cluster.
type pickSession struct {
	choices, answers []string
	confirm, empty   bool
	confirmations    int
	rows             string
	fetch            func([]byte, []string) ([]byte, error)
	runs             [][]string
	stdout, stderr   bytes.Buffer
}

func (p *pickSession) execute(args ...string) error {
	cmd := NewPick(&App{UI: p, Kube: p, Out: &p.stdout, ErrOut: &p.stderr})
	cmd.SetArgs(args)
	return cmd.Execute()
}

func (p *pickSession) Choose(label string, options []string) (string, error) {
	if len(p.choices) > 0 && slices.Contains(options, p.choices[0]) {
		next := p.choices[0]
		p.choices = p.choices[1:]
		return next, nil
	}
	if len(options) == 0 {
		return "", fmt.Errorf("no options for %s", label)
	}
	return options[0], nil
}

func (p *pickSession) Multi(_ string, options []string) ([]string, error) {
	if p.empty {
		return nil, nil
	}
	return options, nil
}

func (p *pickSession) Ask(_, fallback string) (string, error) {
	if len(p.answers) == 0 {
		return fallback, nil
	}
	next := p.answers[0]
	p.answers = p.answers[1:]
	return next, nil
}

func (p *pickSession) Secret(string) (string, error) {
	return "", errors.New("unexpected secret prompt")
}

func (p *pickSession) Confirm(string) (bool, error) {
	p.confirmations++
	return p.confirm, nil
}

func (p *pickSession) Run(args ...string) error {
	p.runs = append(p.runs, args)
	return nil
}

func (p *pickSession) Output(input []byte, args ...string) ([]byte, error) {
	if args[0] == "get" && strings.Contains(strings.Join(args, " "), ".items") {
		if p.rows != "" {
			return []byte(p.rows), nil
		}
		return []byte("qa\tweb\tRunning\t{}\n"), nil
	}
	if p.fetch != nil {
		return p.fetch(input, args)
	}
	return nil, fmt.Errorf("unexpected read: %q", args)
}

func TestPickResourceActions(t *testing.T) {
	for _, test := range []struct {
		args, choices, answers []string
		data, want             string
	}{
		{[]string{"get", "deploy", "-A", "-o", "json"}, nil, nil, "", "get deploy web -n qa -o json"},
		{[]string{"describe", "pods", "-A"}, nil, nil, "", "describe pods web -n qa"},
		{[]string{"configmap", "-A"}, nil, nil, "", "get configmaps web -n qa -o yaml"},
		{[]string{"logs", "-A", "--tail=10", "--since=2m"}, []string{"sidecar"}, nil, "app sidecar", "logs web -n qa -c sidecar -f --since=2m --tail=10"},
		{[]string{"debug", "-A", "--image=alpine"}, nil, nil, "", "debug web -n qa -it --image=alpine --profile=general -- sh"},
		{[]string{"label", "pods", "-A"}, nil, []string{"foo", "bar"}, "", "label pods web -n qa foo=bar --overwrite"},
		{[]string{"label", "pods", "-A"}, []string{"Remove", "app"}, nil, `{"app":"web"}`, "label pods web -n qa app-"},
	} {
		t.Run(test.want, func(t *testing.T) {
			p := &pickSession{confirm: true, choices: test.choices, answers: test.answers}
			p.fetch = func([]byte, []string) ([]byte, error) { return []byte(test.data), nil }
			if err := p.execute(test.args...); err != nil {
				t.Fatal(err)
			}
			if len(p.runs) != 1 || !slices.Equal(p.runs[0], strings.Fields(test.want)) {
				t.Fatalf("ran %q, want %q", p.runs, test.want)
			}
		})
	}
}

func TestPickExecPreservesArgs(t *testing.T) {
	p := new(pickSession)
	if err := p.execute("exec", "-A", "-c", "app", "--", "printf", "%s", "a b", "--help"); err != nil {
		t.Fatal(err)
	}
	want := []string{"exec", "web", "-n", "qa", "-c", "app", "-i", "-t", "--", "printf", "%s", "a b", "--help"}
	if len(p.runs) != 1 || !slices.Equal(p.runs[0], want) {
		t.Fatalf("unexpected exec %q", p.runs)
	}
}

func TestPickDelete(t *testing.T) {
	const one = "a\tone\tRunning\t{}\n"
	const two = one + "b\ttwo\tRunning\t{}\n"
	for _, test := range []struct {
		name, rows     string
		confirm, empty bool
		want           int
	}{
		{"empty", one, true, true, 0},
		{"declined", two, false, false, 0},
		{"single", one, true, false, 1},
		{"multiple", two, true, false, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := &pickSession{rows: test.rows, confirm: test.confirm, empty: test.empty}
			err := p.execute("delete", "pods", "-A")
			if (err == nil) != (test.want > 0) || len(p.runs) != test.want {
				t.Fatalf("ran %q, err=%v", p.runs, err)
			}
			if test.want > 0 && p.confirmations != 1 {
				t.Fatalf("expected a single confirmation, got %d", p.confirmations)
			}
			for i, args := range p.runs {
				want := []string{"delete pods one -n a --wait=false", "delete pods two -n b --wait=false"}[i]
				if !slices.Equal(args, strings.Fields(want)) {
					t.Fatalf("ran %q, want %q", args, want)
				}
			}
		})
	}
}

func TestPickExport(t *testing.T) {
	const rows = "one\ta\t\t{}\ntwo\tb\t\t{}\n"
	for _, fail := range []bool{false, true} {
		p := &pickSession{rows: rows}
		p.fetch = func(input []byte, args []string) ([]byte, error) {
			if args[0] == "neat" {
				if fail && string(input) == "name: b" {
					return nil, errors.New("conversion failed")
				}
				return append(input, []byte(" # clean")...), nil
			}
			return []byte("name: " + args[2]), nil
		}
		err := p.execute("export", "pods", "-A", "--neat")
		if fail {
			if err == nil || p.stdout.Len() != 0 {
				t.Fatalf("partial export %q, err=%v", p.stdout.String(), err)
			}
		} else if err != nil || p.stdout.String() != "name: a # clean\n---\nname: b # clean\n" {
			t.Fatalf("unexpected export %q, err=%v", p.stdout.String(), err)
		}
	}
}

func TestPickExportFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "my config.yaml")
	export := func(content string) error {
		p := &pickSession{fetch: func([]byte, []string) ([]byte, error) { return []byte(content), nil }}
		return p.execute("export", "pods", "-A", "-f", path)
	}
	if err := export("name: first"); err != nil {
		t.Fatal(err)
	}
	if err := export("name: second"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected refusal to overwrite, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "name: first\n" {
		t.Fatalf("file=%q, err=%v", data, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("unsafe permissions: %v, err=%v", info, err)
	}
}

func TestPickSecret(t *testing.T) {
	for _, accept := range []bool{false, true} {
		p := &pickSession{confirm: accept}
		p.fetch = func([]byte, []string) ([]byte, error) {
			if !accept {
				t.Fatal("attempted to fetch unconfirmed values")
			}
			return []byte(`{"data":{"b":"Gw==","a":"b2s="}}`), nil
		}
		err := p.execute("secret", "-A")
		if !accept && (!errors.Is(err, ErrCanceled) || p.stdout.Len() != 0) {
			t.Fatalf("declined secret, err=%v", err)
		}
		if accept && (err != nil || p.stdout.String() != "a: \"ok\"\nb: \"\\x1b\"\n") {
			t.Fatalf("secret output %q, err=%v", p.stdout.String(), err)
		}
	}
}

func TestPickCanI(t *testing.T) {
	for action, want := range map[string]string{
		"port-forward": "create pods --subresource=portforward",
		"bind":         "bind roles.rbac.authorization.k8s.io",
		"impersonate":  "impersonate users",
		"get":          "get deployments.apps",
	} {
		t.Run(action, func(t *testing.T) {
			p := &pickSession{choices: []string{action}}
			p.fetch = func(_ []byte, args []string) ([]byte, error) {
				if !slices.Equal(args, []string{"api-resources", "-o", "name", "--verbs=get"}) {
					t.Fatalf("unexpected discovery %q", args)
				}
				return []byte("deployments.apps\n"), nil
			}
			if err := p.execute("can-i", "--as=alice", "-n", "qa"); err != nil {
				t.Fatal(err)
			}
			expected := strings.Fields("auth can-i " + want + " --as=alice -n qa")
			if len(p.runs) != 1 || !slices.Equal(p.runs[0], expected) {
				t.Fatalf("ran %q, want %q", p.runs, expected)
			}
		})
	}
}

func TestPickDeclinedMutations(t *testing.T) {
	for _, command := range [][]string{{"debug", "--image=alpine"}, {"label", "pods"}} {
		p := &pickSession{answers: []string{"app", "demo"}}
		p.fetch = func([]byte, []string) ([]byte, error) { return nil, nil }
		if err := p.execute(command...); !errors.Is(err, ErrCanceled) || len(p.runs) != 0 || p.confirmations != 1 {
			t.Fatalf("%v declined: ran %q, confirmations=%d, err=%v", command, p.runs, p.confirmations, err)
		}
	}
}

func TestPickRejectsFlagAsLabelKey(t *testing.T) {
	p := &pickSession{confirm: true, answers: []string{"--all", "true"}}
	p.fetch = func([]byte, []string) ([]byte, error) { return nil, nil }
	if err := p.execute("label", "pods"); err == nil || len(p.runs) != 0 || p.confirmations != 0 {
		t.Fatalf("ran %q, err=%v", p.runs, err)
	}
}

func TestPickClusterResource(t *testing.T) {
	p := &pickSession{rows: "\tnode1\t\t{}\n"}
	p.fetch = func(_ []byte, args []string) ([]byte, error) {
		if args[0] != "api-resources" {
			t.Fatalf("unexpected call %q", args)
		}
		return []byte("nodes\n"), nil
	}
	if err := p.execute("describe", "-A"); err != nil {
		t.Fatal(err)
	}
	if len(p.runs) != 1 || !slices.Equal(p.runs[0], []string{"describe", "nodes", "node1"}) {
		t.Fatalf("unexpected cluster resource command %q", p.runs)
	}
}
