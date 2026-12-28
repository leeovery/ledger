# Session start: Claude begins where you left off

Each time you start a new Claude Code session in your project, Ledger tells Claude where the design stands and how to keep the record. Claude learns what to read first and what waits on you before you type a word. You'd want this if you pick a design up across many sessions, or carry on after a compaction.

## Try it

`ledger init` adds a Claude Code hook, the session-start hook, to `.claude/settings.json`. Sam is you, the day after a talk on billing. To see what Claude sees, run the command the hook runs.

```sh
# Print what Claude sees at each session start
ledger hook session-start
```

The session-start hook prints the summary first:

```text
# Where the record stands
at the keyboard: Sam
read first: .ledger/now.md, then .ledger/sessions/2026/12/16-p545sb.md, Sam's latest session file
today's session file: .ledger/sessions/2026/12/17-p545sb.md, not started
in the record: 2 decisions in force, 1 question open, 1 finding in force, 1 experiment running
waiting on Sam:
open questions for Sam: 1, all below
- Q3arcf: Do refunds pro-rate?
Claude's calls from their sessions, not agreed: D89cwm
affected: E8493a
live specs: none
```

The opening of the practice follows, under `# How to keep the record`. It says when talk becomes a decision, and ends with a line telling Claude to run `ledger agent`. That command prints the summary and the whole practice, which [`ledger agent`: what Claude reads at each session start](commands/agent.md) lists.

## What happens

- The session-start hook fires when you start a new session, after a `/clear`, and after a compaction.
- A session resumed with `--resume` or `--continue` gets no summary.
- Claude sees what waits on Sam, and reads the whole practice, before the first reply.
- In the session that sets Ledger up, `ledger setup` has Claude run `ledger agent` itself.
- In a folder not set up for Ledger, the session-start hook prints nothing.
- The practice is in the binary, so an upgrade reaches every project. An open conversation is told to reread it at its next `ledger` command, commit or push.

## What the summary says

| Line | Tells Claude |
|---|---|
| `at the keyboard` | Whose session it is, or `onboard first` for someone new |
| `read first` | `now.md`, then your latest session file, then those others wrote since |
| `today's session file` | Your file for today, and whether it's started |
| `git hooks are off` | Shown only if they're off, with the fix |
| `in the record` | Counts in force, open and running |
| `open questions for Sam` | The count, then the first ten |
| `Claude's calls from their sessions` | Calls Claude made in Sam's sessions, not yet agreed, the first ten by id |
| `affected` | Entries in force or open that rest on something since replaced or withdrawn, the first ten by id |
| `live specs` | The count, then every spec in `.ledger/specs/`, each with its sign-off and the open questions it cites |
| `pages past their limit` | Shown only if one is, with its lines and its limit |
| `closing read due` | Shown only once 100 decisions follow the last closing read, with the command that prints the brief |

In the summary above, `affected: E8493a` means E8493a relies on F8pyr6, which F6qmwc has since replaced. Past ten ids, a line gives the count, the first ten, and the command that lists them all. [Specs: build from a document you signed off](specs.md) shows a live spec in the summary. If a git hook is missing, the summary says so, with the fix:

```text
git hooks are off, so nothing checks the record before a push: hook.ledger-pre-push isn't in git's config; run ledger init
```

The summary says the same of the Claude Code setup: a hook missing from `.claude/settings.json`, or no `CLAUDE.md` holding Ledger's section. Each line names `ledger init` as the fix, which Claude runs without asking.

## Good to know

- The session-start hook prints 8,000 bytes at most, because Claude Code shows only the start of a longer output. A long summary lists fewer questions and ids, and says how many it left out. A very long one is cut at a line, but keeps the lines on pages and the closing read; `ledger agent` prints the rest.
- `ledger agent` runs to about 130 lines. Each open question for Sam adds a line, up to ten, and each live spec adds one.
- Claude shortens a page past its limit, and never raises it with you.
- If Ledger can't read the record, the error takes the place of the summary, and the rest still follows. See [Troubleshooting: what a refusal or report means](troubleshooting.md).

## Reference

- [`ledger hook`: what Ledger's git and Claude Code hooks run](commands/hook.md): the session-start hook.
- [Several people: one record, each with sessions of their own](people.md): the person at the keyboard.
- [Formats: the record keeps up with Ledger](formats.md): what the summary says about the format.
- [Glossary](glossary.md): each term, defined once.

## Related

- [Recording: what settles today is written down today](recording.md)
- [Claude's calls: see what Claude decided without you](claudes-calls.md)
- [`ledger agent`: what Claude reads at each session start](commands/agent.md)
