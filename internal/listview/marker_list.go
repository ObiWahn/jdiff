package listview

import (
	"fmt"
	"slices"
	"sort"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"jdiff/internal/keymap"
	"jdiff/internal/libtheme"
	"jdiff/internal/teakeys"

	"jdiff/internal/bubble"
)

// Values for SetCurrent besides an index.
const (
	CurrentNone     = -1 // remove the current-item marker
	CurrentInactive = -2 // show the marker in place as inactive (no-op if not set)
)

// CursorAdvanceMode controls when the cursor moves after an action.
type CursorAdvanceMode int

const (
	// CursorAdvanceNever — the cursor stays.
	CursorAdvanceNever CursorAdvanceMode = iota
	// CursorAdvanceAlways — the cursor moves one down (no selection active).
	CursorAdvanceAlways
	// CursorAdvanceOnCurrent — the cursor moves one down only when the
	// active current-item marker is on it (not an inactive one); the action
	// then applies to the row the cursor moved to (e.g. "play the next one"
	// on the playing row).
	CursorAdvanceOnCurrent
)

// Action is a key that emits an ActionMsg with the rows it applies to: the
// selected rows if any, else the cursor row.
type Action struct {
	Name    string
	Binding key.Binding
	Advance CursorAdvanceMode // only when nothing is selected
}

// MarkerListConfig is the full configuration for a MarkerList: the keys, the
// row text, what the list does and the look (MarkerStyles).
// DefaultMarkerListConfig returns one with the default look and the selection
// and the current marker on; a zero look field falls back where noted.
type MarkerListConfig[T any] struct {
	bubble.Common // Keys: the page of the keymap the navigation keys are read from, with the NavActions; required
	MarkerStyles
	// Render returns the text of one row; called only for the visible rows.
	// nil prints the item with fmt.Sprint (a string as it is).
	Render func(item T, row RowState) string

	// SelectionEnabled enables the selection keys.
	SelectionEnabled bool
	// CurrentEnabled enables the current marker and SetCurrent.
	CurrentEnabled bool

	// Select is the page of the keymap the selection keys are read from, with
	// the SelectActions; required with SelectionEnabled. Actions are the
	// action keys.
	Select  keymap.KeyMapView
	Actions []Action
}

// DefaultMarkerListConfig returns a config with the default look
// (DefaultMarkerStyles), the selection and the current marker on; it has no
// keys and no actions, which the caller gives it.
func DefaultMarkerListConfig[T any]() MarkerListConfig[T] {
	return MarkerListConfig[T]{MarkerStyles: DefaultMarkerStyles(), SelectionEnabled: true, CurrentEnabled: true}
}

// MarkerList is a list with configurable markers (cursor, current item,
// selection), optional multi-selection and action keys. Value semantics:
// every method returns an updated copy, and a list never writes into a slice
// it was given.
//
// Use SetItems to update the items — the cursor and scroll are clamped
// automatically. Call SetViewH before Update each frame.
type MarkerList[T any] struct {
	Footer          string
	cfg             MarkerListConfig[T]
	keys            KeyMap
	selKeys         SelectKeyMap
	list            listWidget
	items           []T
	currentIdx      int  // -1 = not set
	currentInactive bool // the current marker is shown as inactive
	focused         bool
	inactive        bool
}

// NewMarkerList constructs an unfocused MarkerList with the given config. It
// panics when cfg.Keys lacks one of NavActions, or, with SelectionEnabled,
// cfg.Select one of SelectActions (bubble.Need).
func NewMarkerList[T any](cfg MarkerListConfig[T]) MarkerList[T] {
	bubble.Need("marker list", cfg.Keys, NavActions...)
	if cfg.SelectionEnabled {
		bubble.Need("marker list selection", cfg.Select, SelectActions...)
	}
	cfg.Indicators = cfg.Indicators.orDefault()
	if cfg.Render == nil {
		cfg.Render = func(item T, _ RowState) string { return fmt.Sprint(item) }
	}
	return MarkerList[T]{cfg: cfg, keys: KeyMapFrom(cfg.Keys), selKeys: SelectKeyMapFrom(cfg.Select), currentIdx: -1, list: listWidget{scrollOff: scrollOffFrom(cfg.ScrollOff)}}
}

