package termsafe_test

import (
	"fmt"
	"strings"

	"jdiff/internal/termsafe"
)

// Text is for text to lay out, before any styling: a diff line, a message from
// git or the OS. Tabs go to the next tab stop, so the columns are known; a
// hidden character (a bell, a zero-width space) is drawn as ☠.
func ExampleText() {
	fmt.Printf("%q\n", termsafe.Text("a\tb"))
	fmt.Printf("%q\n", termsafe.Text("bell\a, zero\u200bwidth"))
	// Output:
	// "a   b"
	// "bell☠, zero☠width"
}

// Name is for a name from the file system: every control character shows as
// its control picture, so that a tab does not move the columns, a bell does
// not ring and an escape does not start a sequence.
func ExampleName() {
	fmt.Println(termsafe.Name("a\tb\ac\x1bd\x7f"))
	// Output: a␉b␇c␛d␡
}

// Styled is Name for a line that is already styled: the escape character
// stays, because it starts the line's own colour sequences; every other
// control character is still made safe.
func ExampleStyled() {
	line := "\x1b[31mred\x1b[0m\a"
	fmt.Printf("%q\n", termsafe.Styled(line))
	fmt.Printf("%q\n", termsafe.Name(line)) // Name would break the colours
	// Output:
	// "\x1b[31mred\x1b[0m␇"
	// "␛[31mred␛[0m␇"
}

// Expand is the lower level of Text, for a caller that lays out a line in
// parts: the column goes on from one part to the next, so a tab in the second
// part stops where it would in the whole line. With visible set, spaces are
// drawn as · and tabs start with →.
func ExampleExpand() {
	var b strings.Builder
	col := 0
	termsafe.Expand(&b, "ab", &col, false)
	termsafe.Expand(&b, "\tc", &col, false) // the tab goes from column 2 to 4
	fmt.Printf("%q %d\n", b.String(), col)

	b.Reset()
	col = 0
	termsafe.Expand(&b, "a b\tc", &col, true)
	fmt.Printf("%q\n", b.String())
	// Output:
	// "ab  c" 5
	// "a·b→c"
}

// Hidden says whether a character is drawn as ☠: a control character other than
// the tab, a format character such as a zero-width space, a line or paragraph
// separator. A space that takes room, as the no-break space, is visible.
func ExampleHidden() {
	for _, r := range []rune{'a', '\t', '\a', '\u200b', '\u00a0'} {
		fmt.Printf("%q %v\n", r, termsafe.Hidden(r))
	}
	// Output:
	// 'a' false
	// '\t' false
	// '\a' true
	// '\u200b' true
	// '\u00a0' false
}

// Joiners gives the byte offsets of the joiners that join two emoji into one
// sign, for a caller that keeps offsets into the text. Text leaves them out, so
// that the sign shows as its emoji; a joiner between letters is no emoji joiner,
// it is hidden.
func ExampleJoiners() {
	fmt.Println(termsafe.Joiners("👨\u200d👩"))
	fmt.Println(termsafe.Joiners("a\u200db"))
	// Output:
	// [4]
	// []
}
