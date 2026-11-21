package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/config"
	"jdiff/internal/keys"
)

func TestHelpPopup(t *testing.T) {
	d := newTestDiff()
	h := WithHelp(config.Default(), d)
	h.Update(tea.WindowSizeMsg{Width: 80, Height: 80}) // room for all bindings
	pressRoot(h, "?")
	view := ansi.Strip(h.frame())
	for _, want := range []string{"╭─ keys ─", "Everywhere", "Commit list and file list", "Diff and flow view",
		"ctrl+spc", "next, previous commit"} {
		if !strings.Contains(view, want) {
			t.Errorf("help lacks %q:\n%s", want, view)
		}
	}
	if lines := strings.Split(view, "\n"); len(lines) != 80 {
		t.Errorf("help view has %d lines, want the screen's 80", len(lines))
	}
	// Keys do not reach the page while the popup is open.
	pressRoot(h, "j", "enter")
	if d.cursor != 0 || d.open != nil {
		t.Errorf("keys reached the file list: cursor %d open %v", d.cursor, d.open)
	}
	pressRoot(h, "esc")
	if h.open || strings.Contains(ansi.Strip(h.frame()), "╭─ keys") {
		t.Errorf("esc did not close the help")
	}
	pressRoot(h, "j")
	if d.cursor != 1 {
		t.Errorf("j after closing: cursor %d, want 1", d.cursor)
	}
}

func TestHelpScrolls(t *testing.T) {
	h := WithHelp(config.Default(), newTestDiff())
	h.Update(tea.WindowSizeMsg{Width: 80, Height: 12}) // 8 rows in the popup
	pressRoot(h, "?")
	arrow := func(row, which string) bool { return strings.HasPrefix(row, "  "+which+" ") }
	rows := popupRows(h.frame())
	if len(rows) != 8 || arrow(rows[0], "↑") || !arrow(rows[7], "↓") {
		t.Fatalf("at the top: want 8 rows, an arrow below and none above:\n%q", rows)
	}
	if strings.Contains(ansi.Strip(h.frame()), "▶") { // a text to read: no cursor, and it scrolls all the same
		t.Errorf("the help shows a cursor:\n%s", ansi.Strip(h.frame()))
	}
	top := h.frame()
	pressRoot(h, "j")
	if h.frame() == top {
		t.Errorf("the first j did not scroll the help:\n%s", ansi.Strip(top))
	}
	pressRoot(h, "k")
	if h.frame() != top {
		t.Errorf("k after j is not the top again:\n%s", ansi.Strip(h.frame()))
	}
	for range 3 { // a page is the rows the view shows
		pressRoot(h, "pgdown")
	}
	if rows = popupRows(h.frame()); !arrow(rows[0], "↑") || !arrow(rows[7], "↓") {
		t.Errorf("after pgdown: want an arrow above and one below:\n%q", rows)
	}
	for range len(h.rows) {
		pressRoot(h, "j")
	}
	if rows = popupRows(h.frame()); !arrow(rows[0], "↑") || arrow(rows[7], "↓") {
		t.Errorf("at the end: want an arrow above and none below:\n%q", rows)
	}
	for range len(h.rows) {
		pressRoot(h, "k")
	}
	if rows = popupRows(h.frame()); arrow(rows[0], "↑") || !arrow(rows[7], "↓") {
		t.Errorf("back at the top: want an arrow below and none above:\n%q", rows)
	}
}

