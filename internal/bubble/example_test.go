package bubble_test

import (
	"fmt"

	"jdiff/internal/keymap"

	"jdiff/internal/bubble"
)

// Config is the config of a bubble: it embeds Common, the part every bubble
// has (a title, the page its keys come from, the theme), and adds what this
// bubble needs.
type Config struct {
	bubble.Common
	Wrap bool
}

// Actions are the actions this bubble needs of its page of the keymap.
var Actions = []string{"leave", "flip"}

func page(file string) keymap.KeyMapView {
	km, err := keymap.Parse(file, keymap.Spec{Tables: []string{"bar"}})
	if err != nil {
		panic(err)
	}
	return km.View("bar")
}

// panics returns what f panics with, "" when it does not.
func panics(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = r.(string)
		}
	}()
	f()
	return ""
}

// Common is embedded in the config of every bubble; Go 1.27 lets a literal set
// its fields directly.
func ExampleCommon() {
	cfg := Config{Title: "Labels", Keys: page(`bar = [{ action = "flip", keys = ["enter"] }]`), Wrap: true}
	fmt.Println(cfg.Title, cfg.Keys.Name(), cfg.Wrap)
	// Output: Labels bar true
}

// A bubble calls Need when it is made and when it gets new keys: a page that
// lacks an action, or no page, is a mistake of the application's keymap, and
// it shows at once, naming the bubble and what is missing.
func ExampleNeed() {
	fmt.Println(panics(func() { bubble.Need("bar", keymap.KeyMapView{}, Actions...) }))

	p := page(`bar = [{ action = "leave", keys = ["down", "up"] }]`)
	fmt.Println(panics(func() { bubble.Need("bar", p, Actions...) }))

	p = page(`bar = [{ action = "leave", keys = ["down", "up"] }, { action = "flip", keys = ["enter"] }]`)
	fmt.Printf("%q\n", panics(func() { bubble.Need("bar", p, Actions...) }))
	// Output:
	// bar: Keys is not set, it needs the actions leave, flip
	// bar: the keys of page bar lack flip
	// ""
}

// The application finds the same mistake at startup, without a panic, with
// Missing and the Actions each bubble exports.
func ExampleNeed_missing() {
	p := page(`bar = [{ action = "leave", keys = ["down", "up"] }]`)
	fmt.Println(p.Missing(Actions...))
	// Output: [flip]
}
