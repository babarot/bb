# ADR-017: File operations are logged with their paths

## Status

Accepted

## Context

The question a file manager's log answers most is what happened to a file: was it trashed, moved, overwritten, and from where. A log without paths cannot answer it. A log printed to the terminal would also draw over the screen.

## Decision

- Each file operation is logged at info, one line each, with its paths. Reads are logged at debug.
- The log is written as JSON lines to a file under tfx's state directory, never to the terminal. Every line carries the run's ID, which is also part of the temporary names tfx leaves ([ADR-005](005-a-write-never-replaces-what-was-not-chosen.md)), so a leftover file can be traced to its run.
- What files hold is never logged, nor what is typed in a text box, except as the path of the file it names.
- The log area on the screen shows the same records as the log; nothing is written for the screen alone.

## Alternatives

- Logging operations without paths, or at debug. The log could not tell what was done to which file, which is what it is read for.

## Consequences

- The log holds the paths of the user's files. Pasting it into an issue shows them, and the docs that point to the log say so.