// SetKeys returns l with the navigation keys of the page v is a view of, as
// after the user changed them; it panics when v lacks one of NavActions
// (bubble.Need).
func (l MarkerList[T]) SetKeys(v keymap.KeyMapView) MarkerList[T] {
	bubble.Need("marker list", v, NavActions...)
	l.keys = KeyMapFrom(v)
	return l
}

// SetTheme returns l in the look of t, as after the user picked another
// theme.
func (l MarkerList[T]) SetTheme(t theme.Theme) MarkerList[T] {
	l.cfg.Theme = t
	return l
}

// SetSelectKeys returns l with the selection keys of the page v is a view of;
// with SelectionEnabled it panics when v lacks one of SelectActions
// (bubble.Need).
func (l MarkerList[T]) SetSelectKeys(v keymap.KeyMapView) MarkerList[T] {
	if l.cfg.SelectionEnabled {
		bubble.Need("marker list selection", v, SelectActions...)
	}
	l.selKeys = SelectKeyMapFrom(v)
	return l
}

// Cursor returns the current cursor index.
func (l MarkerList[T]) Cursor() int { return l.list.cursor }

// ScrollOffset returns the current scroll offset (for debug display).
func (l MarkerList[T]) ScrollOffset() int { return l.list.scrollOffset }

// ViewH returns the current viewH (for debug display).
func (l MarkerList[T]) ViewH() int { return l.list.viewH }

// SetCursor moves the cursor to idx without adjusting scroll.
func (l MarkerList[T]) SetCursor(idx int) MarkerList[T] { l.list.cursor = idx; return l }

// CurrentIdx returns the index of the current-item marker (-1 if not set).
func (l MarkerList[T]) CurrentIdx() int { return l.currentIdx }

// SetCurrent updates the current-item marker.
//
//	idx >= 0        → move the marker to idx, active
//	CurrentNone     → remove the marker
//	CurrentInactive → show the marker in place as inactive (no-op if not set)
func (l MarkerList[T]) SetCurrent(idx int) MarkerList[T] {
	if !l.cfg.CurrentEnabled {
		return l
	}
	switch {
	case idx >= 0:
		l.currentIdx = idx
		l.currentInactive = false
	case idx == CurrentNone:
		l.currentIdx = -1
		l.currentInactive = false
	case idx == CurrentInactive:
		if l.currentIdx >= 0 {
			l.currentInactive = true
		}
	}
	return l
}

// SetViewH stores the available height for navigation and rendering.
// Re-clamps scrollOffset to the new valid range so a larger viewH (from
// controls above the list getting shorter) never leaves an over-large scrollOffset.
func (l MarkerList[T]) SetViewH(h int) MarkerList[T] {
	l.list.viewH = h
	n := len(l.items)
	if maxOff := l.list.clampScrollOff(l.list.scrollOffset, n); l.list.scrollOffset > maxOff {
		l.list.scrollOffset = maxOff
	}
	return l
}

// SetItems replaces the items and clamps cursor/scroll to the new bounds.
func (l MarkerList[T]) SetItems(items []T) MarkerList[T] {
	l.items = items
	l.list.clamp(len(l.items))
	return l
}

// Items returns the items (do not write into the slice).
func (l MarkerList[T]) Items() []T { return l.items }

// Len returns the number of items.
func (l MarkerList[T]) Len() int { return len(l.items) }

// Item returns the item at idx and whether idx is in range.
func (l MarkerList[T]) Item(idx int) (T, bool) {
	if idx < 0 || idx >= len(l.items) {
		var zero T
		return zero, false
	}
	return l.items[idx], true
}

// SetRender replaces the config's Render function (e.g. when the row layout
// depends on the width).
func (l MarkerList[T]) SetRender(render func(item T, row RowState) string) MarkerList[T] {
	l.cfg.Render = render
	return l
}

// SetItem replaces the item at idx, on a copy of the items. No-op if idx is
// out of range.
func (l MarkerList[T]) SetItem(idx int, item T) MarkerList[T] {
	if idx >= 0 && idx < len(l.items) {
		l.items = slices.Clone(l.items)
		l.items[idx] = item
	}
	return l
}

