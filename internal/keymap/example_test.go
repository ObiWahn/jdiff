package keymap_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jdiff/internal/keymap"
)

// file is the built-in keybindings.toml of these examples: what an
// application embeds. The code switches on actions, never on keys.
const file = `
everywhere = [
    { action = "quit", keys = ["q", "ctrl+c"], label = ["quit"], help = "quit" },
]
list = [
    { action = "move", keys = ["down", "up"], help = "move the cursor" },
    { action = "move", keys = ["j", "k"], help = "move the cursor" },
    { action = "print", keys = ["p", "enter"], help = "add a line" },
]
help = [
    { heading = "Everywhere" },
    { action = "quit" },
    { heading = "List", sub = true },
    { table = "list", action = "move" },
    { note = "{print} adds a line" },
]
`

// spec says which tables the file has, which tables a page looks in, and
// which actions take two keys, one for each way.
var spec = keymap.Spec{
	Tables: []string{"everywhere", "list"},
	Pages:  map[string][]string{"list": {"list", "everywhere"}}, // the page's own table first
	TwoWay: []string{"move"},
}

func parse() *keymap.Keymap {
	km, err := keymap.Parse(file, spec)
	if err != nil {
		panic(err)
	}
	return km
}

// A key is looked up by page, not by table: the page names the tables it looks
// in, in order. Hit is what a key does: the action, and the key's place in the
// row, which gives the way of a two-way action.
func ExampleKeymap_Key() {
	km := parse()
	fmt.Printf("%+v\n", km.Key("list", "j"))       // the first key of a row goes down
	fmt.Printf("%+v\n", km.Key("list", "k"))       // the second goes up
	fmt.Printf("%+v\n", km.Key("list", "q"))       // not in list: the page's next table
	fmt.Printf("%+v\n", km.Key("everywhere", "j")) // that page looks nowhere else
	// Output:
	// {Action:move I:0 Letter:false}
	// {Action:move I:1 Letter:false}
	// {Action:quit I:0 Letter:false}
	// {Action: I:0 Letter:false}
}

// A widget takes its keys from a view of the keymap on one page. Missing is
// the check an application makes at startup for each page it hands to a
// widget: the actions the page has no row of.
func ExampleKeymap_View() {
	view := parse().View("list")
	fmt.Println(view.Name(), view.Actions("move")[0].Keys, view.Actions("move")[1].Keys)
	fmt.Println(view.Missing("move", "print", "page"))
	// Output:
	// list [down up] [j k]
	// [page]
}

// The words of a help or a note name keys with placeholders, so that they
// follow the keys a user's file sets. Text gives the keys as the file names
// them; Replace lets the caller show them otherwise.
func ExampleKeymap_Text() {
	km := parse()
	fmt.Println(km.Text("press {print} to add a line"))
	fmt.Println(km.Replace("press {print} to add a line", func(r keymap.ActionContext) string {
		return strings.Join(r.Keys, "/")
	}))
	// Output:
	// press p enter to add a line
	// press p/enter to add a line
}

// Lines are the lines of the help page: a heading, a note, or an action with
// its keys and its words, the placeholders replaced.
func ExampleKeymap_Lines() {
	for _, l := range parse().Lines() {
		fmt.Printf("%q %v\n", l.Text, l.Keys)
	}
	// Output:
	// "Everywhere" []
	// "quit" [q ctrl+c]
	// "List" []
	// "move the cursor" [down up]
	// "p enter adds a line" []
}

// Problems is what an application checks its own file for in a test: a key
// with two actions in one table is refused, unless Spec.MayShareKey says the
// two never act together (a list and its input line, kept apart by a state).
func ExampleKeymap_Problems() {
	const clash = `
list = [
    { action = "apply", keys = ["enter"], help = "apply" },
    { action = "search_done", keys = ["enter"], help = "end the search" },
]`
	s := keymap.Spec{Tables: []string{"list"}}
	km, _ := keymap.Parse(clash, s)
	fmt.Println(km.Problems())

	s.MayShareKey = [][]string{{"apply"}, {"search_done"}}
	km, _ = keymap.Parse(clash, s)
	fmt.Println(km.Problems())
	// Output:
	// [key enter has two actions in list: apply, search_done]
	// []
}

// MayShareKeyPairs names the pairs of actions that never act together, for one
// page or, with no page, for every page: here esc closes the dialog and also
// dismisses a warning, but only on the page of the dialog.
func ExampleSpec_MayShareKeyPairs() {
	const clash = `
everywhere = [{ action = "dismiss", keys = ["esc"], help = "dismiss a warning" }]
dialog = [{ action = "cancel", keys = ["esc"], help = "close the dialog" }]
list = [{ action = "clear", keys = ["esc"], help = "clear the search" }]`
	s := keymap.Spec{
		Tables: []string{"everywhere", "dialog", "list"},
		Pages:  map[string][]string{"dialog": {"everywhere", "dialog"}, "list": {"everywhere", "list"}},
	}
	km, _ := keymap.Parse(clash, s)
	fmt.Println(km.Problems())

	s.MayShareKeyPairs = []keymap.SharePair{{Page: "dialog", A: "dismiss", B: "cancel"}}
	km, _ = keymap.Parse(clash, s)
	fmt.Println(km.Problems())
	// Output:
	// [key esc has two actions on page dialog: dismiss (everywhere), cancel (dialog) key esc has two actions on page list: dismiss (everywhere), clear (list)]
	// [key esc has two actions on page list: dismiss (everywhere), clear (list)]
}

