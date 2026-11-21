// Package popup draws the frame of a popup around its content: its name at
// the left and keys at the right of the top border, more keys in the bottom
// border, as
//
//	╭─ Tags ─ ↵ toggle · q close ─╮
//	│ ▶ urgent↑                   │
//	│   billing↓                  │
//	╰─── ctrl+↑↓ move · / search ─╯
//
// A message (Frame.Msg) takes the place of the bottom keys. It only draws:
// the keys it shows are those the caller handles. A frame gives the box a
// content gets in the room there is (Layout, Fit) and draws it (Render, View).
// Draw the result over the screen with the overlay package. A Box is a frame
// whose keys come from a keymap (internal/keymap): the caller names the
// actions of each border. The usual choice is a Box; a Frame is for bindings
// the caller already has. A ListBox is a list with a cursor, or a text to
// scroll, in a Box, which keeps the glue between them in one place.
//
// Which call for which task (a body, rows that scroll, the rows that show, a
// message, one key per action) is in .claude/usage/popup.md at the root of
// the repository; the examples next to this package run as tests. Sizes come
// from Layout, never from counting the borders and blank rows by hand.
package popup

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/keymap"
	"jdiff/internal/libtheme"
	"jdiff/internal/teakeys"
	"jdiff/internal/termsafe"

	"jdiff/internal/bubble"
	"jdiff/internal/geom"
)

const (
	// frameW is the width the frame adds to its content: the border and a
	// space on either side.
	frameW = 4
	// frameH is the height it adds: the top and bottom border; BlankTop and
	// BlankBottom add more (Layout).
	frameH = 2
	// hintSep stands between two keys of a border.
	hintSep = " · "
	// minDash is the least border line beside a border text.
	minDash = 1
)

// Layout is the box a body gets in a room (Frame.Layout, Frame.Fit): Inner is
// the area its content is painted in, Outer the box, borders included. CutW
// and CutH say that the content is wider or higher than the room allows: its
// lines are cut, or it scrolls.
type Layout struct {
	Inner, Outer geom.Size
	CutW, CutH   bool
}

// Styles colour the frame; the content keeps its own colours.
type Styles struct {
	Border lipgloss.Style // the border lines (only their foreground is used)
	Title  lipgloss.Style // the popup's name
	Hint   lipgloss.Style // the keys in the borders
	Msg    lipgloss.Style // the message in the bottom border
}

// DefaultStyles are a blue border and keys, a yellow name;
// a message is bold red.
func DefaultStyles() Styles {
	return Styles{
		Border: lipgloss.NewStyle().Foreground(lipgloss.Blue),
		Title:  lipgloss.NewStyle().Foreground(lipgloss.Yellow),
		Hint:   lipgloss.NewStyle().Foreground(lipgloss.Blue),
		Msg:    lipgloss.NewStyle().Foreground(lipgloss.Red).Bold(true),
	}
}

// Frame is a popup's frame. Top and Bottom are the keys shown at the right
// of the top border, the title at its left, and at the right of the bottom
// border; disabled bindings and those without help are left out. Note is
// shown before the top keys, for what is no key (a position, 3/10). Msg, when
// set, shows in place of the bottom keys (a conflict, "saving…"); it is drawn
// printable (termsafe.Text: tabs expanded, hidden characters as ☠), also where
// its width is measured, so that a text from a file or the OS cannot reach the
// terminal or shift the border. BlankTop and BlankBottom are
// empty rows inside the border, above and below the content. BottomMsgRoom
// is the width the bottom border keeps for a message while none shows, so
// that a box sized without one (Layout) neither widens nor cuts a message up
// to that width when it comes.
type Frame struct {
	Title, Note           string
	Top                   []key.Binding
	Bottom                []key.Binding
	Msg                   string
	Styles                Styles
	BlankTop, BlankBottom int
	BottomMsgRoom         int
}

