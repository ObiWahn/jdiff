// Package theme holds the look of the bubbles, as the keymap holds their keys:
// the application has one Theme and gives it to each bubble in its config
// (bubble.Common.Theme) and, when the user picks another, with SetTheme.
//
// Theme is a value, and the zero Theme is the default look, as the zero
// keymap.KeyMapView has the default keys: a config that sets none is valid, and
// no bubble checks for nil. A changed theme is a new value, which the
// application gives to every live bubble with SetTheme; a bubble does not see a
// Theme change behind its back.
//
// Theme has no roles yet: the bubbles take the styles of their own configs
// (Styles, SetStyles). The roles (border, title, hint, cursor, marker,
// selected, message ...) come later, and each bubble derives its styles from
// them, so adding one changes no signature.
//
// How to use it (Common.Theme, SetTheme, what the zero Theme means) is in
// .claude/usage/theme.md at the root of the repository; the example next to
// this package runs as a test.
package theme

// Theme is the look of the bubbles. The zero Theme is the default look.
type Theme struct{}
