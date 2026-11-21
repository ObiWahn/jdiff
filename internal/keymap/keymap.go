// Package keymap binds the keys of an application's pages to actions, read
// from a TOML file, so that the code switches on actions, never on keys.
//
// Which call for which task (Key, View and Missing, Problems, a user's file and
// a dialog that changes keys, the help) is in .claude/usage/keymap.md at the root
// of the repository; the examples next to this package run as tests.
//
// The file has tables of rows, each named in Spec.Tables, and the table help,
// the lines of a help page:
//
//	everywhere = [
//	    { action = "quit", keys = ["q", "ctrl+c"], label = ["quit"], help = "quit" },
//	]
//	list = [
//	    { action = "move", keys = ["j", "k"], help = "move" },
//	    { action = "move", keys = ["down", "up"], help = "move" },
//	]
//	help = [
//	    { heading = "Everywhere" },
//	    { action = "quit" },
//	    { note = "{quit} also closes the popups" },
//	    { heading = "Popups", sub = true },
//	]
//
// A row: action names what the keys do, and several rows may share one; keys
// are the keys, help describes them, label is the word of a status bar by the
// state of the action, setting is what a setting does while on, display shows
// the keys in a help instead of their names (none: the application shows the
// names), hidden = true hides the row from the hints a widget draws, its keys
// still work (the help page comes from the table help, which decides apart).
// A user's file changes only keys, never these words; a row whose keys it
// replaces loses its display, which showed the keys replaced. In help,
// setting and note, {action} stands for the keys of the first row of action,
// {action:1} for those of its second row, so that the words follow the keys a
// user's file sets (WithUser), which changes only keys. {table.action} and
// {table.action:1} take the rows of action in table, for an action that
// stands in several tables; so does a help line with a table:
//
//	{ table = "list", action = "move" }
//
// Tables and actions are named with a-z, 0-9 and _ only, the names a
// placeholder takes (Problems).
//
// Nothing here draws. A file names each key as the UI framework the
// application uses names a key press (Bubble Tea: tea.KeyPressMsg.String(),
// e.g. pgdown, f1, ctrl+pgdown), since Key compares the two as written; the
// only names translated are the old spellings pgdn and F1 … (also after
// modifiers, ctrl+pgdn), which become Bubble Tea's pgdown and f1 … as a file
// is read, so that each key has one name to compare, find twice or write
// (SaveUser). A key that ends in <letter> (m<letter>, '<letter>) is the key
// before it, after which the application reads a letter typed next: Key says
// so in Hit.Letter; only <letter> at the end counts, < and ctrl+< are keys of
// their own. A key that cannot be one key press (a word that is no key's
// name, an unknown modifier) would never match: Problems names it, WithUser
// refuses it. A help showing a key otherwise takes it from the row's display
// or from the framework's helper (teakeys).
package keymap

