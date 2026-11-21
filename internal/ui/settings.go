package ui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jdiff/internal/bubble"
	"jdiff/internal/config"
	"jdiff/internal/geom"
	"jdiff/internal/keyedit"
	"jdiff/internal/keymap"
	"jdiff/internal/keys"
	"jdiff/internal/listview"
	"jdiff/internal/overlay"
	"jdiff/internal/popup"
	"jdiff/internal/teakeys"
	"jdiff/internal/termsafe"
	"jdiff/internal/theme"
)

// settingOption is a line of the settings popup: the key that toggles it
// there and on the pages, the action of its row in keybindings.toml, what it
// does while on, from that row, and the toggle. With ask, the page below
// toggles it, when it can. With logFlow, its key works only in the log's flow
// view, where it shows; in the popup always. With number instead of the toggle,
// it is a number, asked for in a line; it has no key, the cursor goes to it in
// the popup. With patterns, it is ignored_hide, edited in a list of its own,
// see hidePopup. With keymap, it is the keys, in a list of their own, see
// keymapPopup; it has no key on the pages, in the popup the keys of
// keys.SettingsPopup's keys.
type settingOption struct {
	key, action, what string
	setting           func(*config.Config) *bool
	ask               tea.Cmd
	logFlow           bool
	number            func(*config.Config) *int
	patterns          bool
	keymap            bool
}

// settingTable lists the settings without their keys and words, which
// settingOptions takes from the keys.
var settingTable = []settingOption{
	{action: "layout", setting: func(c *config.Config) *bool { return &c.Settings.SideBySide }},
	{action: "flow", setting: func(c *config.Config) *bool { return &c.Settings.Flow }, ask: toggleFlow},
	{action: "untracked", setting: func(c *config.Config) *bool { return &c.Settings.Untracked }, ask: toggleUntracked},
	{action: "ignored", setting: func(c *config.Config) *bool { return &c.Settings.Ignored }, ask: toggleIgnored},
	{action: "excluded", setting: func(c *config.Config) *bool { return &c.Settings.Excluded }, ask: toggleExcluded},
	{action: "wrap", setting: func(c *config.Config) *bool { return &c.Settings.Wrap }},
	{action: "whitespace", setting: func(c *config.Config) *bool { return &c.Settings.ShowWhitespaces }},
	{action: "mark_whitespace", setting: func(c *config.Config) *bool { return &c.Settings.MarkWhitespace }},
	{action: "trailing", setting: func(c *config.Config) *bool { return &c.Settings.ShowTrailing }},
	{action: "line_ends", setting: func(c *config.Config) *bool { return &c.Settings.ShowCR }},
	{action: "bold", setting: func(c *config.Config) *bool { return &c.Settings.BoldChanges }},
	{action: "preview", setting: func(c *config.Config) *bool { return &c.Settings.Preview }},
	{action: "full_messages", setting: func(c *config.Config) *bool { return &c.Settings.FullMessages }, logFlow: true},
	{action: "stay_in_commit", setting: func(c *config.Config) *bool { return &c.Settings.StayInCommit }, logFlow: true},
	{action: "auto_reload_timeout", number: func(c *config.Config) *int { return &c.Settings.AutoReloadTimeout }},
	{action: "inotify_max_dirs", number: func(c *config.Config) *int { return &c.Settings.InotifyMaxDirs }},
	{action: "ignored_hide", patterns: true},
	{action: "keybindings", keymap: true},
}

// settingOptions returns the lines of the settings popup, with their keys and
// what they do from km, in its order.
func settingOptions(km *keys.Map) []settingOption {
	options, _ := orderSettings(km.FirstKeys(keys.Everywhere), settingWords(km, settingTable), nil)
	return options
}

// helpLines returns the lines of the help popup, from km, the settings in its
// order.
func helpLines(km *keys.Map) []binding {
	_, bs := orderSettings(km.FirstKeys(keys.Everywhere), settingWords(km, settingTable), helpBindings(km))
	return bs
}

// settingWords returns options with their keys and what they do from km.
func settingWords(km *keys.Map, options []settingOption) []settingOption {
	options = slices.Clone(options)
	for i := range options {
		r := km.Action(options[i].action)
		if len(r.Keys) > 0 {
			options[i].key = r.Keys[0]
		}
		options[i].what = km.Text(r.Setting)
	}
	return options
}

// isAction reports whether key k does action on all pages of km: the popups
// over them open and close on such keys.
func isAction(km *keys.Map, k, action string) bool {
	return km.Key(keys.Everywhere, k).Action == action
}

