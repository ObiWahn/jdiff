package listview

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"jdiff/internal/keymap"
	"jdiff/internal/keystest"
)

// testKeys is the navigation keys of testMarkerCfg: up, down, pgup and pgdown
// only.
func testKeys() keymap.KeyMapView {
	km, err := keymap.Parse(`list = [
    { action = "move", keys = ["down", "up"] },
    { action = "page", keys = ["pgdown", "pgup"] },
]`, keymap.Spec{Tables: []string{"list"}})
	if err != nil {
		panic(err)
	}
	return km.View("list")
}

func testMarkerCfg() MarkerListConfig[string] {
	plain := lipgloss.NewStyle()
	marker := func(g string) MarkerConfig { return MarkerConfig{Glyph: g, Style: plain} }
	return MarkerListConfig[string]{
		Cursor:          marker("C "),
		CursorInactive:  marker("CI"),
		CursorOnCurrent: marker("CP"),
		CursorOnSelect:  marker("CS"),
		Current:         marker("P "),
		CurrentInactive: marker("D "),
		CurrentOnSelect: marker("PS"),
		Selected:        marker("S "),
		Indent:          "  ",
		IndicatorStyle:  plain,
		FooterStyle:     plain,

		SelectionEnabled: true,
		CurrentEnabled:   true,

		Keys:   testKeys(),
		Select: keystest.DefaultView("select"),
		Actions: []Action{
			{Name: "open", Binding: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open"))},
			{Name: "reply", Binding: key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "reply"))},
			{Name: "delete", Binding: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete"))},
		},
	}
}

// viewML renders l focused or not, active or inactive.
func viewML(l MarkerList[string], focus, inactive bool) string {
	if focus {
		l = l.Focus()
	}
	return l.SetInactive(inactive).View()
}

func makeMarkerList(items []string, viewH int) MarkerList[string] {
	l := NewMarkerList(testMarkerCfg())
	l = l.SetItems(items)
	l = l.SetViewH(viewH)
	return l
}

func keyMsg(s string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

// ── Current marker ────────────────────────────────────────────────────────────

func TestMarkerList_SetCurrentMovesMarker(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l = l.SetCurrent(2)
	if l.currentIdx != 2 {
		t.Fatalf("expected currentIdx=2, got %d", l.currentIdx)
	}
	if l.currentInactive {
		t.Fatal("expected currentInactive=false after SetCurrent(>=0)")
	}
}

func TestMarkerList_SetCurrentNoneClears(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l = l.SetCurrent(1)
	l = l.SetCurrent(CurrentNone)
	if l.currentIdx != -1 {
		t.Fatalf("expected currentIdx=-1 after CurrentNone, got %d", l.currentIdx)
	}
}

func TestMarkerList_SetCurrentDimmedDimsInPlace(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l = l.SetCurrent(1)
	l = l.SetCurrent(CurrentInactive)
	if l.currentIdx != 1 {
		t.Fatalf("expected currentIdx=1 after CurrentInactive, got %d", l.currentIdx)
	}
	if !l.currentInactive {
		t.Fatal("expected currentInactive=true after CurrentInactive")
	}
}

func TestMarkerList_SetCurrentDimmedNoopWhenNotSet(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l = l.SetCurrent(CurrentInactive) // no prior position
	if l.currentIdx != -1 {
		t.Fatalf("CurrentInactive should be noop when not set, got currentIdx=%d", l.currentIdx)
	}
}

func TestMarkerList_SetCurrentBrightAfterDim(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l = l.SetCurrent(2)
	l = l.SetCurrent(CurrentInactive)
	l = l.SetCurrent(2) // re-set bright
	if l.currentInactive {
		t.Fatal("expected currentInactive=false after re-setting with valid idx")
	}
}

// ── Selection ─────────────────────────────────────────────────────────────────

func TestMarkerList_ToggleSelect(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(keyMsg(" "))
	sel := l.Selected()
	if !sel[0] {
		t.Fatalf("expected item 0 selected after Space")
	}
}

func TestMarkerList_ClearSelection(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l, _ = l.Update(keyMsg(" "))
	l = l.ClearSelection()
	if len(l.Selected()) != 0 {
		t.Fatalf("expected empty selection after ClearSelection")
	}
}

func TestMarkerList_EscClearsSelection(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l, _ = l.Update(keyMsg(" "))
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if len(l.Selected()) != 0 {
		t.Fatalf("expected selection cleared by Esc")
	}
}

func TestMarkerList_EscNoopWhenNoSelection(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	cursorBefore := l.Cursor()
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if l.Cursor() != cursorBefore {
		t.Fatalf("Esc with no selection moved cursor from %d to %d", cursorBefore, l.Cursor())
	}
}

func TestMarkerList_ShiftDown(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: []rune("shift+down")[0], Text: "shift+down"})
	// shift+down binding — use the key string directly
	km := tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift}
	l, _ = l.Update(km)
	sel := l.Selected()
	if len(sel) == 0 {
		t.Fatal("expected at least one item selected after shift+down")
	}
}

