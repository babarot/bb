# bb

A two-pane file manager for the terminal: copy and move between two panes with one key, on local disks and on mounted volumes such as SMB shares.

bb is at an early stage. It shows two panes you move in and between with the keys or the mouse, and renames a file with `r`; copying, moving and deleting come next. `?` lists the keys, and `ctrl+p` runs any action by its name.

## Build

```console
$ go build -o bb .
$ ./bb [directory]
```

## Configuration

bb reads `~/.config/bb/config.toml` and stops with the place of any mistake in it. `bb config reference` prints every setting; [docs/reference/configuration.md](docs/reference/configuration.md) describes them.

## Development

The tasks are in `mise.toml`: `mise run test`, `mise run lint`, `mise run vuln`. The layers of the code are in [docs/architecture.md](docs/architecture.md).
