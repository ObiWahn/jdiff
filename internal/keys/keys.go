// Package keys holds the keymap of jdiff: keybindings.toml, which binds the
// keys of all pages to actions, gives their words and decides the order of
// the settings, with the keys of the user's keybindings.toml over it, read by
// keymap with jdiff's Spec. A Map is built once, with the configuration, and
// not changed after; changing keys in the settings popup builds a new one
// (config.SetKeys).
package keys

import (
	_ "embed"
	"maps"
	"slices"
	"strings"

	"jdiff/internal/keyedit"
	"jdiff/internal/keymap"
	"jdiff/internal/listview"
)

// BuiltinText is the built-in keybindings.toml.
//
//go:embed keybindings.toml
var BuiltinText string

// The pages of keybindings.toml, each a table of its own.
const (
	CommitList = "commit_list"
	FileList   = "file_list"
	DiffView   = "diff_view"
	FlowView   = "flow_view"
	DocView    = "doc_view"
	Everywhere = "everywhere" // the popups over all pages
)

// The popups, the input lines and the screen of a terminal too small, each a
// table of its own: a popup looks a key up there, then in Popup; an input
// line there, then in InputLine.
const (
	Popup         = "popup"
	HelpPopup     = "help_popup"
	MarksPopup    = "marks_popup"
	SettingsPopup = "settings_popup"
	IgnoredHide   = "ignored_hide"
	KeysPopup     = "keys_popup"
	InputLine     = "input_line"
	GitDiffLine   = "git_diff_line"
	SearchLine    = "search_line"
	TooSmall      = "too_small"
)

// twoWay lists the actions whose rows take two keys, one for each way.
var twoWay = []string{"move", "page", "half_page", "ends", "scroll", "change", "next_file", "history", "match", "link", "line_link", "next_page"}

// Spec is keybindings.toml: its tables in the order an action is looked up,
// the tables each page, popup and input line looks keys up in, and the
// actions that go two ways.
var Spec = keymap.Spec{
	Tables: []string{Everywhere, DiffView, FlowView, CommitList, FileList, DocView,
		Popup, HelpPopup, MarksPopup, SettingsPopup, IgnoredHide, KeysPopup,
		InputLine, GitDiffLine, SearchLine, TooSmall},
	Pages: map[string][]string{
		CommitList:    {CommitList, Everywhere},
		FileList:      {FileList, Everywhere},
		DiffView:      {DiffView, Everywhere},
		FlowView:      {FlowView, DiffView, Everywhere},
		DocView:       {DocView, Everywhere},
		HelpPopup:     {HelpPopup, Popup},
		MarksPopup:    {MarksPopup, Popup},
		SettingsPopup: {SettingsPopup, Popup},
		IgnoredHide:   {IgnoredHide, Popup},
		KeysPopup:     {KeysPopup, Popup},
		GitDiffLine:   {GitDiffLine, InputLine},
		SearchLine:    {SearchLine, InputLine},
	},
	TwoWay:      twoWay,
	MayShareKey: keyedit.MayShareKey,
}

// PopupActions are the actions each popup page names in its borders (the
// keyBox of package ui): a box panics without a row of each on its page, so
// the built-in file must have them. GitDiffLine and SearchLine name current
// and history only while there are some.
var PopupActions = map[string][]string{
	HelpPopup:     {"close"},
	MarksPopup:    {"jump", "delete", "close"},
	SettingsPopup: {"toggle", "keys", "close"},
	IgnoredHide:   {"add", "edit", "delete", "close"},
	InputLine:     {"done", "cancel"},
	GitDiffLine:   {"done", "current", "cancel"},
	SearchLine:    {"done", "history", "scope", "regex", "cancel"},
}

// BubbleActions are the actions a bubble that draws its own popup needs of its
// page: the keys dialog, whose borders, question and capture are its own. A
// bubble panics in New without them, so the built-in file must have them.
var BubbleActions = map[string][]string{
	KeysPopup:     keyedit.Actions,
	HelpPopup:     listview.NavActions,
	MarksPopup:    listview.NavActions,
	SettingsPopup: listview.NavActions,
	IgnoredHide:   listview.NavActions,
}

// popupProblems returns the actions of PopupActions and BubbleActions that km
// has no row of on their page, as "page p lacks a, b", in the order of the
// pages' names.
func popupProblems(km *keymap.Keymap) []string {
	var out []string
	for _, needs := range []map[string][]string{PopupActions, BubbleActions} {
		for _, page := range slices.Sorted(maps.Keys(needs)) {
			if m := km.View(page).Missing(needs[page]...); len(m) > 0 {
				out = append(out, "page "+page+" lacks "+strings.Join(m, ", "))
			}
		}
	}
	return out
}

// Map is a keymap read with Spec, whose words show the keys as Shown does.
type Map struct{ *keymap.Keymap }

// Text returns s with each placeholder replaced by the keys of its row, as
// Shown shows them, "" for a row that does not exist.
func (km *Map) Text(s string) string {
	return km.Replace(s, func(r keymap.Row) string { return strings.Join(Shown(r.Keys), " ") })
}

// Parse returns the Map of text, a keybindings.toml.
func Parse(text string) (*Map, error) {
	km, err := keymap.Parse(text, Spec)
	if err != nil {
		return nil, err
	}
	return &Map{km}, nil
}

// builtin is BuiltinText, read, with the actions the popups name. It is part of
// the program, so that failing to read it or a missing action is a bug, which
// TestKeybindingsFile and TestPopupActions find.
var builtin = func() *Map {
	km, err := Parse(BuiltinText)
	if err != nil {
		panic(err)
	}
	if p := popupProblems(km.Keymap); len(p) > 0 {
		panic("keybindings.toml: " + strings.Join(p, "; "))
	}
	return km
}()

// Builtin returns the built-in keys. They are shared: do not change them.
func Builtin() *Map { return builtin }

// FileName is the user's keybindings.toml in the configuration directory.
const FileName = "keybindings.toml"

// Load returns the built-in keys with those of the user's keybindings.toml at
// path, if there is one, and what is wrong with it; with a problem, the
// built-in keys.
func Load(path string) (*Map, []string) {
	km, problems := builtin.Load(path)
	if km == builtin.Keymap {
		return builtin, problems
	}
	return &Map{km}, problems
}

// Spelling returns the name keybindings.toml writes for Bubble Tea's key k,
// as the help shows it: pgdn for pgdown, F5 for f5, also after modifiers; the
// rest, <letter> too, as it is.
func Spelling(k string) string {
	k, letter := keymap.KeyPress(k)
	mods, base := "", k
	if i := strings.LastIndexByte(k, '+'); i >= 0 && i < len(k)-1 {
		mods, base = k[:i+1], k[i+1:]
	}
	switch {
	case base == "pgdown":
		base = "pgdn"
	case len(base) > 1 && base[0] == 'f' && strings.Trim(base[1:], "0123456789") == "":
		base = "F" + base[1:]
	}
	if letter {
		return mods + base + "<letter>"
	}
	return mods + base
}

// Shown returns keys as the help and the status bars show them (Spelling).
func Shown(keys []string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = Spelling(k)
	}
	return out
}
