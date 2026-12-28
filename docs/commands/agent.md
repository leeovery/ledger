# `ledger agent`: what Claude reads at each session start

`ledger agent` prints where the record stands, then how to keep it. The session-start hook prints the summary and the opening of the practice, then tells Claude to run `ledger agent` and read the rest. The hook fires at each new session, after a `/clear` and after a compaction, but not on a resumed session.

## Example

```sh
# The summary, and the first line of the practice
ledger agent | head -n 13
```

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

# How to keep the record
```

It prints the summary, then the practice, which this example cuts after its heading.

## Usage

```text
ledger agent
ledger agent close [--area NAME | --since DATE]
ledger agent spec
ledger agent entries
ledger agent merge
ledger agent people
ledger agent encryption
ledger agent tidy
```

## The summary and the practice

The summary says:

- who is at the keyboard, or, if the person at the keyboard hasn't joined, that Claude onboards them first;
- whether the record is locked on this machine, with how access comes to you: join, wait on your request, or bring your key here. Of a locked record, the summary gives only what to read first and the lines on the hooks below, as it can't read the rest;
- what to read first: `now.md`, your latest session file, then those others wrote since;
- your session file for today, and whether it is started;
- who is waiting for access, if you can grant it;
- whether the git hooks are off, and what to do;
- whether Ledger's Claude Code hooks or `CLAUDE.md` section are missing, naming `ledger init` as the fix;
- how much is in force and running;
- what waits on the person at the keyboard: the first ten open questions for them, the calls from their sessions, and affected entries;
- every live spec, each with the decision signing it off and the open questions it cites;
- the pages past their limit, if any, in one line;
- whether a closing read of the whole record is due, with the command that prints its brief.

The practice follows. It covers:

- the talk comes first: Claude talks as it would without Ledger, and keeps the talk in today's session file;
- when a point becomes a decision: a hedge is a lean, a plain yes settles one small change, and Claude offers once to lock in what a thread settled;
- when something measured, tested or checked is recorded as a finding;
- going back over the session files before Claude offers to lock in, or writes a spec;
- sending a closing read when one is due, and what Claude puts right itself or brings to you;
- running `ledger migrate` at once when the summary or any command names it, then rereading the practice, and `ledger agent entries` if Claude had read it, and running the command again;
- running `ledger init` and committing what it wrote when the summary or a check names it;
- when to read `ledger agent people`: onboarding someone new, granting access, adding a contact, and someone leaving;
- who speaks: whose agreement a call waits on, who answers and signs off, and saying whose decision it was before changing it;
- when to record, pulling first, and bringing in an area's past when work first touches that area;
- catching the record up whenever Claude finds it behind the product, which is never a fault;
- reading `ledger agent tidy` when you ask Claude to tidy or organise the project's existing docs;
- when to write a spec;
- how to keep each file and page, and what `pages` holds a doc to;
- how to change a frozen file on purpose, with your go;
- keeping an encrypted record as usual, recording nothing while it is locked, and reading `ledger agent encryption` first to turn encryption on or change who holds access;
- what to do when a page runs past its limit;
- whose decision it is;
- how to read the record, and the note giving the commits where a decision was built, if no spec cites it;
- branches, and keeping the record on the default branch while work is built on another;
- when to read `ledger agent merge` and `ledger agent entries`;
- what to do when Ledger lacks something a project needs.

If the record doesn't load, the summary says why, and the practice still prints.

A page past its limit is reported for Claude alone. Claude shortens the page, or raises its limit with the reason in today's session file, and never raises it with you:

```text
pages past their limit: .ledger/now.md (45 lines, limit 40)
```

In a project not set up for Ledger, `ledger agent` says so, and exits 1. It teaches nothing about setting up, and names `ledger setup` as the fix:

```console
$ ledger agent
ledger: this project isn't set up for Ledger: there's no .ledger.toml at /Users/sam/shop
fix: ledger setup
```

## The closing read

`ledger agent close` prints a brief for a fresh agent, one that wasn't in the talk. Claude sends one before offering to lock in what you agreed, if the talk ran past one sitting. It adds the thread's name and the list it means to offer, for the agent to check. You can ask for a closing read at any time.

A closing read of the whole record also comes due after every 100 decisions. The summary then says so, in a line:

```text
closing read due: 104 decisions since the last, on 2026-12-28; ledger agent close --since 2026-12-28 prints its brief
```

The count starts after the last read entry in the log. If there is none, it takes in every decision, and the date is the day the earliest of the last 100 was recorded. A decision replaced or withdrawn since still counts, but one from an import doesn't. Nothing is refused while a closing read is due.

Claude sends the agent in the background without asking you, and says it's running. Once the report is in, Claude adds a [read entry](../entries.md), then checks each finding against the session files. What happens next depends on whose words would change:

| If the finding is | Claude |
|---|---|
| A page out of step with the record, or a call of Claude's own no person agreed | Puts it right |
| Something a person said was decided that never went in, or an open question they clearly answered | Records it by their name, and tells you |
| Something agreed while shaping, but never locked in | Brings it to you, and your yes makes it a decision |
| A person's decision, or one a person agreed, that later talk overtook or contradicts | Brings it to you, beside what overtook it |
| An entry that says what a person didn't, or gives them an idea of Claude's | Brings it to you, beside what was said |

Claude says whose each one is, and brings you a few at a time, starting with what bears on work under way.

The agent reads:

- each session file the brief covers;
- your own messages in the Claude Code conversations, if this machine has them;
- the record, with `product.md` and `now.md`;
- the list Claude added, if there is one.

It returns:

- what the list has wrong, and what it misses;
- what settled in the talk but was never recorded;
- what you agreed while shaping something new, and were never offered to lock in;
- what you said that the session file misses, or tells differently;
- entries that misstate what was said;
- a decision recorded as a person's that was Claude's;
- an entry by someone other than who said it;
- questions the talk answered or dropped;
- entries in force that contradict each other, or that something later overtook;
- places `product.md` is out of step with the record.

Each finding says whether your own messages confirm it. What bears on work under way comes first.

The brief says what counts as settled, so a lean isn't reported as a missing decision. A yes while something new was being shaped comes back as a point to offer you. The brief lists each session file with the name of its person. The agent writes nothing itself. The session that sent it records what it finds, or offers it to you.

| Flag | Which session files the brief covers |
|---|---|
| none | Every session file |
| `--since DATE` | Those dated `DATE`, such as 2026-12-11, or later |
| `--area NAME` | Each file in which an entry of the area was said, and each file such an entry cites |

## The practice for specs

`ledger agent spec` prints how Claude handles a spec. It opens by saying it applies only to work that needs a spec. The top level of the practice tells Claude when to read it:

- once Claude judges a piece of work needs a spec, before starting a draft or writing it;
- whenever a spec is live in `.ledger/specs/`.

It covers:

- locking in what was agreed for the work, then the audit of the decisions against the code, with the brief for the fresh agent that runs it;
- writing a spec, and naming it in `now.md`;
- the check of the spec against the decisions before sign-off, with its own brief, and the short list you get with the spec;
- the sign-off, giving in `commits` the commit that holds the spec, with an example entry;
- building, the audit again on the code as built, then moving the spec into `.ledger/specs/built/`;
- scrapping a piece of work, giving in `commits` the last commit that held its live spec.

[Specs: build from a document you signed off](../specs.md) shows a spec from start to sign-off.

## Topics, read when needed

Five topics hold what Claude needs only at certain moments, so they cost no tokens at each session start. The practice says when Claude reads each one:

| Topic | Claude reads it when |
|---|---|
| `ledger agent entries` | Claude is about to record the first entry of a sitting |
| `ledger agent merge` | A merge or rebase leaves `ledger check` or a git hook refusing |
| `ledger agent people` | Someone joins, asks for access or leaves, or the talk needs a contact |
| `ledger agent encryption` | You ask to encrypt the record, or to change who holds access |
| `ledger agent tidy` | You ask to tidy or organise the project's existing docs |

`ledger agent entries` covers:

- the fields every entry takes, such as `by` and `said`;
- evidence naming an artefact, such as a doc, by path, and code only by commits;
- replacing, updating, withdrawing and keeping an entry;
- the fields of each entry type, with one example of each, the moved and read entries among them.

`ledger agent merge` covers:

- two entries with one id, and how to mend them by hand;
- a clash the default branch already holds;
- a section of a session file repeated.

[Two entries with one id after a merge or rebase](../troubleshooting/duplicate-ids.md) shows the first mend from your side, and [A session file repeats a section](../troubleshooting/repeated-section.md) the last.

`ledger agent people` covers:

- onboarding the person at the keyboard;
- a second machine, and a key held on another machine;
- access asked for and granted;
- contacts, with `ask` and `from`;
- someone leaving, with `ledger leave`;
- changing a name by hand in `.ledger/people.toml`.

`ledger agent encryption` covers:

- what encryption does, and the keys;
- turning it on;
- granting, removing and rotating access;
- a record locked on this machine, and what each fix line means;
- `LEDGER_KEY` for a cloud session, and the filter in the git config;
- what never goes in the repository or on a command line.

`ledger agent tidy` covers:

- when a tidy runs, and that it is never a step of setting up;
- the question asked of each file, "what job does this file do today?", and where each answer places it;
- the steps, from listing every file to repointing old paths, with each doc checked against the code before anything is placed;
- moving, never copying, and deleting only what can be made again;
- the history folder, `frozen`, and how to change a frozen file on purpose;
- work in progress, which gets one spec;
- the moved entry, with an example for a file, a folder, a report and a commit.

[Tidying: every doc in its place, in one pass](../tidying.md) shows a tidy from your side.

Every example entry in a topic is one `ledger add` takes, worded for the person at the keyboard.

## After an upgrade

An upgrade can change the guidance: the practice, its opening and the topics. A Claude Code conversation still open then holds the old words. Ledger tells it at its next command:

```console
$ ledger show D89cwm > /dev/null
This conversation hasn't read Ledger's guidance as it now stands: run `ledger agent` and read all it prints, then again any of its topics you had read. It replaces what you read before. If you're a subagent, don't: say in your report that the conversation that sent you needs to.
```

The line goes to standard error after the command's own output, and changes no exit code. The git hooks print it too, so a commit or a push shows it. It stops once Claude runs `ledger agent` and so reads the guidance. Until then, a conversation sees the line at most once every 2 minutes. If the guidance changes again, Ledger says so at once.

A subagent shares the id of the conversation that sent it, so it may be the one to see the line. It then says in its report that the conversation needs to read the guidance.

To know what a conversation has read, `ledger agent` keeps a marker outside your project. Beside it, one file for each version of the guidance holds when Ledger last said the line:

- Each marker is a small file named by the conversation's id, in `ledger/conversations` in your cache folder. On a Mac, that is `~/Library/Caches/ledger/conversations`.
- The marker is a fingerprint of the guidance, so an upgrade that leaves the guidance alone says nothing.
- A conversation with no marker is told as well, such as one opened before Ledger kept markers.
- Each time `ledger agent` writes a marker, it clears files there older than 30 days.

Ledger says nothing of it:

- outside Claude Code, which sets the id in `CLAUDE_CODE_SESSION_ID`;
- with `--json`, or on a command line it can't act on;
- from `ledger agent` and its topics;
- from `ledger setup`, `ledger init` and `ledger migrate`, which send Claude to `ledger agent` themselves;
- from the two Claude Code hooks, and the filter git runs;
- if `ledger agent` would print no practice, as in a project not set up for Ledger, on a branch from before it, or with settings it can't read;
- if the marker can't be read or written, as in a sandbox that blocks your cache folder.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, even if the record doesn't load |
| 1 | Outside a project set up for Ledger, or `--area` naming an area with no entries |
| 2 | Both `--area` and `--since`, or a flag it can't read |

## Related

- [Session start: Claude begins where you left off](../session-start.md)
- [Specs: build from a document you signed off](../specs.md)
- [`ledger hook`: what Ledger's git and Claude Code hooks run](hook.md)
