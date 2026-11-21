package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/config"
	"jdiff/internal/geom"
	"jdiff/internal/keys"
	"jdiff/internal/listview"
	"jdiff/internal/overlay"
	"jdiff/internal/popup"
	"jdiff/internal/teakeys"
	"jdiff/internal/termsafe"
	"jdiff/internal/theme"
)

// paneTitles renders names above the panes of a view width columns wide,
// at the end of the left one the lines removed, of the right one those added,
// none when 0 or when the pane is too narrow. Side by side the name of the
// active pane is bold, the other one faint; in the normal layout, one column
// of both, both are bold.
func paneTitles(t *theme.Theme, names [2]string, removed, added int, active side, sideBySide bool, width int) string {
	w := (width - 1) / 2
	title := func(s side) string {
		style := t.Heading
		if sideBySide && s != active {
			style = t.InactiveHeading
		}
		n, sign, st := removed, "-", t.Minus
		if s == right {
			n, sign, st = added, "+", t.Plus
		}
		tail := ""
		if n > 0 {
			tail = sign + fmt.Sprint(n)
		}
		// The count takes a space before and after it, and leaves the name
		// two columns.
		if tail == "" || len(tail)+4 > w {
			return pad(style.Render(ansi.Truncate(" "+termsafe.Text(names[s]), w, "…")), w, lipgloss.NewStyle())
		}
		nameW := w - len(tail) - 2
		name := pad(style.Render(ansi.Truncate(" "+termsafe.Text(names[s]), nameW, "…")), nameW, lipgloss.NewStyle())
		return name + " " + st.Render(tail) + " "
	}
	return title(left) + t.Decoration.Render("│") + title(right)
}

// sideCells renders the line above the names of a git diff or of two
// directories, in two cells split as paneTitles splits the names: in each
// its label in the commit hash style, then its tail right aligned. Each
// cell is cut on the right where it does not fit, so that the labels show
// longest.
func sideCells(t *theme.Theme, labels, tails [2]string, width int) string {
	w := (width - 1) / 2
	cell := func(s side) string {
		label := t.CommitHash.Render(termsafe.Text(labels[s]))
		gap := max(w-2-ansi.StringWidth(label)-ansi.StringWidth(tails[s]), 2)
		c := " " + label + strings.Repeat(" ", gap) + tails[s] + " "
		return pad(ansi.Truncate(c, w, "…"), w, lipgloss.NewStyle())
	}
	return cell(left) + t.Decoration.Render("│") + cell(right)
}

// statusLine renders the status bar with left, already styled, and right,
// in the hint style, aligned to its edges; left is shortened when both do
// not fit.
func statusLine(t *theme.Theme, width int, left, right string) string {
	left = ansi.Truncate(left, max(width-ansi.StringWidth(right), 0), "…")
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 0)
	return ansi.Truncate(left+t.Hint.Render(strings.Repeat(" ", gap)+right), width, "")
}

// statusText returns the left part of a status bar: msg, or without one
// the hints, each a key and what it does, separated by " · ", in the hint
// style. msg may name files or quote git, so it is drawn printable.
func statusText(t *theme.Theme, msg, hints string) string {
	if msg != "" {
		return t.Hint.Render(termsafe.Text(msg))
	}
	return t.Hint.Render(hints)
}

// pageBar renders the status bar of a page, width columns wide: left, and
// at the right end right, as the anchors, and after it the version of jdiff
// (Config.Version) in its style and a space. The version shows only where it
// fits beside both, so that the keys and the anchors keep their room. It is
// rendered beside the line, not in it: lipgloss breaks nested escape
// sequences.
func pageBar(cfg *config.Config, width int, left, right string) string {
	if v := cfg.Version; v != "" {
		tail := " " + v + " "
		with := right
		if right != "" {
			with += " ·"
		}
		if tw := ansi.StringWidth(tail); ansi.StringWidth(left)+ansi.StringWidth(with)+tw <= width {
			return statusLine(cfg.Theme, width-tw, left, with) + cfg.Theme.Version.Render(tail)
		}
	}
	return statusLine(cfg.Theme, width, left, right)
}

