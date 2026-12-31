package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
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
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	fmt.Fprint(os.Stderr, label+": ")
	defer fmt.Fprintln(os.Stderr)
	return readSecret(interrupt,
		func() ([]byte, error) { return term.ReadPassword(fd) },
		func() error { return term.Restore(fd, state) })
}

// ReadPassword turns echo off and restores it only when it returns. Ctrl-C
// would end the process first, so catch it and restore the terminal here. The
// pending read is abandoned because canceling ends the program.
func readSecret(interrupt <-chan os.Signal, read func() ([]byte, error), restore func() error) (string, error) {
	type result struct {
		secret []byte
		err    error
	}
	done := make(chan result, 1)
	go func() {
		secret, err := read()
		done <- result{secret, err}
	}()
	select {
	case r := <-done:
		return string(r.secret), r.err
	case <-interrupt:
		if err := restore(); err != nil {
			return "", fmt.Errorf("restore terminal: %w", err)
		}
		return "", ErrCanceled
	}
}

func (t *terminal) Confirm(label string) (bool, error) {
	answer, err := t.Ask(label+" (y/N)", "")
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true, err
	}
	return false, err
}
