package ui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/config"
	"jdiff/internal/diff"
	"jdiff/internal/source"
	"jdiff/internal/termsafe"
)

func newTestFileDiff(a, b []string) *FileDiff {
	m := NewFileDiff(config.Default(), "old", "new", a, b)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	return m
}

// keyMsgs returns the key presses of k: the key k names, as
// tea.KeyPressMsg.String names it, or a key for each character of other
// text, as typing it delivers them.
func keyMsgs(k string) []tea.KeyPressMsg {
	if utf8.RuneCountInString(k) == 1 || strings.Contains(k, "+") || keyCodes[k] != 0 {
		return []tea.KeyPressMsg{keyMsg(k)}
	}
	var msgs []tea.KeyPressMsg
	for _, r := range k {
		msgs = append(msgs, runeKey(string(r)))
	}
	return msgs
}

// keyCodes are the codes of the named keys the tests press.
var keyCodes = map[string]rune{
	"enter": tea.KeyEnter, "tab": tea.KeyTab, "esc": tea.KeyEsc, "backspace": tea.KeyBackspace,
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "f5": tea.KeyF5, "up": tea.KeyUp,
	"down": tea.KeyDown, "space": tea.KeySpace, "delete": tea.KeyDelete, "f8": tea.KeyF8, "f9": tea.KeyF9,
	"left": tea.KeyLeft, "right": tea.KeyRight, "home": tea.KeyHome, "end": tea.KeyEnd,
}

// keyMsg returns the key press named k, with ctrl+ or shift+ before a
// name or character; other text is typed as one key.
func keyMsg(k string) tea.KeyPressMsg {
	mod, name := tea.KeyMod(0), k
	if rest, ok := strings.CutPrefix(k, "ctrl+"); ok {
		mod, name = tea.ModCtrl, rest
	} else if rest, ok := strings.CutPrefix(k, "shift+"); ok {
		mod, name = tea.ModShift, rest
	}
	if code, ok := keyCodes[name]; ok {
		return tea.KeyPressMsg{Code: code, Mod: mod}
	}
	if mod != 0 {
		r, _ := utf8.DecodeRuneInString(name)
		return tea.KeyPressMsg{Code: r, Mod: mod}
	}
	return runeKey(k)
}

func press(m *FileDiff, keys ...string) {
	for _, k := range keys {
		for _, msg := range keyMsgs(k) {
			m.Update(msg)
		}
	}
}

// pressRoot presses keys on the top-level model m, running the returned
// commands like the Bubble Tea runtime does.
func pressRoot(m tea.Model, keys ...string) {
	for _, k := range keys {
		for _, msg := range keyMsgs(k) {
			_, cmd := m.Update(msg)
			for cmd != nil {
				_, cmd = m.Update(cmd())
			}
		}
	}
}

// moveTo puts the cursor on the row showing line of side s.
func moveTo(t *testing.T, m *FileDiff, s side, line int) {
	t.Helper()
	if m.active != s {
		press(m, "tab")
	}
	m.cursor = m.viewOf[m.rowOf[s][line]]
}

func TestEnterMarksAndJumpsToOtherPane(t *testing.T) {
	m := newTestFileDiff([]string{"a", "b"}, []string{"a", "c"})
	press(m, "j", "enter")
	if m.pending == nil || *m.pending != (mark{left, 1}) {
		t.Fatalf("pending = %+v, want left line 1", m.pending)
	}
	if m.active != right {
		t.Errorf("active = %v, want right", m.active)
	}
}

func TestAnchorCreateAndDelete(t *testing.T) {
	m := newTestFileDiff([]string{"foo", "bar"}, []string{"bar", "foo"})

	moveTo(t, m, left, 1)
	press(m, "enter")
	moveTo(t, m, right, 0)
	press(m, "enter")
	if want := []diff.Anchor{{Left: 1, Right: 0}}; !slices.Equal(m.anchors, want) {
		t.Fatalf("anchors = %v, want %v", m.anchors, want)
	}
	if m.pending != nil {
		t.Errorf("pending not cleared")
	}
	if r := m.rows[m.rowOf[left][1]]; !r.Anchored || r.Right != 0 {
		t.Errorf("left line 1 is in row %+v, want anchored to right line 0", r)
	}

	// Enter on the anchored line (either pane) deletes the anchor.
	moveTo(t, m, right, 0)
	press(m, "enter")
	if len(m.anchors) != 0 {
		t.Fatalf("anchors = %v after delete, want none", m.anchors)
	}
}

func TestAnchorStartedFromRightPane(t *testing.T) {
	m := newTestFileDiff([]string{"foo", "bar"}, []string{"bar", "foo"})
	moveTo(t, m, right, 1)
	press(m, "enter")
	if m.active != left {
		t.Fatalf("active = %v, want left", m.active)
	}
	moveTo(t, m, left, 0)
	press(m, "enter")
	if want := []diff.Anchor{{Left: 0, Right: 1}}; !slices.Equal(m.anchors, want) {
		t.Fatalf("anchors = %v, want %v", m.anchors, want)
	}
}

func TestEscAndReenterCancelMark(t *testing.T) {
	m := newTestFileDiff([]string{"a"}, []string{"a"})
	press(m, "enter", "esc")
	if m.pending != nil {
		t.Errorf("esc did not cancel the mark")
	}

	press(m, "tab", "enter", "tab", "enter")
	if m.pending != nil {
		t.Errorf("enter on the marked line did not cancel the mark")
	}
}

func TestCrossingAnchorAsksBeforeReplacing(t *testing.T) {
	a := []string{"1", "2", "3", "4"}
	b := []string{"w", "x", "y", "z"}
	m := newTestFileDiff(a, b)
	m.anchors = []diff.Anchor{{Left: 1, Right: 2}}
	m.realign()

	moveTo(t, m, left, 3)
	press(m, "enter")
	moveTo(t, m, right, 0)
	press(m, "enter")
	if m.replace == nil || !strings.Contains(m.msg, "L2↔R3") {
		t.Fatalf("no replace prompt: replace=%v msg=%q", m.replace, m.msg)
	}
	if want := []diff.Anchor{{Left: 1, Right: 2}}; !slices.Equal(m.anchors, want) {
		t.Fatalf("anchors changed before confirmation: %v", m.anchors)
	}

	press(m, "esc")
	if m.replace != nil || m.pending == nil {
		t.Fatalf("esc should cancel the replace but keep the mark")
	}

	press(m, "enter", "enter")
	if want := []diff.Anchor{{Left: 3, Right: 0}}; !slices.Equal(m.anchors, want) {
		t.Fatalf("anchors = %v after replace, want %v", m.anchors, want)
	}
}

func TestEnterOnFillerDoesNothing(t *testing.T) {
	m := newTestFileDiff([]string{"a"}, []string{"a", "b"})
	press(m, "j", "enter")
	if m.pending != nil {
		t.Errorf("marked a filler row")
	}
}

func TestViewFitsWidth(t *testing.T) {
	m := newTestFileDiff([]string{"\tshort", strings.Repeat("x", 200)}, []string{"\t\tshort", "y"})
	press(m, "enter")
	for i, l := range strings.Split(m.frame(), "\n") {
		if w := ansi.StringWidth(l); w > 80 {
			t.Errorf("line %d is %d columns wide", i, w)
		}
	}
}

// numbered returns lines "prefix0" .. "prefix<n-1>".
func numbered(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s%d", prefix, i)
	}
	return out
}

func folds(view []vrow) []vrow {
	var out []vrow
	for _, v := range view {
		if v.hidden > 0 {
			out = append(out, v)
		}
	}
	return out
}