// listBar returns the status bar of a list page, the commits or the files:
// as pageBar with the version; without one left alone, which list.render
// draws as it is.
func listBar(cfg *config.Config, width int, left string) string {
	if cfg.Version == "" {
		return left
	}
	return pageBar(cfg, width, left, "")
}

// pageStatus returns the left part of the status bar of a page, see
// statusText; while auto reload is on, its name comes first.
func pageStatus(cfg *config.Config, msg, hints string) string {
	t := cfg.Theme
	if cfg.AutoReload {
		return t.CommitHash.Render(" auto reload ") + t.Hint.Render(" ") + statusText(t, msg, hints) + t.Hint.Render(" ")
	}
	return statusText(t, msg, hints)
}

// barKeys says what differs between the status bars of the pages.
type barKeys struct {
	page    string // the page of keybindings.toml the bar is on: its keys come from there (keys.CommitList …)
	enter   string // the action of enter
	back    string // the action of backspace, "" when it does nothing
	commits bool   // N and P switch commits
	flow    bool   // f switches between the flow and the single file view
	text    bool   // a page of text, --readme: no layout, git diff or settings
}

// barState returns the index of an action's label while it is on or off.
func barState(on bool) int {
	if on {
		return 0
	}
	return 1
}

// statusKeys returns the keys of the status bar of a page, the same on all of
// them, in one order, so that a key that switches what is shown changes only
// its own label: f and s name what they switch to. All other keys are in the
// help. keybindings.toml gives the keys and the words: the keys of the page
// the bar is on (k.page), so that keys changed for one page show there; the
// words of the action, which the rows of a page leave out.
func statusKeys(cfg *config.Config, k barKeys) string {
	var shown []string
	view := cfg.Keys.View(k.page)
	add := func(action, keyNames string, state int) {
		if l := cfg.Keys.Action(action).LabelOf(state); l != "" {
			shown = append(shown, keyNames+" "+l)
		}
	}
	// The first key of a row, as a box with FirstKey shows it: the row's display or the key's.
	first := func(action string, state int) {
		if rows := view.Actions(action); len(rows) > 0 && len(rows[0].Keys) > 0 {
			add(action, teakeys.ShownFirstOfAction(rows[0], view.TwoWay(action)), state)
		}
	}
	first(k.enter, 0)
	if k.back != "" {
		first(k.back, 0)
	}
	if k.commits {
		add("history", teakeys.ViewBinding(view, "history", key.Binding{}).Help().Key, 0)
	}
	if k.flow {
		first("flow", barState(cfg.Settings.Flow))
	}
	actions := []string{"git_diff", "settings", "help", "quit"}
	if k.text {
		actions = actions[2:]
	} else {
		first("layout", barState(cfg.Settings.SideBySide))
	}
	for _, action := range actions {
		first(action, 0)
	}
	return strings.Join(shown, " · ")
}

// minBoxHeight fits the borders and one line.
const minBoxHeight = 3

// splitList divides a screen height high between a heading, an empty line,
// a list of n items, the box below it when shown and the status bar. The
// list takes at most half of the room and the box, after an empty line, the
// rest; box is 0 when hidden, for an empty list or when the screen is too
// small for it.
func splitList(height, n int, showBox bool) (list, box int) {
	room := max(height-3, 1)
	if !showBox || n == 0 {
		return room, 0
	}
	list = max(min(n, room/2), 1)
	box = room - list - 1
	if box < minBoxHeight {
		return room, 0
	}
	return list, box
}

