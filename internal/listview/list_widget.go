package listview

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// DefaultScrollOff is the minimum number of visible rows kept above/below the
// cursor (vim-style "scrolloff") when a config leaves ScrollOff at 0. It is
// capped at eff/2 so small viewports degrade gracefully.
const DefaultScrollOff = 3

// NoScrollOff in a config's ScrollOff keeps no rows around the cursor.
const NoScrollOff = -1

// Indicators returns the scroll indicator lines: above for n items above the
// view, below for n items below it.
type Indicators struct {
	Above func(n int) string
	Below func(n int) string
}

// DefaultIndicators returns "  ↑ n above" and "  ↓ n below".
func DefaultIndicators() Indicators {
	return Indicators{
		Above: func(n int) string { return fmt.Sprintf("  ↑ %d above", n) },
		Below: func(n int) string { return fmt.Sprintf("  ↓ %d below", n) },
	}
}

// orDefault fills the functions the caller left nil.
func (in Indicators) orDefault() Indicators {
	d := DefaultIndicators()
	if in.Above == nil {
		in.Above = d.Above
	}
	if in.Below == nil {
		in.Below = d.Below
	}
	return in
}

// scrollOffFrom turns a config's ScrollOff into rows (0 = default).
func scrollOffFrom(cfg int) int {
	switch {
	case cfg == 0:
		return DefaultScrollOff
	case cfg < 0:
		return 0
	}
	return cfg
}

// listWidget manages cursor position, scroll offset, and multi-selection for
// any list view. Set viewH before calling any navigation method.
type listWidget struct {
	cursor       int
	scrollOffset int
	viewH        int
	selected     map[int]bool
	shiftMode    int // 1=selecting, -1=deselecting, 0=inactive; internal to shift navigation
	scrollOff    int // rows kept above/below the cursor
}

func (l *listWidget) effective() int {
	return max(1, l.viewH-2)
}

// effectiveScrollOff returns the scrolloff clamped to eff/2 so the full page
// remains usable on small viewports.
func (l *listWidget) effectiveScrollOff() int {
	so := l.scrollOff
	if half := l.effective() / 2; so > half {
		so = half
	}
	return so
}

func (l *listWidget) clearSelection() {
	l.selected = nil
	l.shiftMode = 0
}

// toggleSelected toggles selection on the cursor item and advances the cursor.
func (l *listWidget) toggleSelected(n int) {
	idx := l.cursor
	if idx >= n {
		return
	}
	if l.selected != nil && l.selected[idx] {
		delete(l.selected, idx)
	} else {
		if l.selected == nil {
			l.selected = make(map[int]bool)
		}
		l.selected[idx] = true
	}
	l.down(n, false)
}

func (l *listWidget) applyShift(idx int) {
	switch l.shiftMode {
	case 1:
		if l.selected == nil {
			l.selected = make(map[int]bool)
		}
		l.selected[idx] = true
	case -1:
		delete(l.selected, idx)
	}
}

// up moves the cursor one step up. If shift is false, plain navigation
// (clears shiftMode). If shift is true, extends or contracts the selection.
func (l *listWidget) up(n int, shift bool) {
	so := l.effectiveScrollOff()
	scrollUpTo := func() {
		target := max(0, l.cursor-so)
		// scrollOffset=1 wastes a row on "↑ 1 above"; show the item directly.
		if target == 1 {
			target = 0
		}
		if l.scrollOffset > target {
			l.scrollOffset = target
		}
	}
	if !shift {
		l.shiftMode = 0
		if l.cursor > 0 {
			l.cursor--
			scrollUpTo()
		}
		return
	}
	if l.shiftMode == 0 {
		if l.selected[l.cursor] {
			l.shiftMode = -1
		} else {
			l.shiftMode = 1
		}
	}
	l.applyShift(l.cursor)
	if l.cursor > 0 {
		l.cursor--
		scrollUpTo()
	}
	l.applyShift(l.cursor)
}

