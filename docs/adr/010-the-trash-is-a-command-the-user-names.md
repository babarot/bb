# ADR-010: The trash is a command the user names

## Status

Accepted

## Context

People keep their trash in different ways: gomi, trash-cli, the Finder's trash, a directory of their own. A file manager that builds one in makes everyone else's trash a second one, and one that depends on a tool makes that tool a requirement.

When no trash is set, a delete key could quietly fall back to deleting for good, which cannot be undone.

## Decision

- tfx has no trash of its own and names no trash tool in its code. `command` under `[trash]` in the config file is the program and its arguments; `{paths}` there is replaced by the paths to trash, each as its own argument. The command is run as [ADR-014](014-commands-run-without-a-shell.md) says.
- The paths are given to the command at once, split into several runs only where they pass the system's limit on the length of arguments.
- A run that succeeds while a file is still at its path is a failure for that file.
- When no trash command is set, trashing is refused with the reason. It never falls back to deleting for good, which is a separate action that asks first ([ADR-007](007-deleting-for-good-follows-no-link.md), [ADR-012](012-a-write-that-cannot-be-undone-takes-a-key-not-a-click.md)).

[command_test.go](../../internal/command/command_test.go) holds the splitting, and [jobs_test.go](../../internal/engine/jobs_test.go) a trash run that leaves files behind.

## Alternatives

- Building gomi, or a trash of tfx's own, into tfx. It ties tfx to one way of keeping a trash.
- Deleting for good when no trash is set. A user who has not set one loses files with the key they expected to be safe.

## Consequences

- A new user has to set a trash command before the trash works.
- tfx cannot tell what a trash command did with a file beyond whether it is still at its path; restoring from the trash is the tool's business.