// box renders lines in a rounded box width columns wide and height lines
// high, with title in the top border. Lines that do not fit are cut. The
// boxes of files and commits use it; popups draw their borders through
// popupFrame.
func box(t *theme.Theme, width, height int, title string, lines []string) string {
	border := t.Decoration
	title = ansi.Truncate(title, max(width-4, 0), "")
	return border.Render("╭─") + title + border.Render(strings.Repeat("─", max(width-3-ansi.StringWidth(title), 0))+"╮") + "\n" +
		boxRows(t, width, height, lines) +
		border.Render("╰"+strings.Repeat("─", max(width-2, 0))+"╯") + "\n"
}

// boxRows renders the rows between the borders of a box width columns wide
// and height lines high: lines, cut with … where they do not fit, padded
// with empty rows.
func boxRows(t *theme.Theme, width, height int, lines []string) string {
	border := t.Decoration
	inner := max(width-4, 0) // border and a space on each side
	var b strings.Builder
	for i := range height - 2 {
		line := ""
		if i < len(lines) {
			line = ansi.Truncate(lines[i], inner, "…")
		}
		b.WriteString(border.Render("│") + " " + pad(line, inner, lipgloss.NewStyle()) + " " + border.Render("│") + "\n")
	}
	return b.String()
}

// popupRoom is the most a popup may take: the width of the screen, its height
// but a line above and below, at least a box with one line.
func popupRoom(width, height int) geom.Size {
	return geom.Size{W: width, H: max(height-2, minBoxHeight)}
}

// emptyListWidth is the least width of a listPopup without items.
const emptyListWidth = 40

// listPopup is the state of a popup that lists items with a cursor, or a text
// to scroll, so that such popups move and look the same: a popup.ListBox, which
// keeps the list's cursor and scrolling, takes the keys of the list and of the
// borders from the popup's page and sizes the list by what its frame leaves.
// The keys are given anew with setKeys.
type listPopup struct {
	lb            popup.ListBox[string]
	page          string
	width, height int
}

// hideCursor makes a listPopup a text to scroll: no cursor is drawn and the
// first key already scrolls; for newListPopup.
func hideCursor(c *popup.ListBoxConfig[string]) { c.HideCursor = true }

// newListPopup returns the list of a popup titled title whose keys are on
// page: the cursor and the arrows for the rows out of view, in the colors of
// the theme, empty as the hint while it has no rows. A change of the config
// before it is made is an edit, hideCursor for one.
func newListPopup(cfg *config.Config, page, title, empty string, edit ...func(*popup.ListBoxConfig[string])) listPopup {
	t := cfg.Theme
	more := func(arrow string) func(int) string {
		return func(n int) string { return fmt.Sprintf("  %s %d more", arrow, n) }
	}
	lc := listview.DefaultScrollListConfig[string]()
	lc.Keys, lc.Title = cfg.Keys.Keymap.View(page), title
	lc.Cursor = listview.MarkerConfig{Glyph: "▶ ", Style: t.CursorArrow}
	lc.CursorInactive = listview.MarkerConfig{Glyph: "▶ ", Style: t.CursorArrow.Faint(true)} // while another layer lies over the list
	lc.IndicatorStyle = t.More
	lc.Indicators = listview.Indicators{Above: more("↑"), Below: more("↓")}
	c := popup.ListBoxConfig[string]{
		ScrollListConfig: lc,
		Box:              popup.Config{TopActions: keys.PopupActions[page], Styles: popupStyles(t)},
		Empty:            empty, EmptyWidth: emptyListWidth,
	}
	for _, e := range edit {
		e(&c)
	}
	return listPopup{lb: popup.NewListBox(c), page: page}
}

// setKeys gives the box and the list the keys of km, as the user changed them.
func (p *listPopup) setKeys(km *keys.Map) { p.lb = p.lb.SetKeys(km.Keymap.View(p.page)) }

// setRows gives the list its rows; it is as high as the room leaves.
func (p *listPopup) setRows(rows []string) {
	p.lb = p.lb.SetItems(rows).SetRoom(popupRoom(p.width, p.height))
}