// orderSettings returns options and bindings with the settings in the order of
// the keys order. Options not in it, as c and C, which keybindings.toml lists
// with the flow view, stay behind, as they are; the other bindings stay where
// they are.
func orderSettings(order []string, options []settingOption, bs []binding) ([]settingOption, []binding) {
	rank := func(k string) int {
		if i := slices.Index(order, k); i >= 0 {
			return i
		}
		return len(order)
	}
	options = slices.Clone(options)
	slices.SortStableFunc(options, func(a, b settingOption) int { return cmp.Compare(rank(a.key), rank(b.key)) })

	isSetting := func(b binding) bool {
		return b.key != "" && slices.Contains(order, b.key) && slices.ContainsFunc(options, func(o settingOption) bool { return o.key == b.key })
	}
	bs = slices.Clone(bs)
	var at []int
	var settings []binding
	for i, b := range bs {
		if isSetting(b) {
			at, settings = append(at, i), append(settings, b)
		}
	}
	slices.SortStableFunc(settings, func(a, b binding) int { return cmp.Compare(rank(a.key), rank(b.key)) })
	for i, b := range settings {
		bs[at[i]] = b
	}
	return options, bs
}

// keyOrderProblems returns what is wrong with text, a keybindings.toml, for the
// settings and the help of the built-in keys: a row of all pages with a key
// that does not exist or stands twice, a setting missing or without words, and
// the problems of its keys by themselves (keymap.Keymap.Problems).
func keyOrderProblems(text string) []string {
	p, err := keys.Parse(text)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	order := p.FirstKeys(keys.Everywhere)
	if len(order) == 0 {
		return []string{"no rows in everywhere"}
	}
	options, bindings := settingOptions(keys.Builtin()), helpLines(keys.Builtin())
	for i, k := range order {
		if slices.Contains(order[:i], k) {
			problems = append(problems, "key "+k+" stands twice")
		}
		if !slices.ContainsFunc(bindings, func(b binding) bool { return slices.Contains(strings.Fields(b.key), k) }) {
			problems = append(problems, "key "+k+" is not in the help")
		}
	}
	for _, o := range options {
		if o.key != "" && !o.logFlow && !slices.Contains(order, o.key) {
			problems = append(problems, "setting "+o.key+" is not in the table")
		}
	}
	for _, o := range options {
		if p.Action(o.action).Setting == "" {
			problems = append(problems, "setting "+o.action+" has no words")
		}
	}
	return append(problems, p.Problems()...)
}

// SettingsPopup wraps the top-level model and shows the display toggles in a
// popup over it on askSettingsMsg. It stays open after a toggle, so that
// several can be set while the page below shows them.
type SettingsPopup struct {
	tea.Model
	cfg     *config.Config
	options []settingOption // of cfg.Keys, again after keymap changed them
	open    bool
	listPopup
	msg        string     // a problem saving the toggles
	input      *lineInput // while it asks for the number of the option, or a pattern of hide
	inputErr   string     // why the number or pattern typed is none
	hide       hidePopup
	inputBox   popup.Box     // of the line, held: its title is the option's, set when drawn
	dialog     keyedit.Model // the keys dialog, made when it opens
	keymapOpen bool
}

// hidePopup is the list of the patterns of ignored_hide over the settings
// popup, which enter on its row opens: a adds a pattern and enter edits the
// selected one, typed in the line of the settings popup; d or del deletes
// it. A pattern is taken only when it is a regular expression, so that a
// typo changes nothing; each change is saved and lists the files anew.
type hidePopup struct {
	open bool
	listPopup
	edit int    // the pattern the line edits; len of the patterns for a new one
	msg  string // a problem saving them
}

// keyLine is a line of the keymap popup: a row of a page, its index among the
// rows of its action there, and whether the user's keybindings.toml changed
// the keys of that action there.
type keyLine struct {
	page    string
	index   int
	row     keymap.ActionContext
	changed bool
}

// keyLines returns the lines of the keymap popup of km: the rows with keys.
func keyLines(km *keys.Map) []keyLine {
	byAction := func(rows []keymap.ActionContext) map[string][][]string {
		m := map[string][][]string{}
		for _, r := range rows {
			m[r.Name] = append(m[r.Name], r.Keys)
		}
		return m
	}
	var lines []keyLine
	for _, page := range km.Tables() {
		rows := km.Actions(page)
		mine, builtin := byAction(rows), byAction(keys.Builtin().Actions(page))
		index := map[string]int{}
		for _, r := range rows {
			i := index[r.Name]
			index[r.Name]++
			if len(r.Keys) > 0 {
				changed := !slices.EqualFunc(mine[r.Name], builtin[r.Name], slices.Equal)
				lines = append(lines, keyLine{page, i, r, changed})
			}
		}
	}
	return lines
}

