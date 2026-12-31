package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

type terminal struct{}

func (t *terminal) Choose(label string, options []string) (string, error) {
	picked, err := t.find(label, options, false)
	if err != nil {
		return "", err
	}
	return picked[0], nil
}

func (t *terminal) Multi(label string, options []string) ([]string, error) {
	return t.find(label, options, true)
}

func (t *terminal) Ask(label, defaultValue string) (string, error) {
	if defaultValue != "" {
		label += " [" + defaultValue + "]"
	}
	fmt.Fprint(os.Stderr, label+": ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if errors.Is(err, io.EOF) {
		return "", ErrCanceled
	}
	if err != nil {
		return "", err
	}
	answer := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if answer == "" {
		return defaultValue, nil
	}
	return answer, nil
}

func (t *terminal) Secret(label string) (string, error) {
	fmt.Fprint(os.Stderr, label+": ")
	secret, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return string(secret), err
}

func (t *terminal) Confirm(label string) (bool, error) {
	answer, err := t.Ask(label+" (y/N)", "")
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true, err
	}
	return false, err
}