// at returns the row the cursor is on.
func (p *listPopup) at() int { return p.lb.Cursor() }

// moveBy moves the cursor by delta rows, to the ends at most.
func (p *listPopup) moveBy(delta int) {
	p.lb = p.lb.MoveTo(max(min(p.lb.Cursor()+delta, p.lb.Len()-1), 0))
}

// draw draws the popup over base, in its box with the message msg in its bottom
// border: the list, or its empty text when there are no rows. It is as wide
// as the widest row and the frame need, up to the width of the screen.
func (p *listPopup) draw(t *theme.Theme, base, msg string) string {
	b := p.lb.SetStyles(popupStyles(t)).SetMsg(msg).SetRoom(popupRoom(p.width, p.height))
	return centered(base, b.View(), p.width)
}

// popupBox is a box drawn over the screen: its box, its lines, the content
// it asks for (want) and the most it may take (room). All popups are one, so
// that they look alike. The box shows the popup's name at the left of the top
// border, its keys at the right end (keyBox), a message at the right of the
// bottom border; the message may name files or quote git, the box draws it
// printable.
type popupBox struct {
	box        popup.Box
	lines      []string
	want, room geom.Size
}

// keyBox returns the box titled title with the keys of actions on page at
// the right of its top border, as the rows of km give them: the first table
// of the page that has an action decides, a two-way action shows once. The
// actions are those of keys.PopupActions unless the caller names fewer.
func keyBox(km *keys.Map, page, title string, actions ...string) popup.Box {
	return popup.NewBox(keyBoxConfig(km, page, title, actions))
}

// inputKeyBox returns the keyBox of a line typed that stands centered, between
// an empty row above and one below it, see inputPopup. The actions are those
// of keys.PopupActions.
func inputKeyBox(km *keys.Map, page, title string) popup.Box {
	c := keyBoxConfig(km, page, title, nil)
	c.BlankTop, c.BlankBottom = 1, 1
	return popup.NewBox(c)
}

// keyBoxConfig is the config of keyBox: the actions of keys.PopupActions
// when none are named.
func keyBoxConfig(km *keys.Map, page, title string, actions []string) popup.Config {
	if len(actions) == 0 {
		actions = keys.PopupActions[page]
	}
	return popup.Config{Title: title, Keys: km.Keymap.View(page), TopActions: actions}
}

// layout returns the box p gets: what it asks for in the room it may take.
func (p popupBox) layout() popup.Layout { return p.box.Layout(p.want, p.room) }

// drawn returns p drawn, its frame in the colors of t: the rows between its
// borders are its lines, cut with … where they do not fit, padded with empty
// rows, each as wide as the box.
func (p popupBox) drawn(t *theme.Theme) string {
	b := p.box
	b.Styles = popupStyles(t)
	return b.Render(strings.Join(p.lines, "\n"), p.layout())
}

// popupStyles are the colors of the frame of a popup in theme t.
func popupStyles(t *theme.Theme) popup.Styles {
	return popup.Styles{Border: t.Decoration, Title: t.CommitHash, Hint: t.Hint, Msg: t.PopupMessage}
}

// centered draws popup, a drawn box, centered over base, which is width
// columns wide.
func centered(base, popup string, width int) string {
	return overlay.Center(base, popup, geom.Size{W: width, H: strings.Count(base, "\n") + 1})
}

// over draws p centered over base, which is width columns wide.
func (p popupBox) over(t *theme.Theme, base string, width int) string {
	return centered(base, p.drawn(t), width)
}

// at draws p over base, which is width columns wide, from column x of row y on.
func (p popupBox) at(t *theme.Theme, base string, x, y, width int) string {
	return overlay.At(base, p.drawn(t), geom.Pos{X: x, Y: y}, geom.Size{W: width, H: strings.Count(base, "\n") + 1})
}

