package cli

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/sahilm/fuzzy"
)

func (*terminal) find(title string, options []string, multi bool) ([]string, error) {
	if len(options) == 0 {
		return nil, fmt.Errorf("%s: no options available", title)
	}
	screen, err := tcell.NewScreen()
	if err != nil {
		return nil, err
	}
	if err := screen.Init(); err != nil {
		return nil, fmt.Errorf("open terminal: %w", err)
	}
	defer screen.Fini()
	c := chooser{title: title, options: options, multi: multi}
	return c.run(screen)
}

// The query can change between marks. Keep original indices, in selection
// order, independently of the visible matches.
type chooser struct {
	title   string
	options []string
	multi   bool
	query   string
	matches fuzzy.Matches
	marked  []int
	cursor  int
}

func (c *chooser) filter(query string) {
	c.query, c.cursor = query, 0
	if query != "" {
		c.matches = fuzzy.Find(query, c.options)
		return
	}
	c.matches = make(fuzzy.Matches, len(c.options))
	for i, text := range c.options {
		c.matches[i] = fuzzy.Match{Str: text, Index: i}
	}
}

func (c *chooser) complete() {
	selected := c.matches[c.cursor]
	// Action descriptions and resource details follow two or more spaces.
	name, _, _ := strings.Cut(selected.Str, "  ")
	c.filter(name)
	// A shorter row with the same prefix can rank above the selected one.
	for i, match := range c.matches {
		if match.Index == selected.Index {
			c.cursor = i
			break
		}
	}
}

func (c *chooser) run(s tcell.Screen) ([]string, error) {
	c.filter("")
	for {
		c.draw(s)
		event := s.PollEvent()
		switch e := event.(type) {
		case nil:
			return nil, ErrCanceled
		case *tcell.EventError:
			return nil, e
		case *tcell.EventResize:
			s.Sync()
		case *tcell.EventKey:
			switch e.Key() {
			case tcell.KeyEsc, tcell.KeyCtrlC, tcell.KeyCtrlD:
				return nil, ErrCanceled
			case tcell.KeyEnter:
				if len(c.marked) > 0 {
					var rows []string
					for _, idx := range c.marked {
						rows = append(rows, c.options[idx])
					}
					return rows, nil
				}
				if len(c.matches) != 0 {
					return []string{c.matches[c.cursor].Str}, nil
				}
			case tcell.KeyTab, tcell.KeyBacktab:
				if len(c.matches) == 0 {
					continue
				}
				if c.multi {
					idx := c.matches[c.cursor].Index
					if pos := slices.Index(c.marked, idx); pos < 0 {
						c.marked = append(c.marked, idx)
					} else {
						c.marked = slices.Delete(c.marked, pos, pos+1)
					}
					if e.Key() == tcell.KeyBacktab {
						c.cursor = max(0, c.cursor-1)
					} else {
						c.cursor = min(len(c.matches)-1, c.cursor+1)
					}
				} else if e.Key() == tcell.KeyTab {
					c.complete()
				}
			case tcell.KeyDown, tcell.KeyCtrlN:
				if c.cursor+1 < len(c.matches) {
					c.cursor++
				}
			case tcell.KeyUp, tcell.KeyCtrlP:
				c.cursor = max(0, c.cursor-1)
			case tcell.KeyBackspace, tcell.KeyBackspace2:
				_, n := utf8.DecodeLastRuneInString(c.query)
				c.filter(c.query[:len(c.query)-n])
			case tcell.KeyCtrlU:
				c.filter("")
			case tcell.KeyRune:
				c.filter(c.query + string(e.Rune()))
			}
		}
	}
}

func (c *chooser) draw(s tcell.Screen) {
	w, h := s.Size()
	s.Clear()
	if w < 16 || h < 5 {
		s.PutStr(0, 0, "Resize terminal")
		s.Show()
		return
	}
	title := tcell.StyleDefault.Bold(true).Foreground(tcell.ColorTeal)
	s.PutStrStyled(1, 0, c.title, title)
	const prompt = " Filter > "
	query := []rune(c.query)
	if len(query) > w-len(prompt)-1 {
		query = query[len(query)-(w-len(prompt)-1):]
	}
	s.PutStr(0, 1, prompt+string(query))
	s.ShowCursor(len(prompt)+len(query), 1)

	page := h - 4
	first := max(0, c.cursor-page+1)
	if len(c.matches) == 0 {
		s.PutStrStyled(3, 2, "No matches. Ctrl-U clears the filter.", tcell.StyleDefault.Dim(true))
	}
	for i := first; i < min(first+page, len(c.matches)); i++ {
		m := c.matches[i]
		prefix := "  "
		style := tcell.StyleDefault
		if i == c.cursor {
			prefix, style = "> ", style.Reverse(true)
		}
		if c.multi {
			if slices.Contains(c.marked, m.Index) {
				prefix += "[x] "
			} else {
				prefix += "[ ] "
			}
		}
		line := prefix + m.Str
		s.PutStrStyled(0, 2+i-first, line, style)
		for _, pos := range m.MatchedIndexes {
			x := len(prefix) + utf8.RuneCountInString(m.Str[:pos])
			if x >= w {
				break
			}
			ch, _ := utf8.DecodeRuneInString(m.Str[pos:])
			s.Put(x, 2+i-first, string(ch), style.Bold(true).Underline(true))
		}
	}
	footer := []string{fmt.Sprintf("%d/%d", len(c.matches), len(c.options))}
	if c.multi {
		footer = append(footer, fmt.Sprintf("%d marked", len(c.marked)), "Tab mark")
	} else {
		footer = append(footer, "Tab complete")
	}
	footer = append(footer, "↑↓ move", "Enter select", "Esc cancel")
	s.PutStrStyled(1, h-1, strings.Join(footer, "  ·  "), tcell.StyleDefault.Dim(true))
	s.Show()
}
