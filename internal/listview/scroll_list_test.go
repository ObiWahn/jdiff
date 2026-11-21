package listview

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"jdiff/internal/keystest"
)

// testCfg returns a zero-style config for deterministic output in tests.
func testScrollCfg() ScrollListConfig[string] {
	return ScrollListConfig[string]{
		Keys:           keystest.DefaultView("list"),
		Cursor:         MarkerConfig{Glyph: "> ", Style: lipgloss.NewStyle()}, // CursorInactive: the same
		Indent:         "  ",
		IndicatorStyle: lipgloss.NewStyle(),
	}
}

// viewSL renders l focused or not, active or inactive.
func viewSL(l ScrollList[string], focus, inactive bool) string {
	if focus {
		l = l.Focus()
	}
	return l.SetInactive(inactive).View()
}

func makeScrollList(items []string, viewH int) ScrollList[string] {
	l := NewScrollList(testScrollCfg())
	l = l.SetItems(items)
	l = l.SetViewH(viewH)
	return l
}

// ── Navigation ────────────────────────────────────────────────────────────────

func TestScrollList_UpAtTopStaysAtZero(t *testing.T) {
	l := makeScrollList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if l.Cursor() != 0 {
		t.Fatalf("expected cursor 0, got %d", l.Cursor())
	}
}

func TestScrollList_DownAtBottomStaysAtLast(t *testing.T) {
	items := []string{"a", "b", "c"}
	l := makeScrollList(items, 10)
	for range items {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	if l.Cursor() != len(items)-1 {
		t.Fatalf("expected cursor %d, got %d", len(items)-1, l.Cursor())
	}
}

func TestScrollList_DownMovesOne(t *testing.T) {
	l := makeScrollList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if l.Cursor() != 1 {
		t.Fatalf("expected cursor 1, got %d", l.Cursor())
	}
}

func TestScrollList_UpMovesOne(t *testing.T) {
	l := makeScrollList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if l.Cursor() != 1 {
		t.Fatalf("expected cursor 1, got %d", l.Cursor())
	}
}

func TestScrollList_PageDown(t *testing.T) {
	items := make([]string, 20)
	for i := range items {
		items[i] = "item"
	}
	// eff=3, so=min(3,1)=1, jump=eff-so=2; cursor 0→2
	l := makeScrollList(items, 5)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if l.Cursor() != 2 {
		t.Fatalf("expected cursor 2, got %d", l.Cursor())
	}
}

func TestScrollList_PageUp(t *testing.T) {
	items := make([]string, 20)
	for i := range items {
		items[i] = "item"
	}
	l := makeScrollList(items, 5)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	before := l.Cursor()
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	after := l.Cursor()
	if after >= before {
		t.Fatalf("pageUp did not move cursor up: before=%d after=%d", before, after)
	}
}

// TestScrollList_FirstPageDownHasSoItemsBelow verifies that a single page-down
// from cursor=0 leaves exactly scrollOff items visible below the cursor.
// At scrollOffset=0 the view has viewH-1 content rows (only a bottom indicator),
// so the cursor must land at viewH-so-2 (= index 45 for viewH=50, so=3).
func TestScrollList_FirstPageDownHasSoItemsBelow(t *testing.T) {
	items := make([]string, 200)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, 50)
	so := l.list.effectiveScrollOff()
	wantCursor := l.list.viewH - so - 2 // 45: items 46,47,48 visible below

	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})

	if l.Cursor() != wantCursor {
		t.Fatalf("first page-down: want cursor %d (%d items below), got %d (scrollOffset=%d)",
			wantCursor, so, l.Cursor(), l.list.scrollOffset)
	}
}

// TestScrollList_PageDownThenUpReturnsToStart verifies that one page-down from
// cursor=0 followed by one page-up returns the cursor to 0.
func TestScrollList_PageDownThenUpReturnsToStart(t *testing.T) {
	items := make([]string, 200)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, 50)

	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})

	if l.Cursor() != 0 {
		t.Fatalf("page-down then page-up: want cursor 0, got %d", l.Cursor())
	}
}

