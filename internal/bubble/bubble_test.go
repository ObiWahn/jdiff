package bubble

import (
	"strings"
	"testing"

	"jdiff/internal/keymap"
)

func page(t *testing.T) keymap.KeyMapView {
	t.Helper()
	km, err := keymap.Parse(`list = [{ action = "move", keys = ["down", "up"] }, { action = "page", keys = ["pgdown", "pgup"] }]`,
		keymap.Spec{Tables: []string{"list"}})
	if err != nil {
		t.Fatal(err)
	}
	return km.View("list")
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

// Need accepts a page that has the actions, and panics naming the bubble and
// what is missing, for a page and for no page.
func TestNeed(t *testing.T) {
	v := page(t)
	if msg := panics(func() { Need("list", v, "move", "page") }); msg != "" {
		t.Errorf("a page with the actions: panic %q", msg)
	}
	if msg := panics(func() { Need("list", v) }); msg != "" {
		t.Errorf("no actions needed: panic %q", msg)
	}
	msg := panics(func() { Need("sortbar", v, "move", "flip", "leave") })
	if !strings.Contains(msg, "sortbar") || !strings.Contains(msg, "page list") || !strings.Contains(msg, "flip, leave") || strings.Contains(msg, "move") {
		t.Errorf("a page without flip and leave: panic %q, want the bubble, the page and flip, leave only", msg)
	}
	msg = panics(func() { Need("sortbar", keymap.KeyMapView{}, "flip", "leave") })
	if !strings.Contains(msg, "sortbar") || !strings.Contains(msg, "Keys is not set") || !strings.Contains(msg, "flip, leave") {
		t.Errorf("no page: panic %q, want the bubble, Keys is not set and the actions", msg)
	}
}
