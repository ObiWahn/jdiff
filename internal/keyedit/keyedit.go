// Package keyedit is a popup that changes the keys of an application's
// keymap (internal/keymap): the rows with keys, table by table, * for a row
// whose keys the user's file changed; enter takes the keys pressed next as
// the row's (two for a two-way action), a adds one, backspace gives the row's
// action its built-in keys again, delete all of them after a y/n question. It saves through the callbacks of Config, which write the user's
// file (keymap's SaveUser and ResetUser) and return the keys that apply
// then: the popup itself writes nothing. Give it its space with SetSize and
// draw its View over the screen with the overlay package.
//
// Two keymaps are in play: the one it edits (New's second argument) and the
// page of the application's keymap its own keys come from (Config.Keys, with
// the Actions). The wiring, step by step, and what to check at startup are in
// .claude/usage/keyedit.md at the root of the repository; the examples next
// to this package run as tests.
package keyedit

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/keymap"
	"jdiff/internal/libtheme"
	"jdiff/internal/teakeys"

	"jdiff/internal/bubble"
	"jdiff/internal/geom"
	"jdiff/internal/listview"
	"jdiff/internal/overlay"
	"jdiff/internal/popup"
)

const (
	minRows      = 1 // the list shows at least one row
	defaultTitle = "keybindings"
	defaultFile  = "keybindings.toml"
	// letterKey ends a key after which the application reads a letter
	// (keymap's <letter>): a key pressed for such a row gets it too.
	letterKey = "<letter>"
	typedEnd  = "█" // after the keys pressed so far
)

// changedNote explains the * of a changed row, in the bottom border.
var changedNote = key.NewBinding(key.WithKeys("*"), key.WithHelp("*", "changed"))

// Result tells the caller what the last key did.
type Result int

const (
	Open    Result = iota // still open
	Changed               // the keys changed: take Keymap
	Closed                // Close
)

// KeyMap holds the popup's own keys; Nav moves the cursor.
type KeyMap struct {
	Set        key.Binding // takes the keys pressed next as the row's
	Add        key.Binding // takes the key pressed next after the row's
	Builtin    key.Binding // the built-in keys of the row's action in its table
	AllBuiltin key.Binding // the built-in keys of all actions, after a question
	Close      key.Binding
	Yes        key.Binding // answers the question of AllBuiltin
	No         key.Binding
	Cancel     key.Binding     // stops taking keys; while taking them, every other key is taken
	Nav        listview.KeyMap // moves the cursor
}

// Actions are the actions a popup needs of its page of the keymap: set, add,
// builtin, all_builtin and close while the list has the keyboard; yes and no at
// the question of all_builtin; capture_cancel while keys are taken (every other
// key is taken); move and page (down, up), which move the cursor. A page
// without one makes New and SetKeys panic (bubble.Need).
var Actions = []string{"set", "add", "builtin", "all_builtin", "close", "yes", "no", "capture_cancel", "move", "page"}

// MayShareKey are the sets of actions that never act together: the list has the
// keyboard, or the question is open, or keys are being taken, so esc can close
// the popup, answer no and stop taking keys. An application lists them in its
// keymap.Spec, so that the conflict check of its keymap does not report a key
// the states share; two actions of one set still conflict.
var MayShareKey = [][]string{
	{"set", "add", "builtin", "all_builtin", "close"},
	{"yes", "no"},
	{"capture_cancel"},
}

// KeyMapFrom returns the keys of the page v is a view of, which has the
// Actions: set, add, builtin, all_builtin, close; yes and no for the question;
// capture_cancel, which is Cancel; and Nav's move and page (down, up), as
// listview.KeyMapFrom. An action the page has no row of gives a binding without
// keys: New checks the page, so only a caller that builds a KeyMap by hand
// sees it.
func KeyMapFrom(v keymap.KeyMapView) KeyMap {
	none := key.Binding{}
	return KeyMap{
		Set:        teakeys.ViewBinding(v, "set", none),
		Add:        teakeys.ViewBinding(v, "add", none),
		Builtin:    teakeys.ViewBinding(v, "builtin", none),
		AllBuiltin: teakeys.ViewBinding(v, "all_builtin", none),
		Close:      teakeys.ViewBinding(v, "close", none),
		Yes:        teakeys.ViewBinding(v, "yes", none),
		No:         teakeys.ViewBinding(v, "no", none),
		Cancel:     teakeys.ViewBinding(v, "capture_cancel", none),
		Nav:        listview.KeyMapFrom(v),
	}
}

