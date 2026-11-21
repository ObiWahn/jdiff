// Package listview provides two Bubble Tea list components over items of any
// type, with a viewport, a cursor, scroll indicators and vim-style scrolloff:
//
//   - ScrollList: navigation only, no messages.
//   - MarkerList: adds markers (cursor, current item, selection),
//     multi-selection and named actions that emit an ActionMsg.
//
// A Render function draws one row and is called only for the visible rows, so
// lists of many thousand items stay fast. Keys (KeyMap, SelectKeyMap),
// glyphs, styles, the indicator texts and ScrollOff come from the config;
// focus is state (Focus, Blur, SetInactive). Value semantics: every method
// returns an updated copy, and a list never writes into a slice it was given.
//
// Which call for which task (the keys a list needs, SetViewH every frame,
// selection and actions, the current item, MoveTo or SetCursor) is in
// .claude/usage/listview.md at the root of the repository; the examples next
// to this package run as tests.
package listview
