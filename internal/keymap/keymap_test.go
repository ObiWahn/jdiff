package keymap

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// file has numbered actions x0 … and tables t0 …: x1 and x2 stand in two
// tables, x2 has two rows, a of x4 in t2 hides a of x0 on page p1.
const file = `
t0 = [
    { action = "x0", keys = ["a"], label = ["on0", "off0"], help = "h0 {t0.x1}", setting = "s0" },
    { action = "x1", keys = ["b", "c"], help = "h1", display = "b/c!" },
]
t1 = [
    { action = "x2", keys = ["d", "e"], help = "h2" },
    { action = "x2", keys = ["f", "g"], help = "h2 {x2:1}" },
    { action = "x1", keys = ["h"], help = "h1 in t1" },
    { action = "x3", keys = ["f5"], help = "h3" },
]
t2 = [
    { action = "x4", keys = ["a"], help = "h4" },
]
help = [
    { heading = "head0" },
    { action = "x0" },
    { note = "note0 {x2}" },
    { action = "x2" },
    { table = "t1", action = "x1" },
    { heading = "sub0", sub = true },
]
`

var spec = Spec{
	Tables: []string{"t0", "t1", "t2"},
	Pages:  map[string][]string{"p0": {"t1", "t0"}, "p1": {"t2", "t1", "t0"}},
	TwoWay: []string{"x2"},
	// x4 of t2 hides x0 on page p1 on purpose: they never act together.
	MayShareKey: [][]string{{"x0"}, {"x4"}},
}