// fullFrameH is the height the frame adds to its content: the borders and the
// blank rows.
func (f Frame) fullFrameH() int { return frameH + max(f.BlankTop, 0) + max(f.BlankBottom, 0) }

// InnerWidth returns the columns a box width wide leaves its content: less
// the borders and the space beside each; at least 0.
func (f Frame) InnerWidth(width int) int { return max(width-frameW, 0) }

// InnerHeight returns the rows a box height high leaves its content: less
// the borders and the blank rows; at least 0. A box too low for the blank
// rows and a row of content keeps the row: the blank rows give way, all of
// them at once.
func (f Frame) InnerHeight(height int) int {
	avail := max(height-frameH, 0)
	top, bottom := f.blankRows(avail, min(avail, 1))
	return avail - top - bottom
}

// blankRows returns the blank rows kept above and below rows of content when
// the borders leave avail rows: all of them when the content leaves room for
// all, else none, so that a box never has a blank row on one side only.
func (f Frame) blankRows(avail, rows int) (top, bottom int) {
	top, bottom = max(f.BlankTop, 0), max(f.BlankBottom, 0)
	if avail-max(rows, 0) < top+bottom {
		return 0, 0
	}
	return top, bottom
}

// outerSize returns the size of the box around content of size content:
// plus the borders, the space beside each and the blank rows, at least as
// wide as the border texts need (the title, the keys, the message).
func (f Frame) outerSize(content geom.Size) geom.Size {
	return geom.Size{W: max(max(content.W, 0)+frameW, f.textsWidth()), H: max(content.H, 0) + f.fullFrameH()}
}

// Layout returns the box for content of size want, at most room, a side of
// room 0 or less meaning no limit on that side: Inner is the area the content
// gets (wider than asked when the border texts need more), Outer the box. When
// it is too low, the blank rows give way first, all of them at once. When the
// content still does not fit, Outer is the most possible, room's width or
// height on the side that does not fit, Inner what is left of it, and CutW or
// CutH say which side. Border texts wider than room are cut, as Render cuts
// them, and are no cut of the content.
func (f Frame) Layout(want, room geom.Size) Layout {
	outer := f.outerSize(want)
	if room.W > 0 {
		outer.W = max(min(outer.W, room.W), frameW)
	}
	if room.H > 0 {
		outer.H = max(min(outer.H, room.H), frameH)
	}
	avail := outer.H - frameH // the rows inside the borders, for content and blank rows
	return Layout{
		Inner: geom.Size{W: f.InnerWidth(outer.W), H: min(max(want.H, 0), avail)},
		Outer: outer,
		CutW:  room.W > 0 && max(want.W, 0)+frameW > room.W,
		CutH:  max(want.H, 0) > avail,
	}
}

// Fit returns the box for body, as Layout: its content as wide as the widest
// line of body and as high as its lines.
func (f Frame) Fit(body string, room geom.Size) Layout {
	return f.Layout(geom.Size{W: lipgloss.Width(body), H: strings.Count(body, "\n") + 1}, room)
}

// View draws body in the box it gets in room: Render(body, Fit(body, room).Outer).
func (f Frame) View(body string, room geom.Size) string {
	return f.Render(body, f.Fit(body, room))
}

// ViewRows draws rows in the box they get in room, as View does for a body, and
// scrolls them when they do not all fit: it shows as many rows from row top as
// the room leaves, top kept so that the last row can stand at the bottom, and
// puts the position, "3/10", in the top border before the keys, in place of
// Note. The box is as wide as the widest of all the rows, also while others
// show, and as wide as the widest position needs, so that it keeps its size
// while the rows scroll. A room with no row to show limits only the width, and
// one row shows, as for a caller that chose its own rows.
func (f Frame) ViewRows(rows []string, top int, room geom.Size) string {
	want := geom.Size{W: lipgloss.Width(strings.Join(rows, "\n")), H: len(rows)}
	l := f.Layout(want, room)
	if !l.CutH {
		return f.Render(strings.Join(rows, "\n"), l)
	}
	n := len(rows)
	f.Note = fmt.Sprintf("%d/%d", n, n) // the widest position: the box keeps its width
	l = f.Layout(want, room)
	if l.Inner.H < 1 {
		l = f.Layout(geom.Size{W: want.W, H: 1}, geom.Size{W: room.W})
	}
	visible := l.Inner.H
	top = min(max(top, 0), n-visible)
	f.Note = fmt.Sprintf("%d/%d", top+1, n)
	return f.Render(strings.Join(rows[top:top+visible], "\n"), l)
}