func TestSizeGuardWhenTooSmall(t *testing.T) {
	d := newTestDiff()
	g := WithSizeGuard(d.cfg, d)
	g.Update(tea.WindowSizeMsg{Width: 15, Height: 3})
	view := g.frame()
	if v := ansi.Strip(view); !strings.Contains(v, "too small") || !strings.Contains(v, "15x3, need 20x4") {
		t.Errorf("15x3: no notice:\n%s", ansi.Strip(view))
	}
	if line := rawText(view, 15); line != "" || len(strings.Split(view, "\n")) > 3 {
		t.Errorf("15x3: the notice does not fit:\n%s", ansi.Strip(view))
	}
	// Keys are ignored, but ctrl+c quits.
	pressRoot(g, "j", "enter", "?")
	if d.cursor != 0 || d.open != nil {
		t.Errorf("keys reached the page: cursor %d, open %v", d.cursor, d.open)
	}
	if _, cmd := g.Update(keyMsg("ctrl+c")); cmd == nil {
		t.Error("ctrl+c does not quit while the terminal is too small")
	}
	// Large enough: the page again, sized while it was hidden.
	g.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if d.width != 80 || strings.Contains(ansi.Strip(g.frame()), "too small") {
		t.Errorf("80x20: page width %d:\n%s", d.width, ansi.Strip(g.frame()))
	}
	pressRoot(g, "j")
	if d.cursor != 1 {
		t.Errorf("80x20: j moved the cursor to %d, want 1", d.cursor)
	}
}

// TestNoViewOverflowsSweep draws every view in terminals of many sizes, small
// ones included, and checks that no line is wider and no screen taller than
// the terminal, which would make the terminal wrap or scroll.
func TestNoViewOverflowsSweep(t *testing.T) {
	long := func() tea.Model {
		a, b := numbered("a fairly long line of code number ", 40), numbered("a fairly long line of code number ", 40)
		b[4] = "changed and longer than before"
		return newTestFileDiff(a, b)
	}
	big := func() tea.Model { // 10000 lines: line numbers of 5 digits
		b := numbered("x", 10000)
		b[5000] = "changed"
		return newTestFileDiff(numbered("x", 10000), b)
	}
	views := []struct {
		name string
		make func() tea.Model
		keys []string
	}{
		{"diff", long, nil},
		{"diff normal", long, []string{"o", "s", "esc"}},
		{"diff wrapped", long, []string{"o", "w", "esc"}},
		{"diff normal wrapped", long, []string{"o", "s", "w", "esc", "j", "j", "j", "j", "j"}},
		{"big diff", big, []string{"]"}},
		{"big diff normal", big, []string{"o", "s", "esc", "]"}},
		{"file list", func() tea.Model { return newTestDiff() }, nil},
		{"flow", func() tea.Model { return newFlowDiff() }, []string{"f"}},
		{"flow wrapped", func() tea.Model { return newFlowDiff() }, []string{"f", "o", "w", "esc"}},
		{"commit list", func() tea.Model { l, _ := newTestLog(); return l }, nil},
		{"log flow", func() tea.Model { l, _ := newTestLog(); return l }, []string{"f", "enter"}},
		{"help", func() tea.Model { return newTestDiff() }, []string{"?"}},
		{"marks", func() tea.Model { return newMarkFileDiff() }, []string{"m", "a", "\\"}},
		{"settings", func() tea.Model { return newTestDiff() }, []string{"o"}},
	}
	sizes := []int{1, 2, 3, 4, 5, 8, 12}
	widths := []int{1, 5, 10, 15, 19, 20, 21, 25, 30, 41, 60}
	for _, v := range views {
		m := v.make()
		cfg := config.Default()
		switch p := m.(type) {
		case *FileDiff:
			cfg = p.cfg
		case *Diff:
			cfg = p.cfg
		case *Log:
			cfg = p.cfg
		}
		g := WithSizeGuard(cfg, WithHelp(cfg, WithSettings(cfg, WithMarks(cfg, m))))
		g.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
		pressRoot(g, v.keys...)
		// One view is resized through all sizes, as a terminal is.
		for _, w := range widths {
			for _, h := range sizes {
				g.Update(tea.WindowSizeMsg{Width: w, Height: h})
				view := g.frame()
				if n := len(strings.Split(view, "\n")); n > h {
					t.Errorf("%s at %dx%d: %d lines", v.name, w, h, n)
				}
				if line := rawText(view, w); line != "" {
					t.Errorf("%s at %dx%d: line too wide: %q", v.name, w, h, line)
				}
			}
		}
	}
}

