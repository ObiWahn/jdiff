package listview

import (
	"testing"

	"jdiff/internal/libtheme"
)

// A zero Theme is the default look: SetTheme changes no screen.
func TestSetThemeZero(t *testing.T) {
	items := []string{"one", "two", "three"}
	s := NewScrollList(testScrollCfg()).SetViewH(5).SetItems(items)
	if got, want := s.SetTheme(theme.Theme{}).View(), s.View(); got != want {
		t.Errorf("scroll list after SetTheme:\n%q\nwant\n%q", got, want)
	}
	m := NewMarkerList(testMarkerCfg()).SetViewH(5).SetItems(items)
	if got, want := m.SetTheme(theme.Theme{}).View(), m.View(); got != want {
		t.Errorf("marker list after SetTheme:\n%q\nwant\n%q", got, want)
	}
}
