package popup

import (
	"testing"

	"jdiff/internal/geom"
	"jdiff/internal/libtheme"
)

// A zero Theme is the default look: SetTheme changes no screen.
func TestSetThemeZero(t *testing.T) {
	b := NewBox(Config{Title: "title", Keys: boxKeys(t).View("p"), TopActions: []string{"select"}})
	room := geom.Size{W: 40, H: 10}
	if got, want := b.SetTheme(theme.Theme{}).View("body", room), b.View("body", room); got != want {
		t.Errorf("view after SetTheme:\n%q\nwant\n%q", got, want)
	}
}