// Config is what the application gives the popup.
type Config struct {
	// Common has the popup's Title ("": keybindings) and Keys, the page of the
	// keymap its own keys are read from, with the Actions; required. Not the
	// keymap it edits, which New takes. The list is given the same page.
	bubble.Common
	// File names the user's file in the question of AllBuiltin and the
	// message after it, which say that it moves to File.bak, as
	// keymap.ResetUser does ("": keybindings.toml).
	File string
	// Builtin is the application's own keymap, read with keymap.Parse: a row
	// is changed (*) where its action has other keys in its table than here.
	Builtin *keymap.Keymap
	// Save makes rows, the keys of each row, the rows of action in table, nil
	// the built-in ones, and returns the keys that apply then, or why not:
	// Builtin.SaveUser with the user's file. The first line of its error
	// shows in the bottom border; a *keymap.ReplacedError, which SaveUser
	// returns next to the keys when it replaced a file that had a problem, is
	// no error here: the keys apply and the border says where the old file is
	// and how much was dropped. Reset gives all actions their built-in
	// keys: Builtin.ResetUser. Both must be set.
	Save  func(table, action string, rows [][]string) (*keymap.Keymap, error)
	Reset func() (*keymap.Keymap, error)
	// List is the list's look; the list's Keys are Keys. Zero:
	// listview.DefaultMarkerStyles.
	List   listview.MarkerStyles
	Styles popup.Styles // colour the frames (package popup); zero: no colours
}

// line is a row of the list: a row with keys of table, its index among the
// rows of its action there, and whether the user's file changed the keys of
// that action there.
type line struct {
	table   string
	index   int
	row     keymap.ActionContext
	changed bool
}

// lines returns the rows with keys of km, table by table, compared with
// builtin.
func lines(km, builtin *keymap.Keymap) []line {
	sameKeys := func(a, b keymap.ActionContext) bool { return slices.Equal(a.Keys, b.Keys) }
	var out []line
	for _, t := range km.Tables() {
		index := map[string]int{}
		for _, r := range km.Actions(t) {
			i := index[r.Name]
			index[r.Name]++
			if len(r.Keys) > 0 {
				changed := !slices.EqualFunc(km.ActionsIn(t, r.Name), builtin.ActionsIn(t, r.Name), sameKeys)
				out = append(out, line{t, i, r, changed})
			}
		}
	}
	return out
}

// shownKeys returns the keys of row as the rest of the application shows
// them: its display, else each key spelled, the pair of a two-way action once.
func shownKeys(km *keymap.Keymap, row keymap.ActionContext) string {
	return teakeys.ShownOfAction(row, km.TwoWay(row.Name))
}

// texts returns lines as the list shows them: * for a changed row, in the one
// column in front of its table (a blank for the others), its table, its keys as shownKeys shows them and its help, the columns aligned,
// and the width of the widest, which the popup keeps while the list scrolls
// (View pads the rows to it).
func texts(km *keymap.Keymap, lines []line) ([]string, int) {
	tableW, keysW := 0, 0
	shown := make([]string, len(lines))
	for i, l := range lines {
		shown[i] = shownKeys(km, l.row)
		tableW = max(tableW, ansi.StringWidth(l.table))
		keysW = max(keysW, ansi.StringWidth(shown[i]))
	}
	out := make([]string, len(lines))
	w := 0
	for i, l := range lines {
		mark := " "
		if l.changed {
			mark = "*"
		}
		out[i] = mark + pad(l.table, tableW) + "  " + pad(shown[i], keysW) + "  " + km.Text(l.row.Help)
		w = max(w, ansi.StringWidth(out[i]))
	}
	return out, w
}

