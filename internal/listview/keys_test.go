package listview

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"

	"jdiff/internal/keymap"
	"jdiff/internal/keystest"
)

// The shipped keys give the navigation keys of a list: the arrows and ctrl+n and
// ctrl+p move, pgup and pgdown page; space, shift+arrows and esc select. A page
// may change them.
func TestKeyMapFrom(t *testing.T) {
	km := keystest.Defaults(t)
	k := KeyMapFrom(km.View("list"))
	s := SelectKeyMapFrom(km.View("select"))
	for _, c := range []struct {
		field     string
		got, want key.Binding
	}{
		{"Up", k.Up, keystest.Keys("up", "ctrl+p")}, {"Down", k.Down, keystest.Keys("down", "ctrl+n")},
		{"PageUp", k.PageUp, keystest.Keys("pgup")}, {"PageDown", k.PageDown, keystest.Keys("pgdown")},
		{"Toggle", s.Toggle, keystest.Keys("space")}, {"ShiftUp", s.ShiftUp, keystest.Keys("shift+up")},
		{"ShiftDown", s.ShiftDown, keystest.Keys("shift+down")}, {"Clear", s.Clear, keystest.Keys("esc")},
	} {
		keystest.SameKeys(t, c.field, c.got, c.want)
	}

	km = keystest.Parse(t, `
list = [{ action = "move", keys = ["j", "k"] }]
select = [{ action = "select", keys = ["x"] }]
`)
	k, s = KeyMapFrom(km.View("list")), SelectKeyMapFrom(km.View("select"))
	keystest.SameKeys(t, "Down of j k", k.Down, keystest.Keys("j"))
	keystest.SameKeys(t, "Up of j k", k.Up, keystest.Keys("k"))
	keystest.SameKeys(t, "Toggle of x", s.Toggle, keystest.Keys("x"))
	if k.PageDown.Enabled() || s.Clear.Enabled() {
		t.Errorf("an action not on the page: PageDown %q, Clear %q, want none", k.PageDown.Keys(), s.Clear.Keys())
	}
}

// A list has no keys of its own: it needs pages with its actions, and says so
// when it is made or gets keys.
func TestNeedsItsActions(t *testing.T) {
	panics := func(f func()) (msg string) {
		defer func() {
			if r := recover(); r != nil {
				msg = r.(string)
			}
		}()
		f()
		return ""
	}
	onlyMove := keystest.Parse(t, `list = [{ action = "move", keys = ["down", "up"] }]`).View("list")
	if msg := panics(func() { NewScrollList(ScrollListConfig[string]{Keys: onlyMove}) }); !strings.Contains(msg, "scroll list") || !strings.Contains(msg, "page") || strings.Contains(msg, "move") {
		t.Errorf("a scroll list on a page without page: panic %q", msg)
	}
	if msg := panics(func() { NewScrollList(ScrollListConfig[string]{}) }); !strings.Contains(msg, "Keys is not set") {
		t.Errorf("a scroll list without Keys: panic %q", msg)
	}
	cfg := testMarkerCfg()
	cfg.Select = keystest.Parse(t, `select = [{ action = "select", keys = ["space"] }]`).View("select")
	if msg := panics(func() { NewMarkerList(cfg) }); !strings.Contains(msg, "selection") || !strings.Contains(msg, "select_extend, clear_selection") {
		t.Errorf("a marker list with selection on a page without extend and clear: panic %q", msg)
	}
	cfg.SelectionEnabled = false // no selection: Select is not needed
	if msg := panics(func() { NewMarkerList(cfg) }); msg != "" {
		t.Errorf("a marker list without selection and without a Select page: panic %q", msg)
	}
	if msg := panics(func() { makeMarkerList(nil, 5).SetKeys(onlyMove) }); !strings.Contains(msg, "marker list") {
		t.Errorf("SetKeys on a page without page: panic %q", msg)
	}
	if msg := panics(func() { makeMarkerList(nil, 5).SetSelectKeys(keymap.KeyMapView{}) }); !strings.Contains(msg, "Keys is not set") {
		t.Errorf("SetSelectKeys without a page: panic %q", msg)
	}
	if msg := panics(func() { NewScrollList(testScrollCfg()).SetKeys(keymap.KeyMapView{}) }); !strings.Contains(msg, "scroll list") {
		t.Errorf("SetKeys on the zero view: panic %q", msg)
	}
}

// The help lists move and page once, with the words of their rows, and leaves
// out a hidden row, whose keys still work.
func TestHelpWords(t *testing.T) {
	k := KeyMapFrom(keystest.DefaultView("list"))
	if s := k.ShortHelp(); len(s) != 1 || s[0].Help() != (key.Help{Key: "↑↓", Desc: "move"}) {
		t.Errorf("ShortHelp = %+v, want ↑↓ move once", s)
	}
	if f := k.FullHelp(); len(f) != 1 || len(f[0]) != 2 || f[0][1].Help() != (key.Help{Key: "pgdn/pgup", Desc: "page"}) {
		t.Errorf("FullHelp = %+v, want move and page", f)
	}
	hidden := KeyMapFrom(keystest.Parse(t, `list = [
    { action = "move", keys = ["down", "up"], label = ["move"] },
    { action = "page", keys = ["pgdown", "pgup"], label = ["page"], hidden = true },
]`).View("list"))
	if f := hidden.FullHelp(); len(f) != 1 || len(f[0]) != 1 {
		t.Errorf("FullHelp with page hidden = %+v, want move only", f)
	}
	if !hidden.PageDown.Enabled() || hidden.PageDown.Keys()[0] != "pgdown" {
		t.Errorf("a hidden row's keys must still work: %q", hidden.PageDown.Keys())
	}
}

// A MarkerList is a ScrollList with markers: its default look is the scroll
// look and more, and both lists draw the cursor the same way, the inactive one
// falling back to the cursor when it has no glyph.
func TestStylesHierarchy(t *testing.T) {
	ms, ss := DefaultMarkerStyles(), DefaultScrollStyles()
	if ms.ScrollStyles.Cursor.Glyph != ss.Cursor.Glyph || ms.Indent != ss.Indent || ms.ScrollStyles.CursorInactive.Glyph != ss.CursorInactive.Glyph {
		t.Errorf("the marker look's scroll part %+v differs from the scroll look %+v", ms.ScrollStyles, ss)
	}
	cfg := testScrollCfg()
	l := NewScrollList(cfg).SetItems([]string{"a"}).SetViewH(3).Focus().SetInactive(true)
	if v := l.View(); !strings.HasPrefix(v, "> a") {
		t.Errorf("inactive cursor without a glyph of its own: %q, want the cursor's", v)
	}
	cfg.CursorInactive = MarkerConfig{Glyph: "· "}
	l = NewScrollList(cfg).SetItems([]string{"a"}).SetViewH(3).Focus().SetInactive(true)
	if v := l.View(); !strings.HasPrefix(v, "· a") {
		t.Errorf("inactive cursor with a glyph: %q, want ·", v)
	}
}