import (
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// ActionContext is an action as a table lists it: its name, its keys and the
// words that show them (label, help, setting, display). A table may hold
// several of one name, one for each set of keys. The file names it with the key
// action, whatever the field is called.
type ActionContext struct {
	Name    string `toml:"action"`
	Keys    []string
	Label   []string
	Help    string
	Setting string
	Display string
	// Hidden hides the row from the hints and short help a widget draws (teakeys
	// gives its binding no help); its keys still work. Absent: shown.
	Hidden bool
}

// LabelOf returns the word of the status bar in state, "" when there is none.
func (r ActionContext) LabelOf(state int) string {
	if state < len(r.Label) {
		return r.Label[state]
	}
	return ""
}

// HelpLine is a line of the table help: a heading stands alone, one with Sub
// under the heading above it, a note goes on from the line above, an action
// gives its keys and its help: the action of Table, or of the first table
// that has it when Table is empty.
type HelpLine struct {
	Heading, Note, Table, Action string
	Sub                          bool
}

// SharePair says that the actions A and B may share a key on Page: a page of
// Spec.Pages, or a table, which is the page of its own name; "" is every page
// and every table. It is symmetric.
type SharePair struct{ Page, A, B string }

// Spec describes the tables of a file and how keys are looked up in them.
type Spec struct {
	// Tables names the tables, in the order an action is looked up (Action):
	// the first table with the action gives its keys and words.
	Tables []string
	// Pages lists for each page the entries its keys are looked up in, in
	// order, the first that has a key or an action deciding; a page not in
	// Pages looks in the table of its own name. An entry is a table, "t0", or
	// the rows of one action of a table, "t0.x1": a page that takes a key of
	// another table, as a popup that closes on the key of a global action, names
	// that action and not the whole table, so that only it counts on the page
	// (Conflicts, Key, ActionsOn); no application uses it today. A page may list any number of entries; naming a
	// table and one of its actions, or an entry twice, is an error (Parse).
	Pages map[string][]string
	// TwoWay lists the actions whose rows take two keys, one for each way.
	TwoWay []string
	// MayShareKey lists sets of actions that never act together, because the
	// application's state keeps them apart (a list and its input line): an
	// action of one set may share a key with an action of another set, in a
	// table and on a page; two actions of one set, or of none, still conflict
	// (Conflicts). A widget that has such states exports its sets, and the
	// application lists them here.
	MayShareKey [][]string
	// MayShareKeyPairs names the pairs of actions that never act together, one
	// pair at a time and for one page, where MayShareKey names whole sets for
	// every page. Use it when the sets would let through a pair that does act
	// together (two dialogs with the same actions, one where they collide).
	// Either allows a pair; a pair of neither still conflicts (Conflicts). A pair
	// is the application's claim, which the check cannot verify: the application
	// asks the action of the state first (ExampleSpec_MayShareKeyPairs_state).
	MayShareKeyPairs []SharePair
}

// Keymap is a file read with its Spec. Its methods do not change it.
type Keymap struct {
	spec   Spec
	tables map[string][]ActionContext
	help   []HelpLine
}

// helpTable is the table of the help's lines.
const helpTable = "help"

// Parse reads text, a file of the tables of s. A table, a field or an entry of
// a page that s does not name is an error: a table that s lacks, an action
// that the table of an entry "t0.x1" has no row of, a name that is not a-z, 0-9
// and _, a table together with one of its actions in one page, an entry twice.
func Parse(text string, s Spec) (*Keymap, error) {
	for _, page := range slices.Sorted(maps.Keys(s.Pages)) {
		if err := checkPage(page, s); err != nil {
			return nil, err
		}
	}
	var raw map[string]toml.Primitive
	md, err := toml.Decode(text, &raw)
	if err != nil {
		return nil, err
	}
	m := &Keymap{spec: s, tables: map[string][]ActionContext{}}
	for name, p := range raw {
		switch {
		case name == helpTable:
			err = md.PrimitiveDecode(p, &m.help)
		case slices.Contains(s.Tables, name):
			var rows []ActionContext
			err = md.PrimitiveDecode(p, &rows)
			for i := range rows {
				rows[i].Keys = keyNames(rows[i].Keys)
			}
			m.tables[name] = rows
		default:
			err = errors.New("unknown table " + name)
		}
		if err != nil {
			return nil, err
		}
	}
	if u := md.Undecoded(); len(u) > 0 {
		return nil, errors.New("unknown " + u[0].String())
	}
	for _, page := range slices.Sorted(maps.Keys(s.Pages)) {
		for e := range m.pageEntries(page) {
			if e.action != "" && !slices.ContainsFunc(m.tables[e.table], e.has) {
				return nil, fmt.Errorf("page %s: no action %s in table %s", page, e.action, e.table)
			}
		}
	}
	return m, nil
}

// entry is an entry of a page in Spec.Pages: a table, or, with action, the
// rows of that action in it.
type entry struct{ table, action string }

// has reports whether the row r is one the entry takes.
func (e entry) has(r ActionContext) bool { return e.action == "" || r.Name == e.action }

// checkPage returns what is wrong with the entries of page in s, except an
// action the table has no row of, which Parse finds once the tables are read.
func checkPage(page string, s Spec) error {
	var seen []entry
	for _, name := range s.Pages[page] {
		table, action, partial := strings.Cut(name, ".")
		if !slices.Contains(s.Tables, table) {
			return fmt.Errorf("page %s: no table %s", page, table)
		}
		if partial && !isName.MatchString(action) {
			return fmt.Errorf("page %s: %q is a table, or a table and an action as t.x, of a-z, 0-9 and _", page, name)
		}
		e := entry{table, action}
		if slices.Contains(seen, e) {
			return fmt.Errorf("page %s: %s twice", page, name)
		}
		for _, o := range seen {
			if o.table == table && (o.action == "" || action == "") {
				return fmt.Errorf("page %s: the table %s and an action of it: name the table or its actions", page, table)
			}
		}
		seen = append(seen, e)
	}
	return nil
}

// pageEntries returns the entries the keys of page are looked up in, in order:
// those of its entry in Spec.Pages, or, a page not in Pages, the table of its
// own name.
func (m *Keymap) pageEntries(page string) iter.Seq[entry] {
	return func(yield func(entry) bool) {
		names, ok := m.spec.Pages[page]
		if !ok {
			yield(entry{table: page})
			return
		}
		for _, name := range names {
			table, action, _ := strings.Cut(name, ".")
			if !yield(entry{table, action}) {
				return
			}
		}
	}
}

// Actions returns the actions of table, one ActionContext for each row of the
// file.
func (m *Keymap) Actions(table string) []ActionContext { return slices.Clone(m.tables[table]) }

// Tables returns the tables of Spec.Tables, in their order: a dialog that
// lists all rows goes through them.
func (m *Keymap) Tables() []string { return slices.Clone(m.spec.Tables) }

// TwoWay reports whether action is one of Spec.TwoWay, whose rows take two
// keys, one for each way.
func (m *Keymap) TwoWay(action string) bool { return slices.Contains(m.spec.TwoWay, action) }

// Action returns the ActionContext that gives the keys and words of action:
// the first in the first table of Spec.Tables that has it. Without one, it has
// no keys. Use it for the words of an action; a key is looked up by page (Key,
// View).
func (m *Keymap) Action(action string) ActionContext {
	if rows := m.ActionsOf(action); len(rows) > 0 {
		return rows[0]
	}
	return ActionContext{}
}

// ActionsOf returns the rows of action in the first table that has it, in the
// order of Action.
func (m *Keymap) ActionsOf(action string) []ActionContext {
	for _, t := range m.spec.Tables {
		if of := m.ActionsIn(t, action); len(of) > 0 {
			return of
		}
	}
	return nil
}

// ActionsIn returns the rows of action in table, nil when it has none: a widget
// takes its keys from the table its application names.
func (m *Keymap) ActionsIn(table, action string) []ActionContext {
	var of []ActionContext
	for _, r := range m.tables[table] {
		if r.Name == action {
			of = append(of, r)
		}
	}
	return of
}

// ActionsAt returns the rows of action in table, in the first table that has
// it when table is empty.
func (m *Keymap) ActionsAt(table, action string) []ActionContext {
	if table == "" {
		return m.ActionsOf(action)
	}
	return m.ActionsIn(table, action)
}

// ActionsOn returns the rows of action in the first entry of page that has it,
// the entries Key looks keys up in: a table, or an entry "t0.x1" for the
// action x1 only; nil when none has it: a popup shows the keys of its page.
func (m *Keymap) ActionsOn(page, action string) []ActionContext {
	for e := range m.pageEntries(page) {
		if e.action != "" && e.action != action {
			continue
		}
		if of := m.ActionsIn(e.table, action); len(of) > 0 {
			return of
		}
	}
	return nil
}

// KeyMapView is a view of a keymap on one of its pages, what a widget takes
// its keys from: the tables of the page's entry in Spec.Pages, in order, or, a
// page not in Pages, the table of its own name. It is a value: a keymap and a
// page name; it holds no rows, so a changed keymap needs a new view. The zero
// KeyMapView has no keys: a widget given none can say so (Missing).
type KeyMapView struct {
	km   *Keymap
	name string
}

// View returns the view of m on the page called page; without a keymap (nil)
// the zero KeyMapView.
func (m *Keymap) View(page string) KeyMapView {
	if m == nil {
		return KeyMapView{}
	}
	return KeyMapView{m, page}
}

// IsZero reports whether p has no keymap: no keys at all.
func (p KeyMapView) IsZero() bool { return p.km == nil }

// Name returns the name of the page ("" for the zero KeyMapView).
func (p KeyMapView) Name() string { return p.name }

// Actions returns the rows of action on p, in the first table of the page that
// has it (ActionsOn); nil when none has it, and for the zero KeyMapView.
func (p KeyMapView) Actions(action string) []ActionContext {
	if p.km == nil {
		return nil
	}
	return p.km.ActionsOn(p.name, action)
}

// Key returns what key k, named as a key press names it, does on p (Key); no
// action for the zero KeyMapView.
func (p KeyMapView) Key(k string) Hit {
	if p.km == nil {
		return Hit{}
	}
	return p.km.Key(p.name, k)
}

// TwoWay reports whether action is one of Spec.TwoWay (TwoWay); false for the
// zero KeyMapView.
func (p KeyMapView) TwoWay(action string) bool { return p.km != nil && p.km.TwoWay(action) }

// Missing returns the actions that have no row on p, in the order given, all
// of them for the zero KeyMapView: what a widget needs and its page lacks. An
// application checks each page it hands to a widget at startup, and a widget
// checks its own page when it is made.
func (p KeyMapView) Missing(actions ...string) []string {
	var missing []string
	for _, a := range actions {
		if len(p.Actions(a)) == 0 {
			missing = append(missing, a)
		}
	}
	return missing
}

// name is a name of a table or an action.
const name = `[a-z0-9_]+`

// isName matches a name.
var isName = regexp.MustCompile(`^` + name + `$`)

// placeholder matches {action}, {action:n}, {table.action} and
// {table.action:n} in the words of a file.
var placeholder = regexp.MustCompile(`\{(?:(` + name + `)\.)?(` + name + `)(?::([0-9]+))?\}`)

// placeheld returns the row of the placeholder sub matched, false when it
// does not exist.
func (m *Keymap) placeheld(sub []string) (ActionContext, bool) {
	n, _ := strconv.Atoi(sub[3])
	if rows := m.ActionsAt(sub[1], sub[2]); n < len(rows) {
		return rows[n], true
	}
	return ActionContext{}, false
}

// Text returns s with each placeholder replaced by the keys of its row, ""
// for a row that does not exist.
func (m *Keymap) Text(s string) string {
	return m.Replace(s, func(r ActionContext) string { return strings.Join(r.Keys, " ") })
}

// Replace returns s with each placeholder replaced by its row as show shows
// it, "" for a row that does not exist: a help shows the keys otherwise than
// the file names them.
func (m *Keymap) Replace(s string, show func(ActionContext) string) string {
	return placeholder.ReplaceAllStringFunc(s, func(match string) string {
		if r, ok := m.placeheld(placeholder.FindStringSubmatch(match)); ok {
			return show(r)
		}
		return ""
	})
}

// Hit is what a key does: the action of its row, "" for none, and its place
// in the row's keys, which gives the way of a two-way action. Letter is set
// for a key written with <letter> after it (m<letter>): the application reads
// the letter typed next.
type Hit struct {
	Action string
	I      int
	Letter bool
}

// keyLetter ends a key after which the application reads a letter typed next,
// as m<letter>; only at the end, so that < and ctrl+< are keys of their own.
const keyLetter = "<letter>"

// KeyPress returns the key press of a key as a file writes it, without
// <letter>, and whether a letter follows it: what a binding matches.
func KeyPress(name string) (string, bool) { return strings.CutSuffix(name, keyLetter) }

// Key returns what key k, named as a key press names it, does on page: the
// first row with it in the entries of the page decides; an entry "t0.x1" has
// only the rows of x1.
func (m *Keymap) Key(page, k string) Hit {
	for e := range m.pageEntries(page) {
		for _, r := range m.tables[e.table] {
			if !e.has(r) {
				continue
			}
			for i, name := range r.Keys {
				if p, letter := KeyPress(name); p == k {
					return Hit{r.Name, i, letter}
				}
			}
		}
	}
	return Hit{}
}

// FirstKeys returns the first key of each row of table that has keys.
func (m *Keymap) FirstKeys(table string) []string {
	var keys []string
	for _, r := range m.tables[table] {
		if len(r.Keys) > 0 {
			keys = append(keys, r.Keys[0])
		}
	}
	return keys
}

// Line is a line of the help: the line of the table help, the keys of its
// action, nil for a heading or a note, and its words with the placeholders
// replaced: the heading, the note or the help of the action.
type Line struct {
	HelpLine
	Keys []string
	Text string
}

// Lines returns the lines of the help.
func (m *Keymap) Lines() []Line {
	var lines []Line
	for _, h := range m.help {
		l := Line{HelpLine: h}
		switch {
		case h.Heading != "":
			l.Text = h.Heading
		case h.Note != "":
			l.Text = m.Text(h.Note)
		default:
			var r ActionContext
			if rows := m.ActionsAt(h.Table, h.Action); len(rows) > 0 {
				r = rows[0]
			}
			l.Keys, l.Text = r.Keys, m.Text(r.Help)
		}
		lines = append(lines, l)
	}
	return lines
}

// userRow is a row of a user's file, which changes only keys.
type userRow struct {
	Action string
	Keys   []string
}

// isRows reports whether typeName, a TOML type as MetaData.Type names it, is a
// list of rows: name = [...] or [[name]].
func isRows(typeName string) bool {
	return typeName == "Array" || typeName == "ArrayHash"
}

// notRows is the problem of a table of a user's file whose value is no list of rows.
func notRows(table string) string {
	return "table " + table + " is not an array of action/keys pairs"
}

// WithUser returns m with the keys of text, a user's file, and what is wrong
// with it. The rows of an action in a table replace all its rows there,
// keeping their words but not their display, which shows the keys replaced;
// a file with a problem changes nothing, so that a mistake cannot take away
// the keys to quit or get help, also not a row without keys.
func (m *Keymap) WithUser(text string) (*Keymap, []string) {
	var raw map[string]toml.Primitive
	md, err := toml.Decode(text, &raw)
	if err != nil {
		return m, []string{err.Error()}
	}
	var problems []string
	u := map[string][]userRow{}
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		switch {
		case !slices.Contains(m.spec.Tables, name):
			problems = append(problems, "unknown table "+name)
		case !isRows(md.Type(name)):
			problems = append(problems, notRows(name))
		default:
			var rows []userRow
			if err := md.PrimitiveDecode(raw[name], &rows); err != nil {
				return m, []string{err.Error()}
			}
			for i := range rows {
				rows[i].Keys = keyNames(rows[i].Keys)
			}
			u[name] = rows
		}
	}
	for _, k := range md.Undecoded() {
		// the fields of a table that is not read are no news after its own problem
		if _, read := u[k[0]]; read {
			problems = append(problems, "unknown "+k.String())
		}
	}
	merged, more := m.withRows(u)
	if problems = append(problems, more...); len(problems) > 0 {
		return m, problems
	}
	return merged, nil
}