// pad returns s with spaces after it up to w columns.
func pad(s string, w int) string { return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0)) }

// capture is a change of the keys of a line being pressed: want keys, in
// place of its keys or, with add, after them.
type capture struct {
	line    line
	add     bool
	want    int
	pressed []string
}

// Model is the open popup. Value semantics: every method returns an updated
// copy.
type Model struct {
	cfg       Config
	keys      KeyMap
	km        *keymap.Keymap
	lines     []line
	textW     int                      // the widest row of lines (texts)
	list      listview.MarkerList[int] // indices into lines
	capture   capture
	capturing bool      // keys are being taken
	asking    bool      // the question of AllBuiltin is open
	msg       string    // why the last key changed nothing, or what it did
	size      geom.Size // the space SetSize gave the popup
}

// SetKeys returns m with the popup's own keys of the page v is a view of, as
// after the user changed them (Keymap returns the keymap it edits); it panics
// when v lacks one of Actions (bubble.Need).
func (m Model) SetKeys(v keymap.KeyMapView) Model {
	bubble.Need("keyedit", v, Actions...)
	m.keys = KeyMapFrom(v)
	m.list = m.list.SetKeys(v)
	return m
}

// SetTheme returns m in the look of t, as after the user picked another
// theme.
func (m Model) SetTheme(t theme.Theme) Model {
	m.cfg.Theme = t
	return m
}

// New opens the popup on km, the keys that apply now: Builtin with the
// user's file. It panics when cfg.Keys lacks one of Actions (bubble.Need).
func New(cfg Config, km *keymap.Keymap) Model {
	bubble.Need("keyedit", cfg.Keys, Actions...)
	if cfg.List.Indent == "" {
		cfg.List = listview.DefaultMarkerStyles()
	}
	if cfg.Title == "" {
		cfg.Title = defaultTitle
	}
	if cfg.File == "" {
		cfg.File = defaultFile
	}
	m := Model{cfg: cfg, keys: KeyMapFrom(cfg.Keys), list: listview.NewMarkerList(listview.MarkerListConfig[int]{Keys: cfg.Keys, MarkerStyles: cfg.List}).Focus()}
	return m.setKeymap(km)
}

// setKeymap shows the rows of km; the cursor stays on its row number.
func (m Model) setKeymap(km *keymap.Keymap) Model {
	m.km, m.lines = km, lines(km, m.cfg.Builtin)
	all, w := texts(km, m.lines)
	m.textW = w
	idx := make([]int, len(m.lines))
	for i := range idx {
		idx[i] = i
	}
	m.list = m.list.SetItems(idx).SetRender(func(i int, _ listview.RowState) string { return all[i] })
	return m.refresh()
}

// SetSize sets the space the popup may take (frame included); the list's
// height follows from it, so call it before the first key and on resizes.
// The popup is at least as high as its frame, the blank rows and one row.
func (m Model) SetSize(size geom.Size) Model {
	m.size = size
	return m.refresh()
}

// refresh fits the list's height to the space, all rows if they fit, the
// cursor kept in sight: the space less what the frame adds, its borders and
// the blank rows around the list (the frame around no content at all).
func (m Model) refresh() Model {
	m.list = m.list.SetViewH(max(minRows, min(m.list.Len(), m.size.H-m.frame().Layout(geom.Size{}, geom.Size{}).Outer.H)))
	m.list = m.list.ScrollToVisible(m.list.Cursor())
	return m
}

// Keymap returns the keys that apply now (after Changed: the new ones).
func (m Model) Keymap() *keymap.Keymap { return m.km }

// Capturing reports whether the popup takes the keys pressed: then every
// key but Cancel is taken, so the application keeps none for itself.
func (m Model) Capturing() bool { return m.capturing }

// Asking reports whether the question of AllBuiltin is open.
func (m Model) Asking() bool { return m.asking }

