package cli

import (
	"errors"
	"os"
	"testing"
)

func TestSecretInterruptRestoresTerminal(t *testing.T) {
	interrupt := make(chan os.Signal, 1)
	interrupt <- os.Interrupt
	release := make(chan struct{})
	defer close(release)
	restored := 0
	secret, err := readSecret(interrupt,
		func() ([]byte, error) {
			<-release // The user never presses Enter.
			return nil, nil
		},
		func() error { restored++; return nil })
	if !errors.Is(err, ErrCanceled) || secret != "" || restored != 1 {
		t.Fatalf("got %q, %v after %d restores", secret, err, restored)
	}
}

func TestSecretReturnsInput(t *testing.T) {
	failure := errors.New("read failed")
	for _, want := range []error{nil, failure} {
		secret, err := readSecret(nil,
			func() ([]byte, error) { return []byte("value"), want },
			func() error { t.Error("unexpected restore"); return nil })
		if secret != "value" || !errors.Is(err, want) {
			t.Fatalf("got %q, %v", secret, err)
		}
	}
}
