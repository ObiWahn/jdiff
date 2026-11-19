# jdiff: rules for working on it

## Before writing code

- Look for related helpers and code first, and use or extend them instead of writing the same
  thing again: e.g. `lineInput` (with `cancels`), `inputBox`, `box`, `popupFrame`,
  `overlay`/`overlayAt`, `windowAt`/`windowAround`, `statusText`/`statusLine`,
  `toggle`/`saveState`, `termsafe.Text`, `cutLeft`.
- Share code where a substantial amount of it is the same, or where the copies must behave the
  same and should not drift apart: a fix in one would be needed in the other. A few lines equal
  by coincidence stay separate, even if identical today.
- Saving a few lines is no reason. Against a helper count: bool or -1 parameters, closures in place
  of plain loops, long argument lists, and coupling views that may diverge. Within one type it
  costs less than across views.
- Comments on a shared helper say what its callers rely on and who deliberately does not use
  it, not where it is used.

## Colors

- Every color and style of the UI comes from the theme (`internal/theme`), never from a color or
  style written into `internal/ui`.
- A new color is a new theme option:
  1. a field in `theme.Spec` (`spec.go`) with its `toml` key and `git:"jdiff"` for jdiff's own
     options, and its default in `Builtin`;
  2. a field in `theme.Theme` (`theme.go`), resolved in `Resolve`: with `style` and its default,
     or with `styleOrStyle` falling back to an existing style;
  3. a test in `theme_test.go`: the default, and the option set;
  4. the option in the list of theme options in `doc/config.md`.
- After a change of colors, check that `internal/ui` sets none itself: no `lipgloss.Color`,
  `Foreground`, `Background` or escape sequences outside `internal/theme`.
- Bold, dim and italic are looks too and come from the theme (`heading-style`, `key-style` …).
  Allowed in `internal/ui` are only emphasis that follows state, not looks: the bold of the
  cursor row (`boldIf`, the lists' `s.Bold(i == cursor)`) and `bold_changes` off
  (`UnsetBold`); the markdown's own bold and italic in `--readme`; and `lipgloss.NewStyle()`
  without attributes, for padding.

## Keys and status bars

- Every key binding of a page, a popup or an input field is a row of
  `internal/keys/keybindings.toml`, also a new one: the code switches on its action
  (`cfg.Keys.Key`), never on a key. That file is embedded in the program and is the one truth
  for the actions and their words (labels, help, settings); the user's keybindings.toml changes
  only which keys a row has, never its action or its words. Only the keys that messages name
  stay in the code.
- The status bars are short and come from `statusKeys`, in one order on all pages:
  enter · backspace · N/P · f · s · d · o · ? · q;
  each page shows only those that work there, the other keys are in the help (?). The labels of
  f and s name what the key switches to, so pressing it changes only its own label. The anchors
  stand at the right end.
- `internal/keys/keybindings.toml` binds the keys of all pages, popups and input fields to actions,
  with their labels in the status bar and their lines of the help; change keys and words there, not
  in the code, which switches on actions (`cfg.Keys.Key`). A key named in the words is a
  placeholder, `{action}` or `{action:1}`, so that it follows the user's `keybindings.toml`, which
  changes only keys (`keys.Load`, read by `config.Load` into `Config.Keys`, which does not change
  after). The keys that messages name stay in the code. The rows of `everywhere` decide the order of
  the settings: the popup and the help's block of settings follow them (`ui.settingOptions`,
  `ui.helpLines`). A setting with a key of its own is a row of `everywhere`, unless it works only in
  one view (`logFlow`); `TestKeybindingsFile` checks that. `doc/keybindings.md` lists the same keys
  in the same order, `TestKeybindingsDoc` checks that. The status bars keep their own order, above.
- The direction in history (N n next, P p previous, also with `--reverse`) is decided in one
  place only: `historyDir` and `historyOrder.step` in `internal/ui/messages.go`.
- Toggles are fields of `settings.Toggles`, kept in `state.toml`; list a new one in the help's
  line of saved toggles and in the example of `main.toml` in `doc/config.md`.

### Pages, collisions and display (`internal/keymap`, `internal/teakeys`)

- **A key is looked up by page.** A page is a name in `keys.Spec.Pages` (`keys.CommitList`, `FileList`,
  `DiffView`, `FlowView`, `DocView`, the popups, the input lines): its own table first, then the shared
  ones. Code on a page asks `cfg.Keys.View(page)` or `cfg.Keys.Key(page, k)`. `cfg.Keys.Row(action)` takes
  the first table of `Spec.Tables` whatever the page: use it only for words (labels, help, settings),
  which are on one row of the action. `statusKeys` takes the keys from the page (`barKeys.page`) and the
  labels from `Row(action)`, because a page's own rows may have none.
