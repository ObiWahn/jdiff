package keyedit

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/keymap"

	"jdiff/internal/bubble"
	"jdiff/internal/geom"
	"jdiff/internal/keystest"
)

// file has numbered tables t0 … and actions x0 …: x2 goes two ways and has
// two rows, x3 reads a letter after its key, x4 has no keys.
const file = `
t0 = [
    { action = "x0", keys = ["a"], help = "h0" },
    { action = "x1", keys = ["b", "c"], help = "h1" },
    { action = "x3", keys = ["m<letter>"], help = "h3" },
]
t1 = [
    { action = "x2", keys = ["down", "up"], help = "h2" },
    { action = "x2", keys = ["j", "k"], help = "h2" },
    { action = "x4", keys = [], help = "h4" },
]
`

var spec = keymap.Spec{Tables: []string{"t0", "t1"}, TwoWay: []string{"x2"}}

func builtin(t *testing.T) *keymap.Keymap {
	t.Helper()
	km, err := keymap.Parse(file, spec)
	if err != nil {
		t.Fatal(err)
	}
	return km
}

// store is a user's file in memory, saved as keymap's SaveUser saves one; it
// records each call.
type store struct {
	builtin *keymap.Keymap
	text    string
	saves   []string // "table action rows" of each Save
	resets  int
	fail    error // Save returns it
}

func (s *store) save(table, action string, rows [][]string) (*keymap.Keymap, error) {
	s.saves = append(s.saves, table+" "+action+" "+rowsText(rows))
	if s.fail != nil {
		return nil, s.fail
	}
	text, err := keymap.SetUserRows(s.text, table, action, rows)
	if err != nil {
		return nil, err
	}
	km, problems := s.builtin.WithUser(text)
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "\n"))
	}
	s.text = text
	return km, nil
}

func (s *store) reset() (*keymap.Keymap, error) {
	s.resets++
	s.text = ""
	return s.builtin, nil
}

