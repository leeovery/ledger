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

Homebrew core has an unrelated accounting tool also called `ledger`, and Homebrew won't install both. If you have that one, uninstall it first, or install Ledger with `go install`.

To remove Ledger from a project, first delete the `ledger hook` lines in `.claude/settings.json`. Then run `brew uninstall ledger`. The Claude Code hooks call `ledger`, so each fails once Ledger is gone.

Ledger's git hooks can stay. Each one then prints a one-line warning on every commit and push, and lets it through. To be rid of the warning, remove their config entries, as [Ledger isn't on the PATH, or another ledger is first](docs/troubleshooting/ledger-not-on-path.md) shows.

## Quick start

Paste this into Claude Code, in your project:

```text
Set this project up with Ledger: run ledger setup
and follow it. If ledger is missing, or isn't
Ledger's own command, install it first with
brew install leeovery/tools/ledger, asking me
before removing any other ledger in the way.
```

Claude then sets Ledger up for you, and you don't need to learn any of it:

- Claude asks your name, which the record shows beside what you decide.
- Claude runs `ledger init`, which writes the record and the hooks. If `CLAUDE.md` or `.claude/settings.json` is there already, init adds to that file and never replaces it.
- If the product is already under way, Claude writes `product.md`, naming its areas and the docs you already keep for each. Your docs stay where they are, unless you ask Claude to tidy them in one pass. [Tidying](docs/tidying.md)
- Claude checks the record and the hooks, then commits what `ledger init` made.
- Claude tells you what's set up and anything left for you to do, then carries on where you left off.

To see the guide Claude follows, read [`ledger setup`: Claude sets your project up for Ledger](docs/commands/setup.md).

To set up by hand instead, run `ledger init` in the main checkout and commit what it made. [`ledger init`: set a repository up for Ledger](docs/commands/init.md) shows the commands.

From then on, the session-start hook tells Claude where the record stands and how to keep it, so there's nothing to ask for. [Session start](docs/session-start.md)

## Questions you may have

- **Does anything change in how I work?** Very little. You talk with Claude as before, Claude records what settles, and the hooks check the record each time you commit. [Recording](docs/recording.md)
- **Does everyone on the project need Ledger?** Yes. After a fresh clone, each person pastes the same prompt into Claude Code, because a clone doesn't copy the git hooks. Claude then runs `ledger init`, which writes them, and asks their name. [`ledger setup`: Claude sets your project up for Ledger](docs/commands/setup.md)
- **Can others decide too?** Yes, as equals, each in their own sessions. Claude onboards a teammate at their first session, and says whose decision it was before anyone changes it. [Several people](docs/people.md)
- **Can I keep the design private in a public repository?** From then on, yes. `ledger encrypt on` keeps the record encrypted in git from that commit, while Claude and everyone you give access still read it as plain text. Commits from before it stay plain, and file names and commit messages still show. [Encryption](docs/encryption.md)
- **What's in `.ledger/`?** The log of entries, the people, and a session file for each person's day of talk. Beside them sit a folder for research reports and the pages Claude keeps: `product.md`, `now.md`, a glossary, a roadmap once you have one, and a spec for each larger piece of work you build. All of it is plain text you commit. [The record](docs/the-record.md)
- **Can I design on a branch?** Yes. Merge or rebase it as you would any branch. Each new entry takes a random id, such as `D7k2mx`. Git keeps both sides' lines of the log and the session files, so they don't conflict when you merge or rebase on your machine. [Branches](docs/branches.md)
- **My project has its own git hooks. Is that a problem?** No. Ledger's git hooks are config entries in the repository's git config, so git runs them beside your own hooks and any hook manager's. [`ledger init`: set a repository up for Ledger](docs/commands/init.md)

## Where next

- [The docs](docs/README.md): every doc, by task.
- [Commands](docs/commands.md): every command and flag.
- [Settings](docs/settings.md): every setting in `.ledger.toml`.
- [Troubleshooting](docs/troubleshooting.md): what a refusal means, and the fix.

## License

MIT. See [LICENSE](LICENSE).
