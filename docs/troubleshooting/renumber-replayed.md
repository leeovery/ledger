# Renumber says a rebase replayed an earlier renumbering

`ledger renumber` refuses, and changes nothing:

```console
$ ledger renumber
ledger: lines 6 and 7 of the log are one entry but for their ids, so a rebase replayed an earlier renumbering: go back to before that rebase (git reset --hard ORIG_HEAD, if it was the last thing done), squash the branch into one commit, then rebase again; renumber changed nothing
```

## Cause: the branch was rebased twice

The branch was rebased and renumbered once already, and that renumbering is a commit on it. A second rebase replays every commit again: the one that added D4, then the one that moved it to D5. So the log ends up with the same entry twice, once as D4 and once as D5. `ledger renumber` can't tell which copy you mean, so it stops.

## Fix: squash the branch, then rebase once

Go back to before the rebase, squash the branch into one commit, then rebase again. Take `main` as the default branch here:

```sh
# Undo the rebase, if it was the last thing done
git reset --hard ORIG_HEAD

# Squash the branch into one commit
base=$(git merge-base HEAD origin/main)
git reset --soft "$base"
git commit -m "Refunds"

# Rebase once, then renumber
git rebase origin/main
ledger renumber
```

If you've done anything since the rebase, `ORIG_HEAD` may point elsewhere. Find the commit from before the rebase in `git reflog`, then run `git reset --hard <commit>` in place of the first step.

With one commit, the entry appears once, under the id it had last. Resolve any conflict and renumber as [Branches: design apart, land with no clashing ids](../branches.md) says.

A design branch is best rebased once, right before it lands. Each extra rebase replays the renumberings before it.

## Related

- [Two entries with one id after a rebase](duplicate-ids.md)
- [Branches: design apart, land with no clashing ids](../branches.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
