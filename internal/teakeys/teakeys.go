// Package teakeys turns the rows of a keymap into the key.Binding of Bubble
// Tea's bubbles, so that a widget with a KeyMap of bindings takes its keys
// from the table its application names. It is a module of its own, so that
// keymap does not depend on Bubble Tea.
//
// The file names keys as Bubble Tea does (tea.KeyPressMsg.String(): pgdown,
// f1, ctrl+pgdown); a binding takes them as written. Shown and its relatives
// only change how a help shows them, by names.toml, embedded in this package:
// the one place for those texts, the same for every application.
//
// Which function for which task (a binding, one key of a row, all its keys, a
// help page) is in .claude/usage/teakeys.md at the root of the repository;
// the examples next to this package run as tests. A program that draws a key
// calls this package and does not write the key's text itself.
package teakeys

import (
	"strings"

	"charm.land/bubbles/v2/key"

	"jdiff/internal/keymap"
)

// split returns the modifiers of a key written as name, with their last +,
// and the key itself; the key + stays whole.
func split(name string) (mods, base string) {
	if i := strings.LastIndex(name[:max(len(name)-1, 0)], "+"); i >= 0 {
		return name[:i+1], name[i+1:]
	}
	return "", name
}

// Display returns a key written as name in a file as a help shows it, by
// names.toml: the arrows ↑↓←→, enter ↵, space spc, pgdown pgdn, delete del, f1
// F1; the rest stays, the modifiers too (shift+↑, not ⇧↑), and <letter> after
// the key (m<letter>).
//
// Deprecated: how a key shows is a detail of Shown, ShownFirst, ShownOfAction
// and ShownFirstOfAction, and a caller does not spell keys itself. A key of an
// action goes through the first two; a key that is in no row goes through
// ShownOfAction(keymap.ActionContext{Keys: ...}, false).
func Display(name string) string {
	k, letter := keymap.KeyPress(name)
	mods, base := split(k)
	base = table.display(base)
	if letter {
		return mods + base + strings.TrimPrefix(name, k)
	}
	return mods + base
}

// shown returns how a help shows the keys of r: its display, else keys as
// gen makes it.
func shown(r keymap.ActionContext, gen func([]string) string) string {
	if r.Display != "" {
		return r.Display
	}
	return gen(r.Keys)
}

// Visible returns the bindings of bs that a hint shows: those enabled and with
// a help key. A hidden row's binding has none, and bubbles' help.Model draws a
// binding without help as a blank item (it skips only a disabled one, which
// would not match its keys either), so a status bar, and the ShortHelp and
// FullHelp of a widget, pass their bindings through Visible. A key without
// words shows alone.
func Visible(bs ...key.Binding) []key.Binding {
	var shown []key.Binding
	for _, b := range bs {
		if b.Enabled() && b.Help().Key != "" {
			shown = append(shown, b)
		}
	}
	return shown
}

// words returns the help of the binding of r as gen shows its keys, and its
// label: none for a hidden row, whose keys work but no hint shows them.
func words(r keymap.ActionContext, gen func([]string) string) (help, desc string) {
	if r.Hidden {
		return "", ""
	}
	return shown(r, gen), r.LabelOf(0)
}

// Binding returns the keys of all rows of action in table as one binding;
// its help shows the first row: its display, else its keys (Display, joined
// with /), and its label, none without one; none at all for a hidden row. fallback when the table has no
// row of action. Rows without keys give a binding without keys, which does
// nothing. For the keys of an action as text, not as a binding: Shown.
func Binding(km *keymap.Keymap, table, action string, fallback key.Binding) key.Binding {
	return binding(km.ActionsIn(table, action), fallback)
}

// BindingOn is Binding on the rows of action on page (keymap.ActionsOn): in the
// first table of the page that has it.
func BindingOn(km *keymap.Keymap, page, action string, fallback key.Binding) key.Binding {
	return binding(km.ActionsOn(page, action), fallback)
}

