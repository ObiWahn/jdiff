package listview

import (
	"charm.land/bubbles/v2/key"

	"jdiff/internal/keymap"
	"jdiff/internal/teakeys"
)

// NavActions are the actions a list needs of the page its Keys name: move and
// page, each a row of two keys, the first going down. A page without one makes
// NewScrollList, NewMarkerList and SetKeys panic (bubble.Need).
var NavActions = []string{"move", "page"}

// SelectActions are the actions a MarkerList with SelectionEnabled needs of its
// Select page: select, select_extend (down, up) and clear_selection. A page
// without one makes NewMarkerList and SetSelectKeys panic (bubble.Need).
var SelectActions = []string{"select", "select_extend", "clear_selection"}

// KeyMap holds the navigation keys both lists share.
type KeyMap struct {
	Up       key.Binding
	Down     key.Binding
	PageUp   key.Binding
	PageDown key.Binding
}

// KeyMapFrom returns the navigation keys of the page v is a view of: the
// actions move (down, up) and page (down, up), each a row of two keys, the
// first going down. An action the page has no row of gives a binding without
// keys: the lists check the page, so only a caller that builds a KeyMap by hand
// sees it.
func KeyMapFrom(v keymap.KeyMapView) KeyMap {
	none := key.Binding{}
	var k KeyMap
	k.Down, k.Up = teakeys.ViewTwoWay(v, "move", none, none)
	k.PageDown, k.PageUp = teakeys.ViewTwoWay(v, "page", none, none)
	return k
}

// ShortHelp implements help.KeyMap: move, once (both ways have one help); a
// hidden row is left out (teakeys.Visible).
func (k KeyMap) ShortHelp() []key.Binding { return teakeys.Visible(k.Down) }

// FullHelp implements help.KeyMap: move and page, each once; a hidden row is
// left out (teakeys.Visible).
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{teakeys.Visible(k.Down, k.PageDown)}
}

// SelectKeyMap holds MarkerList's selection keys.
type SelectKeyMap struct {
	Toggle    key.Binding // toggles the cursor item and moves down
	ShiftUp   key.Binding // extends or shrinks the selection upward
	ShiftDown key.Binding // extends or shrinks the selection downward
	Clear     key.Binding // clears the selection
}

// SelectKeyMapFrom returns the selection keys of the page v is a view of: the
// actions select (Toggle), select_extend (down, up: ShiftDown, ShiftUp) and
// clear_selection. An action the page has no row of gives a binding without
// keys.
func SelectKeyMapFrom(v keymap.KeyMapView) SelectKeyMap {
	none := key.Binding{}
	k := SelectKeyMap{
		Toggle: teakeys.ViewBinding(v, "select", none),
		Clear:  teakeys.ViewBinding(v, "clear_selection", none),
	}
	k.ShiftDown, k.ShiftUp = teakeys.ViewTwoWay(v, "select_extend", none, none)
	return k
}

// bindings are the selection keys a help lists: toggle, extend once, clear.
func (k SelectKeyMap) bindings() []key.Binding {
	return []key.Binding{k.Toggle, k.ShiftDown, k.Clear}
}
