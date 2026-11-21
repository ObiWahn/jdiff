// Package bubble holds what the configs of all bubbles have in common, so
// that each bubble's Config embeds it and adds what that bubble needs:
//
//	type Config struct {
//		bubble.Common
//		Styles Styles
//	}
//
// A bubble has no default keys: it takes them from Keys, and without a page
// that has the actions it needs it panics when it is made (Need). Its default
// look is that of the zero Theme. A bubble changes them while it runs with its setters (SetKeys when
// the user changed a key, SetTheme when the user picked another theme).
//
// How to use Common and Need, and the conventions every bubble follows, are in
// .claude/usage/bubble.md and .claude/usage/conventions.md at the root of the
// repository; the examples next to this package run as tests.
package bubble

import (
	"strings"

	"jdiff/internal/keymap"
	"jdiff/internal/libtheme"
)

// Need panics, naming the bubble, when v lacks one of actions: no page at all
// (the zero KeyMapView), or a page without a row of an action. A bubble calls
// it when it is made and when it gets new keys, so a mistake of the
// application's keymap shows at once and not when a key is pressed; the
// application checks its pages at startup with the same actions
// (KeyMapView.Missing), which each bubble exports as Actions.
func Need(bubble string, v keymap.KeyMapView, actions ...string) {
	missing := v.Missing(actions...)
	if len(missing) == 0 {
		return
	}
	if v.IsZero() {
		panic(bubble + ": Keys is not set, it needs the actions " + strings.Join(actions, ", "))
	}
	panic(bubble + ": the keys of page " + v.Name() + " lack " + strings.Join(missing, ", "))
}

// Common is the part of a bubble's Config that every bubble has.
type Common struct {
	// Title is the bubble's name, for a bubble that shows one (a popup in its
	// border); "" for a bubble that shows none.
	Title string
	// Keys is the page of the application's keymap the bubble takes its keys
	// from (km.View(page)); it must have the actions the bubble needs.
	Keys keymap.KeyMapView
	// Theme is the look the bubble takes its styles from; the zero Theme: its
	// default look. No bubble reads it yet.
	Theme theme.Theme
}
