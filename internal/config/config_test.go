package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"jdiff/internal/keymap"
	"jdiff/internal/keys"
	"jdiff/internal/settings"
	"jdiff/internal/theme"
)

// writeFiles writes name → content below a new directory and returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoadWithoutFiles(t *testing.T) {
	c, err := Load(t.TempDir(), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Settings != settings.Default() || c.Warning() != "" {
		t.Errorf("settings %+v, warning %q", c.Settings, c.Warning())
	}
}

func TestStateOverridesMain(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"main.toml":  "context = 5\nflow = true\nside_by_side = false\nshow_whitespaces = false\n",
		"state.toml": "flow = false\nshow_whitespaces = true\n",
	})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	s := c.Settings
	if s.Context != 5 || s.Flow || s.SideBySide || !s.ShowWhitespaces || !s.Preview {
		t.Errorf("settings %+v: want context 5 and side_by_side off from main, flow off and "+
			"show_whitespaces on from state, preview on by default", s)
	}
}

func TestUnknownKeys(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"main.toml":  "contxt = 5\n",
		"state.toml": "context = 9\n", // not a toggle
	})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	w := c.Warning()
	if c.Settings.Context != 3 || !strings.Contains(w, "main.toml: unknown contxt") ||
		!strings.Contains(w, "state.toml: unknown context") {
		t.Errorf("context %d, warning %q", c.Settings.Context, w)
	}
}

// The user's keybindings.toml changes the keys; a problem with it is a
// warning, and the built-in keys stay.
func TestUserKeys(t *testing.T) {
	c, err := Load(writeFiles(t, map[string]string{"keybindings.toml": `everywhere = [{ action = "settings", keys = ["O"] }]`}), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Keys.Action("settings").Keys[0] != "O" || c.Warning() != "" {
		t.Errorf("keys %q, warning %q", c.Keys.Action("settings").Keys, c.Warning())
	}
	c, err = Load(writeFiles(t, map[string]string{"keybindings.toml": `everywhere = [{ action = "x0", keys = ["x"] }]`}), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if w := c.Warning(); !strings.Contains(w, "keybindings.toml: no action x0 in everywhere; the built-in keys are used") {
		t.Errorf("warning %q", w)
	}
	if c.Keys != keys.Builtin() {
		t.Errorf("the keys are not the built-in ones: %q", c.Keys.Action("settings").Keys)
	}
}

func TestParseError(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.toml": "context = 3\nflow = \n"})
	_, err := Load(dir, nil, "", "")
	if err == nil || !strings.Contains(err.Error(), "main.toml") || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("err = %v, want main.toml and line 2", err)
	}
}

func TestThemeFileOverDefaults(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"main.toml":          `theme = "desert"`,
		"themes/desert.toml": "minus-style = \"yellow\"\nanchor-style = \"cyan\"\n",
	})
	git := theme.Config{"delta.minus-style": "blue", "delta.plus-style": "magenta"}
	c, err := Load(dir, git, "", "")
	if err != nil {
		t.Fatal(err)
	}
	// The git config is a theme of its own: the theme file falls back to
	// the defaults.
	th := c.Theme
	if th.Minus.GetForeground() != lipgloss.Color("3") || th.Plus.GetForeground() != lipgloss.Color("2") ||
		th.Anchor.GetForeground() != lipgloss.Color("6") {
		t.Errorf("minus %v plus %v anchor %v, want the theme's yellow, the default green, the theme's cyan",
			th.Minus.GetForeground(), th.Plus.GetForeground(), th.Anchor.GetForeground())
	}
}

