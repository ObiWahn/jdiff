package popup_test

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/keymap"

	"jdiff/internal/geom"
	"jdiff/internal/listview"
	"jdiff/internal/popup"
)

// show prints a drawn box without its colours.
func show(s string) { fmt.Println(ansi.Strip(s)) }

// keysFile is what an application keeps in its keybindings.toml: the page of
// the popup is the table list.
const keysFile = `
list = [
    { action = "open", keys = ["enter", "o"], label = ["open"], help = "open the mail" },
    { action = "move", keys = ["down", "up"], label = ["move"], help = "move" },
    { action = "close", keys = ["esc", "q"], label = ["close"], help = "close the popup" },
    { action = "search", keys = ["/"], label = ["search"], help = "search" },
]
`

func newBox() popup.Box {
	km, err := keymap.Parse(keysFile, keymap.Spec{Tables: []string{"list"}, TwoWay: []string{"move"}})
	if err != nil {
		panic(err)
	}
	return popup.NewBox(popup.Config{
		Title: "Mails", Keys: km.View("list"),
		TopActions: []string{"open", "close"}, BottomActions: []string{"move", "search"},
		Styles: popup.DefaultStyles(),
	})
}

// A Frame only draws: the caller passes the keys it handles as bindings. The
// box is as wide as its content or its border texts need, at most the room.
func ExampleFrame_View() {
	bind := func(k, what string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, what)) }
	f := popup.Frame{
		Title:  "Tags",
		Top:    []key.Binding{bind("enter", "toggle"), bind("q", "close")},
		Bottom: []key.Binding{bind("/", "search")},
	}
	show(f.View("▶ like\n  skip", geom.Size{W: 80}))
	// Output:
	// ╭─ Tags ─ enter toggle · q close ─╮
	// │ ▶ like                          │
	// │   skip                          │
	// ╰────────────────────── / search ─╯
}

// A Box takes the keys of its borders from the keymap by action name: all
// the keys of an action, a two-way action once (↑↓).
func ExampleBox() {
	show(newBox().View("▶ inbox\n  sent", geom.Size{W: 80}))
	// Output:
	// ╭─ Mails ─ ↵/o open · esc/q close ─╮
	// │ ▶ inbox                          │
	// │   sent                           │
	// ╰───────────── ↑↓ move · / search ─╯
}

// FirstKey shows one key per action, the row's display or its first key, to
// keep a popup short.
func ExampleBox_FirstKey() {
	b := newBox()
	b.FirstKey = true
	show(b.View("▶ inbox\n  sent", geom.Size{W: 80}))
	// Output:
	// ╭─ Mails ─ ↵ open · esc close ─╮
	// │ ▶ inbox                      │
	// │   sent                       │
	// ╰───────── ↑↓ move · / search ─╯
}

// A message takes the place of the bottom keys until ClearMsg.
func ExampleBox_SetMsg() {
	b := newBox().SetMsg("archived 1")
	show(b.View("▶ inbox\n  sent", geom.Size{W: 80}))
	// Output:
	// ╭─ Mails ─ ↵/o open · esc/q close ─╮
	// │ ▶ inbox                          │
	// │   sent                           │
	// ╰───────────────────── archived 1 ─╯
}

// SetState says per action how its hint shows, and the box asks when it is
// drawn, so a box held once follows the application: here search is in the
// border only while there is something to search. Applies leaves a hint out
// and its key still works; Label picks the word from the row's label list (a
// key that reads "regex" or "plain"). Only the named actions change.
func ExampleBox_SetState() {
	mails := 0
	b := newBox().SetState("search", popup.ActionState{Applies: func() bool { return mails > 0 }})
	show(b.View("▶ inbox\n  sent", geom.Size{W: 80}))
	mails = 2
	show(b.View("▶ inbox\n  sent", geom.Size{W: 80}))
	// Output:
	// ╭─ Mails ─ ↵/o open · esc/q close ─╮
	// │ ▶ inbox                          │
	// │   sent                           │
	// ╰──────────────────────── ↑↓ move ─╯
	// ╭─ Mails ─ ↵/o open · esc/q close ─╮
	// │ ▶ inbox                          │
	// │   sent                           │
	// ╰───────────── ↑↓ move · / search ─╯
}

// listKeys is the page of a list box: the list's move and page, and the actions
// of the box's borders.
const listKeys = `
lb = [
    { action = "move", keys = ["down", "up"], label = ["move"] },
    { action = "page", keys = ["pgdown", "pgup"], label = ["page"] },
    { action = "open", keys = ["enter"], label = ["open"] },
    { action = "close", keys = ["esc"], label = ["close"] },
]
`