- **Keys are shown only through `internal/teakeys`**: `Display` (one key), `Shown` (a row, `↑↓` once),
  `Text` (the `{action}` placeholders, `keys.Map.Text` calls it), `ViewBinding`. jdiff has no table of
  key names of its own. A row that must look different has a `display` in `keybindings.toml`.
- **Collisions.** `Problems()` refuses a key with two actions in one table, or on one page across its
  tables; the same action in several tables is fine. It runs on the built-in file (`keyOrderProblems`,
  `TestKeybindingsFile`) and on the user's file when it is read (`keys.Load`): with a problem the
  built-in keys stay. `Spec.MayShareKey` lists sets of actions that never act together because a state
  keeps them apart: an action of one set may share a key with an action of another set, two actions of
  one set still conflict. A bubble exports its sets (`keyedit.MayShareKey`) and `keys.Spec` lists them.
  jdiff has no sets of its own today: its other states are pages of their own.
- **Layers are code, not keymap.** A popup or an input line is a page of its own and gets keys only while
  it is open; the wrappers (`Help`, `MarksPopup`, `SettingsPopup`, the input lines) do not pass them to
  the page below, so one key may mean different things on a page and in a popup. A popup closes on the
  key that opened it because that key is written in the popup's `close` row (user 2026-11-19): `?` in
  `help_popup`, `\` in `marks_popup`, `o` in `settings_popup`, `ignored_hide` and `keys_popup`;
  `TestPopupsCloseOnTheirOpeners` keeps the built-in file in step. The code does not test the opener
  while a popup is open (`popupNav` looks up `close`; the keys dialog closes itself on its `close`
  keys). A user who moves an opener changes the close rows too, the keys dialog lists both; a popup key
  of the user that equals a close key is refused as any two actions on one key. Only a closed popup is
  opened by the action of its opener on `everywhere` (`isAction`), as the page below is not known to
  the wrappers.
- **Placeholders:** `{action}` only for an action in one table, else `{table.action}`. `Problems()`
  checks the words in the file; a Go string (`Keys.Text("…")`) is checked by review.
- **A new popup or bubble:** a table and a `Spec.Pages` entry; a `close` row with the keys of its
  opener if it closes on it, and the popup in `TestPopupsCloseOnTheirOpeners`; its actions in
  `keys.PopupActions` or `BubbleActions` (checked at startup); the bubble's `MayShareKey` in
  `keys.Spec`; `SetKeys` on `keysChangedMsg`; a section in `doc/keybindings.md` and its line in
  `TestKeybindingsDoc`.

## Tests

- Test views with numbered items or lines (`f00` …, `c00` …, `x0` …), so that counts and
  positions can be checked exactly.
- Sweep window sizes where edge cases hide: every terminal height from the smallest drawn
  (`minHeight`) up, and around "all fits". Name the sizes that must stay in a comment, so that a
  sweep made faster keeps them; prefer a narrow terminal or `t.Parallel()` over fewer sizes.
- `make test` runs the tests with `-race`, then the sweeps, tests named `…Sweep`, without it; each
  run has a 15s timeout, keep both under that. A sweep draws thousands of frames in one goroutine:
  the race detector can find nothing there, but makes drawing about ten times slower. A test that
  runs goroutines (watchers, commands) or shares state between parallel tests (the `compiled`
  matcher of the search) is no sweep and keeps `-race`; run each size of a sweep as a parallel
  subtest. Before a release, `make test-race` runs all tests with `-race`, the sweeps too, with a
  40s timeout; `make tag` runs it before tagging.
- Why: since Bubble Tea and Lip Gloss v2 the tests draw with colors, as the program does (v1 drew
  them plain without a terminal), and `x/ansi` 0.11 measures widths by grapheme clusters. With
  `-race` the UI package took 19s, against about 10s before; without it 1.5s. Drawing a full
  colored 200x60 diff went from 6.3ms to 7.6ms, no difference in use.

- A refactoring changes no output: record the snapshots of `../jdiff-snap` (`snap write`) on a
  clean commit first, `snap check` after each step; explain every frame that differs.

## Building and trying

- Run `make build` after every change, also of tests or docs: `~/.bin/jdiff` links to
  `bin/jdiff`.
- Try the TUI in a tmux on a private socket (`tmux -L <name>`), never the default server, and
  start jdiff with `XDG_CONFIG_HOME` set to a scratch directory, so that toggles pressed while
  trying do not reach the user's `~/.config/jdiff/state.toml`.
