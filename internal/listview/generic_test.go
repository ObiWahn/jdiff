package listview

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"jdiff/internal/keystest"
)

// mail is an example item type: the lists know nothing about it.
type mail struct {
	from, subject string
	unread        bool
}

func mails(n int) []mail {
	ms := make([]mail, n)
	for i := range ms {
		ms[i] = mail{from: fmt.Sprintf("sender%d", i), subject: fmt.Sprintf("subject %d", i), unread: i%2 == 0}
	}
	return ms
}

// Render is called only for the visible rows, with the row's state.
func TestRenderOnlyVisibleRows(t *testing.T) {
	const n, viewH = 10000, 10
	var rendered []int
	cfg := testMarkerCfg()
	mcfg := MarkerListConfig[mail]{
		Keys: cfg.Keys, Cursor: cfg.Cursor, Indent: cfg.Indent, CurrentEnabled: true, Current: cfg.Current,
		Render: func(m mail, row RowState) string {
			rendered = append(rendered, row.Index)
			s := m.from + ": " + m.subject
			if m.unread {
				s += " *"
			}
			if row.Cursor {
				s += " <cursor>"
			}
			if row.Current {
				s += " <current>"
			}
			return s
		},
	}
	l := NewMarkerList(mcfg).SetItems(mails(n)).SetViewH(viewH).SetCurrent(1).Focus()
	out := l.View()
	if len(rendered) >= viewH || len(rendered) == 0 {
		t.Fatalf("rendered %d rows of %d for a view of %d: %v", len(rendered), n, viewH, rendered)
	}
	if !strings.Contains(out, "C sender0: subject 0 * <cursor>") || !strings.Contains(out, "P sender1: subject 1 <current>") {
		t.Errorf("rows without their state:\n%s", out)
	}
}

// A list never writes into the slice it was given: SetItem and SwapItems
// work on a copy, so older copies of the list and the caller keep theirs.
func TestItemsCopyOnWrite(t *testing.T) {
	items := []string{"a", "b", "c"}
	old := makeMarkerList(items, 10)
	swapped := old.SwapItems(0, 1)
	set := swapped.SetItem(2, "x")
	if !slices.Equal(items, []string{"a", "b", "c"}) || !slices.Equal(old.Items(), items) {
		t.Errorf("caller %v, old list %v: want a b c", items, old.Items())
	}
	if !slices.Equal(swapped.Items(), []string{"b", "a", "c"}) || !slices.Equal(set.Items(), []string{"b", "a", "x"}) {
		t.Errorf("swapped %v (want b a c), set %v (want b a x)", swapped.Items(), set.Items())
	}
	sl := makeScrollList(items, 10)
	if sw := sl.SwapItems(0, 2); !slices.Equal(items, []string{"a", "b", "c"}) || !slices.Equal(sw.Items(), []string{"c", "b", "a"}) {
		t.Errorf("ScrollList swap: caller %v, list %v", items, sw.Items())
	}
}

func pressList(l MarkerList[string], keys ...tea.KeyPressMsg) MarkerList[string] {
	for _, k := range keys {
		l, _ = l.Update(k)
	}
	return l
}

// The page of the keymap decides which keys navigate.
func TestKeyMapConfigurable(t *testing.T) {
	const jk = `list = [{ action = "move", keys = ["j", "k"] }, { action = "page", keys = ["pgdown", "pgup"] }]`
	cfg := testMarkerCfg()
	cfg.Keys = keystest.Parse(t, jk).View("list")
	l := NewMarkerList(cfg).SetItems([]string{"a", "b", "c"}).SetViewH(10)
	if c := pressList(l, keyMsg("j"), keyMsg("j"), keyMsg("k")).Cursor(); c != 1 {
		t.Errorf("j j k: cursor %d, want 1", c)
	}
	if c := pressList(l, tea.KeyPressMsg{Code: tea.KeyDown}).Cursor(); c != 0 {
		t.Errorf("down is not bound: cursor %d, want 0", c)
	}
	s := NewScrollList(ScrollListConfig[string]{Keys: keystest.Parse(t, jk).View("list")}).SetItems([]string{"a", "b"}).SetViewH(10)
	if s, _ = s.Update(keyMsg("j")); s.Cursor() != 1 {
		t.Errorf("ScrollList j: cursor %d, want 1", s.Cursor())
	}
}