// rowsOf returns the rows of action among rows.
func rowsOf(rows []keymap.ActionContext, action string) []keymap.ActionContext {
	var of []keymap.ActionContext
	for _, r := range rows {
		if r.Name == action {
			of = append(of, r)
		}
	}
	return of
}

// WithSettings returns m with the settings popup.
func WithSettings(cfg *config.Config, m tea.Model) *SettingsPopup {
	return &SettingsPopup{Model: m, cfg: cfg, options: settingOptions(cfg.Keys), inputBox: inputKeyBox(cfg.Keys, keys.InputLine, ""),
		listPopup: newListPopup(cfg, keys.SettingsPopup, "settings", ""),
		hide:      hidePopup{listPopup: newListPopup(cfg, keys.IgnoredHide, "ignored_hide", "none: ignored files all show; a adds a pattern")}}
}

func (p *SettingsPopup) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case keysChangedMsg:
		p.setKeys(p.cfg.Keys)
		p.hide.setKeys(p.cfg.Keys)
		p.inputBox = p.inputBox.SetKeys(p.cfg.Keys.View(keys.InputLine))
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		p.hide.width, p.hide.height = msg.Width, msg.Height
		p.sync()
		p.syncHide()
		if p.keymapOpen {
			p.dialog = p.dialog.SetSize(popupRoom(p.width, p.height))
		}
	case askSettingsMsg:
		p.open, p.msg = true, ""
		p.lb = p.lb.Reset()
		return p, nil
	case toggleSettingMsg:
		i := slices.IndexFunc(p.options, func(o settingOption) bool { return o.action == msg.action })
		return p, p.flip(p.options[i])
	case tea.KeyPressMsg:
		switch {
		case p.input != nil && p.hide.open:
			return p, p.editPattern(msg)
		case p.input != nil:
			return p, p.editNumber(msg)
		case p.hide.open:
			p.syncHide()
			p.hide.lb, _ = p.hide.lb.Update(msg) // moves the cursor
			return p, p.hideKey(msg.String())
		case p.keymapOpen:
			return p, p.dialogKey(msg)
		case p.open:
			p.sync()
			p.lb, _ = p.lb.Update(msg) // moves the cursor
			return p, p.key(msg.String())
		}
	case tea.PasteMsg:
		if p.input != nil {
			p.inputErr = ""
			p.input.paste(msg.Content)
			return p, nil
		}
	}
	_, cmd := p.Model.Update(msg)
	return p, cmd
}

// key handles k in the open popup.
func (p *SettingsPopup) key(k string) tea.Cmd {
	if cmd, ok := popupNav(p.cfg.Keys, k, keys.SettingsPopup, &p.open, p.move); ok {
		return cmd
	}
	switch p.cfg.Keys.Key(keys.SettingsPopup, k).Action {
	case "toggle":
		return p.flip(p.options[p.at()])
	case "keys":
		i := slices.IndexFunc(p.options, func(o settingOption) bool { return o.keymap })
		p.moveBy(i - p.at())
		return p.flip(p.options[i])
	default:
		if i := slices.IndexFunc(p.options, func(o settingOption) bool { return o.key != "" && keyPress(o.key) == k }); i >= 0 {
			p.moveBy(i - p.at())
			return p.flip(p.options[i])
		}
	}
	return nil
}

// flip toggles option o and tells the page below; a problem saving it shows
// in the popup while that is open, else on the page.
func (p *SettingsPopup) flip(o settingOption) tea.Cmd {
	if o.number != nil {
		p.input, p.inputErr = &lineInput{text: strconv.Itoa(*o.number(p.cfg))}, ""
		return nil
	}
	if o.patterns {
		p.hide.open, p.hide.msg = true, ""
		p.hide.lb = p.hide.lb.Reset()
		return nil
	}
	if o.keymap {
		p.keymapOpen, p.dialog = true, p.newDialog()
		return nil
	}
	if o.ask != nil {
		return o.ask
	}
	problem := toggle(p.cfg, o.setting(p.cfg))
	if p.open {
		p.msg, problem = problem, ""
	}
	_, cmd := p.Model.Update(settingChangedMsg{o.action, problem})
	return cmd
}

