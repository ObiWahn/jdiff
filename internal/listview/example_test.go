package listview_test

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/keymap"

	"jdiff/internal/libkeys"
	"jdiff/internal/listview"
)

// pages returns the keys the lists read: an application uses the pages of its
// own keybindings.toml, these examples the template of package keys.
func pages() (nav, sel keymap.KeyMapView) {
	km, err := keymap.Parse(keys.Defaults, keys.Spec)
	if err != nil {
		panic(err)
	}
	return km.View("list"), km.View("select")
}

func items(n int) []string {
	var out []string
	for i := 1; i <= n; i++ {
		out = append(out, fmt.Sprintf("item %02d", i))
	}
	return out
}

var (
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
)

// A ScrollList is navigation only: a viewport, a cursor and scroll
// indicators. Give it the page of keys (with listview.NavActions) and, each
// frame, the height it may draw; Focus shows the cursor.
func ExampleNewScrollList() {
	nav, _ := pages()
	cfg := listview.DefaultScrollListConfig[string]()
	cfg.Keys = nav
	list := listview.NewScrollList(cfg).SetItems(items(20)).SetViewH(6).Focus()
	fmt.Print(ansi.Strip(list.View()))
	// Output:
	// ▶ item 01
	//   item 02
	//   item 03
	//   item 04
	//   item 05
	//   ↓ 15 below
}

// Update moves the cursor by the keys of the page; the viewport follows and
// keeps rows around the cursor (ScrollOff).
func ExampleScrollList_Update() {
	nav, _ := pages()
	cfg := listview.DefaultScrollListConfig[string]()
	cfg.Keys = nav
	list := listview.NewScrollList(cfg).SetItems(items(20)).SetViewH(6).Focus()
	for range 8 {
		list, _ = list.Update(down)
	}
	fmt.Println(list.Cursor())
	fmt.Print(ansi.Strip(list.View()))
	// Output:
	// 8
	//   ↑ 7 above
	//   item 08
	// ▶ item 09
	//   item 10
	//   item 11
	//   ↓ 9 below
}

// HideCursor makes the list a text to scroll, a help or a log: no cursor is
// drawn, and move and page scroll the window itself, at once. A page starts at
// the first row the last one hid.
func ExampleScrollListConfig_hideCursor() {
	nav, _ := pages()
	cfg := listview.DefaultScrollListConfig[string]()
	cfg.Keys = nav
	cfg.HideCursor = true
	list := listview.NewScrollList(cfg).SetItems(items(20)).SetViewH(6).Focus()
	list, _ = list.Update(down)
	fmt.Print(ansi.Strip(list.View()))
	list, _ = list.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	fmt.Print(ansi.Strip(list.View()))
	// Output:
	//   ↑ 2 above
	//   item 03
	//   item 04
	//   item 05
	//   item 06
	//   ↓ 14 below
	//   ↑ 6 above
	//   item 07
	//   item 08
	//   item 09
	//   item 10
	//   ↓ 10 below
}

// A page that lacks an action the list needs makes the constructor panic;
// the application finds it at startup with Missing.
func ExampleNavActions() {
	nav, sel := pages()
	fmt.Println(nav.Missing(listview.NavActions...), sel.Missing(listview.SelectActions...))
	fmt.Println(sel.Missing(listview.NavActions...))
	// Output:
	// [] []
	// [move page]
}

// A MarkerList adds a selection and actions. The select key toggles the cursor
// row and moves the cursor down. An action key sends an ActionMsg with the rows
// it applies to: the selected rows if any, else the cursor's.
func ExampleNewMarkerList() {
	nav, sel := pages()
	cfg := listview.DefaultMarkerListConfig[string]()
	cfg.Keys, cfg.Select = nav, sel
	cfg.Actions = []listview.Action{
		{Name: "open", Binding: key.NewBinding(key.WithKeys("enter"))},
	}
	list := listview.NewMarkerList(cfg).SetItems(items(5)).SetViewH(5).Focus()

	list, _ = list.Update(space) // select row 1: the select key also moves the cursor down
	list, _ = list.Update(down)  // skip row 2
	list, _ = list.Update(space) // select row 3
	fmt.Print(ansi.Strip(list.View()))

	_, cmd := list.Update(enter)
	msg := cmd().(listview.ActionMsg)
	fmt.Println(msg.Name, msg.Indices)
	// Output:
	// ● item 01
	//   item 02
	// ● item 03
	// ▶ item 04
	//   item 05
	// open [0 2]
}

// The current item is the one the application works with (the open mail, the
// playing track): a marker of its own, set from outside.
func ExampleMarkerList_SetCurrent() {
	nav, sel := pages()
	cfg := listview.DefaultMarkerListConfig[string]()
	cfg.Keys, cfg.Select = nav, sel
	list := listview.NewMarkerList(cfg).SetItems(items(3)).SetViewH(3).Focus()
	list = list.SetCurrent(1)
	fmt.Print(ansi.Strip(list.View()))
	list = list.SetCurrent(listview.CurrentNone)
	fmt.Print(ansi.Strip(list.View()))
	// Output:
	// ▶ item 01
	// • item 02
	//   item 03
	// ▶ item 01
	//   item 02
	//   item 03
}