func TestThemeSelection(t *testing.T) {
	git := theme.Config{"delta.minus-style": "blue", "delta.features": "dark", "delta.dark.plus-style": "magenta",
		"delta.light.plus-style": "cyan"}
	for _, tt := range []struct {
		main, env, flag string
		minus, plus     string
	}{
		{"", "", "", "4", "5"},                      // no name: delta's git config
		{`theme = "delta"`, "", "", "4", "5"},       // by name
		{`theme = "default"`, "", "", "1", "2"},     // jdiff's defaults
		{"", "light", "", "4", "6"},                 // DELTA_FEATURES replaces delta.features
		{"", "", "light", "4", "6"},                 // so does --features
		{`theme = "desert"`, "light", "", "3", "2"}, // features only apply to delta's theme
	} {
		dir := writeFiles(t, map[string]string{"main.toml": tt.main, "themes/desert.toml": `minus-style = "yellow"`})
		c, err := Load(dir, git, tt.env, tt.flag)
		if err != nil {
			t.Fatal(err)
		}
		if fg := c.Theme.Minus.GetForeground(); fg != lipgloss.Color(tt.minus) {
			t.Errorf("%q env %q flag %q: minus %v, want %v", tt.main, tt.env, tt.flag, fg, tt.minus)
		}
		if fg := c.Theme.Plus.GetForeground(); fg != lipgloss.Color(tt.plus) {
			t.Errorf("%q env %q flag %q: plus %v, want %v", tt.main, tt.env, tt.flag, fg, tt.plus)
		}
	}
}

func TestThemeFileColorsAndWarnings(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"main.toml": `theme = "desert"`,
		"themes/desert.toml": "minus-style = \"Sand bold\"\nplus-style = \"nope\"\nminus-styel = \"red\"\n" +
			"features = \"dark\"\n[colors]\nSand = \"#c2b280\"\n",
	})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if fg := c.Theme.Minus.GetForeground(); fg != lipgloss.Color("#c2b280") || !c.Theme.Minus.GetBold() {
		t.Errorf("minus %v, want the named color sand, bold", fg)
	}
	w := c.Warning()
	for _, want := range []string{`desert.toml: plus-style: style "nope"`, "desert.toml: unknown features, minus-styel"} {
		if !strings.Contains(w, want) {
			t.Errorf("warning %q lacks %q", w, want)
		}
	}
	if fg := c.Theme.Plus.GetForeground(); fg != lipgloss.Color("2") {
		t.Errorf("invalid plus-style: %v, want the default green", fg)
	}
}

func TestThemeFiles(t *testing.T) {
	files := map[string]string{
		"themes/desert.toml": `minus-style = "yellow"`,
		"themes/broken.toml": "minus-style = ",
		"themes/delta.toml":  `minus-style = "cyan"`,
		"themes/other.toml":  "bogus = 1\n",
	}
	c, err := Load(writeFiles(t, files), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, sp := range c.Themes {
		names = append(names, sp.Name)
	}
	if got := strings.Join(names, " "); got != "default delta desert other" {
		t.Errorf("themes %q, want default delta desert other", got)
	}
	w := c.Warning()
	if !strings.Contains(w, "broken.toml") || !strings.Contains(w, `delta.toml: "delta" is a built-in theme`) ||
		strings.Contains(w, "bogus") {
		t.Errorf("warning %q: want the broken file and the reserved name, not other.toml's unknown key", w)
	}
	if fg := c.Theme.Minus.GetForeground(); fg != lipgloss.Color("1") {
		t.Errorf("minus %v, want delta's (here the default) red, not delta.toml's", fg)
	}

	files["main.toml"] = `theme = "broken"`
	if _, err := Load(writeFiles(t, files), nil, "", ""); err == nil || !strings.Contains(err.Error(), "broken.toml") {
		t.Errorf("selected broken theme: err %v, want broken.toml", err)
	}
}

func TestMissingTheme(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.toml": `theme = "nope"`})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if w := c.Warning(); !strings.Contains(w, `theme "nope": no file`) {
		t.Errorf("warning %q", w)
	}
}

