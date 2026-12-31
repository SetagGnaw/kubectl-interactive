package cli

import (
	"errors"
	"slices"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// All events are synthetic. No terminal, display or running cluster is needed.
func TestChooser(t *testing.T) {
	tests := []struct {
		name string
		keys []tcell.Key
		want []string
	}{
		{"default", []tcell.Key{tcell.KeyEnter}, []string{"alpha"}},
		{"mark two", []tcell.Key{tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter}, []string{"alpha", "beta"}},
		{"cancel", []tcell.Key{tcell.KeyEsc}, nil},
		{"unmark", []tcell.Key{tcell.KeyTab, tcell.KeyUp, tcell.KeyTab, tcell.KeyEnter}, []string{"beta"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s := testScreen(t)
			for _, k := range test.keys {
				s.InjectKey(k, 0, 0)
			}
			c := chooser{options: []string{"alpha", "beta"}, multi: true}
			got, err := c.run(s)
			if test.want == nil {
				if !errors.Is(err, ErrCanceled) {
					t.Fatalf("expected cancellation, got %v", err)
				}
			} else if err != nil || !slices.Equal(got, test.want) {
				t.Fatalf("got %v, %v, want %v", got, err, test.want)
			}
		})
	}
}

func TestEmptyFilterCannotMarkOrSubmit(t *testing.T) {
	s := testScreen(t)
	s.InjectKey(tcell.KeyRune, 'z', 0)
	s.InjectKey(tcell.KeyTab, 0, 0)
	s.InjectKey(tcell.KeyEnter, 0, 0)
	s.InjectKey(tcell.KeyCtrlU, 0, 0)
	s.InjectKey(tcell.KeyDown, 0, 0)
	s.InjectKey(tcell.KeyEnter, 0, 0)
	c := chooser{options: []string{"alpha", "beta"}, multi: true}
	got, err := c.run(s)
	if err != nil || !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestMarksSurviveQueryChange(t *testing.T) {
	s := testScreen(t)
	s.InjectKey(tcell.KeyRune, 'b', 0)
	s.InjectKey(tcell.KeyTab, 0, 0)
	s.InjectKey(tcell.KeyBackspace2, 0, 0)
	s.InjectKey(tcell.KeyRune, 'ü', 0)
	s.InjectKey(tcell.KeyTab, 0, 0)
	s.InjectKey(tcell.KeyEnter, 0, 0)
	c := chooser{options: []string{"münchen", "bristol", "tokyo"}, multi: true}
	got, err := c.run(s)
	if err != nil || !slices.Equal(got, []string{"bristol", "münchen"}) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func testScreen(t *testing.T) tcell.SimulationScreen {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	return s
}