// ── Action messages ───────────────────────────────────────────────────────────

func TestMarkerList_ActionNothingSelected(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // cursor=1
	_, cmd := l.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected the open ActionMsg cmd")
	}
	msg := cmd()
	pa, ok := msg.(ActionMsg)
	if !ok {
		t.Fatalf("expected the open ActionMsg, got %T", msg)
	}
	if len(pa.Indices) != 1 || pa.Indices[0] != 1 {
		t.Fatalf("expected Indices=[1], got %v", pa.Indices)
	}
}

func TestMarkerList_ActionWithSelection(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(keyMsg(" ")) // select 0, cursor moves to 1
	l, _ = l.Update(keyMsg(" ")) // select 1, cursor moves to 2
	_, cmd := l.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected the open ActionMsg cmd")
	}
	msg := cmd()
	pa, ok := msg.(ActionMsg)
	if !ok {
		t.Fatalf("expected the open ActionMsg, got %T", msg)
	}
	// Should use selected indices [0,1], not cursor
	if len(pa.Indices) != 2 || pa.Indices[0] != 0 || pa.Indices[1] != 1 {
		t.Fatalf("expected Indices=[0,1], got %v", pa.Indices)
	}
}

func TestMarkerList_SecondAction(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	_, cmd := l.Update(keyMsg("w"))
	if cmd == nil {
		t.Fatal("expected the reply ActionMsg cmd")
	}
	msg := cmd()
	if a, ok := msg.(ActionMsg); !ok || a.Name != "reply" {
		t.Fatalf("expected the reply ActionMsg, got %#v", msg)
	}
}

func TestMarkerList_DeleteAction(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	_, cmd := l.Update(keyMsg("d"))
	if cmd == nil {
		t.Fatal("expected the delete ActionMsg cmd")
	}
	msg := cmd()
	if a, ok := msg.(ActionMsg); !ok || a.Name != "delete" {
		t.Fatalf("expected the delete ActionMsg, got %#v", msg)
	}
}

// ── View marker matrix ────────────────────────────────────────────────────────

func TestMarkerList_ViewCursorGlyph(t *testing.T) {
	l := makeMarkerList([]string{"alpha"}, 10)
	out := viewML(l, true, false)
	if !strings.Contains(out, "C alpha") {
		t.Fatalf("expected cursor glyph 'C', got:\n%s", out)
	}
}

func TestMarkerList_ViewCurrentGlyph(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l = l.SetCurrent(1)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // cursor to 1
	// cursor==current → CursorOnCurrent
	out := viewML(l, true, false)
	if !strings.Contains(out, "CPb") {
		t.Fatalf("expected CursorOnCurrent glyph 'CP', got:\n%s", out)
	}
}

func TestMarkerList_ViewCurrentNoCursor(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l = l.SetCurrent(1) // current=1, cursor=0
	out := viewML(l, true, false)
	if !strings.Contains(out, "P b") {
		t.Fatalf("expected Current glyph 'P' on item 1, got:\n%s", out)
	}
}

func TestMarkerList_ViewDimGlyph(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l = l.SetCurrent(0)
	l = l.SetCurrent(CurrentInactive)                   // dim at 0
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // cursor=1
	out := viewML(l, true, false)
	if !strings.Contains(out, "D a") {
		t.Fatalf("expected CurrentInactive 'D' on item 0, got:\n%s", out)
	}
}

func TestMarkerList_ViewCurrentOnSelect(t *testing.T) {
	for _, inactive := range []bool{false, true} {
		l := makeMarkerList([]string{"a", "b", "c"}, 10)
		l = l.SetCurrent(0)
		if inactive {
			l = l.SetCurrent(CurrentInactive)
		}
		l, _ = l.Update(keyMsg(" ")) // select 0, cursor→1
		out := viewML(l, true, false)
		if !strings.Contains(out, "PSa") {
			t.Fatalf("inactive=%v: expected CurrentOnSelect 'PS' on item 0, got:\n%s", inactive, out)
		}
	}
}

