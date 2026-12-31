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
		{"mark backward", []tcell.Key{tcell.KeyDown, tcell.KeyBacktab, tcell.KeyTab, tcell.KeyEnter}, []string{"beta", "alpha"}},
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

func TestTabCompletesHighlightedName(t *testing.T) {
	s := testScreen(t)
	s.InjectKey(tcell.KeyDown, 0, 0)
	s.InjectKey(tcell.KeyTab, 0, 0)
	s.InjectKey(tcell.KeyEnter, 0, 0)
	s.InjectKey(tcell.KeyEsc, 0, 0)
	const row = "demo/web  Running  app=web"
	c := chooser{options: []string{"demo/web-2", row}}
	got, err := c.run(s)
	if err != nil || c.query != "demo/web" || !slices.Equal(got, []string{row}) {
		t.Fatalf("filter %q, got %q, %v", c.query, got, err)
	}
}

func TestTabLeavesFilterEditable(t *testing.T) {
	s := testScreen(t)
	s.InjectKey(tcell.KeyRune, 'd', 0)
	s.InjectKey(tcell.KeyRune, 'p', 0)
	s.InjectKey(tcell.KeyTab, 0, 0)
	s.InjectKey(tcell.KeyBackspace2, 0, 0)
	s.InjectKey(tcell.KeyEsc, 0, 0)
	c := chooser{options: []string{"service", "deployment"}}
	got, err := c.run(s)
	if !errors.Is(err, ErrCanceled) || c.query != "deploymen" {
		t.Fatalf("filter %q, got %q, %v", c.query, got, err)
	}
}

func TestEmptyFilterCannotMarkOrSubmit(t *testing.T) {
	for _, multi := range []bool{false, true} {
		s := testScreen(t)
		s.InjectKey(tcell.KeyRune, 'z', 0)
		s.InjectKey(tcell.KeyTab, 0, 0)
		s.InjectKey(tcell.KeyEnter, 0, 0)
		s.InjectKey(tcell.KeyCtrlU, 0, 0)
		s.InjectKey(tcell.KeyDown, 0, 0)
		s.InjectKey(tcell.KeyEnter, 0, 0)
		c := chooser{options: []string{"alpha", "beta"}, multi: multi}
		got, err := c.run(s)
		if err != nil || !slices.Equal(got, []string{"beta"}) {
			t.Fatalf("multi=%t: got %q, %v", multi, got, err)
		}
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