// The help is a list: it shows its lines from the first row
// the arrows say, as many as the room leaves, an arrow above and below for the
// rows out of view; the rows add up to all the lines.
func TestHelpScrollSweep(t *testing.T) {
	t.Parallel() // a sweep: its own config and views, nothing shared
	// At 80 columns long lines wrap, so rows are more than lines.
	probe := WithHelp(config.Default(), newTestDiff())
	probe.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	pressRoot(probe, "?")
	n := len(probe.rows)
	if n <= len(probe.lines) {
		t.Fatalf("80 columns: %d rows of %d lines, none wrapped", n, len(probe.lines))
	}
	// The box has height-4 rows. Each of these sizes must stay: one and two
	// rows, three and four (the smallest with arrows), some, n-2, n-1 (an
	// arrow hides two rows), n (all fit exactly) and n+1.
	for _, rows := range []int{1, 2, 3, 4, 12, n - 2, n - 1, n, n + 1} {
		t.Run(fmt.Sprint("rows ", rows), func(t *testing.T) {
			t.Parallel()
			height := rows + 4
			h := WithHelp(config.Default(), newTestDiff())
			h.Update(tea.WindowSizeMsg{Width: 80, Height: height})
			pressRoot(h, "?")
			rows = min(rows, n) // room for more: the box stays at the lines' height
			if got := len(popupRows(h.frame())); got != rows {
				t.Fatalf("height %d: %d rows in the box, want %d", height, got, rows)
			}
			keys := append(slices.Repeat([]string{"j"}, n+2), slices.Repeat([]string{"k"}, n+2)...)
			for step, k := range append([]string{""}, keys...) {
				if k != "" {
					pressRoot(h, k)
				}
				got := popupRows(h.frame())
				fail := func(why string) {
					t.Fatalf("height %d, step %d: %s\n%q", height, step, why, got)
				}
				if len(got) != rows {
					fail("not a full popup")
				}
				var up, down int
				var lines []string
				for i, r := range got {
					switch {
					case strings.HasPrefix(r, "  ↑ ") && i == 0:
						fmt.Sscanf(r, "  ↑ %d more", &up)
					case strings.HasPrefix(r, "  ↓ ") && i == len(got)-1:
						fmt.Sscanf(r, "  ↓ %d more", &down)
					default:
						lines = append(lines, r)
					}
				}
				if (n <= rows) && (up > 0 || down > 0) {
					fail("arrows though all lines fit")
				}
				if rows < 3 {
					continue // below three rows the list shows the cursor's row first
				}
				if (up > 0 && up < 2) || (down > 0 && down < 2) {
					fail("an arrow for a single line")
				}
				if up+len(lines)+down != n {
					fail("the arrows and the rows shown do not add up to all the lines")
				}
				for j, r := range lines {
					if want := "  " + strings.TrimRight(ansi.Strip(h.rows[up+j]), " "); r != want {
						fail(fmt.Sprintf("row %d is not line %d: %q", j, up+j, want))
					}
				}
			}
		})
	}
}

// listIndent is the columns in front of a row of the help, the list's indent:
// the oracle of the sweep below, not read from the list.
const listIndent = 2

// TestHelpWrapsSweep checks at each width that the help shows all its words,
// wrapping what does not fit instead of cutting it. The widths go from the
// least with a column left for the words, keyW+9, up to one past all fit; 80
// and 100 must stay, where lines were cut before. The box is as wide as its
// widest row, with border and padding.
// helpBoxWidth is the width of the popup of h, borders included.
func helpBoxWidth(h *Help) int {
	return h.lp.lb.Size().W
}

