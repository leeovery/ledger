# `ledger search`: find an entry by its words

`ledger search` lists the entries whose text holds every word you give, in any case. Claude uses it to find an entry when it doesn't know the id.

## Example

```sh
# Find what the record says about the gateway
ledger search gateway
```

```text
F6qmwc 2026-12-16, billing, in force: The gateway settles in three days.
```

It prints one line for each match, as `ledger list` does, or `no entries match`.

## Usage

```text
ledger search WORDS [--all] [--json]
```

| Flag | What it does |
|---|---|
| `--all` | Searches every entry, such as replaced decisions, answered questions and withdrawn entries |
| `--json` | Prints the entries as JSON |
| `--help` | Prints the help |

## What it searches

An entry matches only if its text holds every word. The text of an entry includes what is recorded on it later:

- the notes on a question or a decision;
- the answer to a question;
- the progress of an experiment.

A word equal to the old id of an entry, such as `B22`, matches that entry too. An import keeps the old id as `was` in the `origin` of the entry.

Without `--all`, `ledger search` looks only at what's in force or open:

- decisions and findings in force;
- open questions;
- experiments planned or running.

With `--all`, the same search finds F8pyr6 too:

```text
F8pyr6 2026-12-16, billing, replaced by F6qmwc: The gateway settles in two days.
F6qmwc 2026-12-16, billing, in force: The gateway settles in three days.
```

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, even if nothing matched |
| 1 | A log or `.ledger.toml` it can't read |
| 2 | No words given, or a flag it can't read |

## Related

- [`ledger list`: entries filtered by what you need](list.md)
- [`ledger show`: one entry and what became of it](show.md)
