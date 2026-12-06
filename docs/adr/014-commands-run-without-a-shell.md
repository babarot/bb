# ADR-014: Commands run without a shell

## Status

Accepted

## Context

tfx runs programs: the trash command, commands the user defines under `[[actions]]`, the editor, and the system's default app. They get file names, which can hold spaces, quotes and shell metacharacters. Through a shell, such a name splits into several arguments or runs as a command.

A program can also start children of its own, which outlive it when only the program is stopped.

## Decision

- Every program tfx runs is run by [internal/command](../../internal/command), without a shell; `os/exec` is reached from nowhere else ([arch_test.go](../../arch_test.go)).
- The placeholders of a command are replaced argument by argument, so a file name stays one argument. A list of paths is replaced only as an argument of its own, and what a path holds is never replaced again. An action whose arguments would pass the system's limit is refused with the reason, since splitting it could change what it means.
- An action runs in the directory of the active pane.
- Each program that runs in the background (the trash, actions that are not interactive, the default app) runs in a process group of its own, and stopping it kills the whole group.
- A command that needs the terminal (`interactive`, and the editor) is given it, and tfx's screen comes back when it ends. It stays in tfx's process group, so that the terminal's job control and signals reach it as they would from a shell; tfx does not stop it. Images drawn by the terminal are taken down first.

[action_test.go](../../internal/command/action_test.go) holds the replacing and the stopping of a group.

## Alternatives

- `sh -c` with the paths quoted. Quoting has to be right for every shell and every name, and one mistake runs a name as a command.

## Consequences

- A pipe or a redirection in an action is written as an explicit `sh -c` of the user's own, quoting included.
- An argument cannot hold the text of a placeholder literally (a jq expression with `{name}`); no way to escape it is offered.