// scrollWindow returns the first shown item of a window h items high over n
// items: top, moved as little as needed to show cursor.
func scrollWindow(cursor, top, h, n int) int {
	if cursor < top {
		top = cursor
	} else if cursor >= top+h {
		top = cursor - h + 1
	}
	return max(min(top, n-h), 0)
}

// jumpTop returns the first shown item after the cursor jumped from item
// from to item to, with the window h items high over n items at top: it
// stays when to is in it, moves as little as needed when from and to fit in
// it together, so that both stay in view, and else keeps the cursor's
// screen row, so that the eye stays where it was.
func jumpTop(from, to, top, h, n int) int {
	if d := to - from; d < h && -d < h {
		return scrollWindow(to, top, h, n)
	}
	return scrollWindow(to, top+to-from, h, n)
}

// list is the state of the commit and the file list: n items below a
// heading and an empty line, the box below them while preview is set, and the
// status bar.
type list struct {
	cursor, top   int
	n             int
	preview       *bool // the setting that shows the box
	maxRows       int   // the most rows of the list while the box shows, 0 for no limit
	width, height int
}

// rows returns how many rows the list would take with the box: all items, up
// to maxRows.
func (li *list) rows() int {
	if li.maxRows > 0 {
		return min(li.n, li.maxRows)
	}
	return li.n
}

// listHeight is the height of the list below the heading and an empty line.
func (li *list) listHeight() int {
	h, _ := splitList(li.height, li.rows(), *li.preview)
	return h
}

// boxHeight is the height of the box below the list, 0 when it is hidden.
func (li *list) boxHeight() int {
	_, h := splitList(li.height, li.rows(), *li.preview)
	return h
}

func (li *list) moveCursor(delta int) {
	li.cursor = max(min(li.cursor+delta, li.n-1), 0)
	li.scrollToCursor()
}

func (li *list) scrollToCursor() {
	li.top = windowAround(li.cursor, li.top, li.listHeight(), li.n).first
}

// window is the part of n lines that a view h rows high shows: the lines
// from first to end, after a row with an arrow for the lines hidden above
// when up, and before one for those hidden below when down. Arrows take
// rows when the lines do not fit in three rows or more; an arrow hides at
// least two lines, a single one is shown instead.
type window struct {
	first, end int
	up, down   bool
}

// windowAt returns the window of h rows over n lines from top, moved into
// the lines. It never starts at 1, which would show the lines it shows from
// 0, with an arrow in place of the first.
func windowAt(top, h, n int) window {
	if n <= h || h < 3 {
		top = max(min(top, n-h), 0)
		return window{top, min(top+h, n), false, false}
	}
	// Up to the end of the lines, the window holds an arrow and h-1 lines.
	top = max(min(top, n-h+1), 0)
	if top == 1 {
		top = 0
	}
	end := shownEnd(top, h, n)
	return window{top, end, top > 0, end < n}
}

// windowAround returns the window of h rows over n lines from top, moved as
// little as needed to show the line cursor.
func windowAround(cursor, top, h, n int) window {
	if n <= h || h < 3 {
		return windowAt(scrollWindow(cursor, top, h, n), h, n)
	}
	w := windowAt(min(top, cursor), h, n)
	for cursor >= w.end {
		next := w.first + 1
		if next == 1 {
			next = 2
		}
		w = windowAt(next, h, n)
	}
	return w
}

// shownEnd returns the end of the lines shown from top in a window h rows
// high over n lines, after the rows of the arrows.
func shownEnd(top, h, n int) int {
	end := top + h
	if top > 0 {
		end-- // the arrow above
	}
	if end < n {
		end-- // the arrow below
	}
	return min(end, n)
}

// rows returns the rows of w over n lines: line(i) for the lines shown and
// the arrows with the number of lines they hide, drawn by moreRow.
func (w window) rows(t *theme.Theme, n int, line func(i int) string) []string {
	var out []string
	if w.up {
		out = append(out, moreRow(t, "↑", w.first))
	}
	for i := w.first; i < w.end; i++ {
		out = append(out, line(i))
	}
	if w.down {
		out = append(out, moreRow(t, "↓", n-w.end))
	}
	return out
}

