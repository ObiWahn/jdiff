package teakeys_test

import (
	"fmt"

	"charm.land/bubbles/v2/key"

	"jdiff/internal/keymap"
	"jdiff/internal/teakeys"
)

// file is the keys file of these examples, what an application keeps in its
// keybindings.toml: move goes two ways, save shows ^s instead of ctrl+s, quit
// is hidden from the hints but listed in the help.
const file = `
list = [
    { action = "move", keys = ["down", "up"], label = ["move"], help = "move, {open} opens" },
    { action = "open", keys = ["enter", "o"], label = ["open"], help = "open the entry" },
    { action = "save", keys = ["ctrl+s"], display = "^s", label = ["save"], help = "save it" },
    { action = "quit", keys = ["q"], help = "quit", hidden = true },
]
help = [
    { heading = "List" },
    { action = "move" },
    { action = "open" },
    { note = "{save} saves" },
    { action = "save" },
    { action = "quit" },
]
`

func parse() *keymap.Keymap {
	km, err := keymap.Parse(file, keymap.Spec{Tables: []string{"list"}, TwoWay: []string{"move"}})
	if err != nil {
		panic(err)
	}
	return km
}

// A widget takes the keys of an action from the table as one binding: all
// the keys of the action, the help of its first row.
func ExampleBinding() {
	open := teakeys.Binding(parse(), "list", "open", key.Binding{})
	fmt.Println(open.Keys(), open.Help().Key, open.Help().Desc)
	// Output: [enter o] ↵/o open
}

// An action that goes two ways has the first key of each row forward and the
// second back; both have the same help.
func ExampleTwoWay() {
	down, up := teakeys.TwoWay(parse(), "list", "move", key.Binding{}, key.Binding{})
	fmt.Println(down.Keys(), up.Keys(), down.Help().Key)
	// Output: [down] [up] ↑↓
}

// A hint draws only bindings with a help key: a hidden row's binding has
// none, so a status bar passes its bindings through Visible.
func ExampleVisible() {
	km := parse()
	bar := teakeys.Visible(
		teakeys.Binding(km, "list", "open", key.Binding{}),
		teakeys.Binding(km, "list", "quit", key.Binding{}),
	)
	fmt.Println(len(bar), bar[0].Help().Desc)
	// Output: 1 open
}

// A hint that names one key per action shows the display, else the first key,
// and the pair for an action that goes two ways.
func ExampleShownFirst() {
	km := parse()
	for _, action := range []string{"move", "open", "save"} {
		fmt.Println(action, teakeys.ShownFirst(km, "list", action))
	}
	// Output:
	// move ↑↓
	// open ↵
	// save ^s
}

// A widget that works on a row it holds, not on an action of the keymap (a
// list with a line for each row, keys typed and not yet in any row), shows it
// with ShownOfAction; the caller says whether the action goes two ways.
func ExampleShownOfAction() {
	km := parse()
	row := km.ActionsAt("list", "open")[0]
	fmt.Println(teakeys.ShownOfAction(row, km.TwoWay("open")))
	typed := keymap.ActionContext{Name: "open", Keys: []string{"pgdown", "f5"}}
	fmt.Println(teakeys.ShownOfAction(typed, km.TwoWay("open")))
	// Output:
	// ↵/o
	// pgdn/F5
}

// A help page draws Lines: the keys and the words as a hint shows them, and
// the keys as the file names them stay in Keys for what orders or checks by
// them.
func ExampleLines() {
	for _, l := range teakeys.Lines(parse()) {
		fmt.Printf("[%s] %s %v\n", l.ShownKeys, l.ShownText, l.Keys)
	}
	// Output:
	// [] List []
	// [↑↓] move, ↵/o opens [down up]
	// [↵/o] open the entry [enter o]
	// [] ^s saves []
	// [^s] save it [ctrl+s]
	// [q] quit [q]
}

// Display is how one key shows: by names.toml, modifiers kept.
func ExampleDisplay() {
	fmt.Println(teakeys.Display("enter"), teakeys.Display("ctrl+pgdown"), teakeys.Display("f5"))
	// Output: ↵ ctrl+pgdn F5
}