// borderRoom returns the room the borders of a box width wide leave their
// texts: the top border's title and keys, the bottom border's keys or
// message, each with a space on either side; the box less its corners and
// the least border line beside each. A text wider than that is cut with ….
func (f Frame) borderRoom(width int) int { return max(width-2-2*minDash, 0) }

// textsWidth is the width the border texts need: the title and the top
// keys, or the bottom keys or message, at least BottomMsgRoom, each with the
// least border line beside it.
func (f Frame) textsWidth() int {
	bottom, _ := f.bottom()
	bottomW := ansi.StringWidth(bottomLabel(bottom))
	if f.BottomMsgRoom > 0 {
		bottomW = max(bottomW, f.BottomMsgRoom+2) // the message with a space on either side
	}
	return max(topWidth(f.Title, f.topHints()), bottomW) + 2*minDash + 2
}

// topHints returns the top border's keys: the note, then the keys of Top.
func (f Frame) topHints() string {
	hints := Hints(f.Top)
	switch {
	case f.Note == "":
		return hints
	case hints == "":
		return f.Note
	}
	return f.Note + hintSep + hints
}

// bottom returns the bottom border's text and its style: Msg, or without
// one the bottom keys.
func (f Frame) bottom() (string, lipgloss.Style) {
	if f.Msg != "" {
		return termsafe.Text(f.Msg), f.Styles.Msg
	}
	return Hints(f.Bottom), f.Styles.Hint
}

// Hints returns the keys of bs as a border shows them: "key what", joined by
// " · "; a key without words stands alone, as a position (3/10) does.
func Hints(bs []key.Binding) string {
	var parts []string
	for _, b := range bs {
		h := b.Help()
		if !b.Enabled() || h.Key == "" {
			continue
		}
		if h.Desc == "" {
			parts = append(parts, h.Key)
			continue
		}
		parts = append(parts, h.Key+" "+h.Desc)
	}
	return strings.Join(parts, hintSep)
}

// topWidth is the width of the top border's texts, " title " and " keys ",
// with the least border line between them; 0 without either.
func topWidth(title, hints string) int {
	w := 0
	if title != "" {
		w += ansi.StringWidth(title) + 2
	}
	if hints != "" {
		w += ansi.StringWidth(hints) + 2
	}
	if title != "" && hints != "" {
		w += minDash
	}
	return w
}

// bottomLabel is the bottom border's text: " text ", or "" without one.
func bottomLabel(text string) string {
	if text == "" {
		return ""
	}
	return " " + text + " "
}

// fitTop cuts the keys, then the title, until the top border's texts are
// at most room wide.
func fitTop(title, hints string, room int) (string, string) {
	if topWidth(title, hints) <= room {
		return title, hints
	}
	if hints != "" {
		keysRoom := room - topWidth(title, "") - minDash - 2 // " keys " after the title's line
		if title == "" {
			keysRoom = room - 2
		}
		if keysRoom > 1 {
			return title, ansi.Truncate(hints, keysRoom, "…")
		}
	}
	return ansi.Truncate(title, max(room-2, 0), "…"), ""
}