// moreRow renders the row of an arrow for hidden lines of a list.
func moreRow(t *theme.Theme, arrow string, hidden int) string {
	return t.More.Render(fmt.Sprintf("  %s %d more", arrow, hidden))
}

// render renders the list: head, the shown items as drawn by item, which
// renders the selected one bold through st, the box as drawn by box when it
// is shown, and status, styled, see statusText.
func (li *list) render(t *theme.Theme, head string, item func(i int, st func(lipgloss.Style) lipgloss.Style) string,
	box func(height int) string, status string) string {
	var b strings.Builder
	b.WriteString(ansi.Truncate(head, li.width, "…") + "\n\n")
	h := li.listHeight()
	w := windowAround(li.cursor, li.top, h, li.n)
	rows := w.rows(t, li.n, func(i int) string {
		return item(i, func(s lipgloss.Style) lipgloss.Style { return s.Bold(i == li.cursor) })
	})
	for i := range h {
		if i < len(rows) {
			b.WriteString(ansi.Truncate(rows[i], li.width, "…"))
		}
		b.WriteString("\n")
	}
	if h := li.boxHeight(); h > 0 && li.cursor < li.n {
		b.WriteString("\n" + box(h))
	}
	b.WriteString(ansi.Truncate(status, li.width, ""))
	return b.String()
}

// minInputWidth is the least width of the line in the popups of inputPopup.
const minInputWidth = 40

// inputPopup returns the popup holding a line typed, in box b: text with
// the cursor at its end, centered in the box with centered (b is then an
// inputKeyBox, with its empty rows), and err as the box's message when set. It is at least
// minInputWidth wide and grows with them up to width, beyond which the start
// of text is cut, so that its end stays in view.
func inputPopup(width int, b popup.Box, text, err string, centered bool) popupBox {
	text += "█"
	if err != "" {
		b = b.SetMsg(err)
	}
	room := geom.Size{W: width}
	want := geom.Size{W: max(minInputWidth, ansi.StringWidth(text)), H: 1}
	inner := b.Layout(want, room).Inner.W
	if over := ansi.StringWidth(text) - inner; over > 0 {
		text = cutLeft(text, over)
	}
	if centered {
		text = strings.Repeat(" ", (inner-ansi.StringWidth(text))/2) + text
	}
	return popupBox{b, []string{text}, want, room}
}

// lineInput is a line of text being typed, with the cursor at its end.
type lineInput struct{ text string }

// cancels reports whether k closes the input without using it: a key of
// cancel, or of erase on nothing typed (keys.InputLine of km).
func (in *lineInput) cancels(km *keys.Map, k tea.KeyPressMsg) bool {
	a := km.Key(keys.InputLine, k.String()).Action
	return a == "cancel" || a == "erase" && in.text == ""
}

// paste adds pasted text, which comes as a tea.PasteMsg: on one line, line
// breaks and tabs as spaces, without characters that are not visible, which
// could reach the terminal.
func (in *lineInput) paste(text string) {
	in.text += strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case termsafe.Hidden(r):
			return -1
		}
		return r
	}, text)
}

// edit applies k to the text: typed text is added, the keys of erase delete
// a character, of erase_word a word and of erase_line the line
// (keys.InputLine of km). Pasted text comes as a tea.PasteMsg, which the
// owner adds with paste.
func (in *lineInput) edit(km *keys.Map, k tea.KeyPressMsg) {
	switch km.Key(keys.InputLine, k.String()).Action {
	case "erase":
		if r := []rune(in.text); len(r) > 0 {
			in.text = string(r[:len(r)-1])
		}
	case "erase_word":
		in.text = strings.TrimRight(in.text, " ")
		in.text = in.text[:strings.LastIndex(in.text, " ")+1]
	case "erase_line":
		in.text = ""
	default:
		in.text += k.Text
	}
}

