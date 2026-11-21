package popup

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/keymap"

	"jdiff/internal/geom"
)

// newBox is a box titled title with the actions top and bottom on page of km.
func newBox(title string, km *keymap.Keymap, page string, top, bottom []string) Box {
	return NewBox(Config{
		Title: title, Keys: km.View(page),
		TopActions: top, BottomActions: bottom, Styles: DefaultStyles(),
	})
}

func bind(k, desc string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, desc)) }

// The name sits at the left of the top border, the top keys at its right,
// at least a line between them; the bottom keys at the right of the bottom
// border; the box is as wide as the widest of them.
func TestRender(t *testing.T) {
	f := Frame{Title: "Tags", Top: []key.Binding{bind("enter", "toggle"), bind("q", "close")}, Bottom: []key.Binding{bind("/", "search")}}
	got := ansi.Strip(f.View("▶ like\n  skip", geom.Size{W: 80}))
	want := strings.Join([]string{
		"╭─ Tags ─ enter toggle · q close ─╮",
		"│ ▶ like                          │",
		"│   skip                          │",
		"╰────────────────────── / search ─╯",
	}, "\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A key without words, as where the popup stands, has no space after it in
// the border.
func TestRenderKeyWithoutWords(t *testing.T) {
	f := Frame{Title: "Keys", Top: []key.Binding{bind("3/10", "")}}
	got := ansi.Strip(f.View("abc", geom.Size{W: 80}))
	want := "╭─ Keys ─ 3/10 ─╮\n│ abc           │\n╰───────────────╯"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got := Hints([]key.Binding{bind("3/10", ""), bind("q", "close")}); got != "3/10 · q close" {
		t.Errorf("hints %q", got)
	}
}

// Note stands before the top keys, as a key without words does, and widens
// the box as they do.
func TestNote(t *testing.T) {
	q := []key.Binding{bind("q", "close")}
	for _, c := range []struct {
		name string
		f    Frame
		want string
	}{
		{"before the keys", Frame{Title: "Keys", Note: "3/10", Top: q}, "╭─ Keys ─ 3/10 · q close ─╮"},
		{"without keys", Frame{Title: "Keys", Note: "3/10"}, "╭─ Keys ─ 3/10 ─╮"},
		{"without a note", Frame{Title: "Keys", Top: q}, "╭─ Keys ─ q close ─╮"},
	} {
		got := strings.Split(ansi.Strip(c.f.View("abc", geom.Size{W: 80})), "\n")[0]
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// The box is as wide as the note needs, sized without drawing it.
	f := Frame{Title: "Keys", Note: "3/10", Top: q}
	if l := f.Layout(geom.Size{W: 3, H: 1}, geom.Size{}); l.Outer.W != ansi.StringWidth("╭─ Keys ─ 3/10 · q close ─╮") {
		t.Errorf("Layout width %d, want the top border's", l.Outer.W)
	}
}

// Without keys or a title the borders are plain lines; a disabled binding is
// left out.
func TestRenderPlain(t *testing.T) {
	off := bind("x", "gone")
	off.SetEnabled(false)
	got := ansi.Strip(Frame{Top: []key.Binding{off}}.View("abc", geom.Size{W: 80}))
	want := "╭─────╮\n│ abc │\n╰─────╯"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A box wider than its top border puts the free line between the name and
// the keys; without a name the keys still stand at the right, without keys
// the name at the left.
func TestRenderKeysRight(t *testing.T) {
	q := []key.Binding{bind("q", "close")}
	for _, c := range []struct {
		f    Frame
		want string
	}{
		{Frame{Title: "Tags", Top: q}, "╭─ Tags ────── q close ─╮"},
		{Frame{Top: q}, "╭───────────── q close ─╮"},
		{Frame{Title: "Tags"}, "╭─ Tags ────────────────╮"},
	} {
		if got := strings.Split(ansi.Strip(c.f.View("a line of the content", geom.Size{W: 80})), "\n")[0]; got != c.want {
			t.Errorf("%+v: got %q, want %q", c.f, got, c.want)
		}
	}
}

// Too narrow: the top keys are cut before the name, the bottom keys and the
// lines are cut with …; every row has the same width.
func TestRenderCuts(t *testing.T) {
	f := Frame{Title: "Columns", Top: []key.Binding{bind("enter", "show"), bind("t", "truncate")}, Bottom: []key.Binding{bind("backspace", "erase a digit")}}
	rows := strings.Split(ansi.Strip(f.View("a very long line of content", geom.Size{W: 24})), "\n")
	for _, r := range rows {
		if w := ansi.StringWidth(r); w != 24 {
			t.Errorf("row %q is %d wide, want 24", r, w)
		}
	}
	if !strings.HasPrefix(rows[0], "╭─ Columns ─ ") || !strings.Contains(rows[0], "…") {
		t.Errorf("top %q: want the name whole, the keys cut", rows[0])
	}
	if !strings.Contains(rows[1], "…") || !strings.Contains(rows[2], "…") {
		t.Errorf("line %q or bottom %q not cut", rows[1], rows[2])
	}
}

// A message takes the place of the bottom keys, and widens the box up to the
// width given; a long one is cut with … and leaves the top border alone.
func TestRenderMsg(t *testing.T) {
	f := Frame{Title: "Keys", Top: []key.Binding{bind("q", "close")}, Bottom: []key.Binding{bind("/", "search")}, Msg: "ctrl+s is already save"}
	got := ansi.Strip(f.View("abc", geom.Size{W: 80}))
	want := strings.Join([]string{
		"╭─ Keys ───────── q close ─╮",
		"│ abc                      │",
		"╰─ ctrl+s is already save ─╯",
	}, "\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}

	rows := strings.Split(ansi.Strip(f.View("abc", geom.Size{W: 20})), "\n")
	for _, r := range rows {
		if w := ansi.StringWidth(r); w != 20 {
			t.Errorf("row %q is %d wide, want 20", r, w)
		}
	}
	if rows[0] != "╭─ Keys ─ q close ─╮" || !strings.Contains(rows[2], "…") || strings.Contains(rows[2], "search") {
		t.Errorf("top %q, bottom %q: want the top whole, the message cut", rows[0], rows[2])
	}

	f.Bottom = nil
	if got := strings.Split(ansi.Strip(f.View("abc", geom.Size{W: 80})), "\n")[2]; got != "╰─ ctrl+s is already save ─╯" {
		t.Errorf("without bottom keys: %q", got)
	}
}

// Only the border and the border texts are coloured; the content keeps its
// own colours.
func TestStyles(t *testing.T) {
	s := DefaultStyles()
	f := Frame{Title: "T", Top: []key.Binding{bind("q", "close")}, Styles: s}
	got := f.View("plain", geom.Size{W: 80})
	for _, want := range []string{s.Title.Render("T"), s.Hint.Render("q close"), s.Border.Render("│") + " plain"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%q", want, got)
		}
	}
	if s.Border.GetForeground() != lipgloss.Blue || s.Title.GetForeground() != lipgloss.Yellow {
		t.Errorf("default styles %v, %v: want a blue border, a yellow name", s.Border.GetForeground(), s.Title.GetForeground())
	}
	if s.Msg.GetForeground() != lipgloss.Red || !s.Msg.GetBold() {
		t.Errorf("default message style %v, bold %v: want bold red", s.Msg.GetForeground(), s.Msg.GetBold())
	}

	f.Bottom, f.Msg = []key.Binding{bind("/", "search")}, "saved"
	got = f.View("plain", geom.Size{W: 80})
	if !strings.Contains(got, s.Msg.Render("saved")) || strings.Contains(got, "search") {
		t.Errorf("want the message in its style, no bottom keys, in\n%q", got)
	}
}

// Render draws exactly width × height: wider and higher than the body pads
// the lines and adds empty rows, narrower and lower cuts them; a height of 0
// leaves the borders alone; wide characters are cut at the edge, a message
// and border texts wider than the box with ….
func TestRenderBox(t *testing.T) {
	f := Frame{Title: "Tags", Top: []key.Binding{bind("q", "close")}, Bottom: []key.Binding{bind("/", "search")}}
	for _, c := range []struct {
		name          string
		f             Frame
		body          string
		width, height int
		rows          int    // rows of the result
		line          string // the first row inside, "" for none
	}{
		{"larger", f, "abc\ndef", 30, 6, 6, "│ abc" + strings.Repeat(" ", 23) + " │"},
		{"smaller", f, "a line that is far too long\n2\n3\n4", 16, 4, 4, "│ a line that… │"},
		{"height 0: the borders", f, "abc\ndef\nghi", 30, 0, 2, ""},
		{"wide characters", f, "日本語日本語", 11, 3, 3, "│ 日本語… │"},
		{"wide characters, odd", f, "日本語日本語", 12, 3, 3, "│ 日本語…  │"},
		{"message", Frame{Title: "T", Msg: "a message much wider than the box"}, "x", 20, 3, 3, "│ x" + strings.Repeat(" ", 15) + " │"},
		{"below the borders' texts", Frame{Title: "a long title", Top: []key.Binding{bind("enter", "set")}}, "x", 8, 3, 3, "│ x    │"},
		{"no rows", f, "abc", 20, 1, 2, ""},
		{"no width", f, "abc", 0, 3, 3, "│  │"},
	} {
		got := ansi.Strip(c.f.Render(c.body, Layout{Outer: geom.Size{W: c.width, H: c.height}}))
		rows := strings.Split(got, "\n")
		w := max(c.width, frameW)
		for _, r := range rows {
			if ansi.StringWidth(r) != w {
				t.Errorf("%s: row %q is %d wide, want %d\n%s", c.name, r, ansi.StringWidth(r), w, got)
			}
		}
		if len(rows) != c.rows {
			t.Errorf("%s: %d rows, want %d\n%s", c.name, len(rows), c.rows, got)
		}
		if c.line != "" && (len(rows) < 2 || rows[1] != c.line) {
			t.Errorf("%s: first row inside %q, want %q\n%s", c.name, rows[min(1, len(rows)-1)], c.line, got)
		}
	}
	// Empty rows after the body, up to the height; the bottom border last.
	rows := strings.Split(ansi.Strip(f.Render("abc", Layout{Outer: geom.Size{W: 20, H: 5}})), "\n")
	if rows[2] != "│"+strings.Repeat(" ", 18)+"│" || !strings.HasPrefix(rows[4], "╰") {
		t.Errorf("padding row %q, last %q", rows[2], rows[4])
	}
	// The message is cut, not the box widened.
	msg := ansi.Strip(Frame{Msg: "a message much wider than the box"}.Render("x", Layout{Outer: geom.Size{W: 20, H: 3}}))
	if last := strings.Split(msg, "\n")[2]; !strings.Contains(last, "…") || ansi.StringWidth(last) != 20 {
		t.Errorf("message row %q", last)
	}
}

// View is Render in the box Fit gives, in one call.
func TestView(t *testing.T) {
	f := Frame{Title: "Tags", Top: []key.Binding{bind("q", "close")}, BlankTop: 1, BlankBottom: 1}
	for _, room := range []geom.Size{{}, {W: 80, H: 24}, {W: 12, H: 24}, {W: 80, H: 4}, {W: 1, H: 1}} {
		body := "abc\nabcdef\nx"
		if got, want := f.View(body, room), f.Render(body, f.Fit(body, room)); got != want {
			t.Errorf("room %v: View\n%s\nwant\n%s", room, got, want)
		}
	}
	if got := f.View("abc", geom.Size{W: 80}); !strings.HasPrefix(ansi.Strip(got), "╭─ Tags ─ q close ─╮\n│") || strings.Count(got, "\n") != 4 {
		t.Errorf("View:\n%s", ansi.Strip(got))
	}
}

// boxFile has a page p of the tables list and popup: select is in both
// (list decides), quit only in popup; move goes two ways, scope has a label
// by state.
const boxFile = `
list = [
    { action = "move", keys = ["down", "up"], label = ["move"] },
    { action = "move", keys = ["j", "k"], label = ["move"] },
    { action = "select", keys = ["space"], label = ["select"] },
    { action = "scope", keys = ["s"], label = ["all", "file"] },
]
popup = [
    { action = "select", keys = ["x"], label = ["pick"] },
    { action = "quit", keys = ["q"], label = ["quit"] },
]
`

func boxKeys(t *testing.T) *keymap.Keymap {
	t.Helper()
	km, err := keymap.Parse(boxFile, keymap.Spec{
		Tables: []string{"list", "popup"},
		Pages:  map[string][]string{"p": {"list", "popup"}},
		TwoWay: []string{"move"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return km
}

// A box shows the keys of its actions on its page as teakeys shows them, a
// two-way action once, in the border named; an action the page lacks is an error
// (TestBoxConfigAndSetters).
func TestBox(t *testing.T) {
	km := boxKeys(t)
	b := newBox("T", km, "p", []string{"select", "scope", "quit"}, []string{"move"})
	got := ansi.Strip(b.View("abc", geom.Size{W: 80}))
	want := strings.Join([]string{
		"╭─ T ─ spc select · s all · q quit ─╮",
		"│ abc" + strings.Repeat(" ", 30) + " │",
		"╰" + strings.Repeat("─", 25) + " ↑↓ move ─╯",
	}, "\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if b.Styles.Title.GetForeground() != DefaultStyles().Title.GetForeground() {
		t.Errorf("title colour %v, want DefaultStyles'", b.Styles.Title.GetForeground())
	}

	// A page not in Spec.Pages is its own table.
	own := newBox("T", km, "popup", []string{"select"}, nil)
	if top := strings.Split(ansi.Strip(own.Render("abc", Layout{Outer: geom.Size{W: 30, H: 3}})), "\n")[0]; !strings.Contains(top, "x pick") {
		t.Errorf("own table: %q", top)
	}
}

// Applies leaves a hint out of the border while it says no, and brings it back
// when it says yes, on the box held: nothing is built again. Layout and Render
// count only the shown hints, so the box is narrower without it. The key still
// works on its page: the box hides a hint, not a key.
func TestBoxAppliesHidesTheHint(t *testing.T) {
	km := boxKeys(t)
	has := false
	b := newBox("T", km, "p", []string{"select", "scope", "quit"}, []string{"move"}).
		SetState("scope", ActionState{Applies: func() bool { return has }})
	view := func() string { return ansi.Strip(b.View("abc", geom.Size{W: 80})) }
	without, with := "╭─ T ─ spc select · q quit ─╮", "╭─ T ─ spc select · s all · q quit ─╮"
	if got := strings.Split(view(), "\n")[0]; got != without {
		t.Errorf("no history: top %q, want %q", got, without)
	}
	narrow := b.Layout(geom.Size{W: 3, H: 1}, geom.Size{}).Outer.W
	has = true
	if got := strings.Split(view(), "\n")[0]; got != with {
		t.Errorf("history: top %q, want %q", got, with)
	}
	if wide := b.Layout(geom.Size{W: 3, H: 1}, geom.Size{}).Outer.W; wide <= narrow {
		t.Errorf("the box is %d wide with the hint and %d without: it must count only the shown", wide, narrow)
	}
	has = false
	if got := km.View("p").Key("s"); got.Action != "scope" {
		t.Errorf("the key of a hidden hint: %+v, want scope", got)
	}
}

// Only the actions named in States change: the others keep the word their row
// gives (its first label), and Label and Applies work apart.
func TestBoxStatesTouchOnlyTheirAction(t *testing.T) {
	km := boxKeys(t)
	plain := newBox("T", km, "p", []string{"select", "scope", "quit"}, []string{"move"})
	b := plain.SetState("scope", ActionState{Label: func() int { return 1 }})
	top := func(b Box) string { return strings.Split(ansi.Strip(b.View("abc", geom.Size{W: 80})), "\n")[0] }
	if got := top(b); got != "╭─ T ─ spc select · s file · q quit ─╮" {
		t.Errorf("scope in state 1: %q", got)
	}
	both := b.SetState("select", ActionState{Applies: func() bool { return false }})
	if got := top(both); got != "╭─ T ─ s file · q quit ─╮" {
		t.Errorf("select hidden, scope in state 1: %q", got)
	}
	if got := top(plain); got != "╭─ T ─ spc select · s all · q quit ─╮" {
		t.Errorf("SetState changed the box it was called on: %q", got)
	}
	if got := top(b.SetState("scope", ActionState{})); got != top(plain) {
		t.Errorf("the zero ActionState is the row as it is: %q", got)
	}
}

// NewBox takes everything from the Config, copying its slices; each Set
// returns an updated copy and leaves the box it was called on alone; a box
// without actions, or without the keys of its actions, is a mistake.
func TestBoxConfigAndSetters(t *testing.T) {
	km := boxKeys(t)
	top := []string{"select"}
	base := NewBox(Config{
		Title: "T", Keys: km.View("p"),
		TopActions: top, BottomActions: []string{"move"}, BlankTop: 1, BlankBottom: 2, TwoWay: []string{"move"},
		FirstKey: true, BottomMsgRoom: 9, States: map[string]ActionState{"select": {Label: func() int { return 1 }}},
	})
	top[0] = "quit"
	if base.TopActions[0] != "select" {
		t.Errorf("NewBox keeps the caller's slice: %v", base.TopActions)
	}
	if base.Title != "T" || base.BlankTop != 1 || base.BlankBottom != 2 || base.BottomMsgRoom != 9 || !base.FirstKey ||
		base.States["select"].Label == nil || base.BottomActions[0] != "move" || base.TwoWay[0] != "move" {
		t.Errorf("config not taken: %+v", base)
	}
	b := base.SetTitle("Title").SetNote("3/10").SetStyles(Styles{}).SetState("select", ActionState{})
	if b.Title != "Title" || b.Note != "3/10" || b.States["select"].Label != nil {
		t.Errorf("setters did not set: %+v", b)
	}
	if base.Title != "T" || base.Note != "" || base.States["select"].Label == nil {
		t.Errorf("a setter changed the box it was called on: %+v", base)
	}

	// A box needs keys for the actions it names, and names at least one: a frame
	// without keys is a Frame.
	panics := func(f func()) (msg string) {
		defer func() {
			if r := recover(); r != nil {
				msg = r.(string)
			}
		}()
		f()
		return ""
	}
	if msg := panics(func() { NewBox(Config{Title: "keys", Styles: DefaultStyles()}) }); !strings.Contains(msg, "names no action") {
		t.Errorf("a box without actions: panic %q", msg)
	}
	if msg := panics(func() { NewBox(Config{Title: "T", TopActions: []string{"select"}}) }); !strings.Contains(msg, "Keys is not set") || !strings.Contains(msg, "select") {
		t.Errorf("a box without a page: panic %q", msg)
	}
	if msg := panics(func() {
		NewBox(Config{Title: "T", Keys: km.View("p"), TopActions: []string{"select"}, States: map[string]ActionState{"quit": {}}})
	}); !strings.Contains(msg, "States names quit") {
		t.Errorf("States naming an action the box does not show: panic %q", msg)
	}
	if msg := panics(func() { base.SetState("quit", ActionState{}) }); !strings.Contains(msg, "SetState names quit") {
		t.Errorf("SetState naming an action the box does not show: panic %q", msg)
	}
	if msg := panics(func() { NewBox(Config{Title: "T", Keys: km.View("p"), TopActions: []string{"select", "nope"}}) }); !strings.Contains(msg, "page p") || !strings.Contains(msg, "nope") || strings.Contains(msg, "select") {
		t.Errorf("a box naming an action the page lacks: panic %q", msg)
	}
	if msg := panics(func() { base.SetKeys(keymap.KeyMapView{}) }); !strings.Contains(msg, "Keys is not set") {
		t.Errorf("SetKeys without a page: panic %q", msg)
	}
	f := Frame{Title: "keys", Note: "1/2", Styles: DefaultStyles()}
	if got := f.View("abc", geom.Size{W: 80}); !strings.Contains(ansi.Strip(got), "1/2") {
		t.Errorf("a frame without keys shows its note: %s", ansi.Strip(got))
	}
}

// A hidden row keeps its keys but the box's border does not show it.
func TestBoxHiddenAction(t *testing.T) {
	km, err := keymap.Parse(`p = [
    { action = "select", keys = ["space"], display = "space", label = ["select"] },
    { action = "close", keys = ["esc"], display = "esc", label = ["close"], hidden = true },
]`, keymap.Spec{Tables: []string{"p"}})
	if err != nil {
		t.Fatal(err)
	}
	b := NewBox(Config{Title: "T", Keys: km.View("p"), TopActions: []string{"select", "close"}, Styles: DefaultStyles()})
	if got := ansi.Strip(b.View("abc", geom.Size{W: 80})); !strings.Contains(got, "space select") || strings.Contains(got, "close") {
		t.Errorf("hidden close shows: %q", got)
	}
}

// State labels an action by its state; Note comes before the keys; SetMsg
// takes the place of the bottom keys until ClearMsg; SetKeys shows a changed
// key.
func TestBoxStateMsgKeys(t *testing.T) {
	km := boxKeys(t)
	b := newBox("T", km, "p", []string{"scope"}, []string{"move"}).SetNote("3/10").SetState("scope", ActionState{Label: func() int { return 1 }})
	top := func(b Box) string {
		return strings.Split(ansi.Strip(b.Render("abc", Layout{Outer: geom.Size{W: 40, H: 3}})), "\n")[0]
	}
	bottom := func(b Box) string {
		return strings.Split(ansi.Strip(b.Render("abc", Layout{Outer: geom.Size{W: 40, H: 3}})), "\n")[2]
	}
	if got := top(b); !strings.Contains(got, " 3/10 · s file ") {
		t.Errorf("top %q: want the note, then scope labelled file", got)
	}
	m := b.SetMsg("saved")
	if got := bottom(m); !strings.Contains(got, " saved ") || strings.Contains(got, "move") {
		t.Errorf("message: %q", got)
	}
	if got := bottom(m.ClearMsg()); !strings.Contains(got, "↑↓ move") {
		t.Errorf("cleared: %q", got)
	}
	if got := bottom(b); !strings.Contains(got, "↑↓ move") {
		t.Errorf("SetMsg changed the box it was called on: %q", got)
	}
	user, problems := km.WithUser("list = [{ action = \"scope\", keys = [\"enter\"] }]")
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if got := top(b.SetKeys(user.View("p"))); !strings.Contains(got, "↵ file") {
		t.Errorf("after SetKeys: %q, want scope on ↵", got)
	}
}

// TwoWay draws an action two-way on the box that the keymap's Spec.TwoWay
// does not name (it names actions in all tables, and one of them may take
// other keys elsewhere): once, as teakeys shows it, with a user's keys too.
func TestBoxTwoWay(t *testing.T) {
	km, err := keymap.Parse(boxFile, keymap.Spec{Tables: []string{"list", "popup"}})
	if err != nil {
		t.Fatal(err)
	}
	bottom := func(b Box) string {
		return strings.Split(ansi.Strip(b.Render("abc", Layout{Outer: geom.Size{W: 40, H: 3}})), "\n")[2]
	}
	b := newBox("T", km, "list", nil, []string{"move"})
	if got := bottom(b); !strings.Contains(got, " ↓/↑ move ") {
		t.Errorf("not two-way: %q, want the keys of each row", got)
	}
	b.TwoWay = []string{"move"}
	if got := bottom(b); !strings.Contains(got, " ↑↓ move ") {
		t.Errorf("TwoWay: %q, want ↑↓ move", got)
	}
	user, problems := km.WithUser("list = [{ action = \"move\", keys = [\"n\", \"p\"] }]")
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if got := bottom(b.SetKeys(user.View("list"))); !strings.Contains(got, " n/p move ") {
		t.Errorf("a user's keys: %q, want n/p move", got)
	}
}

// FirstKey shows an action by its row's display or its first key, as
// teakeys spells it; a two-way action stays one pair; a user's keys
// show their own first key.
func TestBoxFirstKey(t *testing.T) {
	km, err := keymap.Parse(`
p = [
    { action = "open", keys = ["enter", "o"], label = ["open"] },
    { action = "close", keys = ["esc", "q"], display = "esc/q", label = ["close"] },
    { action = "move", keys = ["down", "up"], label = ["move"] },
    { action = "move", keys = ["j", "k"], label = ["move"] },
]
`, keymap.Spec{Tables: []string{"p"}, TwoWay: []string{"move"}})
	if err != nil {
		t.Fatal(err)
	}
	top := func(b Box) string {
		return strings.Split(ansi.Strip(b.Render("abc", Layout{Outer: geom.Size{W: 50, H: 3}})), "\n")[0]
	}
	b := newBox("T", km, "p", []string{"open", "close", "move"}, nil)
	if got := top(b); !strings.Contains(got, " ↵/o open · esc/q close · ↑↓ move ") {
		t.Errorf("all keys: %q", got)
	}
	b.FirstKey = true
	if got := top(b); !strings.Contains(got, " ↵ open · esc/q close · ↑↓ move ") {
		t.Errorf("FirstKey: %q, want ↵ open, the display of close, ↑↓ move", got)
	}
	user, problems := km.WithUser(`p = [{ action = "open", keys = ["x", "enter"] }]`)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if got := top(b.SetKeys(user.View("p"))); !strings.Contains(got, " x open ") {
		t.Errorf("a user's keys: %q, want x open", got)
	}
}

// A hidden row stays out of the border with FirstKey too, with or without a
// display: its keys work, no hint shows them.
func TestBoxFirstKeyHidden(t *testing.T) {
	km, err := keymap.Parse(`p = [
    { action = "open", keys = ["enter", "o"], label = ["open"] },
    { action = "close", keys = ["esc", "q"], label = ["close"], hidden = true },
    { action = "back", keys = ["left", "h"], display = "←", label = ["back"], hidden = true },
]`, keymap.Spec{Tables: []string{"p"}})
	if err != nil {
		t.Fatal(err)
	}
	b := newBox("T", km, "p", []string{"open", "close", "back"}, nil)
	for _, first := range []bool{false, true} {
		b.FirstKey = first
		top := strings.Split(ansi.Strip(b.Render("abc", Layout{Outer: geom.Size{W: 40, H: 3}})), "\n")[0]
		for _, hidden := range []string{"esc", "close", "←", "back"} {
			if strings.Contains(top, hidden) {
				t.Errorf("FirstKey %v: %q shows the hidden row %q", first, top, hidden)
			}
		}
		if !strings.Contains(top, " open ") {
			t.Errorf("FirstKey %v: %q lacks open", first, top)
		}
	}
}

// InnerWidth and InnerHeight are the area the content is painted in: the box
// less its borders and the space beside each, less the blank rows; outerSize
// the box around content of a size, at least as wide as its border texts
// need.
func TestSizes(t *testing.T) {
	f := Frame{Title: "Tags", Top: []key.Binding{bind("q", "close")}} // ╭─ Tags ─ q close ─╮: 20 wide
	inner := func(box geom.Size) geom.Size { return geom.Size{W: f.InnerWidth(box.W), H: f.InnerHeight(box.H)} }
	if s := inner(geom.Size{W: 30, H: 10}); s != (geom.Size{W: 26, H: 8}) {
		t.Errorf("inner(30, 10) = %d, %d; want 26, 8", s.W, s.H)
	}
	if s := inner(geom.Size{W: 3, H: 1}); s != (geom.Size{W: 0, H: 0}) {
		t.Errorf("inner(3, 1) = %d, %d; want 0, 0", s.W, s.H)
	}
	if s := f.outerSize(geom.Size{W: 26, H: 8}); s != (geom.Size{W: 30, H: 10}) {
		t.Errorf("outerSize(26, 8) = %d, %d; want 30, 10", s.W, s.H)
	}
	if s := f.outerSize(geom.Size{W: 2, H: 1}); s != (geom.Size{W: 20, H: 3}) { // the border texts are wider than the content
		t.Errorf("outerSize(2, 1) = %d, %d; want 20, 3", s.W, s.H)
	}
	f.BlankTop, f.BlankBottom = 1, 2
	if s := inner(geom.Size{W: 30, H: 10}); s != (geom.Size{W: 26, H: 5}) {
		t.Errorf("blank rows: inner(30, 10) = %d, %d; want 26, 5", s.W, s.H)
	}
	if s := f.outerSize(geom.Size{W: 26, H: 5}); s != (geom.Size{W: 30, H: 10}) {
		t.Errorf("blank rows: outerSize(26, 5) = %d, %d; want 30, 10", s.W, s.H)
	}
	// Too low for the blank rows and a row of content: the blank rows give
	// way, all of them at once, so that the content keeps its rows.
	for _, c := range []struct{ height, want int }{{6, 1}, {5, 3}, {4, 2}, {3, 1}, {2, 0}} {
		if h := f.InnerHeight(c.height); h != c.want {
			t.Errorf("blank rows: InnerHeight(%d) = %d, want %d", c.height, h, c.want)
		}
	}
	if w := f.InnerWidth(30); w != 26 {
		t.Errorf("InnerWidth(30) = %d, want 26", w)
	}
	if w := f.InnerWidth(3); w != 0 {
		t.Errorf("InnerWidth(3) = %d, want 0", w)
	}
	// The room of the border texts: the box less its corners and the least
	// line beside them; the texts of a box outerSize gives fit in it.
	if r := f.borderRoom(30); r != 26 {
		t.Errorf("borderRoom(30) = %d, want 26", r)
	}
	if r := f.borderRoom(3); r != 0 {
		t.Errorf("borderRoom(3) = %d, want 0", r)
	}
	if w := f.outerSize(geom.Size{W: 2, H: 1}).W; f.borderRoom(w) != topWidth(f.Title, f.topHints()) {
		t.Errorf("outerSize's width %d: borderRoom %d, the top texts need %d", w, f.borderRoom(w), topWidth(f.Title, f.topHints()))
	}
	b := newBox("T", boxKeys(t), "p", []string{"select", "quit"}, nil) // ╭─ T ─ spc select · q quit ─╮: 29 wide
	if w := b.Layout(geom.Size{W: 2, H: 1}, geom.Size{}).Outer.W; w != 29 {
		t.Errorf("a box's keys: Layout width %d, want 29", w)
	}
}

// Layout gives the box for content of a size, at most the room, and the area
// the content gets in it; a side that does not fit is the most possible and
// named; border texts wider than the room are cut, no cut of the content.
func TestLayout(t *testing.T) {
	f := Frame{Title: "Tags", Top: []key.Binding{bind("q", "close")}, BlankTop: 1}
	for _, c := range []struct {
		name             string
		w, h, maxW, maxH int
		inner, outer     geom.Size
		cutW, cutH       bool
	}{
		{"fits", 26, 7, 80, 24, geom.Size{W: 26, H: 7}, geom.Size{W: 30, H: 10}, false, false},
		{"exactly", 26, 7, 30, 10, geom.Size{W: 26, H: 7}, geom.Size{W: 30, H: 10}, false, false},
		{"too narrow", 30, 7, 30, 10, geom.Size{W: 26, H: 7}, geom.Size{W: 30, H: 10}, true, false},
		{"too low but for the blank row, which gives way", 26, 8, 30, 10, geom.Size{W: 26, H: 8}, geom.Size{W: 30, H: 10}, false, false},
		{"too low", 26, 9, 30, 10, geom.Size{W: 26, H: 8}, geom.Size{W: 30, H: 10}, false, true},
		{"both", 40, 20, 30, 10, geom.Size{W: 26, H: 8}, geom.Size{W: 30, H: 10}, true, true},
		{"the border texts wider than the content", 2, 1, 80, 24, geom.Size{W: 16, H: 1}, geom.Size{W: 20, H: 4}, false, false},
		{"border texts wider than the room", 2, 1, 10, 10, geom.Size{W: 6, H: 1}, geom.Size{W: 10, H: 4}, false, false},
		{"no limit on the height (0)", 26, 50, 30, 0, geom.Size{W: 26, H: 50}, geom.Size{W: 30, H: 53}, false, false},
		{"no limit on the width (0)", 70, 7, 0, 10, geom.Size{W: 70, H: 7}, geom.Size{W: 74, H: 10}, false, false},
		{"no limit at all", 70, 50, 0, 0, geom.Size{W: 70, H: 50}, geom.Size{W: 74, H: 53}, false, false},
	} {
		l := f.Layout(geom.Size{W: c.w, H: c.h}, geom.Size{W: c.maxW, H: c.maxH})
		if l.Inner != c.inner || l.Outer != c.outer || l.CutW != c.cutW || l.CutH != c.cutH {
			t.Errorf("%s: %+v; want inner %v, outer %v, cutW %v, cutH %v", c.name, l, c.inner, c.outer, c.cutW, c.cutH)
		}
	}
}

// BlankTop and BlankBottom are empty rows inside the border, around the
// content; with a height the content's rows are cut, not the blank ones.
func TestBlankRows(t *testing.T) {
	f := Frame{Title: "T", BlankTop: 1, BlankBottom: 1}
	want := strings.Join([]string{
		"╭─ T ──╮",
		"│      │",
		"│ ab   │",
		"│      │",
		"╰──────╯",
	}, "\n")
	if got := ansi.Strip(f.Render("ab", Layout{Outer: geom.Size{W: 8, H: 5}})); got != want {
		t.Errorf("height 5 for one line:\n%s\nwant\n%s", got, want)
	}
	// Three lines in a box 5 high: the content takes the three rows, the blank
	// rows give way.
	want = strings.Join([]string{
		"╭─ T ──╮",
		"│ 1    │",
		"│ 2    │",
		"│ 3    │",
		"╰──────╯",
	}, "\n")
	if got := ansi.Strip(f.Render("1\n2\n3", Layout{Outer: geom.Size{W: 8, H: 5}})); got != want {
		t.Errorf("height 5 for three lines:\n%s\nwant\n%s", got, want)
	}
	// One line in a box 4 high: room for one blank row of the two, so both
	// give way and the content's rows are padded.
	want = strings.Join([]string{
		"╭─ T ──╮",
		"│ ab   │",
		"│      │",
		"╰──────╯",
	}, "\n")
	if got := ansi.Strip(f.Render("ab", Layout{Outer: geom.Size{W: 8, H: 4}})); got != want {
		t.Errorf("height 4 for one line:\n%s\nwant\n%s", got, want)
	}
	// A box higher than the lines and the blank rows: the content's rows are
	// padded, the blank rows stay.
	if got := strings.Split(ansi.Strip(f.Render("ab", Layout{Outer: geom.Size{W: 8, H: 7}})), "\n"); len(got) != 7 || got[1] != "│      │" || got[2] != "│ ab   │" || got[5] != "│      │" {
		t.Errorf("height 7 for one line:\n%s", strings.Join(got, "\n"))
	}
	if got := ansi.Strip(f.View("ab", geom.Size{W: 80})); !strings.HasPrefix(got, "╭─ T ─╮\n│     │\n│ ab  │\n│     │\n") {
		t.Errorf("View:\n%s", got)
	}
}

// BottomMsgRoom keeps room for a message in the bottom border while none
// shows: a box sized without one keeps its size when a message up to that
// width comes, and does not cut it.
func TestBottomMsgRoom(t *testing.T) {
	f := Frame{Title: "T", BottomMsgRoom: 30}
	o := f.outerSize(geom.Size{W: 1, H: 1})
	w, h := o.W, o.H
	if w != 30+2+2*minDash+2 {
		t.Errorf("outerSize width %d, want the message's room, its spaces, the lines and corners: %d", w, 30+2+2*minDash+2)
	}
	msg := strings.Repeat("m", 30)
	f.Msg = msg
	if w2 := f.outerSize(geom.Size{W: 1, H: 1}).W; w2 != w {
		t.Errorf("with a message of 30: width %d, want %d as without", w2, w)
	}
	if bottom := strings.Split(ansi.Strip(f.Render("x", Layout{Outer: geom.Size{W: w, H: h}})), "\n")[2]; !strings.Contains(bottom, " "+msg+" ") {
		t.Errorf("the message is cut: %q", bottom)
	}
	if l := (Frame{BottomMsgRoom: 30}).Layout(geom.Size{W: 1, H: 1}, geom.Size{W: 20, H: 10}); l.CutW || l.CutH {
		t.Errorf("a room wider than the limit is no cut of the content, as border texts: %+v", l)
	}
}

// Fit measures body (its widest line, its lines) and gives the box for it,
// at most room, a side 0 meaning none; a Box counts its keys.
func TestFit(t *testing.T) {
	f := Frame{Title: "T"}
	for _, c := range []struct {
		name         string
		body         string
		room         geom.Size
		inner, outer geom.Size
		cutW         bool
	}{
		{"as the body", "abcdef\nx", geom.Size{W: 80, H: 24}, geom.Size{W: 6, H: 2}, geom.Size{W: 10, H: 4}, false},
		{"no limit", "abcdef\nx", geom.Size{}, geom.Size{W: 6, H: 2}, geom.Size{W: 10, H: 4}, false},
		{"colours do not count", "\x1b[31mabcdef\x1b[0m", geom.Size{}, geom.Size{W: 6, H: 1}, geom.Size{W: 10, H: 3}, false},
		{"too narrow", "abcdefghijkl", geom.Size{W: 12}, geom.Size{W: 8, H: 1}, geom.Size{W: 12, H: 3}, true},
	} {
		l := f.Fit(c.body, c.room)
		if l.Inner != c.inner || l.Outer != c.outer || l.CutW != c.cutW {
			t.Errorf("%s: %+v; want inner %v, outer %v, cutW %v", c.name, l, c.inner, c.outer, c.cutW)
		}
	}
	b := newBox("T", boxKeys(t), "p", []string{"select", "quit"}, nil) // ╭─ T ─ spc select · q quit ─╮: 29 wide
	if l := b.Fit("ab", geom.Size{}); l.Outer.W != 29 {
		t.Errorf("a box's keys: Fit width %d, want 29", l.Outer.W)
	}
}

// A message is drawn printable, and measured so: a tab, an escape sequence or a
// line break in a text from a file or the OS shows as spaces and the hidden
// symbol, and every line of the box is as wide as the box.
func TestMsgPrintable(t *testing.T) {
	f := Frame{Title: "T", Msg: "a\tb\x1b[31m\nc", Styles: DefaultStyles()}
	got := ansi.Strip(f.View("body", geom.Size{W: 80}))
	lines := strings.Split(got, "\n")
	if last := lines[len(lines)-1]; !strings.Contains(last, "a   b☠[31m☠c") {
		t.Errorf("bottom border %q, want the message as termsafe.Text draws it", last)
	}
	for _, l := range lines {
		if ansi.StringWidth(l) != ansi.StringWidth(lines[0]) {
			t.Errorf("line %q is %d wide, the first %d\n%s", l, ansi.StringWidth(l), ansi.StringWidth(lines[0]), got)
		}
	}
	if strings.ContainsAny(got, "\t\x1b") {
		t.Errorf("a control character reaches the terminal: %q", got)
	}
	// the box is as wide as the drawn message needs, not the raw one
	raw := Frame{Title: "T", Msg: "a   b☠[31m☠c", Styles: DefaultStyles()}
	if a, b := f.Fit("body", geom.Size{W: 80}).Outer.W, raw.Fit("body", geom.Size{W: 80}).Outer.W; a != b {
		t.Errorf("width with the raw message %d, with the printed one %d: want equal", a, b)
	}
}

// ViewRows draws all rows as View does when they fit; when they do not it
// shows the rows from top, as many as the room leaves, with the position k/n
// in the top border before the keys, top kept between the first row and the
// last page.
func TestViewRows(t *testing.T) {
	var rows []string
	for i := 0; i < 12; i++ {
		rows = append(rows, fmt.Sprintf("row%02d %s", i, strings.Repeat("x", i)))
	}
	f := Frame{Title: "T", Top: []key.Binding{bind("q", "close")}, Styles: DefaultStyles()}

	room := geom.Size{W: 40, H: 20}
	if got, want := f.ViewRows(rows, 5, room), f.View(strings.Join(rows, "\n"), room); got != want {
		t.Errorf("rows that all fit:\n%s\nwant View's\n%s", ansi.Strip(got), ansi.Strip(want))
	}

	room = geom.Size{W: 40, H: 6} // the borders and four rows
	shown := func(top int) (border string, first, last string, lines []string) {
		lines = strings.Split(ansi.Strip(f.ViewRows(rows, top, room)), "\n")
		return lines[0], strings.TrimSpace(strings.Trim(lines[1], "│")), strings.TrimSpace(strings.Trim(lines[len(lines)-2], "│")), lines
	}
	for _, c := range []struct {
		top        int
		note       string
		first, end string
	}{
		{0, "1/12", "row00", "row03"}, {3, "4/12", "row03", "row06"}, {8, "9/12", "row08", "row11"},
		{99, "9/12", "row08", "row11"}, {-5, "1/12", "row00", "row03"},
	} {
		border, first, last, lines := shown(c.top)
		if len(lines) != 6 || !strings.Contains(border, c.note+" · q close") || !strings.HasPrefix(first, c.first) || !strings.HasPrefix(last, c.end) {
			t.Errorf("top %d: border %q, first %q, last %q, %d lines; want %s, %s..%s, 6 lines", c.top, border, first, last, len(lines), c.note, c.first, c.end)
		}
	}

	// The box keeps its size while the rows scroll, also from 9/12 to 10/12 and
	// where the position gets a digit wider.
	_, _, _, base := shown(0)
	for top := 0; top <= 8; top++ {
		if _, _, _, lines := shown(top); len(lines) != len(base) || ansi.StringWidth(lines[0]) != ansi.StringWidth(base[0]) {
			t.Errorf("top %d: %d lines, %d wide, want %d lines, %d wide", top, len(lines), ansi.StringWidth(lines[0]), len(base), ansi.StringWidth(base[0]))
		}
	}

	// The position takes the place of a Note the frame has; with all rows shown
	// the Note stays.
	f.Note = "mine"
	if border, _, _, _ := shown(0); strings.Contains(border, "mine") || !strings.Contains(border, "1/12") {
		t.Errorf("a Note while scrolling: %q, want the position instead", border)
	}
	if got := ansi.Strip(f.ViewRows(rows[:3], 0, room)); !strings.Contains(got, "mine") {
		t.Errorf("a Note while all rows show: %q, want it kept", got)
	}

	// A room with no row to show limits only the width, and one row shows.
	f.Note = ""
	lines := strings.Split(ansi.Strip(f.ViewRows(rows, 4, geom.Size{W: 40, H: 2})), "\n")
	if len(lines) != 3 || !strings.Contains(lines[1], "row04") {
		t.Errorf("a room of two rows: %q, want one row, row04", lines)
	}
}
