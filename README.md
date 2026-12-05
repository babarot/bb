# bb

A two-pane file manager for the terminal: copy and move between two panes with one key, on local disks and on mounted volumes such as SMB shares.

![bb copying two files between the panes, with a preview of a picture](docs/demo.gif)

bb is at an early stage. It shows two panes you move in and between with the keys or the mouse. `c` copies and `m` moves the marked files (`space`), or the one under the cursor, to the other pane; `d` sends them to the trash with the command of the config file, and `D` deletes them for good once you say yes. `r` renames, `K` makes a directory, and `J` lists the jobs. `?` lists the keys, and `ctrl+p` runs any action by its name.

The border between the panes, and the top of a preview below them, can be dragged with the mouse; bb keeps where they were in `$XDG_STATE_HOME/bb/layout.json` for the next run.

`v` shows the file under the cursor in place of the other pane, or below both panes with `position = "split"` under `[preview]`: text highlighted, a binary file as hex, and an image drawn by the terminal where it speaks the kitty graphics protocol (kitty, Ghostty), in half blocks elsewhere. `enter` on a file opens it in the viewer, which the movement keys scroll and `esc` closes.

`/` searches the names in the pane as you type, and `n` goes to the next match. With `migemo_dict` under `[search]` set to C/Migemo's dictionary (`share/migemo/utf-8/migemo-dict` of the cmigemo package), romaji finds Japanese names too: `kanji` finds 漢字.

`e` opens the marked files, or the one under the cursor, in `$EDITOR`, `O` opens them with the system's default app, and `Y` copies their paths. Commands of your own go under `[[actions]]` in the config file, each with a name, a key if you want one, and the program and its arguments, in which `{path}`, `{name}`, `{paths}`, `{dir}` and `{other}` are replaced; they run without a shell, so a name with a space stays one argument.

`enter` on a zip opens it as a read-only directory, which `c` copies out of; `U` extracts the zip under the cursor to a directory beside it. An entry whose path is absolute or goes up out of the zip is left out, a link in it is not made, and a name a Windows zip wrote in Shift_JIS is read as such.

A copy never replaces a file you did not choose to replace: a file is written under a temporary name and given its own only if nothing took it meanwhile, a file you chose to overwrite is replaced only if it is still the one you saw, and a move across volumes deletes a source only once all of it is copied, and only the files unchanged since.

## Build

```console
$ go build -o bb .
$ ./bb [directory]
```

## Configuration

bb reads `~/.config/bb/config.toml` and stops with the place of any mistake in it. `bb config reference` prints every setting; [docs/reference/configuration.md](docs/reference/configuration.md) describes them.

## Development

The tasks are in `mise.toml`: `mise run test`, `mise run lint`, `mise run vuln`. The layers of the code are in [docs/architecture.md](docs/architecture.md).

The recording above is made with [VHS](https://github.com/charmbracelet/vhs): `vhs demo/demo.tape` runs bb from `demo/` on a made-up home directory, written to a temporary directory with fixed contents and times and removed on quit, and writes `docs/demo.gif`.
