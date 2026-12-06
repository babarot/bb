# ADR-007: Deleting for good follows no link

## Status

Accepted

## Context

Deleting for good walks a tree and removes what is in it. Walking it by path follows whatever the path names at each step: if a directory in it is replaced by a symbolic link while the walk runs, a walk by path goes on into the link's target and deletes files outside the tree the user chose.

## Decision

- [RemoveTree](../../internal/fs/remove.go) deletes a tree by file descriptors. Each directory is opened with `O_NOFOLLOW|O_DIRECTORY` relative to its parent, its device and inode are compared with what was listed, and its entries are removed with `unlinkat`, one at a time.
- No other code deletes a tree, and nothing calls `os.RemoveAll` on a user's file.
- Deleting for good is a separate action from the trash, and asks first ([ADR-010](010-the-trash-is-a-command-the-user-names.md), [ADR-012](012-a-write-that-cannot-be-undone-takes-a-key-not-a-click.md)).

[write_test.go](../../internal/fs/write_test.go) swaps a directory for a link during the walk and checks that the link's target survives.

## Alternatives

- `os.RemoveAll`, or a walk by path. Both follow a directory replaced by a link.

## Consequences

- RemoveTree is written against the Unix calls tfx builds for (macOS and Linux); another system needs its own.
- A directory replaced during the walk is left, and named, rather than removed.