func rowsText(rows [][]string) string {
	var parts []string
	for _, r := range rows {
		parts = append(parts, strings.Join(r, ","))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// open returns the popup on the built-in keys with s as the user's file,
// 80x24.
func open(t *testing.T) (Model, *store) {
	t.Helper()
	km := builtin(t)
	s := &store{builtin: km}
	m := New(Config{Common: bubble.Common{Keys: keystest.DefaultView("keyedit")}, Builtin: km, Save: s.save, Reset: s.reset}, km).SetSize(geom.Size{W: 80, H: 24})
	return m, s
}

var (
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	del   = tea.KeyPressMsg{Code: tea.KeyDelete}
)

// letter is a key that types r.
func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

func press(m Model, keys ...tea.KeyPressMsg) (Model, Result) {
	r := Open
	for _, k := range keys {
		m, r = m.Update(k)
	}
	return m, r
}

// downs moves the cursor down n rows.
func downs(n int) []tea.KeyPressMsg { return slices.Repeat([]tea.KeyPressMsg{down}, n) }

// rows returns the rows of the list in View, without the frame and markers.
func rows(m Model) []string {
	var out []string
	for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if l = strings.TrimSpace(strings.TrimPrefix(strings.Trim(l, "│ "), "▶")); l != "" && !strings.ContainsAny(l, "╭╰") {
			out = append(out, l)
		}
	}
	return out
}

func keysIn(m Model, table, action string) string {
	var ks [][]string
	for _, r := range m.Keymap().RowsIn(table, action) {
		ks = append(ks, r.Keys)
	}
	return rowsText(ks)
}

// The rows with keys, table by table: the table, the keys as the file
// writes them, the help; x4 without keys is left out.
func TestRows(t *testing.T) {
	m, _ := open(t)
	want := []string{
		"t0  a          h0",
		"t0  b c        h1",
		"t0  m<letter>  h3",
		"t1  down up    h2",
		"t1  j k        h2",
	}
	if got := rows(m); !slices.Equal(got, want) {
		t.Errorf("rows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	v := ansi.Strip(m.View())
	if !strings.HasPrefix(v, "╭─ keybindings ─") || !strings.Contains(v, " ↵ set · a add · d built-in · D all built-in · esc close ─╮") {
		t.Errorf("top border: want the name and the keys\n%s", v)
	}
	if !strings.Contains(v, " * changed ─╯") {
		t.Errorf("bottom border: want what * means\n%s", v)
	}
}

// enter takes the key pressed next as the row's: Save gets the rows of its
// action, the row shows the new key and *; the model before is unchanged.
func TestSet(t *testing.T) {
	m, s := open(t)
	before := m
	m, r := press(m, enter)
	if r != Open || !m.Capturing() {
		t.Fatalf("enter: result %v, capturing %v", r, m.Capturing())
	}
	if v := ansi.Strip(m.View()); !strings.Contains(v, "x0 in t0") || !strings.Contains(v, "press the key in place of a") {
		t.Errorf("no popup asking for the key:\n%s", v)
	}
	m, r = press(m, letter('z'))
	if r != Changed || m.Capturing() {
		t.Fatalf("z: result %v, capturing %v; want Changed", r, m.Capturing())
	}
	if !slices.Equal(s.saves, []string{"t0 x0 [z]"}) || keysIn(m, "t0", "x0") != "[z]" {
		t.Errorf("saves %q, keys of x0 %s", s.saves, keysIn(m, "t0", "x0"))
	}
	if got := rows(m)[0]; got != "* t0  z          h0" {
		t.Errorf("row %q: want the new key and *", got)
	}
	if got := rows(before)[0]; got != "t0  a          h0" {
		t.Errorf("the model before changed: %q", got)
	}
}

// A two-way action takes two keys, in place of the row's, one after the
// other; the other row of the action stays.
func TestSetTwoWay(t *testing.T) {
	m, s := open(t)
	m, _ = press(m, append(downs(4), enter, letter('n'))...)
	if !m.Capturing() || !strings.Contains(ansi.Strip(m.View()), "press key 2 of 2 in place of j k") {
		t.Fatalf("after one key: want the second asked for\n%s", ansi.Strip(m.View()))
	}
	if v := ansi.Strip(m.View()); !strings.Contains(v, "n"+typedEnd) {
		t.Errorf("the key pressed is not shown:\n%s", v)
	}
	m, r := press(m, letter('p'))
	if r != Changed || keysIn(m, "t1", "x2") != "[down,up n,p]" {
		t.Errorf("result %v, keys of x2 %s, saves %q", r, keysIn(m, "t1", "x2"), s.saves)
	}
}

// a adds the key pressed after the row's; not to a two-way action, which
// says why.
func TestAdd(t *testing.T) {
	m, _ := open(t)
	m, r := press(m, down, letter('a'), letter('e'))
	if r != Changed || keysIn(m, "t0", "x1") != "[b,c,e]" {
		t.Errorf("result %v, keys of x1 %s", r, keysIn(m, "t0", "x1"))
	}
	m, _ = press(m, append(downs(2), letter('a'))...)
	if m.Capturing() || !strings.Contains(ansi.Strip(m.View()), " x2 takes two keys, one each way: ↵ sets them ─╯") {
		t.Errorf("a on x2: capturing %v\n%s", m.Capturing(), ansi.Strip(m.View()))
	}
}

// A key pressed for a row that reads a letter after its key gets <letter>
// too.
func TestLetter(t *testing.T) {
	m, _ := open(t)
	m, _ = press(m, append(downs(2), enter, letter('n'))...)
	if keysIn(m, "t0", "x3") != "[n<letter>]" {
		t.Errorf("keys of x3 %s, want n<letter>", keysIn(m, "t0", "x3"))
	}
}

// A key that would stand twice in the keys of an action is refused before
// Save.
func TestTwice(t *testing.T) {
	m, s := open(t)
	m, r := press(m, down, letter('a'), letter('b'))
	if r != Open || len(s.saves) != 0 || !strings.Contains(ansi.Strip(m.View()), " b stands twice in the keys of x1 ─╯") {
		t.Errorf("b to x1: result %v, saves %q\n%s", r, s.saves, ansi.Strip(m.View()))
	}
	m, _ = press(m, append(downs(3), enter, letter('x'), down)...)
	if len(s.saves) != 0 || !strings.Contains(ansi.Strip(m.View()), " down stands twice in the keys of x2 ─╯") {
		t.Errorf("x down to x2's second row: saves %q\n%s", s.saves, ansi.Strip(m.View()))
	}
}

// esc while keys are taken stops it, changes nothing and keeps the popup
// open; esc again closes it, q too.
func TestCancelAndClose(t *testing.T) {
	m, s := open(t)
	m, r := press(m, enter, esc)
	if r != Open || m.Capturing() || len(s.saves) != 0 {
		t.Errorf("enter esc: result %v, capturing %v, saves %q", r, m.Capturing(), s.saves)
	}
	if _, r = press(m, esc); r != Closed {
		t.Errorf("esc: result %v, want Closed", r)
	}
	if _, r = press(m, letter('q')); r != Closed {
		t.Errorf("q: result %v, want Closed", r)
	}
}

// d (or delete) gives a changed row's action the built-in keys: Save with no
// rows; on a row with them it says so.
func TestBuiltin(t *testing.T) {
	m, s := open(t)
	m, _ = press(m, letter('d'))
	if len(s.saves) != 0 || !strings.Contains(ansi.Strip(m.View()), " x0 in t0 has the built-in keys ─╯") {
		t.Errorf("d on x0: saves %q\n%s", s.saves, ansi.Strip(m.View()))
	}
	m, _ = press(m, enter, letter('z'))
	m, r := press(m, del)
	if r != Changed || s.saves[len(s.saves)-1] != "t0 x0 []" || keysIn(m, "t0", "x0") != "[a]" || strings.HasPrefix(rows(m)[0], "*") {
		t.Errorf("delete: result %v, saves %q, keys %s, row %q", r, s.saves, keysIn(m, "t0", "x0"), rows(m)[0])
	}
}

// D asks first: n keeps the keys, y gives all actions the built-in ones and
// says where the file went; without a changed row it says there is nothing
// to do.
func TestAllBuiltin(t *testing.T) {
	m, s := open(t)
	m, _ = press(m, letter('D'))
	if m.Asking() || !strings.Contains(ansi.Strip(m.View()), " all keys are the built-in ones ─╯") {
		t.Errorf("D without changes: asking %v\n%s", m.Asking(), ansi.Strip(m.View()))
	}
	m, _ = press(m, enter, letter('z'), letter('D'))
	v := ansi.Strip(m.View())
	if !m.Asking() || !strings.Contains(v, "built-in keys") || !strings.Contains(v, "move keybindings.toml to keybindings.toml.bak and use the built-in") { // the popup is as wide as its keys: the end of the question is cut with …
		t.Fatalf("D: asking %v\n%s", m.Asking(), v)
	}
	m, r := press(m, letter('x'), letter('n'))
	if r != Open || m.Asking() || s.resets != 0 || keysIn(m, "t0", "x0") != "[z]" {
		t.Errorf("x n: result %v, asking %v, resets %d, keys %s", r, m.Asking(), s.resets, keysIn(m, "t0", "x0"))
	}
	m, r = press(m, letter('D'), letter('y'))
	if r != Changed || s.resets != 1 || keysIn(m, "t0", "x0") != "[a]" {
		t.Errorf("D y: result %v, resets %d, keys %s", r, s.resets, keysIn(m, "t0", "x0"))
	}
	if !strings.Contains(ansi.Strip(m.View()), " keybindings.toml is now keybindings.toml.bak: the built-in keys apply ─╯") {
		t.Errorf("no message after D y:\n%s", ansi.Strip(m.View()))
	}
}

// What Save refuses shows in the bottom border, its first line; the keys
// stay. A message lasts until the next key.
func TestSaveRefused(t *testing.T) {
	m, s := open(t)
	m, r := press(m, enter, letter('b'))
	if r != Open || keysIn(m, "t0", "x0") != "[a]" || !strings.Contains(ansi.Strip(m.View()), " key b has two actions in t0: x0, x1 ─╯") {
		t.Errorf("b to x0: result %v, keys %s\n%s", r, keysIn(m, "t0", "x0"), ansi.Strip(m.View()))
	}
	s.fail = errors.New("cannot write\nsecond line")
	m, _ = press(m, enter, letter('z'))
	v := ansi.Strip(m.View())
	if !strings.Contains(v, " cannot write ─╯") || strings.Contains(v, "second line") {
		t.Errorf("want the error's first line:\n%s", v)
	}
	if m, _ = press(m, down); strings.Contains(ansi.Strip(m.View()), "cannot write") {
		t.Error("the message outlasts the next key")
	}
}

// Wired to keymap's SaveUser and ResetUser, the popup writes the user's
// file and moves it to .bak; Config.File names it in the texts.
func TestUserFile(t *testing.T) {
	km := builtin(t)
	path := filepath.Join(t.TempDir(), "keys.toml")
	cfg := Config{
		Common:  bubble.Common{Keys: keystest.DefaultView("keyedit")},
		Builtin: km,
		File:    "keys.toml",
		Save: func(table, action string, rows [][]string) (*keymap.Keymap, error) {
			return km.SaveUser(path, table, action, rows)
		},
		Reset: func() (*keymap.Keymap, error) { return km.ResetUser(path) },
	}
	m, r := press(New(cfg, km).SetSize(geom.Size{W: 80, H: 24}), enter, letter('z'))
	data, err := os.ReadFile(path)
	if r != Changed || err != nil || !strings.Contains(string(data), `keys = ["z"]`) {
		t.Fatalf("result %v, file %q, %v", r, data, err)
	}
	m, _ = press(m, letter('D'))
	if !strings.Contains(ansi.Strip(m.View()), "move keys.toml to keys.toml.bak") {
		t.Errorf("the question does not name the file:\n%s", ansi.Strip(m.View()))
	}
	m, _ = press(m, letter('y'))
	if _, err := os.Stat(path + ".bak"); err != nil || keysIn(m, "t0", "x0") != "[a]" {
		t.Errorf("after D y: %v, keys %s", err, keysIn(m, "t0", "x0"))
	}
}

// A popup narrower than its widest row cuts that row with …; the rows that
// fit end in spaces, and all lines are as wide as the popup.
func TestViewNarrow(t *testing.T) {
	long := strings.Repeat("long help ", 6)
	km, err := keymap.Parse(strings.Replace(file, `help = "h0"`, `help = "`+long+`"`, 1), spec)
	if err != nil {
		t.Fatal(err)
	}
	s := &store{builtin: km}
	v := ansi.Strip(New(Config{Common: bubble.Common{Keys: keystest.DefaultView("keyedit")}, Builtin: km, Save: s.save, Reset: s.reset}, km).SetSize(geom.Size{W: 40, H: 24}).View())
	ls := strings.Split(v, "\n")
	for _, l := range ls {
		if ansi.StringWidth(l) != ansi.StringWidth(ls[0]) {
			t.Errorf("line %q is %d wide, the first %d\n%s", l, ansi.StringWidth(l), ansi.StringWidth(ls[0]), v)
		}
		switch {
		case strings.Contains(l, "t0  a "):
			if !strings.HasSuffix(l, "… │") {
				t.Errorf("the long row is not cut: %q", l)
			}
		case strings.HasPrefix(l, "│") && strings.Contains(l, "…"):
			t.Errorf("a row that fits is cut: %q\n%s", l, v)
		}
	}
}

// At every height from the smallest the popup draws (its frame, the blank
// rows and one row: 5) to all rows fitting and beyond (9 fits all five),
// at a narrow and a wide width, the cursor in the middle and at the end: no
// line wider than the space, no more lines than the height, all lines as
// wide; the cursor's row in sight, also with the popup that takes keys over
// it.
func TestViewSweep(t *testing.T) {
	// What the frame adds: its borders and the blank rows around the list.
	frameH := (Model{}).frame().Layout(geom.Size{}, geom.Size{}).Outer.H
	smallest, allFit := frameH+minRows, frameH+5
	for _, w := range []int{30, 80} {
		for h := smallest; h <= allFit+2; h++ {
			m, _ := open(t)
			mid, _ := press(m.SetSize(geom.Size{W: w, H: h}), downs(2)...)
			if !strings.Contains(ansi.Strip(mid.View()), "▶   t0  m<letter>") {
				t.Errorf("%dx%d: the cursor's row in the middle is not shown\n%s", w, h, ansi.Strip(mid.View()))
			}
			m, _ = press(m.SetSize(geom.Size{W: w, H: h}), downs(4)...)
			for _, v := range []string{m.View(), func() string { c, _ := press(m, enter); return c.View() }()} {
				ls := strings.Split(ansi.Strip(v), "\n")
				if len(ls) > h {
					t.Errorf("%dx%d: %d lines", w, h, len(ls))
				}
				for _, l := range ls {
					if ansi.StringWidth(l) > w || ansi.StringWidth(l) != ansi.StringWidth(ls[0]) {
						t.Errorf("%dx%d: line %q is %d wide, the first %d", w, h, l, ansi.StringWidth(l), ansi.StringWidth(ls[0]))
					}
				}
				if !strings.HasPrefix(ls[len(ls)-1], "╰") {
					t.Errorf("%dx%d: no bottom border: %q", w, h, ls[len(ls)-1])
				}
			}
			if !strings.Contains(ansi.Strip(m.View()), "▶   t1  j k") {
				t.Errorf("%dx%d: the cursor's row is not shown\n%s", w, h, ansi.Strip(m.View()))
			}
		}
	}
}
