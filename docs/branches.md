# Branches: design apart, then merge as usual

You can shape one part of the design on a branch while other work lands on the default branch. Each new entry takes a random id, such as `D7k2mx`, so two branches almost never take the same one. Git keeps both sides' lines of the log and the session files. So the branch merges or rebases as the rest of your project does.

## Try it

Sam designs refunds in a worktree of its own, made with `git worktree add -b refunds ../refunds`, and adds a decision there. Meanwhile, another decision lands on `main`. From the main checkout, Sam merges:

```sh
# Bring the refunds branch into main
git merge refunds
```

```text
Auto-merging .ledger/record.jsonl
Auto-merging .ledger/sessions/2026-12-16.md
Merge made by the 'ort' strategy.
 .ledger/record.jsonl           | 1 +
 .ledger/sessions/2026-12-16.md | 3 +++
 2 files changed, 4 insertions(+)
```

A rebase works the same way: run `git rebase main` on the branch, then fast-forward `main` to it.

## What happens

- The log and the session files never conflict. `.ledger/.gitattributes` sets git's union rule for them, which keeps the lines of both sides.
- A page both sides changed, such as `product.md`, can conflict. Merge the two texts by hand, keeping the points of both sides.
- The git hooks check the merge commit, as they check any commit.
- An id never changes once given. Numbered ids from before format 6, such as D4, stay valid beside the new ones.
- `ledger add` refuses a line the log already holds, because git reads a line written twice as one entry.

## Mending a clash

Two entries with one id are a clash. A clash is rare: about 1 in 300 for five people who each add 50 entries on branches before merging. The merge commit is refused, naming the line to rename:

```text
.ledger/record.jsonl:5: D69mqc is already the id of line 4: two entries have one id; mend the log by hand: give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, and change its branch's mentions of it in the log and the pages to match, leaving each session file's lines as they are
```

The merge waits, uncommitted. Line 5 is the branch's entry. To mend it:

1. Pick a new id the log doesn't hold, such as `D7rt4k`.
2. In the log, change the id on line 5, and on each later line of the branch that names it.
3. In the pages, change each mention of the branch's entry.
4. Leave the session files as they are.
5. Run `ledger check`, then `git add .ledger` and `git commit`.

The guard lets Claude edit the log while the clash stands. [Two entries with one id after a merge or rebase](troubleshooting/duplicate-ids.md) covers a rebase, and a clash already on the default branch.

## Landing through a pull request

GitHub runs no hooks, and its merge button may not apply the union rule. A pull request whose branch and default branch both added to the log can then show a conflict on GitHub. Bring the branch up to date on your machine, because union applies there:

```sh
# Merge the default branch into yours, then push
git fetch
git merge origin/main
git push
```

## Good to know

- Land or rebase your design branches before you migrate to format 6. A branch made earlier conflicts once, in the log and the session files, when it merges the default branch. Keep both sides' lines, or rebase it instead.
- A squash merge on GitHub, then a rebase of a branch stacked on it, can repeat a section of a session file. See [A session file repeats a section](troubleshooting/repeated-section.md).
- Two Claude Code sessions in one checkout never take one id. `ledger add` picks an id the log doesn't hold.

## Reference

- [`ledger check`: hold the record to its rules](commands/check.md)
- [`ledger migrate`: bring the record to this format](commands/migrate.md)
- [Troubleshooting: what a refusal or report means](troubleshooting.md)

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Checks: a broken record never reaches a commit](checks.md)
- [Formats: the record keeps up with Ledger](formats.md)