// A ListBox is a list in a box: the rows that fit by the box's own frame, the
// box as wide as the widest row of all so that it keeps its size while the list
// scrolls, one page of keys for the list and the borders, a message in the
// bottom border, the empty text while there are no rows. Held once; SetItems
// and SetRoom when they change, Update for the keys, View to draw.
func ExampleListBox() {
	km, err := keymap.Parse(listKeys, keymap.Spec{Tables: []string{"lb"}, TwoWay: []string{"move", "page"}})
	if err != nil {
		panic(err)
	}
	lc := listview.DefaultScrollListConfig[string]()
	lc.Keys, lc.Title = km.View("lb"), "Mailboxes"
	box := popup.NewListBox(popup.ListBoxConfig[string]{
		ScrollListConfig: lc,
		Box:              popup.Config{TopActions: []string{"open", "close"}, BottomActions: []string{"move"}, Styles: popup.DefaultStyles()},
		Empty:            "no mailboxes",
	})
	box = box.SetRoom(geom.Size{W: 60, H: 6}).SetItems([]string{"inbox", "sent", "drafts", "archive 2025", "trash", "spam"})
	box, _ = box.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	show(box.View())
	show(box.SetMsg("saved").View())
	// Output:
	// ╭─ Mailboxes ─ ↵ open · esc close ─╮
	// │   inbox                          │
	// │ ▶ sent                           │
	// │   drafts                         │
	// │   ↓ 3 below                      │
	// ╰──────────────────────── ↑↓ move ─╯
	// ╭─ Mailboxes ─ ↵ open · esc close ─╮
	// │   inbox                          │
	// │ ▶ sent                           │
	// │   drafts                         │
	// │   ↓ 3 below                      │
	// ╰────────────────────────── saved ─╯
}

// A text to scroll is wrapped to what a row may have, RowWidth, before SetItems;
// Reset puts it on its first row again when the popup opens, Size is what
// View draws, to place it.
func ExampleListBox_RowWidth() {
	km, err := keymap.Parse(listKeys, keymap.Spec{Tables: []string{"lb"}, TwoWay: []string{"move", "page"}})
	if err != nil {
		panic(err)
	}
	lc := listview.DefaultScrollListConfig[string]()
	lc.Keys, lc.Title, lc.HideCursor = km.View("lb"), "Help", true
	box := popup.NewListBox(popup.ListBoxConfig[string]{
		ScrollListConfig: lc,
		Box:              popup.Config{TopActions: []string{"close"}, Styles: popup.DefaultStyles()},
	})
	room := geom.Size{W: 30, H: 6}
	text := "Move with the arrow keys, page with pgdown and pgup, and close with esc when you have read enough of this text."
	rows := strings.Split(ansi.Wrap(text, box.RowWidth(room.W), ""), "\n")
	box = box.SetRoom(room).SetItems(rows)
	fmt.Println("a row may have", box.RowWidth(room.W), "columns; the box is", box.Size())
	show(box.View())
	box, _ = box.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	show(box.View())
	show(box.Reset().View())
	// Output:
	// a row may have 24 columns; the box is {30 6}
	// ╭─ Help ───────── esc close ─╮
	// │   Move with the arrow      │
	// │   keys, page with pgdown   │
	// │   and pgup, and close with │
	// │   ↓ 2 below                │
	// ╰────────────────────────────╯
	// ╭─ Help ───────── esc close ─╮
	// │   ↑ 2 above                │
	// │   and pgup, and close with │
	// │   esc when you have read   │
	// │   enough of this text.     │
	// ╰────────────────────────────╯
	// ╭─ Help ───────── esc close ─╮
	// │   Move with the arrow      │
	// │   keys, page with pgdown   │
	// │   and pgup, and close with │
	// │   ↓ 2 below                │
	// ╰────────────────────────────╯
}

// Rows that may be more than fit scroll in the room: ViewRows draws from row
// top and puts the position in the top border.
func ExampleFrame_ViewRows() {
	var rows []string
	for i := 1; i <= 8; i++ {
		rows = append(rows, fmt.Sprintf("mail %d", i))
	}
	f := popup.Frame{Title: "Mails"}
	show(f.ViewRows(rows, 2, geom.Size{W: 40, H: 6})) // the borders and four rows
	// Output:
	// ╭─ Mails ─ 3/8 ─╮
	// │ mail 3        │
	// │ mail 4        │
	// │ mail 5        │
	// │ mail 6        │
	// ╰───────────────╯
}

// Layout gives the rows that show, for a page key, and whether the content
// scrolls; the borders and the blank rows are the frame's, never counted by
// hand. When the content does not fit, the blank rows give way to it.
func ExampleFrame_Layout() {
	f := popup.Frame{Title: "Mails", BlankTop: 1, BlankBottom: 1}
	room := geom.Size{W: 40, H: 12}
	fits := f.Layout(geom.Size{W: 20, H: 3}, room)
	fmt.Println("3 rows:", fits.Inner.H, fits.Outer.H, fits.CutH)
	more := f.Layout(geom.Size{W: 20, H: 100}, room)
	fmt.Println("100 rows:", more.Inner.H, more.Outer.H, more.CutH)
	// Output:
	// 3 rows: 3 7 false
	// 100 rows: 10 12 true
}
