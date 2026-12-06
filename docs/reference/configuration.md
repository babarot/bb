<!-- Made from internal/config/settings.go and internal/tui/keymap/keymap.go by go test ./internal/app -run TestReference -update. Do not edit. -->

# Configuration

tfx reads `$XDG_CONFIG_HOME/tfx/config.toml` (`~/.config/tfx/config.toml`). It writes the file on the first run with no setting in it: a setting left out takes its default. `tfx config reference` prints every setting at its default.

A mistake stops tfx with where it is, as `file:line:col`, and the line marked.

## [preview]

The preview of the file under the cursor.

### preview.position

one of `other`, `split` · Default: `"other"`

Where the preview is shown: "other" in place of the other pane, "split" below both panes.

## [tabs]

The tabs of each pane, above it: up to nine, each a directory of its own with its own cursor and marks.

### tabs.show_numbers

`true` or `false` · Default: `true`

Put each tab's number before its name: the keys of tab_1 to tab_9 (1 to 9) show the tab of that number.

### tabs.new_dir

one of `current`, `home`, `start` · Default: `"current"`

The directory a new tab opens: "current" that of the tab shown, "home" the home directory, "start" the one tfx started in.

## [trash]

Sending files to the trash. tfx runs a command for it, since the trash works differently on each system and for each person: gomi, trash-cli's trash-put, macOS's trash.

### trash.command

list of strings: a command and its arguments · Example: `["gomi", "{paths}"]`

The command that sends files to the trash, and its arguments. {paths} becomes the paths, one argument each. It is run without a shell. With none set, the trash key does nothing but say so: deleting instead could not be undone.

## [search]

Searching the names in a pane as they are typed.

### search.migemo_dict

path, or `"off"` · Default: `"off"`

A migemo dictionary, so that a search typed in romaji finds Japanese names, or "off". It is C/Migemo's migemo-dict in UTF-8, which the cmigemo package installs (share/migemo/utf-8/migemo-dict); ~ is the home directory.

## [theme]

The colors. tfx uses the theme's colors alone, not LS_COLORS, so a file looks the same on every terminal.

### theme.dark

one of `default`, `latte` · Default: `"default"`

The theme on a dark terminal background.

### theme.light

one of `default`, `latte` · Default: `"latte"`

The theme on a light terminal background.

## [log]

The log file, under $XDG_STATE_HOME/tfx/logs (~/.local/state/tfx/logs). It names the files each operation acted on, so read it before you paste it anywhere.

### log.level

one of `debug`, `info`, `warn`, `error` · Default: `"info"`

What is written to the log file. --debug and TFX_LOG_LEVEL win over it.

## [[actions]]

Commands of your own, run on the files of the active pane, in its directory, without a shell, so that a name with spaces stays one argument. Each [[actions]] has a name, which the command palette (ctrl+p) runs it by; key, a key that runs it from a pane, which may not be one a pane already reads (free it under [keys] first); run, the program and its arguments; interactive = true to give it the terminal until it ends, as an editor needs; and confirm = true to be asked first. With files marked, an action runs on them, and one that takes {path} or {name}, a single file, is refused. Braces that are not one of these, as awk's {print}, are left as they are.

| Placeholder | Becomes |
|---|---|
| `{path}` | the path of the file under the cursor |
| `{name}` | its name |
| `{dir}` | the directory of the active pane |
| `{other}` | the directory of the other pane |
| `{paths}` | the paths of the marked files, or of the file under the cursor, one argument each |

Example:

```toml
[[actions]]
key = "z"
name = "zip the marked files"
run = ["zip", "-r", "archive.zip", "{paths}"]
confirm = true
```

## [keys]

The keys of each action, by the action's name: a key, a list of keys, or [] to leave the action with none. Keys are written as Bubble Tea reads them: "a", "A", "enter", "ctrl+p". A key set for an action is taken from the action that has it by default. ctrl+c and esc cannot be bound.

### Everywhere

| Action | Keys | Does |
|---|---|---|
| `quit` | `q` | quit |
| `help` | `?` | keys |
| `palette` | `ctrl+p` | commands |
| `preview` | `v` | preview |
| `drives` | `L` | drives |
| `jobs` | `J` | jobs |

### Moving, everywhere

| Action | Keys | Does |
|---|---|---|
| `up` | `up`, `k` | up |
| `down` | `down`, `j` | down |
| `top` | `home`, `g` | top |
| `bottom` | `end`, `G` | bottom |
| `page_up` | `pgup`, `ctrl+u` | page up |
| `page_down` | `pgdown`, `ctrl+d` | page down |

### In a pane

| Action | Keys | Does |
|---|---|---|
| `open` | `enter`, `l` | open |
| `parent` | `backspace`, `h` | parent |
| `switch_pane` | `tab` | pane |
| `mark` | `space` | mark |
| `copy` | `c` | copy |
| `move` | `m` | move |
| `trash` | `d` | trash |
| `delete` | `D` | delete |
| `rename` | `r` | rename |
| `mkdir` | `K` | make a directory |
| `extract` | `U` | extract |
| `edit` | `e` | $EDITOR |
| `open_app` | `O` | default app |
| `copy_path` | `Y` | copy path |
| `retry` | `R` | retry |
| `search` | `/` | search |
| `search_next` | `n` | next match |
| `new_tab` | `t` | new tab |
| `close_tab` | `x` | close tab |
| `next_tab` | `]` | next tab |
| `prev_tab` | `[` | previous tab |
| `tab_1` | `1` | tab 1 |
| `tab_2` | `2` | tab 2 |
| `tab_3` | `3` | tab 3 |
| `tab_4` | `4` | tab 4 |
| `tab_5` | `5` | tab 5 |
| `tab_6` | `6` | tab 6 |
| `tab_7` | `7` | tab 7 |
| `tab_8` | `8` | tab 8 |
| `tab_9` | `9` | tab 9 |

### In a popup that lists things

| Action | Keys | Does |
|---|---|---|
| `choose` | `enter` | choose |

### In a popup that asks yes or no

| Action | Keys | Does |
|---|---|---|
| `confirm` | `y` | yes |

### When a job finds a file already there

| Action | Keys | Does |
|---|---|---|
| `overwrite` | `o` | overwrite |
| `skip` | `s` | skip |
| `keep_both` | `r` | keep both |

### In the list of jobs

| Action | Keys | Does |
|---|---|---|
| `stop_job` | `x` | stop |

### In the list of volumes

| Action | Keys | Does |
|---|---|---|
| `add_place` | `a` | add a place |
| `remove_place` | `d` | remove a place |

### In a text box

| Action | Keys | Does |
|---|---|---|
| `accept` | `enter` | accept |
| `erase` | `backspace` | erase |
| `erase_word` | `ctrl+w` | erase word |