// A popup opens on the key of its opener and closes on it again, as the close
// row of its table says: the help, the marks and the settings, which closes on
// both its keys; q closes a popup and does not quit.
func TestPopupsCloseOnTheirOpeners(t *testing.T) {
	cfg := config.Default()
	size := tea.WindowSizeMsg{Width: 80, Height: 40}
	h := WithHelp(cfg, newTestDiff())
	h.Update(size)
	pressRoot(h, "?")
	opened := h.open
	pressRoot(h, "?")
	if !opened || h.open {
		t.Errorf("help: open after ? %v, after ? again %v; want true, false", opened, h.open)
	}
	m := WithMarks(cfg, newTestDiff())
	m.Update(size)
	pressRoot(m, "\\")
	opened = m.open
	pressRoot(m, "\\")
	if !opened || m.open {
		t.Errorf("marks: open after \\ %v, after \\ again %v; want true, false", opened, m.open)
	}
	s := WithSettings(cfg, newTestDiff())
	s.Update(size)
	for _, k := range []string{"o", "q", "esc"} {
		s.Update(askSettingsMsg{})
		if !s.open {
			t.Fatalf("%s: the settings did not open", k)
		}
		if pressRoot(s, k); s.open {
			t.Errorf("%s did not close the settings", k)
		}
	}
}

func TestHelpWrapsSweep(t *testing.T) {
	t.Parallel()
	probe := WithHelp(config.Default(), newTestDiff())
	probe.Update(tea.WindowSizeMsg{Width: 1000, Height: 20})
	pressRoot(probe, "?")
	fits, keyW := helpBoxWidth(probe), 0
	for _, b := range probe.lines {
		keyW = max(keyW, ansi.StringWidth(b.shown))
	}
	noSpace := func(s string) string { return strings.Join(strings.Fields(s), "") }
	for width := keyW + 9 + listIndent; width <= fits+1; width++ { // the list indents the rows
		t.Run(fmt.Sprint("width ", width), func(t *testing.T) {
			t.Parallel()
			h := WithHelp(config.Default(), newTestDiff())
			h.Update(tea.WindowSizeMsg{Width: width, Height: 20})
			pressRoot(h, "?")
			h.Update(tea.WindowSizeMsg{Width: width, Height: len(h.rows) + 4}) // all rows fit
			got := popupRows(h.frame())
			if len(got) != len(h.rows) {
				t.Fatalf("%d rows shown of %d", len(got), len(h.rows))
			}
			if wrapped := len(h.rows) > len(h.lines); wrapped != (width < fits) {
				t.Errorf("%d rows of %d lines in a box %d wide, all fit from %d", len(h.rows), len(h.lines), helpBoxWidth(h), fits)
			}
			rowW := 0
			for _, r := range got {
				rowW = max(rowW, ansi.StringWidth(r))
			}
			if helpBoxWidth(h) != rowW+4 {
				t.Errorf("box %d wide for rows up to %d wide", helpBoxWidth(h), rowW)
			}
			text := noSpace(strings.Join(got, " "))
			if strings.Contains(text, "…") {
				t.Errorf("a line is cut:\n%s", strings.Join(got, "\n"))
			}
			for _, b := range h.lines {
				if want := noSpace(b.shown + b.what); !strings.Contains(text, want) {
					t.Errorf("lacks %q %q:\n%s", b.shown, b.what, strings.Join(got, "\n"))
				}
			}
		})
	}
}

// The help names the key of every setting.
func TestHelpListsSettings(t *testing.T) {
	for _, o := range settingOptions(keys.Builtin()) {
		if !slices.ContainsFunc(helpLines(keys.Builtin()), func(b binding) bool { return b.key == o.key }) {
			t.Errorf("the help has no line for %s: %s", o.key, o.what)
		}
	}
}

// The help popup holds its box: a change of keys reaches its border with
// keysChangedMsg, not before.
func TestHelpBoxGetsNewKeys(t *testing.T) {
	cfg := config.Default()
	h := WithHelp(cfg, newTestDiff())
	h.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	pressRoot(h, "?")
	km, problems := keys.Builtin().WithUser("help_popup = [\n    { action = \"close\", keys = [\"x\"] },\n]\n")
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	cfg.Keys = &keys.Map{Keymap: km}
	if v := ansi.Strip(h.frame()); !strings.Contains(v, "esc/q/? close") {
		t.Errorf("before the message the box keeps its keys:\n%s", v)
	}
	h.Update(keysChangedMsg{})
	if v := ansi.Strip(h.frame()); !strings.Contains(v, "x close") || strings.Contains(v, "esc/q/? close") {
		t.Errorf("after the message the border shows the new keys:\n%s", v)
	}
}
