# Ledger can't confirm the hooks

If your project runs its own git hooks, `ledger check` and the summary at each session start report this:

```text
report: Ledger can't confirm git's hooks check the record: core.hooksPath is .husky/_; ledger init says what each must run
```

`ledger init` says it once in full, naming the file to change for each hook:

```text
report: Ledger can't confirm git's hooks check the record: .husky/_/pre-commit isn't Ledger's, .husky/_/pre-merge-commit isn't Ledger's and .husky/_/pre-push isn't Ledger's; make .husky/pre-commit run `'/opt/homebrew/bin/ledger' hook pre-commit`, .husky/pre-merge-commit run `'/opt/homebrew/bin/ledger' hook pre-merge-commit` and .husky/pre-push run `'/opt/homebrew/bin/ledger' hook pre-push "$@"`, each before anything else, pre-push given git's stdin, saved first where another command reads it too, such as Git LFS; a hook kept in the working tree lapses on a reset to before it existed, so protect the default branch against force pushes on the remote
```

## Cause: the hooks belong to another tool

Ledger writes its own hooks only into `.git/hooks/`, and never sets `core.hooksPath`. It writes none in these cases:

- `core.hooksPath` names another folder, as husky or a committed hooks folder sets it. A `core.hooksPath` naming `.git/hooks/` counts as unset.
- A hook of the same name is already in `.git/hooks/`, as lefthook writes one.

Ledger can't tell from the text of another hook whether the line for Ledger runs, or runs with the input git gives it. So it never judges them, and keeps saying it can't confirm them. A hook kept in the working tree can stop running that line without warning. That happens after any of these:

- a reset to before the hook existed;
- a fresh clone;
- a regenerated hooks folder.

## Fix: add three lines, then protect the branch

The report stays after the fix, by design. The summary at each session start and `ledger check` run by hand keep saying it, because Ledger still can't confirm hooks it didn't write. A hook that runs its line never shows the report, because that run proves the one hook calls Ledger. If another of the hooks doesn't run its line, such as a pre-push never set up, the summary and `ledger check` still say so.

Run `ledger init` for the exact lines, with the path to your ledger. Each hook must run its line before anything else:

| Hook | Runs |
|---|---|
| pre-commit | `ledger hook pre-commit` |
| pre-merge-commit | `ledger hook pre-merge-commit` |
| pre-push | `ledger hook pre-push "$@"`, given git's stdin |

For husky, put the line at the top of `.husky/pre-commit`. Leave `.husky/_/` alone, because husky regenerates it. Husky runs each hook with `sh -e`, so a refusal stops the commit:

```sh
'/opt/homebrew/bin/ledger' hook pre-commit
npm test
```

In a hook script of your own, end the line with `|| exit 1`, so a refusal stops the commit there too:

```sh
'/opt/homebrew/bin/ledger' hook pre-commit ||
  exit 1
```

For lefthook, add a command to each hook in `lefthook.yml`. For pre-push, run `ledger hook pre-push {1} {2}` and set `use_stdin: true`.

If another command in pre-push reads git's stdin too, such as Git LFS, save the input first and give it to each:

```sh
input=$(cat)
printf '%s\n' "$input" |
  '/opt/homebrew/bin/ledger' hook pre-push "$@" ||
  exit 1
printf '%s\n' "$input" | git lfs pre-push "$@"
```

Then protect the default branch against force pushes on the remote. A clone whose hooks have lapsed then can't force a push that rewrites the record others already have.

## Hooks of Ledger in a folder you commit

If `core.hooksPath` names a folder in the working tree, and the hooks there are the ones Ledger writes, the report reads:

```text
report: Ledger can't confirm git's hooks check the record: Ledger's are in .hooks, a folder in the working tree that a reset to before they existed takes away; unset core.hooksPath with git config --unset core.hooksPath, then run ledger init, or protect the default branch against force pushes on the remote
```

Either fix works:

```sh
# Move the hooks where no reset takes them away
git config --unset core.hooksPath
ledger init
```

Or keep the folder, and protect the default branch against force pushes on the remote.

## Related

- [The git hooks are off](hooks-off.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