func TestFoldUnchanged(t *testing.T) {
	// 20 unchanged lines, one change, 20 unchanged lines.
	a := append(append(numbered("x", 20), "old"), numbered("y", 20)...)
	b := append(append(numbered("x", 20), "new"), numbered("y", 20)...)
	m := newTestFileDiff(a, b)

	// Context 3: rows 0-16 and 24-40 are folded around the change at row 20.
	if got, want := folds(m.view), []vrow{{0, 17, 0}, {24, 17, 1}}; !slices.Equal(got, want) {
		t.Fatalf("folds = %v, want %v", got, want)
	}
	if len(m.view) != 9 {
		t.Errorf("%d displayed rows, want 9", len(m.view))
	}
	if !strings.Contains(ansi.Strip(m.frame()), "17 unchanged lines") {
		t.Errorf("fold row not rendered:\n%s", ansi.Strip(m.frame()))
	}

	// On the change, both folds are 4 rows away: space opens the lower one.
	press(m, "]")
	changeRow := m.view[m.cursor].row
	press(m, " ")
	if got, want := folds(m.view), []vrow{{0, 17, 0}}; !slices.Equal(got, want) {
		t.Fatalf("after space: folds = %v, want only the upper one", got)
	}
	if m.view[m.cursor].row != changeRow {
		t.Errorf("cursor moved from row %d to %d", changeRow, m.view[m.cursor].row)
	}
	// Space again closes the same block.
	press(m, " ")
	if got := len(folds(m.view)); got != 2 {
		t.Fatalf("after second space: %d folds, want 2", got)
	}

	// On a fold row, space opens that fold; inside an open block, space
	// closes it and the cursor lands on the fold row.
	press(m, "home", " ")
	if got, want := folds(m.view), []vrow{{24, 17, 1}}; !slices.Equal(got, want) {
		t.Fatalf("after space on the first fold: folds = %v, want %v", got, want)
	}
	press(m, "j", "j", " ")
	if m.cursor != 0 || m.view[0].hidden == 0 || len(folds(m.view)) != 2 {
		t.Errorf("closing from inside: cursor %d, view[0] %v, folds %v", m.cursor, m.view[0], folds(m.view))
	}
	press(m, "enter")
	if m.pending != nil {
		t.Errorf("enter on a fold marked a line")
	}
}

func TestFoldShortRunsAndAnchors(t *testing.T) {
	// One unchanged row between the contexts is shown, not folded.
	a := append(append(numbered("x", 4), "old1"), append(numbered("y", 7), "old2")...)
	b := append(append(numbered("x", 4), "new1"), append(numbered("y", 7), "new2")...)
	m := newTestFileDiff(a, b)
	if got, want := folds(m.view), []vrow(nil); !slices.Equal(got, want) {
		t.Errorf("folds = %v, want none", got)
	}

	// An anchored unchanged line stays visible with its context.
	a, b = numbered("x", 30), numbered("x", 30)
	m = newTestFileDiff(a, b)
	m.anchors = []diff.Anchor{{Left: 15, Right: 15}}
	m.realign()
	if got, want := folds(m.view), []vrow{{0, 12, 0}, {19, 11, 1}}; !slices.Equal(got, want) {
		t.Errorf("folds = %v, want %v", got, want)
	}
}

func TestCollapseUnchangedSetting(t *testing.T) {
	cfg := config.Default()
	cfg.Settings.CollapseUnchanged = false
	a, b := numbered("x", 30), append(numbered("x", 30), "new")
	m := NewFileDiff(cfg, "old", "new", a, b)
	if len(folds(m.view)) != 0 || len(m.blocks) != 1 {
		t.Errorf("collapse_unchanged=false: %d folds, %d blocks, want 0 and 1", len(folds(m.view)), len(m.blocks))
	}
	press(m, " ")
	if len(folds(m.view)) != 1 {
		t.Errorf("space did not fold: %v", m.view)
	}
}

// screenRow returns the screen row of the cursor within the diff body.
func screenRow(m *FileDiff) int { return m.cursor - m.top }

func TestPageKeysKeepScreenRow(t *testing.T) {
	m := newTestFileDiff(numbered("a", 100), numbered("b", 100)) // all changed: no folds
	press(m, "j", "j", "j", "j", "j")
	for _, k := range []string{"pgdown", "ctrl+d", "pgup", "ctrl+u"} {
		top := m.top
		press(m, k)
		if m.pos()-m.top != 5 || m.top == top {
			t.Errorf("%s: screen row %d, top %d (was %d); want row 5 and the window moved", k, m.pos()-m.top, m.top, top)
		}
	}
	// Where the window stops, the cursor stops too.
	for range 10 {
		press(m, "pgdown")
	}
	if last := len(m.screen) - m.bodyHeight(); m.top != last || m.pos()-m.top != 5 {
		t.Errorf("pgdown at the end: top %d, screen row %d; want %d and 5", m.top, m.pos()-m.top, last)
	}
	for range 10 {
		press(m, "pgup")
	}
	if m.top != 0 || m.pos() != 5 {
		t.Errorf("pgup at the start: top %d, cursor %d; want 0 and 5", m.top, m.pos())
	}
}

func TestCursorKeepsScreenRow(t *testing.T) {
	// Changes every 20 lines, so folding changes the rows above the cursor.
	var a, b []string
	for i := range 10 {
		block := numbered(fmt.Sprintf("b%d-", i), 19)
		a = append(append(a, block...), fmt.Sprintf("old%d", i))
		b = append(append(b, block...), fmt.Sprintf("new%d", i))
	}
	cfg := config.Default()
	cfg.Settings.CollapseUnchanged = false
	m := NewFileDiff(cfg, "old", "new", a, b)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20}) // body height 18

	// Line 100 is context after the change at 99; the block below it folds.
	m.cursor = m.viewOf[m.rowOf[left][100]]
	m.top = m.cursor - 7
	press(m, " ")
	if got := screenRow(m); got != 7 || len(folds(m.view)) != 1 {
		t.Errorf("after folding below: screen row %d, %d folds, want 7 and 1", got, len(folds(m.view)))
	}
	// Folding the block above the cursor must not move it either.
	m.cursor = m.viewOf[m.rowOf[left][118]]
	m.top = m.cursor - 7
	press(m, " ")
	if got := screenRow(m); got != 7 || m.view[m.cursor].row != m.rowOf[left][118] {
		t.Errorf("after folding above: screen row %d on row %d, want 7 on row %d",
			got, m.view[m.cursor].row, m.rowOf[left][118])
	}

	// Anchoring keeps the cursor line in place too. The partner line is one
	// row above the marked one, at screen row 4.
	m.cursor = m.viewOf[m.rowOf[left][119]]
	m.top = m.cursor - 5
	press(m, "enter")
	m.cursor = m.viewOf[m.rowOf[right][118]]
	press(m, "enter")
	if len(m.anchors) != 1 {
		t.Fatalf("anchors = %v", m.anchors)
	}
	if got := screenRow(m); got != 4 {
		t.Errorf("after anchoring: screen row %d, want 4", got)
	}
	press(m, "enter")
	if len(m.anchors) != 0 || screenRow(m) != 4 {
		t.Errorf("after removing anchor: anchors %v, screen row %d, want 4", m.anchors, screenRow(m))
	}
}

func TestCursorScreenRowAtFileEdges(t *testing.T) {
	a := append(numbered("x", 40), "old")
	b := append(numbered("x", 40), "new")
	m := newTestFileDiff(a, b)
	press(m, " ")

	// Near the start the view cannot scroll above line 1.
	m.cursor, m.top = 2, 0
	press(m, " ")
	if m.top != 0 || m.cursor != 0 {
		t.Errorf("top %d cursor %d, want both 0 on the first fold", m.top, m.cursor)
	}

	// Shrinking the window keeps the cursor visible.
	press(m, " ")
	m.cursor = m.viewOf[m.rowOf[left][30]]
	m.top = m.cursor - 15
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 8})
	if got := screenRow(m); got < 0 || got >= m.bodyHeight() {
		t.Errorf("cursor off screen after resize: screen row %d, height %d", got, m.bodyHeight())
	}
}

func TestHighlightVisibleWhitespace(t *testing.T) {
	tests := []struct {
		text    string
		spans   []diff.Span
		showAll bool
		want    string
	}{
		{"  x()", []diff.Span{{Start: 0, End: 2}}, false, "··x()"},
		{"\t\tx", []diff.Span{{Start: 1, End: 2}}, false, "    →   x"},
		{"a  b", []diff.Span{{Start: 1, End: 4}}, false, "a··b"},
		{"\tx y", nil, false, "    x y"},
		{"\tx y ", nil, true, "→   x·y·¶"},
		{"\t\tx", []diff.Span{{Start: 1, End: 2}}, true, "→   →   x¶"},
	}
	for _, tt := range tests {
		st := lineStyles{showAll: tt.showAll, lineEnd: "¶"}
		if got := ansi.Strip(highlight(tt.text, tt.spans, st)); got != tt.want {
			t.Errorf("highlight(%q, %v, showAll %v) = %q, want %q", tt.text, tt.spans, tt.showAll, got, tt.want)
		}
	}
}

