package popup

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"jdiff/internal/keymap"

	"jdiff/internal/geom"
	"jdiff/internal/libtheme"
	"jdiff/internal/listview"
)

// ListBoxConfig is a ListBox's list (its keys, rows and look, as for
// listview.NewScrollList; HideCursor makes it a text to scroll), the box around
// it and the text of an empty list.
type ListBoxConfig[T any] struct {
	// ScrollListConfig is the list; its Keys are the page both the list and the
	// box read, with the NavActions and the actions of Box, and its Title is the
	// box's.
	listview.ScrollListConfig[T]
	// Box is the box around the list: its actions, blank rows, styles and
	// States. Its Title, Keys and Theme are those of the list's config, leave
	// them out.
	Box Config
	// Empty is drawn in place of the list while it has no rows, in Box.Styles'
	// Hint; EmptyWidth is the least width of the box then (0: as wide as the
	// text and the frame need).
	Empty      string
	EmptyWidth int
}

// ListBox is a list in a box: a listview.ScrollList in a Box, which keep their
// keys from one page, the list sized by what the box's own frame leaves it, the
// box as wide as the widest row, so that it keeps its size while the list
// scrolls. Use it for a popup that shows rows with a cursor, or a text to scroll
// (HideCursor), instead of putting a list into a Box by hand (Layout, Render and
// the rows that fit). A frame without a list is a Box; rows with no keys in the
// borders, a Frame. Value semantics: every Set method returns an updated copy.
type ListBox[T any] struct {
	list    listview.ScrollList[T]
	box     Box
	render  func(T, listview.RowState) string
	markerW int // the cursor or the indent in front of a row
	textW   int // the widest row's text, of all rows
	empty   string
	emptyW  int
	room    geom.Size
}

// NewListBox returns the list box of cfg. It panics when cfg.Keys lacks one of
// listview.NavActions or an action the box names (bubble.Need), or when the box
// names no action.
func NewListBox[T any](cfg ListBoxConfig[T]) ListBox[T] {
	cfg.Box.Common = cfg.Common
	render := cfg.Render
	if render == nil {
		render = func(item T, _ listview.RowState) string { return fmt.Sprint(item) }
	}
	marker := cfg.Indent
	if !cfg.HideCursor && lipgloss.Width(cfg.Cursor.Glyph) > lipgloss.Width(marker) {
		marker = cfg.Cursor.Glyph
	}
	return ListBox[T]{
		list:    listview.NewScrollList(cfg.ScrollListConfig).Focus(),
		box:     NewBox(cfg.Box),
		render:  render,
		markerW: lipgloss.Width(marker),
		empty:   cfg.Empty, emptyW: cfg.EmptyWidth,
	}
}

// SetRoom returns b for the room it may take: the list is as high as the rows
// that fit inside the box's borders and blank rows, or all of them. Call it
// before Update, and on every resize, as ScrollList.SetViewH.
func (b ListBox[T]) SetRoom(room geom.Size) ListBox[T] {
	b.room = room
	return b.fit()
}

// fit sizes the list to the room.
func (b ListBox[T]) fit() ListBox[T] {
	b.list = b.list.SetViewH(min(b.list.Len(), b.box.frame().InnerHeight(b.room.H)))
	return b
}

// SetItems returns b with the rows items; the cursor and the scroll stay valid.
// The box is as wide as the widest of them, which is measured here, with the
// list's Render, on every row: not on every frame.
func (b ListBox[T]) SetItems(items []T) ListBox[T] {
	b.list = b.list.SetItems(items)
	b.textW = 0
	for i, it := range items {
		b.textW = max(b.textW, lipgloss.Width(b.render(it, listview.RowState{Index: i})))
	}
	return b.fit()
}

// Items returns the rows (do not write into the slice).
func (b ListBox[T]) Items() []T { return b.list.Items() }

// Len returns the number of rows.
func (b ListBox[T]) Len() int { return b.list.Len() }

// Cursor returns the row the cursor is on; with HideCursor it follows the first
// row of the view and means nothing.
func (b ListBox[T]) Cursor() int { return b.list.Cursor() }

// MoveTo puts the cursor on row i and the row in view.
func (b ListBox[T]) MoveTo(i int) ListBox[T] {
	b.list = b.list.MoveTo(i)
	return b
}