// Render draws body in the frame, exactly box.W columns and box.H rows, the
// borders included: lines cut with "…" or padded with spaces, the content's
// rows cut or padded with empty ones. The blank rows stay when the lines of
// body leave room for all of them, else all give way. A width too small for
// the border texts cuts them; the frame is at least frameW wide and as high
// as its borders. l is what Layout or Fit gives; the box drawn is l.Outer.
func (f Frame) Render(body string, l Layout) string {
	box := l.Outer
	lines := strings.Split(body, "\n")
	avail := max(box.H-frameH, 0)
	top, bottom := f.blankRows(avail, min(len(lines), avail))
	rows := avail - top - bottom
	lines = lines[:min(len(lines), rows)]
	lines = append(lines, make([]string, rows-len(lines))...)
	return f.render(lines, max(box.W, frameW), top, bottom)
}

// render draws lines in the frame, width wide, between blankTop and
// blankBottom empty rows.
func (f Frame) render(lines []string, width, blankTop, blankBottom int) string {
	lines = append(append(make([]string, blankTop), lines...), make([]string, blankBottom)...)
	inner := width - frameW
	line := width - 2 // the border line between the corners
	room := f.borderRoom(width)
	b := f.Styles.Border
	var out strings.Builder

	// Top: ╭─ title ─── keys ─╮, the free line between them.
	title, hints := fitTop(f.Title, f.topHints(), room)
	rest := max(room-topWidth(title, hints), 0)
	out.WriteString(b.Render("╭" + strings.Repeat("─", minDash)))
	if title != "" {
		out.WriteString(" " + f.Styles.Title.Render(title) + " ")
	}
	if hints == "" {
		out.WriteString(b.Render(strings.Repeat("─", rest+minDash)+"╮") + "\n")
	} else {
		gap := rest
		if title != "" {
			gap += minDash
		}
		if gap > 0 {
			out.WriteString(b.Render(strings.Repeat("─", gap)))
		}
		out.WriteString(" " + f.Styles.Hint.Render(hints) + " " + b.Render(strings.Repeat("─", minDash)+"╮") + "\n")
	}

	for _, l := range lines {
		l = ansi.Truncate(l, inner, "…")
		out.WriteString(b.Render("│") + " " + l + strings.Repeat(" ", inner-ansi.StringWidth(l)) + " " + b.Render("│") + "\n")
	}

	// Bottom: ╰─── keys ─╯, or the message in place of the keys.
	bottom, style := f.bottom()
	if ansi.StringWidth(bottomLabel(bottom)) > room {
		bottom = ansi.Truncate(bottom, max(room-2, 0), "…")
	}
	if bottom == "" {
		out.WriteString(b.Render("╰" + strings.Repeat("─", line) + "╯"))
		return out.String()
	}
	out.WriteString(b.Render("╰"+strings.Repeat("─", max(line-minDash-ansi.StringWidth(bottomLabel(bottom)), 0))) +
		" " + style.Render(bottom) + " " + b.Render(strings.Repeat("─", minDash)+"╯"))
	return out.String()
}

// ActionState is how the hint of one action of a Box's borders shows when the
// box is drawn; both functions are optional, and a box asks them on every draw,
// so a held box follows the application without being built again.
type ActionState struct {
	// Label picks the word of the hint from the row's label list: the label of
	// that number (label = ["regex", "plain"] in the keys file; 0 and 1). Use it
	// for a key whose word depends on a state. nil: the row's first label, as
	// without a state. A number past the list gives no word.
	Label func() int
	// Applies says whether the hint is shown now; false leaves it out of the
	// border, and the key still works on its page. Use it for a key that does
	// something only sometimes (a history key while there is no history). nil:
	// always shown.
	Applies func() bool
}