func TestHighlightMarksWhitespaceChanges(t *testing.T) {
	// Changed whitespace is marked when it is indentation, holds a tab or
	// is more than one space; a single space between changed words is not.
	tests := []struct {
		name  string
		text  string
		spans []diff.Span
		want  string
	}{
		{"words", "x from y", []diff.Span{{Start: 1, End: 6}}, "x from y"},
		{"two spaces", "a   b", []diff.Span{{Start: 2, End: 4}}, "a ··b"},
		{"one tab", "a\tb", []diff.Span{{Start: 1, End: 2}}, "a→  b"},
		{"one space of indentation", "   x", []diff.Span{{Start: 2, End: 3}}, "  ·x"},
		{"indentation then a word", " x y", []diff.Span{{Start: 0, End: 4}}, "·x y"},
	}
	for _, tt := range tests {
		if got := ansi.Strip(highlight(tt.text, tt.spans, lineStyles{})); got != tt.want {
			t.Errorf("%s: highlight(%q, %v) = %q, want %q", tt.name, tt.text, tt.spans, got, tt.want)
		}
	}
}

func TestHighlightTrailingAndLineEnds(t *testing.T) {
	trailing := lipgloss.NewStyle().Background(lipgloss.Color("1"))
	tests := []struct {
		name     string
		text     string
		trailing bool // t
		showAll  bool // w
		want     string
	}{
		{"trailing spaces", "x y  ", true, false, "x y··"},
		{"trailing tab", "x\t", true, false, "x→  "},
		{"only whitespace", "  ", true, false, "··"},
		{"trailing hidden", "x y  ", false, false, "x y  "},
		{"line end with w", "x y", false, true, "x·y¶"},
		{"trailing and line end", "x ", true, true, "x·¶"},
	}
	for _, tt := range tests {
		st := lineStyles{trailing: trailing, showTrailing: tt.trailing, showAll: tt.showAll, lineEnd: "¶"}
		got := highlight(tt.text, nil, st)
		if ansi.Strip(got) != tt.want {
			t.Errorf("%s: highlight(%q) = %q, want %q", tt.name, tt.text, ansi.Strip(got), tt.want)
		}
		if tt.trailing && !strings.Contains(got, "\x1b[41m") {
			t.Errorf("%s: trailing whitespace not in its style: %q", tt.name, got)
		}
	}
}

func TestTrailingToggleAndWrappedLineEnd(t *testing.T) {
	m := newTestFileDiff([]string{"x  "}, []string{"y  "})
	setOption(m, m.cfg, "t")
	if !m.cfg.Settings.ShowTrailing || !strings.Contains(ansi.Strip(m.screenLine(m.screen[0], false)), "y··") {
		t.Errorf("t: setting %v, row %q; want the trailing spaces shown", m.cfg.Settings.ShowTrailing,
			ansi.Strip(m.screenLine(m.screen[0], false)))
	}
	d := newFlowDiff()
	setOption(d, d.cfg, "t")
	if !d.cfg.Settings.ShowTrailing {
		t.Error("t in the file list did not toggle show_trailing")
	}
	pressDiff(d, "f")
	setOption(d, d.cfg, "t")
	if d.cfg.Settings.ShowTrailing {
		t.Error("t in the flow view did not toggle show_trailing")
	}

	// With wrapping, a line as wide as its pane gets a piece for ¶ when w
	// shows line ends.
	m = newTestFileDiff([]string{"same"}, []string{"same"})
	setOption(m, m.cfg, "s")
	setOption(m, m.cfg, "w")
	full := strings.Repeat("x", m.contentWidth(m.width, true))
	m = newTestFileDiff([]string{full}, []string{full})
	setOption(m, m.cfg, "s")
	setOption(m, m.cfg, "w")
	if len(m.screen) != 1 {
		t.Fatalf("a line as wide as the pane takes %d screen lines, want 1", len(m.screen))
	}
	setOption(m, m.cfg, "W")
	if len(m.screen) != 2 || !strings.Contains(ansi.Strip(m.screenLine(m.screen[1], false)), "¶") {
		t.Errorf("w: %d screen lines, want 2 with ¶ on the second", len(m.screen))
	}
}

func TestHighlightCarriageReturn(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		spans   []diff.Span
		showCR  bool // e
		showAll bool // w
		want    string
	}{
		{"unchanged, hidden", "x\r", nil, false, false, "x"},
		{"unchanged, e", "x\r", nil, true, false, "x␍"},
		{"e and w", "x\r", nil, true, true, "x␍¶"},
		{"changed", "x\r", []diff.Span{{Start: 1, End: 2}}, false, false, "x␍"},
		{"changed with a word", "x y\r", []diff.Span{{Start: 2, End: 4}}, false, false, "x y␍"},
		{"w only", "x\r", nil, false, true, "x¶"},
	}
	for _, tt := range tests {
		st := lineStyles{showCR: tt.showCR, showAll: tt.showAll, cr: "␍", lineEnd: "¶"}
		if got := ansi.Strip(highlight(tt.text, tt.spans, st)); got != tt.want {
			t.Errorf("%s: highlight(%q, %v) = %q, want %q", tt.name, tt.text, tt.spans, got, tt.want)
		}
	}
	// The \r is not trailing whitespace.
	st := lineStyles{showTrailing: true, cr: "␍"}
	if got := ansi.Strip(highlight("x  \r", nil, st)); got != "x··" {
		t.Errorf("trailing spaces before \\r: %q, want x··", got)
	}
}

func TestHighlightHiddenChars(t *testing.T) {
	hidden := lipgloss.NewStyle().Background(lipgloss.Color("1"))
	for _, text := range []string{
		"a\u202eb", // right-to-left override: would reorder the text
		"a\u2066b", // left-to-right isolate
		"a\u200bb", // zero-width space
		"a\u200db", // zero-width joiner between letters
		"a\x1bb",   // escape: would start a terminal sequence
		"a\u00adb", // soft hyphen
		"a\u2028b", // line separator
	} {
		got := highlight(text, nil, lineStyles{hidden: hidden})
		if ansi.Strip(got) != "a☠b" || !strings.Contains(got, "\x1b[41m☠") {
			t.Errorf("highlight(%q) = %q, want a☠b with ☠ in the hidden style", text, got)
		}
	}
	if got := termsafe.Text("x\u202ey"); got != "x☠y" {
		t.Errorf("printable: %q, want x☠y", got)
	}
}

// Spaces that take room are visible: they are drawn as they are, and as ·
// while all whitespace is shown. Emoji joined into one sign, as a family,
// show as their emoji, without the joiners, also within changed words and
// what / found.
func TestHighlightVisibleSpacesAndEmoji(t *testing.T) {
	for _, text := range []string{"a\u00a0b", "a\u2003b", "a\u2009b", "a\u3000b"} {
		if got := ansi.Strip(highlight(text, nil, lineStyles{})); got != text {
			t.Errorf("highlight(%q) = %q, want it as it is", text, got)
		}
	}
	if got := ansi.Strip(highlight("a\u3000b\u00a0c", nil, lineStyles{showAll: true})); got != "a· b·c" {
		t.Errorf("showing all whitespace: %q, want a· b·c, the ideographic space two columns", got)
	}
	family := "\U0001F468\u200d\U0001F469\u200d\U0001F467"
	parts := "\U0001F468\U0001F469\U0001F467"
	for _, c := range []struct{ text, want string }{
		{"x " + family + " y", "x " + parts + " y"},
		{"\U0001F3F3\ufe0f\u200d\U0001F308", "\U0001F3F3\ufe0f\U0001F308"},         // rainbow flag
		{"\U0001F469\U0001F3FD\u200d\U0001F4BB", "\U0001F469\U0001F3FD\U0001F4BB"}, // with a skin tone
	} {
		if got := termsafe.Text(c.text); got != c.want {
			t.Errorf("termsafe.Text(%q) = %q, want %q", c.text, got, c.want)
		}
	}
	emph := lipgloss.NewStyle().Bold(true)
	match := lipgloss.NewStyle().Underline(true)
	text := "x " + family + " y"
	got := highlight(text, []diff.Span{{Start: 2, End: len(text) - 2}},
		lineStyles{emph: emph, matches: []diff.Span{{Start: len(text) - 1, End: len(text)}}, match: match})
	if ansi.Strip(got) != "x "+parts+" y" || !strings.Contains(got, emph.Render(parts)) || !strings.Contains(got, match.Render("y")) {
		t.Errorf("emphasized family, y found: %q", got)
	}
	if w := ansi.StringWidth(termsafe.Text(text)); w != 10 {
		t.Errorf("width %d, want 10: three emoji of two columns", w)
	}
}

