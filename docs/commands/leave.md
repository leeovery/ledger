# `ledger leave`: mark someone as having left the project

`ledger leave` marks one of the people as having left, when they stop working on the design. Their name stays on every entry they made, and what waits on them shows in the summary. Their access goes in the same step, so they read nothing recorded after, except lines on a branch cut before they left, until it merges.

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

On a record kept plain, it makes no project key, so the two lines naming the key are left out. There, if they hold no access file and no request, it prints the first line and the `next:` line alone. It stages what it changed, and commits nothing.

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

- Every entry they made stays valid, and a branch of theirs, made while they were on the project, merges as any other.
- No new entry names them in `by`, `for` or `agreed`, and nothing new is recorded at their keyboard.
- `ledger join --name Dana` refuses them, and `ledger access add Dana` gives them no access.
- Their session files stay theirs, and a `said` or `cites` may still name a section of one.

## What waits on them

The summary of each person still on the project lists, a line for each person who has left, their open questions and the calls Claude made in their sessions:

```text
Dana has left: open questions for them: Q3nfjz; Claude's calls from their sessions, not agreed: D6afqj; assign each question; agree, replace or withdraw each call, as ledger agent people says
```

Hand each question on to someone else with an `assign` entry. A call from their sessions waits on no one now, as `ledger show` says. Any person may agree it, or replace or withdraw it.

## Taking their access

`ledger leave` first takes their access file and their request for access, on every record. Encryption turned off keeps both, so without this they would get access back once it is turned on again. On an encrypted record, it then makes a new project key, which their key doesn't open. It makes the key even if they had neither file. A branch cut before they left keeps their key until it merges, so lines recorded on it in between stay open to them. Access and leaving can't happen in the wrong order, because one command does both.

Their key still opens every line sealed before, as [`ledger access`: choose who can read the record](access.md) explains.

## A grant merged after they left

Someone who has left holds no access file and no request. A grant made on a branch cut before they left brings one back when it merges. The git hooks and `ledger check` refuse it:

```text
.ledger/access/p57dyh: is an access file: Dana left the project on 2026-12-17, and only the people still on it join or hold access; take it out with ledger access remove Dana, which makes a new project key on an encrypted record, which their key doesn't open
```

Until it goes, every change of access refuses too, `ledger encrypt on` among them. Run `ledger access remove Dana`, then commit what it staged.

## What it refuses

| If `NAME` is | Then |
|---|---|
| No one's name or id | Refused: name one of the people |
| A contact | Refused: only people leave |
| A service | Refused: `ledger service remove` takes it out |
| Claude | Refused: Claude is never one of the people |
| Someone who has left already | Refused |
| You, the person at the keyboard | Refused: another person marks you |

On an encrypted record, it also refuses as `ledger access remove` does. That covers a record locked on this machine, and their access file being the last of the people's. The access file of a service never counts.

## Coming back

Whether Dana comes back is for the people still on the project. One of them takes `left` off her line by hand, then commits and pushes it. She then joins again with `ledger join`. Until then, the summary on her machine says she has left, and gives no fix:

```text
at the keyboard: Dana
Dana has left this project, so record nothing on this machine; whether Dana comes back is for the people still on it, one of whom takes left off their line
```

The summary on her machine lists nothing waiting, on her or anyone, and no session file for today. `ledger add` there refuses with the same line.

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
