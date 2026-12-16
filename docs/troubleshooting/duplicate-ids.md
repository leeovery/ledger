# Two entries with one id after a merge or rebase

After a merge, Ledger refuses the merge commit. After a rebase, Ledger refuses the next commit or push, and `ledger check` says why:

```console
$ ledger check
.ledger/record.jsonl:16: D3tyt4 is already the id of line 15: two entries have one id; mend the log by hand: give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, and change its branch's mentions of it in the log and the pages to match, leaving each session file's lines as they are
```

If you merge the default branch into your branch, the line your branch holds comes first, so the refusal reads the other way round:

```text
.ledger/record.jsonl:2: D9jr2u is the id of line 4 too, which the default branch holds: two entries have one id; mend the log by hand: give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, and change its branch's mentions of it in the log and the pages to match, leaving each session file's lines as they are
```

## Cause: both sides drew one id

Each branch has its own log. While Sam worked on the branch `fees`, someone added a different entry with the same id on the default branch. Git kept both lines, so the log holds two entries with one id. This is a clash, and it is rare: about 1 in 300 for five people who each add 50 entries on branches before merging.

## Fix: rename the branch's entry by hand

You can ask Claude to make the mend. The guard stops Claude editing the log, but lets the edit through while the clash stands.

First find what your branch brought. Its lines are the ones the diff adds:

| If you are | Run |
|---|---|
| Merging your branch into the default branch | `git diff HEAD -- .ledger` |
| On your branch, mid-merge or after a rebase | `git diff origin/main -- .ledger` |

Then mend it:

1. Pick a new id the log doesn't hold, in the shape the refusal gives, such as `D6hw4p`.
2. In the log, change the id on the line the refusal names, and on the branch's lines that name it.
3. In the pages, change the branch's mentions of it.
4. Leave the session files as they are: they're the record of what was said.
5. Run `ledger check`, then commit the log and the pages.

In a merge, mend it before you commit the merge. After a rebase, commit the mend on the branch.

## A clash already on the default branch

A clash can reach the default branch without the hooks, such as through GitHub. Then `ledger check` names the later line, and says the default branch holds both:

```text
.ledger/record.jsonl:3: D7pu8n is already the id of line 2: two entries have one id, and the default branch holds both; mend the log by hand: give one of the two an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, change its mentions in the log and the pages to match, leaving each session file's lines as they are, and commit and push the mend with --no-verify, because it changes what the default branch holds
```

Find the commits that brought the id:

```console
$ git log -S D7pu8n --oneline -- .ledger
dfa7ec4 Trials run 14 days
074d11d No card fees
```

Here line 3, "No card fees", came in with `074d11d`. To mend it:

1. In the log, give line 3 a new id.
2. Run `git show 074d11d -- .ledger`, and change only the mentions that commit brought, in the log and the pages.
3. Commit and push past the hooks, because the mend changes what the default branch holds.

```sh
# Commit and push the mend past the hooks
git add .ledger
git commit --no-verify -m "Mend the clash"
git push --no-verify
```

Until you push, `ledger check` refuses the changed line. Once the default branch holds the mend, it passes.

## Related

- [Branches: design apart, then merge as usual](../branches.md)
- [`ledger check`: hold the record to its rules](../commands/check.md)
- [The guard refuses an edit of the log](guard-refuses-edit.md)