// editNumber edits the number asked for: enter sets and saves it, unless it is
// none, esc and backspace on nothing typed cancel.
func (p *SettingsPopup) editNumber(k tea.KeyPressMsg) tea.Cmd {
	in, km := p.input, p.cfg.Keys
	switch a := km.Key(keys.InputLine, k.String()).Action; {
	case a == "quit":
		return tea.Quit
	case in.cancels(km, k):
		p.input = nil
	case a == "done":
		n, err := strconv.Atoi(strings.TrimSpace(in.text))
		if err != nil || n < 0 {
			p.inputErr = "a whole number, 0 or more"
			return nil
		}
		o := p.options[p.at()]
		*o.number(p.cfg) = n
		p.input, p.msg = nil, saveState(p.cfg)
		_, cmd := p.Model.Update(settingChangedMsg{action: o.action})
		return cmd
	default:
		p.inputErr = ""
		in.edit(km, k)
	}
	return nil
}

// move and moveHide do nothing: the lists move their cursors themselves, on the keys of their pages.
func (p *SettingsPopup) move(int) {}

func (p *SettingsPopup) moveHide(int) {}

// sync and syncHide give the lists their rows, as they are now.
func (p *SettingsPopup) sync() { p.setRows(p.rows()) }

func (p *SettingsPopup) syncHide() { p.hide.setRows(p.hideRows()) }

// hideRows returns the lines of the patterns of ignored_hide.
func (p *SettingsPopup) hideRows() []string {
	items := make([]string, len(p.cfg.IgnoredHide))
	for i, expr := range p.cfg.IgnoredHide {
		items[i] = " " + termsafe.Text(expr) + " "
	}
	return items
}

// hideKey handles k in the list of ignored_hide: esc, q and the key of the
// settings go back to them.
func (p *SettingsPopup) hideKey(k string) tea.Cmd {
	if cmd, ok := popupNav(p.cfg.Keys, k, keys.IgnoredHide, &p.hide.open, p.moveHide); ok {
		return cmd
	}
	list := p.cfg.IgnoredHide
	switch p.cfg.Keys.Key(keys.IgnoredHide, k).Action {
	case "add":
		p.hide.edit, p.input, p.inputErr = len(list), &lineInput{}, ""
	case "edit":
		if p.hide.at() < len(list) {
			p.hide.edit, p.input, p.inputErr = p.hide.at(), &lineInput{text: list[p.hide.at()]}, ""
		}
	case "delete":
		if p.hide.at() < len(list) {
			return p.setHide(slices.Delete(slices.Clone(list), p.hide.at(), p.hide.at()+1))
		}
	}
	return nil
}

// editPattern edits the pattern asked for: enter takes and saves it, unless
// it is empty, which would hide all, or no regular expression; esc and
// backspace on nothing typed cancel.
func (p *SettingsPopup) editPattern(k tea.KeyPressMsg) tea.Cmd {
	in, km := p.input, p.cfg.Keys
	switch a := km.Key(keys.InputLine, k.String()).Action; {
	case a == "quit":
		return tea.Quit
	case in.cancels(km, k):
		p.input = nil
	case a == "done":
		if in.text == "" {
			p.inputErr = "a regular expression; empty would hide all"
			return nil
		}
		if err := config.CheckPattern(in.text); err != nil {
			p.inputErr = "no regular expression: " + strings.TrimPrefix(firstLine(err), "error parsing regexp: ")
			return nil
		}
		list := slices.Clone(p.cfg.IgnoredHide)
		if p.hide.edit < len(list) {
			list[p.hide.edit] = in.text
		} else {
			list = append(list, in.text)
		}
		p.input = nil
		cmd := p.setHide(list)
		p.hide.lb = p.hide.lb.MoveTo(p.hide.edit)
		return cmd
	default:
		p.inputErr = ""
		in.edit(km, k)
	}
	return nil
}

// setHide makes list ignored_hide, saves it and tells the page below, which
// lists its files anew.
func (p *SettingsPopup) setHide(list []string) tea.Cmd {
	if err := p.cfg.SetIgnoredHide(list); err != nil { // checked when typed
		p.hide.msg = firstLine(err)
		return nil
	}
	p.hide.msg = saveState(p.cfg)
	p.syncHide()
	_, cmd := p.Model.Update(settingChangedMsg{action: "ignored_hide"})
	return cmd
}