func TestSaveState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "jdiff") // created by SaveState
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	c.Settings.Flow, c.Settings.Preview, c.Settings.Context = true, false, 7
	c.Settings.FullMessages = false
	if err := c.SaveState(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "state.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); !strings.Contains(s, "flow = true") || !strings.Contains(s, "full_messages = false") ||
		strings.Contains(s, "context") {
		t.Errorf("state.toml:\n%s", s)
	}
	c, err = Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !c.Settings.Flow || c.Settings.Preview || c.Settings.FullMessages || c.Settings.Context != 3 {
		t.Errorf("reloaded %+v, want flow on, preview off, short messages, context default", c.Settings)
	}
	if Default().SaveState() != nil {
		t.Errorf("SaveState without a directory should do nothing")
	}
}

// The flags turn the untracked files on and ask for auto reload for the run
// only: SaveState keeps the values of the files, until a key ends the flag.
func TestFlagsNotSaved(t *testing.T) {
	dir := writeFiles(t, map[string]string{"state.toml": "flow = true\n"})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	c.SetFlags(Flags{Untracked: true, AutoReload: true})
	if !c.Settings.Untracked || c.Settings.AutoReload {
		t.Errorf("flags: untracked %v, auto reload saved %v; want on, off", c.Settings.Untracked, c.Settings.AutoReload)
	}
	if err := c.SaveState(); err != nil {
		t.Fatal(err)
	}
	if c, err = Load(dir, nil, "", ""); err != nil || c.Settings.Untracked || c.Settings.AutoReload || !c.Settings.Flow {
		t.Errorf("saved with flags: untracked %v, auto reload %v, flow %v, %v", c.Settings.Untracked, c.Settings.AutoReload, c.Settings.Flow, err)
	}
	c.SetFlags(Flags{Untracked: true})
	c.Flags.Untracked = false // a key switched it, on again
	if err := c.SaveState(); err != nil {
		t.Fatal(err)
	}
	if c, err = Load(dir, nil, "", ""); err != nil || !c.Settings.Untracked {
		t.Errorf("switched by key: untracked %v, %v", c.Settings.Untracked, err)
	}
}

// The untracked files and auto reload are kept in state.toml, and main.toml
// may turn them on.
func TestUntrackedAutoReloadSaved(t *testing.T) {
	dir := writeFiles(t, map[string]string{"state.toml": "untracked = true\nauto_reload = true\n"})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !c.Settings.Untracked || !c.Settings.AutoReload || c.AutoReload || c.Warning() != "" {
		t.Errorf("untracked %v, auto reload %v (now %v), warning %q; want on, on (off), none",
			c.Settings.Untracked, c.Settings.AutoReload, c.AutoReload, c.Warning())
	}
	c.Settings.Untracked, c.Settings.AutoReload = false, false
	if err := c.SaveState(); err != nil {
		t.Fatal(err)
	}
	if c, err = Load(dir, nil, "", ""); err != nil || c.Settings.Untracked || c.Settings.AutoReload {
		t.Errorf("saved off: untracked %v, auto reload %v, %v", c.Settings.Untracked, c.Settings.AutoReload, err)
	}
	dir = writeFiles(t, map[string]string{"main.toml": "untracked = true\n"})
	if c, err = Load(dir, nil, "", ""); err != nil || !c.Settings.Untracked {
		t.Errorf("main.toml: untracked %v, %v", c.Settings.Untracked, err)
	}
}

