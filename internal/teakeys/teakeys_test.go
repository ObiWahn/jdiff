package teakeys

import (
	"slices"
	"testing"

	"charm.land/bubbles/v2/key"

	"jdiff/internal/keymap"
)

// file has list, a table a widget takes its keys from, and other, which has
// the same actions with other keys.
const file = `
list = [
    { action = "move", keys = ["down", "up"], help = "move" },
    { action = "move", keys = ["j", "k"], help = "move" },
    { action = "page", keys = ["pgdown"], help = "page down" },
    { action = "select", keys = ["space", "x"], label = ["select"], help = "select the row" },
    { action = "none", help = "has no keys" },
    { action = "move_entry", keys = ["ctrl+down", "ctrl+up"], help = "move the entry" },
    { action = "extend", keys = ["shift+down", "shift+up"], help = "extend" },
    { action = "cursor", keys = ["right", "left"], help = "cursor" },
    { action = "tab", keys = ["tab", "shift+tab"], help = "tab" },
    { action = "next", keys = ["ctrl+n", "ctrl+p"], help = "next" },
    { action = "mixed", keys = ["ctrl+down", "up"], help = "mixed" },
    { action = "save", keys = ["ctrl+s"], display = "^s", label = ["save"], help = "save it" },
    { action = "reorder", keys = ["ctrl+down", "ctrl+up"], display = "^↑↓", label = ["reorder"] },
]
other = [
    { action = "select", keys = ["f2"], help = "select" },
]
quiet = [
    { action = "quit", keys = ["q"], label = ["quit"], help = "quit", hidden = true },
    { action = "scroll", keys = ["down", "up"], label = ["scroll"], hidden = true },
]
`

