package termsafe

import (
	"slices"
	"strings"
	"testing"
)

const family = "👨\u200d👩\u200d👧" // three emoji joined by two joiners

// Hidden: the control characters but the tab, the format characters (direction
// marks, zero-width spaces and joiners), the line and paragraph separators;
// spaces that take room are visible.
func TestHidden(t *testing.T) {
	for r, want := range map[rune]bool{
		'a': false, ' ': false, '\t': false, 0x00: true, 0x1b: true, 0x1f: true, 0x7f: true,
		'\u202e': true, '\u200b': true, '\u200d': true, '\u2028': true, '\u2029': true,
		'\u00a0': false, '\u3000': false, 'é': false, '☠': false,
	} {
		if got := Hidden(r); got != want {
			t.Errorf("Hidden(%U) = %v, want %v", r, got, want)
		}
	}
}

// Joiners finds the joiners between two emoji and no others.
func TestJoiners(t *testing.T) {
	if got := Joiners(family); !slices.Equal(got, []int{4, 11}) {
		t.Errorf("Joiners(family) = %v, want [4 11]", got)
	}
	for _, s := range []string{"", "ab", "a\u200db", "\u200d", "\u200d👨"} {
		if got := Joiners(s); len(got) != 0 {
			t.Errorf("Joiners(%q) = %v, want none", s, got)
		}
	}
	// A joiner after an emoji at the very end counts too: no rune follows, and
	// the replacement character that decoding gives is a symbol. Kept as the code
	// was when it moved here, so that no output changes.
	if got := Joiners("👨\u200d"); !slices.Equal(got, []int{4}) {
		t.Errorf("Joiners at the end of the text = %v, want [4]", got)
	}
}

// Text lays text out: tabs to the next stop, hidden characters as the symbol,
// emoji joiners dropped (the family shows as three emoji), a joiner between
// letters hidden, spaces of width kept.
func TestText(t *testing.T) {
	for in, want := range map[string]string{
		"plain":            "plain",
		"\tx":              "    x",
		"ab\tc":            "ab  c",
		"abcd\te":          "abcd    e",
		"a\x00b\x1b[0m":    "a☠b☠[0m",
		"a\u202eb":         "a☠b",
		"a\u200db":         "a☠b",
		family:             "👨👩👧",
		"a\u00a0b":         "a\u00a0b",
		"a\u3000b":         "a\u3000b",
		"line\r\n":         "line☠☠",
		"":                 "",
		"\u2028\u2029":     "☠☠",
		"tab\there\tagain": "tab here    again",
	} {
		if got := Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}

// Expand continues a line in parts: the column goes on, and with visible set
// spaces are drawn as · and a tab starts with →, a wide space keeps its room.
func TestExpand(t *testing.T) {
	var b strings.Builder
	col := 0
	Expand(&b, "ab", &col, false)
	Expand(&b, "\tc", &col, false)
	if b.String() != "ab  c" || col != 5 {
		t.Errorf("in parts: %q at column %d, want %q at 5", b.String(), col, "ab  c")
	}
	b.Reset()
	col = 0
	Expand(&b, "a b\t\u3000c", &col, true)
	if want := "a·b→" + "· " + "c"; b.String() != want {
		t.Errorf("visible: %q, want %q", b.String(), want)
	}
	if col != 3+1+2+1 {
		t.Errorf("visible: column %d, want 7", col)
	}
	b.Reset()
	col = 0
	Expand(&b, "\t", &col, true)
	if b.String() != "→   " || col != TabWidth {
		t.Errorf("a tab at column 0, visible: %q at column %d, want → and three spaces at %d", b.String(), col, TabWidth)
	}
}

// Name draws every control character as its picture, DEL as ␡; the rest stays.
func TestName(t *testing.T) {
	for in, want := range map[string]string{
		"song.mp3":         "song.mp3",
		"a\tb":             "a␉b",
		"bell\a":           "bell␇",
		"esc\x1b[31m":      "esc␛[31m",
		"del\x7f":          "del␡",
		"nul\x00":          "nul␀",
		"line\nbreak":      "line␊break",
		"ünï\u00a0cödé 日本": "ünï\u00a0cödé 日本",
	} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

// Styled is Name for a line that carries its own colour sequences: the escape
// character stays.
func TestStyled(t *testing.T) {
	in := "\x1b[1mbold\x1b[0m\tcol\x7f"
	if got, want := Styled(in), "\x1b[1mbold\x1b[0m␉col␡"; got != want {
		t.Errorf("Styled(%q) = %q, want %q", in, got, want)
	}
	if got := Name(in); strings.Contains(got, "\x1b") {
		t.Errorf("Name keeps an escape: %q", got)
	}
}