func TestMarkerList_ViewCursorOnSelectedCurrent(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l = l.SetCurrent(0)
	l, _ = l.Update(keyMsg(" "))                      // select 0, cursor→1
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyUp}) // cursor back on 0
	out := viewML(l, true, false)
	if !strings.Contains(out, "CPa") {
		t.Fatalf("expected CursorOnCurrent 'CP' on selected current item 0, got:\n%s", out)
	}
}

func TestMarkerList_ViewCurrentOnSelectFallback(t *testing.T) {
	cfg := testMarkerCfg()
	cfg.CurrentOnSelect = MarkerConfig{}
	for _, tc := range []struct {
		inactive bool
		want     string
	}{{false, "P a"}, {true, "D a"}} {
		l := NewMarkerList(cfg).SetItems([]string{"a", "b", "c"}).SetViewH(10)
		l = l.SetCurrent(0)
		if tc.inactive {
			l = l.SetCurrent(CurrentInactive)
		}
		l, _ = l.Update(keyMsg(" ")) // select 0, cursor→1
		out := viewML(l, true, false)
		if !strings.Contains(out, tc.want) {
			t.Fatalf("inactive=%v: expected fallback %q, got:\n%s", tc.inactive, tc.want, out)
		}
	}
}

func TestMarkerList_ViewSelectedGlyph(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l, _ = l.Update(keyMsg(" ")) // select 0, cursor→1
	out := viewML(l, true, false)
	if !strings.Contains(out, "S a") {
		t.Fatalf("expected Selected glyph 'S' on item 0, got:\n%s", out)
	}
}

func TestMarkerList_ViewCursorOnSelected(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	// manually select cursor item without advancing cursor
	l.list.selected = map[int]bool{0: true}
	out := viewML(l, true, false)
	if !strings.Contains(out, "CSa") {
		t.Fatalf("expected CursorOnSelect 'CS' on item 0, got:\n%s", out)
	}
}

func TestMarkerList_ViewIndentWhenNoMarker(t *testing.T) {
	l := makeMarkerList([]string{"a", "b"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // cursor=1
	out := viewML(l, true, false)
	if !strings.Contains(out, "  a") {
		t.Fatalf("expected indent on item 0 with no marker, got:\n%s", out)
	}
}

// ── Config flags ──────────────────────────────────────────────────────────────

func TestMarkerList_SelectionDisabledIgnoresSpaceKey(t *testing.T) {
	cfg := testMarkerCfg()
	cfg.SelectionEnabled = false
	l := NewMarkerList(cfg)
	l = l.SetItems([]string{"a", "b"})
	l = l.SetViewH(10)
	l, _ = l.Update(keyMsg(" "))
	if len(l.Selected()) != 0 {
		t.Fatal("selection should be ignored when SelectionEnabled=false")
	}
}

func TestMarkerList_CurrentDisabledIgnoresSetCurrent(t *testing.T) {
	cfg := testMarkerCfg()
	cfg.CurrentEnabled = false
	l := NewMarkerList(cfg)
	l = l.SetItems([]string{"a", "b"})
	l = l.SetViewH(10)
	l = l.SetCurrent(1)
	if l.currentIdx != -1 {
		t.Fatalf("SetCurrent should be ignored when CurrentEnabled=false, got currentIdx=%d", l.currentIdx)
	}
}

func TestMarkerList_CurrentDisabledNoDimInView(t *testing.T) {
	cfg := testMarkerCfg()
	cfg.CurrentEnabled = false
	l := NewMarkerList(cfg)
	l = l.SetItems([]string{"a", "b"})
	l = l.SetViewH(10)
	l.currentIdx = 1 // set directly (simulating stale state)
	out := viewML(l, true, false)
	if strings.Contains(out, "P ") || strings.Contains(out, "D ") {
		t.Fatalf("current glyphs should not appear when CurrentEnabled=false, got:\n%s", out)
	}
}

// ── Inactive (CursorInactive) ─────────────────────────────────────────────────

func TestMarkerList_ViewCursorInactiveWhenInactive(t *testing.T) {
	l := makeMarkerList([]string{"alpha"}, 10)
	out := viewML(l, true, true) // focused, inactive
	if !strings.Contains(out, "CIalpha") {
		t.Fatalf("expected CursorInactive glyph 'CI', got:\n%s", out)
	}
}

func TestMarkerList_ViewCursorActiveWhenActive(t *testing.T) {
	l := makeMarkerList([]string{"alpha"}, 10)
	out := viewML(l, true, false) // focused, active
	if !strings.Contains(out, "C alpha") {
		t.Fatalf("expected Cursor glyph 'C ', got:\n%s", out)
	}
}

// TestMarkerList_FooterPositionStable mirrors TestScrollList_FooterPositionStable
// for MarkerList, the list with markers.
// The footer must always be at the same position (line viewH+1) regardless of
// scroll position; any height oscillation in viewItems shifts it.
func TestMarkerList_FooterPositionStable(t *testing.T) {
	const n, viewH = 200, 50
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeMarkerList(items, viewH)
	l.Footer = "  200 items"
	wantTotal := viewH + 1
	wantFooter := "  200 items"

	check := func(label string) {
		t.Helper()
		out := viewML(l, true, false)
		parts := strings.Split(out, "\n")
		if len(parts) > 0 && parts[len(parts)-1] == "" {
			parts = parts[:len(parts)-1]
		}
		if len(parts) != wantTotal {
			t.Errorf("%s: got %d lines, want %d (scrollOffset=%d cursor=%d)",
				label, len(parts), wantTotal, l.list.scrollOffset, l.list.cursor)
		}
		if len(parts) > 0 && parts[len(parts)-1] != wantFooter {
			t.Errorf("%s: last line = %q, want %q (footer drifted)",
				label, parts[len(parts)-1], wantFooter)
		}
	}

	for i := range n - 1 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		check(fmt.Sprintf("down %d (cursor=%d)", i+1, l.Cursor()))
	}
	for i := range n - 1 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		check(fmt.Sprintf("up %d (cursor=%d)", i+1, l.Cursor()))
	}
	for i := range 20 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
		check(fmt.Sprintf("pgdn %d", i+1))
	}
	for i := range 20 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
		check(fmt.Sprintf("pgup %d", i+1))
	}
}

