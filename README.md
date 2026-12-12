<div align="center">

<img src="art/logo.webp" alt="Ledger's logo: a four-by-four grid of squares, those on and below the diagonal filled, the rest open, in white on black" width="128">

# Ledger

**Keep your product's design from drifting across Claude Code sessions.**

Ledger gives Claude one light place to record each decision, question and finding as it settles, with who made it and why, and stays out of the conversation itself.

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8.svg)](https://go.dev)
[![Platform: macOS](https://img.shields.io/badge/platform-macOS-lightgrey.svg)](#install)

[Docs](docs/README.md) · [The record](docs/the-record.md) · [Commands](docs/commands.md) · [Settings](docs/settings.md) · [Troubleshooting](docs/troubleshooting.md)

</div>

---

## Why Ledger?

Any team without a written procedure drifts, from one person to the next and over time, and working with Claude is no different. Left to itself, each project keeps its design its own way. Some lands in memories, some in files scattered across the repository, and some in one document grown too long for any session to read whole.

Ledger is that procedure for everything before the spec. The record lives in plain files beside your code, with code behind it that tracks what replaced what and where each entry came from. Once the spec is pulled together, how you build it is up to you.

- **The same procedure in every project.** Each project keeps its design the same way, in `.ledger/` beside the code, so nothing hides in memories or stray files. [The record](docs/the-record.md)
- **Your pages can't drift from your decisions.** Before each commit and push, Ledger refuses a page that still cites a decision since replaced, and names the line to fix. [Checks](docs/checks.md)
- **Every session starts where the last left off.** Claude opens each new session knowing what's decided, what's open and what waits on you. [Session start](docs/session-start.md)
- **Nothing is ever rewritten.** A decision that changes is replaced with its reason, so the history of every call stays readable. [The record](docs/the-record.md)
- **See what Claude decided without you.** Each call Claude makes on its own is marked on every page that cites it, until you agree it. [Claude's calls](docs/claudes-calls.md)
- **No document too big to read.** The design lives in short pages and one log, and Ledger flags a page that grows past its limit. [Settings](docs/settings.md)

## Install

You need macOS, git and Claude Code.

```sh
brew install leeovery/tools/ledger
```

Or, with Go 1.27 or later:

```sh
go install \
  github.com/leeovery/ledger/cmd/ledger@latest
```

To remove it from a project, first delete the `ledger hook` entries from `.claude/settings.json` and Ledger's three hooks from `.git/hooks`. Then run `brew uninstall ledger`. The Claude Code hooks call `ledger`, and the git hooks call it by its full path, so each fails once Ledger is gone. Ledger's pre-push also runs Git LFS, so if the project uses it, run `git lfs install` again afterwards.

## Quick start

```sh
# Install Ledger
brew install leeovery/tools/ledger
# Set your repository up for it
ledger init
# Commit what it made
git add .ledger.toml .ledger .claude CLAUDE.md
git commit -m "Set up Ledger"
```

Run `ledger init` in the main checkout of your repository, not in a linked worktree. It names the owner, the person Claude's questions and unagreed calls wait on, usually you. The owner comes from the first word of git's `user.name`, or from `--owner`. If `CLAUDE.md` or `.claude/settings.json` is there already, Ledger adds a section to the first and merges hooks into the second, and never replaces either file.

From then on, the session-start hook tells Claude where the record stands and how to keep it, so there's nothing to ask for. [Session start](docs/session-start.md)

## Questions you may have

- **Does anything change in how I work?** Very little. You talk with Claude as before, Claude records what settles, and the hooks check the record each time you commit. [Recording](docs/recording.md)
- **Does everyone on the project need Ledger?** Yes. Each person installs it and runs `ledger init` after a fresh clone, because git hooks aren't committed. [Checks](docs/checks.md)
- **Can others decide too?** Yes. Name them in `people` in `.ledger.toml`, and entries can give them as `by`. [Settings](docs/settings.md)
- **What's in `.ledger/`?** The log of entries, and one session file for each day of talk. Beside them sit a folder for research reports and the pages Claude keeps: `product.md`, `plan.md` and a glossary. All of it is plain text you commit. [The record](docs/the-record.md)
- **Can I design on a branch?** Yes. Rebase once, right before the branch lands, and `ledger renumber` sorts out any ids that clash. [Branches](docs/branches.md)
- **My project has its own git hooks. Is that a problem?** Not much. `ledger init` leaves them alone and prints the line to add to each. [Ledger can't confirm the hooks](docs/troubleshooting/hooks-not-confirmed.md)

## Where next

- [The docs](docs/README.md): every doc, by task.
- [Commands](docs/commands.md): every command and flag.
- [Settings](docs/settings.md): every setting in `.ledger.toml`.
- [Troubleshooting](docs/troubleshooting.md): what a refusal means, and the fix.

## License

MIT. See [LICENSE](LICENSE).
