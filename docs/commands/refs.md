# `ledger refs`: where each cited id stands

`ledger refs` finds each id a file cites and says where it stands in the record. Use it on a page before you commit, or on any text you paste in.

## Example

```sh
# Check the ids product.md cites
ledger refs .ledger/product.md
```

```text
D2 in force
D3 in force
Q1 open, for Sam
```

It prints one line for each id, in the order the file cites them.

## Usage

```text
ledger refs [FILE] [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints each id and where it stands as JSON |
| `--help` | Prints the help |

Without a file, `ledger refs` reads standard input:

```sh
printf 'D1 and F2\n' | ledger refs
```

```text
D1 replaced by D2
F2 in force
```

## What it reads

It reads the text as `ledger check` reads a page. An id in fenced code, or in a code span holding more than the id, isn't read as a citation. Each id is one of these:

- in force, or replaced and by what;
- open, or answered and by what;
- dropped;
- an experiment at its status;
- withdrawn;
- not found.

## Exit codes

| Code | When |
|---|---|
| 0 | Printed, whatever the ids say |
| 1 | A log or `.ledger.toml` it can't read |
| 2 | A file it can't read, or a flag it can't read |

## Related

- [`ledger check`: hold the record to its rules](check.md)
- [Checks: a broken record never reaches a commit](../checks.md)