// ViewBinding is Binding on the rows of action on v (keymap.KeyMapView.Actions):
// the fallback for the zero KeyMapView and for an action the page has no row
// of.
func ViewBinding(v keymap.KeyMapView, action string, fallback key.Binding) key.Binding {
	return binding(v.Actions(action), fallback)
}

// binding returns the keys of rows as one binding, as Binding.
func binding(rows []keymap.ActionContext, fallback key.Binding) key.Binding {
	if len(rows) == 0 {
		return fallback
	}
	var keys []string
	for _, r := range rows {
		keys = append(keys, r.Keys...)
	}
	help, desc := words(rows[0], displayAll)
	return bind(keys, help, desc)
}

// displayAll returns keys as a help shows them, joined with /.
func displayAll(keys []string) string {
	shown := make([]string, len(keys))
	for i, k := range keys {
		shown[i] = Display(k)
	}
	return strings.Join(shown, "/")
}

// twoWayHelp returns the help of the keys of a two-way row, the same for both
// ways: a pair of names.toml (the arrows as ↑↓ or ←→) with the same modifiers
// on both keys shows once, other keys as Binding shows them.
func twoWayHelp(keys []string) string {
	if len(keys) == 2 {
		m0, b0 := split(keys[0])
		m1, b1 := split(keys[1])
		if p, ok := table.pairs[[2]string{b0, b1}]; ok && m0 == m1 {
			return m0 + p
		}
	}
	return displayAll(keys)
}

// TwoWay returns the bindings of an action that goes two ways: the first key
// of each row goes forward, the second back; the fallbacks when the table has
// no row of action. Both have the help of the first row: its display, else
// twoWayHelp of its keys, and its label.
func TwoWay(km *keymap.Keymap, table, action string, fwd, back key.Binding) (key.Binding, key.Binding) {
	return twoWay(km.ActionsIn(table, action), fwd, back)
}

// TwoWayOn is TwoWay on the rows of action on page (keymap.ActionsOn): in the
// first table of the page that has it.
func TwoWayOn(km *keymap.Keymap, page, action string, fwd, back key.Binding) (key.Binding, key.Binding) {
	return twoWay(km.ActionsOn(page, action), fwd, back)
}

// ViewTwoWay is TwoWay on the rows of action on v (keymap.KeyMapView.Actions):
// the fallbacks for the zero KeyMapView and for an action the page has no row
// of.
func ViewTwoWay(v keymap.KeyMapView, action string, fwd, back key.Binding) (key.Binding, key.Binding) {
	return twoWay(v.Actions(action), fwd, back)
}

// twoWay returns the bindings of rows of a two-way action, as TwoWay.
func twoWay(rows []keymap.ActionContext, fwd, back key.Binding) (key.Binding, key.Binding) {
	if len(rows) == 0 {
		return fwd, back
	}
	help, desc := words(rows[0], twoWayHelp)
	way := func(i int) key.Binding {
		var keys []string
		for _, r := range rows {
			if i < len(r.Keys) {
				keys = append(keys, r.Keys[i])
			}
		}
		return bind(keys, help, desc)
	}
	return way(0), way(1)
}

// Shown returns how a hint shows the keys of action in table (the first table
// that has it when table is empty): the first row's display, else its keys
// spelled and joined with /, a pair of names.toml once (↑↓) when the keymap
// says the action goes two ways (Spec.TwoWay); "" without a row. A hidden row
// is shown: hidden hides a binding from a hint (Visible), not a row from the
// help page.
//
// Shown gives all the keys of an action (↵/o). A hint that names one key per
// action wants ShownFirst, a help page that lists many lines wants Lines. A
// widget that holds a row, not an action, wants ShownOfAction.
func Shown(km *keymap.Keymap, table, action string) string {
	if rows := km.ActionsAt(table, action); len(rows) > 0 {
		return ShownOfAction(rows[0], km.TwoWay(action))
	}
	return ""
}