func TestLineEndChangeShows(t *testing.T) {
	m := newTestFileDiff([]string{"same\r", "x"}, []string{"same\r", "x\r"})
	if m.rows[1].Kind != diff.Change {
		t.Fatalf("x against x\\r: row kind %v, want a change", m.rows[1].Kind)
	}
	if msg := m.msg; msg == "files are identical" {
		t.Error("files that differ in a line end are called identical")
	}
	row := ansi.Strip(m.screenLine(m.screen[1], false))
	if !strings.Contains(row, "x␍") || strings.Count(row, "␍") != 1 {
		t.Errorf("changed line end: %q, want ␍ on the new side only", row)
	}
	if strings.Contains(ansi.Strip(m.screenLine(m.screen[0], false)), "␍") {
		t.Error("unchanged \\r shown without e")
	}
	setOption(m, m.cfg, "e")
	if !m.cfg.Settings.ShowCR || strings.Count(ansi.Strip(m.screenLine(m.screen[0], false)), "␍") != 2 {
		t.Errorf("e: %q, want ␍ on both sides of the unchanged line", ansi.Strip(m.screenLine(m.screen[0], false)))
	}

	// With wrapping, ␍ takes a column only where it is drawn.
	probe := newTestFileDiff([]string{"x"}, []string{"x"})
	full := strings.Repeat("x", probe.contentWidth(80, true)) + "\r"
	m = newTestFileDiff([]string{full, "a"}, []string{full, "b"})
	setOption(m, m.cfg, "s")
	setOption(m, m.cfg, "w")
	if m.rowLines(0, m.screenShape) != 1 {
		t.Errorf("hidden ␍: the full line takes %d screen lines, want 1", m.rowLines(0, m.screenShape))
	}
	setOption(m, m.cfg, "e")
	if m.rowLines(0, m.screenShape) != 2 {
		t.Errorf("e: the full line takes %d screen lines, want 2 for its ␍", m.rowLines(0, m.screenShape))
	}
}

func TestMarksIgnoreCarriageReturn(t *testing.T) {
	m := newTestFileDiff([]string{"a\r", "b\r"}, []string{"a\r", "b\r", "c\r"})
	if line, note, _ := m.markLine(config.Mark{Path: "new", Line: 3, Text: "b"}); line != 1 || note != "" {
		t.Errorf("mark \"b\" in a CRLF file: line %d note %q, want line 2 found by its text", line+1, note)
	}
	moveTo(t, m, right, 2)
	press(m, "m", "q")
	if mk, _ := m.cfg.Mark("q"); mk.Text != "c" {
		t.Errorf("mark set on a CRLF line has text %q, want it without \\r", mk.Text)
	}
}

func TestCutLineMarkers(t *testing.T) {
	probe := newTestFileDiff([]string{"x"}, []string{"x"})
	cw := probe.contentWidth(80, false)
	long := strings.Repeat("abcdefghij", 10)
	exact := strings.Repeat("y", cw)
	m := newTestFileDiff([]string{long, exact, "short"}, []string{long, exact, "short"})
	m.cfg.Settings.CollapseUnchanged = false
	m.realign()
	cell := func(v int, s side) string {
		// The text of one pane, between its separator and the next.
		row := ansi.Strip(m.screenLine(m.screen[m.screenAt[sline{v, 0}]], false))
		parts := strings.Split(row, "│")
		return strings.TrimRight(parts[1+2*int(s)], " ")[1:]
	}
	if got := cell(0, left); !strings.HasSuffix(got, "»") || strings.HasPrefix(got, "«") {
		t.Errorf("long line: %q, want » at its end only", got)
	}
	if got := cell(1, right); strings.Contains(got, "»") {
		t.Errorf("line as wide as the pane: %q, want no marker", got)
	}
	if !strings.Contains(m.screenLine(m.screen[0], false), "\x1b[34m»") {
		t.Errorf("marker not blue: %q", m.screenLine(m.screen[0], false))
	}
	press(m, "l")
	if got := cell(0, left); !strings.HasPrefix(got, "«") || !strings.HasSuffix(got, "»") {
		t.Errorf("scrolled long line: %q, want « and »", got)
	}
	if got := cell(2, left); got != "«" {
		t.Errorf("short line scrolled out of view: %q, want «", got)
	}
	// Scrolled into a wide character, and one at the right edge: the row
	// keeps the width of the view.
	wide := "1234567日本語" + strings.Repeat("語", cw)
	w := newTestFileDiff([]string{wide, "x"}, []string{wide, "y"})
	press(w, "l")
	want := ansi.StringWidth(w.screenLine(w.screen[1], false)) // a row of a short line
	if got := ansi.StringWidth(w.screenLine(w.screen[0], false)); got != want {
		t.Errorf("wide characters at the edges: row %d columns wide, want %d: %q", got, want,
			ansi.Strip(w.screenLine(w.screen[0], false)))
	}

	setOption(m, m.cfg, "w")
	if strings.ContainsAny(ansi.Strip(m.frame()), "«»") {
		t.Errorf("wrapped lines with markers:\n%s", ansi.Strip(m.frame()))
	}
}

func TestHighlightPlainChangedWhitespace(t *testing.T) {
	// W off: changed whitespace looks like unchanged whitespace, plain or,
	// with all whitespace shown, as · and → like the rest; words keep their
	// emphasis.
	tests := []struct {
		text    string
		spans   []diff.Span
		showAll bool
		want    string
	}{
		{"  x()", []diff.Span{{Start: 0, End: 2}}, false, "  x()"},
		{"a  b", []diff.Span{{Start: 1, End: 4}}, false, "a  b"},
		{"\t\tx", []diff.Span{{Start: 1, End: 2}}, true, "→   →   x¶"},
		{"a  b", []diff.Span{{Start: 1, End: 4}}, true, "a··b¶"},
	}
	for _, tt := range tests {
		st := lineStyles{showAll: tt.showAll, plainSpace: true, lineEnd: "¶"}
		if got := ansi.Strip(highlight(tt.text, tt.spans, st)); got != tt.want {
			t.Errorf("plain: highlight(%q, %v, showAll %v) = %q, want %q", tt.text, tt.spans, tt.showAll, got, tt.want)
		}
	}
}

func TestMarkWhitespaceToggle(t *testing.T) {
	m := newTestFileDiff([]string{"a   b"}, []string{"a b"})
	row := m.screenLine(m.screen[0], false)
	if !strings.Contains(ansi.Strip(row), "a ··b") {
		t.Fatalf("the two removed spaces not marked by default: %q", ansi.Strip(row))
	}
	setOption(m, m.cfg, "ctrl+w")
	row = m.screenLine(m.screen[0], false)
	if m.cfg.Settings.MarkWhitespace || strings.Contains(ansi.Strip(row), "·") {
		t.Errorf("W: setting %v, row %q; want the changed space plain", m.cfg.Settings.MarkWhitespace, ansi.Strip(row))
	}
	d := newFlowDiff()
	setOption(d, d.cfg, "ctrl+w")
	if d.cfg.Settings.MarkWhitespace {
		t.Error("W in the file list did not toggle mark_whitespace")
	}
	pressDiff(d, "f")
	setOption(d, d.cfg, "ctrl+w")
	if !d.cfg.Settings.MarkWhitespace {
		t.Error("W in the flow view did not toggle mark_whitespace")
	}
}

func TestShowWhitespacesSetting(t *testing.T) {
	cfg := config.Default()
	cfg.Settings.ShowWhitespaces = true
	m := NewFileDiff(cfg, "old", "new", []string{"\tsame", "x"}, []string{"\tsame", "y"})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	if view := ansi.Strip(m.frame()); !strings.Contains(view, "→   same") {
		t.Errorf("unchanged tab not shown:\n%s", view)
	}
}

// newUnifiedTestFileDiff returns a model with an unchanged, a changed, an
// unchanged and a removed line, nothing folded, in the normal layout.
func newUnifiedTestFileDiff() *FileDiff {
	cfg := config.Default()
	cfg.Settings.CollapseUnchanged = false
	m := NewFileDiff(cfg, "old", "new", []string{"same", "alpha beta", "keep", "gone"}, []string{"same", "alpha gamma", "keep"})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	setOption(m, m.cfg, "s")
	return m
}

func TestUnifiedLayout(t *testing.T) {
	m := newUnifiedTestFileDiff()
	lines := strings.Split(ansi.Strip(m.frame()), "\n")
	for i, want := range []string{" 1 1│ same", "-2  │ alpha beta", "+  2│ alpha gamma", " 3 3│ keep", "-4  │ gone"} {
		if !strings.HasPrefix(lines[i+1], want) {
			t.Errorf("line %d = %q, want prefix %q", i+1, lines[i+1], want)
		}
	}
}

