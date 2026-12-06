# ADR-021: The list of volumes asks no mount

## Status

Accepted

## Context

The drives key opens a list of the volumes mounted, so that a pane can be taken to a share or a disk without typing its path. The list is wanted most when a share misbehaves: one that stops answering is still mounted, and still has to be listed so that the other volumes can be reached.

[ADR-004](004-the-volume-of-a-path-comes-from-the-mount-table.md) already keeps every call that would ask a mount out of the lookup of a path's volume. A list of volumes with their sizes is the obvious place to break that rule again, with a statfs per mount point.

On macOS, `getfsstat` with `MNT_NOWAIT` returns the sizes the kernel last knew along with each mount, without asking the mounts; on a Mac with two SMB shares mounted it returned their sizes at once. It also returns `MNT_DONTBROWSE`, the mark Finder hides a volume by: the system's own volumes, `/nix`, the recovery volume. Linux's `/proc/self/mountinfo` holds no sizes and no such mark.

## Decision

- The list of volumes is made from the mount table alone, as [ADR-004](004-the-volume-of-a-path-comes-from-the-mount-table.md) reads it. No call that asks a mount is made to list it, so a mount that does not answer is listed with the others, and only a pane taken into it waits.
- Sizes come from the table where it holds them (macOS). Where it does not (Linux), a local volume shown gets its size from statfs, and a network volume gets none.
- Which volumes are hidden follows the system: on macOS the mark Finder uses; on Linux, which has none, the rule in [mountinfo.go](../../internal/fs/mountinfo.go), which shows `/`, what is mounted for a person, and network volumes outside the system's directories.
- The table is read through the engine, from a command, as every other read is ([ADR-001](001-only-the-engine-touches-the-disk.md)); the list draws a state where it has not come yet.

[volume_darwin_test.go](../../internal/fs/volume_darwin_test.go) and [mountinfo_test.go](../../internal/fs/mountinfo_test.go) hold the reading of the table, and [drives_test.go](../../internal/tui/drives_test.go) the list.

## Alternatives

- statfs on each mount point for its size. It is what most file managers do, and it blocks on a share that does not answer, the case the list matters most in.
- Listing every mount. On macOS that is more than ten system volumes before the first disk a person mounted, and none of them is a place to go.

## Consequences

- A size on macOS may be stale for a mount that stopped answering; it is the last the kernel knew.
- On Linux a network volume shows no size, and the hidden rule has to learn new places the system mounts things, or they are listed.
