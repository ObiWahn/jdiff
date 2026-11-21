package keymap

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Dropped is what SaveUser could not keep of a user's file when it replaced
// the file: the rows of Action in Table, with the Reason. Action is "" for a
// whole table, or for a field no row has, Table the name of the table or of
// what is none; both are "" for a file that does not read.
type Dropped struct {
	Table, Action, Reason string
}

// String says what was dropped and why, in a line.
func (d Dropped) String() string {
	switch {
	case d.Action != "":
		return "dropped " + d.Action + " in " + d.Table + ": " + d.Reason
	case d.Table != "":
		return "dropped " + d.Table + ": " + d.Reason
	}
	return "dropped the file's text: " + d.Reason
}

// ReplacedError is what SaveUser returns, next to the keys that apply, when it
// replaced a user's file that had a problem: the change is saved, with every
// action of the old file that is good with it. Backup is where the old file
// is now, Dropped what could not be kept. Find it with errors.As; an
// application that shows the error of SaveUser as a failure shows a save that
// worked as one.
type ReplacedError struct {
	Backup  string
	Dropped []Dropped
}

// Error is a first line that names the backup, then a line for each dropped.
func (e *ReplacedError) Error() string {
	lines := []string{"the file had a problem and was replaced; the old one is " + e.Backup}
	for _, d := range e.Dropped {
		lines = append(lines, d.String())
	}
	return strings.Join(lines, "\n")
}

// group is the rows of one action in one table of a user's file, with the keys
// as written.
type group struct {
	table, action string
	rows          []userRow
}

// replaceUser is SaveUser when the file at path, old, cannot take the change
// in place: it writes the change together with the actions of old that are
// good with it, after a copy of old under a free name, and returns the keys
// that apply with a *ReplacedError. A change that is wrong itself writes
// nothing and moves nothing.
func (m *Keymap) replaceUser(path, old, table, action string, rows [][]string) (*Keymap, error) {
	text, dropped, err := m.startAfresh(old, table, action, rows)
	if err != nil {
		return m, err
	}
	merged, problems := m.WithUser(text)
	if len(problems) > 0 {
		return m, errors.New(strings.Join(problems, "; "))
	}
	e := &ReplacedError{Backup: freeBackup(path), Dropped: dropped}
	if err := writeFile(e.Backup, []byte(old)); err != nil {
		return m, err
	}
	if err := writeFile(path, []byte(text)); err != nil {
		return m, err
	}
	return merged, e
}

// startAfresh returns the text of a user's file with the rows of the change
// first and then every action of old that is good with it, one at a time in
// the order of the file, and what it dropped. It is slow, a check for each
// action; it runs for a change the user made, not at start.
func (m *Keymap) startAfresh(old, table, action string, rows [][]string) (string, []Dropped, error) {
	if !slices.Contains(m.spec.Tables, table) {
		return "", nil, errors.New("unknown table " + table)
	}
	change := group{table: table, action: action}
	for _, keys := range rows {
		change.rows = append(change.rows, userRow{action, keys})
	}
	var kept []group
	if len(change.rows) > 0 {
		kept = append(kept, change)
	}
	if _, problems := m.withRows(normalRows(kept)); len(problems) > 0 {
		return "", nil, errors.New(strings.Join(problems, "; "))
	}
	olds, dropped := m.readGroups(old)
	isChange := func(g group) bool { return g.table == table && g.action == action }
	for _, g := range olds {
		if isChange(g) {
			continue
		}
		if _, problems := m.withRows(normalRows(append(slices.Clone(kept), g))); len(problems) > 0 {
			dropped = append(dropped, Dropped{g.table, g.action, strings.Join(problems, "; ")})
			continue
		}
		kept = append(kept, g)
	}
	// The order of the old file, the change where its action stood, else last in its table.
	var out []group
	placed := len(change.rows) == 0
	for _, t := range m.spec.Tables {
		for _, g := range olds {
			switch {
			case g.table != t:
			case isChange(g):
				if len(change.rows) > 0 {
					out = append(out, change)
				}
				placed = true
			case slices.ContainsFunc(kept, func(k group) bool { return k.table == g.table && k.action == g.action }):
				out = append(out, g)
			}
		}
		if t == table && !placed {
			out = append(out, change)
			placed = true
		}
	}
	return groupsText(out), dropped, nil
}

// readGroups returns the actions of text, a user's file, by table in file order,
// with what it cannot read: a name that is no table, a table that is no list
// or does not decode, a field no row has, a file that does not read at all.
func (m *Keymap) readGroups(text string) ([]group, []Dropped) {
	var raw map[string]toml.Primitive
	md, err := toml.Decode(text, &raw)
	if err != nil {
		return nil, []Dropped{{Reason: err.Error()}}
	}
	var groups []group
	var dropped []Dropped
	read := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		if !slices.Contains(m.spec.Tables, name) {
			dropped = append(dropped, Dropped{Table: name, Reason: "unknown table " + name})
			continue
		}
		if !isRows(md.Type(name)) {
			dropped = append(dropped, Dropped{Table: name, Reason: notRows(name)})
			continue
		}
		var rows []userRow
		if err := md.PrimitiveDecode(raw[name], &rows); err != nil {
			dropped = append(dropped, Dropped{Table: name, Reason: err.Error()})
			continue
		}
		read[name] = true
		for _, r := range rows {
			if i := slices.IndexFunc(groups, func(g group) bool { return g.table == name && g.action == r.Action }); i >= 0 {
				groups[i].rows = append(groups[i].rows, r)
			} else {
				groups = append(groups, group{name, r.Action, []userRow{r}})
			}
		}
	}
	for _, k := range md.Undecoded() {
		if read[k[0]] {
			dropped = append(dropped, Dropped{Table: k[0], Reason: "unknown " + k.String()})
		}
	}
	return groups, dropped
}

// normalRows returns the rows of groups by table, with the keys named as
// WithUser reads them.
func normalRows(groups []group) map[string][]userRow {
	u := map[string][]userRow{}
	for _, g := range groups {
		for _, r := range g.rows {
			u[g.table] = append(u[g.table], userRow{r.Action, keyNames(r.Keys)})
		}
	}
	return u
}

// groupsText returns groups, which stand by table, as a user's file: a name = [...]
// for each table.
func groupsText(groups []group) string {
	var b strings.Builder
	for i := 0; i < len(groups); {
		table := groups[i].table
		b.WriteString(table + " = [\n")
		for ; i < len(groups) && groups[i].table == table; i++ {
			for _, r := range groups[i].rows {
				b.WriteString("    " + inlineRow(r.Action, r.Keys) + ",\n")
			}
		}
		b.WriteString("]\n")
	}
	return b.String()
}

// freeBackup returns the first of path.bak, path.bak.1, path.bak.2 … that is
// no file: a backup is never overwritten.
func freeBackup(path string) string {
	name := path + ".bak"
	for i := 1; ; i++ {
		if _, err := os.Lstat(name); err != nil {
			return name
		}
		name = path + ".bak." + strconv.Itoa(i)
	}
}
