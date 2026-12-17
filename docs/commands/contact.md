# `ledger contact`: add someone outside Ledger

`ledger contact add` adds a contact: someone whose answer or word the record carries, but who never uses Ledger, such as counsel or a supplier. Claude runs it when the talk needs someone the record doesn't know, once you've confirmed the name.

## Example

```sh
# Claude adds counsel, then commits
# .ledger/people.toml
ledger contact add counsel
```

```text
added counsel to the contacts in .ledger/people.toml, as c5ax4c, and staged it
next: commit .ledger/people.toml, and push
```

It gives the contact a new id, such as `c5ax4c`, and adds them to `.ledger/people.toml`. It stages the file and commits nothing.

## Usage

```text
ledger contact add NAME
```

| Flag | What it does |
|---|---|
| `--help` | Prints the help |

## Using a contact

Entries name a contact in two fields, by name or id:

- `ask`, on a question: the contact its person asks, shown as `for Sam, ask counsel`;
- `from`, on any entry: the contact whose word it records, shown as `by Sam, from counsel`.

`ledger list --ask counsel` lists the open questions that wait on counsel:

```text
Q2auf3 2026-12-16, billing, open, for Sam, ask counsel: Must a refund show VAT?
```

`ledger add` refuses a contact it doesn't know, naming `ledger contact add` as the fix. A person joins with `ledger join` instead, because only people sit at a keyboard.

## What it refuses

`ledger contact add` refuses a name that is taken, or that no one can go by:

| If `NAME` is | Then |
|---|---|
| A contact already | Refused: use their name as it is, or another |
| One of the people, or a service | Refused: a person, a contact and a service never share a name |
| Shaped as an id, such as `p57dyh` | Refused: no one goes by an id as their name |
| Claude | Refused: no one but Claude goes by it |

## Exit codes

| Code | When |
|---|---|
| 0 | Added |
| 1 | Refused |
| 2 | No name given, or a flag it can't read |

## Related

- [Several people: one record, each with sessions of their own](../people.md)
- [`ledger join`: join a project as the person at the keyboard](join.md)
- [Entries: every field `ledger add` takes](../entries.md)
