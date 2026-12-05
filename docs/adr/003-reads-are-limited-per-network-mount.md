# ADR-003: Reads are limited per network mount

## Status

Accepted

## Context

Reads run away from the screen ([ADR-001](001-only-the-engine-touches-the-disk.md)) and a read left behind keeps running until its call returns ([ADR-002](002-only-the-latest-read-of-a-pane-is-shown.md)). Without a limit, a user moving through directories on a slow share starts more and more reads against it. With one limit for every network volume, two reads stuck on a share that stopped answering held every place, and reads of every other share waited behind them.

## Decision

- Reads are limited per kind of volume: local disks and network volumes have separate limits, so a slow share never makes a local read wait.
- Each network mount point has a limit of its own. A read stuck on a mount that stopped answering holds only that mount's places.
- Within a limit, the reads the user asked for go first, then those of rows on the screen, then the rest.
- The limits are constants, not settings: no reason has been found for users to tune them.
- The limits are on the reads of directories that panes show. The preview's and the viewer's reads of a file are not limited; they are canceled when the cursor leaves the file, and only the latest is shown ([ADR-002](002-only-the-latest-read-of-a-pane-is-shown.md)).

[engine_test.go](../../internal/engine/engine_test.go) holds these rules, including a stuck mount that holds only itself.

## Alternatives

- One limit for all network volumes. Two stuck reads stopped every share.
- Limiting the calls that ask a path for its volume, so that they cannot pile up. With a few stuck, every read, local ones included, waited for a place; [ADR-004](004-the-volume-of-a-path-comes-from-the-mount-table.md) removes those calls instead.

## Consequences

- A read stuck on a mount keeps its goroutine and its place until the call returns, which may be never; only that mount is slower for it.
- With many mounts in use, more reads run at once in total than any one limit says.
- Moving the cursor through files on a share that stopped answering leaves one stuck preview read per file, outside any limit.
