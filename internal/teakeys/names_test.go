package teakeys

import (
	"strings"
	"testing"
)

// names.toml reads, and shows what the help shows: the names, the f keys by the
// pattern, everything else as written.
func TestNamesFile(t *testing.T) {
	n, err := loadNames(namesText)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"up": "↑", "down": "↓", "left": "←", "right": "→", "enter": "↵", "space": "spc", "pgdown": "pgdn", "delete": "del",
		"backspace": "⌫", "f1": "F1", "f5": "F5", "f12": "F12", "f100": "F100",
		"f": "f", "fx": "fx", "f1x": "f1x", "ff1": "ff1", "F5": "F5", "tab": "tab", "pgup": "pgup", "+": "+", "": "",
	} {
		if got := n.display(key); got != want {
			t.Errorf("display(%q) = %q, want %q", key, got, want)
		}
	}
	if got := n.pairs[[2]string{"down", "up"}]; got != "↑↓" {
		t.Errorf("pair down, up: %q, want ↑↓", got)
	}
	if got := n.pairs[[2]string{"up", "down"}]; got != "↑↓" {
		t.Errorf("pair up, down: %q, want ↑↓", got)
	}
	if got := n.pairs[[2]string{"right", "left"}]; got != "←→" {
		t.Errorf("pair right, left: %q, want ←→", got)
	}
	if len(n.pairs) != 3 {
		t.Errorf("%d pairs, want 3", len(n.pairs))
	}
}

// The first match decides: a name before the patterns, the patterns in the order
// of the file; a pattern has to match the whole key, with or without ^ and $, and
// takes its groups with ${1}.
func TestNamesPatterns(t *testing.T) {
	n, err := loadNames(`
[names]
f1 = "one"

[[patterns]]
match = "f[0-9]"
show = "digit"

[[patterns]]
match = "f[0-9]+"
show = "digits"

[[patterns]]
match = "([a-z]+)_([0-9]+)"
show = "${2}-${1}"

[[patterns]]
match = "^x$"
show = "ex"
`)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"f1":     "one",    // a name before the patterns
		"f2":     "digit",  // the first pattern
		"f12":    "digits", // the first does not match all of it
		"ab_12":  "12-ab",  // groups
		"ab_":    "ab_",    // no match of the whole
		"ab_12x": "ab_12x",
		"x":      "ex", // ^ and $ in the expression do no harm
		"xx":     "xx",
	} {
		if got := n.display(key); got != want {
			t.Errorf("display(%q) = %q, want %q", key, got, want)
		}
	}
}

// A file that does not read says what is wrong.
func TestLoadNamesErrors(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"[names", "toml:"},
		{`[other]` + "\n" + `x = "y"`, "unknown other"},
		{"[[patterns]]\nmatch = \"f\"\nshow = \"x\"\nwhy = \"z\"", "unknown patterns.why"},
		{"[names]\nup = \"\"", "both needed"},
		{"[names]\n\"\" = \"x\"", "both needed"},
		{"[[patterns]]\nmatch = \"f(\"\nshow = \"x\"", "patterns 1: error parsing regexp"},
		{"[[patterns]]\nmatch = \"f\"\nshow = \"\"", "patterns 1: match and show are both needed"},
		{"[[patterns]]\nmatch = \"\"\nshow = \"x\"", "patterns 1: match and show are both needed"},
		{"[[pairs]]\nkeys = [\"a\"]\nshow = \"x\"", "pairs 1: two keys and the text they show are needed"},
		{"[[pairs]]\nkeys = [\"a\", \"b\", \"c\"]\nshow = \"x\"", "pairs 1: two keys"},
		{"[[pairs]]\nkeys = [\"a\", \"b\"]\nshow = \"\"", "pairs 1: two keys"},
		{"[[pairs]]\nkeys = [\"a\", \"\"]\nshow = \"x\"", "pairs 1: two keys"},
		{"[[pairs]]\nkeys = [\"a\", \"b\"]\nshow = \"x\"\n[[pairs]]\nkeys = [\"a\", \"b\"]\nshow = \"y\"", "pairs 2: a, b twice"},
	} {
		if _, err := loadNames(c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.text, err, c.want)
		}
	}
	if _, err := loadNames(""); err != nil {
		t.Errorf("an empty file: %v, want none: a key then shows as written", err)
	}
}

// The file is part of the program: one that does not read stops it at start.
func TestMustLoadNamesPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "names.toml") {
			t.Errorf("recovered %v, want a panic naming names.toml", r)
		}
	}()
	mustLoadNames("[names")
}

// A two-way row shows once as the text of its pair, in that order and with the
// same modifiers on both keys; else each key shows, joined with /.
func TestTwoWayHelpFromTheFile(t *testing.T) {
	for _, c := range []struct {
		keys []string
		want string
	}{
		{[]string{"down", "up"}, "↑↓"},
		{[]string{"right", "left"}, "←→"},
		{[]string{"ctrl+down", "ctrl+up"}, "ctrl+↑↓"},
		{[]string{"ctrl+down", "up"}, "ctrl+↓/↑"}, // not the same modifiers
		{[]string{"up", "down"}, "↑↓"},            // a pair of its own, for a row that goes up first
		{[]string{"left", "right"}, "←/→"},        // not a pair in that order
		{[]string{"j", "k"}, "j/k"},
		{[]string{"pgdown", "pgup"}, "pgdn/pgup"},
		{[]string{"down"}, "↓"},
	} {
		if got := twoWayHelp(c.keys); got != c.want {
			t.Errorf("twoWayHelp(%q) = %q, want %q", c.keys, got, c.want)
		}
	}
}
