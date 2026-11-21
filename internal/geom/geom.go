// Package geom holds the sizes and positions the other packages pass: a
// Size is how large something is, a Pos where it stands; kept apart so that
// one is never passed for the other.
//
// It is the one place for sizes and positions, in the library and in the
// applications that use it: none defines its own, and none passes a width and a
// height as two ints. How to use it is in .claude/usage/geom.md at the root of
// the repository; the examples next to this package run as tests.
package geom

// Size is a width and a height: of a screen or a box, or of an area in it.
type Size struct{ W, H int }

// Pos is a position: the column X and the row Y, from the top left (0, 0).
type Pos struct{ X, Y int }
