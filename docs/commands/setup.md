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
# The start of the guide
ledger setup | head -n 3
```

```text
Setting up Ledger

The person you're working with has asked you to set this project up with Ledger. Ledger keeps the project's design record: the decisions, questions, findings and experiments you settle together as you talk. Do the setting up for them. They don't need to learn Ledger's commands.
```

The guide goes on with ten numbered steps.

## Usage

```text
ledger setup
```

| Flag | What it does |
|---|---|
| `--help` | Prints the help |

## What the guide says

The guide speaks to Claude, like `ledger agent`. It calls Claude "you", and you "the person you're working with". The steps come down to these. Claude:

- asks your name, as the person setting the project up, unless it's set up already;
- runs `ledger init` in the main checkout, and does what each fix line says, with your agreement;
- writes `product.md` for a product already under way, naming its areas, each pointing to the docs you already keep;
- checks the record and the hooks, then commits what init made;
- tells you what's set up and anything left for you to do, then runs `ledger agent` and carries on where you left off.

Ledger backdates nothing, and your existing docs stay where they are until work first reaches their area. Then a doc the code was built from moves into the record's built specs, and the rest stay. For a product already under way, Claude ends by saying you can ask for a tidy instead. A tidy places every doc in one pass, as [Tidying: every doc in its place, in one pass](../tidying.md) shows.

If `ledger init` refuses, or reports something, its output says what's wrong and how to fix it. Claude reads that and acts on it with you, so the guide doesn't list each case.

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

In a teammate's clone, `ledger init` writes only the git hooks and the folders git dropped as empty. Then the summary tells Claude to onboard the teammate: Claude asks their name, runs `ledger join`, and commits what it staged. [Several people: one record, each with sessions of their own](../people.md) shows it.

## Good to know

- `ledger setup` writes no file, and runs in any folder, set up or not.
- Homebrew core has an unrelated accounting tool also called `ledger`. Homebrew won't install both, and `ledger setup` run by name reaches the first on your `PATH`.
- If you have core's `ledger`, Claude asks before it runs `brew uninstall ledger`. Or install Ledger with `go install`, with Go's bin folder first on your `PATH`.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, in any folder |
| 1 | It couldn't print the guide |
| 2 | An argument or flag it can't read |

## Related

- [`ledger init`: set a repository up for Ledger](init.md)
- [`ledger agent`: what Claude reads at each session start](agent.md)
- [The git hooks are off](../troubleshooting/hooks-off.md)