func TestUnifiedCursor(t *testing.T) {
	m := newUnifiedTestFileDiff()
	// j steps through both lines of the changed row.
	var got []string
	for range 4 {
		press(m, "j")
		got = append(got, fmt.Sprintf("%d.%d", m.cursor, m.sub))
	}
	if want := []string{"1.0", "1.1", "2.0", "3.0"}; !slices.Equal(got, want) {
		t.Errorf("j: cursor rows %v, want %v", got, want)
	}
	// Switching layouts keeps the cursor row, and back on the added line.
	press(m, "k", "k")
	setOption(m, m.cfg, "s")
	if m.cursor != 1 || m.pos() != 1 {
		t.Errorf("s to side by side: cursor %d pos %d, want row 1", m.cursor, m.pos())
	}
	setOption(m, m.cfg, "s")
	if m.cursor != 1 || m.pos() != 2 {
		t.Errorf("s to normal: cursor %d pos %d, want the added line of row 1", m.cursor, m.pos())
	}
}

func TestUnifiedShowsAnchors(t *testing.T) {
	m := newUnifiedTestFileDiff()
	setOption(m, m.cfg, "s")
	moveTo(t, m, left, 1)
	press(m, "enter", "enter")
	if len(m.anchors) != 1 {
		t.Fatalf("anchoring side by side: anchors %v", m.anchors)
	}
	setOption(m, m.cfg, "s")
	if lines := strings.Split(ansi.Strip(m.frame()), "\n"); !strings.HasPrefix(lines[2], "◆2  │ alpha beta") ||
		!strings.HasPrefix(lines[3], "◆  2│ alpha gamma") {
		t.Errorf("anchored lines in the normal layout: %q", lines[2:4])
	}
}

// cursorLine returns the screen line under the cursor without styles.
func cursorLine(m *FileDiff) string {
	return ansi.Strip(m.screenLine(m.screen[m.pos()], false))
}

func TestUnifiedMarks(t *testing.T) {
	m := newUnifiedTestFileDiff()
	// An unchanged line without a pending mark takes the old side.
	press(m, "enter")
	if m.pending == nil || *m.pending != (mark{left, 0}) {
		t.Fatalf("enter on an unchanged line: pending %v, want L1", m.pending)
	}
	press(m, "esc")

	// A removed line takes the old side; the mark shows as ●.
	press(m, "j", "j", "j", "j", "enter")
	if m.pending == nil || *m.pending != (mark{left, 3}) || !strings.HasPrefix(cursorLine(m), "●4  │ gone") {
		t.Fatalf("enter on the removed line: pending %v, line %q", m.pending, cursorLine(m))
	}
	// An unchanged line then takes the other side: new line 3.
	press(m, "k", "enter")
	if len(m.anchors) != 1 || m.anchors[0] != (diff.Anchor{Left: 3, Right: 2}) {
		t.Fatalf("anchors %v, want L4↔R3", m.anchors)
	}
	// The cursor stays on the line picked last.
	if m.sub != 1 || !strings.HasPrefix(cursorLine(m), "◆  3│ keep") {
		t.Errorf("cursor after anchoring on %q (sub %d), want the new line 3", cursorLine(m), m.sub)
	}
	// Enter on it removes the anchor and keeps the cursor on that line.
	press(m, "enter")
	if len(m.anchors) != 0 || m.lineAt(right, m.cursor) != 2 {
		t.Errorf("removing: anchors %v, cursor on R%d", m.anchors, m.lineAt(right, m.cursor)+1)
	}
}

func TestAnchorKeepsLastPickOnScreenRow(t *testing.T) {
	// 4 lines that only match when anchored by hand, amid 80 equal lines
	// shown unfolded, so the view can scroll either way.
	a, b := numbered("x", 40), numbered("x", 40)
	a = append(a, "old1", "old2", "old3", "target")
	b = append(b, "new1", "renamed target", "new3", "new4")
	a, b = append(a, numbered("y", 40)...), append(b, numbered("y", 40)...)
	cfg := config.Default()
	cfg.Settings.CollapseUnchanged = false
	m := NewFileDiff(cfg, "old", "new", a, b)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	moveTo(t, m, left, 43)
	press(m, "enter")
	moveTo(t, m, right, 41)
	m.scrollToCursor()
	row := m.pos() - m.top
	press(m, "enter")
	if len(m.anchors) != 1 || m.lineAt(right, m.cursor) != 41 || m.pos()-m.top != row {
		t.Errorf("anchors %v, cursor on R%d at screen row %d, want R42 at %d",
			m.anchors, m.lineAt(right, m.cursor)+1, m.pos()-m.top, row)
	}
}

func TestToggleAllBlocks(t *testing.T) {
	// Changes at lines 10 and 40 of 60: three folded blocks.
	a := numbered("x", 60)
	b := slices.Clone(a)
	b[9], b[39] = "new9", "new39"
	m := newTestFileDiff(a, b)
	if len(folds(m.view)) != 3 {
		t.Fatalf("%d folds at start, want 3", len(folds(m.view)))
	}
	press(m, "]", "ctrl+space")
	if len(folds(m.view)) != 0 {
		t.Errorf("ctrl+space with folds: %d folds left", len(folds(m.view)))
	}
	line := m.lineAt(left, m.cursor)
	press(m, "ctrl+space")
	if len(folds(m.view)) != 3 || m.lineAt(left, m.cursor) != line {
		t.Errorf("ctrl+space without folds: %d folds, cursor on line %d, want 3 and %d",
			len(folds(m.view)), m.lineAt(left, m.cursor), line)
	}
	// One open block is enough to fold all, one folded block to unfold all.
	press(m, " ", "ctrl+space")
	if len(folds(m.view)) != 0 {
		t.Errorf("ctrl+space with one fold opened: %d folds, want all opened", len(folds(m.view)))
	}
}

func TestCursorOnFold(t *testing.T) {
	m := newTestFileDiff(append(numbered("x", 20), "old"), append(numbered("x", 20), "new"))
	if m.view[0].hidden == 0 {
		t.Fatalf("first row %v, want a fold", m.view[0])
	}
	if row := m.screenLine(m.screen[0], true); !regexp.MustCompile(`\x1b\[(\d+;)*7(;\d+)*m ⋯ 17 unchanged lines ⋯ `).MatchString(row) {
		t.Errorf("fold under the cursor %q, want its label inverted", row)
	}
	if row := m.screenLine(m.screen[0], false); strings.Contains(row, "\x1b[7") || strings.Contains(row, ";7m") {
		t.Errorf("fold without the cursor is inverted: %q", row)
	}
}

func TestCursorLine(t *testing.T) {
	reverse := regexp.MustCompile(`\x1b\[(\d+;)*7(;\d+)*m`)
	m := newTestFileDiff([]string{"same", "old"}, []string{"same", "new"})
	for _, layout := range []string{"side by side", "normal"} {
		// The unchanged line: its number reversed in the active pane only,
		// its text bold.
		row := m.screenLine(m.screen[0], true)
		if got := reverse.FindAllStringIndex(row, -1); len(got) != 1 || !strings.HasPrefix(row[got[0][1]:], "1") {
			t.Errorf("%s: cursor line %q, want only the line number reversed", layout, row)
		}
		// Side by side the text is bold on both sides, and so is the line
		// number of the inactive side.
		if want := map[string]int{"side by side": 2, "normal": 1}[layout]; strings.Count(row, "\x1b[1msame") != want {
			t.Errorf("%s: cursor line %q, want its text bold %d times", layout, row, want)
		}
		if layout == "side by side" && !strings.Contains(row, "\x1b[1m1\x1b") {
			t.Errorf("side by side: cursor line %q, want the inactive line number bold", row)
		}
		if plain := m.screenLine(m.screen[0], false); strings.Contains(plain, "\x1b[1m") || reverse.MatchString(plain) {
			t.Errorf("%s: line without cursor is highlighted: %q", layout, plain)
		}
		setOption(m, m.cfg, "s")
	}
}

