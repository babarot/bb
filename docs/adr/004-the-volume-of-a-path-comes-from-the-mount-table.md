# ADR-004: The volume of a path comes from the mount table

## Status

Accepted

## Context

tfx treats network volumes differently from local disks: they have their own limits on reads ([ADR-003](003-reads-are-limited-per-network-mount.md)), changes on them are polled, and an error there may hide a step that took effect ([ADR-008](008-an-unknown-outcome-is-reported-not-cleaned-up.md)). It has to know which volume a path is on before it reads it.

Asking the path itself, with statfs, blocks when the mount has stopped answering. Every visit to such a mount then left one more goroutine stuck in that call, with no bound.

Change notifications do not cover network volumes: SMB does not tell a client of changes made from another machine. On macOS, watching a directory opens one file descriptor per entry.

## Decision

- The volume of a path is looked up in the mount table the kernel already holds: `getfsstat` with `MNT_NOWAIT` on macOS, `/proc/self/mountinfo` on Linux. tfx makes no call that asks the mount to decide which volume a path is on.
- On macOS a volume is a network one when its mount lacks `MNT_LOCAL`, which also catches macFUSE and sshfs. On Linux it is decided by the file system type, from the list in [mountinfo.go](../../internal/fs/mountinfo.go).
- Symbolic links in a path are followed only while the path is on a local volume, and a mount point is never stat'ed.
- On macOS each mount point is matched under `/System/Volumes/Data` too, in both directions, since firmlinks give a path two spellings.
- Local directories are watched for changes. Network volumes are polled, and so are local directories a watch cannot hold (on macOS, those with too many entries). A watch that ends, because the directory went away or a read failed, falls back to polling until the next read succeeds. The poll intervals are constants.

[volume_darwin_test.go](../../internal/fs/volume_darwin_test.go) and [mountinfo_test.go](../../internal/fs/mountinfo_test.go) hold the lookup and the links.

## Alternatives

- statfs on each path. It blocks on a mount that does not answer, and goroutines pile up.
- Allowing only a few statfs calls at once. When those few were stuck, every read waited, local ones too.
- Watching network volumes like local ones. Changes made from another machine would not show, and the listing would stay stale without a sign.

## Consequences

- A path spelled with a case the mount table does not use (`cd /volumes/home` in a shell) does not match its mount point and is taken as local; if that share stops answering, the view waits for it. Paths reached from a listing keep the mount table's spelling.
- A new kind of network file system on Linux has to be added to the list of types, or it is treated as local.
