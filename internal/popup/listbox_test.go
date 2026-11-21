package popup

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/keymap"

	"jdiff/internal/geom"
	"jdiff/internal/listview"
)

// listBoxFile is a page lb: the list's move and page, and the box's actions.
const listBoxFile = `
lb = [
    { action = "move", keys = ["down", "up"], label = ["move"] },
    { action = "page", keys = ["pgdown", "pgup"], label = ["page"] },
    { action = "jump", keys = ["enter"], label = ["jump"] },
    { action = "close", keys = ["esc"], label = ["close"] },
    { action = "history", keys = ["h"], label = ["history"] },
]
`

func listBoxKeys(t *testing.T) *keymap.Keymap {
	t.Helper()
	km, err := keymap.Parse(listBoxFile, keymap.Spec{Tables: []string{"lb"}, TwoWay: []string{"move", "page"}})
	if err != nil {
		t.Fatal(err)
	}
	return km
}

// numbered returns n rows of different widths, so that the widest is not the
// first or the last: "r00", "r01 .", "r02 ..", …
func numbered(n int) []string {
	var rows []string
	for i := range n {
		rows = append(rows, fmt.Sprintf("r%02d %s", i, strings.Repeat(".", (i*7)%5)))
	}
	return rows
}

// wide returns n rows whose widths differ by more than the borders' text needs
// (the widest is neither the first nor the last), so that the width of the box is
// the rows' and not the title's and keys'.
func wide(n int) []string {
	var rows []string
	for i := range n {
		rows = append(rows, fmt.Sprintf("r%02d %s", i, strings.Repeat(".", ((i*7)%5)*8)))
	}
	return rows
}

func listBoxCfg(km *keymap.Keymap) ListBoxConfig[string] {
	lc := listview.DefaultScrollListConfig[string]()
	lc.Keys, lc.Title = km.View("lb"), "Rows"
	lc.Cursor = listview.MarkerConfig{Glyph: "> "}
	lc.Indicators = listview.Indicators{
		Above: func(n int) string { return fmt.Sprintf("  ↑ %d more", n) },
		Below: func(n int) string { return fmt.Sprintf("  ↓ %d more", n) },
	}
	return ListBoxConfig[string]{
		ScrollListConfig: lc,
		Box:              Config{TopActions: []string{"jump", "close"}, BottomActions: []string{"move"}, Styles: DefaultStyles()},
		Empty:            "nothing here",
	}
}

func newListBox(t *testing.T, n int, room geom.Size) ListBox[string] {
	t.Helper()
	return NewListBox(listBoxCfg(listBoxKeys(t))).SetItems(numbered(n)).SetRoom(room)
}

func press(b ListBox[string], codes ...rune) ListBox[string] {
	for _, c := range codes {
		b, _ = b.Update(tea.KeyPressMsg{Code: c})
	}
	return b
}