// SwapItems swaps the items at i and j, on a copy of the items, and moves the
// current marker along if it sits at one of them. No-op if either index is
// out of range.
func (l MarkerList[T]) SwapItems(i, j int) MarkerList[T] {
	n := len(l.items)
	if i == j || i < 0 || j < 0 || i >= n || j >= n {
		return l
	}
	l.items = slices.Clone(l.items)
	l.items[i], l.items[j] = l.items[j], l.items[i]
	if l.cfg.CurrentEnabled && l.currentIdx >= 0 {
		switch l.currentIdx {
		case i:
			l.currentIdx = j
		case j:
			l.currentIdx = i
		}
	}
	return l
}

// SwapUp swaps the cursor item with the one above and moves the cursor up.
// No-op when the cursor is already at the top.
func (l MarkerList[T]) SwapUp() MarkerList[T] {
	c := l.list.cursor
	if c <= 0 {
		return l
	}
	l = l.SwapItems(c, c-1)
	l.list.cursor = c - 1
	return l
}

// SwapDown swaps the cursor item with the one below and moves the cursor down.
// No-op when the cursor is already at the bottom.
func (l MarkerList[T]) SwapDown() MarkerList[T] {
	c := l.list.cursor
	n := len(l.items)
	if c >= n-1 {
		return l
	}
	l = l.SwapItems(c, c+1)
	l.list.cursor = c + 1
	return l
}

// Reset moves cursor and scroll to the top.
func (l MarkerList[T]) Reset() MarkerList[T] {
	l.list.reset()
	return l
}

// ScrollToVisible adjusts scrollOffset so idx is visible without moving cursor.
func (l MarkerList[T]) ScrollToVisible(idx int) MarkerList[T] {
	l.list.scrollToVisible(idx, len(l.items))
	return l
}

// MoveTo moves cursor to idx and centers the scroll window.
func (l MarkerList[T]) MoveTo(idx int) MarkerList[T] {
	l.list.moveTo(idx, len(l.items))
	return l
}

// Selected returns a snapshot of the current selection map (nil if empty).
func (l MarkerList[T]) Selected() map[int]bool {
	if len(l.list.selected) == 0 {
		return nil
	}
	out := make(map[int]bool, len(l.list.selected))
	for k, v := range l.list.selected {
		out[k] = v
	}
	return out
}

// ClearSelection clears all selected items.
func (l MarkerList[T]) ClearSelection() MarkerList[T] {
	l.list.clearSelection()
	return l
}

// Focus gives the list the keyboard: View shows the cursor.
func (l MarkerList[T]) Focus() MarkerList[T] { l.focused = true; return l }

// Blur takes the keyboard away: View shows no cursor.
func (l MarkerList[T]) Blur() MarkerList[T] { l.focused = false; return l }

// Focused reports whether the list has the keyboard.
func (l MarkerList[T]) Focused() bool { return l.focused }

// SetInactive marks a focused list whose keyboard is elsewhere for now (a
// sidebar, a dialog): View shows the cursor with CursorInactive.
func (l MarkerList[T]) SetInactive(inactive bool) MarkerList[T] { l.inactive = inactive; return l }

// activeIndices returns the selected indices (sorted) if any, else []int{cursor}.
func (l MarkerList[T]) activeIndices() []int {
	if len(l.list.selected) > 0 {
		var idxs []int
		for i, ok := range l.list.selected {
			if ok {
				idxs = append(idxs, i)
			}
		}
		sort.Ints(idxs)
		return idxs
	}
	return []int{l.list.cursor}
}

// Update handles navigation, selection, and action key messages.
func (l MarkerList[T]) Update(msg tea.Msg) (MarkerList[T], tea.Cmd) {
	m, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return l, nil
	}
	// Navigation — always handled.
	if l, ok := l.Navigate(m, l.keys); ok {
		return l, nil
	}
	n := len(l.items)
	sel := l.selKeys
	switch {
	// Selection — only when enabled.
	case l.cfg.SelectionEnabled && key.Matches(m, sel.Toggle):
		l.list.toggleSelected(n)
	case l.cfg.SelectionEnabled && key.Matches(m, sel.ShiftUp):
		l.list.up(n, true)
	case l.cfg.SelectionEnabled && key.Matches(m, sel.ShiftDown):
		l.list.down(n, true)
	case l.cfg.SelectionEnabled && key.Matches(m, sel.Clear):
		if len(l.list.selected) > 0 {
			l.list.clearSelection()
		}

	default:
		for _, a := range l.cfg.Actions {
			if key.Matches(m, a.Binding) {
				return l.act(a, n)
			}
		}
	}
	return l, nil
}

