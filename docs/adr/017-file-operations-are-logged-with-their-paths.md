# ADR-017: File operations are logged with their paths

## Status

Accepted

## Context

The question a file manager's log answers most is what happened to a file: was it trashed, moved, overwritten, and from where. A log without paths cannot answer it. A log printed to the terminal would also draw over the screen.

## Decision

- Each file operation (copy, move, trash, delete, overwrite, rename, make a directory, extract) is logged at info, one line each, with its paths. Reads are logged at debug.
- The log is written as JSON lines to a file under bb's state directory, never to the terminal. Every line carries the run's ID, which is also part of the temporary names bb leaves ([ADR-005](005-a-write-never-replaces-what-was-not-chosen.md)), so a leftover file can be traced to its run.
- What files hold, and what is typed in a text box, are never logged.
- The log area on the screen shows the same records as the log; nothing is written for the screen alone. The attribute keys are constants of [internal/logging](../../internal/logging).

## Alternatives

- Logging operations without paths, or at debug. The log could not tell what was done to which file, which is what it is read for.

## Consequences

- The log holds the paths of the user's files. Pasting it into an issue shows them, and the docs that point to the log say so.
