# ADR-013: One popup at a time, and a question waits for it

## Status

Accepted

## Context

A job asks a question when it meets a conflict ([ADR-001](001-only-the-engine-touches-the-disk.md)), and the question can come at any moment: while the user types a new name in a popup, or a search in the status line. Opening it over them hides what is being typed, and a key typed for them could answer the question instead (`o` would overwrite).

Each popup reading its own keys also leads to popups that disagree on what esc, enter or a click does.

## Decision

- One popup is open at a time. A question from a job waits while another popup is open or a search is being typed, and the job shows that it is waiting.
- Closing a question without an answer leaves the job waiting for it; the question can be opened again.
- A popup declares the parts it holds (a text box, a list to choose from, a body to read), and one layer reads keys and the mouse for every popup in the same way. A popup reads no key itself.
- A popup keeps the place it opened at while it is open, and is placed again only on a resize.

[popup.go](../../internal/tui/popup.go) holds the layer, and [search_test.go](../../internal/tui/search_test.go) a question that waits for a search.

## Alternatives

- Opening a question over what is open. It hides the text being typed, and a typed key can answer it.
- Letting each popup read its keys. Keys that should work the same differ from popup to popup.

## Consequences

- A job can wait for a long time while the user types; the wait is shown, not hidden.
- A new popup is a new set of parts, not new key handling; one that needs a part the layer lacks adds it to the layer.
