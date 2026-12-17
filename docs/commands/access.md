# `ledger access`: choose who can read the record

`ledger access` gives a key access to an encrypted record, takes it away, and changes the project key. Each command stages what it changed in `.ledger/access/` and commits nothing. Once you commit and push, the change reaches everyone who pulls it.

## Example

Dana made a key with `ledger key new dana` and sent you the public key it printed, saved here as `dana.pub`:

```sh
# Give Dana's public key access
ledger access add dana "$(cat dana.pub)"

# Commit the access file, and share it
git commit -m "Give Dana access" && git push
```

```text
locked the ring for dana, in .ledger/access/dana, and staged it
next: commit .ledger/access/dana, and push it: once dana pulls it, their key opens the record
```

Once Dana pulls the commit, `ledger list` or any command that reads the record opens it on Dana's machine.

## Usage

```text
ledger access add NAME KEY
ledger access remove NAME
ledger access rotate
ledger access list [--json]
```

| Command | What it does |
|---|---|
| `add NAME KEY` | Encrypts the ring for the public key `KEY`, in `.ledger/access/NAME` |
| `remove NAME` | Deletes `.ledger/access/NAME`, adds a new project key, and encrypts the ring again for everyone left |
| `rotate` | Adds a new project key, and encrypts the ring again for everyone |
| `list` | Prints each access file by name, with its public key |

| Flag | What it does |
|---|---|
| `--json` | With `list`, prints each access file's name, public key and `locks_ring` as JSON. `locks_ring` is false for a file holding its public key alone, locking no ring |
| `--help` | Prints the help of each |

## Taking access away

```sh
# Take Dana's access away
ledger access remove dana
```

```text
removed .ledger/access/dana
made the project key a3be9f8b, and locked the ring again for sam
staged .ledger/access/
next: commit .ledger/access/; new lines seal with a3be9f8b here at once, and on other machines once it reaches the default branch
```

Nothing is encrypted again. Each line keeps the project key it was sealed with until the line changes. So Dana's key still opens every line it opened before. `ledger access rotate` adds a new project key the same way, removing no one.

New lines seal with the new key on your machine at once. On other machines, they do so once the commit reaches the default branch, and they have fetched it.

Key changes on two branches at once conflict on the access files. To settle it, take both rings, then change the key again with `ledger access rotate`.

## What it refuses

Every `ledger access` command refuses if the record isn't encrypted. Those that change access also refuse if the record is locked on this machine:

```text
ledger: the record is locked on this machine: no key here opens an access file in .ledger/access
fix: ask someone who can read the record to give your key access; where this machine has no key, ledger key new makes one, and ledger key list prints its public key
```

`ledger access add` refuses a name an access file has already. `ledger access remove` refuses the last access file, because no one could read the record without it:

```text
ledger: sam's is the only access file, and taking it away would lock everyone out of the record
fix: give another key access first, with ledger access add NAME KEY
```

`ledger access list` marks an access file that holds a public key and no ring. That file is a request for access, and only `ledger access add NAME` grants it.

## Exit codes

| Code | When |
|---|---|
| 0 | Done, and staged |
| 1 | Refused |
| 2 | A flag or argument it can't read |

## Related

- [Encryption: a private record in a public repository](../encryption.md)
- [`ledger key`: make the key that opens encrypted records](key.md)
- [`ledger encrypt`: keep the record encrypted in git](encrypt.md)