func TestDir(t *testing.T) {
	// Absolute paths of the system: /xdg is not absolute on Windows.
	xdg, home := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if dir, err := Dir(); err != nil || dir != filepath.Join(xdg, "jdiff") {
		t.Errorf("Dir() = %q, %v with XDG_CONFIG_HOME", dir, err)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // the home of os.UserHomeDir on Windows
	if dir, err := Dir(); err != nil || dir != filepath.Join(home, ".config", "jdiff") {
		t.Errorf("Dir() = %q, %v without XDG_CONFIG_HOME", dir, err)
	}
}

func TestWatchInterval(t *testing.T) {
	for _, tt := range []struct {
		main    string
		want    float64
		warning string
	}{
		{"", 1, ""},
		{"watch_interval = 0.25", 0.25, ""},
		{"watch_interval = 0", 0, ""},
		{"watch_interval = -2", 0, "watch_interval -2 is negative"},
	} {
		c, err := Load(writeFiles(t, map[string]string{"main.toml": tt.main}), nil, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if w := c.Warning(); c.Settings.WatchInterval != tt.want || (tt.warning == "") != (w == "") ||
			!strings.Contains(w, tt.warning) {
			t.Errorf("%q: interval %v, warning %q; want %v and %q", tt.main, c.Settings.WatchInterval, w, tt.want, tt.warning)
		}
	}
}

// inotify_max_dirs is a toggle: main.toml sets it, state.toml over it, as
// the settings popup saves it.
func TestInotifyMaxDirs(t *testing.T) {
	for _, tt := range []struct {
		main, state string
		want        int
		warning     string
	}{
		{"", "", 100, ""},
		{"inotify_max_dirs = 20", "", 20, ""},
		{"inotify_max_dirs = 0", "", 0, ""},
		{"inotify_max_dirs = 20", "inotify_max_dirs = 300", 300, ""},
		{"inotify_max_dirs = -1", "", 0, "inotify_max_dirs -1 is negative"},
		{"", "inotify_max_dirs = -1", 0, "inotify_max_dirs -1 is negative"},
	} {
		c, err := Load(writeFiles(t, map[string]string{"main.toml": tt.main, "state.toml": tt.state}), nil, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if w := c.Warning(); c.Settings.InotifyMaxDirs != tt.want || (tt.warning == "") != (w == "") ||
			!strings.Contains(w, tt.warning) {
			t.Errorf("%q, %q: max dirs %v, warning %q; want %v and %q", tt.main, tt.state, c.Settings.InotifyMaxDirs, w, tt.want, tt.warning)
		}
	}
}

// The default watch_ignore matches editors' files beside the one saved, not
// the files themselves; main.toml replaces it, [] with none, and a pattern
// that is no regular expression is left out with a warning.
func TestWatchIgnore(t *testing.T) {
	c := Default()
	for _, rel := range []string{".x.swp", "d/.x.swx", "x~", ".#x", "d/.#x", "#x#", "d/#x#", "4913", "d/4913", "x.tmp"} {
		if !c.WatchIgnored(rel) {
			t.Errorf("default: %s not ignored", rel)
		}
	}
	for _, rel := range []string{"x", "x.go", "swp.go", "d/x.go", "d/", "a#b", "49130", "x#", "d#/x"} {
		if c.WatchIgnored(rel) {
			t.Errorf("default: %s ignored", rel)
		}
	}
	c, err := Load(writeFiles(t, map[string]string{"main.toml": "watch_ignore = []\n"}), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if c.WatchIgnored(".x.swp") {
		t.Error("watch_ignore = []: .x.swp ignored")
	}
	c, err = Load(writeFiles(t, map[string]string{"main.toml": `watch_ignore = ['^vendor/$', '(', 'x$']` + "\n"}), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if w := c.Warning(); !strings.Contains(w, `watch_ignore "(" is not a regular expression`) {
		t.Errorf("warning %q", w)
	}
	for rel, want := range map[string]bool{"vendor/": true, "src/vendor/": false, "vendor.go": false, "a/x": true, ".x.swp": false} {
		if got := c.WatchIgnored(rel); got != want {
			t.Errorf("%s: ignored %v, want %v", rel, got, want)
		}
	}
}

// ignored_hide hides the directories of common tools by default, at any
// depth; a pattern that is no regular expression is left out with a warning,
// and one of the wrong type is an error of main.toml: neither stops with a
// panic.
func TestIgnoredHide(t *testing.T) {
	for rel, want := range map[string]bool{"node_modules/": true, "d/node_modules/": true, ".venv/": true, "a/__pycache__/": true,
		"build/": false, "node_modules": false, "x0.venv/": false} {
		if got := Default().IgnoredHidden(rel); got != want {
			t.Errorf("default %q: hidden %v, want %v", rel, got, want)
		}
	}
	c, err := Load(writeFiles(t, map[string]string{"main.toml": `ignored_hide = ['^node_modules/$', '(', '[z-a]', '\.o$']` + "\n"}), nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`ignored_hide "("`, `ignored_hide "[z-a]"`} {
		if w := c.Warning(); !strings.Contains(w, bad+" is not a regular expression") {
			t.Errorf("warning %q lacks %s", w, bad)
		}
	}
	for rel, want := range map[string]bool{"node_modules/": true, "a/node_modules/": false, "x0.o": true, "x0.go": false, "": false} {
		if got := c.IgnoredHidden(rel); got != want {
			t.Errorf("%q: hidden %v, want %v", rel, got, want)
		}
	}
	for _, main := range []string{"ignored_hide = 'x0'\n", "ignored_hide = [1]\n", "ignored_hide = [\n"} {
		if _, err := Load(writeFiles(t, map[string]string{"main.toml": main}), nil, "", ""); err == nil {
			t.Errorf("%q: no error", main)
		}
	}
}

// ignored_hide is a toggle: state.toml wins over main.toml, and SaveState
// writes it one pattern per line, as literal strings where they can be; it
// reads back the same, also empty, which hides nothing.
func TestIgnoredHideSaved(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"main.toml":  "ignored_hide = ['^x0/$']\n",
		"state.toml": "ignored_hide = ['^x1/$']\n",
	})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !c.IgnoredHidden("x1/") || c.IgnoredHidden("x0/") {
		t.Errorf("state.toml does not win: %q", c.IgnoredHide)
	}
	for _, list := range [][]string{{`(^|/)\.venv/$`, `it's`, "tab\tx", `"q"`}, {}} {
		c.IgnoredHide = list
		if err := c.SaveState(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "state.toml"))
		if err != nil {
			t.Fatal(err)
		}
		if len(list) > 0 && !strings.Contains(string(data), "ignored_hide = [\n    '(^|/)\\.venv/$',\n") {
			t.Errorf("not one per line, literal:\n%s", data)
		}
		again, err := Load(dir, nil, "", "")
		if err != nil {
			t.Fatalf("%q: %v\n%s", list, err, data)
		}
		if !slices.Equal(again.IgnoredHide, list) {
			t.Errorf("read back %q, want %q:\n%s", again.IgnoredHide, list, data)
		}
	}
	if c, err = Load(dir, nil, "", ""); err != nil || c.IgnoredHidden("node_modules/") {
		t.Errorf("saved empty: still hides node_modules/, %v", err)
	}
}

// SetIgnoredHide replaces the patterns, so that those taken before by
// IgnoredHider, as for a git command in the background, stay as they were;
// a list with one that is no regular expression changes nothing.
func TestSetIgnoredHide(t *testing.T) {
	c := Default()
	before := c.IgnoredHider()
	if err := c.SetIgnoredHide([]string{"^x0/$"}); err != nil {
		t.Fatal(err)
	}
	if !before("node_modules/") || before("x0/") || c.IgnoredHidden("node_modules/") || !c.IgnoredHidden("x0/") {
		t.Error("the patterns taken before changed, or the new ones are not used")
	}
	if err := c.SetIgnoredHide([]string{"^x1/$", "("}); err == nil || !slices.Equal(c.IgnoredHide, []string{"^x0/$"}) || c.IgnoredHidden("x1/") {
		t.Errorf("a bad pattern: err %v, patterns %q", err, c.IgnoredHide)
	}
}

// --ignored and --excluded hold for the run only, as --untracked: SaveState
// keeps the values of the files, until a key switches them.
func TestIgnoredFlagsNotSaved(t *testing.T) {
	dir := writeFiles(t, map[string]string{"state.toml": "excluded = true\n"})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	c.SetFlags(Flags{Ignored: true, Excluded: true})
	if !c.Settings.Ignored || !c.Settings.Excluded || c.Settings.Untracked {
		t.Errorf("flags: ignored %v excluded %v untracked %v; want on, on, off", c.Settings.Ignored, c.Settings.Excluded, c.Settings.Untracked)
	}
	if err := c.SaveState(); err != nil {
		t.Fatal(err)
	}
	if c, err = Load(dir, nil, "", ""); err != nil || c.Settings.Ignored || !c.Settings.Excluded {
		t.Errorf("saved with flags: ignored %v excluded %v, %v; want off, on", c.Settings.Ignored, c.Settings.Excluded, err)
	}
	c.SetFlags(Flags{Ignored: true})
	c.Flags.Ignored = false // a key switched it, on again
	if err := c.SaveState(); err != nil {
		t.Fatal(err)
	}
	if c, err = Load(dir, nil, "", ""); err != nil || !c.Settings.Ignored {
		t.Errorf("switched by key: ignored %v, %v", c.Settings.Ignored, err)
	}
}

// TestSymbols checks the symbols of main.toml that must be one column wide:
// a wrong one warns and falls back to its default.
func TestSymbols(t *testing.T) {
	type symbols struct{ lineEnd, crEnd, extends, precedes string }
	def := symbols{"¶", "␍", "»", "«"}
	for _, tt := range []struct {
		main    string
		want    symbols
		warning string
	}{
		{"", def, ""},
		{`line_end = "¬"`, symbols{"¬", "␍", "»", "«"}, ""},
		{`line_end = "$"`, symbols{"$", "␍", "»", "«"}, ""},
		{`line_end = "ab"`, def, `line_end "ab" is not one column wide`},
		{`line_end = ""`, def, `line_end "" is not one column wide`},
		{`cr_end = "←"`, symbols{"¶", "←", "»", "«"}, ""},
		{`cr_end = "^M"`, def, `cr_end "^M" is not one column wide`},
		{"extends = \">\"\nprecedes = \"<\"", symbols{"¶", "␍", ">", "<"}, ""},
		{`extends = ">>"`, def, `extends ">>" is not one column wide`},
		{`precedes = ""`, def, `precedes "" is not one column wide`},
	} {
		c, err := Load(writeFiles(t, map[string]string{"main.toml": tt.main}), nil, "", "")
		if err != nil {
			t.Fatal(err)
		}
		st := c.Settings
		got := symbols{st.LineEnd, st.CREnd, st.Extends, st.Precedes}
		if w := c.Warning(); got != tt.want || (tt.warning == "") != (w == "") || !strings.Contains(w, tt.warning) {
			t.Errorf("%q: %q, warning %q; want %q and %q", tt.main, got, w, tt.want, tt.warning)
		}
	}
}

func TestMarks(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	c.LoadMarks("/src/one")
	if err := c.SetMark("b", Mark{Path: "main.go", Line: 33, Text: "func main() {"}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetMark("a", Mark{Path: "ui/flow.go", Line: 120, Text: "func (f *Flow) jump() {"}); err != nil {
		t.Fatal(err)
	}
	c.LoadMarks("/src/two")
	if err := c.SetMark("a", Mark{Path: "other.go", Line: 1, Text: "package other"}); err != nil {
		t.Fatal(err)
	}

	// A new session in the first repository sees its marks only.
	c, _ = Load(dir, nil, "", "")
	c.LoadMarks("/src/one")
	got := c.Marks()
	if len(got) != 2 || got[0].Letter != "a" || got[0].Path != "ui/flow.go" || got[1].Line != 33 {
		t.Fatalf("marks of /src/one: %+v", got)
	}
	if err := c.DeleteMark("a"); err != nil {
		t.Fatal(err)
	}
	c, _ = Load(dir, nil, "", "")
	c.LoadMarks("/src/one")
	if _, ok := c.Mark("a"); ok || len(c.Marks()) != 1 {
		t.Errorf("after deleting a: %+v", c.Marks())
	}
	c.LoadMarks("/src/two")
	if m, ok := c.Mark("a"); !ok || m.Path != "other.go" {
		t.Errorf("mark a of /src/two: %+v %v, want it untouched", m, ok)
	}
}

func TestMarksBrokenFileAndNoDir(t *testing.T) {
	dir := writeFiles(t, map[string]string{"marks.toml": "[broken"})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	c.LoadMarks("")
	if !strings.Contains(c.Warning(), "marks.toml") || len(c.Marks()) != 0 {
		t.Errorf("broken marks.toml: warning %q, marks %+v", c.Warning(), c.Marks())
	}
	// The next change replaces the broken file.
	if err := c.SetMark("x", Mark{Path: "/abs/f.txt", Line: 2, Text: "two"}); err != nil {
		t.Fatal(err)
	}
	c, _ = Load(dir, nil, "", "")
	c.LoadMarks("")
	if m, ok := c.Mark("x"); !ok || m.Path != "/abs/f.txt" {
		t.Errorf("after replacing the broken file: %+v %v", m, ok)
	}
	// Without a configuration directory, marks live in memory only.
	d := Default()
	if err := d.SetMark("y", Mark{Path: "p", Line: 1}); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Mark("y"); !ok {
		t.Error("mark without a configuration directory is lost")
	}
}

// Two jdiffs, started before either set a mark, keep each other's marks: a
// change reads the file again. No temporary file is left behind.
func TestMarksOfTwoRuns(t *testing.T) {
	dir := t.TempDir()
	load := func(repo string) *Config {
		c, err := Load(dir, nil, "", "")
		if err != nil {
			t.Fatal(err)
		}
		c.LoadMarks(repo)
		return c
	}
	one, two := load("/src/one"), load("/src/two")
	if err := one.SetMark("a", Mark{Path: "x0.go", Line: 1, Text: "x0"}); err != nil {
		t.Fatal(err)
	}
	if err := two.SetMark("b", Mark{Path: "x1.go", Line: 2, Text: "x1"}); err != nil {
		t.Fatal(err)
	}
	if err := two.DeleteMark("c"); err != nil {
		t.Fatal(err)
	}
	if again := load("/src/one"); len(again.Marks()) != 1 || again.Marks()[0].Path != "x0.go" {
		t.Errorf("marks of one after two saved: %+v", again.Marks())
	}
	if again := load("/src/two"); len(again.Marks()) != 1 || again.Marks()[0].Path != "x1.go" {
		t.Errorf("marks of two: %+v", again.Marks())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temporary file left: %s", e.Name())
		}
	}
}

// Intervals below 0.1s keep a core busy, above a day overflow the duration
// they become: they are bounded, with a warning.
func TestIntervalBounds(t *testing.T) {
	for _, c := range []struct {
		main             string
		watch            float64
		autoReload       int
		warningsContains string
	}{
		{"watch_interval = 0.001\n", 0.1, 10, "watch_interval 0.001 is below 0.1"},
		{"watch_interval = 1e12\n", 86400, 10, "watch_interval 1e+12 is above 86400"},
		{"auto_reload_interval = 999999999\n", 1, 86400, "auto_reload_interval 999999999 is above 86400"},
		{"watch_interval = 0\n", 0, 10, ""},
		{"watch_interval = 0.1\nauto_reload_interval = 86400\n", 0.1, 86400, ""},
	} {
		cfg, err := Load(writeFiles(t, map[string]string{"main.toml": c.main}), nil, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Settings.WatchInterval != c.watch || cfg.Settings.AutoReloadInterval != c.autoReload {
			t.Errorf("%q: watch %v, auto reload %d; want %v, %d", c.main, cfg.Settings.WatchInterval,
				cfg.Settings.AutoReloadInterval, c.watch, c.autoReload)
		}
		if w := cfg.Warning(); c.warningsContains == "" && w != "" || !strings.Contains(w, c.warningsContains) {
			t.Errorf("%q: warning %q, want %q", c.main, w, c.warningsContains)
		}
	}
}

// SetKeys saves the rows of one action in the user's keybindings.toml, keeps
// the rest of it as written, and the keys apply at once; a file that would
// have a problem changes nothing.
func TestSetKeys(t *testing.T) {
	const mine = "# mine\neverywhere = [{ action = \"settings\", keys = [\"O\"] }]\n"
	dir := writeFiles(t, map[string]string{keys.FileName: mine})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	saved := func() string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, keys.FileName))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if err := c.SetKeys("diff_view", "pane", [][]string{{"x"}}); err != nil {
		t.Fatal(err)
	}
	want := mine + "diff_view = [\n    { action = \"pane\", keys = [\"x\"] },\n]\n"
	if got := saved(); got != want {
		t.Errorf("saved:\n%s\nwant:\n%s", got, want)
	}
	if c.Keys.Key(keys.DiffView, "x").Action != "pane" || c.Keys.Key(keys.DiffView, "O").Action != "settings" {
		t.Errorf("the keys do not apply: x %+v, O %+v", c.Keys.Key(keys.DiffView, "x"), c.Keys.Key(keys.DiffView, "O"))
	}
	before := c.Keys
	if err := c.SetKeys("diff_view", "pane", [][]string{{"j"}}); err == nil || !strings.Contains(err.Error(), "key j has two actions in diff_view") {
		t.Errorf("a conflict: %v", err)
	}
	if c.Keys != before || saved() != want {
		t.Errorf("a conflict changed the keys or the file:\n%s", saved())
	}
	if err := c.SetKeys("diff_view", "pane", nil); err != nil {
		t.Fatal(err)
	}
	if got := saved(); got != mine+"diff_view = [\n]\n" || c.Keys.Key(keys.DiffView, "tab").Action != "pane" {
		t.Errorf("back to the built-in keys:\n%s", got)
	}
	if err := Default().SetKeys("diff_view", "pane", [][]string{{"x"}}); err == nil {
		t.Error("no configuration directory: no error")
	}
}

// A keybindings.toml with a problem is replaced by a save, its old text kept
// in a backup: that save worked, so the keys apply and the error is a
// *keymap.ReplacedError, which the keys dialog shows as a note.
func TestSetKeysReplacesAFileWithAProblem(t *testing.T) {
	const broken = "everywhere = [\n"
	dir := writeFiles(t, map[string]string{keys.FileName: broken})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	err = c.SetKeys("diff_view", "pane", [][]string{{"x"}})
	var replaced *keymap.ReplacedError
	if !errors.As(err, &replaced) {
		t.Fatalf("SetKeys: %v, want a *keymap.ReplacedError", err)
	}
	if c.Keys.Key(keys.DiffView, "x").Action != "pane" {
		t.Errorf("the keys of the new file do not apply: x %+v", c.Keys.Key(keys.DiffView, "x"))
	}
	if old, err := os.ReadFile(replaced.Backup); err != nil || string(old) != broken {
		t.Errorf("the backup %s: %q, %v; want the old text", replaced.Backup, old, err)
	}
}

// ResetKeys moves keybindings.toml to keybindings.toml.bak, over an older
// one, and the built-in keys apply.
func TestResetKeys(t *testing.T) {
	dir := writeFiles(t, map[string]string{keys.FileName: "# x0\n", keys.FileName + ".bak": "# older\n"})
	c, err := Load(dir, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetKeys("diff_view", "pane", [][]string{{"x"}}); err != nil {
		t.Fatal(err)
	}
	if !c.HasUserKeys() {
		t.Fatal("no user's keys before the reset")
	}
	if err := c.ResetKeys(); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(filepath.Join(dir, keys.FileName+".bak"))
	if err != nil || !strings.HasPrefix(string(bak), "# x0\n") || !strings.Contains(string(bak), `"pane"`) {
		t.Errorf("the .bak: %q, %v", bak, err)
	}
	if c.HasUserKeys() || c.Keys != keys.Builtin() {
		t.Errorf("after the reset: file %v, built-in keys %v", c.HasUserKeys(), c.Keys == keys.Builtin())
	}
	if err := c.ResetKeys(); err == nil {
		t.Error("a reset without a file: no error")
	}
	if Default().HasUserKeys() || Default().ResetKeys() == nil {
		t.Error("no configuration directory: user's keys, or no error")
	}
}
