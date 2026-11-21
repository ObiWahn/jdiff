// Package termsafe makes text safe to draw in a terminal. Text that comes from
// a file, from git or from the OS can hold characters that a terminal acts on
// (an escape sequence, a bell, a tab that shifts the columns), characters that
// reorder what is shown (the direction marks) and characters that take no room
// (zero-width spaces and joiners), so that the width of a line is not what it
// seems. The functions here replace them by what can be drawn and measured.
//
// Which function to call depends on the text:
//
//	Text    text to lay out, before any styling: tabs go to the next tab stop,
//	        hidden characters become HiddenSymbol, emoji joiners are dropped
//	Name    a name from the file system: every control character becomes its
//	        control picture, so that a tab shows as ␉ and does not move columns
//	Styled  a line already styled: Name, but the escape character stays, which
//	        starts the line's own colour sequences
//
// Hidden says whether a character is hidden; Expand is the lower level of Text,
// for a caller that lays out a line in parts; Joiners gives the emoji joiners.
//
// Make text safe before it is measured or styled. Which call for which task, and
// what not to write by hand, is in .claude/usage/termsafe.md at the root of the
// repository; the examples next to this package run as tests.
package termsafe

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// TabWidth is the distance between tab stops.
const TabWidth = 4

// HiddenSymbol stands for characters that are not visible: control and format
// characters, among them those that change the direction of text and could
// reorder what is shown, zero-width spaces and joiners, and the line and
// paragraph separators. Spaces that take room, as the no-break space, are
// visible: they are drawn as they are.
const HiddenSymbol = "☠"

// Unicode control pictures: U+2400 + c for the C0 controls, U+2421 for DEL.
const (
	controlPictureBase = 0x2400
	controlPictureDEL  = 0x2421
)

// zwj is the zero-width joiner, which joins emoji into one sign, as the man,
// woman and girl of a family.
const zwj = '\u200d'

// Hidden reports whether r is drawn as HiddenSymbol: a control character other
// than the tab, a format character, a line or paragraph separator.
func Hidden(r rune) bool {
	if r < utf8.RuneSelf { // ASCII: only control characters
		return r != '\t' && (r < 0x20 || r == 0x7f)
	}
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

// Joiners returns the byte offsets of the joiners in s that join two emoji into
// one sign. They are not drawn, so that the sign shows as its emoji: terminals
// that cannot join emoji draw it so, wider than one sign, and the panes would
// not line up. A joiner elsewhere, as between letters or at the very end of s,
// where it joins nothing, is invisible, a hidden character.
func Joiners(s string) []int {
	var out []int
	for i, r := range s {
		if r != zwj || i == 0 {
			continue
		}
		prev, _ := utf8.DecodeLastRuneInString(s[:i])
		next, n := utf8.DecodeRuneInString(s[i+utf8.RuneLen(zwj):])
		// Emoji are symbols; the one before may end in the selector of its
		// emoji form or a skin tone. At the end of s no rune follows (n is 0).
		if (unicode.Is(unicode.So, prev) || prev == '️' || prev >= 0x1f3fb && prev <= 0x1f3ff) &&
			n > 0 && unicode.Is(unicode.So, next) {
			out = append(out, i)
		}
	}
	return out
}

// withoutJoiners returns s without its emoji joiners (see Joiners).
func withoutJoiners(s string) string {
	at := Joiners(s)
	if len(at) == 0 {
		return s
	}
	n := utf8.RuneLen(zwj)
	var b strings.Builder
	from := 0
	for _, i := range at {
		b.WriteString(s[from:i])
		from = i + n
	}
	b.WriteString(s[from:])
	return b.String()
}

// Expand writes text, which starts at column *col, to b as drawn: tabs expanded
// to the next tab stop and hidden characters as HiddenSymbol; with visible set,
// spaces are drawn as · and tabs start with →. *col advances. Text calls it for
// a whole line; a caller that draws a line in parts calls it for each, passing
// the column on.
func Expand(b *strings.Builder, text string, col *int, visible bool) {
	for _, r := range text {
		switch {
		case r == '\t':
			n := TabWidth - *col%TabWidth
			if visible {
				b.WriteString("→" + strings.Repeat(" ", n-1))
			} else {
				b.WriteString(strings.Repeat(" ", n))
			}
			*col += n
		case r == ' ' && visible:
			b.WriteRune('·')
			*col++
		case unicode.IsSpace(r) && !Hidden(r) && visible:
			// A space of another width, as the ideographic space: · in its room.
			w := max(ansi.StringWidth(string(r)), 1)
			b.WriteString("·" + strings.Repeat(" ", w-1))
			*col += w
		case Hidden(r):
			b.WriteString(HiddenSymbol)
			*col++
		default:
			b.WriteRune(r)
			*col += ansi.StringWidth(string(r))
		}
	}
}

// Text returns s as drawn, so that its width is known: tabs expanded to the
// next tab stop, hidden characters as HiddenSymbol, the joiners of emoji left
// out. For text from files, git or marks, before it is styled.
func Text(s string) string {
	var b strings.Builder
	col := 0
	Expand(&b, withoutJoiners(s), &col, false)
	return b.String()
}

// Name returns s with every control character as its control picture (␉ ␇ ␛,
// DEL as ␡). For a name from the file system: raw, a tab shifts the columns, a
// bell rings and an escape starts a sequence.
func Name(s string) string { return pictures(s, false) }

// Styled is Name for an already styled line: it keeps the escape character,
// which starts the line's own colour sequences.
func Styled(s string) string { return pictures(s, true) }

func pictures(s string, keepEscape bool) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 0x1b && keepEscape:
			return r
		case r < 0x20:
			return controlPictureBase + r
		case r == 0x7f:
			return controlPictureDEL
		}
		return r
	}, s)
}