// scrollDownTo adjusts scrollOffset so the cursor is at least so rows from the
// bottom of the visible window, clamped to list bounds.
func (l *listWidget) scrollDownTo(n int) {
	so := l.effectiveScrollOff()
	eff := l.effective()
	target := l.cursor - eff + 1 + so
	if n <= eff {
		target = 0
	} else if target > n-eff-1 {
		// n-eff-1 is the maximum useful scrollOffset: at that offset the view
		// shows eff+1 items with only a top indicator (fills all viewH rows).
		// n-eff would show only eff items, wasting one row and causing the view
		// height to oscillate between frames as the cursor nears the bottom.
		target = n - eff - 1
	}
	if target < 0 {
		target = 0
	}
	// scrollOffset=1 wastes a row on "↑ 1 above"; show the item directly.
	if target == 1 {
		target = 0
	}
	if l.scrollOffset < target {
		l.scrollOffset = target
	}
}

// down moves the cursor one step down. If shift is false, plain navigation
// (clears shiftMode). If shift is true, extends or contracts the selection.
func (l *listWidget) down(n int, shift bool) {
	if !shift {
		l.shiftMode = 0
		if l.cursor < n-1 {
			l.cursor++
			l.scrollDownTo(n)
		}
		return
	}
	if l.shiftMode == 0 {
		if l.selected[l.cursor] {
			l.shiftMode = -1
		} else {
			l.shiftMode = 1
		}
	}
	l.applyShift(l.cursor)
	if l.cursor < n-1 {
		l.cursor++
		l.scrollDownTo(n)
	}
	l.applyShift(l.cursor)
}

// pageUp moves the cursor to the top scrolloff boundary of the current view
// on the first press (snap), then jumps by contextJump on subsequent presses
// so the previous top-boundary item lands at the bottom boundary.
// Special case: when scrollOffset==0 (already at the very top of the list)
// the cursor jumps straight to item 0 so a page-down / page-up pair is a
// round trip back to the start.
func (l *listWidget) pageUp(n int) {
	l.shiftMode = 0
	so := l.effectiveScrollOff()
	eff := l.effective()
	contextJump := max(1, eff-2*so-1)
	topBoundary := l.scrollOffset + so

	if l.scrollOffset == 0 {
		l.cursor = 0
	} else if l.cursor > topBoundary {
		l.cursor = topBoundary
	} else {
		l.cursor -= contextJump
	}
	if l.cursor < 0 {
		l.cursor = 0
	}
	target := max(0, l.cursor-so)
	if target == 1 {
		target = 0
	}
	if l.scrollOffset > target {
		l.scrollOffset = target
	}
}

// pageDown snaps the cursor to the bottom scrolloff boundary on the first press
// (cursor is not yet at the boundary), then jumps by contextJump on subsequent
// presses so the previous bottom-boundary item lands at the top boundary.
// When scrollOffset==0 the top indicator is absent, giving one extra content
// row; the boundary is adjusted accordingly so the landing position has exactly
// scrollOff items visible below the cursor.
func (l *listWidget) pageDown(n int) {
	l.shiftMode = 0
	so := l.effectiveScrollOff()
	eff := l.effective()
	contextJump := max(1, eff-2*so-1)

	// bottomBoundary is the cursor position where exactly so items are visible
	// below it. Use lastVisible to mirror viewItems' own arithmetic so the
	// boundary is correct regardless of which indicators are currently shown.
	bottomBoundary := l.lastVisible(n) - so

	if l.cursor < bottomBoundary {
		l.cursor = bottomBoundary
	} else {
		l.cursor += contextJump
	}
	if n > 0 && l.cursor >= n {
		l.cursor = n - 1
	}
	l.scrollDownTo(n)
}

// scrollBy moves the window by delta rows for a list whose cursor is hidden: the
// offset changes at once, the cursor goes with its first row so that window,
// which keeps the cursor in view, leaves the offset as it is. The offset is
// never 1 (an indicator for one item, see window): a step down from 0 lands on
// 2 and a step up from 2 on 0, so every step changes what the view shows.
func (l *listWidget) scrollBy(delta, n int) {
	if n <= l.viewH {
		l.scrollOffset, l.cursor = 0, 0
		return
	}
	top := n - 1 // below three rows window shows the cursor's row alone
	if l.viewH >= 3 {
		top = l.clampScrollOff(n, n)
	}
	off := min(max(l.scrollOffset+delta, 0), top)
	if off == 1 && l.viewH >= 3 {
		off = 0
		if delta > 0 {
			off = 2
		}
	}
	l.scrollOffset, l.cursor = off, off
}

// scrollPage scrolls by the rows the view shows now, dir -1 up or 1 down: the
// next page starts at the first row the last one hid, so that no row of a text
// is skipped.
func (l *listWidget) scrollPage(dir, n int) {
	off, end := l.window(n, l.viewH)
	l.scrollBy(dir*max(1, end-off), n)
}