// withRows returns m with the rows of u, a user's rows by table, and what is
// wrong with them; the keymap it returns is only good when there is no problem.
// It holds what WithUser and SaveUser's fresh start have in common.
func (m *Keymap) withRows(u map[string][]userRow) (*Keymap, []string) {
	var problems []string
	merged := &Keymap{spec: m.spec, tables: maps.Clone(m.tables), help: m.help}
	for _, t := range m.spec.Tables {
		rows := m.tables[t]
		for _, r := range u[t] {
			switch {
			case !slices.ContainsFunc(rows, func(b ActionContext) bool { return b.Name == r.Action }):
				problems = append(problems, "no action "+r.Action+" in "+t)
			case len(r.Keys) == 0:
				problems = append(problems, r.Action+" in "+t+" has no keys")
			case len(noKeyPresses(t, r.Keys)) > 0:
				problems = append(problems, noKeyPresses(t, r.Keys)...)
			case slices.Contains(m.spec.TwoWay, r.Action) && len(r.Keys) != 2:
				problems = append(problems, r.Action+" in "+t+" takes two keys, one each way")
			}
		}
		if len(u[t]) > 0 {
			merged.tables[t] = replaceKeys(rows, u[t])
		}
	}
	return merged, append(problems, merged.Conflicts()...)
}

