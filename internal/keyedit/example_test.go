package keyedit_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/keymap"

	"jdiff/internal/bubble"
	"jdiff/internal/geom"
	"jdiff/internal/keyedit"
	"jdiff/internal/libkeys"
)

// appFile is the keymap the popup edits: the application's own
// keybindings.toml. The popup's own keys are another page, with Actions.
const appFile = `
list = [
    { action = "open", keys = ["enter"], help = "open the mail" },
    { action = "quit", keys = ["q", "ctrl+c"], help = "quit" },
]
`

// open returns the popup on the application's keymap, saving to a user's
// file in dir, as an application wires it: Save and Reset are the
// SaveUser and ResetUser of the application's own keymap.
func open(dir string) (keyedit.Model, string) {
	app, err := keymap.Parse(appFile, keymap.Spec{Tables: []string{"list"}})
	if err != nil {
		panic(err)
	}
	own, err := keymap.Parse(keys.Defaults, keys.Spec) // the popup's own keys
	if err != nil {
		panic(err)
	}
	path := filepath.Join(dir, "keybindings.toml")
	pop := keyedit.New(keyedit.Config{
		Common:  bubble.Common{Keys: own.View("keyedit")},
		Builtin: app,
		File:    "keybindings.toml",
		Save: func(table, action string, rows [][]string) (*keymap.Keymap, error) {
			return app.SaveUser(path, table, action, rows)
		},
		Reset: func() (*keymap.Keymap, error) { return app.ResetUser(path) },
	}, app).SetSize(geom.Size{W: 80, H: 9})
	return pop, path
}

// The popup lists the rows with keys, table by table; its own keys are in the
// frame. Draw View over the screen with the overlay package.
func ExampleNew() {
	dir, _ := os.MkdirTemp("", "keyedit")
	defer os.RemoveAll(dir)
	pop, _ := open(dir)
	fmt.Println(ansi.Strip(pop.View()))
	// Output:
	// ╭─ keybindings ─ ↵ set · esc close · a add · ⌫ built-in · del all built-in ─╮
	// │                                                                           │
	// │ ▶   list  ↵         open the mail                                         │
	// │     list  q/ctrl+c  quit                                                  │
	// │                                                                           │
	// ╰─────────────────────────────────────────────────────────────── * changed ─╯
}

// Update takes a key and says what it did. enter takes the key pressed next
// as the row's keys; the popup saves through Config.Save and gives the keys
// that apply then (Keymap), so the application rebuilds its bindings on
// Changed.
func ExampleModel_Update() {
	dir, _ := os.MkdirTemp("", "keyedit")
	defer os.RemoveAll(dir)
	pop, path := open(dir)

	pop, r := pop.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	fmt.Println(r == keyedit.Open, pop.Capturing()) // every key but the cancel key is taken now

	pop, r = pop.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	fmt.Println(r == keyedit.Changed, pop.Keymap().ActionsIn("list", "open")[0].Keys)

	file, _ := os.ReadFile(path)
	fmt.Println(strings.Contains(string(file), `keys = ["x"]`))
	// Output:
	// true true
	// true [x]
	// true
}

// esc closes the popup, answers no and stops taking keys: three states that
// never act together. The application lists the popup's sets in its Spec, or
// the conflict check of its keymap reports the key.
func ExampleMayShareKey() {
	const popupKeys = `
dialog = [
    { action = "close", keys = ["esc"] },
    { action = "no", keys = ["esc"] },
    { action = "capture_cancel", keys = ["esc"] },
]`
	spec := keymap.Spec{Tables: []string{"dialog"}}
	km, err := keymap.Parse(popupKeys, spec)
	if err != nil {
		panic(err)
	}
	fmt.Println("without:", len(km.Problems()) > 0)

	spec.MayShareKey = keyedit.MayShareKey
	km, err = keymap.Parse(popupKeys, spec)
	if err != nil {
		panic(err)
	}
	fmt.Println("with:", len(km.Problems()) > 0)
	// Output:
	// without: true
	// with: false
}
