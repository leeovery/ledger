# Troubleshooting: what a refusal or report means

Ledger says what's wrong and how to mend it, in one or two lines. Each doc below takes one of those messages: what you see, why, and the fix. Find the words you were shown, then follow the link.

Ledger speaks in two ways:

- **A refusal** stops what it guards. A command, a commit or a push exits 1, and an edit Claude tries is blocked. If it has a fix, the next line starts `fix:`.
- **A report** stops nothing. `ledger check`, the git hooks, `ledger init` and `ledger migrate` print it after `report:`. The summary Claude reads at each session start gives the same words, without the prefix.

## Hooks and setup

- [The git hooks are off](troubleshooting/hooks-off.md): `git hooks are off, so nothing checks the record`, often in a fresh clone.
- [Ledger isn't on the PATH, or another ledger is first](troubleshooting/ledger-not-on-path.md): `isn't on the PATH` or `first on the PATH`. A ledger gone from where the git hooks call it shows `which isn't there` or `not installed at`. Hooks from before that warning show `written by an older Ledger`.
- [Ledger can't confirm the hooks](troubleshooting/hooks-not-confirmed.md): `Ledger can't confirm git's hooks check the record`, with husky, lefthook or `core.hooksPath`.
- [Git LFS installed after Ledger](troubleshooting/git-lfs-after-ledger.md): `Git LFS is used here`, `git-lfs isn't installed` or `Hook already exists`.
- [A branch from before Ledger was set up](troubleshooting/branch-before-ledger.md): `this branch is from before Ledger was set up`.
- [The settings are gone from the working tree](troubleshooting/settings-gone.md): `.ledger.toml is gone from the working tree, though HEAD holds it`.

## Commits and the record

- [A page cites an entry out of force](troubleshooting/page-cites-out-of-force.md): `which is out of force: cite`, and the other refusals of a page.
- [Git ignores a file of the record](troubleshooting/record-ignored.md): `git ignores .ledger/`, from a rule in `.gitignore` or `.git/info/exclude`.
- [A pages entry matches no file](troubleshooting/pages-entry-matches-nothing.md): `pages entry "docs/design.md" matches no file`.
- [The guard refuses an edit of the log](troubleshooting/guard-refuses-edit.md): `the record is written only by ledger add`.
- [The record is at a newer format](troubleshooting/newer-format.md): `newer than this Ledger`.
- [The record is at an older format](troubleshooting/older-format.md): `older than this Ledger`, `can be read but not written`.

## An encrypted record

- [The record is locked on this machine](troubleshooting/record-locked.md): `the record is locked on this machine`, at session start or from any command.
- [A plain line is refused at commit or push](troubleshooting/plain-line-refused.md): `in a record kept encrypted`, from the pre-commit or pre-push hook.
- [Lines are left sealed after a checkout](troubleshooting/lines-left-sealed.md): lines starting `L1:` on disk, or `were left sealed`.
- [`ledger encrypt on` is refused after turning it off](troubleshooting/encrypt-on-refused.md): `turning encryption off isn't committed`.

## Branches and rebases

- [Two entries with one id after a rebase](troubleshooting/duplicate-ids.md): `is already the id of line`.
- [Renumber says a rebase replayed an earlier renumbering](troubleshooting/renumber-replayed.md): `a rebase replayed an earlier renumbering`.
- [Ledger can't find the default branch](troubleshooting/no-default-branch.md): `Ledger can't find the default branch`.
- A design branch merged instead of rebased: `a design branch rebases onto origin/main, never merges`. Run `git merge --abort`, then rebase. See [Branches: design apart, land with no clashing ids](branches.md).

## Related

- [Checks: a broken record never reaches a commit](checks.md)
- [Branches: design apart, land with no clashing ids](branches.md)
- [Commands: every `ledger` command, by job](commands.md)