// ShownOfAction returns how a hint shows the keys of the row r, as Shown shows
// the first row of an action: its display, else its keys spelled and joined
// with /, and with twoWay a pair of names.toml once (↑↓). twoWay is whether
// the action goes two ways: the keymap's, km.TwoWay(r.Action). "" for a row
// without keys or display.
//
// An application that names a table and an action wants Shown. This is for a
// widget that holds the row: a list with a line for each row (the second row
// of an action shows its own keys, which Shown, the first row, cannot), or
// keys that are in no row yet (keymap.ActionContext{Keys: typed}).
func ShownOfAction(r keymap.ActionContext, twoWay bool) string {
	if twoWay {
		return shown(r, twoWayHelp)
	}
	return shown(r, displayAll)
}

// Line is a line of the help as a help page shows it: the line of
// keymap.Keymap.Lines, whose Keys and Text are as the file names them, with the
// keys and the words as Shown and Text show them.
type Line struct {
	keymap.Line
	// ShownKeys is the keys of the action as Shown shows them; "" for a
	// heading and a note.
	ShownKeys string
	// ShownText is the heading, the note or the help of the action with each
	// placeholder replaced as Text replaces it.
	ShownText string
}

// Lines returns the lines of the help of km as a help page shows them, in the
// order of the file. A hidden row is listed: hidden hides a binding from a
// hint (Visible), not a row from the help page.
func Lines(km *keymap.Keymap) []Line {
	var lines []Line
	for _, l := range km.Lines() {
		s := Line{Line: l}
		switch {
		case l.Heading != "":
			s.ShownText = l.Heading
		case l.Note != "":
			s.ShownText = Text(km, l.Note)
		default:
			s.ShownKeys = Shown(km, l.Table, l.Action)
			if rows := km.ActionsAt(l.Table, l.Action); len(rows) > 0 {
				s.ShownText = Text(km, rows[0].Help)
			}
		}
		lines = append(lines, s)
	}
	return lines
}

// ShownFirst returns how a hint shows the keys of action in table (the first
// table that has it when table is empty) when it names one key: the first
// row's display, else its first key (↵ for enter, o); for an action that goes
// two ways (Spec.TwoWay) its keys as Shown shows them (↑↓ for a pair of
// names.toml). "" without a row, or a row without keys or display.
//
// A hint that names all the keys wants Shown. A widget that holds a row, not
// an action, wants ShownFirstOfAction.
func ShownFirst(km *keymap.Keymap, table, action string) string {
	if rows := km.ActionsAt(table, action); len(rows) > 0 {
		return ShownFirstOfAction(rows[0], km.TwoWay(action))
	}
	return ""
}

// ShownFirstOfAction returns how a hint shows the row r when it names one
// key: the row's display, else its first key (↵ for enter, o), with twoWay, for
// an action that goes two ways, its keys as ShownOfAction shows them (↑↓ for a
// pair of names.toml). "" for a row without keys or display. Whether the
// action goes two ways is the caller's: km.TwoWay(r.Action), or a widget's own
// list of two-way actions on top of it.
//
// An application that names a table and an action wants ShownFirst.
func ShownFirstOfAction(r keymap.ActionContext, twoWay bool) string {
	if twoWay {
		return shown(r, twoWayHelp)
	}
	return shown(r, func(keys []string) string {
		if len(keys) == 0 {
			return ""
		}
		return Display(keys[0])
	})
}

// Text returns s with each placeholder of keymap ({action}, {table.action},
// with :n) replaced by the keys of its row as Shown shows them. The words of a
// help come through here: keymap.Keymap.Text gives the keys as the file names
// them (enter o), which a user is not shown.
func Text(km *keymap.Keymap, s string) string {
	return km.Replace(s, func(r keymap.ActionContext) string { return ShownOfAction(r, km.TwoWay(r.Name)) })
}

// bind returns a binding of keys, as the file names them, with help; a key
// with <letter> binds the key before it (keymap.KeyPress).
func bind(keys []string, help, desc string) key.Binding {
	var presses []string
	for _, k := range keys {
		p, _ := keymap.KeyPress(k)
		presses = append(presses, p)
	}
	return key.NewBinding(key.WithKeys(presses...), key.WithHelp(help, desc))
}