// The scroll indicator texts and the footer style come from the config.
func TestIndicatorsAndFooterConfigurable(t *testing.T) {
	cfg := testScrollCfg()
	cfg.Indicators = Indicators{Above: func(n int) string { return fmt.Sprintf("%d mehr oben", n) }}
	cfg.FooterStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	items := make([]string, 30)
	for i := range items {
		items[i] = fmt.Sprint(i)
	}
	l := NewScrollList(cfg).SetItems(items).SetViewH(10).MoveTo(20)
	l.Footer = "30 items"
	out := l.View()
	if !strings.Contains(out, "mehr oben") || !strings.Contains(out, "below") {
		t.Errorf("custom above, default below expected:\n%s", out)
	}
	if !strings.Contains(out, cfg.FooterStyle.Render("30 items")) {
		t.Errorf("footer not in FooterStyle:\n%q", out)
	}
}

// ScrollOff keeps that many rows below the cursor; NoScrollOff none.
func TestScrollOffConfigurable(t *testing.T) {
	items := make([]string, 50)
	for i := range items {
		items[i] = fmt.Sprint(i)
	}
	below := func(so int) int {
		cfg := testScrollCfg()
		cfg.ScrollOff = so
		l := NewScrollList(cfg).SetItems(items).SetViewH(12)
		for range 15 {
			l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		}
		return l.list.lastVisible(len(items)) - l.Cursor()
	}
	if b := below(0); b != DefaultScrollOff {
		t.Errorf("default: %d rows below the cursor, want %d", b, DefaultScrollOff)
	}
	if b := below(1); b != 1 {
		t.Errorf("ScrollOff 1: %d rows below, want 1", b)
	}
	if b := below(NoScrollOff); b != 0 {
		t.Errorf("NoScrollOff: %d rows below, want 0", b)
	}
}

// Focus state lives in the list: no cursor when blurred, the inactive cursor
// while inactive.
func TestFocusState(t *testing.T) {
	l := makeMarkerList([]string{"a"}, 10)
	if strings.Contains(l.View(), "C ") || l.Focused() {
		t.Errorf("new list is blurred: %q", l.View())
	}
	f := l.Focus()
	if !f.Focused() || !strings.HasPrefix(f.View(), "C a") {
		t.Errorf("focused: %q", f.View())
	}
	if v := f.SetInactive(true).View(); !strings.HasPrefix(v, "CIa") {
		t.Errorf("inactive: %q", v)
	}
	if v := f.Blur().View(); !strings.HasPrefix(v, "  a") {
		t.Errorf("blurred again: %q", v)
	}
}

// Actions name their message; Advance moves the cursor as configured.
func TestActionsAdvance(t *testing.T) {
	cfg := testMarkerCfg()
	cfg.Actions = []Action{
		{Name: "mark", Binding: key.NewBinding(key.WithKeys("m")), Advance: CursorAdvanceAlways},
		{Name: "play", Binding: key.NewBinding(key.WithKeys("enter")), Advance: CursorAdvanceOnCurrent},
	}
	l := NewMarkerList(cfg).SetItems([]string{"a", "b", "c"}).SetViewH(10)
	l, cmd := l.Update(keyMsg("m"))
	if a := cmd().(ActionMsg); a.Name != "mark" || !slices.Equal(a.Indices, []int{0}) || l.Cursor() != 1 {
		t.Errorf("mark: %+v, cursor %d; want mark [0], cursor 1", a, l.Cursor())
	}
	l, cmd = l.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if a := cmd().(ActionMsg); a.Name != "play" || !slices.Equal(a.Indices, []int{1}) || l.Cursor() != 1 {
		t.Errorf("play off the current row: %+v, cursor %d; want play [1], cursor 1", a, l.Cursor())
	}
	l = l.SetCurrent(1)
	l, cmd = l.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if a := cmd().(ActionMsg); !slices.Equal(a.Indices, []int{2}) || l.Cursor() != 2 {
		t.Errorf("play on the current row: %+v, cursor %d; want [2], cursor 2", a, l.Cursor())
	}
	if _, cmd := l.Update(keyMsg("x")); cmd != nil {
		t.Errorf("unbound key emitted %v", cmd())
	}
}

// The lists implement help.KeyMap: navigation, selection and the actions.
func TestHelpKeys(t *testing.T) {
	l := makeMarkerList(nil, 10)
	var full []string
	for _, g := range l.FullHelp() {
		for _, b := range g {
			full = append(full, b.Keys()...)
		}
	}
	for _, k := range []string{"down", "pgdown", "space", "esc", "enter", "w", "d"} { // move and page once, each with its first key
		if !slices.Contains(full, k) {
			t.Errorf("full help lacks %q: %v", k, full)
		}
	}
	if slices.Contains(full, "up") {
		t.Errorf("full help lists both ways of move: %v", full)
	}
	cfg := DefaultScrollListConfig[string]()
	cfg.Keys = keystest.DefaultView("list")
	if s := NewScrollList(cfg).ShortHelp(); len(s) != 1 || s[0].Help() != (key.Help{Key: "↑↓", Desc: "move"}) {
		t.Errorf("scroll list short help: %+v, want ↑↓ move once", s)
	}
}

