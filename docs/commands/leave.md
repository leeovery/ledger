# `ledger leave`: mark someone as having left the project

`ledger leave` marks one of the people as having left, when they stop working on the design. Their name stays on every entry they made, and what waits on them shows in the summary. On an encrypted record, their access goes in the same step.

## Example

```sh
# Sam marks Dana as having left, then commits
# and pushes what it staged
ledger leave Dana
```

```text
marked Dana as having left, on 2026-12-17, in .ledger/people.toml, and staged it
removed .ledger/access/p57dyh, Dana's access file
made the project key a697ba8a, and locked the ring again for Sam
staged .ledger/access/
next: commit .ledger/people.toml and .ledger/access/, and push
new lines seal with a697ba8a here at once, and on other machines once it reaches the default branch
```

Dana's line in `.ledger/people.toml` keeps its id and name, and gains the day she left, as `left = 2026-12-17`.

On a record kept plain, `ledger leave` prints the first line and the `next:` line alone. It stages what it changed, and commits nothing.

## Usage

```text
ledger leave NAME
```

`NAME` is one of the people, by name, or by id if two people share the name.

| Flag | What it does |
|---|---|
| `--help` | Prints the help |

## What changes for someone who has left

Ledger prints them as `Dana (left)` wherever it names them, such as in `ledger show`, `ledger list` and the summary. JSON output keeps their id, as before:

```text
Q4atvc question, 2026-12-17, by Dana (left), in billing
```

- Every entry they made stays valid.
- No new entry names them in `by`, `for` or `agreed`, and nothing new is recorded at their keyboard.
- `ledger join --name Dana` refuses them, and `ledger access add Dana` gives them no access.
- Their session files stay theirs, and a `said` or `cites` may still name a section of one.

## What waits on them

The summary lists, a line for each person who has left, their open questions and the calls Claude made in their sessions:

```text
left, with open questions for Dana (left): Q4atvc; Claude's calls from their sessions, not agreed: D4es44
```

Hand each question on to someone else with an `assign` entry. Any person may agree one of Claude's calls, or replace or withdraw it.

## Taking access on an encrypted record

On an encrypted record, `ledger leave` first takes away their access file, or their request for access. It then makes a new project key, so their key opens nothing recorded after. It makes the key even if they had neither file. Access and leaving can't happen in the wrong order, because one command does both.

Their key still opens every line sealed before, as [`ledger access`: choose who can read the record](access.md) explains.

## What it refuses

| If `NAME` is | Then |
|---|---|
| No one's name or id | Refused: name one of the people |
| A contact | Refused: only people leave |
| Claude | Refused: Claude is never one of the people |
| Someone who has left already | Refused |
| You, the person at the keyboard | Refused: another person marks you |

On an encrypted record, it also refuses as `ledger access remove` does. That covers a record locked on this machine, and their access file being the last one.

## Coming back

If Dana comes back, take `left` off her line by hand, then commit and push it. She then joins again with `ledger join`. Until then, the summary on her machine says what to do:

```text
at the keyboard: Dana (left)
this machine's person, Dana, left the project on 2026-12-17, so nothing new is recorded in their name
fix: if Dana is back on the project, take left = 2026-12-17 off their line in .ledger/people.toml, commit it and push, then join with ledger join --name Dana
```

## Exit codes

| Code | When |
|---|---|
| 0 | Marked, and staged |
| 1 | Refused |
| 2 | No name given, or a flag it can't read |

## Related

- [Several people: one record, each with sessions of their own](../people.md)
- [`ledger access`: choose who can read the record](access.md)
- [`ledger join`: join a project as the person at the keyboard](join.md)
