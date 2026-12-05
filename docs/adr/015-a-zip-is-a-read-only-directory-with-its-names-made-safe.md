# ADR-015: A zip is a read-only directory, with its names made safe

## Status

Accepted

## Context

Opening a zip to look inside and copy a few files out is common, and so are zips made on Windows: names in Shift_JIS without a flag, backslashes as separators, every file writable by everyone. A zip's entries can also name absolute paths, drive letters, or paths that go up out of the zip, and hold links; extracted as they are, they write outside the place the user chose.

## Decision

- The inside of a zip is read as a directory, at the path of the zip followed by `:` and the path inside. The engine and its jobs read it as any directory, and copying out of it, or extracting it, is an ordinary copy job with its conflicts, temporary names and exclusive commits ([ADR-005](005-a-write-never-replaces-what-was-not-chosen.md)).
- A zip is never written. [archivefs.go](../../internal/app/archivefs.go) refuses every write into a zip, wherever it comes from, and [internal/archive](../../internal/archive) only reads.
- Entries with an absolute path, a drive letter, a NUL, or a path that goes up out of the zip are left out and logged. Of a file and a directory with one name, the directory is kept. A link is listed but never made.
- A name with no UTF-8 flag that is not UTF-8 is read as Shift_JIS, as Windows writes it, with its backslashes taken as separators. The group and other write bits of a mode are dropped.

[archive_test.go](../../internal/archive/archive_test.go) holds the names, and [the screen's](../../internal/tui/archive_test.go) that a zip is no destination.

## Alternatives

- Extracting a zip to a temporary directory to show it. It writes a whole zip to look at one file, and leaves files behind.
- Writing into zips. It needs rewriting the archive, which none of the guarantees of [ADR-005](005-a-write-never-replaces-what-was-not-chosen.md) cover.

## Consequences

- A real directory whose name ends in `.zip:` cannot be entered.
- A zip inside a zip is not opened as a directory.
