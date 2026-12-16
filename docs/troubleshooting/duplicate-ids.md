# Two entries with one id after a merge or rebase

After you merge a branch, the merge commit is refused. After a rebase, the next commit or push is refused, and so is `ledger check`:

```console
$ ledger check
.ledger/record.jsonl:16: D3tyt4 is already the id of line 15: two entries have one id; mend the log by hand: give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, and change its branch's mentions of it in the log and the pages to match, leaving each session file's lines as they are
```

## Cause: both sides drew one id

Each branch has its own log. While Sam worked on the branch `fees`, someone added a different D3tyt4 on the default branch. Git kept both lines, so the log holds two entries with one id. This is a clash, and it is rare: about 1 in 300 for five people who each add 50 entries on branches before merging.

## Fix: rename the branch's entry by hand

The refusal names the line to rename: line 16, the entry the default branch doesn't hold.

1. Pick a new id the log doesn't hold, in the shape the refusal gives, such as `D5kx8w`.
2. In the log, change the id on that line, and on each later line of the branch that names it.
3. In the pages, change each mention of the branch's entry.
4. Leave the session files as they are.
5. Run `ledger check`, then commit the log and the pages.

In a merge, mend it before you commit the merge. After a rebase, commit the mend on the branch. The guard lets Claude edit the log while the clash stands.

## A clash already on the default branch

A clash can reach the default branch without the hooks, such as through GitHub. Then `ledger check` names one line, and says the default branch holds both:

```text
.ledger/record.jsonl:8: Q4fh7w is already the id of line 7: two entries have one id, and the default branch holds both; mend the log by hand: give one of the two an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, change its mentions in the log and the pages to match, leaving each session file's lines as they are, and commit and push the mend with --no-verify, because it changes what the default branch holds
```

Mend it the same way, renaming either of the two. The mend changes a committed line, which the hooks refuse, so skip them for this one commit and push:

```sh
# Commit and push the mend past the hooks
git add .ledger
git commit --no-verify -m "Mend the clash"
git push --no-verify
```

## Related

- [Branches: design apart, then merge as usual](../branches.md)
- [`ledger check`: hold the record to its rules](../commands/check.md)
- [The guard refuses an edit of the log](guard-refuses-edit.md)
