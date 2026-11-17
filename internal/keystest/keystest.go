// Package keystest holds what the tests of the bubbles share: the default keys
// of all bubbles as a keymap (keys.Defaults), and a check that two bindings
// have the same keys.
package keystest

import (
	"slices"
	"testing"

	"charm.land/bubbles/v2/key"

	"jdiff/internal/keymap"
	"jdiff/internal/libkeys"
)

// Tables are the tables of defaults.toml, also those a test's own file may
// have.
var Tables = keys.Spec.Tables

// Parse returns text, a file of Tables, read as an application reads its
// file.
func Parse(t *testing.T, text string) *keymap.Keymap {
	t.Helper()
	km, err := keymap.Parse(text, keymap.Spec{Tables: Tables, Pages: keys.Spec.Pages})
	if err != nil {
		t.Fatal(err)
	}
	return km
}

// Defaults returns the keymap of keys.Defaults.
func Defaults(t *testing.T) *keymap.Keymap { return Parse(t, keys.Defaults) }

// DefaultView returns the view of the keymap of keys.Defaults on page, for a
// helper that has no *testing.T; it panics when the file does not parse.
func DefaultView(page string) keymap.KeyMapView {
	km, err := keymap.Parse(keys.Defaults, keymap.Spec{Tables: Tables, Pages: keys.Spec.Pages})
	if err != nil {
		panic(err)
	}
	return km.View(page)
}

// SameKeys reports that got has the keys of want, named field.
func SameKeys(t *testing.T, field string, got, want key.Binding) {
	t.Helper()
	if !slices.Equal(got.Keys(), want.Keys()) {
		t.Errorf("%s: keys %q, want %q", field, got.Keys(), want.Keys())
	}
}

// Keys returns a binding of keys, to compare with SameKeys.
func Keys(keys ...string) key.Binding { return key.NewBinding(key.WithKeys(keys...)) }
