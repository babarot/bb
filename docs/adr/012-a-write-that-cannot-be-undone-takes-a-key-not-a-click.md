# ADR-012: A write that cannot be undone takes a key, not a click

## Status

Accepted

## Context

bb works with one key per operation: copying and moving between the panes is what it is for. A confirmation for every write would take that away. Two writes cannot be undone, though: overwriting a file and deleting for good. A stray click, or a click meant for something under a popup, must not do either.

## Decision

- Only writes that cannot be undone ask first: overwriting and deleting for good. Copying, moving, renaming, making a directory and trashing do not ask.
- Writes that cannot be undone are not done by the mouse. A click on their question tells which key to press, and only that key answers; enter does not delete for good.
- While files are marked, an operation acts on the marked files or is refused with the reason. It never acts on the file under the cursor alone.
- Once an operation is confirmed, its files are unmarked, whatever its outcome.

[jobs_test.go](../../internal/tui/jobs_test.go) holds a conflict that takes no click and a delete that asks.

## Alternatives

- Asking before every write, as a GitHub client does since every write there is final. bb's writes mostly can be undone, and asking would cost the one-key operation.
- Letting a click answer every question. A click on the wrong spot would overwrite or delete.

## Consequences

- A user who only uses the mouse cannot overwrite or delete for good.
- A new operation that cannot be undone has to ask first and take a key, not a click.
