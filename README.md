# tfx

A two-pane file manager for the terminal: copy and move between two panes with one key, on local disks and on mounted volumes such as SMB shares.

![tfx copying two files between the panes, with a preview of a picture and a second tab](docs/demo.gif)

tfx is at an early stage.

- Two panes, moved in and between with the keys or the mouse; the border between them can be dragged
- Up to nine tabs in each pane, each a directory with its own cursor and marks
- Copy, move, trash, delete, rename and make a directory, run as jobs you can list and stop
- A copy never replaces a file you did not choose to replace
- Local disks and mounted volumes such as SMB shares, read without stopping the screen
- `L` lists the volumes mounted with their free space, and the places you keep, to go to
- A preview and a viewer: text highlighted, binary as hex, images in the terminal
- Search as you type, with romaji finding Japanese names through migemo
- Zip files opened as read-only directories, and extracted
- Your own commands in the config file, and `$EDITOR` and the default app on the files
- `?` lists the keys, and `ctrl+p` runs any action by its name

## Configuration

tfx reads `~/.config/tfx/config.toml` and stops with the place of any mistake in it. `tfx config reference` prints every setting; [docs/reference/configuration.md](docs/reference/configuration.md) describes them.

## Development

The tasks are in `mise.toml`: `mise run build`, `mise run test`, `mise run lint`, `mise run vuln`. The layers of the code are in [docs/architecture.md](docs/architecture.md).

The recording above is made with [VHS](https://github.com/charmbracelet/vhs): `vhs demo/demo.tape` runs tfx from `demo/` on a made-up home directory, written to a temporary directory with fixed contents and times and removed on quit, and writes `docs/demo.gif`.