// pad fills s with spaces in style up to width columns.
func pad(s string, width int, style lipgloss.Style) string {
	if n := width - ansi.StringWidth(s); n > 0 {
		return s + style.Render(strings.Repeat(" ", n))
	}
	return s
}

// count formats n with sign right aligned to width, or blanks when n is 0.
func count(sign string, n, width int) string {
	if n == 0 {
		return strings.Repeat(" ", width)
	}
	return fmt.Sprintf("%*s", width, sign+fmt.Sprint(n))
}

// counts renders the added and removed line counts in columns addW and remW
// digits wide, in st of the plus and minus styles.
func counts(t *theme.Theme, st func(lipgloss.Style) lipgloss.Style, added, removed, addW, remW int) string {
	return st(t.Plus).Render(count("+", added, addW+1)) + " " + st(t.Minus).Render(count("-", removed, remW+1))
}

// totals renders the lines added and removed of a git diff or a commit.
func totals(t *theme.Theme, added, removed int) string {
	return t.Plus.Render(fmt.Sprintf("+%d", added)) + " " + t.Minus.Render(fmt.Sprintf("-%d", removed))
}

// minWidth and minHeight are the smallest terminal the views are drawn in.
// Side by side the gutters of both panes take 7 columns and twice the digits
// of the line numbers, 19 for files of up to 999999 lines; the lists need a
// heading, an empty line, an item and the status bar.
const minWidth, minHeight = 20, 4

// SizeGuard wraps the top-level model and puts it on the alternate screen.
// In a terminal smaller than minWidth by minHeight it shows that in a
// centered box instead of the page and ignores keys but ctrl+c, until the
// terminal is large enough again; the page still learns the size and gets
// all other messages.
type SizeGuard struct {
	tea.Model
	cfg           *config.Config
	width, height int
}

// WithSizeGuard returns m guarded against too small terminals.
func WithSizeGuard(cfg *config.Config, m tea.Model) *SizeGuard { return &SizeGuard{Model: m, cfg: cfg} }

// Stop ends the git commands that run in the background, and the watching
// of files, once the program ended: its git commands would else run on.
func (g *SizeGuard) Stop() {
	if m, ok := g.Model.(interface{ stop() }); ok {
		m.stop()
	}
}

func (g *SizeGuard) tooSmall() bool { return g.width < minWidth || g.height < minHeight }

func (g *SizeGuard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		g.width, g.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if g.tooSmall() {
			if g.cfg.Keys.Key(keys.TooSmall, msg.String()).Action == "quit" {
				return g, tea.Quit
			}
			return g, nil
		}
	}
	_, cmd := g.Model.Update(msg)
	return g, cmd
}

func (g *SizeGuard) View() tea.View {
	v := tea.NewView(g.frame())
	v.AltScreen = true
	return v
}

func (g *SizeGuard) frame() string {
	if g.width == 0 || !g.tooSmall() {
		return g.Model.View().Content
	}
	first := "terminal too small"
	if ansi.StringWidth(first) > g.width {
		first = "too small"
	}
	lines := []string{first, fmt.Sprintf("%dx%d, need %dx%d", g.width, g.height, minWidth, minHeight)}
	w := 0
	for _, l := range lines {
		w = max(w, ansi.StringWidth(l)+4) // border and a space on each side
	}
	notice := strings.Join(lines, "\n")
	if w <= g.width && len(lines)+2 <= g.height {
		notice = strings.TrimSuffix(box(g.cfg.Theme, w, len(lines)+2, "", lines), "\n")
	}
	// Without room for all of it, it is cut.
	rows := strings.Split(lipgloss.Place(g.width, g.height, lipgloss.Center, lipgloss.Center, notice), "\n")
	rows = rows[:min(len(rows), g.height)]
	for i, r := range rows {
		rows[i] = ansi.Truncate(r, g.width, "")
	}
	return strings.Join(rows, "\n")
}
