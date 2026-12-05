# ADR-018: Names come first only where each entry costs a call

## Status

Accepted

## Context

A directory on a network share takes long to read the first time. Showing names before sizes and dates helps only where reading names is much faster than reading everything.

On a macOS SMB share with 5,000 entries, a first read took 4.5 seconds with `getattrlistbulk`, which reads names, kinds, sizes and dates together; 4.5 seconds for names alone; and 32.7 seconds with one `Lstat` per entry. Later reads took under 0.02 seconds each way. On Linux, bb reads names, then calls `Lstat` once per entry.

## Decision

- On Linux, opening a directory on a network volume ([ADR-004](004-the-volume-of-a-path-comes-from-the-mount-table.md)) sends its names and kinds first, then the full listing. macOS does not, since its bulk read takes no longer than names alone.
- Names come first only for the first listing of an open, never for a reload or a poll.
- Cells not yet read show a still mark, not a spinner.
- A read that fails after its names have been shown goes back to where the user came from, as if the directory could not be entered.
- A file opened from a row whose size is not yet known is read again once its size arrives.

[engine_test.go](../../internal/engine/engine_test.go) and [partial_test.go](../../internal/tui/partial_test.go) hold these rules.

## Alternatives

- Names first on macOS too. It shows nothing sooner and draws the screen twice.
- Names first on every read. A reload would blank the sizes and dates of a listing already shown.

## Consequences

- While only names are shown, renaming a row does not keep the cursor on it, and the total of marked sizes counts nothing for those rows. Both last until the full listing arrives.