// current returns the cursor's line.
func (m Model) current() (line, bool) {
	i, ok := m.list.Item(m.list.Cursor())
	if !ok {
		return line{}, false
	}
	return m.lines[i], true
}

// Update handles a key and reports what it did.
func (m Model) Update(msg tea.KeyPressMsg) (Model, Result) {
	switch {
	case m.capturing:
		return m.press(msg)
	case m.asking:
		return m.answer(msg)
	}
	k := m.keys
	m.msg = ""
	if list, ok := m.list.Navigate(msg, k.Nav); ok {
		m.list = list
		return m, Open
	}
	if key.Matches(msg, k.Close) {
		return m, Closed
	}
	l, ok := m.current()
	if !ok {
		return m, Open
	}
	twoWay := m.km.TwoWay(l.row.Name)
	switch {
	case key.Matches(msg, k.Set):
		want := 1
		if twoWay {
			want = 2
		}
		m.capture, m.capturing = capture{line: l, want: want}, true
	case key.Matches(msg, k.Add):
		if twoWay {
			m.msg = l.row.Name + " takes two keys, one each way: " + k.Set.Help().Key + " sets them"
			return m, Open
		}
		m.capture, m.capturing = capture{line: l, add: true, want: 1}, true
	case key.Matches(msg, k.Builtin):
		if !l.changed {
			m.msg = l.row.Name + " in " + l.table + " has the built-in keys"
			return m, Open
		}
		return m.save(l.table, l.row.Name, nil)
	case key.Matches(msg, k.AllBuiltin):
		if !slices.ContainsFunc(m.lines, func(l line) bool { return l.changed }) {
			m.msg = "all keys are the built-in ones"
			return m, Open
		}
		m.asking = true
	}
	return m, Open
}

// press takes msg as the next key of the capture; Cancel stops it. With all
// keys pressed, the row takes them, unless one stands twice in the rows of
// its action.
func (m Model) press(msg tea.KeyPressMsg) (Model, Result) {
	if key.Matches(msg, m.keys.Cancel) {
		m.capturing = false
		return m, Open
	}
	c := m.capture
	name := msg.String()
	if _, letter := keymap.KeyPress(c.line.row.Keys[0]); letter {
		name += letterKey
	}
	c.pressed = append(slices.Clone(c.pressed), name)
	m.capture = c
	if len(c.pressed) < c.want {
		return m, Open
	}
	m.capturing = false
	action := c.line.row.Name
	var rows [][]string
	for _, r := range m.km.ActionsIn(c.line.table, action) {
		rows = append(rows, r.Keys)
	}
	if c.add {
		rows[c.line.index] = append(slices.Clone(rows[c.line.index]), c.pressed...)
	} else {
		rows[c.line.index] = c.pressed
	}
	var seen []string
	for _, ks := range rows {
		for _, k := range ks {
			if slices.Contains(seen, k) {
				m.msg = k + " stands twice in the keys of " + action
				return m, Open
			}
			seen = append(seen, k)
		}
	}
	return m.save(c.line.table, action, rows)
}

// answer handles a key while the question of AllBuiltin is open: Yes gives
// all actions their built-in keys, No keeps them; other keys wait for an
// answer.
func (m Model) answer(msg tea.KeyPressMsg) (Model, Result) {
	k := m.keys
	switch {
	case key.Matches(msg, k.No):
		m.asking = false
	case key.Matches(msg, k.Yes):
		m.asking = false
		km, err := m.cfg.Reset()
		if err != nil {
			m.msg = firstLine(err)
			return m, Open
		}
		m = m.setKeymap(km)
		m.msg = m.cfg.File + " is now " + m.cfg.File + ".bak: the built-in keys apply"
		return m, Changed
	}
	return m, Open
}

