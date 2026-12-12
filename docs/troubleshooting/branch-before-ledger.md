# A branch from before Ledger was set up

On a branch made before `ledger init` was committed, only `ledger setup`, `ledger agent` and `ledger hook` run. Every other command refuses, `ledger init` and `ledger agent close` included:

```console
$ ledger overview
ledger: this branch is from before Ledger was set up: origin/main holds .ledger.toml, and this checkout doesn't
fix: rebase onto origin/main, or merge it, rather than start a second record
```

`ledger agent` and the session-start hook print the same words in place of the summary, and exit 0. So Claude knows before it records anything.

## Cause: the record isn't on this branch yet

The default branch holds `.ledger.toml` and the record, and this branch forked before they were added. Running `ledger init` here would start a second record, which would clash with the first. So Ledger refuses, and points you to the record that exists.

## Fix: bring the branch up to the default branch

Rebase onto the branch the refusal names, here `origin/main`. With no remote, it names the local branch, such as `main`.

```sh
# Rebase onto the branch the refusal names
git fetch origin
git rebase origin/main
```

If you'd rather merge, run `git merge origin/main` in place of the rebase. Either way, the branch then holds `.ledger.toml`, and every command works.

## On the default branch, set up elsewhere

Ledger may be set up on another branch that hasn't merged yet. Then the default branch is the one from before Ledger, and the refusal names the other branch:

```console
$ ledger overview
ledger: this branch is from before Ledger was set up: design holds .ledger.toml, and this checkout doesn't
fix: merge design once it's ready, rather than start a second record
```

Merge that branch into the default branch once it's ready. Every command then works here too.

## Good to know

- Commits on such a branch still pass the hooks, because there's no `.ledger.toml` to check. You can push it as it is.
- Once a branch holds `.ledger.toml`, a commit or push that removes it is refused. A force push can't drop the record.

## Related

- [Branches: design apart, land with no clashing ids](../branches.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
