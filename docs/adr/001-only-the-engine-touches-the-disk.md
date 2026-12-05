# ADR-001: Only the engine touches the disk

## Status

Accepted

## Context

bb is meant for mounted volumes such as SMB shares as much as for local disks. On a share, reading a directory with one stat per entry took from 12 to 31 seconds in a first test, and a call into a share that stops answering may not return at all. The screen runs in Bubble Tea's update loop: a read made there freezes every key and every frame until it returns.

Several parts want the same facts at once: both panes, the preview, the jobs that copy and move, and the watches that notice changes. If each read the disk on its own, none would know whether what it holds is still the latest, and each would have to handle hung calls, errors and system differences again.

## Decision

- The screen never reads or changes the file system itself. It asks [internal/engine](../../internal/engine), which reads through [internal/fs](../../internal/fs) away from the screen's goroutine and sends what it read as messages. A listing, once sent, is the screen's and is never changed by the engine.
- Every file operation that can take long (copy, move, trash, delete, make a directory, extract) runs as a job of the engine. A job tells its state and progress as events, and a conflict stops it as a question that waits for an answer. A rename is one step, and the engine makes it directly, off the screen's goroutine, holding the directory's reads until it is done; it is not a job, so it is neither stopped nor retried.
- What an operation may do is decided by [internal/policy](../../internal/policy) from facts alone: what the source and the destination are, whether they are the same file, whether one is inside the other, whether they are on one volume. Policy touches no file, so every case is tested without a disk.
- The differences between system calls stay in internal/fs. The engine and policy see bb's own error values ("something is there", "another volume", "the outcome is not known") and do not import `syscall`.
- Running a program is the job of [internal/command](../../internal/command) alone. The engine is given the trash as a function and does not run programs.

These boundaries are the layer table of [arch_test.go](../../arch_test.go), written out in [docs/architecture.md](../architecture.md); the test fails when the screen imports internal/fs, or when a package other than those listed reaches `os/exec` or `syscall`.

## Alternatives

- Reading in a Bubble Tea command where the screen needs it. It keeps the screen responsive, but nothing would hold the generation of a directory or the limits on reads at once, so results could arrive out of order and a hung share could take every read.
- Deciding inside the code that makes the system calls. The rules about conflicts and moves could then be tested only on a real disk, and every system difference would leak into them.

## Consequences

- A feature that reads or changes files adds a method to the engine's file system interface and to internal/fs, and every made-up file system (the tests', the demo's) has to answer it.
- The screen always has a state where it has asked and not heard back, and has to draw it.