// Config is a Box's title and keys (Common: the page its actions are looked up
// on, which must have every action named; required), the actions of each border,
// at least one, and what is not often changed. The zero Config has no styles;
// DefaultConfig has DefaultStyles. A frame without keys is a Frame.
type Config struct {
	bubble.Common
	// TopActions are the actions whose keys stand at the right of the top
	// border, BottomActions those at the right of the bottom one.
	TopActions, BottomActions []string
	// BlankTop and BlankBottom are empty rows inside the border, above and
	// below the content.
	BlankTop, BlankBottom int
	Styles                Styles
	// States says for single actions of the borders how their hint shows now,
	// by action name; an action not in it is drawn as its row says. Each
	// action must be one the box shows, or NewBox panics.
	States map[string]ActionState
	// TwoWay names actions drawn two-way on this box, besides those of the
	// keymap's Spec.TwoWay, which names them in all tables.
	TwoWay []string
	// FirstKey shows each action by its row's display or, without one, its
	// first key (↵ open), not all its keys (↵/o open); a two-way action stays
	// one pair (↑↓).
	FirstKey bool
	// BottomMsgRoom is the frame's (see Frame).
	BottomMsgRoom int
}

// DefaultConfig returns a Config in DefaultStyles.
func DefaultConfig() Config { return Config{Styles: DefaultStyles()} }

// Box is a popup's frame whose keys come from a keymap: the actions of
// TopActions at the right of the top border, those of BottomActions at the
// right of the bottom one, looked up on its page of the keymap (SetKeys) as
// keymap.Key looks keys up (KeyMapView.Rows), as they are in the keymap it
// has now. The frame's Top and Bottom are shown before them, its Note first,
// for what is no key (a position, 3/10); its Msg, set by SetMsg, in place of
// the bottom keys. NewBox makes a box, the Set methods return an updated copy.
// A box has no keys of its own and names at least one action, a close key
// among them: a popup the user cannot leave is a mistake. A frame without keys
// is a Frame.
type Box struct {
	Frame
	TopActions, BottomActions []string
	States                    map[string]ActionState
	TwoWay                    []string
	FirstKey                  bool
	keys                      keymap.KeyMapView
	theme                     theme.Theme
}

// NewBox returns the box of cfg. It panics when it names no action, or when
// cfg.Keys lacks one of the actions it names (bubble.Need).
func NewBox(cfg Config) Box {
	b := Box{
		Frame: Frame{
			Title: cfg.Title, Styles: cfg.Styles,
			BlankTop: cfg.BlankTop, BlankBottom: cfg.BlankBottom, BottomMsgRoom: cfg.BottomMsgRoom,
		},
		TopActions: slices.Clone(cfg.TopActions), BottomActions: slices.Clone(cfg.BottomActions),
		States: maps.Clone(cfg.States), TwoWay: slices.Clone(cfg.TwoWay), FirstKey: cfg.FirstKey, keys: cfg.Keys, theme: cfg.Theme,
	}
	b.need(cfg.Keys)
	return b
}

// need panics when b names no action, or when v lacks one it names.
func (b Box) need(v keymap.KeyMapView) {
	named := slices.Concat(b.TopActions, b.BottomActions)
	if len(named) == 0 {
		panic("popup: a Box names no action; it shows at least a close key from its page (a frame without keys is a Frame)")
	}
	bubble.Need("popup", v, named...)
	for a := range b.States {
		if !slices.Contains(named, a) {
			panic("popup: States names " + a + ", which the box does not show")
		}
	}
}

// SetTheme returns b in the look of t, as after the user picked another
// theme.
func (b Box) SetTheme(t theme.Theme) Box {
	b.theme = t
	return b
}

// SetStyles returns b in the styles s.
func (b Box) SetStyles(s Styles) Box {
	b.Styles = s
	return b
}

// SetTitle returns b with the name title at the left of the top border.
func (b Box) SetTitle(title string) Box {
	b.Title = title
	return b
}

// SetNote returns b with note before its top keys, for what is no key (a
// position, 3/10); "" shows none.
func (b Box) SetNote(note string) Box {
	b.Note = note
	return b
}