// Reset puts the cursor and the view on the first row, as when a popup opens;
// with HideCursor it is the top of the text.
func (b ListBox[T]) Reset() ListBox[T] {
	b.list = b.list.Reset()
	return b
}

// Update moves the list by the keys of its page; it sends no messages.
func (b ListBox[T]) Update(msg tea.Msg) (ListBox[T], tea.Cmd) {
	b.list, _ = b.list.Update(msg)
	return b, nil
}

// View draws the box in the room: the list, or the empty text while it has no
// rows. It is as wide as the widest row and the frame need, at most the width
// of the room, and as high as the rows that show and the frame, at most its
// height. Centre it with package overlay.
func (b ListBox[T]) View() string {
	body, l := b.laidOut()
	return b.box.Render(body, l)
}

// Size returns the outer size View draws now: for the rows, the message and the
// room as they are. Use it to place the box (overlay.At) or to know how wide it
// is, instead of measuring the string View returns.
func (b ListBox[T]) Size() geom.Size {
	_, l := b.laidOut()
	return l.Outer
}

// laidOut returns what View draws, the body and the box it gets, so that View
// and Size cannot differ.
func (b ListBox[T]) laidOut() (string, Layout) {
	if b.list.Len() == 0 {
		text := b.box.Styles.Hint.Render(b.empty)
		text += strings.Repeat(" ", max(b.emptyW-lipgloss.Width(text), 0))
		return text, b.box.Layout(geom.Size{W: lipgloss.Width(text), H: strings.Count(text, "\n") + 1}, b.room)
	}
	body := strings.TrimSuffix(b.list.View(), "\n")
	want := geom.Size{W: b.textW + b.markerW, H: lipgloss.Height(body)}
	return body, b.box.Layout(want, b.room)
}

// RowWidth returns the columns the text of a row may have in a box outer columns
// wide: what the box's own frame leaves, less the cursor or the indent in front
// of the row. Use it to wrap a text before SetItems (a help), instead of
// Frame{}.InnerWidth less a width the application repeats; a row that is wider
// is cut with an ellipsis.
func (b ListBox[T]) RowWidth(outer int) int {
	return max(b.box.InnerWidth(outer)-b.markerW, 0)
}

// SetKeys returns b with the keys of the page v, as after the user changed
// them, for the list and the borders; it panics when v lacks an action either
// needs (bubble.Need).
func (b ListBox[T]) SetKeys(v keymap.KeyMapView) ListBox[T] {
	b.box = b.box.SetKeys(v)
	b.list = b.list.SetKeys(v)
	return b
}

// SetTitle returns b with the name title at the left of the top border.
func (b ListBox[T]) SetTitle(title string) ListBox[T] {
	b.box = b.box.SetTitle(title)
	return b
}

// SetNote returns b with note before the top keys, for what is no key (a
// position, 3/10); "" shows none.
func (b ListBox[T]) SetNote(note string) ListBox[T] {
	b.box = b.box.SetNote(note)
	return b
}

// SetMsg returns b with msg in place of the bottom keys until ClearMsg; the box
// does not grow wider than the room for it.
func (b ListBox[T]) SetMsg(msg string) ListBox[T] {
	b.box = b.box.SetMsg(msg)
	return b
}

// ClearMsg returns b with the bottom keys again.
func (b ListBox[T]) ClearMsg() ListBox[T] { return b.SetMsg("") }

// SetState returns b in which the hint of action shows as st says, as
// Box.SetState; it panics when the box does not show action.
func (b ListBox[T]) SetState(action string, st ActionState) ListBox[T] {
	b.box = b.box.SetState(action, st)
	return b
}

// SetStyles returns b with the box in the styles s; the list's look is its
// config's.
func (b ListBox[T]) SetStyles(s Styles) ListBox[T] {
	b.box = b.box.SetStyles(s)
	return b
}

// SetTheme returns b in the look of t, as after the user picked another theme.
func (b ListBox[T]) SetTheme(t theme.Theme) ListBox[T] {
	b.list = b.list.SetTheme(t)
	b.box = b.box.SetTheme(t)
	return b
}

// SetInactive marks a list whose keyboard is elsewhere for now (another popup
// over it): the cursor shows with CursorInactive.
func (b ListBox[T]) SetInactive(inactive bool) ListBox[T] {
	b.list = b.list.SetInactive(inactive)
	return b
}
