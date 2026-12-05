package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/babarot/bb/internal/near"
	"github.com/babarot/bb/internal/theme"
)

// The settings are defined once, here: the checks of each value, the text
// bb config reference prints and the reference page are made from this
// table. The file is decoded into the doc struct, and a test keeps the
// table and doc's toml tags one to one.
//
// A setting is made only of what people want differently. What has one
// right answer (how often a network volume is polled, how many reads run
// at once, how wide a popup is) is a constant, not a setting.

// setting is one key of a table.
type setting struct {
	// Key is table.key.
	Key string
	// Doc says what the setting does, above it in the reference.
	Doc  string
	Kind kind
	// Value is the setting in f.
	Value func(f File) any
	// Example is shown in place of the default, when the default is not a
	// value worth writing (none at all).
	Example string
}

// table is a table of the file, in the order the reference shows them.
type table struct {
	Name string
	Doc  string
}

// kind is what values a setting takes.
type kind interface {
	// check reports what is wrong with v, the setting's value, at key.
	check(key string, v any) Problems
	// toml is v as the file writes it.
	toml(v any) string
	// words is what values the kind takes, in words.
	words() string
}

type (
	// enumKind is one of Values.
	enumKind struct{ Values []string }
	// offPathKind is a path to a file, or "off".
	offPathKind struct{}
	// commandKind is a command and its arguments, as a list of strings, in
	// which "{paths}" becomes the paths acted on, one argument each. An
	// empty list is no command.
	commandKind struct{}
)

func (k enumKind) check(key string, v any) Problems { return oneOf(key, as[string](v), k.Values) }
func (enumKind) toml(v any) string                  { return fmt.Sprintf("%q", v) }
func (k enumKind) words() string                    { return "one of " + codeList(k.Values) }

func (offPathKind) check(key string, v any) Problems {
	if strings.TrimSpace(as[string](v)) == "" {
		return Problems{problem(key, `%s must be a path, or "off"`, key)}
	}
	return nil
}
func (offPathKind) toml(v any) string { return fmt.Sprintf("%q", v) }
func (offPathKind) words() string     { return "path, or `\"off\"`" }

func (commandKind) check(key string, v any) Problems {
	argv := as[[]string](v)
	if len(argv) == 0 {
		return nil
	}
	var ps Problems
	if strings.TrimSpace(argv[0]) == "" {
		ps = append(ps, Problem{Key: strings.Split(key, "."), Index: 0, Message: key + ": the command is empty"})
	}
	if argv[0] == Paths {
		ps = append(ps, Problem{Key: strings.Split(key, "."), Index: 0, Message: key + ": the command comes first, before " + Paths})
	}
	if !slices.Contains(argv, Paths) {
		ps = append(ps, problem(key, "%s has no %s, so no file would be given to the command", key, Paths))
	}
	return ps
}
func (commandKind) toml(v any) string {
	argv := as[[]string](v)
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = fmt.Sprintf("%q", a)
	}
	return "[" + strings.Join(q, ", ") + "]"
}
func (commandKind) words() string { return "list of strings: a command and its arguments" }

// Paths is the argument of a command that becomes the paths acted on, one
// argument each.
const Paths = "{paths}"

// Off turns off a setting that takes a path.
const Off = "off"

// Log levels, as the file and BB_LOG_LEVEL write them.
var logLevels = []string{"debug", "info", "warn", "error"}

var tables = []table{
	{"preview", "The preview of the file under the cursor."},
	{"trash", "Sending files to the trash. bb runs a command for it, since the trash works differently on each system and for each person: gomi, trash-cli's trash-put, macOS's trash."},
	{"search", "Searching the names in a pane as they are typed."},
	{"theme", "The colors. bb uses the theme's colors alone, not LS_COLORS, so a file looks the same on every terminal."},
	{"log", "The log file, under $XDG_STATE_HOME/bb/logs (~/.local/state/bb/logs). It names the files each operation acted on, so read it before you paste it anywhere."},
}

var settings = []setting{
	{Key: "preview.position", Kind: enumKind{[]string{"other", "split"}}, Value: func(f File) any { return f.Preview.Position },
		Doc: `Where the preview is shown: "other" in place of the other pane, "split" below both panes.`},
	{Key: "trash.command", Kind: commandKind{}, Value: func(f File) any { return f.Trash.Command }, Example: `["gomi", "{paths}"]`,
		Doc: `The command that sends files to the trash, and its arguments. {paths} becomes the paths, one argument each. It is run without a shell. With none set, the trash key does nothing but say so: deleting instead could not be undone.`},
	{Key: "search.migemo_dict", Kind: offPathKind{}, Value: func(f File) any { return f.Search.MigemoDict },
		Doc: `A migemo dictionary, so that a search typed in romaji finds Japanese names, or "off". It is C/Migemo's migemo-dict in UTF-8, which the cmigemo package installs (share/migemo/utf-8/migemo-dict); ~ is the home directory.`},
	{Key: "theme.dark", Kind: enumKind{theme.Names()}, Value: func(f File) any { return f.Theme.Dark },
		Doc: `The theme on a dark terminal background.`},
	{Key: "theme.light", Kind: enumKind{theme.Names()}, Value: func(f File) any { return f.Theme.Light },
		Doc: `The theme on a light terminal background.`},
	{Key: "log.level", Kind: enumKind{logLevels}, Value: func(f File) any { return f.Log.Level },
		Doc: `What is written to the log file. --debug and BB_LOG_LEVEL win over it.`},
}

