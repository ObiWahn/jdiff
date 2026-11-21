package geom_test

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"jdiff/internal/geom"
	"jdiff/internal/overlay"
)

// A Size is how large something is: the terminal, a box, an area in it. The
// size of the terminal comes from the window size message once and is passed
// on as a Size, to the application's own views and to the bubbles alike.
func ExampleSize() {
	msg := tea.WindowSizeMsg{Width: 80, Height: 24}
	screen := geom.Size{W: msg.Width, H: msg.Height}
	fmt.Println(screen, overlay.Room(screen, 2))
	// Output: {80 24} {76 20}
}

// A Pos is where something stands: the column X and the row Y, counted from the
// top left, which is (0, 0). It is a type of its own, so that a position is
// never passed where a size is meant.
func ExamplePos() {
	screen := geom.Size{W: 8, H: 2}
	at := geom.Pos{X: 6, Y: 1}
	fmt.Println(overlay.At("aaaaaaaa\nbbbbbbbb", "XX", at, screen))
	// Output:
	// aaaaaaaa
	// bbbbbbXX
}
