package keyedit

import (
	"testing"

	"jdiff/internal/libtheme"
)

// A zero Theme is the default look: SetTheme changes no screen.
func TestSetThemeZero(t *testing.T) {
	m, _ := open(t)
	if got, want := m.SetTheme(theme.Theme{}).View(), m.View(); got != want {
		t.Errorf("view after SetTheme:\n%q\nwant\n%q", got, want)
	}
}