// TestScrollList_PageUpDownRoundTrip verifies that N page-downs followed by
// N page-ups return to the same cursor position (tested in the interior of
// the list where the jump must be perfectly symmetric).
func TestScrollList_PageUpDownRoundTrip(t *testing.T) {
	items := make([]string, 200)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, 50)

	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	start := l.Cursor()

	const pages = 3
	for i := 0; i < pages; i++ {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	for i := 0; i < pages; i++ {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	}

	if l.Cursor() != start {
		t.Fatalf("round-trip %d page-down / %d page-up: started at %d, ended at %d",
			pages, pages, start, l.Cursor())
	}
}

// TestScrollList_SecondPageDownOldCursorAtTopScrolloff checks that after two
// consecutive page-downs the item that was the cursor before the second press
// is visible at content position scrollOff from the top (the top boundary).
func TestScrollList_SecondPageDownOldCursorAtTopScrolloff(t *testing.T) {
	items := make([]string, 200)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, 50) // viewH=50, eff=48, so=3
	so := l.list.effectiveScrollOff()

	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown}) // land at bottom boundary
	oldCursor := l.Cursor()
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown}) // second page

	posInView := oldCursor - l.list.scrollOffset
	if posInView != so {
		t.Fatalf("after 2nd page-down: old cursor at content position %d in new view (want so=%d), scrollOffset=%d",
			posInView, so, l.list.scrollOffset)
	}
}

// TestScrollList_ViewHeightStable verifies that the view always occupies exactly
// viewH rows regardless of scroll position. A single wasted row at the bottom
// causes Bubbletea to render fewer lines one frame and more the next, leaving
// stale indicator lines visible in the terminal ("↑ N above" stacking up).
func TestScrollList_ViewHeightStable(t *testing.T) {
	const n, viewH = 200, 50
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, viewH)

	check := func(label string) {
		t.Helper()
		out := viewSL(l, true, false)
		// Count rendered lines (trailing newline gives one empty string — ignore it).
		lines := strings.Count(out, "\n")
		if lines != viewH {
			t.Errorf("%s: view has %d lines, want %d (scrollOffset=%d cursor=%d)",
				label, lines, viewH, l.list.scrollOffset, l.list.cursor)
		}
	}

	// Page down to the bottom.
	for i := range 20 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
		check(fmt.Sprintf("pgdn %d", i+1))
	}
	// Page up all the way back.
	for i := range 20 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
		check(fmt.Sprintf("pgup %d", i+1))
	}
}

// TestScrollList_BottomScrollOffOptimal verifies that scrollOffset at the very
// bottom of the list is n-eff-1 (fills all viewH rows) rather than n-eff
// (wastes one row and causes view-height oscillation / stale indicator lines).
func TestScrollList_BottomScrollOffOptimal(t *testing.T) {
	items := make([]string, 200)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, 50) // viewH=50, eff=48
	n := len(items)
	eff := l.list.effective()

	for l.list.cursor < n-1 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}

	wantOff := n - eff - 1 // 151: fills all 50 rows, no wasted row
	if l.list.scrollOffset != wantOff {
		t.Fatalf("at bottom: want scrollOffset=%d (fills viewH rows), got %d (wastes a row, view height oscillates)",
			wantOff, l.list.scrollOffset)
	}
}

// TestScrollList_BottomBoundaryHasSoItemsBelow verifies that after page-up then
// page-down from near the bottom, the cursor sits at a position with exactly
// scrollOff items visible below it.
func TestScrollList_BottomBoundaryHasSoItemsBelow(t *testing.T) {
	items := make([]string, 200)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, 50) // viewH=50, eff=48, so=3
	so := l.list.effectiveScrollOff()
	n := len(items)

	for l.list.cursor < n-1 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})

	// With scrollOffset=n-eff-1, lastVisible=n-1; boundary = n-1-so = n-4.
	wantCursor := n - 1 - so
	if l.Cursor() != wantCursor {
		t.Fatalf("bottom boundary: want cursor %d (%d items below), got %d (scrollOffset=%d)",
			wantCursor, so, l.Cursor(), l.list.scrollOffset)
	}
}

