package listview

import (
	"fmt"
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"jdiff/internal/keymap"
	"jdiff/internal/libtheme"

	"jdiff/internal/bubble"
)

// RowState tells a Render function how a row is shown. The list draws the
// marker in front of the row itself; Render returns only the row's text.
type RowState struct {
	Index    int
	Cursor   bool // the cursor is on this row and the list is focused
	Selected bool // MarkerList: the row is selected
	Current  bool // MarkerList: the current-item marker is on this row
	Inactive bool // MarkerList: the cursor row is drawn inactive (SetInactive: the focus is elsewhere)
}

// ScrollListConfig controls a ScrollList: the keys, the row text and the look
// (ScrollStyles). DefaultScrollListConfig returns one with the default look; a
// zero look field falls back where noted.
type ScrollListConfig[T any] struct {
	bubble.Common // Keys: the page of the keymap the navigation keys are read from, with the NavActions; required
	ScrollStyles
	// Render returns the text of one row; called only for the visible rows.
	// nil prints the item with fmt.Sprint (a string as it is).
	Render func(item T, row RowState) string
	// HideCursor makes the list a text to scroll: no cursor is drawn, and the
	// keys of move and page scroll the window itself at once, not the cursor
	// that the window follows at the scroll-off. The scroll indicators stay.
	// The rule of the indicators stays too (none for a single item), so a step
	// from the top lands on the third row. Use it for a help or a log to
	// read; a list whose rows the user picks keeps its cursor, and Blur only
	// stops drawing it.
	HideCursor bool
}

// DefaultScrollListConfig returns a config with the default look
// (DefaultScrollStyles); it has no keys, which the caller gives it.
func DefaultScrollListConfig[T any]() ScrollListConfig[T] {
	return ScrollListConfig[T]{ScrollStyles: DefaultScrollStyles()}
}

// ScrollList is a list with a viewport, a cursor and scroll indicators. No
// domain knowledge, no messages emitted. Value semantics: every method
// returns an updated copy, and a list never writes into a slice it was given.
//
// Use SetItems to update the items — the cursor and scroll are clamped
// automatically. Call SetViewH before Update each frame so navigation math
// uses the correct height.
type ScrollList[T any] struct {
	Footer   string
	cfg      ScrollListConfig[T]
	keys     KeyMap
	list     listWidget
	items    []T
	focused  bool
	inactive bool
}

// NewScrollList constructs an unfocused ScrollList with the given config. It
// panics when cfg.Keys lacks one of NavActions (bubble.Need).
func NewScrollList[T any](cfg ScrollListConfig[T]) ScrollList[T] {
	bubble.Need("scroll list", cfg.Keys, NavActions...)
	cfg.Indicators = cfg.Indicators.orDefault()
	if cfg.Render == nil {
		cfg.Render = func(item T, _ RowState) string { return fmt.Sprint(item) }
	}
	return ScrollList[T]{cfg: cfg, keys: KeyMapFrom(cfg.Keys), list: listWidget{scrollOff: scrollOffFrom(cfg.ScrollOff)}}
}

// SetKeys returns l with the navigation keys of the page v is a view of, as
// after the user changed them; it panics when v lacks one of NavActions
// (bubble.Need).
func (l ScrollList[T]) SetKeys(v keymap.KeyMapView) ScrollList[T] {
	bubble.Need("scroll list", v, NavActions...)
	l.keys = KeyMapFrom(v)
	return l
}

// SetTheme returns l in the look of t, as after the user picked another
// theme.
func (l ScrollList[T]) SetTheme(t theme.Theme) ScrollList[T] {
	l.cfg.Theme = t
	return l
}

// SetItems replaces the items and clamps cursor/scroll to the new bounds.
func (l ScrollList[T]) SetItems(items []T) ScrollList[T] {
	l.items = items
	l.list.clamp(len(items))
	return l
}

// Items returns the items (do not write into the slice).
func (l ScrollList[T]) Items() []T { return l.items }

// Len returns the number of items.
func (l ScrollList[T]) Len() int { return len(l.items) }

// SetRender replaces the config's Render function.
func (l ScrollList[T]) SetRender(render func(item T, row RowState) string) ScrollList[T] {
	l.cfg.Render = render
	return l
}

// Cursor returns the current cursor index.
func (l ScrollList[T]) Cursor() int { return l.list.cursor }

