<div align="center">

<img src="art/logo.webp" alt="Ledger's logo: a four-by-four grid of squares, those on and below the diagonal filled, the rest open, in white on black" width="128">

# Ledger

**A light, opinionated structure for everything you and Claude decide.**

Ledger has Claude record your design as you talk it through: each decision, question and finding, as it settles, in one structure every project shares.

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8.svg)](https://go.dev)
[![Platform: macOS](https://img.shields.io/badge/platform-macOS-lightgrey.svg)](#install)

[Docs](docs/README.md) · [The record](docs/the-record.md) · [Commands](docs/commands.md) · [Settings](docs/settings.md) · [Troubleshooting](docs/troubleshooting.md)

</div>

---

## Why Ledger?

Claude's memory of a long discussion is a summary of a summary, so what matters has to be written down as you go. Left to itself, Claude writes it down differently in every project, and from one session to the next. Or it all goes into one file that grows until no session can read it whole.

Ledger is that structure, opinionated and settled once, shared by every project and refined over time. Each decision, question, finding and experiment goes into an append-only log, borrowed from event sourcing, with short pages kept true to it. It has no surface of its own and never steers the conversation. How you build from the record is up to you.

- **The same structure in every project.** Every project keeps its record the same opinionated way, and `ledger migrate` brings an older one up to date as the structure improves. [Formats](docs/formats.md)
- **Never one file too big to read.** The record splits into a session file for each day and short pages, and Claude reads the log through Ledger rather than whole. [The record](docs/the-record.md)
- **Written down as it settles, ready for the build.** Claude records each point the moment it's decided, so when you come to build, however you choose to, every decision is there. [Recording](docs/recording.md)
- **It stays out of your way.** There's nothing for you to run or read: Claude learns the practice at every session start and keeps the record while you talk. [Session start](docs/session-start.md)
- **Decisions you can depend on.** The log is only ever added to, and a commit is refused while a page still cites a decision since replaced. [Checks](docs/checks.md)
- **You see what Claude decided on its own.** You lead, so a decision Claude makes without you is marked on every page that cites it, until you agree it. [Claude's calls](docs/claudes-calls.md)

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
