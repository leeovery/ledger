# Branches: design apart, land with no clashing ids

You can shape one part of the design on a branch while other work lands on the default branch. Both sides number new entries from the same point, so their ids clash. Rebase once, right before the branch lands. `ledger renumber` then gives the branch's entries the next free ids, and asks about each line that cites one.

## Try it

Sam designs refunds in a worktree of its own, made with `git worktree add -b refunds ../refunds`, and adds D4 there. Meanwhile, a different D4 lands on `main`. Right before landing, Sam rebases:

```sh
# Bring the branch up to date with main
git fetch
git rebase origin/main
```

The rebase stops at each commit of yours that conflicts. At each stop:

1. In the log, keep the lines from `main` first and yours after them. Then delete the conflict markers.
2. In a session file both sides started, do the same. Leave out your copy of any heading `main` already has, such as the day's title.
3. In a page both sides changed, such as `product.md`, merge the two texts by hand. Keep the points of both sides, and cite each id as it stands before renumbering. Here both sections cite D4. `ledger renumber` asks about those lines after.
4. Run `git add .ledger`, then `git rebase --continue`.

A page conflict is likely, because Claude updates `product.md` and `plan.md` with every decision.

Once the rebase has finished, renumber:

```sh
# Give the branch's entries the next free ids
ledger renumber
```

```text
D4 is now D5
.ledger/record.jsonl:5: rewritten: D4 is now D5
.ledger/product.md:13: does D4 here mean the branch's entry, now D5? if so, fix the line by hand
```

## What happens

- The guard steps aside while a rebase is under way, so Claude can edit the log to resolve the conflict. See [The guard refuses an edit of the log](troubleshooting/guard-refuses-edit.md).
- Mid-rebase, `ledger check` refuses a log still in conflict. Once it's resolved, `ledger check` reports duplicate ids rather than refusing them.
- Once the rebase has finished, `ledger check` refuses the duplicate ids and points to `ledger renumber`.
- `ledger renumber` rewrites only the log. Each entry your branch added takes the next free id. Mentions of the old id in your branch's log lines change with it.
- Pages and session files are never rewritten. `ledger renumber` asks about each line your branch added that mentions a moved id.

## Committing the renumbering

If a page line means your entry, fix the id by hand. A line in a session file stays as it is, because a session file is only added to. Note the move at the end of today's session file instead. Then commit the log, the pages and the note together.

The commit changes committed log lines, yet passes. Ledger works out what `ledger renumber` makes of the log, and accepts that. Until you commit, `ledger check` reports the moves, and running `ledger renumber` again repeats them. Once you commit, `ledger renumber` changes nothing:

```text
nothing to renumber: each of the branch's own entries takes the next free id already
```

## Landing the branch

From your main checkout, on `main`:

```sh
# Move main up to the branch, then share it
git merge --ff-only refunds
git push
```

A merge commit passes too, if the merged log opens with the log on each side. That holds for a branch rebased onto the current `main`. A merge of a branch that wasn't rebased is refused:

```text
.ledger/record.jsonl:4: changes what the branch being merged holds: the log is only ever added to, at its end; a design branch rebases onto origin/main, never merges: git merge --abort, then rebase
```

GitHub runs no hooks. Merge a pull request only once the branch is rebased onto the current default branch and renumbered. Any merge method then keeps the log whole.

## Good to know

- If you rebase a second time after renumbering, `ledger renumber` can refuse, because git replayed the renumbering. See [Renumber says a rebase replayed an earlier renumbering](troubleshooting/renumber-replayed.md).
- In a fork with no `origin`, or a single-branch clone, `ledger renumber` can refuse because it finds no default branch. See [Ledger can't find the default branch](troubleshooting/no-default-branch.md).
- Two Claude Code sessions in one checkout never take the same id. Only separate branches can clash.

## Reference

- [`ledger renumber`: free ids after a rebase](commands/renumber.md)
- [`ledger check`: hold the record to its rules](commands/check.md)
- [Troubleshooting: what a refusal or report means](troubleshooting.md)

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Checks: a broken record never reaches a commit](checks.md)
- [Two entries with one id after a rebase](troubleshooting/duplicate-ids.md)