// replaceKeys returns rows with the rows of each action of user in place of
// its rows: the first where the first was, with the words of the row it
// replaces, without its display; rows of user beyond them have none.
func replaceKeys(rows []ActionContext, user []userRow) []ActionContext {
	var out []ActionContext
	done := map[string]bool{}
	for _, r := range rows {
		if !slices.ContainsFunc(user, func(u userRow) bool { return u.Action == r.Name }) {
			out = append(out, r)
			continue
		}
		if done[r.Name] {
			continue
		}
		done[r.Name] = true
		var old []ActionContext
		for _, o := range rows {
			if o.Name == r.Name {
				old = append(old, o)
			}
		}
		i := 0
		for _, u := range user {
			if u.Action != r.Name {
				continue
			}
			row := ActionContext{Name: u.Action}
			if i < len(old) {
				row = old[i]
			}
			row.Keys, row.Display = u.Keys, ""
			out = append(out, row)
			i++
		}
	}
	return out
}

// Load returns m with the keys of the user's file at path, as WithUser; a
// file that does not exist is no problem and changes nothing.
func (m *Keymap) Load(path string) (*Keymap, []string) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, []string{err.Error()}
	}
	return m.WithUser(string(data))
}

// Conflicts returns the keys with two actions in one table, and the keys that
// rows of two tables of a page bind to different actions, so that the first
// table's action hides the other's on that page. Two actions of different sets
// of Spec.MayShareKey, or a pair of Spec.MayShareKeyPairs for the page or table,
// may share a key.
func (m *Keymap) Conflicts() []string {
	var problems []string
	for _, t := range m.spec.Tables {
		actions := map[string]string{}
		for _, r := range m.tables[t] {
			for _, k := range r.Keys {
				k, _ = KeyPress(k) // m<letter> and m are one key press
				if a, ok := actions[k]; ok && a != r.Name && !m.mayShareKey(t, a, r.Name) {
					problems = append(problems, "key "+k+" has two actions in "+t+": "+a+", "+r.Name)
				}
				actions[k] = r.Name
			}
		}
	}
	for _, page := range slices.Sorted(maps.Keys(m.spec.Pages)) {
		problems = append(problems, m.pageConflicts(page)...)
	}
	return problems
}