func parse(t *testing.T) *keymap.Keymap {
	t.Helper()
	// scroll (quiet) has a pair of keys and is not listed: its keys are
	// alternatives, not one for each way.
	m, err := keymap.Parse(file, keymap.Spec{
		Tables: []string{"list", "other", "quiet"},
		TwoWay: []string{"move", "move_entry", "extend", "cursor", "tab", "next", "mixed", "reorder"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Display shows arrows, enter, space, pgdown, delete and the f keys as the
// help shows them; the rest stays as written, shift too (shift+↑, not ⇧↑).
func TestDisplay(t *testing.T) {
	for name, want := range map[string]string{
		"up": "↑", "down": "↓", "left": "←", "right": "→", "enter": "↵", "space": "spc",
		"delete": "del", "ctrl+delete": "ctrl+del", "backspace": "⌫", "ctrl+backspace": "ctrl+⌫",
		"shift+up": "shift+↑", "shift+right": "shift+→", "ctrl+up": "ctrl+↑", "ctrl+space": "ctrl+spc",
		"shift+tab": "shift+tab", "ctrl+s": "ctrl+s", "pgdown": "pgdn", "ctrl+pgdown": "ctrl+pgdn", "pgup": "pgup",
		"f5": "F5", "f12": "F12", "shift+f5": "shift+F5", "f": "f", "fx": "fx", "+": "+", "ctrl++": "ctrl++",
		"q": "q", "m<letter>": "m<letter>", "ctrl+pgdown<letter>": "ctrl+pgdn<letter>", "<": "<", "<<letter>": "<<letter>",
	} {
		if got := Display(name); got != want {
			t.Errorf("Display(%s) = %q, want %q", name, got, want)
		}
	}
}

func TestBinding(t *testing.T) {
	m := parse(t)
	fallback := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "fallback"))
	for _, c := range []struct {
		table, action string
		keys          []string
		help, desc    string
	}{
		{"list", "select", []string{"space", "x"}, "spc/x", "select"}, // the label, not the help
		{"other", "select", []string{"f2"}, "F2", ""},                 // no label: no word
		{"list", "move", []string{"down", "up", "j", "k"}, "↓/↑", ""},
		{"list", "save", []string{"ctrl+s"}, "^s", "save"}, // display, not the keys
		{"list", "missing", []string{"enter"}, "enter", "fallback"},
		{"nowhere", "select", []string{"enter"}, "enter", "fallback"},
	} {
		b := Binding(m, c.table, c.action, fallback)
		if !slices.Equal(b.Keys(), c.keys) || b.Help().Key != c.help || b.Help().Desc != c.desc {
			t.Errorf("Binding(%s, %s) = %q %+v, want %q %s %s", c.table, c.action, b.Keys(), b.Help(), c.keys, c.help, c.desc)
		}
	}
	// A key with <letter> binds the key before it; the help shows it whole.
	letters, err := keymap.Parse(`list = [{ action = "mark", keys = ["m<letter>", "'<letter>"], label = ["mark"] }]`, keymap.Spec{Tables: []string{"list"}})
	if err != nil {
		t.Fatal(err)
	}
	if b := Binding(letters, "list", "mark", fallback); !slices.Equal(b.Keys(), []string{"m", "'"}) || b.Help().Key != "m<letter>/'<letter>" {
		t.Errorf("letter keys: %q %+v, want m ' and their help whole", b.Keys(), b.Help())
	}
	if b := Binding(m, "list", "none", fallback); b.Enabled() {
		t.Errorf("a row without keys unbinds: %q", b.Keys())
	}
}

func TestTwoWay(t *testing.T) {
	m := parse(t)
	fwd := key.NewBinding(key.WithKeys("ctrl+n"), key.WithHelp("^n", "next"))
	back := key.NewBinding(key.WithKeys("ctrl+p"), key.WithHelp("^p", "prev"))
	down, up := TwoWay(m, "list", "move", fwd, back)
	if !slices.Equal(down.Keys(), []string{"down", "j"}) || down.Help() != (key.Help{Key: "↑↓"}) {
		t.Errorf("forward: %q %+v", down.Keys(), down.Help())
	}
	if !slices.Equal(up.Keys(), []string{"up", "k"}) || up.Help() != (key.Help{Key: "↑↓"}) {
		t.Errorf("back: %q %+v", up.Keys(), up.Help())
	}
	// A row with one key goes forward only, and its help is that key.
	pgdn, pgup := TwoWay(m, "list", "page", fwd, back)
	if !slices.Equal(pgdn.Keys(), []string{"pgdown"}) || pgup.Enabled() || pgdn.Help().Key != "pgdn" {
		t.Errorf("page: %q %+v, %q", pgdn.Keys(), pgdn.Help(), pgup.Keys())
	}
	// Both ways have one help: an arrow pair with the same modifier as
	// modifier+↑↓ or ←→, other pairs both keys in the row's order.
	for action, want := range map[string]string{
		"move_entry": "ctrl+↑↓", "extend": "shift+↑↓", "cursor": "←→",
		"tab": "tab/shift+tab", "next": "ctrl+n/ctrl+p", "mixed": "ctrl+↓/↑", "reorder": "^↑↓",
	} {
		f, b := TwoWay(m, "list", action, fwd, back)
		if f.Help().Key != want || b.Help().Key != want {
			t.Errorf("%s: help %q, %q, want %q", action, f.Help().Key, b.Help().Key, want)
		}
	}
	f, b := TwoWay(m, "other", "move", fwd, back)
	if !slices.Equal(f.Keys(), fwd.Keys()) || !slices.Equal(b.Keys(), back.Keys()) || f.Help() != fwd.Help() {
		t.Errorf("fallbacks: %q %q", f.Keys(), b.Keys())
	}
}

// BindingOn and TwoWayOn take the rows of the first table of the page that
// has the action; the fallbacks when none has it.
func TestOnPage(t *testing.T) {
	m, err := keymap.Parse(file, keymap.Spec{
		Tables: []string{"list", "other", "quiet"},
		Pages:  map[string][]string{"popup": {"other", "list"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "fallback"))
	if b := BindingOn(m, "popup", "select", fallback); !slices.Equal(b.Keys(), []string{"f2"}) {
		t.Errorf("select in both: %q, want other's f2", b.Keys())
	}
	if b := BindingOn(m, "popup", "save", fallback); !slices.Equal(b.Keys(), []string{"ctrl+s"}) || b.Help() != (key.Help{Key: "^s", Desc: "save"}) {
		t.Errorf("save only in list: %q %+v", b.Keys(), b.Help())
	}
	if b := BindingOn(m, "popup", "missing", fallback); !slices.Equal(b.Keys(), fallback.Keys()) {
		t.Errorf("missing: %q, want the fallback", b.Keys())
	}
	if b := BindingOn(m, "other", "save", fallback); !slices.Equal(b.Keys(), fallback.Keys()) {
		t.Errorf("save on other, its own table only: %q, want the fallback", b.Keys())
	}
	fwd := key.NewBinding(key.WithKeys("ctrl+n"))
	back := key.NewBinding(key.WithKeys("ctrl+p"))
	down, up := TwoWayOn(m, "popup", "move", fwd, back)
	if !slices.Equal(down.Keys(), []string{"down", "j"}) || !slices.Equal(up.Keys(), []string{"up", "k"}) || down.Help().Key != "↑↓" {
		t.Errorf("move in list, the second table: %q %q %+v", down.Keys(), up.Keys(), down.Help())
	}
	if f, b := TwoWayOn(m, "other", "move", fwd, back); !slices.Equal(f.Keys(), fwd.Keys()) || !slices.Equal(b.Keys(), back.Keys()) {
		t.Errorf("move on other: %q %q, want the fallbacks", f.Keys(), b.Keys())
	}
}

// Shown is a hint's keys: the first row's display, else its keys as a help
// shows them, an arrow pair with one modifier as ↑↓ or ←→; no table: the
// first table with the action.
// ViewBinding and ViewTwoWay take the rows of a KeyMapView as BindingOn and
// TwoWayOn take a page's; the zero KeyMapView gives the fallbacks.
func TestViewBindings(t *testing.T) {
	m := parse(t)
	fallback := key.NewBinding(key.WithKeys("fb"))
	fwd, back := key.NewBinding(key.WithKeys("fwd")), key.NewBinding(key.WithKeys("back"))
	p := m.View("list")
	if got, want := ViewBinding(p, "save", fallback), BindingOn(m, "list", "save", fallback); !slices.Equal(got.Keys(), want.Keys()) || got.Help() != want.Help() {
		t.Errorf("ViewBinding %v %v, want %v %v", got.Keys(), got.Help(), want.Keys(), want.Help())
	}
	if b := ViewBinding(p, "missing", fallback); !slices.Equal(b.Keys(), []string{"fb"}) {
		t.Errorf("an action the page lacks: %v, want the fallback", b.Keys())
	}
	if b := ViewBinding(keymap.KeyMapView{}, "save", fallback); !slices.Equal(b.Keys(), []string{"fb"}) {
		t.Errorf("the zero KeyMapView: %v, want the fallback", b.Keys())
	}
	down, up := ViewTwoWay(p, "move", fwd, back)
	wd, wu := TwoWayOn(m, "list", "move", fwd, back)
	if !slices.Equal(down.Keys(), wd.Keys()) || !slices.Equal(up.Keys(), wu.Keys()) {
		t.Errorf("ViewTwoWay %v %v, want %v %v", down.Keys(), up.Keys(), wd.Keys(), wu.Keys())
	}
	if f, b := ViewTwoWay(keymap.KeyMapView{}, "move", fwd, back); !slices.Equal(f.Keys(), []string{"fwd"}) || !slices.Equal(b.Keys(), []string{"back"}) {
		t.Errorf("the zero KeyMapView: %v %v, want the fallbacks", f.Keys(), b.Keys())
	}
}

// A page that names one action of a table, "quiet.quit", gives a widget the
// binding of that action only: the page's other entries come in their order,
// and an action of quiet that the page does not name is not on it.
func TestViewOfAPageEntry(t *testing.T) {
	m, err := keymap.Parse(file, keymap.Spec{
		Tables: []string{"list", "other", "quiet"},
		Pages:  map[string][]string{"popup": {"other", "quiet.quit"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := m.View("popup")
	fallback := key.NewBinding(key.WithKeys("fb"))
	for action, want := range map[string][]string{
		"select": {"f2"}, // the page's own table
		"quit":   {"q"},  // named: its keys, though the row is hidden
		"scroll": {"fb"}, // in quiet, but not named
		"move":   {"fb"}, // in list, which the page does not take
	} {
		if b := ViewBinding(p, action, fallback); !slices.Equal(b.Keys(), want) {
			t.Errorf("%s on popup: %v, want %v", action, b.Keys(), want)
		}
	}
	if f, b := ViewTwoWay(p, "scroll", fallback, fallback); !slices.Equal(f.Keys(), []string{"fb"}) || !slices.Equal(b.Keys(), []string{"fb"}) {
		t.Errorf("a two-way action the page does not name: %v %v, want the fallbacks", f.Keys(), b.Keys())
	}
}

// A hidden row keeps its keys but its binding has no help, so a hint skips it;
// Shown and a placeholder in a help text still take its keys, the help page
// lists it.
func TestHidden(t *testing.T) {
	m := parse(t)
	b := Binding(m, "quiet", "quit", key.Binding{})
	if !slices.Equal(b.Keys(), []string{"q"}) || !b.Enabled() {
		t.Errorf("hidden row: keys %q, enabled %v, want q, true", b.Keys(), b.Enabled())
	}
	if h := b.Help(); h.Key != "" || h.Desc != "" {
		t.Errorf("hidden row's help = %+v, want none", h)
	}
	down, up := TwoWay(m, "quiet", "scroll", key.Binding{}, key.Binding{})
	if !slices.Equal(down.Keys(), []string{"down"}) || !slices.Equal(up.Keys(), []string{"up"}) || down.Help().Key != "" || up.Help().Desc != "" {
		t.Errorf("hidden two-way row: %v %+v, %v %+v", down.Keys(), down.Help(), up.Keys(), up.Help())
	}
	if got := Shown(m, "quiet", "quit"); got != "q" {
		t.Errorf("Shown of a hidden row = %q, want q: the help page lists it", got)
	}
	v := ViewBinding(m.View("quiet"), "quit", key.Binding{})
	if v.Help().Key != "" || !slices.Equal(v.Keys(), []string{"q"}) {
		t.Errorf("ViewBinding of a hidden row: %v %+v", v.Keys(), v.Help())
	}
}

// Visible drops what no hint shows: a hidden row's binding, a disabled one, a
// binding with no help key; a key without words stays.
func TestVisible(t *testing.T) {
	m := parse(t)
	hidden := Binding(m, "quiet", "quit", key.Binding{})
	shown := Binding(m, "list", "select", key.Binding{})
	alone := key.NewBinding(key.WithKeys("x"), key.WithHelp("x", ""))
	off := Binding(m, "list", "select", key.Binding{})
	off.SetEnabled(false)
	got := Visible(hidden, shown, key.Binding{}, alone, off)
	if len(got) != 2 || got[0].Help().Key != shown.Help().Key || got[1].Help().Key != "x" {
		t.Errorf("Visible = %d bindings %+v, want select and x", len(got), got)
	}
	if got := Visible(); got != nil {
		t.Errorf("Visible() = %v, want none", got)
	}
}

// helpFile has a help of each kind of line: select is in two tables, the line
// of save has a display, quit is hidden and none has no keys.
const helpFile = `
list = [
    { action = "move", keys = ["down", "up"], help = "move, {select} picks" },
    { action = "select", keys = ["space", "x"], help = "select, or {save}" },
    { action = "save", keys = ["ctrl+s"], display = "^s", help = "save it" },
    { action = "quit", keys = ["q"], help = "quit", hidden = true },
    { action = "none", help = "has no keys" },
]
other = [
    { action = "select", keys = ["f2"], help = "select there, {list.select} here" },
]
help = [
    { heading = "Keys" },
    { action = "move" },
    { note = "{select} picks, {other.select} elsewhere" },
    { action = "select" },
    { table = "other", action = "select" },
    { action = "save" },
    { heading = "More", sub = true },
    { action = "quit" },
    { action = "none" },
]
`

func TestShown(t *testing.T) {
	m := parse(t)
	for _, c := range []struct{ table, action, want string }{
		{"list", "select", "spc/x"},
		{"other", "select", "F2"},
		{"", "select", "spc/x"},
		{"list", "save", "^s"},
		{"list", "move", "↑↓"},
		{"list", "move_entry", "ctrl+↑↓"},
		{"list", "tab", "tab/shift+tab"},
		{"list", "next", "ctrl+n/ctrl+p"},
		{"quiet", "scroll", "↓/↑"}, // a pair of keys, but the action is not two-way
		{"list", "none", ""},
		{"list", "missing", ""},
	} {
		if got := Shown(m, c.table, c.action); got != c.want {
			t.Errorf("Shown(%s, %s) = %q, want %q", c.table, c.action, got, c.want)
		}
	}
}

// ShownFirst looks the row up as Shown does and asks the keymap whether the
// action goes two ways.
func TestShownFirst(t *testing.T) {
	m := parse(t)
	for _, c := range []struct{ table, action, want string }{
		{"list", "select", "spc"},
		{"other", "select", "F2"},
		{"", "select", "spc"},
		{"list", "save", "^s"},
		{"list", "move", "↑↓"},
		{"list", "move_entry", "ctrl+↑↓"},
		{"list", "next", "ctrl+n/ctrl+p"}, // two-way, but no pair of names.toml: both keys
		{"quiet", "scroll", "↓"},          // not two-way: the first key
		{"list", "none", ""},
		{"list", "missing", ""},
		{"nowhere", "select", ""},
	} {
		if got := ShownFirst(m, c.table, c.action); got != c.want {
			t.Errorf("ShownFirst(%s, %s) = %q, want %q", c.table, c.action, got, c.want)
		}
	}
}

// ShownOfAction shows a row the caller holds: the second row of an action
// shows its own keys, and keys that are in no row yet go in a row of their own.
func TestShownOfAction(t *testing.T) {
	m := parse(t)
	move := m.ActionsIn("list", "move")
	for _, c := range []struct {
		name   string
		row    keymap.ActionContext
		twoWay bool
		want   string
	}{
		{"first row, two-way", move[0], true, "↑↓"},
		{"second row, two-way", move[1], true, "j/k"},
		{"pair, not two-way", keymap.ActionContext{Keys: []string{"down", "up"}}, false, "↓/↑"},
		{"pair, two-way", keymap.ActionContext{Keys: []string{"right", "left"}}, true, "←→"},
		{"pair with modifiers, two-way", keymap.ActionContext{Keys: []string{"ctrl+down", "ctrl+up"}}, true, "ctrl+↑↓"},
		{"no pair, two-way", keymap.ActionContext{Keys: []string{"ctrl+n", "ctrl+p"}}, true, "ctrl+n/ctrl+p"},
		{"several keys", keymap.ActionContext{Keys: []string{"enter", "o"}}, false, "↵/o"},
		{"one key", keymap.ActionContext{Keys: []string{"f8"}}, false, "F8"},
		{"letter", keymap.ActionContext{Keys: []string{"m<letter>"}}, false, "m<letter>"},
		{"display wins", keymap.ActionContext{Keys: []string{"ctrl+s"}, Display: "^s"}, false, "^s"},
		{"display wins, two-way", keymap.ActionContext{Keys: []string{"ctrl+down", "ctrl+up"}, Display: "^↑↓"}, true, "^↑↓"},
		{"no keys", keymap.ActionContext{}, false, ""},
		{"hidden is shown", keymap.ActionContext{Keys: []string{"g", "home"}, Hidden: true}, false, "g/home"},
	} {
		if got := ShownOfAction(c.row, c.twoWay); got != c.want {
			t.Errorf("%s: ShownOfAction(%+v, %v) = %q, want %q", c.name, c.row, c.twoWay, got, c.want)
		}
	}
}

// Lines has the line of keymap.Lines, its keys and words as the file names
// them kept, and adds the keys and the words as Shown and Text show them: a
// heading and a note have no keys, a hidden row is listed.
func TestLines(t *testing.T) {
	km, err := keymap.Parse(helpFile, keymap.Spec{Tables: []string{"list", "other"}, TwoWay: []string{"move"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		keymap.HelpLine
		keys                       []string
		text, shownKeys, shownText string
	}{
		{keymap.HelpLine{Heading: "Keys"}, nil, "Keys", "", "Keys"},
		{keymap.HelpLine{Action: "move"}, []string{"down", "up"}, "move, space x picks", "↑↓", "move, spc/x picks"},
		{keymap.HelpLine{Note: "{select} picks, {other.select} elsewhere"}, nil,
			"space x picks, f2 elsewhere", "", "spc/x picks, F2 elsewhere"},
		{keymap.HelpLine{Action: "select"}, []string{"space", "x"}, "select, or ctrl+s", "spc/x", "select, or ^s"},
		{keymap.HelpLine{Table: "other", Action: "select"}, []string{"f2"},
			"select there, space x here", "F2", "select there, spc/x here"},
		{keymap.HelpLine{Action: "save"}, []string{"ctrl+s"}, "save it", "^s", "save it"},
		{keymap.HelpLine{Heading: "More", Sub: true}, nil, "More", "", "More"},
		{keymap.HelpLine{Action: "quit"}, []string{"q"}, "quit", "q", "quit"},
		{keymap.HelpLine{Action: "none"}, nil, "has no keys", "", "has no keys"},
	}
	got := Lines(km)
	if len(got) != len(want) {
		t.Fatalf("%d lines, want %d: %+v", len(got), len(want), got)
	}
	raw := km.Lines()
	for i, w := range want {
		l := got[i]
		if l.HelpLine != w.HelpLine || !slices.Equal(l.Keys, w.keys) || l.Text != w.text ||
			l.ShownKeys != w.shownKeys || l.ShownText != w.shownText {
			t.Errorf("line %d = %+v, want %+v", i, l, w)
		}
		if l.HelpLine != raw[i].HelpLine || !slices.Equal(l.Keys, raw[i].Keys) || l.Text != raw[i].Text {
			t.Errorf("line %d changed what keymap.Lines gives: %+v, was %+v", i, l.Line, raw[i])
		}
	}
	if got := Lines(parse(t)); len(got) != 0 {
		t.Errorf("a keymap without a help has %d lines: %+v", len(got), got)
	}
}

// ShownFirst shows the row's display, else the first key, and with twoWay the
// keys as Shown shows them: a pair of names.toml once, other keys all.
func TestShownFirstOfAction(t *testing.T) {
	for _, c := range []struct {
		name   string
		row    keymap.ActionContext
		twoWay bool
		want   string
	}{
		{"one key", keymap.ActionContext{Keys: []string{"ctrl+s"}}, false, "ctrl+s"},
		{"two keys", keymap.ActionContext{Keys: []string{"enter", "o"}}, false, "↵"},
		{"two keys, two-way, no pair", keymap.ActionContext{Keys: []string{"enter", "o"}}, true, "↵/o"},
		{"space", keymap.ActionContext{Keys: []string{"space", "x"}}, false, "spc"},
		{"function key", keymap.ActionContext{Keys: []string{"f8", "f9"}}, false, "F8"},
		{"letter", keymap.ActionContext{Keys: []string{"m<letter>", "'<letter>"}}, false, "m<letter>"},
		{"pair", keymap.ActionContext{Keys: []string{"down", "up"}}, false, "↓"},
		{"pair, two-way", keymap.ActionContext{Keys: []string{"down", "up"}}, true, "↑↓"},
		{"pair of arrows, two-way", keymap.ActionContext{Keys: []string{"right", "left"}}, true, "←→"},
		{"pair with modifiers, two-way", keymap.ActionContext{Keys: []string{"ctrl+down", "ctrl+up"}}, true, "ctrl+↑↓"},
		{"no pair: modifiers differ, two-way", keymap.ActionContext{Keys: []string{"ctrl+down", "up"}}, true, "ctrl+↓/↑"},
		{"display wins", keymap.ActionContext{Keys: []string{"ctrl+s"}, Display: "^s"}, false, "^s"},
		{"display wins, two-way", keymap.ActionContext{Keys: []string{"ctrl+down", "ctrl+up"}, Display: "^↑↓"}, true, "^↑↓"},
		{"display without keys", keymap.ActionContext{Display: "any"}, false, "any"},
		{"no keys", keymap.ActionContext{}, false, ""},
		{"no keys, two-way", keymap.ActionContext{}, true, ""},
		{"hidden is shown", keymap.ActionContext{Keys: []string{"g", "home"}, Hidden: true}, false, "g"},
	} {
		if got := ShownFirstOfAction(c.row, c.twoWay); got != c.want {
			t.Errorf("%s: ShownFirstOfAction(%+v, %v) = %q, want %q", c.name, c.row, c.twoWay, got, c.want)
		}
	}
}

// Text fills placeholders with the keys as Shown shows them.
func TestText(t *testing.T) {
	m := parse(t)
	for in, want := range map[string]string{
		"{list.select}/{list.extend} select": "spc/x/shift+↑↓ select",
		"{other.select} pick":                "F2 pick",
		"{save} it":                          "^s it",
		"{list.move:1} too":                  "j/k too",
		"{list.move} {quiet.scroll}":         "↑↓ ↓/↑", // only move is two-way

		"{list.missing} gone": " gone",
	} {
		if got := Text(m, in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}
