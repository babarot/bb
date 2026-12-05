# ADR-011: Names are used as the disk has them, and shown in NFC

## Status

Accepted

## Context

macOS SMB shares can return names in NFD, and a name normalized to NFC may then fail to open. Names from shares and zip files can also hold control characters and escape sequences that would drive the terminal if printed, and characters that reverse the direction of text.

## Decision

- A file keeps two names: the bytes on disk, and the name it is shown by. Every operation, and the cursor's tie to a file ([ADR-002](002-only-the-latest-read-of-a-pane-is-shown.md)), uses the bytes on disk as they are.
- The name shown is made by [internal/name](../../internal/name): control characters, characters that change the direction of text, and bytes that are not UTF-8 are made visible as text, then the whole name is normalized to NFC. Nothing from a name reaches the terminal as a control sequence.
- A text box takes no control characters and no characters that change the direction of text, typed or pasted.
- A rename starts from the name shown. When what was typed is unchanged, nothing is renamed; otherwise the new name is what was typed. Confirming without a change would otherwise turn an NFD name into NFC, or a name with control characters into their visible form.

[name_test.go](../../internal/name/name_test.go) holds what names are shown as, and [tui_test.go](../../internal/tui/tui_test.go) that names are drawn safely.

## Alternatives

- Normalizing names to NFC everywhere. Files on shares that return NFD could no longer be opened.
- Removing control characters from names shown, without a trace. Two different names could look the same, and the user could not tell what is really there.

## Consequences

- Two files whose names differ only in NFC and NFD look the same on the screen.
- Width is measured on the name shown, so every column that holds a name uses it, not the bytes on disk.