// holder is an action that binds a key in a table.
type holder struct{ action, table string }

// pageConflicts returns the keys of page that rows of two of its tables bind
// to different actions; those of one table are Conflicts' of the table. Of an
// entry "t0.x1" only the rows of x1 count.
func (m *Keymap) pageConflicts(page string) []string {
	var problems []string
	held := map[string][]holder{}
	for e := range m.pageEntries(page) {
		t := e.table
		for _, r := range m.tables[t] {
			if !e.has(r) {
				continue
			}
			for _, k := range r.Keys {
				k, _ = KeyPress(k)
				for _, h := range held[k] {
					if h.table == t || h.action == r.Name || m.mayShareKey(page, h.action, r.Name) {
						continue
					}
					p := "key " + k + " has two actions on page " + page + ": " + h.action + " (" + h.table + "), " + r.Name + " (" + t + ")"
					if !slices.Contains(problems, p) {
						problems = append(problems, p)
					}
				}
				held[k] = append(held[k], holder{r.Name, t})
			}
		}
	}
	return problems
}

// mayShareKey reports whether a and b may share a key in scope, a page or a
// table: they are in different sets of Spec.MayShareKey, or
// Spec.MayShareKeyPairs names them for scope or for every scope.
func (m *Keymap) mayShareKey(scope, a, b string) bool {
	for _, p := range m.spec.MayShareKeyPairs {
		if (p.Page == "" || p.Page == scope) && (p.A == a && p.B == b || p.A == b && p.B == a) {
			return true
		}
	}
	for i, set := range m.spec.MayShareKey {
		if !slices.Contains(set, a) {
			continue
		}
		for j, other := range m.spec.MayShareKey {
			if i != j && slices.Contains(other, b) {
				return true
			}
		}
	}
	return false
}

