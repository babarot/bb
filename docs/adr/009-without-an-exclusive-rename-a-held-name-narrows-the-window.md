# ADR-009: Without an exclusive rename, a held name narrows the window

## Status

Accepted

## Context

[ADR-005](005-a-write-never-replaces-what-was-not-chosen.md) gives a file its name only by an exclusive rename. Some file systems have none, and some have no hard links either; network shares were expected to be among them. Refusing to rename or move there would leave bb unable to rename or move anything on such a share, and shares are what bb is for.

On a macOS SMB share it was measured that the exclusive rename works, that renaming over an empty file works, that renaming a directory over an empty one is refused, and that swapping two files is not supported.

## Decision

- On a volume without an exclusive rename, [Commit](../../internal/fs/write.go) first takes the name with an empty file (`O_CREAT|O_EXCL`) or an empty directory (`mkdir`), both of which fail when something is there. It notes what it made, checks that the name still holds that empty one, unchanged, and renames over it.
- A file bb wrote under its temporary name may instead be linked to its name and unlinked from the temporary one, which also fails when the name is taken. That is not done for a user's file ([ADR-005](005-a-write-never-replaces-what-was-not-chosen.md)).
- The window is accepted: from taking the name until the rename, a file another program puts at that name in place of the empty one (an empty file or directory that passes the check), or one put there between the check and the rename, is lost. It is limited to that moment and to that name.
- When the rename fails, the empty one is removed only while it is still the one made, and still empty.

[write_test.go](../../internal/fs/write_test.go) holds the way over an empty file and by link, and [network_test.go](../../internal/fs/network_test.go) checks a real share when `BB_NETWORK_DIR` names a directory on one.

## Alternatives

- Refusing to rename and move where there is no exclusive rename. bb could not change files on such shares.
- `Lstat` the name, then a plain rename. The window then covers any file at that name, not only one put there in the moment over bb's empty one.

## Consequences

- Where renaming over an empty directory is refused, as on APFS and SMB shares, a directory cannot be moved this way, and the move fails with the empty directory removed.
- A crash between taking the name and renaming leaves an empty file or directory at the real name ([ADR-008](008-an-unknown-outcome-is-reported-not-cleaned-up.md)).
