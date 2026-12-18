# Branches: design apart, then merge as usual

You can shape one part of the design on a branch while other work lands on the default branch. Each new entry takes a random id, such as `D7k2mx`, so two branches almost never take the same one. Git keeps both sides' lines of the log and the session files. So the branch merges or rebases as the rest of your project does.

## Try it

Sam designs refunds in a worktree of its own, made with `git worktree add -b refunds ../refunds`. There, Sam adds a decision and a section of today's session file. Meanwhile, another decision lands on `main`. From the main checkout, Sam merges:

```sh
# Bring the refunds branch into main
git merge refunds
```

```text
Auto-merging .ledger/record.jsonl
Auto-merging .ledger/sessions/2026/12/17-p545sb.md
Merge made by the 'ort' strategy.
 .ledger/record.jsonl                  | 1 +
 .ledger/sessions/2026/12/17-p545sb.md | 1 +
 2 files changed, 2 insertions(+)
```

A rebase works the same way: run `git rebase main` on the branch, then fast-forward `main` to it.

## What happens

- The log, the session files and `.ledger/people.toml` don't conflict when you merge or rebase on your machine, because `.ledger/.gitattributes` sets git's union rule for them.
- Each person writes their own session file each day, so two people's sections never meet.
- A page both sides changed, such as `product.md`, can conflict, and you merge its two texts by hand.
- The git hooks check the merge commit, as they check any commit.
- Ledger never changes an id, and numbered ids from before format 6, such as D4, stay valid beside the new ones.

## A clash

Two entries with one id are a clash, and Ledger refuses the merge commit that holds one:

```text
.ledger/record.jsonl:5: D69mqc is already the id of line 4: two entries have one id; mend the log by hand: give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, and change its branch's mentions of it in the log and the pages to match, leaving each session file's lines as they are
```

You rename the branch's entry by hand, or ask Claude to, as [Two entries with one id after a merge or rebase](troubleshooting/duplicate-ids.md) shows.

## Good to know

- A clash is rare: about 1 in 300 for five people who each add 50 entries on branches before merging.
- GitHub runs no hooks, but `ledger github on` has it run the same check on each pull request. See [Pull requests: checked on GitHub as on your machine](pull-requests.md).
- The merge button on GitHub may not apply the union rule. If a pull request shows a conflict in the log, run `git merge origin/main` on the branch on your machine, then push.
- A branch made before your record moved to format 7 runs `ledger migrate` itself before it merges. Migrate the default branch first, before you merge a migrated branch into it.
- A branch made before format 9 never runs `ledger migrate`, if the migration rewrote lines. Merge the migrated default branch into it instead, and keep the line the check names. [Formats: the record keeps up with Ledger](formats.md) covers both.
- Merge one branch at a time. A merge of two or more branches at once, as `git merge a b` makes, is refused, because the check follows only two sides.
- A squash merge on GitHub, then a rebase of a branch stacked on it, can repeat a section of a session file. See [A session file repeats a section](troubleshooting/repeated-section.md).

## Reference

- [`ledger check`: hold the record to its rules](commands/check.md)
- [`ledger migrate`: bring the record to this format](commands/migrate.md)
- [Troubleshooting: what a refusal or report means](troubleshooting.md)

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Checks: a broken record never reaches a commit](checks.md)
- [Formats: the record keeps up with Ledger](formats.md)
