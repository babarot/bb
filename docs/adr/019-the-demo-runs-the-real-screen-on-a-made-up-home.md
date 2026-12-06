# ADR-019: The demo runs the real screen on a made-up home

## Status

Accepted

## Context

The README shows tfx in a recording. A recording made on a real home directory shows private names and changes with the day it is made; a screen drawn by other code than tfx's drifts from what tfx does.

## Decision

- [demo](../../demo) runs tfx's own engine and screen on a made-up home directory, written to a new temporary directory with fixed contents and times and shown at `/home/demo`. Its clock is fixed too.
- [The demo's file system](../../demo/internal/recording) maps every path into that directory, and no path leads outside it. Its trash moves files into the directory.
- tfx itself has no flag or switch for the demo; everything made up lives under `demo/`.
- The demo's file system answers only what the engine asks, and does not embed the real one, so a new method the engine needs fails to build the demo until the demo answers it.
- The temporary directory is removed when the demo ends.

## Alternatives

- A switch in tfx that serves made-up files. It puts code into tfx that no user runs, and a path past the switch would reach the real disk.
- Recording on a real directory. It shows private names, and cannot be made again the same.

## Consequences

- A change to the engine's file system interface is answered in the demo too.
- When the demo is killed in a way it cannot catch, its temporary directory is left; it holds only made-up files.
