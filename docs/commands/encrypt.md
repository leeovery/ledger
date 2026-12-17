# `ledger encrypt`: keep the record encrypted in git

`ledger encrypt on` keeps the record encrypted in git, each line on its own, and plain on disk. `ledger encrypt off` keeps it plain in git again. Each stages what it changed and commits nothing, so you commit it as one change.

## Example

```sh
# Encrypt the record, then commit it
ledger encrypt on
git commit -m "Encrypt the record"
```

```text
made the project key 058f303a, locked for your key sam
wrote .ledger/access/p545sb, .ledger/.gitattributes, .ledger.toml
staged what git tracks of .ledger/ again, encrypted, and .ledger.toml
next: commit .ledger.toml and .ledger/, which git stores encrypted, and keeps plain on disk
```

`ledger encrypt on` does four things:

1. It makes the project key, and encrypts it for your key in your access file, `.ledger/access/p545sb`, named by your id.
2. It adds lines to `.ledger/.gitattributes` that send every file in `.ledger/` through Ledger's filter, beside the lines already there.
3. It sets `encrypt = true` in `.ledger.toml`.
4. It stages `.ledger/` again, encrypted, with `.ledger.toml`.

If you set the check on GitHub up while the record was plain, the check has no key yet. `ledger encrypt on` then ends with a line saying to run `ledger github on` again, which gives it one.

## Usage

```text
ledger encrypt on [--key NAME]
ledger encrypt off
```

| Flag | What it does |
|---|---|
| `--key NAME` | Encrypts the project key for the key `NAME` in your keys folder, if it holds more than one |
| `--help` | Prints the help |

`ledger encrypt on` needs the record at the format this Ledger writes. If it's older, run `ledger migrate` first.

## Turning it off

```sh
# Keep the record plain in git again
ledger encrypt off
```

```text
took Ledger's filter out of .ledger/.gitattributes, so git stores .ledger/ as it is on disk
cut each access file to its public key, kept for when encryption is turned on again: Sam, Dana
set encrypt = false in .ledger.toml
staged .ledger/ again, plain, and .ledger.toml
next: commit .ledger.toml and .ledger/; the record's history keeps its ciphertext
```

`ledger encrypt off` takes out only the filter lines `on` added. The union lines, and any lines of your own, stay. Each access file keeps its public key. If you turn encryption on again, Ledger makes a new project key and encrypts it for every key kept:

```text
made the project key d655e824, locked for your key sam
locked it too for each key kept since encryption was last on: Dana
wrote .ledger/access/p545sb, .ledger/access/p57dyh, .ledger/.gitattributes, .ledger.toml
staged what git tracks of .ledger/ again, encrypted, and .ledger.toml
next: commit .ledger.toml and .ledger/, which git stores encrypted, and keeps plain on disk
```

A request for access stays as it is, through `off` and `on`. Turning encryption on never encrypts the ring for it: only `ledger access add NAME` grants it.

## What it refuses

`ledger encrypt on` refuses:

- if encryption is on already;
- if your keys folder holds no key, or several and `--key` names none;
- if `--key` names a key the folder lacks;
- if your access file, kept from when encryption was last on, holds another public key than your key's;
- if your request for access is kept from then;
- if a file in `.ledger/access/` is named as no one's access file or request;
- if turning encryption off isn't committed yet, or the last commit's `.ledger.toml` doesn't parse;
- if a file git tracks under `.ledger/` is gone from disk.

`ledger encrypt off` refuses:

- if encryption is off already;
- if a file in `.ledger/` still holds sealed lines, for example because the record is locked on this machine;
- if a merge left a file of the record unmerged;
- if another `ledger` command is checking out again what a checkout left sealed;
- if a file git tracks under `.ledger/` is gone from disk.

Sealed lines block `off` because git would store each sealed line as if it were plain text. To undo `off` before you commit, see [`ledger encrypt on` is refused after turning it off](../troubleshooting/encrypt-on-refused.md).

## Exit codes

| Code | When |
|---|---|
| 0 | Turned on or off, and staged |
| 1 | Refused |
| 2 | A flag or argument it can't read |

## Related

- [Encryption: a private record in a public repository](../encryption.md)
- [`ledger access`: choose who can read the record](access.md)
- [Settings: what `.ledger.toml` holds](../settings.md)
