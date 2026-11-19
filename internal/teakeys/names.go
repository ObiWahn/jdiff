package teakeys

import (
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/BurntSushi/toml"
)

// namesText is names.toml, the one place for how a help shows a key.
//
//go:embed names.toml
var namesText string

// table is names.toml, read; it is part of the program, so a file that does not
// read is a bug that TestNamesFile finds.
var table = mustLoadNames(namesText)

// names is how a help shows the keys of a keymap file: by name, by pattern, and
// the pairs of keys of a two-way row that show once.
type names struct {
	names    map[string]string
	patterns []pattern
	pairs    map[[2]string]string
}

// pattern is a name that matches a regular expression, and how it shows.
type pattern struct {
	re   *regexp.Regexp
	show string
}

// namesFile is names.toml as toml decodes it.
type namesFile struct {
	Names    map[string]string
	Patterns []struct{ Match, Show string }
	Pairs    []struct {
		Keys []string
		Show string
	}
}

func mustLoadNames(text string) *names {
	n, err := loadNames(text)
	if err != nil {
		panic("teakeys: names.toml: " + err.Error())
	}
	return n
}

// loadNames reads text, a names file. An unknown table or field, a name or text
// that is empty, an expression that does not compile, a pair that is not two
// keys and a text, or one given twice is an error.
func loadNames(text string) (*names, error) {
	var f namesFile
	md, err := toml.Decode(text, &f)
	if err != nil {
		return nil, err
	}
	if u := md.Undecoded(); len(u) > 0 {
		return nil, errors.New("unknown " + u[0].String())
	}
	n := &names{names: map[string]string{}, pairs: map[[2]string]string{}}
	for _, name := range slices.Sorted(maps.Keys(f.Names)) {
		if name == "" || f.Names[name] == "" {
			return nil, fmt.Errorf("names: %q = %q: a name and its text are both needed", name, f.Names[name])
		}
		n.names[name] = f.Names[name]
	}
	for i, p := range f.Patterns {
		// The whole key has to match, whatever the expression says: an expression
		// without ^ and $ would find a part first.
		re, err := regexp.Compile("^(?:" + p.Match + ")$")
		if err != nil {
			return nil, fmt.Errorf("patterns %d: %v", i+1, err)
		}
		if p.Match == "" || p.Show == "" {
			return nil, fmt.Errorf("patterns %d: match and show are both needed", i+1)
		}
		n.patterns = append(n.patterns, pattern{re, p.Show})
	}
	for i, p := range f.Pairs {
		if len(p.Keys) != 2 || p.Keys[0] == "" || p.Keys[1] == "" || p.Show == "" {
			return nil, fmt.Errorf("pairs %d: two keys and the text they show are needed", i+1)
		}
		k := [2]string{p.Keys[0], p.Keys[1]}
		if _, ok := n.pairs[k]; ok {
			return nil, fmt.Errorf("pairs %d: %s, %s twice", i+1, k[0], k[1])
		}
		n.pairs[k] = p.Show
	}
	return n, nil
}

// display returns how a help shows key, a name without its modifiers: its name,
// else the first pattern that matches it all, else key as it is.
func (n *names) display(key string) string {
	if d, ok := n.names[key]; ok {
		return d
	}
	for _, p := range n.patterns {
		if loc := p.re.FindStringSubmatchIndex(key); loc != nil {
			return string(p.re.ExpandString(nil, p.show, key, loc))
		}
	}
	return key
}
