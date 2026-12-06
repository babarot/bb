# ADR-022: Places are kept by tfx, not in the config file

## Status

Accepted

## Context

The list of volumes also shows places: directories a person goes to often, such as a folder on a share that is two levels down from its mount point. They have to last between runs, and they change while tfx runs: a person adds the directory they are in, or removes one they no longer use.

tfx reads its config file at start and never writes to it, apart from a template on the first run. It already keeps where the screen was split in a state file of its own ([internal/store](../../internal/store)).

## Decision

- Places are added and removed from the list of volumes, and kept by tfx in `places.json` under `$XDG_STATE_HOME/tfx`, beside the layout. The config file has no setting for them.
- The file holds an object whose `places` is a list of absolute paths, in the order they were added. A path that is not absolute and clean, or comes a second time, is left out when the file is read, and the log says how many were.
- The file is written whole or not at all, under another name and then renamed over the one there, after each change. A file that could not be read at start is not written over, so that what it holds is not lost.
- Places are not checked for being there when the list is shown: a place on a share that does not answer would block the list ([ADR-021](021-the-list-of-volumes-asks-no-network-mount.md)). One that is gone fails as a pane is taken to it, and the pane stays where it was.

[store_test.go](../../internal/store/store_test.go) holds the file, and [drives_test.go](../../internal/tui/drives_test.go) adding and removing.

## Alternatives

- A list of places in the config file. It can be kept in dotfiles and shared between machines, but every change would mean leaving tfx to edit a file and starting tfx again, and tfx would have to write to a file the person writes too.
- Places checked and marked as missing. It needs a call per place, which waits on a share that does not answer.

## Consequences

- Places do not travel with the config file: a second machine starts with none.
- Two tfx running at once keep the places of the one that changed them last.
- A later change to the file's shape has to read the object written here.
