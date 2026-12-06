# ADR-006: A move removes a source only once verified

## Status

Accepted

## Context

A move to another volume is a copy followed by a removal. A file can be written while it is being copied (a download, a log), files can be added to a directory after it was walked, and an extended attribute can hold content (macOS keeps a resource fork as one). Removing a source after checking it leaves a moment in which another file put at its name is removed instead.

## Decision

- A move copies and removes only when the source and the destination are on different devices, or the rename returns `EXDEV`. Any other error fails the move.
- Across volumes, a source is removed only after all of its top-level item (the file or directory the user marked) has been copied ([ADR-005](005-a-write-never-replaces-what-was-not-chosen.md)), so that a stop or a failure leaves the source whole. Files that were skipped stay at the source, and so do the directories that hold them.
- On one volume, a directory moved onto a directory of the same name is merged by renaming its entries one at a time. A stop or a failure leaves some entries moved and the rest at the source; each entry is whole in one place or the other.
- Each source file is first moved aside, exclusively, to `.tfx-old-<run>-<n>`. Then it is compared with what was copied (size, modification time, inode), and its extended attributes that hold content must be at the destination with the same values. Only then is it removed. When anything differs, it goes back to its name, or the user is told the name it is under.
- A directory is never removed as a tree. Only the files copied are removed, one at a time, and a directory is removed with `rmdir` only when it is empty and its own extended attributes that hold content are at the destination. A directory left with files is kept and named.
- When the list of a file's extended attributes cannot be read, they count as not copied, and the source is kept.
- Extended attributes that the system manages (provenance, quarantine and the like) do not hold content. Failing to copy them is a warning and does not keep the source; which names count is a list in [write.go](../../internal/fs/write.go).
- A source directory merged into an existing one, on one volume too, is removed only by the `rmdir` rule above.

[jobs_test.go](../../internal/engine/jobs_test.go) holds these rules: a partly copied source is kept, only what was copied is removed, and a directory with content in its attributes is kept.

## Alternatives

- `Lstat` the source and remove it when it matches. A file put at its name between the two would be removed.
- `os.RemoveAll` on the source directory. It removes files added after the walk, and files that were skipped.
- Stopping a move whenever an extended attribute cannot be copied. On macOS most downloaded files carry attributes a normal user cannot write, so moves would never finish.

## Consequences

- A file written during the move stays at its source as well as at the destination, and the user has to choose.
- On a volume whose inode numbers are not stable, every move keeps its sources. On macOS SMB shares they were measured stable.
