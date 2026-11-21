// Package keys ships the default keybindings of the bubbles: a template an
// application copies the tables of the bubbles it uses from, and the fixture
// the examples and the tests of this library load.
//
// A bubble has no default keys of its own. It takes its keys from a page of
// the application's keymap (bubble.Common.Keys, a keymap.KeyMapView), and a
// page without an action it needs makes it panic when it is made
// (bubble.Need), so an application checks its pages at startup with
// KeyMapView.Missing and the Actions each bubble exports.
//
//	km, err := keymap.Parse(keys.Defaults, keys.Spec)
//	bar := sortbar.NewBar(sortbar.BarConfig[string]{Keys: km.View("sortbar")}, entries)
//
// An application does not load Defaults: it copies the tables of its bubbles
// into its own keybindings.toml. The steps, and what to check at startup, are
// in .claude/usage/keys.md at the root of the repository; the examples next
// to this package run as tests.
package keys

import (
	_ "embed"

	"jdiff/internal/keymap"
)

// Defaults is defaults.toml, the default keys of the bubbles: a template to
// copy from and the fixture of the examples and tests, not merged into an
// application's keys.
//
//go:embed defaults.toml
var Defaults string

// Spec reads Defaults: its tables, the pages that look in more than one, and
// the actions whose rows take two keys, one for each way. The sets of actions
// that may share a key (Spec.MayShareKey) belong to the bubbles, which export
// them; an application lists them in its own Spec.
var Spec = keymap.Spec{
	Tables: []string{"list", "select", "editlist", "keyedit", "sortbar", "filterbar", "tabs", "focus"},
	// editlist and keyedit read their own table, then list (move and page).
	Pages:  map[string][]string{"editlist": {"editlist", "list"}, "keyedit": {"keyedit", "list"}},
	TwoWay: []string{"move", "page", "select_extend", "leave", "cursor", "move_entry", "tab", "section"},
}