// Navigate moves the cursor by msg as the navigation keys k say, and reports
// whether k has msg; Update does it with the list's KeyMap, a caller whose
// keys differ while something else has the keyboard (editlist's search line)
// with its own.
func (l MarkerList[T]) Navigate(msg tea.KeyPressMsg, k KeyMap) (MarkerList[T], bool) {
	n := len(l.items)
	switch {
	case key.Matches(msg, k.Up):
		l.list.up(n, false)
	case key.Matches(msg, k.Down):
		l.list.down(n, false)
	case key.Matches(msg, k.PageUp):
		l.list.pageUp(n)
	case key.Matches(msg, k.PageDown):
		l.list.pageDown(n)
	default:
		return l, false
	}
	return l, true
}

// act emits a's ActionMsg and moves the cursor as a.Advance says.
func (l MarkerList[T]) act(a Action, n int) (MarkerList[T], tea.Cmd) {
	name, selecting := a.Name, len(l.list.selected) > 0
	if a.Advance == CursorAdvanceOnCurrent && !selecting {
		// Only an active marker (playing here): on an inactive one the action
		// applies to the cursor's row.
		if l.currentIdx == l.list.cursor && !l.currentInactive {
			l.list.down(n, false)
		}
		cursor := l.list.cursor
		return l, func() tea.Msg { return ActionMsg{Name: name, Indices: []int{cursor}} }
	}
	idxs := l.activeIndices()
	if a.Advance == CursorAdvanceAlways && !selecting {
		l.list.down(n, false)
	}
	return l, func() tea.Msg { return ActionMsg{Name: name, Indices: idxs} }
}

// View renders the visible rows with their markers into the stored viewH rows.
func (l MarkerList[T]) View() string {
	n := len(l.items)
	out := l.list.viewItems(n, l.list.viewH, l.cfg.Indicators, l.cfg.IndicatorStyle, func(i int) string {
		isCursor := l.focused && i == l.list.cursor
		isCurrent := l.cfg.CurrentEnabled && l.currentIdx >= 0 && i == l.currentIdx
		isSelected := l.cfg.SelectionEnabled && l.list.selected[i]
		label := l.cfg.Render(l.items[i], RowState{Index: i, Cursor: isCursor, Selected: isSelected, Current: isCurrent, Inactive: isCursor && l.inactive})

		switch {
		case isCursor && l.inactive && l.cfg.CursorInactive.Glyph != "":
			return l.cfg.CursorInactive.render(label)
		case isCursor && isCurrent && !l.currentInactive:
			return l.cfg.CursorOnCurrent.render(label)
		case isCursor && isSelected:
			return l.cfg.CursorOnSelect.render(label)
		case isCursor:
			return l.cfg.Cursor.render(label)
		case isCurrent && isSelected && l.cfg.CurrentOnSelect.Glyph != "":
			return l.cfg.CurrentOnSelect.render(label)
		case isCurrent && !l.currentInactive:
			return l.cfg.Current.render(label)
		case isCurrent && l.currentInactive:
			return l.cfg.CurrentInactive.render(label)
		case isSelected:
			return l.cfg.Selected.render(label)
		default:
			return l.cfg.Indent + label
		}
	})
	if l.Footer != "" {
		out += l.cfg.FooterStyle.Render(l.Footer) + "\n"
	}
	return out
}

// ShortHelp implements help.KeyMap: navigation and the actions; a hidden row
// is left out (teakeys.Visible).
func (l MarkerList[T]) ShortHelp() []key.Binding {
	keys := l.keys.ShortHelp()
	for _, a := range l.cfg.Actions {
		keys = append(keys, a.Binding)
	}
	return teakeys.Visible(keys...)
}

// FullHelp implements help.KeyMap: navigation, selection (when enabled) and
// the actions.
func (l MarkerList[T]) FullHelp() [][]key.Binding {
	groups := l.keys.FullHelp()
	if l.cfg.SelectionEnabled {
		groups = append(groups, teakeys.Visible(l.selKeys.bindings()...))
	}
	var actions []key.Binding
	for _, a := range l.cfg.Actions {
		actions = append(actions, a.Binding)
	}
	if actions = teakeys.Visible(actions...); len(actions) > 0 {
		groups = append(groups, actions)
	}
	return groups
}
