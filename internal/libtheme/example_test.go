package theme_test

import (
	"fmt"

	"jdiff/internal/keymap"

	"jdiff/internal/libkeys"
	"jdiff/internal/libtheme"
	"jdiff/internal/listview"
)

// The zero Theme is the default look, so a config that sets none is valid and
// a bubble never checks for nil. A Theme is a value: the application holds the
// current one and gives it to a live bubble with SetTheme when the user picks
// another. Theme has no roles yet, so the zero Theme changes no screen.
func ExampleTheme() {
	km, err := keymap.Parse(keys.Defaults, keys.Spec)
	if err != nil {
		panic(err)
	}
	cfg := listview.DefaultScrollListConfig[string]()
	cfg.Keys = km.View("list")
	list := listview.NewScrollList(cfg).SetItems([]string{"a", "b"}).SetViewH(2).Focus()

	themed := list.SetTheme(theme.Theme{})
	fmt.Println(list.View() == themed.View(), theme.Theme{} == theme.Theme{})
	// Output: true true
}