// A pair only lets the check through: the keymap cannot know that the state keeps
// the two actions apart, so the application acts on it. It asks the global
// table first and takes its action only in its state, else it goes on to the
// page's own table.
func ExampleSpec_MayShareKeyPairs_state() {
	const file = `
everywhere = [{ action = "dismiss", keys = ["esc"], help = "dismiss a warning" }]
dialog = [{ action = "cancel", keys = ["esc"], help = "close the dialog" }]`
	km, _ := keymap.Parse(file, keymap.Spec{
		Tables:           []string{"everywhere", "dialog"},
		Pages:            map[string][]string{"live_dialog": {"everywhere", "dialog"}},
		MayShareKeyPairs: []keymap.SharePair{{Page: "live_dialog", A: "dismiss", B: "cancel"}},
	})
	fmt.Println(km.Problems())
	esc := func(warning bool) string {
		if a := km.Key("everywhere", "esc").Action; a == "dismiss" && warning {
			return a // the global action, in its state
		}
		return km.Key("dialog", "esc").Action // the page's own table
	}
	fmt.Println(esc(true), esc(false))
	// Output:
	// []
	// dismiss cancel
}

// A user's file changes only keys. A file with a problem changes nothing, so
// that a mistake cannot take away the keys to quit or to get help.
func ExampleKeymap_WithUser() {
	km := parse()
	user, problems := km.WithUser(`list = [{ action = "print", keys = ["x"] }]`)
	fmt.Println(problems, user.Key("list", "x").Action, user.Key("list", "p").Action == "")

	user, problems = km.WithUser(`list = [{ action = "nosuch", keys = ["x"] }]`)
	fmt.Println(problems, user.Key("list", "p").Action) // the built-in keys stay
	// Output:
	// [] print true
	// [no action nosuch in list] print
}

// A dialog that changes keys writes them to the user's file in place:
// SetUserRows does it on the text, SaveUser on the file, and both leave the
// rest as it was written, comments too.
func ExampleSetUserRows() {
	text := "# my keys\nlist = [{ action = \"print\", keys = [\"p\"] }]\n"
	out, err := keymap.SetUserRows(text, "list", "print", [][]string{{"x"}})
	fmt.Print(out, err, "\n")
	// Output:
	// # my keys
	// list = [{ action = "print", keys = ["x"] }]
	// <nil>
}

// SaveUser is called on the application's own keymap and returns the keymap
// with the user's file applied; ResetUser moves the file to path.bak and
// returns the application's own keys again.
func ExampleKeymap_SaveUser() {
	dir, _ := os.MkdirTemp("", "keymap")
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "keybindings.toml")
	builtin := parse()

	km, err := builtin.SaveUser(path, "list", "print", [][]string{{"x"}})
	fmt.Println(err, km.Key("list", "x").Action)

	km, err = builtin.ResetUser(path)
	_, bak := os.Stat(path + ".bak")
	fmt.Println(err, km.Key("list", "p").Action, bak == nil)
	// Output:
	// <nil> print
	// <nil> print true
}

// A file with a problem does not stop a change. SaveUser keeps the actions of
// the old file that are good, saves the new keys, moves the old file to
// path.bak (path.bak.1 … when that is taken) and returns a *ReplacedError next
// to the keys that apply. Show it as a note, not as a failure: the save worked.
func ExampleKeymap_SaveUser_brokenFile() {
	dir, _ := os.MkdirTemp("", "keymap")
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "keybindings.toml")
	old := "tools = 1\nlist = [{ action = \"print\", keys = [\"w\"] }]\n" // no table tools
	os.WriteFile(path, []byte(old), 0o644)

	km, err := parse().SaveUser(path, "everywhere", "quit", [][]string{{"x"}})
	var replaced *keymap.ReplacedError
	if errors.As(err, &replaced) {
		fmt.Println(filepath.Base(replaced.Backup), replaced.Dropped)
	}
	fmt.Println(km.Key("list", "x").Action, km.Key("list", "w").Action)
	// Output:
	// keybindings.toml.bak [dropped tools: unknown table tools]
	// quit print
}

// An entry of a page may name one action of a table, "table.action": only the
// rows of that action count on the page, and Conflicts sees them there. It was
// built for a popup that closes on the key that opened it; no application
// uses it today, as the key is bound twice, once in each table.
func ExampleSpec_pageEntry() {
	const popups = `
everywhere = [
    { action = "info", keys = ["?"], help = "about" },
    { action = "quit", keys = ["q"], help = "quit" },
]
info_popup = [
    { action = "close", keys = ["esc"], help = "close" },
    { action = "scroll", keys = ["?"], help = "scroll" },
]`
	s := keymap.Spec{
		Tables: []string{"everywhere", "info_popup"},
		Pages:  map[string][]string{"info_popup": {"info_popup", "everywhere.info"}},
	}
	km, _ := keymap.Parse(popups, s)
	fmt.Println(km.Key("info_popup", "esc").Action, km.Key("info_popup", "q").Action == "") // quit is not taken
	fmt.Println(km.Conflicts())
	// Output:
	// close true
	// [key ? has two actions on page info_popup: scroll (info_popup), info (everywhere)]
}