// SetViewH stores the available height for navigation and rendering.
// Re-clamps scrollOffset to the new valid range so a larger viewH (from
// controls above the list getting shorter) never leaves an over-large scrollOffset.
func (l ScrollList[T]) SetViewH(h int) ScrollList[T] {
	l.list.viewH = h
	n := len(l.items)
	if maxOff := l.list.clampScrollOff(l.list.scrollOffset, n); l.list.scrollOffset > maxOff {
		l.list.scrollOffset = maxOff
	}
	return l
}

// SetCursor moves the cursor to idx without adjusting scroll.
// Call ScrollToVisible afterwards if the item may be off screen.
func (l ScrollList[T]) SetCursor(idx int) ScrollList[T] { l.list.cursor = idx; return l }

// SwapItems swaps the items at indices i and j, on a copy of the items. No-op
// if either index is out of range or i == j.
func (l ScrollList[T]) SwapItems(i, j int) ScrollList[T] {
	n := len(l.items)
	if i == j || i < 0 || j < 0 || i >= n || j >= n {
		return l
	}
	l.items = slices.Clone(l.items)
	l.items[i], l.items[j] = l.items[j], l.items[i]
	return l
}

// Reset moves cursor and scroll to the top.
func (l ScrollList[T]) Reset() ScrollList[T] {
	l.list.reset()
	return l
}

// ScrollToVisible adjusts scrollOffset so idx is within the visible window
// without moving the cursor.
func (l ScrollList[T]) ScrollToVisible(idx int) ScrollList[T] {
	l.list.scrollToVisible(idx, len(l.items))
	return l
}

// MoveTo moves cursor to idx and centers the scroll window around it.
func (l ScrollList[T]) MoveTo(idx int) ScrollList[T] {
	l.list.moveTo(idx, len(l.items))
	return l
}

// Focus gives the list the keyboard: View shows the cursor.
func (l ScrollList[T]) Focus() ScrollList[T] { l.focused = true; return l }

// Blur takes the keyboard away: View shows no cursor, which still moves. A text
// to read wants HideCursor in the config instead.
func (l ScrollList[T]) Blur() ScrollList[T] { l.focused = false; return l }

// Focused reports whether the list has the keyboard.
func (l ScrollList[T]) Focused() bool { return l.focused }

// SetInactive marks a focused list whose keyboard is elsewhere for now (a
// sidebar, a dialog): View shows the cursor with CursorInactive.
func (l ScrollList[T]) SetInactive(inactive bool) ScrollList[T] { l.inactive = inactive; return l }

// Update handles navigation key messages. Always returns nil Cmd.
func (l ScrollList[T]) Update(msg tea.Msg) (ScrollList[T], tea.Cmd) {
	km, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return l, nil
	}
	n := len(l.items)
	k := l.keys
	if l.cfg.HideCursor {
		switch {
		case key.Matches(km, k.Up):
			l.list.scrollBy(-1, n)
		case key.Matches(km, k.Down):
			l.list.scrollBy(1, n)
		case key.Matches(km, k.PageUp):
			l.list.scrollPage(-1, n)
		case key.Matches(km, k.PageDown):
			l.list.scrollPage(1, n)
		}
		return l, nil
	}
	switch {
	case key.Matches(km, k.Up):
		l.list.up(n, false)
	case key.Matches(km, k.Down):
		l.list.down(n, false)
	case key.Matches(km, k.PageUp):
		l.list.pageUp(n)
	case key.Matches(km, k.PageDown):
		l.list.pageDown(n)
	}
	return l, nil
}

// View renders the visible rows into the stored viewH rows.
func (l ScrollList[T]) View() string {
	n := len(l.items)
	out := l.list.viewItems(n, l.list.viewH, l.cfg.Indicators, l.cfg.IndicatorStyle, func(i int) string {
		isCursor := l.focused && !l.cfg.HideCursor && i == l.list.cursor
		text := l.cfg.Render(l.items[i], RowState{Index: i, Cursor: isCursor})
		if isCursor {
			if l.inactive && l.cfg.CursorInactive.Glyph != "" {
				return l.cfg.CursorInactive.render(text)
			}
			return l.cfg.Cursor.render(text)
		}
		return l.cfg.Indent + text
	})
	if l.Footer != "" {
		out += l.cfg.FooterStyle.Render(l.Footer) + "\n"
	}
	return out
}

// ShortHelp implements help.KeyMap.
func (l ScrollList[T]) ShortHelp() []key.Binding { return l.keys.ShortHelp() }

// FullHelp implements help.KeyMap.
func (l ScrollList[T]) FullHelp() [][]key.Binding { return l.keys.FullHelp() }