// The default configs draw a cursor and indent the other rows; Render nil
// prints the item.
func TestDefaultConfigs(t *testing.T) {
	sc := DefaultScrollListConfig[int]()
	sc.Keys = keystest.DefaultView("list")
	s := NewScrollList(sc).SetItems([]int{7, 8}).SetViewH(5).Focus()
	if v, want := s.View(), sc.Cursor.Style.Render("▶ ")+"7\n  8\n"; v != want {
		t.Errorf("default scroll list %q, want %q", v, want)
	}
	mc := DefaultMarkerListConfig[string]()
	mc.Keys, mc.Select = keystest.DefaultView("list"), keystest.DefaultView("select")
	m := NewMarkerList(mc).SetItems([]string{"x", "y"}).SetViewH(5).SetCurrent(1).Focus()
	if v, want := m.View(), mc.Cursor.Style.Render("▶ ")+"x\n"+mc.Current.Style.Render("• ")+"y\n"; v != want {
		t.Errorf("default marker list %q, want %q", v, want)
	}
}

// A scroll indicator for a single item takes the row the item itself needs:
// the list shows the item instead, never "↑ 1 above" or "↓ 1 below" — after
// moving with the keys as after MoveTo and ScrollToVisible. At every height,
// also below three rows (no room for a row between two indicators: the
// cursor's row comes first, then the top indicator), the list fills its
// height and no more, shows the cursor's row, and the indicators count the
// items it does not show.
func TestNoSingleItemIndicator(t *testing.T) {
	check := func(what string, l MarkerList[string], n, viewH int) {
		t.Helper()
		v := l.View()
		if strings.Contains(v, "↑ 1 above") || strings.Contains(v, "↓ 1 below") {
			t.Errorf("n=%d viewH=%d %s: %q", n, viewH, what, v)
		}
		if want := min(n, viewH); strings.Count(v, "\n") != want {
			t.Errorf("n=%d viewH=%d %s: %d rows, want %d", n, viewH, what, strings.Count(v, "\n"), want)
		}
		if !strings.Contains(v, "C ") && !strings.Contains(v, "CP") {
			t.Errorf("n=%d viewH=%d %s: cursor row not shown: %q", n, viewH, what, v)
		}
		above, below, shown := -1, -1, []int{} // -1: no indicator
		for _, row := range strings.Split(strings.TrimSuffix(v, "\n"), "\n") {
			var k int
			switch ind := strings.TrimLeft(row, " "); {
			case strings.HasPrefix(ind, "↑"):
				fmt.Sscanf(ind, "↑ %d above", &above)
			case strings.HasPrefix(ind, "↓"):
				fmt.Sscanf(ind, "↓ %d below", &below)
			default:
				fmt.Sscanf(row[2:], "%d", &k)
				shown = append(shown, k)
			}
		}
		for i, k := range shown {
			if k != shown[0]+i {
				t.Errorf("n=%d viewH=%d %s: rows %v not one after another", n, viewH, what, shown)
			}
		}
		if len(shown) == 0 {
			return
		}
		hidAbove, hidBelow := shown[0], n-1-shown[len(shown)-1]
		left := viewH - len(shown) // rows for the indicators
		wantAbove := hidAbove > 0 && left > 0
		if wantAbove {
			left--
		}
		wantBelow := hidBelow > 0 && left > 0
		if (above >= 0) != wantAbove || (below >= 0) != wantBelow || wantAbove && above != hidAbove || wantBelow && below != hidBelow {
			t.Errorf("n=%d viewH=%d %s: indicators %d above, %d below (-1: none) for rows %v", n, viewH, what, above, below, shown)
		}
	}
	for viewH := 1; viewH <= 10; viewH++ {
		for n := 1; n <= 25; n++ {
			items := make([]string, n)
			for i := range items {
				items[i] = fmt.Sprint(i)
			}
			l := makeMarkerList(items, viewH).Focus()
			for i := 0; i < n; i++ {
				check(fmt.Sprintf("down to %d", i), l, n, viewH)
				l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyDown})
			}
			for i := n - 1; i >= 0; i-- {
				check(fmt.Sprintf("up to %d", i), l, n, viewH)
				l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyUp})
			}
			for i := range n {
				check(fmt.Sprintf("page down %d", i), l, n, viewH)
				l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
			}
			for i := range n {
				check(fmt.Sprintf("page up %d", i), l, n, viewH)
				l, _ = l.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
			}
			for i := 0; i < n; i++ {
				check(fmt.Sprintf("MoveTo %d", i), l.MoveTo(i), n, viewH)
				check(fmt.Sprintf("SetCursor+ScrollToVisible %d", i), l.SetCursor(i).ScrollToVisible(i), n, viewH)
			}
		}
	}
}
