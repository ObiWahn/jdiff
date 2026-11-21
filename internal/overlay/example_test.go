package overlay_test

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/geom"
	"jdiff/internal/overlay"
	"jdiff/internal/popup"
)

// screen is a rendered view of size w by h, row n made of the letter n.
func screen(size geom.Size) string {
	rows := make([]string, size.H)
	for i := range rows {
		rows[i] = strings.Repeat(string(rune('a'+i)), size.W)
	}
	return strings.Join(rows, "\n")
}

// Center draws a popup over the middle of a rendered view; the view shows
// around it. The popup comes from package popup, sized to the room Room
// leaves on the screen.
func ExampleCenter() {
	size := geom.Size{W: 30, H: 8}
	frame := popup.Frame{Title: "Tags"}
	box := frame.View("urgent\nbilling", overlay.Room(size, 2))

	fmt.Println(ansi.Strip(overlay.Center(screen(size), box, size)))
	// Output:
	// aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
	// bbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
	// ccccccccc╭─ Tags ──╮cccccccccc
	// ddddddddd│ urgent  │dddddddddd
	// eeeeeeeee│ billing │eeeeeeeeee
	// fffffffff╰─────────╯ffffffffff
	// gggggggggggggggggggggggggggggg
	// hhhhhhhhhhhhhhhhhhhhhhhhhhhhhh
}

// At draws the popup from a given cell instead of the middle. A popup is a
// rectangle as wide as its widest line; the part outside the view is clipped,
// and the result is always the view's size.
func ExampleAt() {
	size := geom.Size{W: 12, H: 3}
	box := "┌──────┐\n│ done │"
	fmt.Println(ansi.Strip(overlay.At(screen(size), box, geom.Pos{X: 6, Y: 1}, size)))
	// Output:
	// aaaaaaaaaaaa
	// bbbbbb┌─────
	// cccccc│ done
}

// Room is the most a popup may take on a screen: it leaves margin columns and
// rows visible on every side, and is at least one a side, so that it limits a
// popup also on a screen too small.
func ExampleRoom() {
	fmt.Println(overlay.Room(geom.Size{W: 80, H: 24}, 2))
	fmt.Println(overlay.Room(geom.Size{W: 3, H: 3}, 2))
	// Output:
	// {76 20}
	// {1 1}
}