// ── Navigation (inherited from ScrollList) ────────────────────────────────────

func TestMarkerList_UpDownNavigation(t *testing.T) {
	l := makeMarkerList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if l.Cursor() != 2 {
		t.Fatalf("expected cursor=2, got %d", l.Cursor())
	}
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if l.Cursor() != 1 {
		t.Fatalf("expected cursor=1, got %d", l.Cursor())
	}
}

// Render learns that the cursor row is drawn inactive (focus elsewhere, e.g.
// a sidebar): RowState.Inactive, so a row can stay unhighlighted then.
func TestMarkerList_RowStateInactive(t *testing.T) {
	var got []RowState
	cfg := testMarkerCfg()
	cfg.Render = func(s string, row RowState) string { got = append(got, row); return s }
	l := NewMarkerList(cfg).SetItems([]string{"a", "b"}).SetViewH(5).Focus()
	_ = l.View()
	if !got[0].Cursor || got[0].Inactive || got[1].Cursor {
		t.Errorf("focused: rows %+v, want row 0 cursor, active", got)
	}
	got = nil
	_ = l.SetInactive(true).View()
	if !got[0].Cursor || !got[0].Inactive {
		t.Errorf("inactive: row 0 %+v, want cursor and inactive", got[0])
	}
}

// CursorAdvanceOnCurrent advances only while the current-item marker is
// active (playing here): with an inactive marker on the cursor row the
// action applies to that row (user 2026-10-31: enter on a dim ♪ plays it).
func TestMarkerList_AdvanceOnlyOnActiveCurrent(t *testing.T) {
	cfg := testMarkerCfg()
	cfg.Actions = []Action{{Name: "play", Binding: key.NewBinding(key.WithKeys("enter")), Advance: CursorAdvanceOnCurrent}}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	play := func(current int) (int, []int) {
		l := NewMarkerList(cfg).SetItems([]string{"a", "b", "c"}).SetViewH(5).Focus().SetCurrent(1).SetCursor(1)
		if current == CurrentInactive {
			l = l.SetCurrent(CurrentInactive)
		}
		l, cmd := l.Update(enter)
		msg, _ := cmd().(ActionMsg)
		return l.Cursor(), msg.Indices
	}
	if cur, idx := play(1); cur != 2 || len(idx) != 1 || idx[0] != 2 {
		t.Errorf("active marker on the cursor: cursor %d, plays %v; want the next row (2)", cur, idx)
	}
	if cur, idx := play(CurrentInactive); cur != 1 || len(idx) != 1 || idx[0] != 1 {
		t.Errorf("inactive marker on the cursor: cursor %d, plays %v; want the cursor row (1)", cur, idx)
	}
}