// The list sits in the box: the title and the keys of the box's actions in the
// borders, a cursor in front of its row, the box as wide as the widest row.
func TestListBox(t *testing.T) {
	b := newListBox(t, 3, geom.Size{W: 60, H: 10})
	got := ansi.Strip(b.View())
	want := strings.Join([]string{
		"╭─ Rows ─ ↵ jump · esc close ─╮",
		"│ > r00                       │",
		"│   r01 ..                    │",
		"│   r02 ....                  │",
		"╰─────────────────── ↑↓ move ─╯",
	}, "\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Rows that fit are the rows of the box's own frame: the blank rows stay and
// take room from the list, which then scrolls (7 rows do not fit between two
// blank rows in a room of 10, 6 do).
func TestListBoxRowsThatFitCountTheFrame(t *testing.T) {
	cfg := listBoxCfg(listBoxKeys(t))
	cfg.Box.BlankTop, cfg.Box.BlankBottom = 1, 1
	view := func(n int) string {
		return ansi.Strip(NewListBox(cfg).SetItems(numbered(n)).SetRoom(geom.Size{W: 60, H: 10}).View())
	}
	six := strings.Join([]string{
		"╭─ Rows ─ ↵ jump · esc close ─╮",
		"│                             │",
		"│ > r00                       │",
		"│   r01 ..                    │",
		"│   r02 ....                  │",
		"│   r03 .                     │",
		"│   r04 ...                   │",
		"│   r05                       │",
		"│                             │",
		"╰─────────────────── ↑↓ move ─╯",
	}, "\n")
	if got := view(6); got != six {
		t.Errorf("6 rows:\n%s\nwant\n%s", got, six)
	}
	seven := strings.Replace(six, "│   r05                       │", "│   ↓ 2 more                  │", 1)
	if got := view(7); got != seven {
		t.Errorf("7 rows:\n%s\nwant\n%s", got, seven)
	}
}

// Whatever the room and the number of rows: the box is never higher or wider
// than the room, it keeps its width while the list scrolls from the first row
// to the last and back, an arrow shows exactly when rows are hidden, and the
// row with the cursor is always in view.
func TestListBoxSweep(t *testing.T) {
	km := listBoxKeys(t)
	for h := 3; h <= 12; h++ {
		for n := 0; n <= 14; n++ {
			b := NewListBox(listBoxCfg(km)).SetItems(wide(n)).SetRoom(geom.Size{W: 60, H: h})
			width := lipgloss.Width(b.View())
			if want := len("r02 ") + 32 + len("> ") + 4; n > 4 && width != want { // the widest row of all, the cursor, the borders and a space each side
				t.Fatalf("h=%d n=%d: the box is %d wide, want %d, that of the widest row of all:\n%s", h, n, width, want, ansi.Strip(b.View()))
			}
			check := func(step string) {
				v := b.View()
				if lipgloss.Height(v) > h || lipgloss.Width(v) > 60 {
					t.Fatalf("h=%d n=%d %s: the box is %dx%d in 60x%d:\n%s", h, n, step, lipgloss.Width(v), lipgloss.Height(v), h, ansi.Strip(v))
				}
				if lipgloss.Width(v) != width {
					t.Fatalf("h=%d n=%d %s: the width changed from %d to %d:\n%s", h, n, step, width, lipgloss.Width(v), ansi.Strip(v))
				}
				if n > 0 && h >= 5 && !strings.Contains(ansi.Strip(v), fmt.Sprintf("r%02d", b.Cursor())) {
					t.Fatalf("h=%d n=%d %s: the cursor row %d is not in view:\n%s", h, n, step, b.Cursor(), ansi.Strip(v))
				}
				rows := h - 2 // the borders; below three rows the list has no room for an arrow between rows
				if hidden := n > rows; rows >= 3 && hidden != strings.Contains(ansi.Strip(v), "more") {
					t.Fatalf("h=%d n=%d %s: arrows %v with %d rows in %d lines:\n%s", h, n, step, !hidden, n, rows, ansi.Strip(v))
				}
			}
			check("top")
			for range n {
				b = press(b, tea.KeyDown)
				check("down")
			}
			for range n {
				b = press(b, tea.KeyUp)
				check("up")
			}
		}
	}
}

// An empty list draws the text in the Hint style, the box at least
// EmptyWidth wide.
func TestListBoxEmpty(t *testing.T) {
	cfg := listBoxCfg(listBoxKeys(t))
	b := NewListBox(cfg).SetRoom(geom.Size{W: 60, H: 10})
	got := ansi.Strip(b.View())
	if lines := strings.Split(got, "\n"); len(lines) != 3 || !strings.HasPrefix(lines[1], "│ nothing here ") {
		t.Errorf("empty:\n%s", got)
	}
	cfg.EmptyWidth = 40
	wide := NewListBox(cfg).SetRoom(geom.Size{W: 60, H: 10})
	if w := lipgloss.Width(wide.View()); w != 44 { // the text padded to 40, the borders and a space each side
		t.Errorf("EmptyWidth 40: the box is %d wide, want 44:\n%s", w, ansi.Strip(wide.View()))
	}
	if filled := wide.SetItems(numbered(2)); strings.Contains(ansi.Strip(filled.View()), "nothing") {
		t.Errorf("rows given: the empty text is still there:\n%s", ansi.Strip(filled.View()))
	}
}

// After the user changed the keys, SetKeys reaches the list (the key that
// moves) and the borders (the key shown).
func TestListBoxSetKeys(t *testing.T) {
	km := listBoxKeys(t)
	b := newListBox(t, 5, geom.Size{W: 60, H: 10})
	user, problems := km.WithUser(`lb = [{ action = "move", keys = ["j", "k"] }, { action = "jump", keys = ["x"] }]`)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	b = b.SetKeys(user.View("lb"))
	if got := press(b, 'j').Cursor(); got != 1 {
		t.Errorf("j after SetKeys: cursor %d, want 1", got)
	}
	if got := press(b, tea.KeyDown).Cursor(); got != 0 {
		t.Errorf("down after SetKeys moved the cursor to %d: the list kept its old keys", got)
	}
	if v := ansi.Strip(b.View()); !strings.Contains(v, "x jump") || strings.Contains(v, "↵ jump") {
		t.Errorf("the border after SetKeys:\n%s", v)
	}
	if msg := func() (m string) {
		defer func() {
			if r := recover(); r != nil {
				m = r.(string)
			}
		}()
		b.SetKeys(keymap.KeyMapView{})
		return ""
	}(); !strings.Contains(msg, "popup") {
		t.Errorf("SetKeys without a page: panic %q", msg)
	}
}

// A message takes the bottom keys' place and does not grow the box past the
// room; the box returns to its width when it goes.
func TestListBoxMessage(t *testing.T) {
	b := newListBox(t, 3, geom.Size{W: 40, H: 10})
	plain := lipgloss.Width(b.View())
	long := b.SetMsg(strings.Repeat("a long message ", 6))
	if v := long.View(); lipgloss.Width(v) > 40 || !strings.Contains(ansi.Strip(v), "a long") {
		t.Errorf("a long message: %d wide in 40:\n%s", lipgloss.Width(v), ansi.Strip(v))
	}
	if v := long.ClearMsg().View(); lipgloss.Width(v) != plain || !strings.Contains(ansi.Strip(v), "↑↓ move") {
		t.Errorf("after ClearMsg the box is %d wide, want %d:\n%s", lipgloss.Width(v), plain, ansi.Strip(v))
	}
}

// HideCursor makes the list a text: no cursor, and move scrolls the window at
// once, with the width kept.
func TestListBoxHideCursor(t *testing.T) {
	cfg := listBoxCfg(listBoxKeys(t))
	cfg.HideCursor = true
	b := NewListBox(cfg).SetItems(numbered(20)).SetRoom(geom.Size{W: 40, H: 8})
	first, width := b.View(), lipgloss.Width(b.View())
	if strings.Contains(ansi.Strip(first), "> ") {
		t.Errorf("a cursor is drawn:\n%s", ansi.Strip(first))
	}
	b = press(b, tea.KeyDown)
	if v := b.View(); v == first || lipgloss.Width(v) != width || !strings.Contains(ansi.Strip(v), "↑ 2 more") {
		t.Errorf("the first move must scroll the text, keeping the width:\n%s", ansi.Strip(v))
	}
}

// The box's States work as for a Box: a hint the application hides is gone from
// the border of a held list box, and the box is narrower.
func TestListBoxStates(t *testing.T) {
	has := false
	cfg := listBoxCfg(listBoxKeys(t))
	cfg.Box.TopActions = []string{"jump", "history", "close"}
	cfg.Box.States = map[string]ActionState{"history": {Applies: func() bool { return has }}}
	b := NewListBox(cfg).SetItems(numbered(3)).SetRoom(geom.Size{W: 60, H: 10})
	if v := ansi.Strip(b.View()); strings.Contains(v, "history") {
		t.Errorf("hidden hint shown:\n%s", v)
	}
	has = true
	if v := ansi.Strip(b.View()); !strings.Contains(v, "h history") {
		t.Errorf("the hint did not come back on the held box:\n%s", v)
	}
	if v := ansi.Strip(b.SetState("history", ActionState{Applies: func() bool { return false }}).View()); strings.Contains(v, "history") {
		t.Errorf("SetState did not hide the hint:\n%s", v)
	}
}

// A list box names a page that has what both need: a page without move makes
// NewListBox panic naming it, one without a box action does too.
func TestListBoxNeedsItsActions(t *testing.T) {
	panics := func(f func()) (msg string) {
		defer func() {
			if r := recover(); r != nil {
				msg = r.(string)
			}
		}()
		f()
		return ""
	}
	cfg := listBoxCfg(listBoxKeys(t))
	cfg.Box.TopActions = []string{"jump", "nope"}
	if msg := panics(func() { NewListBox(cfg) }); !strings.Contains(msg, "nope") {
		t.Errorf("a box action the page lacks: panic %q", msg)
	}
	cfg = listBoxCfg(listBoxKeys(t))
	km, err := keymap.Parse(`lb = [{ action = "jump", keys = ["enter"] }, { action = "close", keys = ["esc"] }]`, keymap.Spec{Tables: []string{"lb"}})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Keys = km.View("lb")
	if msg := panics(func() { NewListBox(cfg) }); !strings.Contains(msg, "move") {
		t.Errorf("a page without the list's keys: panic %q", msg)
	}
}

// listBoxVariants are the looks a row's width depends on: the marker in front
// of the rows is the cursor's glyph or the indent, the wider of the two, and
// only the indent while the cursor is hidden.
func listBoxVariants(t *testing.T) map[string]ListBoxConfig[string] {
	t.Helper()
	km := listBoxKeys(t)
	narrow := listBoxCfg(km)
	wideCursor := listBoxCfg(km)
	wideCursor.Cursor = listview.MarkerConfig{Glyph: ">>> "}
	wideCursor.Indent = "    "
	hidden := listBoxCfg(km)
	hidden.HideCursor = true
	hidden.Indent = "   "
	return map[string]ListBoxConfig[string]{"narrow cursor": narrow, "wide cursor": wideCursor, "hidden cursor": hidden}
}

// Reset puts the list on its first row again, whatever the room, with the
// cursor and with a text to scroll: the view is the one of a list never moved,
// and the cursor is row 0.
func TestListBoxReset(t *testing.T) {
	for name, cfg := range listBoxVariants(t) {
		for _, h := range []int{3, 5, 8, 30} { // from a box with one row up to all rows fit
			t.Run(fmt.Sprint(name, " height ", h), func(t *testing.T) {
				fresh := NewListBox(cfg).SetItems(numbered(20)).SetRoom(geom.Size{W: 40, H: h})
				b := fresh
				for range 12 {
					b = press(b, tea.KeyDown)
				}
				b = press(b, tea.KeyPgDown, tea.KeyPgDown)
				if h < 22 && b.View() == fresh.View() {
					t.Fatalf("the list did not move:\n%s", ansi.Strip(b.View()))
				}
				b = b.Reset()
				if b.Cursor() != 0 || b.View() != fresh.View() {
					t.Errorf("after Reset: cursor %d, view\n%s\nwant\n%s", b.Cursor(), ansi.Strip(b.View()), ansi.Strip(fresh.View()))
				}
				if b = press(b, tea.KeyDown); b.View() == fresh.View() && h < 22 {
					t.Errorf("a key after Reset does not move the list")
				}
			})
		}
	}
}

// RowWidth is what a row's text may have in a box of the width given: a row of
// that width shows whole and fills the box, one column more is cut, with the
// frame's columns and the marker counted, for each look of the marker. A box
// too narrow for any text has 0.
func TestListBoxRowWidth(t *testing.T) {
	const outer = 40
	for name, cfg := range listBoxVariants(t) {
		t.Run(name, func(t *testing.T) {
			b := NewListBox(cfg).SetRoom(geom.Size{W: outer, H: 10})
			w := b.RowWidth(outer)
			if w <= 0 || w >= outer {
				t.Fatalf("RowWidth(%d) = %d", outer, w)
			}
			whole := strings.Repeat("x", w)
			view := b.SetItems([]string{whole, "y"}).View()
			if got := lipgloss.Width(strings.SplitN(view, "\n", 2)[0]); got != outer || !strings.Contains(ansi.Strip(view), whole) || strings.Contains(view, "…") {
				t.Errorf("a row of %d columns: box %d wide, want %d, whole and not cut:\n%s", w, got, outer, ansi.Strip(view))
			}
			view = b.SetItems([]string{whole + "x", "y"}).View()
			if got := lipgloss.Width(strings.SplitN(view, "\n", 2)[0]); got != outer || !strings.Contains(view, "…") {
				t.Errorf("a row of %d columns: box %d wide, want %d and cut:\n%s", w+1, got, outer, ansi.Strip(view))
			}
			if got := b.RowWidth(3); got != 0 {
				t.Errorf("RowWidth(3) = %d, want 0", got)
			}
		})
	}
}

// A BlankTop and a BlankBottom are rows, not columns: they leave the width of a
// row as it is.
func TestListBoxRowWidthIgnoresBlankRows(t *testing.T) {
	cfg := listBoxCfg(listBoxKeys(t))
	plain := NewListBox(cfg).RowWidth(40)
	cfg.Box.BlankTop, cfg.Box.BlankBottom = 1, 1
	if got := NewListBox(cfg).RowWidth(40); got != plain {
		t.Errorf("with blank rows %d, without %d", got, plain)
	}
}

// Size is the size of what View draws, for no rows, a few, more than fit, a
// message and a cursor that is hidden, in rooms too small for all.
func TestListBoxSize(t *testing.T) {
	drawn := func(b ListBox[string]) geom.Size {
		lines := strings.Split(b.View(), "\n")
		return geom.Size{W: lipgloss.Width(lines[0]), H: len(lines)}
	}
	for name, cfg := range listBoxVariants(t) {
		for _, n := range []int{0, 1, 3, 20} {
			for _, room := range []geom.Size{{W: 60, H: 10}, {W: 30, H: 5}, {W: 12, H: 3}} {
				t.Run(fmt.Sprint(name, " ", n, " rows in ", room), func(t *testing.T) {
					b := NewListBox(cfg).SetItems(wide(n)).SetRoom(room)
					if got, want := b.Size(), drawn(b); got != want {
						t.Errorf("Size %v, View draws %v:\n%s", got, want, ansi.Strip(b.View()))
					}
					if got, want := b.SetMsg("saved").Size(), drawn(b.SetMsg("saved")); got != want {
						t.Errorf("with a message: Size %v, View draws %v", got, want)
					}
					if got := b.Size(); got.W > room.W || got.H > room.H {
						t.Errorf("Size %v is more than the room %v", got, room)
					}
				})
			}
		}
	}
}