// optionKey returns the key of o as the settings popup of km shows it: the
// keys get the first key of keys.SettingsPopup's keys, which opens them
// there, and only there.
func optionKey(km *keys.Map, o settingOption) string {
	if o.keymap {
		if rows := km.ActionsIn(keys.SettingsPopup, "keys"); len(rows) > 0 && len(rows[0].Keys) > 0 {
			return teakeys.ShownFirstOfAction(rows[0], false)
		}
		return ""
	}
	return teakeys.ShownOfAction(keymap.ActionContext{Keys: []string{o.key}}, false)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (p *SettingsPopup) View() tea.View { return tea.NewView(p.frame()) }

// rows returns the lines of the settings.
func (p *SettingsPopup) rows() []string {
	options := p.options
	n := len(options)
	all := make([]string, n)
	states := make([]string, n)
	keyW, stateW := 0, 0
	for i, o := range options {
		switch {
		case o.number != nil:
			states[i] = fmt.Sprintf("[%d]", *o.number(p.cfg))
		case o.patterns:
			states[i] = fmt.Sprintf("[%d]", len(p.cfg.IgnoredHide))
		case o.keymap:
			states[i] = fmt.Sprintf("[%d]", len(slices.DeleteFunc(keyLines(p.cfg.Keys), func(l keyLine) bool { return !l.changed })))
		case *o.setting(p.cfg):
			states[i] = "[x]"
		default:
			states[i] = "[ ]"
		}
		keyW = max(keyW, ansi.StringWidth(optionKey(p.cfg.Keys, o)))
		stateW = max(stateW, ansi.StringWidth(states[i]))
	}
	for i, o := range options {
		all[i] = fmt.Sprintf(" %-*s %-*s  %s ", stateW, states[i], keyW, optionKey(p.cfg.Keys, o), o.what)
	}
	return all
}

func (p *SettingsPopup) frame() string {
	base := p.Model.View().Content
	if !p.open || p.width == 0 {
		return base
	}
	t := p.cfg.Theme
	p.sync()
	// A list under another layer has not the keyboard: its cursor is faint.
	p.lb = p.lb.SetInactive(p.hide.open || p.keymapOpen || p.input != nil)
	p.hide.lb = p.hide.lb.SetInactive(p.input != nil)
	view := p.draw(t, base, p.msg)
	name := strings.ReplaceAll(p.options[p.at()].action, "_", " ")
	if p.hide.open {
		p.syncHide()
		view, name = p.hide.draw(t, view, p.hide.msg), "ignored_hide pattern"
	}
	if p.keymapOpen {
		view = overlay.Center(view, p.dialog.View(), geom.Size{W: p.width, H: strings.Count(view, "\n") + 1})
	}
	if p.input == nil {
		return view
	}
	return inputPopup(p.width, p.inputBox.SetTitle(name), termsafe.Text(p.input.text), p.inputErr, true).over(t, view, p.width)
}

// keysListStyles is the look of the rows of the keys dialog: the library's, with
// the cursor of the theme, as in the other lists.
func keysListStyles(t *theme.Theme) listview.MarkerStyles {
	ls := listview.DefaultMarkerStyles()
	ls.Cursor = listview.MarkerConfig{Glyph: "▶ ", Style: t.CursorArrow}
	return ls
}

// newDialog returns the keys dialog on the keys that apply now: it saves and
// resets through the configuration, which writes the user's file.
func (p *SettingsPopup) newDialog() keyedit.Model {
	applied := func(err error) (*keymap.Keymap, error) {
		var replaced *keymap.ReplacedError
		if err != nil && !errors.As(err, &replaced) {
			return nil, err
		}
		return p.cfg.Keys.Keymap, err // a replaced file is a save that worked: the keys apply, the note says where the old file is
	}
	return keyedit.New(keyedit.Config{
		Common:  bubble.Common{Title: "keybindings", Keys: p.cfg.Keys.View(keys.KeysPopup)},
		File:    keys.FileName,
		Builtin: keys.Builtin().Keymap,
		Save: func(page, action string, rows [][]string) (*keymap.Keymap, error) {
			return applied(p.cfg.SetKeys(page, action, rows))
		},
		Reset:  func() (*keymap.Keymap, error) { return applied(p.cfg.ResetKeys()) },
		List:   keysListStyles(p.cfg.Theme),
		Styles: popupStyles(p.cfg.Theme),
	}, p.cfg.Keys.Keymap).SetSize(popupRoom(p.width, p.height))
}

// dialogKey handles a key of the keys dialog: ctrl+c quits, unless the dialog
// takes keys; the dialog handles the rest, also its close keys, among them the
// key of the settings, unless it takes keys or asks, and tells the popups when
// the keys changed.
func (p *SettingsPopup) dialogKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if !p.dialog.Capturing() && p.cfg.Keys.Key(keys.KeysPopup, k).Action == "quit" {
		return tea.Quit
	}
	var result keyedit.Result
	p.dialog, result = p.dialog.Update(msg)
	switch result {
	case keyedit.Changed:
		p.options = settingOptions(p.cfg.Keys)
		p.dialog = p.dialog.SetKeys(p.cfg.Keys.View(keys.KeysPopup))
		return keysChanged
	case keyedit.Closed:
		p.keymapOpen = false
	}
	return nil
}
