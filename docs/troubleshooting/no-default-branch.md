# Ledger can't find the default branch

`ledger renumber` refuses:

```console
$ ledger renumber
ledger: Ledger can't find the default branch: it looked for origin's HEAD, main and master, on origin and in this clone, and found none
fix: where this clone lacks the branch, fetch it with git fetch origin <branch>:refs/remotes/origin/<branch>, then name it with git remote set-head origin <branch>
```

A commit with two entries under one id adds the same words to its refusal, because only `ledger renumber` mends that.

## Cause: this clone names no default branch

Ledger never asks the remote. It reads the remote as this clone last fetched it. The remote is `origin`, or else the only remote. Then Ledger takes the first of these:

1. the branch the remote's HEAD names, such as `origin/HEAD`;
2. in a bare repository, the branch its own HEAD names, if that branch holds a commit;
3. with nothing committed yet, the branch HEAD names;
4. `main`, then `master`, among the fetched branches of the remote, then in this clone.

A remote HEAD that names a branch neither the remote nor this clone holds counts as none. A fork with no `origin`, a single-branch clone or a checkout made for CI can find none of these. Ledger never takes the one branch a single-branch clone holds as the default.

Ledger says so only when renumbering needs the branch. Elsewhere it checks without it, and says nothing. The pre-push hook still guards a push to the remote's `main`, else `master`, if the push shows the remote holds that branch.

## Fix: name the branch for this clone

After `Ledger can't find the default branch:`, the refusal says why. Each reason has its fix:

| The refusal says | Fix |
|---|---|
| `it looked for origin's HEAD, main and master` | Fetch the branch and name it, below |
| `origin's HEAD names develop, which neither origin nor this clone holds` | Fetch `develop`, or name another branch, below |
| `none is origin` | `git remote rename <remote> origin`, then name the branch |
| `there's no remote, and no main or master in this clone` | `git remote add <remote> <url>`, then name the branch |
| `the bare repository's HEAD names develop, which holds no commit` | Point the bare HEAD at the default branch, below |
| `the bare repository's HEAD names a commit, not a branch` | The same |

In a bare repository with linked worktrees, run this in the bare repository, taking `trunk` as the default branch:

```sh
# Point the bare HEAD at the default branch
git symbolic-ref HEAD refs/heads/trunk
```

To fetch the branch and name it, taking `trunk` as the default branch here:

```sh
# Fetch the branch, if this clone lacks it
git fetch origin \
  trunk:refs/remotes/origin/trunk

# Name it as the default branch of origin
git remote set-head origin trunk

# Try again
ledger renumber
```

If the clone already has `origin/trunk`, skip the fetch. If you don't know which branch is the default, `git remote set-head origin --auto` asks the remote and names it. It fails if this clone hasn't fetched that branch, so fetch it first.

## Related

- [Two entries with one id after a rebase](duplicate-ids.md)
- [Branches: design apart, land with no clashing ids](../branches.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