func TestScrollList_PageUpAtTopStaysAtZero(t *testing.T) {
	l := makeScrollList([]string{"a", "b"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if l.Cursor() != 0 {
		t.Fatalf("expected cursor 0, got %d", l.Cursor())
	}
}

// ── SetItems clamps cursor ────────────────────────────────────────────────────

func TestScrollList_SetItemsClampsCursorAfterShrink(t *testing.T) {
	l := makeScrollList([]string{"a", "b", "c", "d"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	// cursor at 3; SetItems shrinks to 2 items and must clamp automatically
	l = l.SetItems([]string{"a", "b"})
	if l.Cursor() != 1 {
		t.Fatalf("expected cursor 1 after SetItems shrink, got %d", l.Cursor())
	}
}

func TestScrollList_SetItemsEmptyListClampsToZero(t *testing.T) {
	l := makeScrollList([]string{"a"}, 10)
	l = l.SetItems(nil)
	if l.Cursor() != 0 {
		t.Fatalf("expected cursor 0 for empty list, got %d", l.Cursor())
	}
}

// ── Reset ─────────────────────────────────────────────────────────────────────

func TestScrollList_Reset(t *testing.T) {
	l := makeScrollList([]string{"a", "b", "c"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	l = l.Reset()
	if l.Cursor() != 0 {
		t.Fatalf("expected cursor 0 after reset, got %d", l.Cursor())
	}
}

// ── View ──────────────────────────────────────────────────────────────────────

func TestScrollList_ViewCursorGlyph(t *testing.T) {
	l := makeScrollList([]string{"alpha", "beta"}, 10)
	out := viewSL(l, true, false)
	if !strings.Contains(out, "> alpha") {
		t.Fatalf("expected cursor glyph on first item, got:\n%s", out)
	}
	if !strings.Contains(out, "  beta") {
		t.Fatalf("expected indent on second item, got:\n%s", out)
	}
}

func TestScrollList_ViewCursorOnSecondItem(t *testing.T) {
	l := makeScrollList([]string{"alpha", "beta"}, 10)
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	out := viewSL(l, true, false)
	if !strings.Contains(out, "  alpha") {
		t.Fatalf("expected indent on first item, got:\n%s", out)
	}
	if !strings.Contains(out, "> beta") {
		t.Fatalf("expected cursor on second item, got:\n%s", out)
	}
}

func TestScrollList_ViewNoFocusUsesIndent(t *testing.T) {
	l := makeScrollList([]string{"alpha"}, 10)
	out := viewSL(l, false, false)
	if strings.Contains(out, "> ") {
		t.Fatalf("unfocused list should not show cursor glyph, got:\n%s", out)
	}
}

func TestScrollList_ViewScrollUpIndicator(t *testing.T) {
	items := make([]string, 10)
	for i := range items {
		items[i] = "item"
	}
	l := makeScrollList(items, 5) // viewH=5, eff=3, so=1, jump=2; 2 page-downs to scroll
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	out := viewSL(l, true, false)
	if !strings.Contains(out, "↑") {
		t.Fatalf("expected ↑ indicator when scrolled down, got:\n%s", out)
	}
}

func TestScrollList_ViewScrollDownIndicator(t *testing.T) {
	items := make([]string, 10)
	for i := range items {
		items[i] = "item"
	}
	l := makeScrollList(items, 5)
	out := viewSL(l, true, false)
	if !strings.Contains(out, "↓") {
		t.Fatalf("expected ↓ indicator when items below, got:\n%s", out)
	}
}

func TestScrollList_ViewFooter(t *testing.T) {
	l := makeScrollList([]string{"alpha"}, 10)
	l.Footer = "[ footer ]"
	out := viewSL(l, true, false)
	if !strings.Contains(out, "[ footer ]") {
		t.Fatalf("expected footer in output, got:\n%s", out)
	}
}

func TestScrollList_ViewEmptyItems(t *testing.T) {
	l := makeScrollList(nil, 10)
	out := viewSL(l, true, false)
	if out != "" {
		t.Fatalf("expected empty output for empty list, got %q", out)
	}
}

// TestScrollList_SetViewHReclamps verifies that calling SetViewH with a LARGER
// height (e.g. after the controls above the list got shorter)
// immediately re-clamps scrollOffset to the new safe maximum. Without this,
// a scrollOffset valid for the old smaller viewH can exceed n-new_eff-1 and
// cause viewItems to output viewH-N lines instead of viewH — "↑ stale above"
// lines accumulate and the footer disappears.
func TestScrollList_SetViewHReclamps(t *testing.T) {
	const n = 200
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}

	// Start with small viewH=40 (eff=38). Navigate to bottom.
	l := makeScrollList(items, 40)
	for l.list.cursor < n-1 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	// scrollOffset should be n-eff-1 = 200-38-1 = 161 for viewH=40.
	if l.list.scrollOffset != 161 {
		t.Fatalf("pre-condition: want scrollOffset=161 at bottom with viewH=40, got %d", l.list.scrollOffset)
	}

	// Now simulate the controls above the list getting shorter (a bar now fits in fewer lines).
	// viewH increases from 40 to 45. Without a re-clamp, scrollOffset=161 > n-43-1=156.
	l = l.SetViewH(45)
	l.Footer = "  200 items"

	out := viewSL(l, true, false)
	parts := strings.Split(out, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	wantTotal := 45 + 1 // viewH + footer
	if len(parts) != wantTotal {
		t.Fatalf("after SetViewH(45): got %d lines, want %d (scrollOffset=%d, n-eff=%d)",
			len(parts), wantTotal, l.list.scrollOffset, n-l.list.effective())
	}
	if parts[len(parts)-1] != "  200 items" {
		t.Fatalf("footer not last line after SetViewH: last line = %q", parts[len(parts)-1])
	}
}

// TestScrollList_ScrollToVisibleBottomHeightStable verifies that
// ScrollToVisible(n-1) does not set scrollOffset to n-eff (which causes
// viewItems to output viewH-1 rows instead of viewH, pushing the footer off
// the bottom — the "total line disappears" bug). The safe maximum is n-eff-1.
func TestScrollList_ScrollToVisibleBottomHeightStable(t *testing.T) {
	const n, viewH = 200, 50
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, viewH)
	l.Footer = "  200 items"

	l = l.ScrollToVisible(n - 1)

	out := viewSL(l, true, false)
	parts := strings.Split(out, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	wantTotal := viewH + 1
	if len(parts) != wantTotal {
		t.Fatalf("after ScrollToVisible(%d): got %d lines, want %d (scrollOffset=%d, n-eff=%d)",
			n-1, len(parts), wantTotal, l.list.scrollOffset, n-l.list.effective())
	}
	if parts[len(parts)-1] != "  200 items" {
		t.Fatalf("footer not last line after ScrollToVisible(%d): last line = %q", n-1, parts[len(parts)-1])
	}
}

// ── ScrollToVisible / MoveTo ──────────────────────────────────────────────────

func TestScrollList_ScrollToVisible(t *testing.T) {
	items := make([]string, 20)
	for i := range items {
		items[i] = "item"
	}
	l := makeScrollList(items, 5)
	l = l.ScrollToVisible(15)
	// cursor has not moved (still 0), but 15 should be in view
	if l.list.scrollOffset > 15 || l.list.scrollOffset+l.list.effective() <= 15 {
		t.Fatalf("item 15 not in view: scrollOffset=%d effective=%d", l.list.scrollOffset, l.list.effective())
	}
}

func TestScrollList_MoveTo(t *testing.T) {
	items := make([]string, 20)
	for i := range items {
		items[i] = "item"
	}
	l := makeScrollList(items, 5)
	l = l.MoveTo(15)
	if l.Cursor() != 15 {
		t.Fatalf("expected cursor 15, got %d", l.Cursor())
	}
}

// TestScrollList_FooterPositionStable verifies that when a Footer is set the
// total output is exactly viewH+1 lines on every navigation step, and the
// footer is always the very last line. Any viewItems height oscillation shifts
// the footer up or down by one row — which is the "total line disappears" bug
// the user observed when scrolling to the bottom.
func TestScrollList_FooterPositionStable(t *testing.T) {
	const n, viewH = 200, 50
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	l := makeScrollList(items, viewH)
	l.Footer = "  200 items"
	wantTotal := viewH + 1 // viewItems(viewH rows) + footer(1 row)
	wantFooter := "  200 items"

	check := func(label string) {
		t.Helper()
		out := viewSL(l, true, false)
		parts := strings.Split(out, "\n")
		// strings.Split always appends an empty string after the trailing newline.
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

	// Down one by one to the last item.
	for i := range n - 1 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		check(fmt.Sprintf("down %d (cursor=%d)", i+1, l.Cursor()))
	}
	// Up one by one back to the top.
	for i := range n - 1 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		check(fmt.Sprintf("up %d (cursor=%d)", i+1, l.Cursor()))
	}
	// Page down to the bottom, page up to the top.
	for i := range 20 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
		check(fmt.Sprintf("pgdn %d", i+1))
	}
	for i := range 20 {
		l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
		check(fmt.Sprintf("pgup %d", i+1))
	}
}

// ── NilCmd ────────────────────────────────────────────────────────────────────

func TestScrollList_UpdateReturnsNilCmd(t *testing.T) {
	l := makeScrollList([]string{"a", "b"}, 10)
	_, cmd := l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if cmd != nil {
		t.Fatal("ScrollList.Update should always return nil Cmd")
	}
}

// TestViewItemsHeightProperty checks viewItems outputs exactly height lines for
// every valid (n, viewH, off) combination where n >= viewH (scrolling is needed).
// When n < viewH all items fit at once and viewItems correctly outputs n lines;
// view.go pads the remainder, so the height invariant only applies when n >= viewH.
func TestViewItemsHeightProperty(t *testing.T) {
	renderItem := func(i int) string { return fmt.Sprintf("item-%d", i) }
	style := lipgloss.NewStyle()

	for viewH := 2; viewH <= 20; viewH++ {
		for n := viewH; n <= 100; n++ { // n >= viewH: scrolling is needed
			lw := listWidget{viewH: viewH, scrollOff: DefaultScrollOff}
			eff := lw.effective()
			maxOff := 0
			if n > eff {
				maxOff = n - eff - 1
			}
			for off := 0; off <= maxOff; off++ {
				lw.scrollOffset = off
				out := lw.viewItems(n, viewH, DefaultIndicators(), style, renderItem)
				lines := strings.Count(out, "\n")
				if lines != viewH {
					t.Errorf("n=%d viewH=%d off=%d: got %d lines, want %d",
						n, viewH, off, lines, viewH)
				}
			}
		}
	}
}

// ── HideCursor: a text to scroll ──────────────────────────────────────────────

func hiddenCursorList(n, viewH int) ScrollList[string] {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("item %d", i)
	}
	cfg := testScrollCfg()
	cfg.HideCursor = true
	return NewScrollList(cfg).SetItems(items).SetViewH(viewH).Focus()
}

func pressSL(l ScrollList[string], code rune, times int) ScrollList[string] {
	for range times {
		l, _ = l.Update(tea.KeyPressMsg{Code: code})
	}
	return l
}

// The first move from the top changes the view at once, whatever the height
// (measured with the cursor: the 4th, the 16th, none of 20 presses).
func TestScrollList_HideCursorFirstStepScrolls(t *testing.T) {
	for _, h := range []int{8, 20, 36} {
		l := hiddenCursorList(100, h)
		before := l.View()
		l = pressSL(l, tea.KeyDown, 1)
		if got := l.View(); got == before || !strings.HasPrefix(got, "  ↑ 2 above\n  item 2\n") {
			t.Errorf("height %d: first down shows\n%s", h, got)
		}
	}
}

// No press is lost: every step down and every step up changes the view until
// the end, the last row shows with no indicator below, the first with none
// above, and a view is never higher than the height. The rule of the
// indicators stays: no view says "↑ 1 above".
func TestScrollList_HideCursorEveryStepChangesTheView(t *testing.T) {
	for h := 1; h <= 12; h++ {
		for _, n := range []int{h, h + 1, h + 2, h + 5, 40} {
			l := hiddenCursorList(n, h)
			top := l.View()
			steps := 0
			for ; steps < 2*n; steps++ {
				next := pressSL(l, tea.KeyDown, 1)
				if next.View() == l.View() {
					break
				}
				l = next
				if v := l.View(); strings.Count(v, "\n") > h || strings.Contains(v, "↑ 1 above") || strings.Contains(v, "> ") {
					t.Fatalf("h=%d n=%d step %d: view\n%s", h, n, steps, v)
				}
			}
			if steps == 2*n {
				t.Fatalf("h=%d n=%d: down never stops", h, n)
			}
			if v := l.View(); !strings.Contains(v, fmt.Sprintf("item %d\n", n-1)) || strings.Contains(v, "below") {
				t.Errorf("h=%d n=%d: the end shows\n%s", h, n, v)
			}
			for range steps {
				next := pressSL(l, tea.KeyUp, 1)
				if next.View() == l.View() {
					t.Fatalf("h=%d n=%d: a step up changed nothing\n%s", h, n, l.View())
				}
				l = next
			}
			if l.View() != top {
				t.Errorf("h=%d n=%d: back at the top shows\n%s\nwant\n%s", h, n, l.View(), top)
			}
		}
	}
}

// A page is what the view shows: the next one starts at the first row the last
// one hid, and page up undoes it.
func TestScrollList_HideCursorPageStartsAtTheFirstHiddenRow(t *testing.T) {
	l := hiddenCursorList(100, 8)
	top := l.View() // item 0 … item 6, "↓ 93 below"
	l = pressSL(l, tea.KeyPgDown, 1)
	if got := l.View(); !strings.HasPrefix(got, "  ↑ 7 above\n  item 7\n") {
		t.Errorf("page down shows\n%s", got)
	}
	l = pressSL(l, tea.KeyPgUp, 1)
	if got := l.View(); got != top {
		t.Errorf("page up shows\n%s\nwant\n%s", got, top)
	}
	l = pressSL(l, tea.KeyPgDown, 100)
	if got := l.View(); !strings.Contains(got, "item 99\n") || strings.Contains(got, "below") {
		t.Errorf("the last page shows\n%s", got)
	}
}

func TestScrollList_HideCursorDrawsNoCursor(t *testing.T) {
	l := hiddenCursorList(20, 8)
	for _, code := range []rune{tea.KeyDown, tea.KeyPgDown} {
		l = pressSL(l, code, 1)
		if v := l.View(); strings.Contains(v, "> ") {
			t.Errorf("cursor drawn after %v:\n%s", code, v)
		}
	}
}

// A shorter list or a changed height leaves a valid window.
func TestScrollList_HideCursorSetItemsAndHeight(t *testing.T) {
	l := hiddenCursorList(100, 8)
	l = pressSL(l, tea.KeyPgDown, 100)
	l = l.SetItems(l.Items()[:10])
	if v := l.View(); strings.Count(v, "\n") > 8 || !strings.Contains(v, "item 9\n") {
		t.Errorf("after SetItems:\n%s", v)
	}
	l = l.SetViewH(20)
	if v := l.View(); strings.Count(v, "\n") != 10 || strings.Contains(v, "above") {
		t.Errorf("after SetViewH:\n%s", v)
	}
}
