// Package cli implements the interactive kubectl plugins.
package cli

import (
	"errors"
	"io"
)

var ErrCanceled = errors.New("canceled")

// UI keeps prompts out of command output and allows headless tests.
type UI interface {
	Choose(label string, options []string) (string, error)
	Multi(label string, options []string) ([]string, error)
	Ask(label, defaultValue string) (string, error)
	Secret(label string) (string, error)
	Confirm(label string) (bool, error)
}

// Runner invokes kubectl with a fixed context and kubeconfig for this session.
// A nil input to Output leaves the subprocess disconnected from the user's tty.
type Runner interface {
	Output(input []byte, args ...string) ([]byte, error)
	Run(args ...string) error
}

type App struct {
	UI                  UI
	Kube                Runner
	Out, ErrOut         io.Writer
	Namespace           string
	AllNamespaces       bool
	Context, Kubeconfig string
	Version             string
}

type Resource struct {
	Kind, Name, Namespace string
}

func (r Resource) Scope() []string {
	if r.Namespace != "" {
		return []string{"-n", r.Namespace}
	}
	return nil
}

func (a *App) Scope() []string {
	if a.AllNamespaces {
		return []string{"-A"}
	}
	return Resource{Namespace: a.Namespace}.Scope()
}
