# Coding Standards

Read when reviewing a diff, not while writing one. Each heading is a question to
ask of the change; the examples are real defects that shipped past review once.

## Does every status hold across every path?

`symlinkr` records one status per result. A status is only done when it is
reachable from:

- a single entry and a `recursive: true` entry
- apply and `-r`
- a real run and `--dry-run`

`missing` was wired into single entries only, so an absent source directory
exited 1 as `failed` while an absent source file exited 0 as `missing`.

## Does every dry-run branch leave the filesystem untouched?

A `--dry-run` result must not create, remove, or replace anything — including
the `-f` branches that delete a file or directory. Each such branch needs a test
that asserts the destination is unchanged afterwards, not just that the status
is right.

## Are path comparisons absolute or inode-based?

Two paths can name the same file while differing as strings: `~` versus
`/home/...`, a relative `root_dir`, a symlinked directory, or `..` after a
symlink. The comparison decides ownership, and ownership decides whether `-r`
deletes something. Prefer `os.Stat` plus `os.SameFile`; fall back to
`filepath.Abs` on both sides when one side does not exist.

## Does each output stream decide its own formatting?

stdout and stderr are redirected independently, so a colour or width decision
made once and applied to both can put escape codes into a log file. Decide per
stream, and widen a stream to fit the paths it actually prints.

## Does a refactor keep the checks on the dangerous path?

Moving a loop body into a helper must carry the safety checks with it.
`RemoveRecursive` collected candidates during a walk and then deleted them
without re-checking type and target, so a destination swapped between the walk
and the delete was removed unchecked.

## Does the diff follow the documented vocabulary?

Output words and statuses live in `GLOSSARY.md`; the rendering contract is in
`docs/adr/0001-stdlib-only-output-rendering.md`; the failure policy is in
`docs/adr/0002-continue-on-failure.md`. Output changes regenerate the goldens in
`testdata/` with `UPDATE_GOLDEN=1 go test ./...`.