// save makes rows the keys of action in table through Config.Save, or says
// why not. A *keymap.ReplacedError is no failure: the file had a problem, Save
// replaced it, and the keys apply; the message says where the old file is.
func (m Model) save(table, action string, rows [][]string) (Model, Result) {
	km, err := m.cfg.Save(table, action, rows)
	var replaced *keymap.ReplacedError
	switch {
	case errors.As(err, &replaced):
		m = m.setKeymap(km)
		m.msg = replacedNote(replaced)
		return m, Changed
	case err != nil:
		m.msg = firstLine(err)
		return m, Open
	}
	return m.setKeymap(km), Changed
}

// replacedNote is the message after a save that replaced the user's file: the
// name of the backup, not its path, and how much was dropped.
func replacedNote(e *keymap.ReplacedError) string {
	note := "saved; the old file is " + filepath.Base(e.Backup)
	if n := len(e.Dropped); n > 0 {
		note += fmt.Sprintf(", %d dropped", n)
	}
	return note
}

func firstLine(err error) string {
	first, _, _ := strings.Cut(err.Error(), "\n")
	return first
}

// frame is the popup's frame: its keys at the top, the note on changed rows
// at the bottom, a message in its place; a blank row above and below the
// list.
func (m Model) frame() popup.Frame {
	return popup.Frame{
		Title:    m.cfg.Title,
		Top:      []key.Binding{m.keys.Set, m.keys.Close, m.keys.Add, m.keys.Builtin, m.keys.AllBuiltin},
		Bottom:   []key.Binding{changedNote},
		Msg:      m.msg,
		Styles:   m.cfg.Styles,
		BlankTop: 1, BlankBottom: 1,
	}
}

// View renders the framed popup into the space SetSize gave it, the keys and
// a message in its borders (package popup); while it takes keys or asks, a
// smaller popup over it, at most as large as the list's.
func (m Model) View() string {
	f := m.frame()
	// As wide as the widest row and the marker before it, also while the
	// list shows others; Render cuts each line with … or pads it to that, so
	// that only a row that does not fit ends in …. The rows are those refresh
	// made fit the space (at least minRows): only the width is limited.
	body := strings.TrimSuffix(m.list.View(), "\n")
	l := f.Layout(geom.Size{W: m.textW + ansi.StringWidth(m.cfg.List.Indent), H: lipgloss.Height(body)}, geom.Size{W: m.size.W})
	out := f.Render(body, l)
	list := geom.Size{W: lipgloss.Width(out), H: lipgloss.Height(out)}
	switch {
	case m.capturing:
		return overlay.Center(out, m.captureView(list), list)
	case m.asking:
		f := popup.Frame{Title: "built-in keys", Top: []key.Binding{m.keys.Yes, m.keys.No}, Styles: m.cfg.Styles}
		question := "move " + m.cfg.File + " to " + m.cfg.File + ".bak and use the built-in keys?"
		return overlay.Center(out, f.View(question, geom.Size{W: list.W}), list)
	}
	return out
}

// captureView is the popup over the list while it takes keys, at most as
// large as limit: what to press and the keys pressed so far, centred.
func (m Model) captureView(limit geom.Size) string {
	c := m.capture
	keys := shownKeys(m.km, c.line.row)
	prompt := "press the key in place of " + keys
	switch {
	case c.add:
		prompt = "press the key to add after " + keys
	case c.want > 1:
		prompt = fmt.Sprintf("press key %d of %d in place of %s", len(c.pressed)+1, c.want, keys)
	}
	f := popup.Frame{Title: c.line.row.Name + " in " + c.line.table, Top: []key.Binding{m.keys.Cancel}, Styles: m.cfg.Styles}
	typed := shownKeys(m.km, keymap.ActionContext{Name: c.line.row.Name, Keys: c.pressed})
	body := []string{prompt, "", typed + typedEnd}
	l := f.Layout(geom.Size{W: lipgloss.Width(strings.Join(body, "\n")), H: len(body)}, geom.Size{W: limit.W})
	for i, line := range body {
		body[i] = strings.Repeat(" ", max(l.Inner.W-ansi.StringWidth(line), 0)/2) + line
	}
	return f.Render(strings.Join(body, "\n"), l)
}