// tablesOf returns the tables with a row of action, in the order of
// Spec.Tables.
func (m *Keymap) tablesOf(action string) []string {
	var of []string
	for _, t := range m.spec.Tables {
		if len(m.ActionsIn(t, action)) > 0 {
			of = append(of, t)
		}
	}
	return of
}

// Problems returns what is wrong with m: the Conflicts (in a table, and on a
// page), a table or an action
// whose name a placeholder cannot take, a line of the help
// with an action that has no help, a placeholder without its row, a line of
// the help or a placeholder without a table for an action in several tables,
// whose keys a user's file may make differ, a pair of Spec.MayShareKeyPairs
// that names an action no table has or a page that is none. An application checks its own
// file with it in a test, and adds its own checks.
func (m *Keymap) Problems() []string {
	problems := m.Conflicts()
	for _, t := range m.spec.Tables {
		for _, r := range m.tables[t] {
			problems = append(problems, noKeyPresses(t, r.Keys)...)
		}
	}
	named := map[string]bool{}
	for _, t := range m.spec.Tables {
		if !isName.MatchString(t) {
			problems = append(problems, "table "+t+": a name is a-z, 0-9 and _")
		}
		for _, r := range m.tables[t] {
			if !named[r.Name] && !isName.MatchString(r.Name) {
				problems = append(problems, "action "+r.Name+": a name is a-z, 0-9 and _")
			}
			named[r.Name] = true
		}
	}
	for _, h := range m.help {
		if h.Action == "" {
			continue
		}
		if of := m.tablesOf(h.Action); h.Table == "" && len(of) > 1 {
			problems = append(problems, "the help's action "+h.Action+" is in several tables: "+strings.Join(of, ", "))
		}
		if rows := m.ActionsAt(h.Table, h.Action); len(rows) == 0 || rows[0].Help == "" {
			name := h.Action
			if h.Table != "" {
				name = h.Table + "." + name
			}
			problems = append(problems, "the help's action "+name+" has no help")
		}
	}
	for _, p := range m.spec.MayShareKeyPairs {
		for _, a := range []string{p.A, p.B} {
			if len(m.tablesOf(a)) == 0 {
				problems = append(problems, "MayShareKeyPairs names the action "+a+", which no table has")
			}
		}
		if _, page := m.spec.Pages[p.Page]; p.Page != "" && !page && !slices.Contains(m.spec.Tables, p.Page) {
			problems = append(problems, "MayShareKeyPairs names the page "+p.Page+", which is no page or table")
		}
	}
	var words []string
	for _, t := range m.spec.Tables {
		for _, r := range m.tables[t] {
			words = append(words, r.Help, r.Setting)
		}
	}
	for _, h := range m.help {
		words = append(words, h.Note)
	}
	for _, w := range words {
		for _, sub := range placeholder.FindAllStringSubmatch(w, -1) {
			if _, ok := m.placeheld(sub); !ok {
				problems = append(problems, "placeholder "+sub[0]+" has no row")
			}
			if of := m.tablesOf(sub[2]); sub[1] == "" && len(of) > 1 {
				problems = append(problems, "placeholder "+sub[0]+" is in several tables: "+strings.Join(of, ", "))
			}
		}
	}
	return problems
}