// checkSettings checks every setting of f against its kind.
func checkSettings(f File) Problems {
	var ps Problems
	for _, s := range settings {
		ps = append(ps, s.Kind.check(s.Key, s.Value(f))...)
	}
	return ps
}

// Manual is every setting at its default, commented out, with what it
// does: what bb config reference prints, to copy a setting from. keys is
// the [keys] part, which the keymap knows.
func Manual(keys string) string {
	def := Default()
	var b strings.Builder
	b.WriteString(manualHead)
	for _, t := range tables {
		fmt.Fprintf(&b, "\n%s# [%s]\n", comment(t.Doc), t.Name)
		for _, s := range settings {
			table, key := splitKey(s.Key)
			if table != t.Name {
				continue
			}
			v := s.Example
			if v == "" {
				v = s.Kind.toml(s.Value(def))
			}
			fmt.Fprintf(&b, "#\n%s# %s = %s\n", comment(s.Doc), key, v)
		}
	}
	fmt.Fprintf(&b, "\n%s# [keys]\n%s", comment(keysDoc), keys)
	return b.String()
}

const manualHead = `# Every setting of bb at its default, commented out. Copy what you want
# to change into ~/.config/bb/config.toml and change it there: a setting
# left out takes its default, and follows it when a later version changes
# it.
`

const keysDoc = `The keys of each action, by the action's name: a key, a list of keys, or [] to leave the action with none. Keys are written as Bubble Tea reads them: "a", "A", "enter", "ctrl+p". A key set for an action is taken from the action that has it by default. ctrl+c and esc cannot be bound.`

// Reference is the reference page of the settings, in Markdown, made from
// the table: docs/reference/configuration.md.
func Reference(keys string) string {
	def := Default()
	var b strings.Builder
	b.WriteString(referenceHead)
	for _, t := range tables {
		fmt.Fprintf(&b, "\n## [%s]\n\n%s\n", t.Name, t.Doc)
		for _, s := range settings {
			table, _ := splitKey(s.Key)
			if table != t.Name {
				continue
			}
			v, label := s.Example, "Example"
			if v == "" {
				v, label = s.Kind.toml(s.Value(def)), "Default"
			}
			fmt.Fprintf(&b, "\n### %s\n\n%s · %s: `%s`\n\n%s\n", s.Key, s.Kind.words(), label, v, s.Doc)
		}
	}
	fmt.Fprintf(&b, "\n## [keys]\n\n%s\n\n%s", keysDoc, keys)
	return b.String()
}

const referenceHead = `<!-- Made from internal/config/settings.go and internal/tui/keymap/keymap.go by go test ./internal/app -run TestReference -update. Do not edit. -->

# Configuration

bb reads ` + "`$XDG_CONFIG_HOME/bb/config.toml`" + ` (` + "`~/.config/bb/config.toml`" + `). It writes the file on the first run with no setting in it: a setting left out takes its default. ` + "`bb config reference`" + ` prints every setting at its default.

A mistake stops bb with where it is, as ` + "`file:line:col`" + `, and the line marked.
`

// comment is text as comment lines of the manual, wrapped at 76 columns.
func comment(text string) string {
	var b strings.Builder
	line := "#"
	for w := range strings.FieldsSeq(text) {
		if len(line)+1+len(w) > 76 {
			b.WriteString(line + "\n")
			line = "#"
		}
		line += " " + w
	}
	b.WriteString(line + "\n")
	return b.String()
}

// splitKey is a setting's key as its table and its name in the table.
func splitKey(k string) (table, key string) {
	i := strings.LastIndex(k, ".")
	if i < 0 {
		return "", k
	}
	return k[:i], k[i+1:]
}

// as is v, a setting's value, as the type its kind takes. The table pairs
// every kind with a value of that type, so another type is a mistake in the
// table and panics.
func as[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		panic(fmt.Sprintf("config: a setting's value is %T, not %T", v, t))
	}
	return t
}

func codeList(vs []string) string {
	q := make([]string, len(vs))
	for i, v := range vs {
		q[i] = "`" + v + "`"
	}
	return strings.Join(q, ", ")
}

// oneOf reports v at setting when it is not one of values, naming the
// closest when there is one.
func oneOf(setting, v string, values []string) Problems {
	if slices.Contains(values, v) {
		return nil
	}
	msg := fmt.Sprintf("%s is one of %s, not %q", setting, quoteList(values), v)
	if c, ok := near.Closest(v, values); ok {
		msg += fmt.Sprintf("; did you mean %q?", c)
	}
	return Problems{problem(setting, "%s", msg)}
}

func quoteList(vs []string) string {
	q := make([]string, len(vs))
	for i, v := range vs {
		q[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(q, ", ")
}

func problem(setting, format string, args ...any) Problem {
	return Problem{Key: strings.Split(setting, "."), Index: -1, Message: fmt.Sprintf(format, args...)}
}
