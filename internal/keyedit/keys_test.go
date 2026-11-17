package keyedit

import (
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"

	"jdiff/internal/keymap"
	"jdiff/internal/keystest"
	"jdiff/internal/libkeys"
)

// pageWith returns the page of a keyedit whose own table, mine, comes in front
// of the shipped tables: what an application writes to change keys of the popup
// and keep the rest.
func pageWith(t *testing.T, mine string) keymap.KeyMapView {
	t.Helper()
	spec := keys.Spec
	spec.Tables = append([]string{"mine"}, spec.Tables...)
	spec.Pages = map[string][]string{"mine": {"mine", "keyedit", "list"}}
	spec.MayShareKey = MayShareKey
	km, err := keymap.Parse(keys.Defaults+mine, spec)
	if err != nil {
		t.Fatal(err)
	}
	return km.View("mine")
}

// The shipped keys give the keys of the popup: enter sets, a adds, d or delete
// gives the built-in keys back, D all of them, esc or q closes; y and n (or
// esc) answer the question, esc stops taking keys; the arrows and paging move
// the cursor. A page may change them; the question's and the capture's keys are
// rows of the page like the others.
func TestKeyMapFrom(t *testing.T) {
	k := KeyMapFrom(keystest.Defaults(t).View("keyedit"))
	for _, c := range []struct {
		field     string
		got, want key.Binding
	}{
		{"Set", k.Set, keystest.Keys("enter")}, {"Add", k.Add, keystest.Keys("a")},
		{"Builtin", k.Builtin, keystest.Keys("d", "delete")}, {"AllBuiltin", k.AllBuiltin, keystest.Keys("D")},
		{"Close", k.Close, keystest.Keys("esc", "q")}, {"Yes", k.Yes, keystest.Keys("y")},
		{"No", k.No, keystest.Keys("n", "esc")}, {"Cancel", k.Cancel, keystest.Keys("esc")},
		{"Nav.Up", k.Nav.Up, keystest.Keys("up", "ctrl+p")}, {"Nav.PageDown", k.Nav.PageDown, keystest.Keys("pgdown")},
	} {
		keystest.SameKeys(t, c.field, c.got, c.want)
	}

	k = KeyMapFrom(pageWith(t, `mine = [{ action = "set", keys = ["s"] }, { action = "capture_cancel", keys = ["ctrl+g"] }]`))
	keystest.SameKeys(t, "Set of s", k.Set, keystest.Keys("s"))
	keystest.SameKeys(t, "Cancel of ctrl+g", k.Cancel, keystest.Keys("ctrl+g"))
	keystest.SameKeys(t, "Add, not in mine", k.Add, keystest.Keys("a"))
}

// A popup has no keys of its own: it needs a page with its Actions, and says so
// when it is made or gets keys.
func TestNeedsItsActions(t *testing.T) {
	panics := func(f func()) (msg string) {
		defer func() {
			if r := recover(); r != nil {
				msg = r.(string)
			}
		}()
		f()
		return ""
	}
	km := builtin(t)
	s := &store{builtin: km}
	cfg := Config{Builtin: km, Save: s.save, Reset: s.reset}
	cfg.Keys = keystest.Parse(t, `keyedit = [{ action = "set", keys = ["enter"] }, { action = "close", keys = ["esc"] }]`).View("keyedit")
	msg := panics(func() { New(cfg, km) })
	if !strings.Contains(msg, "keyedit") || !strings.Contains(msg, "add, builtin, all_builtin") || !strings.Contains(msg, "yes, no, capture_cancel") || strings.Contains(msg, "set") {
		t.Errorf("New on a page with set and close only: panic %q", msg)
	}
	cfg.Keys = keymap.KeyMapView{}
	if msg := panics(func() { New(cfg, km) }); !strings.Contains(msg, "Keys is not set") {
		t.Errorf("New without Keys: panic %q", msg)
	}
	m, _ := open(t)
	if msg := panics(func() { m.SetKeys(keystest.Parse(t, "").View("keyedit")) }); !strings.Contains(msg, "keyedit") {
		t.Errorf("SetKeys on an empty page: panic %q", msg)
	}
	m = m.SetKeys(pageWith(t, `mine = [{ action = "close", keys = ["x"] }]`))
	if _, r := press(m, letter('x')); r != Closed {
		t.Errorf("x after SetKeys: %v, want Closed", r)
	}
	if _, r := press(m, letter('q')); r == Closed {
		t.Error("q still closes after SetKeys moved close to x")
	}
}

// MayShareKey lists the sets of actions that never act together: esc closes the
// list, answers no and stops taking keys; the shipped keys pass the conflict
// check with the sets, and the check reports them without.
func TestMayShareKey(t *testing.T) {
	spec := keys.Spec
	spec.MayShareKey = MayShareKey
	km, err := keymap.Parse(keys.Defaults, spec)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range km.Problems() {
		if strings.Contains(p, "keyedit") {
			t.Errorf("the shipped keys with MayShareKey: problem %q, want none of keyedit's", p)
		}
	}
	spec.MayShareKey = nil
	km, err = keymap.Parse(keys.Defaults, spec)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(km.Conflicts(), "\n"); !strings.Contains(got, "key esc has two actions in keyedit") {
		t.Errorf("without the sets: conflicts %q, want esc", got)
	}
}

// The question's keys are rows of the page: with y moved to z, z answers yes and
// y does nothing; a hidden row keeps its key but the popup's border does not
// show it.
func TestQuestionKeysFromThePage(t *testing.T) {
	m, s := open(t)
	m = m.SetKeys(pageWith(t, `mine = [{ action = "yes", keys = ["z"], label = ["yes"] }, { action = "close", keys = ["esc"], label = ["close"], hidden = true }]`))
	m, _ = press(m, enter, letter('w'), letter('D')) // a changed key, so that D asks
	if m, _ = press(m, letter('y')); s.resets != 0 {
		t.Error("y answered yes after yes moved to z")
	}
	if press(m, letter('z')); s.resets != 1 {
		t.Errorf("z: %d resets, want 1", s.resets)
	}
	m2, _ := open(t)
	m2 = m2.SetKeys(pageWith(t, `mine = [{ action = "close", keys = ["esc"], label = ["close"], hidden = true }]`))
	if v := m2.View(); slices.Contains(strings.Fields(v), "close") {
		t.Errorf("the hidden close key shows in the border:\n%s", v)
	}
	if _, r := press(m2, esc); r != Closed {
		t.Errorf("esc, hidden: %v, want Closed", r)
	}
}