func TestReloadCarriesAnchors(t *testing.T) {
	m := newTestFileDiff(numbered("x", 10), numbered("x", 10))
	a := m.fileAlign
	a.addAnchor(diff.Anchor{Left: 3, Right: 5}, right, shape{})
	a.addAnchor(diff.Anchor{Left: 7, Right: 8}, right, shape{})

	// Two lines inserted above both anchors on the right: they move along.
	if dropped := a.reload(right, append([]string{"new1", "new2"}, numbered("x", 10)...)); dropped != 0 {
		t.Errorf("insert: %d anchors dropped, want 0", dropped)
	}
	if want := []diff.Anchor{{Left: 3, Right: 7}, {Left: 7, Right: 10}}; !slices.Equal(a.anchors, want) {
		t.Errorf("insert: anchors %v, want %v", a.anchors, want)
	}
	// The line of the second anchor changed: that anchor is dropped.
	lines := slices.Clone(a.lines[right])
	lines[10] = "changed"
	if dropped := a.reload(right, lines); dropped != 1 || !slices.Equal(a.anchors, []diff.Anchor{{Left: 3, Right: 7}}) {
		t.Errorf("change: %d dropped, anchors %v; want 1 and L4↔R8 kept", dropped, a.anchors)
	}
	for _, r := range a.rows {
		if r.Anchored && (r.Left != 3 || r.Right != 7) {
			t.Errorf("rows not realigned: anchored row %+v", r)
		}
	}
}

func TestReloadCancelsMarkAndKeepsFolds(t *testing.T) {
	// Changes at both ends; the fold between them starts at left line 4, x3.
	old := append(append([]string{"old"}, numbered("x", 20)...), "old2")
	m := newTestFileDiff(old, append(append([]string{"new"}, numbered("x", 20)...), "new2"))
	a := m.fileAlign
	press(m, " ") // open the fold
	if len(folds(a.view)) != 0 {
		t.Fatalf("fold not opened: %v", folds(a.view))
	}
	a.pending = &mark{left, 20}
	// Lines inserted into the change at the top on the left: the open fold
	// now starts at left line 7, still x3.
	a.reload(left, append([]string{"y0", "y1", "y2"}, old...))
	if a.pending != nil || a.replace != nil {
		t.Errorf("reload kept the mark %v or prompt %v", a.pending, a.replace)
	}
	if got := folds(a.view); len(got) != 0 {
		t.Errorf("the opened fold closed after the reload: %v", got)
	}
}

func TestViewFollowsItsLineThroughReload(t *testing.T) {
	m := newTestFileDiff(numbered("x", 40), numbered("x", 40))
	m.cfg.Settings.CollapseUnchanged = false
	m.realign()
	moveTo(t, m, left, 30)
	m.reload(left, append(numbered("new", 5), numbered("x", 40)...))
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if l, r := m.lineAt(left, m.cursor), m.lineAt(right, m.cursor); l != 35 || r != 30 {
		t.Errorf("cursor on L%d R%d after 5 lines were inserted above left line 30, want L35 R30", l, r)
	}
	// A changed line under the cursor: the cursor goes by the other side.
	moveTo(t, m, left, 20)
	lines := slices.Clone(m.lines[left])
	lines[20] = "changed"
	m.reload(left, lines)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	if line := m.lineAt(right, m.cursor); line != 15 {
		t.Errorf("cursor on right line %d, want 15, the old partner of the changed line", line)
	}
}

func TestHeaderFocus(t *testing.T) {
	m := newTestFileDiff([]string{"a"}, []string{"b"})
	press(m, "tab") // the new side
	if h := m.header(); !strings.Contains(h, "\x1b[2m old") || !strings.Contains(h, "\x1b[1m new") {
		t.Errorf("side by side: header %q, want the old name faint and the active new one bold", h)
	}
	setOption(m, m.cfg, "s") // the normal layout: one column, no pane has the focus
	if h := m.header(); strings.Contains(h, "\x1b[2m") || !strings.Contains(h, "\x1b[1m old") || !strings.Contains(h, "\x1b[1m new") {
		t.Errorf("normal layout: header %q, want both names bold", h)
	}
}

// wrapLines returns 30 numbered lines, every third one long enough to wrap
// in a view 80 columns wide.
func wrapLines(prefix string) []string {
	lines := numbered(prefix, 30)
	for i := 0; i < len(lines); i += 3 {
		lines[i] = strings.Repeat("word ", 40) + lines[i]
	}
	return lines
}

// cursorRow returns the screen row of the cursor of m, counting the pieces
// of wrapped lines.
func cursorRow(m *FileDiff) int { return m.pos() - m.top }

func TestWrapKeepsCursorLine(t *testing.T) {
	b := wrapLines("x")
	b[12] = "changed " + b[12]
	m := newTestFileDiff(wrapLines("x"), b)
	m.cfg.Settings.CollapseUnchanged = false
	m.realign()
	moveTo(t, m, right, 15)
	m.scrollToCursor()
	row, lines := cursorRow(m), len(m.screen)

	setOption(m, m.cfg, "w")
	if m.lineAt(right, m.cursor) != 15 || cursorRow(m) != row {
		t.Errorf("r: cursor on line %d at screen row %d, want line 15 at row %d", m.lineAt(right, m.cursor), cursorRow(m), row)
	}
	if len(m.screen) <= lines || !strings.Contains(ansi.Strip(m.frame()), "↪") {
		t.Errorf("r: %d screen lines, %d before; long lines should wrap with ↪", len(m.screen), lines)
	}
	if line := rawText(m.frame(), 80); line != "" {
		t.Errorf("r: line wider than the view: %q", line)
	}
	// The cursor moves through the pieces of a wrapped line.
	moveTo(t, m, right, 18)
	m.sub = 0
	press(m, "j")
	if m.lineAt(right, m.cursor) != 18 || m.sub != 1 {
		t.Errorf("j on wrapped line 18: line %d sub %d, want its second piece", m.lineAt(right, m.cursor), m.sub)
	}
	moveTo(t, m, right, 15)
	m.sub = 0
	m.scrollToCursor()
	row = cursorRow(m)
	setOption(m, m.cfg, "w")
	if m.lineAt(right, m.cursor) != 15 || cursorRow(m) != row || len(m.screen) != lines {
		t.Errorf("r off: cursor on line %d at row %d with %d screen lines, want line 15 at row %d with %d",
			m.lineAt(right, m.cursor), cursorRow(m), len(m.screen), row, lines)
	}
}

func TestWrapKeepsSideInNormalLayout(t *testing.T) {
	a, b := wrapLines("x"), wrapLines("x")
	b[6] = "changed " + b[6] // a changed row of two wrapped lines
	m := newTestFileDiff(a, b)
	setOption(m, m.cfg, "s")
	moveTo(t, m, right, 6)
	m.sub = 1 // the new line of the changed row
	setOption(m, m.cfg, "w")
	if s, piece := m.unifiedPiece(m.cursor, m.sub, m.screenShape); s != right || piece != 0 {
		t.Fatalf("r: cursor on side %d piece %d, want the new line's first piece", s, piece)
	}
	press(m, "j", "enter")
	if s, piece := m.unifiedPiece(m.cursor, m.sub, m.screenShape); s != right || piece != 1 {
		t.Errorf("enter on the new line's second piece: cursor on side %d piece %d, want it to stay", s, piece)
	}
	if m.pending == nil || m.pending.side != right || m.pending.line != 6 {
		t.Errorf("enter on a piece of new line 6 marked %+v", m.pending)
	}
	press(m, "esc")
	setOption(m, m.cfg, "w")
	if m.lineAt(right, m.cursor) != 6 || m.sub != 1 {
		t.Errorf("r off: cursor on line %d sub %d, want the new line 6, sub 1", m.lineAt(right, m.cursor), m.sub)
	}
}

func TestWrapFollowsResize(t *testing.T) {
	m := newTestFileDiff(wrapLines("x"), wrapLines("y"))
	m.cfg.Settings.CollapseUnchanged = false
	m.realign()
	setOption(m, m.cfg, "w")
	moveTo(t, m, right, 15)
	m.sub = 0
	m.scrollToCursor()
	lines := len(m.screen)
	m.Update(tea.WindowSizeMsg{Width: 50, Height: 20})
	if m.lineAt(right, m.cursor) != 15 || len(m.screen) <= lines {
		t.Errorf("narrower: cursor on line %d, %d screen lines (%d before); want line 15 and more pieces",
			m.lineAt(right, m.cursor), len(m.screen), lines)
	}
	if line := rawText(m.frame(), 50); line != "" {
		t.Errorf("narrower: line wider than the view: %q", line)
	}
}