// keyNames returns keys with the old spellings pgdn and F1 … as Bubble Tea
// names them, pgdown and f1 …, also after modifiers; the rest as written.
func keyNames(keys []string) []string {
	out := slices.Clone(keys)
	for i, k := range out {
		k, letter := KeyPress(k)
		mods, base := splitMods(k)
		switch {
		case base == "pgdn":
			base = "pgdown"
		case len(base) > 1 && base[0] == 'F' && strings.Trim(base[1:], "0123456789") == "":
			base = "f" + base[1:]
		}
		out[i] = mods + base
		if letter {
			out[i] += keyLetter
		}
	}
	return out
}

// splitMods returns the modifiers of key k with their last +, and the key
// itself; a key + stays whole (ctrl++).
func splitMods(k string) (mods, base string) {
	cut := strings.LastIndex(k[:max(len(k)-1, 0)], "+") + 1
	return k[:cut], k[cut:]
}

// modifiers are those a key press names before its key, joined by +.
var modifiers = []string{"ctrl", "alt", "shift", "meta", "hyper", "super"}

// keyWord matches a key a key press names with a word: pgdown, f12, space, kp5.
var keyWord = regexp.MustCompile(`^[a-z][a-z0-9_]+$`)

// noKeyPresses returns a problem for each of keys, those of a row of table,
// that cannot be a single key press, so that it would never match: one
// character or a word of a-z, 0-9 and _ (Bubble Tea's names), after known
// modifiers, then <letter> or nothing.
func noKeyPresses(table string, keys []string) []string {
	var problems []string
	for _, name := range keys {
		k, _ := KeyPress(name)
		mods, base := splitMods(k)
		ok := utf8.RuneCountInString(base) == 1 || keyWord.MatchString(base)
		for _, mod := range strings.Split(strings.TrimSuffix(mods, "+"), "+") {
			ok = ok && (mods == "" || slices.Contains(modifiers, mod))
		}
		if !ok {
			problems = append(problems, "key "+name+" in "+table+" is no key press")
		}
	}
	return problems
}