// SetState returns b in which the hint of action shows as st says (see
// ActionState), in place of what it said before; the zero ActionState is the
// row as it is. It panics when the box does not show action. A function in st
// is asked on every draw: a held box needs it once, and a box made for a frame
// reads the state it is made with.
func (b Box) SetState(action string, st ActionState) Box {
	if !slices.Contains(slices.Concat(b.TopActions, b.BottomActions), action) {
		panic("popup: SetState names " + action + ", which the box does not show")
	}
	b.States = maps.Clone(b.States)
	if b.States == nil {
		b.States = map[string]ActionState{}
	}
	b.States[action] = st
	return b
}

// SetKeys returns b showing the keys of the page v is a view of, as after the
// user changed them; it panics when v lacks an action b names (bubble.Need).
func (b Box) SetKeys(v keymap.KeyMapView) Box {
	b.need(v)
	b.keys = v
	return b
}

// SetMsg returns b with msg in place of the bottom keys, until ClearMsg;
// msg is drawn printable (termsafe.Text), plain text: not one that carries its
// own colour sequences.
func (b Box) SetMsg(msg string) Box {
	b.Msg = msg
	return b
}

// ClearMsg returns b with its bottom keys again.
func (b Box) ClearMsg() Box { return b.SetMsg("") }

// Layout returns the box for content of size want, at most room, as
// Frame.Layout with the keys of its actions.
func (b Box) Layout(want, room geom.Size) Layout { return b.frame().Layout(want, room) }

// Fit returns the box for body, at most room, as Frame.Fit with the keys of
// its actions.
func (b Box) Fit(body string, room geom.Size) Layout { return b.frame().Fit(body, room) }

// View draws body in the box it gets in room, as Frame.View with the keys of
// its actions.
func (b Box) View(body string, room geom.Size) string { return b.frame().View(body, room) }

// ViewRows draws rows and scrolls them, as Frame.ViewRows with the keys of its
// actions.
func (b Box) ViewRows(rows []string, top int, room geom.Size) string {
	return b.frame().ViewRows(rows, top, room)
}

// Render draws body in the box l (from Layout or Fit), exactly l.Outer wide and
// high, as Frame.Render with the keys of its actions.
func (b Box) Render(body string, l Layout) string { return b.frame().Render(body, l) }

// frame returns b's frame with the keys of its actions after its own.
func (b Box) frame() Frame {
	f := b.Frame
	f.Top = append(slices.Clone(f.Top), b.bindings(b.TopActions)...)
	f.Bottom = append(slices.Clone(f.Bottom), b.bindings(b.BottomActions)...)
	return f
}

// bindings returns the keys of actions on b's page: a two-way action (of
// the keymap's Spec.TwoWay or of b.TwoWay) once, with FirstKey the others
// as teakeys.ShownFirstOfAction shows them (their display or first key; a hidden row
// stays out),
// its forward keys with the help of both; an action without a row is left
// out, and so is one whose ActionState.Applies says no.
func (b Box) bindings(actions []string) []key.Binding {
	var bs []key.Binding
	for _, a := range actions {
		st := b.States[a]
		if st.Applies != nil && !st.Applies() {
			continue
		}
		rows := b.keys.Actions(a)
		bind := teakeys.ViewBinding(b.keys, a, key.Binding{})
		twoWay := b.keys.TwoWay(a) || slices.Contains(b.TwoWay, a)
		if twoWay {
			bind, _ = teakeys.ViewTwoWay(b.keys, a, key.Binding{}, key.Binding{})
		}
		if b.FirstKey && len(rows) > 0 && !rows[0].Hidden {
			bind.SetHelp(teakeys.ShownFirstOfAction(rows[0], twoWay), bind.Help().Desc)
		}
		if st.Label != nil && len(rows) > 0 {
			bind.SetHelp(bind.Help().Key, rows[0].LabelOf(st.Label()))
		}
		bs = append(bs, bind)
	}
	return bs
}