func TestBoldChangesToggle(t *testing.T) {
	bold := regexp.MustCompile(`\x1b\[(\d+;)*1(;\d+)*m`)
	// emph returns the escape sequence that styles the changed word "c".
	word := regexp.MustCompile(`(\x1b\[[0-9;]*m)c\x1b\[0?m`)
	emph := func(row string) string {
		if m := word.FindStringSubmatch(row); m != nil {
			return m[1]
		}
		return ""
	}
	m := newTestFileDiff([]string{"same", "x := compute(a, b)"}, []string{"same", "x := compute(a, c)"})
	row := m.screenLine(m.screen[1], false)
	if !bold.MatchString(emph(row)) {
		t.Fatalf("changed word %q in %q, want bold by default", emph(row), row)
	}
	color := strings.TrimPrefix(strings.TrimPrefix(bold.FindString(emph(row)), "\x1b["), "1;")

	setOption(m, m.cfg, "b")
	if m.cfg.Settings.BoldChanges {
		t.Fatal("b did not turn off bold_changes")
	}
	row = m.screenLine(m.screen[1], false)
	if bold.MatchString(row) {
		t.Errorf("b: changed line %q is still bold", row)
	}
	if !strings.Contains(emph(row), strings.TrimSuffix(color, "m")) {
		t.Errorf("b: changed word %q lost its color %q", emph(row), color)
	}
	if cur := m.screenLine(m.screen[0], true); !strings.Contains(cur, "\x1b[1msame") {
		t.Errorf("b: cursor line %q, want it still bold", cur)
	}
	setOption(m, m.cfg, "b")
	if !m.cfg.Settings.BoldChanges || !bold.MatchString(emph(m.screenLine(m.screen[1], false))) {
		t.Error("b again: changed word not bold")
	}

	// The file list and the flow view toggle the same setting.
	d := newFlowDiff()
	setOption(d, d.cfg, "b")
	if d.cfg.Settings.BoldChanges {
		t.Error("b in the file list did not toggle bold_changes")
	}
	pressDiff(d, "f")
	setOption(d, d.cfg, "b")
	if !d.cfg.Settings.BoldChanges {
		t.Error("b in the flow view did not toggle bold_changes")
	}
}

// screenTexts returns the screen lines of m without styles and trailing
// blanks.
func screenTexts(m *FileDiff) []string {
	var out []string
	for _, s := range m.screen {
		out = append(out, strings.TrimRight(ansi.Strip(m.screenLine(s, false)), " "))
	}
	return out
}