// lastVisible returns the index of the last item viewItems renders.
func (l *listWidget) lastVisible(n int) int {
	_, end := l.window(n, l.viewH)
	return max(0, end-1)
}

// window returns the items [off, end) viewItems shows of n items in height
// rows, around the cursor: everything when it fits (no indicators); else the
// scroll offset, moved so the cursor shows. A scroll indicator for a single
// item would take the row the item needs, so the item shows instead: an
// offset of 1 starts at 0, and one item left below takes the indicator's row.
// Fewer than three rows hold no row between two indicators: then the cursor's
// row shows alone, viewItems adds an indicator where a row is left.
func (l listWidget) window(n, height int) (off, end int) {
	if n <= height {
		return 0, n
	}
	if height < 3 {
		c := min(max(l.cursor, 0), n-1)
		if height == 2 && c == 1 {
			return 0, 2 // the item above in place of its indicator
		}
		return c, c + 1
	}
	off = min(max(l.scrollOffset, 0), n-1)
	if off == 1 {
		off = 0
	}
	for range n + 1 { // the offset only moves towards the cursor; bounded for tiny heights
		avail := height
		if off > 0 {
			avail-- // top indicator
		}
		end = min(n, off+avail)
		if end < n {
			end = off + avail - 1 // bottom indicator
			if n-end == 1 {
				end = n
			}
		}
		switch {
		case l.cursor >= end && end < n:
			off++
			if off == 1 {
				off = 2 // past 1: an indicator for one item
			}
		case l.cursor < off:
			off = l.cursor
			if off == 1 {
				off = 0
			}
		default:
			return off, end
		}
	}
	return off, end
}

func (l *listWidget) moveTo(idx, n int) {
	if idx < 0 {
		return
	}
	l.cursor = idx
	off := idx - l.viewH/2
	if off < 0 {
		off = 0
	}
	l.scrollOffset = l.clampScrollOff(off, n)
}

func (l *listWidget) scrollToVisible(idx, n int) {
	if idx < 0 {
		return
	}
	eff := l.effective()
	if idx < l.scrollOffset {
		l.scrollOffset = idx
	} else if idx >= l.scrollOffset+eff {
		l.scrollOffset = l.clampScrollOff(idx-eff+1, n)
	}
}

// clampScrollOff returns off clamped to the safe scroll range [0, n-eff-1].
// At n-eff-1 viewItems fills exactly viewH rows with a top indicator + eff+1
// items; at n-eff it would emit viewH-1 rows, causing height oscillation.
func (l *listWidget) clampScrollOff(off, n int) int {
	if off < 0 {
		return 0
	}
	eff := l.effective()
	if n > eff && off > n-eff-1 {
		return n - eff - 1
	}
	return off
}

func (l *listWidget) reset() {
	l.cursor = 0
	l.scrollOffset = 0
}

func (l *listWidget) clamp(n int) {
	if n == 0 {
		l.cursor = 0
		l.scrollOffset = 0
		return
	}
	if l.cursor >= n {
		l.cursor = n - 1
	}
	if l.scrollOffset > l.cursor {
		l.scrollOffset = l.cursor
	}
	if maxOff := l.clampScrollOff(l.scrollOffset, n); l.scrollOffset > maxOff {
		l.scrollOffset = maxOff
	}
}

// viewItems renders n items into height rows, calling renderItem(i) only for
// the visible items. indicatorStyle is applied to the scroll indicator lines.
// An indicator shows only where a row is left after the items, the top one
// first, so that the list is never higher than height.
func (l listWidget) viewItems(n, height int, ind Indicators, indicatorStyle lipgloss.Style, renderItem func(i int) string) string {
	if n == 0 || height < 1 {
		return ""
	}
	off, end := l.window(n, height)
	left := height - (end - off) // rows for the indicators
	var b strings.Builder
	if off > 0 && left > 0 {
		b.WriteString(indicatorStyle.Render(ind.Above(off)) + "\n")
		left--
	}
	for i := off; i < end; i++ {
		b.WriteString(renderItem(i) + "\n")
	}
	if end < n && left > 0 {
		b.WriteString(indicatorStyle.Render(ind.Below(n-end)) + "\n")
	}
	return b.String()
}