func parse(t *testing.T, text string) *Keymap {
	t.Helper()
	m, err := Parse(text, spec)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestParse(t *testing.T) {
	if p := parse(t, file).Problems(); len(p) != 0 {
		t.Errorf("problems: %q", p)
	}
	for _, c := range []struct{ text, want string }{
		{`t9 = [{ action = "x0" }]`, "unknown table t9"},
		{`t0 = [{ action = "x0", key = ["a"] }]`, "unknown t0.key"},
		{`help = [{ title = "x" }]`, "unknown help.title"},
		{`t0 = [`, "expected"},
	} {
		if _, err := Parse(c.text, spec); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Parse(%q) = %v, want %q", c.text, err, c.want)
		}
	}
	bad := spec
	bad.Pages = map[string][]string{"p0": {"t9"}}
	if _, err := Parse(file, bad); err == nil || err.Error() != "page p0: no table t9" {
		t.Errorf("page with unknown table: %v", err)
	}
	// Bubble Tea's names are compared as written; the old spellings pgdn
	// and F1 … become them as the file is read, also after modifiers. F
	// alone is shift+f, a key of its own.
	m, err := Parse(`t0 = [{ action = "x0", keys = ["F5", "ctrl+pgdn", "shift+F12", "F", "pgup", "+"] }]`, Spec{Tables: []string{"t0"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.Rows("t0")[0].Keys, []string{"f5", "ctrl+pgdown", "shift+f12", "F", "pgup", "+"}; !slices.Equal(got, want) {
		t.Errorf("keys %q, want %q", got, want)
	}
	if m.Key("t0", "f5").Action != "x0" || m.Key("t0", "F5").Action != "" {
		t.Errorf("f5 %+v, F5 %+v: want f5 only", m.Key("t0", "f5"), m.Key("t0", "F5"))
	}
}

func TestRow(t *testing.T) {
	m := parse(t, file)
	if r := m.Row("x1"); r.Help != "h1" {
		t.Errorf("x1 comes from t0, the first table: %+v", r)
	}
	if r := m.Row("x9"); r.Action != "" || r.Keys != nil {
		t.Errorf("x9: %+v", r)
	}
	if rows := m.RowsOf("x2"); len(rows) != 2 || rows[1].Keys[0] != "f" {
		t.Errorf("x2: %+v", rows)
	}
	if got := m.Rows("t2"); len(got) != 1 || got[0].Action != "x4" {
		t.Errorf("t2: %+v", got)
	}
	r := m.Row("x0")
	for state, want := range []string{"on0", "off0", ""} {
		if got := r.LabelOf(state); got != want {
			t.Errorf("label %d = %q, want %q", state, got, want)
		}
	}
	if got := m.Row("x1").LabelOf(0); got != "" {
		t.Errorf("label of x1 = %q", got)
	}
	if got := m.FirstKeys("t1"); !slices.Equal(got, []string{"d", "f", "h", "f5"}) {
		t.Errorf("first keys of t1 = %q", got)
	}
}

// Tables and TwoWay give the Spec's tables, in order, and its two-way
// actions; Tables returns a copy.
func TestTables(t *testing.T) {
	m := parse(t, file)
	got := m.Tables()
	if !slices.Equal(got, []string{"t0", "t1", "t2"}) {
		t.Errorf("tables = %q", got)
	}
	got[0] = "changed"
	if m.Tables()[0] != "t0" {
		t.Error("Tables shares its slice with the Spec")
	}
	if !m.TwoWay("x2") || m.TwoWay("x1") || m.TwoWay("x9") {
		t.Errorf("two-way: x2 %v, x1 %v, x9 %v; want only x2", m.TwoWay("x2"), m.TwoWay("x1"), m.TwoWay("x9"))
	}
}

func TestRowsIn(t *testing.T) {
	m := parse(t, file)
	if rows := m.RowsIn("t1", "x1"); len(rows) != 1 || rows[0].Help != "h1 in t1" {
		t.Errorf("x1 in t1: %+v", rows)
	}
	if rows := m.RowsIn("t1", "x2"); len(rows) != 2 || rows[1].Keys[0] != "f" {
		t.Errorf("x2 in t1: %+v", rows)
	}
	if rows := m.RowsIn("t2", "x1"); rows != nil {
		t.Errorf("x1 in t2: %+v", rows)
	}
	if rows := m.RowsIn("t9", "x1"); rows != nil {
		t.Errorf("x1 in t9: %+v", rows)
	}
}

// RowsOn looks in the tables of a page in order, as Key does; a page not in
// Spec.Pages is its own table.
func TestRowsOn(t *testing.T) {
	m := parse(t, file)
	for _, c := range []struct {
		page, action, help string // the help of the first row
		n                  int
	}{
		{"p0", "x0", "h0 {t0.x1}", 1}, // only in t0, the second table
		{"p0", "x1", "h1 in t1", 1},   // in t1 and t0: t1 decides
		{"p0", "x2", "h2", 2},         // all rows of the action
		{"p1", "x4", "h4", 1},
		{"p0", "x4", "", 0},   // t2 is not on p0
		{"t2", "x4", "h4", 1}, // not a page: the table
		{"t9", "x0", "", 0},
	} {
		rows := m.RowsOn(c.page, c.action)
		if len(rows) != c.n || c.n > 0 && rows[0].Help != c.help {
			t.Errorf("%s on %s: %+v, want %d rows, the first %q", c.action, c.page, rows, c.n, c.help)
		}
	}
}

// A KeyMapView reads what RowsOn and Key read, by its page's name; the zero
// KeyMapView and the view of a nil keymap have no keys at all.
func TestKeyMapView(t *testing.T) {
	m := parse(t, file)
	p := m.View("p0")
	if p.IsZero() || p.Name() != "p0" {
		t.Errorf("View(p0): zero %v, name %q", p.IsZero(), p.Name())
	}
	if rows := p.Rows("x1"); len(rows) != 1 || rows[0].Help != "h1 in t1" {
		t.Errorf("x1 on p0: %+v, want the row of t1", rows)
	}
	if got, want := p.Key("e"), m.Key("p0", "e"); got != want || got.Action != "x2" {
		t.Errorf("Key(e) = %v, want %v, x2", got, want)
	}
	if p.TwoWay("x2") != m.TwoWay("x2") {
		t.Error("TwoWay differs from the keymap's")
	}
	if rows := m.View("t2").Rows("x4"); len(rows) != 1 {
		t.Errorf("a page that is a table: %+v", rows)
	}
	for _, z := range []KeyMapView{{}, (*Keymap)(nil).View("p0")} {
		if !z.IsZero() || z.Rows("x0") != nil || z.Key("a") != (Hit{}) || z.TwoWay("x0") {
			t.Errorf("the zero KeyMapView has keys: %+v", z)
		}
	}
}

// Missing names the actions a page has no row of, in the order asked; the zero
// KeyMapView misses all of them.
func TestMissing(t *testing.T) {
	m := parse(t, file)
	if got := m.View("p0").Missing("x0", "x4", "x2", "nope"); !slices.Equal(got, []string{"x4", "nope"}) {
		t.Errorf("Missing on p0 = %q, want x4, nope", got)
	}
	if got := m.View("p1").Missing("x4", "x0", "x3"); got != nil {
		t.Errorf("Missing on p1 = %q, want none", got)
	}
	if got := (KeyMapView{}).Missing("x0", "x1"); !slices.Equal(got, []string{"x0", "x1"}) {
		t.Errorf("Missing on the zero view = %q, want all", got)
	}
	if got := m.View("p0").Missing(); got != nil {
		t.Errorf("Missing() = %q, want none", got)
	}
}

// hidden = true is a field of a built-in row, absent it is false; a user's
// file changes only keys, so it refuses the field.
func TestHidden(t *testing.T) {
	m := parse(t, `t0 = [{ action = "x0", keys = ["a"], hidden = true }, { action = "x1", keys = ["b"] }]`)
	if r := m.Rows("t0"); !r[0].Hidden || r[1].Hidden {
		t.Errorf("Hidden of the rows: %v, %v, want true, false", r[0].Hidden, r[1].Hidden)
	}
	if _, problems := m.WithUser(`t0 = [{ action = "x0", keys = ["z"], hidden = false }]`); len(problems) == 0 {
		t.Error("a user's file with hidden is accepted")
	}
	user, problems := m.WithUser(`t0 = [{ action = "x0", keys = ["z"] }]`)
	if len(problems) > 0 || !user.Rows("t0")[0].Hidden || user.Rows("t0")[0].Keys[0] != "z" {
		t.Errorf("new keys of a hidden row: %+v, %q; the row stays hidden", user.Rows("t0"), problems)
	}
}

// Conflicts finds the key that two tables of a page bind to different actions,
// unless the actions are in different sets of MayShareKey; two actions of one
// set, or of none, still conflict, in a table and on a page; WithUser applies
// the same rule to the user's keys.
func TestConflictsOnAPage(t *testing.T) {
	both := `t0 = [{ action = "x0", keys = ["a"] }]
	         t1 = [{ action = "x1", keys = ["a"] }]`
	s := Spec{Tables: []string{"t0", "t1"}, Pages: map[string][]string{"p": {"t1", "t0"}}}
	for _, c := range []struct {
		name  string
		share [][]string
		want  []string
	}{
		{"no sets", nil, []string{"key a has two actions on page p: x1 (t1), x0 (t0)"}},
		{"different sets", [][]string{{"x0"}, {"x1"}}, nil},
		{"one set", [][]string{{"x0", "x1"}}, []string{"key a has two actions on page p: x1 (t1), x0 (t0)"}},
		{"a set of one action", [][]string{{"x0"}}, []string{"key a has two actions on page p: x1 (t1), x0 (t0)"}},
	} {
		s.MayShareKey = c.share
		m, err := Parse(both, s)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Conflicts(); !slices.Equal(got, c.want) {
			t.Errorf("%s: Conflicts = %q, want %q", c.name, got, c.want)
		}
	}
	// the same action in both tables is no conflict; one table alone is the table's
	m := parse2(t, s, `t0 = [{ action = "x0", keys = ["a"] }]
	                   t1 = [{ action = "x0", keys = ["a"] }, { action = "x1", keys = ["b"] }, { action = "x2", keys = ["b"] }]`)
	if got, want := m.Conflicts(), []string{"key b has two actions in t1: x1, x2"}; !slices.Equal(got, want) {
		t.Errorf("one action in two tables, two in one: %q, want %q", got, want)
	}
	// a page that is one table adds nothing, and a table in no page is checked alone
	s.Pages = nil
	if got := parse2(t, s, both).Conflicts(); got != nil {
		t.Errorf("no pages: %q, want none", got)
	}

	// WithUser refuses the user's key that makes two actions of a page share it
	s = Spec{Tables: []string{"t0", "t1"}, Pages: map[string][]string{"p": {"t1", "t0"}}}
	m = parse2(t, s, `t0 = [{ action = "x0", keys = ["a"] }]
	                  t1 = [{ action = "x1", keys = ["b"] }]`)
	if _, problems := m.WithUser(`t1 = [{ action = "x1", keys = ["a"] }]`); len(problems) != 1 {
		t.Errorf("a user's key that two actions of a page share: %q, want one problem", problems)
	}
	s.MayShareKey = [][]string{{"x0"}, {"x1"}}
	m = parse2(t, s, `t0 = [{ action = "x0", keys = ["a"] }]
	                  t1 = [{ action = "x1", keys = ["b"] }]`)
	if _, problems := m.WithUser(`t1 = [{ action = "x1", keys = ["a"] }]`); len(problems) != 0 {
		t.Errorf("the same key for actions that may share it: %q, want none", problems)
	}
}

func parse2(t *testing.T, s Spec, text string) *Keymap {
	t.Helper()
	m, err := Parse(text, s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestKey(t *testing.T) {
	m := parse(t, file)
	for _, c := range []struct {
		page, k string
		want    Hit
	}{
		{"p0", "d", Hit{"x2", 0, false}},
		{"p0", "e", Hit{"x2", 1, false}},
		{"p0", "g", Hit{"x2", 1, false}},
		{"p0", "b", Hit{"x1", 0, false}},
		{"p0", "c", Hit{"x1", 1, false}},
		{"p0", "h", Hit{"x1", 0, false}},
		{"p0", "a", Hit{"x0", 0, false}},
		{"p0", "f5", Hit{"x3", 0, false}},
		{"p0", "F5", Hit{}},
		{"p0", "z", Hit{}},
		{"p1", "a", Hit{"x4", 0, false}},
		{"p1", "b", Hit{"x1", 0, false}},
		{"t0", "a", Hit{"x0", 0, false}}, // the table of its name
		{"t0", "d", Hit{}},
		{"p9", "a", Hit{}},
	} {
		if got := m.Key(c.page, c.k); got != c.want {
			t.Errorf("Key(%s, %s) = %v, want %v", c.page, c.k, got, c.want)
		}
	}
}

// partial is a file for pages that name single actions of a table: t1 has two
// rows of x1, one of x2 and one of x3; t0 has x0 and an x1 of its own.
const partial = `
t0 = [
    { action = "x0", keys = ["a"] },
    { action = "x1", keys = ["g"] },
]
t1 = [
    { action = "x1", keys = ["b"] },
    { action = "x2", keys = ["c"] },
    { action = "x3", keys = ["d", "e"] },
    { action = "x1", keys = ["f"] },
]
`

func partialSpec(pages map[string][]string) Spec {
	return Spec{Tables: []string{"t0", "t1"}, Pages: pages}
}

// A page may name one action of a table, "t1.x1": Key and RowsOn then see only
// the rows of that action in t1, in the order of the page's entries. A page
// names as many as it needs, of one table or of several.
func TestPageEntries(t *testing.T) {
	m := parse2(t, partialSpec(map[string][]string{
		"p":  {"t0.x0", "t1.x1", "t1.x3"},
		"p2": {"t0", "t1.x1"},
		"p3": {"t1.x1", "t0"},
	}), partial)
	for _, c := range []struct {
		page, k string
		want    Hit
	}{
		{"p", "a", Hit{"x0", 0, false}}, // t0.x0
		{"p", "g", Hit{}},               // the x1 of t0 is not named
		{"p", "b", Hit{"x1", 0, false}},
		{"p", "f", Hit{"x1", 0, false}}, // both rows of x1 in t1
		{"p", "c", Hit{}},               // x2 of t1 is not named
		{"p", "d", Hit{"x3", 0, false}}, // two entries of one table
		{"p", "e", Hit{"x3", 1, false}},
		{"p2", "g", Hit{"x1", 0, false}}, // t0 as a whole, then t1.x1
		{"p2", "c", Hit{}},
		{"t1.x1", "b", Hit{}}, // an entry is no page: a page of that name is a table of that name
	} {
		if got := m.Key(c.page, c.k); got != c.want {
			t.Errorf("Key(%s, %s) = %v, want %v", c.page, c.k, got, c.want)
		}
	}
	for _, c := range []struct {
		page, action string
		keys         [][]string // of each row found
	}{
		{"p", "x1", [][]string{{"b"}, {"f"}}},
		{"p", "x2", nil},
		{"p", "x0", [][]string{{"a"}}},
		{"p2", "x1", [][]string{{"g"}}},        // t0 comes first and has an x1
		{"p3", "x1", [][]string{{"b"}, {"f"}}}, // t1.x1 comes first
		{"p3", "x0", [][]string{{"a"}}},        // then t0 as a whole
		{"nowhere", "x0", nil},
	} {
		var got [][]string
		for _, r := range m.RowsOn(c.page, c.action) {
			got = append(got, r.Keys)
		}
		if !slices.EqualFunc(got, c.keys, slices.Equal) {
			t.Errorf("RowsOn(%s, %s): keys %q, want %q", c.page, c.action, got, c.keys)
		}
	}
	// a view reads the same, and Missing names what the page does not take
	if got := m.View("p").Missing("x0", "x1", "x2", "x3"); !slices.Equal(got, []string{"x2"}) {
		t.Errorf("Missing on p = %q, want x2", got)
	}
	// pages with several entries of one table and of two tables
	m = parse2(t, partialSpec(map[string][]string{"q": {"t0.x0", "t1.x2"}}), partial)
	for k, want := range map[string]string{"a": "x0", "c": "x2", "b": "", "g": ""} {
		if got := m.Key("q", k).Action; got != want {
			t.Errorf("Key(q, %s) = %q, want %q", k, got, want)
		}
	}
}

// Of an entry "t1.x1" only the rows of x1 count on the page: another action of
// t1 may share a key with the page's other tables. What the page takes is
// checked as a table is, and also in a user's file and by SaveUser.
func TestPageEntriesConflicts(t *testing.T) {
	text := `t0 = [{ action = "x0", keys = ["a"] }]
	         t1 = [{ action = "x1", keys = ["a"] }, { action = "x2", keys = ["b"] }]`
	s := partialSpec(map[string][]string{
		"whole": {"t0", "t1"},
		"x1":    {"t0", "t1.x1"},
		"x2":    {"t0", "t1.x2"}, // x1 shares a with x0, but x1 is not on this page
	})
	m := parse2(t, s, text)
	want := []string{
		"key a has two actions on page whole: x0 (t0), x1 (t1)",
		"key a has two actions on page x1: x0 (t0), x1 (t1)",
	}
	if got := m.Conflicts(); !slices.Equal(got, want) {
		t.Errorf("Conflicts = %q, want %q", got, want)
	}
	// actions of different sets may share the key, an entry or not
	s.MayShareKey = [][]string{{"x0"}, {"x1"}}
	if got := parse2(t, s, text).Conflicts(); got != nil {
		t.Errorf("sets: Conflicts = %q, want none", got)
	}
	// the same action in both is no conflict
	same := `t0 = [{ action = "x0", keys = ["a"] }]
	         t1 = [{ action = "x0", keys = ["a"] }]`
	if got := parse2(t, partialSpec(map[string][]string{"p": {"t0", "t1.x0"}}), same).Conflicts(); got != nil {
		t.Errorf("the same action: Conflicts = %q, want none", got)
	}

	// a user's file that gives the named action a key the page already binds
	user := parse2(t, partialSpec(map[string][]string{"p": {"t0", "t1.x1"}}), `t0 = [{ action = "x0", keys = ["a"] }]
	         t1 = [{ action = "x1", keys = ["b"] }, { action = "x2", keys = ["c"] }]`)
	if _, problems := user.WithUser(`t1 = [{ action = "x1", keys = ["a"] }]`); len(problems) != 1 || !strings.Contains(problems[0], "key a has two actions on page p") {
		t.Errorf("the named action on a key of the page: %q, want the page's problem", problems)
	}
	// an action of t1 that the page does not name is not on the page
	if _, problems := user.WithUser(`t1 = [{ action = "x2", keys = ["a"] }]`); len(problems) != 0 {
		t.Errorf("an action the page does not name: %q, want none", problems)
	}
	// SaveUser refuses the first and writes nothing
	path := filepath.Join(t.TempDir(), "keybindings.toml")
	if _, err := user.SaveUser(path, "t1", "x1", [][]string{{"a"}}); err == nil || !strings.Contains(err.Error(), "two actions on page p") {
		t.Errorf("SaveUser of the shadowing key: %v, want the page's problem", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("SaveUser wrote a file it refused")
	}
}

// The example of the README, "A page that takes single actions of a table": a
// popup that closes on the key that opened it.
func TestPageEntryReadmeExample(t *testing.T) {
	s := Spec{
		Tables: []string{"everywhere", "info_popup"},
		Pages:  map[string][]string{"info_popup": {"info_popup", "everywhere.info"}},
	}
	text := `everywhere = [
	    { action = "info", keys = ["?"], label = ["info"], help = "about this program" },
	    { action = "quit", keys = ["q", "ctrl+c"], label = ["quit"], help = "quit" },
	]
	info_popup = [
	    { action = "close", keys = ["esc", "q"], label = ["close"], help = "close the popup" },
	]`
	m := parse2(t, s, text)
	if p := m.Problems(); len(p) != 0 {
		t.Errorf("problems: %q", p)
	}
	for k, want := range map[string]string{"?": "info", "q": "close", "esc": "close", "ctrl+c": ""} {
		if got := m.Key("info_popup", k).Action; got != want {
			t.Errorf("Key(info_popup, %s) = %q, want %q", k, got, want)
		}
	}
	if rows := m.RowsOn("info_popup", "info"); len(rows) != 1 || rows[0].Keys[0] != "?" {
		t.Errorf("RowsOn(info_popup, info) = %+v", rows)
	}
	if rows := m.RowsOn("info_popup", "quit"); rows != nil {
		t.Errorf("quit is not on the page: %+v", rows)
	}
	// a key of the popup that is also the key of info
	shadow := strings.Replace(text, `keys = ["esc", "q"]`, `keys = ["esc", "?"]`, 1)
	want := []string{"key ? has two actions on page info_popup: close (info_popup), info (everywhere)"}
	if got := parse2(t, s, shadow).Problems(); !slices.Equal(got, want) {
		t.Errorf("a popup key that is the key of info: %q, want %q", got, want)
	}
	// the same through a user's file
	if _, problems := m.WithUser(`info_popup = [{ action = "close", keys = ["?"] }]`); !slices.Equal(problems, want) {
		t.Errorf("a user's file: %q, want %q", problems, want)
	}
}

// Parse names what is wrong with the entries of a page: a table or an action
// that is not there, a name that is not one, a table together with an action
// of it, an entry twice. The first page by name is reported.
func TestParsePageEntries(t *testing.T) {
	text := `t0 = [{ action = "x0", keys = ["a"] }, { action = "x1", keys = ["b"] }]
	         t1 = [{ action = "x2", keys = ["c"] }]`
	badName := func(name string) string {
		return `page p: "` + name + `" is a table, or a table and an action as t.x, of a-z, 0-9 and _`
	}
	for _, c := range []struct {
		entries []string
		want    string // "" for none
	}{
		{[]string{"t0.x0", "t0.x1", "t1.x2"}, ""},
		{[]string{"t1", "t0.x0"}, ""},
		{[]string{"t9.x0"}, "page p: no table t9"},
		{[]string{"t9"}, "page p: no table t9"},
		{[]string{"t0.nope"}, "page p: no action nope in table t0"},
		{[]string{"t0.x2"}, "page p: no action x2 in table t0"}, // x2 is in t1
		{[]string{"t0."}, badName("t0.")},
		{[]string{"t0.X0"}, badName("t0.X0")},
		{[]string{"t0.x0.x1"}, badName("t0.x0.x1")},
		{[]string{"t0", "t0.x0"}, "page p: the table t0 and an action of it: name the table or its actions"},
		{[]string{"t0.x0", "t0"}, "page p: the table t0 and an action of it: name the table or its actions"},
		{[]string{"t0.x0", "t0.x0"}, "page p: t0.x0 twice"},
	} {
		_, err := Parse(text, partialSpec(map[string][]string{"p": c.entries}))
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%q: %v, want none", c.entries, err)
		case c.want != "" && (err == nil || err.Error() != c.want):
			t.Errorf("%q: %v, want %q", c.entries, err, c.want)
		}
	}
	// several pages with a problem: always the first by name
	two := partialSpec(map[string][]string{"b": {"t9"}, "a": {"t8"}})
	for range 20 {
		if _, err := Parse(text, two); err == nil || err.Error() != "page a: no table t8" {
			t.Fatalf("two pages: %v, want page a first", err)
		}
	}
}

func TestText(t *testing.T) {
	m := parse(t, file)
	for in, want := range map[string]string{
		"{x0}":        "a",
		"{x1} close":  "b c close",
		"{x2:1}":      "f g",
		"{x2:2}":      "",
		"{x9}":        "",
		"{x0} {x2:0}": "a d e",
		"no {Keys}":   "no {Keys}",
		"plain words": "plain words",
		"{t1.x1}":     "h",
		"{t0.x1}":     "b c",
		"{t1.x2:1}":   "f g",
		"{t2.x1}":     "",
		"{t9.x0}":     "",
	} {
		if got := m.Text(in); got != want {
			t.Errorf("Text(%q) = %q, want %q", in, got, want)
		}
	}
}

// Replace shows each placeholder's row as show makes it.
func TestReplace(t *testing.T) {
	m := parse(t, file)
	show := func(r Row) string { return "<" + strings.Join(r.Keys, "/") + ">" }
	for in, want := range map[string]string{
		"{x1} and {t1.x1}": "<b/c> and <h>",
		"{x2:1} {x9}":      "<f/g> ",
	} {
		if got := m.Replace(in, show); got != want {
			t.Errorf("Replace(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLines(t *testing.T) {
	got := parse(t, file).Lines()
	want := []Line{
		{HelpLine{Heading: "head0"}, nil, "head0"},
		{HelpLine{Action: "x0"}, []string{"a"}, "h0 b c"},
		{HelpLine{Note: "note0 {x2}"}, nil, "note0 d e"},
		{HelpLine{Action: "x2"}, []string{"d", "e"}, "h2"},
		{HelpLine{Table: "t1", Action: "x1"}, []string{"h"}, "h1 in t1"},
		{HelpLine{Heading: "sub0", Sub: true}, nil, "sub0"},
	}
	if len(got) != len(want) {
		t.Fatalf("lines: %+v", got)
	}
	for i := range want {
		if got[i].HelpLine != want[i].HelpLine || !slices.Equal(got[i].Keys, want[i].Keys) || got[i].Text != want[i].Text {
			t.Errorf("line %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestWithUser(t *testing.T) {
	m := parse(t, file)
	u, problems := m.WithUser(`
t0 = [{ action = "x1", keys = ["i"] }]
t1 = [
    { action = "x2", keys = ["j", "k"] },
    { action = "x2", keys = ["l", "m"] },
    { action = "x2", keys = ["n", "o"] },
]`)
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	if r := u.Row("x1"); !slices.Equal(r.Keys, []string{"i"}) || r.Help != "h1" || r.Display != "" {
		t.Errorf("x1 keeps its words, not its display, which showed the old keys: %+v", r)
	}
	if m.Row("x1").Display != "b/c!" {
		t.Errorf("m lost its display: %+v", m.Row("x1"))
	}
	rows := u.RowsOf("x2")
	if len(rows) != 3 || rows[0].Help != "h2" || rows[1].Help != "h2 {x2:1}" || rows[2].Help != "" || rows[2].Keys[0] != "n" {
		t.Errorf("x2: %+v", rows)
	}
	if got := u.FirstKeys("t1"); !slices.Equal(got, []string{"j", "l", "n", "h", "f5"}) {
		t.Errorf("the rows stand where the first was: %q", got)
	}
	if got := u.Key("p0", "o"); got != (Hit{"x2", 1, false}) {
		t.Errorf("o: %v", got)
	}
	if got := u.Key("p0", "d"); got != (Hit{}) {
		t.Errorf("d is gone: %v", got)
	}
	if u.Text("{x1}") != "i" || len(u.Lines()) != 6 {
		t.Errorf("words follow the keys: %q", u.Text("{x1}"))
	}
	if r := m.Row("x1"); !slices.Equal(r.Keys, []string{"b", "c"}) || m.Key("p0", "d").Action != "x2" {
		t.Errorf("m changed: %+v", r)
	}
}

func TestWithUserProblems(t *testing.T) {
	m := parse(t, file)
	for _, c := range []struct{ text, want string }{
		{`t0 = [`, "expected"},
		{`t9 = [{ action = "x0", keys = ["a"] }]`, "unknown t9"},
		{`t0 = [{ action = "x0", keys = ["a"], help = "x" }]`, "unknown t0.help"},
		{`t0 = [{ action = "x0", keys = ["a"], display = "x" }]`, "unknown t0.display"},
		{`t0 = [{ action = "x2", keys = ["a", "b"] }]`, "no action x2 in t0"},
		{`t1 = [{ action = "x2", keys = ["z"] }]`, "x2 in t1 takes two keys, one each way"},
		{`t0 = [{ action = "x0", keys = [] }]`, "x0 in t0 has no keys"}, // would take away its keys
		{`t0 = [{ action = "x0" }]`, "x0 in t0 has no keys"},
		{`t1 = [{ action = "x2", keys = [] }]`, "x2 in t1 has no keys"},
	} {
		got, problems := m.WithUser(c.text)
		if got != m || len(problems) != 1 || !strings.Contains(problems[0], c.want) {
			t.Errorf("WithUser(%q) = %q, want %q and no change", c.text, problems, c.want)
		}
	}
	// a key two actions of one table share is a problem of the table, and of every page it is on
	got, problems := m.WithUser(`t0 = [{ action = "x1", keys = ["a"] }]`)
	if got != m || len(problems) != 2 || !strings.Contains(problems[0], "key a has two actions in t0: x0, x1") ||
		!strings.Contains(problems[1], "key a has two actions on page p1: x4 (t2), x1 (t0)") {
		t.Errorf("WithUser(x1 on a) = %q, want the table's problem and p1's, and no change", problems)
	}
}

func TestLoad(t *testing.T) {
	m := parse(t, file)
	dir := t.TempDir()
	if got, problems := m.Load(filepath.Join(dir, "none.toml")); got != m || problems != nil {
		t.Errorf("missing file: %q", problems)
	}
	path := filepath.Join(dir, "keys.toml")
	if err := os.WriteFile(path, []byte(`t0 = [{ action = "x0", keys = ["z"] }]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, problems := m.Load(path); problems != nil || got.Key("p0", "z").Action != "x0" {
		t.Errorf("load: %q", problems)
	}
	if got, problems := m.Load(dir); got != m || len(problems) != 1 {
		t.Errorf("a directory: %q", problems)
	}
}

func TestProblems(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{`t0 = [{ action = "x0", keys = ["a"] }, { action = "x1", keys = ["b", "a"] }]`,
			[]string{"key a has two actions in t0: x0, x1"}},
		{`t0 = [{ action = "x0", keys = ["F5"] }, { action = "x1", keys = ["f5"] }]`,
			[]string{"key f5 has two actions in t0: x0, x1"}}, // two spellings, one key
		{`t0 = [{ action = "x0", keys = ["a"] }, { action = "x0", keys = ["a"] }]`, nil},
		{`t0 = [{ action = "x0", keys = ["a"] }]
          t1 = [{ action = "x1", keys = ["a"] }]`, // two tables of a page (p0, p1): the first one's action hides the other's
			[]string{"key a has two actions on page p0: x1 (t1), x0 (t0)", "key a has two actions on page p1: x1 (t1), x0 (t0)"}},
		{`t0 = [{ action = "x0", keys = ["a"] }]
          help = [{ action = "x0" }, { action = "x9" }]`,
			[]string{"the help's action x0 has no help", "the help's action x9 has no help"}},
		{`t0 = [{ action = "x0", keys = ["a"], help = "{x0} {x0:1}", setting = "{x9}" }]
          help = [{ note = "{x8}" }]`,
			[]string{"placeholder {x0:1} has no row", "placeholder {x9} has no row", "placeholder {x8} has no row"}},
		{`t0 = [{ action = "x0", keys = ["a"], help = "{t0.x0} {t1.x0}" }]
          t1 = [{ action = "x1", keys = ["b"], help = "h" }]
          help = [{ table = "t1", action = "x1" }, { table = "t1", action = "x0" }, { table = "t0", action = "x1" }]`,
			[]string{"the help's action t1.x0 has no help", "the help's action t0.x1 has no help", "placeholder {t1.x0} has no row"}},
		{`t0 = [{ action = "x0", keys = ["a"], help = "{x0} {t0.x0} {x1:1}" }]
          t1 = [{ action = "x0", keys = ["a"], help = "h" }, { action = "x1", keys = ["b"] }]
          help = [{ action = "x0" }, { table = "t1", action = "x0" }]`,
			[]string{"the help's action x0 is in several tables: t0, t1",
				"placeholder {x0} is in several tables: t0, t1", "placeholder {x1:1} has no row"}},
		{`t0 = [{ action = "X0", keys = ["a"] }, { action = "X0", keys = ["b"] }, { action = "x-1", keys = ["c"] }]`,
			[]string{"action X0: a name is a-z, 0-9 and _", "action x-1: a name is a-z, 0-9 and _"}},
	} {
		if got := parse(t, c.text).Problems(); !slices.Equal(got, c.want) {
			t.Errorf("Problems(%q) = %q, want %q", c.text, got, c.want)
		}
	}
	m, err := Parse(`T-0 = [{ action = "x0", keys = ["a"] }]`, Spec{Tables: []string{"T-0"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.Problems(), []string{"table T-0: a name is a-z, 0-9 and _"}; !slices.Equal(got, want) {
		t.Errorf("a table's name: %q, want %q", got, want)
	}
}

// SetUserRows changes only the rows of one action in one table, in the form
// of the file, and keeps the rest as written: comments, rows over several lines,
// odd spacing, brackets and # in strings.
func TestSetUserRows(t *testing.T) {
	odd := `# mine
"t1" = [   # rows
    {action="x2",
     keys=[ "x",   # down
            "y" ]},   # moved
    { action = "x5", keys = ["#", "]"] },
	{ action = 'x6', keys = ['T'] }
]
t0 = [{ action = "x1", keys = ["O"] }]
`
	tables := `# mine
[[t1]]
# the moves
action = "x2"
keys = [
  "x",
  "y",
]

# the pane
[[t1]]
action = "x6"   # switch
keys = ["T"]
`
	for _, c := range []struct {
		name, text, page, action string
		rows                     [][]string
		want                     string
	}{
		{"new file", "", "t1", "x6", [][]string{{"x"}},
			"t1 = [\n    { action = \"x6\", keys = [\"x\"] },\n]\n"},
		{"new page", "# mine", "t0", "x8", [][]string{{"Q"}, {"\\"}},
			"# mine\nt0 = [\n    { action = \"x8\", keys = [\"Q\"] },\n    { action = \"x8\", keys = [\"\\\\\"] },\n]\n"},
		{"over several lines", odd, "t1", "x2", [][]string{{"a", "b"}},
			strings.Replace(odd, "{action=\"x2\",\n     keys=[ \"x\",   # down\n            \"y\" ]}", `{ action = "x2", keys = ["a", "b"] }`, 1)},
		{"one row into two", odd, "t1", "x2", [][]string{{"a", "b"}, {"c", "d"}},
			strings.Replace(odd, "{action=\"x2\",\n     keys=[ \"x\",   # down\n            \"y\" ]}",
				"{ action = \"x2\", keys = [\"a\", \"b\"] },\n    { action = \"x2\", keys = [\"c\", \"d\"] }", 1)},
		{"# and ] in strings", odd, "t1", "x5", [][]string{{"[", "]"}},
			strings.Replace(odd, `{ action = "x5", keys = ["#", "]"] }`, `{ action = "x5", keys = ["[", "]"] }`, 1)},
		{"out, its line too", odd, "t1", "x5", nil,
			strings.Replace(odd, "    { action = \"x5\", keys = [\"#\", \"]\"] },\n", "", 1)},
		{"out, the comment stays", odd, "t1", "x2", nil,
			strings.Replace(odd, "{action=\"x2\",\n     keys=[ \"x\",   # down\n            \"y\" ]},", "", 1)},
		{"the last out", odd, "t1", "x6", nil,
			strings.Replace(odd, "\t{ action = 'x6', keys = ['T'] }\n", "", 1)},
		{"added after the last, without comma", odd, "t1", "x7", [][]string{{"z"}},
			strings.Replace(odd, "\t{ action = 'x6', keys = ['T'] }\n", "\t{ action = 'x6', keys = ['T'] },\n\t{ action = \"x7\", keys = [\"z\"] },\n", 1)},
		{"added in one line", odd, "t0", "x8", [][]string{{"Q"}},
			strings.Replace(odd, `[{ action = "x1", keys = ["O"] }]`, "[{ action = \"x1\", keys = [\"O\"] },\n    { action = \"x8\", keys = [\"Q\"] },\n]", 1)},
		{"into an empty array", "t1 = []\n", "t1", "x6", [][]string{{"x"}},
			"t1 = [\n    { action = \"x6\", keys = [\"x\"] },\n]\n"},
		{"a table", tables, "t1", "x2", [][]string{{"a", "b"}},
			strings.Replace(tables, "[[t1]]\n# the moves\naction = \"x2\"\nkeys = [\n  \"x\",\n  \"y\",\n]\n", "[[t1]]\naction = \"x2\"\nkeys = [\"a\", \"b\"]\n", 1)},
		{"a table out", tables, "t1", "x6", nil,
			strings.Replace(tables, "[[t1]]\naction = \"x6\"   # switch\nkeys = [\"T\"]\n", "", 1)},
		{"a table added", tables, "t1", "x7", [][]string{{"z"}},
			tables + "\n[[t1]]\naction = \"x7\"\nkeys = [\"z\"]\n"},
		{"a page after tables", tables, "t0", "x8", [][]string{{"Q"}},
			tables + "\n[[t0]]\naction = \"x8\"\nkeys = [\"Q\"]\n"},
		{"nothing to take out", odd, "t2", "x2", nil, odd},
	} {
		got, err := SetUserRows(c.text, c.page, c.action, c.rows)
		if err != nil || got != c.want {
			t.Errorf("%s: error %v\n got %q\nwant %q", c.name, err, got, c.want)
		}
	}
	for _, c := range []struct{ text, want string }{
		{"t1 = [", "toml:"},
		{"t1 = 1", "toml:"},
	} {
		if _, err := SetUserRows(c.text, "t1", "x6", [][]string{{"x"}}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: error %v, want %q", c.text, err, c.want)
		}
	}
}

// SaveUser writes the rows of one action to the user's file, keeps the rest
// of it as written, and the keys apply; a file that would have a problem is
// not written. ResetUser moves the file to .bak: the application's keys.
func TestSaveUser(t *testing.T) {
	m := parse(t, file)
	path := filepath.Join(t.TempDir(), "keys.toml")
	const mine = "# mine\nt1 = [{ action = \"x3\", keys = [\"F6\"] }]\n"
	if err := os.WriteFile(path, []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	saved := func() string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	u, err := m.SaveUser(path, "t0", "x1", [][]string{{"i"}})
	if err != nil {
		t.Fatal(err)
	}
	want := mine + "t0 = [\n    { action = \"x1\", keys = [\"i\"] },\n]\n"
	if got := saved(); got != want {
		t.Errorf("saved:\n%s\nwant:\n%s", got, want)
	}
	if u.Key("p0", "i").Action != "x1" || u.Key("p0", "f6").Action != "x3" {
		t.Errorf("the keys do not apply: i %+v, f6 (written F6) %+v", u.Key("p0", "i"), u.Key("p0", "f6"))
	}
	got, err := u.SaveUser(path, "t0", "x1", [][]string{{"a"}})
	if err == nil || !strings.Contains(err.Error(), "key a has two actions in t0: x0, x1") || got != u || saved() != want {
		t.Errorf("a conflict: %v, keymap kept %v:\n%s", err, got == u, saved())
	}
	if _, err := m.SaveUser(path, "t0", "x1", nil); err != nil || saved() != mine+"t0 = [\n]\n" {
		t.Errorf("back to the built-in keys: %v:\n%s", err, saved())
	}
	r, err := m.ResetUser(path)
	if bak, _ := os.ReadFile(path + ".bak"); err != nil || r != m || string(bak) != mine+"t0 = [\n]\n" {
		t.Errorf("reset: %v, .bak %q", err, bak)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("reset: the file is still there")
	}
	if _, err := m.ResetUser(path); err == nil {
		t.Error("a reset without a file: no error")
	}
}

// A key that ends in <letter> is the key before it, after which the
// application reads a letter: Hit says so. It is one key with the key alone
// (a conflict); the old spellings become Bubble Tea's before it too. Only
// <letter> at the end counts: < and ctrl+< are keys of their own.
func TestKeyLetter(t *testing.T) {
	s := Spec{Tables: []string{"t0"}}
	m, err := Parse(`t0 = [
    { action = "x0", keys = ["m<letter>", "ctrl+pgdn<letter>"] },
    { action = "x1", keys = ["'<letter>", "<"] },
    { action = "x2", keys = ["ctrl+<", "<<"] },
]`, s)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		k    string
		want Hit
	}{
		{"m", Hit{"x0", 0, true}},
		{"ctrl+pgdown", Hit{"x0", 1, true}},
		{"'", Hit{"x1", 0, true}},
		{"<", Hit{"x1", 1, false}},
		{"ctrl+<", Hit{"x2", 0, false}},
		{"m<letter>", Hit{}}, // the text is no key press
	} {
		if got := m.Key("t0", c.k); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.k, got, c.want)
		}
	}
	if got := m.Rows("t0")[0].Keys; !slices.Equal(got, []string{"m<letter>", "ctrl+pgdown<letter>"}) {
		t.Errorf("keys %q: want <letter> kept, pgdn as pgdown", got)
	}
	m, err = Parse(`t0 = [{ action = "x0", keys = ["m<letter>"] }, { action = "x1", keys = ["m"] }]`, s)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.Conflicts(), []string{"key m has two actions in t0: x0, x1"}; !slices.Equal(got, want) {
		t.Errorf("m<letter> and m: %q, want %q", got, want)
	}
}

// A key that cannot be a single key press would never match: Problems names
// it in the application's file, WithUser refuses it in a user's.
func TestKeyPress(t *testing.T) {
	s := Spec{Tables: []string{"t0"}}
	good := []string{"a", "F", "<", "+", "?", "日", "ä", "ctrl+<", "ctrl++", "alt+1", "shift+tab", "f12", "pgdown",
		"ctrl+pgdown", "space", "ctrl+shift+alt+up", "m<letter>", "<<letter>", "kp5", "backspace"}
	bad := []string{"/<<>", "Enter", "ctrl+", "foo+a", "ab-c", "<letter>", "a b", ""}
	for _, k := range good {
		m, err := Parse(`t0 = [{ action = "x0", keys = [`+strconv.Quote(k)+`] }]`, s)
		if err != nil {
			t.Fatal(err)
		}
		if p := m.Problems(); len(p) != 0 {
			t.Errorf("%q: problems %q, want none", k, p)
		}
	}
	for _, k := range bad {
		m, err := Parse(`t0 = [{ action = "x0", keys = [`+strconv.Quote(k)+`] }]`, s)
		if err != nil {
			t.Fatal(err)
		}
		if p, want := m.Problems(), "key "+k+" in t0 is no key press"; !slices.Contains(p, want) {
			t.Errorf("%q: problems %q, want %q", k, p, want)
		}
	}
	m := parse(t, file)
	if got, problems := m.WithUser(`t0 = [{ action = "x0", keys = ["/<<>"] }]`); got != m || !slices.Contains(problems, "key /<<> in t0 is no key press") {
		t.Errorf("a user's /<<>: %q, keymap kept %v", problems, got == m)
	}
}