func TestNormalLayoutShowsBlocks(t *testing.T) {
	m := newTestFileDiff([]string{"same", "old1", "old2", "old3", "end"}, []string{"same", "new1", "new2", "add", "add2", "end"})
	setOption(m, m.cfg, "s")
	// As git diff: the old lines of the block, then the new ones.
	want := []string{"1 1│ same", "2  │ old1", "3  │ old2", "4  │ old3", "  2│ new1", "  3│ new2", "  4│ add", "  5│ add2", "5 6│ end"}
	got := screenTexts(m)
	for i := range want {
		if i >= len(got) || !strings.HasSuffix(got[i], want[i]) {
			t.Fatalf("normal layout:\n%s\nwant lines ending in\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	// The cursor walks the old block, then the new one, and back.
	press(m, "home", "]")
	if s := m.unifiedSide(spot{m.cursor, m.sub, m.active}, m.screenShape); s != left || m.lineAt(left, m.cursor) != 1 {
		t.Errorf("]: cursor on side %d line %d, want old1, the top of the block", s, m.lineAt(s, m.cursor))
	}
	press(m, "j", "j", "j")
	if s := m.unifiedSide(spot{m.cursor, m.sub, m.active}, m.screenShape); s != right || m.lineAt(right, m.cursor) != 1 {
		t.Errorf("j past the old block: side %d, new line %d; want new1", s, m.lineAt(right, m.cursor))
	}
	press(m, "k")
	if s := m.unifiedSide(spot{m.cursor, m.sub, m.active}, m.screenShape); s != left || m.lineAt(left, m.cursor) != 3 {
		t.Errorf("k back: side %d, old line %d; want old3", s, m.lineAt(left, m.cursor))
	}
	// Switching the layout keeps the line: new2, side by side and back.
	press(m, "j", "j")
	row := cursorRow(m)
	setOption(m, m.cfg, "s", "s")
	if s := m.unifiedSide(spot{m.cursor, m.sub, m.active}, m.screenShape); s != right || m.lineAt(right, m.cursor) != 2 || cursorRow(m) != row {
		t.Errorf("s s on new2: side %d new line %d row %d, want new2 at row %d", s, m.lineAt(right, m.cursor), cursorRow(m), row)
	}
}

func TestNormalLayoutBlockStartsWithOldLine(t *testing.T) {
	// Anchoring X to Y splits the block: an inserted line, then the
	// anchored change. Its old line X is the block's first screen line.
	m := newTestFileDiff([]string{"a", "X", "b"}, []string{"a", "ins", "Y", "b"})
	m.fileAlign.addAnchor(diff.Anchor{Left: 1, Right: 2}, right, shape{})
	m.realign()
	setOption(m, m.cfg, "s")
	press(m, "home", "]")
	if got := strings.TrimRight(ansi.Strip(m.screenLine(m.screen[m.pos()], false)), " "); !strings.HasSuffix(got, "│ X") {
		t.Errorf("]: cursor on %q, want the block's first line, old X:\n%s", got, strings.Join(screenTexts(m), "\n"))
	}
}

// A message lasts until the next key, as in the other views.
func TestKeyClearsMessage(t *testing.T) {
	a, b := numbered("x", 30), numbered("x", 30)
	b[5], b[20] = "new5", "new20"
	m := newTestFileDiff(a, b)
	press(m, "]", "]", "]")
	if m.msg != "no more changes" {
		t.Fatalf("] past the last change: msg %q", m.msg)
	}
	press(m, "[")
	if m.msg != "" {
		t.Errorf("[ to a change: msg %q", m.msg)
	}
	for _, k := range []string{"j", "k", "l", "h", "tab", "ctrl+d", "ctrl+u", "x"} {
		m.msg = "x0"
		press(m, k)
		if m.msg != "" {
			t.Errorf("%s: msg %q", k, m.msg)
		}
	}
	// A key with a message of its own shows that.
	press(m, "m")
	if m.msg != "set mark: press a letter" {
		t.Errorf("m: msg %q", m.msg)
	}
}

// The prompt of a pending mark stays while the mark waits, after a message of
// another key too.
func TestMarkPromptStays(t *testing.T) {
	const prompt = "marked L4, pick the matching line (esc cancels)"
	status := func(m *FileDiff) string { return ansi.Strip(m.status()) }
	m := newTestFileDiff(numbered("x", 10), numbered("y", 10))
	moveTo(t, m, left, 3)
	press(m, "enter")
	for _, k := range []string{"j", "k", "tab"} {
		press(m, k)
		if !strings.Contains(status(m), prompt) {
			t.Errorf("%s: status %q", k, status(m))
		}
	}
	press(m, "'", "q")
	if !strings.Contains(status(m), "no mark q") {
		t.Errorf("' q: status %q", status(m))
	}
	press(m, "j")
	if !strings.Contains(status(m), prompt) {
		t.Errorf("after the message: status %q", status(m))
	}
	press(m, "esc")
	if !strings.Contains(status(m), "mark cancelled") {
		t.Errorf("esc: status %q", status(m))
	}
	press(m, "j")
	if strings.Contains(status(m), "marked") || !strings.Contains(status(m), "enter mark/anchor") {
		t.Errorf("mark cancelled, j: status %q", status(m))
	}
	// Anchoring ends it too.
	moveTo(t, m, left, 3)
	press(m, "enter")
	moveTo(t, m, right, 3)
	press(m, "enter", "j")
	if len(m.anchors) != 1 || !strings.Contains(status(m), "enter mark/anchor") {
		t.Errorf("anchored, j: anchors %v, status %q", m.anchors, status(m))
	}
}

func TestFlowMarkPromptStays(t *testing.T) {
	d := NewDiff(config.Default(), []source.File{
		modified("x0", numbered("x", 10), numbered("y", 10)),
		modified("x1", []string{"x"}, []string{"y"}),
	})
	d.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	view := func() string { return ansi.Strip(d.frame()) }
	pressDiff(d, "f", "j", "enter")
	prompt := d.flow.msg
	if !strings.HasPrefix(prompt, "marked ") {
		t.Fatalf("enter: msg %q", prompt)
	}
	for _, k := range []string{"j", "k", "tab"} {
		pressDiff(d, k)
		if !strings.Contains(view(), prompt) {
			t.Errorf("%s: no prompt:\n%s", k, view())
		}
	}
	// Also with the cursor in another file than the mark.
	pressDiff(d, "n")
	if _, file, _ := d.flow.position(); file != 1 || !strings.Contains(view(), prompt) {
		t.Errorf("n: file %d:\n%s", file, view())
	}
	pressDiff(d, "'", "q")
	if !strings.Contains(view(), "no mark q") {
		t.Errorf("' q:\n%s", view())
	}
	pressDiff(d, "j")
	if !strings.Contains(view(), prompt) {
		t.Errorf("after the message:\n%s", view())
	}
	pressDiff(d, "esc")
	if !strings.Contains(view(), "mark cancelled") {
		t.Errorf("esc:\n%s", view())
	}
	pressDiff(d, "k")
	if strings.Contains(view(), "marked ") {
		t.Errorf("mark cancelled, k:\n%s", view())
	}
}

func TestScrollsSideways(t *testing.T) {
	m := newTestFileDiff([]string{"x0"}, []string{"x1"})
	for _, c := range []struct {
		key  string
		want int
	}{{"l", 8}, {"right", 16}, {"h", 8}, {"left", 0}, {"h", 0}} {
		press(m, c.key)
		if m.xoff != c.want {
			t.Errorf("%s: xoff %d, want %d", c.key, m.xoff, c.want)
		}
	}
}

func TestChangesBothWays(t *testing.T) {
	a, b := numbered("x", 30), numbered("x", 30)
	b[5], b[20] = "new5", "new20"
	m := newTestFileDiff(a, b)
	m.cfg.Settings.CollapseUnchanged = false
	m.realign()
	for _, c := range []struct {
		key  string
		want int
		msg  string
	}{
		{"]", 5, ""},
		{"]", 20, ""},
		{"]", 20, "no more changes"},
		{"[", 5, ""},
		{"[", 5, "no more changes"},
	} {
		press(m, c.key)
		if got := m.lineAt(right, m.cursor); got != c.want || m.msg != c.msg {
			t.Errorf("%s: right line %d, msg %q; want %d, msg %q", c.key, got, m.msg, c.want, c.msg)
		}
	}
}

// newReplacePrompt gives m, of two files of 4 lines, an anchor, a mark on left
// line 3 and the cursor on right line 0: enter there crosses the anchor.
func newReplacePrompt(t *testing.T, m *FileDiff) {
	t.Helper()
	m.anchors = []diff.Anchor{{Left: 1, Right: 2}}
	m.realign()
	moveTo(t, m, left, 3)
	press(m, "enter")
	moveTo(t, m, right, 0)
}

// Any key but enter and esc ends the question, and does what it does.
func TestOtherKeyCancelsReplace(t *testing.T) {
	m := newTestFileDiff([]string{"1", "2", "3", "4"}, []string{"w", "x", "y", "z"})
	newReplacePrompt(t, m)
	press(m, "enter")
	if m.replace == nil {
		t.Fatalf("no replace prompt: msg %q", m.msg)
	}
	before := m.cursor
	press(m, "j")
	if m.replace != nil || m.msg != "" || m.cursor != before+1 {
		t.Errorf("j: replace %v, msg %q, cursor %d; want the question gone, the cursor moved from %d", m.replace, m.msg, m.cursor, before)
	}
	if want := []diff.Anchor{{Left: 1, Right: 2}}; !slices.Equal(m.anchors, want) {
		t.Errorf("anchors %v, want %v", m.anchors, want)
	}
}

func TestFlowOtherKeyCancelsReplace(t *testing.T) {
	d := NewDiff(config.Default(), []source.File{
		modified("x0", []string{"1", "2", "3", "4"}, []string{"w", "x", "y", "z"}),
		modified("x1", []string{"x"}, []string{"y"}),
	})
	d.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	pressDiff(d, "enter")
	m := d.open.view
	newReplacePrompt(t, m)
	pressDiff(d, "f", "enter")
	if d.flow.replacing == nil || m.replace == nil {
		t.Fatalf("no replace prompt in the flow: msg %q", d.flow.msg)
	}
	pressDiff(d, "j")
	if d.flow.replacing != nil || m.replace != nil || d.flow.msg != "" {
		t.Errorf("j: replacing %v, replace %v, msg %q; want the question gone", d.flow.replacing, m.replace, d.flow.msg)
	}
	if want := []diff.Anchor{{Left: 1, Right: 2}}; !slices.Equal(m.anchors, want) {
		t.Errorf("anchors %v, want %v", m.anchors, want)
	}
}

// q quits where it is no text and closes no popup, ctrl+c everywhere.
func TestQuitKeys(t *testing.T) {
	model := func() tea.Model { return newTestFileDiff([]string{"x0"}, []string{"x1"}) }
	commits := func() tea.Model { l, _ := newTestLog(); return l }
	files := func() tea.Model { return newFlowDiff() }
	help := func() tea.Model { return WithHelp(config.Default(), model()) }
	marks := func() tea.Model { return WithMarks(config.Default(), model()) }
	search := func() tea.Model { return newSearchBar(model()) }
	ask := func() tea.Model { s, _ := newTestApp(files()); return s }
	for _, c := range []struct {
		name string
		page func() tea.Model
		open string
		q    bool // q quits too
	}{
		{"diff view", model, "", true},
		{"file list", files, "", true},
		{"file flow", files, "f", true},
		{"commits", commits, "", true},
		{"commit flow", commits, "f", true},
		{"help", help, "?", false},
		{"marks", marks, "\\", false},
		{"search bar", search, "/", false},
		{"git diff popup", ask, "d", false},
	} {
		for key, want := range map[string]bool{"q": c.q, "ctrl+c": true} {
			m := c.page()
			m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
			if c.open != "" {
				pressRoot(m, c.open)
			}
			_, cmd := m.Update(keyMsg(key))
			got := false
			if cmd != nil {
				_, got = cmd().(tea.QuitMsg)
			}
			if got != want {
				t.Errorf("%s: %s quits: %v, want %v", c.name, key, got, want)
			}
		}
	}
}

// The emphasis of a changed row is computed when it is drawn; an anchor or a
// reload, which align anew, do not leave that of the rows before.
func TestEmphasisAfterAlign(t *testing.T) {
	m := newTestFileDiff([]string{"x0 a", "x1 b", "x2 c"}, []string{"x0 A", "x1 b", "x2 C"})
	check := func(when string) {
		t.Helper()
		_ = m.frame()
		for i, r := range m.rows {
			if r.Kind != diff.Change {
				continue
			}
			ea, eb := diff.Intraline(m.lines[left][r.Left], m.lines[right][r.Right], m.cfg.Settings.OnlyChangedWhitespaces)
			if !slices.Equal(m.emphOf(i, left), ea) || !slices.Equal(m.emphOf(i, right), eb) {
				t.Errorf("%s: row %d emphasis %v %v, want %v %v", when, i, m.emphOf(i, left), m.emphOf(i, right), ea, eb)
			}
		}
	}
	check("first")
	moveTo(t, m, left, 0)
	press(m, "enter")
	moveTo(t, m, right, 2)
	press(m, "enter")
	check("anchor L1↔R3")
	m.reload(right, []string{"x0 a", "x1 b", "x2 cc"})
	check("reload")
}

// With the line of a commit above the names, the body has a row less: at
// each height, from minHeight (one row) up and around all fits (height 33:
// that line, the names, 30 rows and the status bar), home shows the first
// line below the names, end the last one above the status bar.
func TestFileDiffCommitLineSweep(t *testing.T) {
	const n = 30
	for h := minHeight; h <= n+6; h++ {
		t.Run(fmt.Sprint(h), func(t *testing.T) {
			t.Parallel()
			m := NewFileDiff(config.Default(), "old", "new", numbered("a", n), numbered("b", n))
			m.head = " c0 subject c0"
			m.Update(tea.WindowSizeMsg{Width: 60, Height: h})
			lines := strings.Split(ansi.Strip(m.frame()), "\n")
			if len(lines) != h || lines[0] != m.head || !strings.Contains(lines[1], "old") {
				t.Fatalf("%d lines, top %q; want %d, the commit, the names", len(lines), lines[:min(2, len(lines))], h)
			}
			if !strings.Contains(lines[2], " a0 ") {
				t.Errorf("first row %q, want a0", lines[2])
			}
			press(m, "end")
			lines = strings.Split(ansi.Strip(m.frame()), "\n")
			last := min(h-2, n+1) // above the status bar, or below the last row when all fit
			if !strings.Contains(lines[last], fmt.Sprintf(" a%d ", n-1)) {
				t.Errorf("end: row %d %q, want a%d", last, lines[last], n-1)
			}
		})
	}
}
