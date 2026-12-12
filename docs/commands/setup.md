# `ledger setup`: Claude sets your project up for Ledger

`ledger setup` prints the setup guide, which Claude follows to set a project up for Ledger. You paste the setup prompt into Claude Code, and Claude runs `ledger setup`, then works through each step with you. You don't need to learn any of it. `ledger setup` itself changes nothing.

## Example

You paste this into Claude Code, in your project:

```text
Set this project up with Ledger: run ledger setup
and follow it. If ledger is missing, or isn't
Ledger's own command, install it first with
brew install leeovery/tools/ledger, asking me
before removing any other ledger in the way.
```

Claude then runs `ledger setup` and reads the guide it prints:

```sh
# The start of the guide, in a project not set up
ledger setup | head -n 10
```

```text
# Setting Ledger up

## What Ledger sees here
- a git repository's main checkout, at /Users/sam/shop
- on main, the default branch
- not set up: there's no .ledger.toml file at its root
- the owner init would take: Sam, the first word of git's user.name; confirm it, as step 2 says
- the ledger first on the PATH: /opt/homebrew/bin/ledger, this one

ledger init, run here, would print:
```

The guide goes on with what `ledger init` would print here, then the steps and what can go wrong.

## Usage

```text
ledger setup
```

| Flag | What it does |
|---|---|
| `--help` | Prints the help |

## What the guide says

The guide speaks to Claude, like `ledger agent`. It calls Claude "you", and calls you "the owner".

The guide opens with what Ledger sees from the folder:

- first, any record at a newer format than this Ledger knows;
- whether the folder is in a git repository, and whether it's the main checkout or a linked worktree;
- the branch, and whether it's the default branch, or that git names no default branch;
- in a linked worktree, the branch of the main checkout too;
- whether the repository is set up already, as in a fresh clone, or that `.ledger.toml` can't be read;
- the owner `ledger init` would take, from git's `user.name`;
- the `ledger` first on your `PATH`.

Next it shows what `ledger init` would print here, worked out by init's own code. If init would refuse, the guide shows the refusal and its fix in place of the preview.

The nine steps come down to these. Claude:

- confirms with you who the owner is;
- asks you about any design the project already keeps elsewhere, and moves nothing in;
- runs `ledger init`, then checks the record and the hooks;
- commits what init made, with any of your hook files it changed;
- tells you what's set up and anything left for you to do, then runs `ledger agent` and carries on where you left off.

Claude asks you first if `ledger init` would run on a branch other than the default branch, or if git names no default branch. Setting up there puts the record on that branch until it merges.

In a linked worktree, Claude runs `ledger init` and commits in the main checkout, and asks first if you have work under way there. A bare repository has no main checkout, so that happens in the linked worktree on the default branch.

Last comes what can go wrong, such as no git repository or hooks that belong to husky. Each case says what Claude sees, and the fix, which Claude makes with your agreement.

## It changes nothing

`ledger setup` writes no file and sets nothing in git. It runs in any folder, set up or not, and at any format. So Claude can run it again after each fix and see where things stand.

## When to paste the prompt again

You rarely run `ledger setup` yourself. A command in a project not set up names it as the fix:

```console
$ ledger overview
ledger: this project isn't set up for Ledger: there's no .ledger.toml at /Users/sam/shop
fix: ledger setup
```

| If | Then |
|---|---|
| You clone a project that's set up already | Paste the setup prompt |
| A command names `ledger setup` as its fix | Paste the setup prompt |
| Setting up went wrong | Run `ledger setup` to see what Ledger sees, and what init would do |

In a teammate's clone, Claude follows only part of the guide. The record keeps its owner, so Claude doesn't ask who it is. `ledger init` writes only the git hooks and the folders git dropped as empty, so there's nothing to commit. Until Ledger is installed, the Claude Code hooks the project commits fail at each session start.

## Good to know

- Homebrew core has an unrelated accounting tool also called `ledger`. Homebrew won't install both, and `ledger setup` run by name reaches the first on your `PATH`.
- If you have core's `ledger`, Claude asks before it runs `brew uninstall ledger`. Or install Ledger with `go install`, with Go's bin folder first on your `PATH`.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, in any folder, set up or not |
| 1 | It couldn't ask git, or couldn't print the guide |
| 2 | An argument or flag it can't read |

## Related

- [`ledger init`: set a repository up for Ledger](init.md)
- [`ledger agent`: what Claude reads at each session start](agent.md)
- [Ledger can't confirm the hooks](../troubleshooting/hooks-not-confirmed.md)
