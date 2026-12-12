# Ledger can't confirm the hooks

If your project runs its own git hooks, `ledger check` and the summary at each session start report this:

```text
report: Ledger can't confirm git's hooks check the record: core.hooksPath is .husky/_; ledger init says what each must run
```

`ledger init` says it once in full, naming the file to change for each hook. Here the project has `.husky/pre-commit` but not the other two:

```text
report: Ledger can't confirm git's hooks check the record: .husky/_/pre-commit isn't Ledger's, .husky/_/pre-merge-commit isn't Ledger's and .husky/_/pre-push isn't Ledger's; make .husky/pre-commit run `ledger hook pre-commit || exit 1`, .husky/pre-merge-commit run `ledger hook pre-merge-commit || exit 1` and .husky/pre-push run `ledger hook pre-push "$@" || exit 1`, each before anything else, pre-push given git's stdin, saved first where another command reads it too, such as Git LFS; .husky/pre-merge-commit and .husky/pre-push aren't there yet, so create them, executable; a hook kept in the working tree lapses on a reset to before it existed, so protect the default branch against force pushes on the remote
```

## Cause: the hooks belong to another tool

Ledger writes its own hooks only into `.git/hooks/`, and never sets `core.hooksPath`. It writes none in these cases:

- `core.hooksPath` is set, as husky or a committed hooks folder sets it.
- A hook of the same name is already in `.git/hooks/`, as lefthook writes one.

Ledger can't tell from the text of another hook whether the line for Ledger runs, or runs with the input git gives it. So it never judges them, and keeps saying it can't confirm them. A hook kept in the working tree can stop running that line without warning. That happens after any of these:

- a reset to before the hook existed;
- a fresh clone;
- a regenerated hooks folder.

## Fix: add three lines, then protect the branch

Claude may have set Ledger up for you, as [`ledger setup`: Claude sets your project up for Ledger](../commands/setup.md) describes. If so, Claude has already added these lines with your agreement, and checked them. What's left for you is to protect the default branch, as the end of this section says.

The report stays after the fix, by design. Ledger keeps saying it at every session start and in every check, because it still can't confirm hooks it didn't write.

`ledger init` prints the exact lines for your project. Each hook must run its line before anything else, followed by `|| exit 1`, so a refusal stops the commit or push:

| Hook | Runs |
|---|---|
| pre-commit | `ledger hook pre-commit` |
| pre-merge-commit | `ledger hook pre-merge-commit` |
| pre-push | `ledger hook pre-push "$@"`, given git's stdin |

### Which form goes where

Each line calls `ledger` in one of two ways:

| If the line goes in | It calls |
|---|---|
| A file you commit, such as `.husky/pre-commit` | `ledger` by name |
| `.git/hooks/`, or a hooks folder outside the working tree | `ledger` by its full path |

A committed file calls `ledger` by name because the full path differs from one machine to the next.

For husky, put each line at the top of its own file: `.husky/pre-commit`, `.husky/pre-merge-commit` and `.husky/pre-push`. If a file isn't there yet, create it, and make it executable. Leave `.husky/_/` alone, because husky regenerates it.

```sh
ledger hook pre-commit || exit 1
npm test
```

In a hook script of your own in `.git/hooks/`, the line uses the full path:

```sh
'/opt/homebrew/bin/ledger' hook pre-commit ||
  exit 1
```

For lefthook, add a command to each hook in `lefthook.yml`. For pre-push, run `ledger hook pre-push {1} {2}` and set `use_stdin: true`.

If another command in pre-push reads git's stdin too, such as Git LFS, save the input first and give it to each. In `.husky/pre-push`, that reads:

```sh
input=$(cat)
printf '%s\n' "$input" |
  ledger hook pre-push "$@" || exit 1
printf '%s\n' "$input" | git lfs pre-push "$@"
```

In `.git/hooks/pre-push`, put the full path to `ledger` in place of the name.

### A line by name needs ledger on the PATH

A line that calls `ledger` by name runs only if `ledger` is on the `PATH` of whatever runs git. A Git app started from the Dock often has no Homebrew on its `PATH`. A teammate may not have Ledger installed yet. In either case the line fails, and husky stops the commit.

Husky 9 runs `~/.config/husky/init.sh` before each hook. Add Homebrew to the `PATH` there, and a Git app finds `ledger`:

```sh
# In ~/.config/husky/init.sh
export PATH="/opt/homebrew/bin:$PATH"
```

### Protect the default branch

Protect the default branch against force pushes on the remote. A clone whose hooks have lapsed then can't force a push that rewrites the record others already have.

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
