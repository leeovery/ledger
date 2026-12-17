# Encryption: a private record in a public repository

Ledger can keep the record encrypted in git, if your repository is public or shared with people who shouldn't read the design. Encryption starts at the commit you turn it on. Every machine with a key still reads and writes the record as plain text, so Claude keeps it as before. A clone without a key gets sealed lines in place of the text.

## Try it

Sam makes a key, once, then turns encryption on in the project:

```sh
# Make your key, and print its public key
ledger key new sam

# Encrypt the record from now on
ledger encrypt on

# Commit the record, now encrypted
git commit -m "Encrypt the record"
```

`ledger encrypt on` makes the project key, encrypts it for Sam's key and stages the record again:

```text
made the project key 058f303a, locked for your key sam
wrote .ledger/access/p545sb, .ledger/.gitattributes, .ledger.toml
staged what git tracks of .ledger/ again, encrypted, and .ledger.toml
next: commit .ledger.toml and .ledger/, which git stores encrypted, and keeps plain on disk
```

`.ledger/access/p545sb` is Sam's access file, named by Sam's id.

`ledger key new` says to keep a copy of the key itself somewhere safe, and a password manager is a good place for it.

To read the record, Dana clones the repository and joins. Joining makes Dana a key, if Dana has none, and writes a request for access holding its public key:

```sh
# Join, which asks for access
ledger join --name Dana

# Commit the request, and share it
git commit -m "Dana joins" && git push
```

Once Sam pulls it, the summary says `Dana is waiting for access, to grant as ledger agent people says: ledger access add Dana`. Sam grants the request:

```sh
# Grant Dana's request
ledger access add Dana

# Commit the access file, and share it
git commit -m "Give Dana access" && git push
```

Once Dana pulls that commit, `ledger list` or any command that reads the record opens it there:

```text
ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/glossary.md, .ledger/now.md, .ledger/product.md
```

## What happens

- Git stores each line of the record's files in `.ledger/` as a sealed line, such as `L1:058f303a:WkqGoYgpRyxB1EuoxNZi3buWqkDO`. Only `.gitattributes`, `people.toml`, the access files and the requests stay plain.
- On disk, in `git diff` and in `git log -p`, the record reads as plain text on every machine with a key.
- A one-line edit changes one stored line, so commits stay as small as before.
- In a clone without a key, the summary says the record is locked, and Claude records nothing.
- A commit or a push holding a plain line is refused, as [A plain line is refused at commit or push](troubleshooting/plain-line-refused.md) shows.
- A request gives no access until someone grants it, even if encryption is turned off and on again.
- `ledger access remove Dana` takes Dana off, and new lines seal with a new project key from then on.
- Claude reads its guidance on turning encryption on and changing access in `ledger agent encryption`, only in a session that needs it.

## Good to know

- Every commit from before `ledger encrypt on` stays plain in history, and so does any branch cut before it. Ledger doesn't rewrite history, even after a key leaks.
- Encryption hides the text of each line, not the shape of the record. Anyone who can clone the repository still sees:
  - the names of the files under `.ledger/`, and of the access files;
  - `.ledger.toml` and the commit messages;
  - how many lines each file has, and which lines are equal.
- Removing someone works forward. They can still open every line sealed before, until that line changes. A machine that hasn't fetched the removal keeps sealing with the old key.
- A machine without Ledger runs no hooks and no filter, so it can commit plain lines to `.ledger/` and push them. The next commit on a machine with Ledger is refused until those lines are sealed, but history keeps them plain.

## Reference

| Command | What it does |
|---|---|
| `ledger key new NAME` | Makes your key, and prints its public key |
| `ledger key list` | Lists your keys, each with its public key |
| `ledger encrypt on` | Encrypts the record in git |
| `ledger encrypt off` | Keeps the record plain in git again |
| `ledger join --name NAME` | Joins the project, and asks for access |
| `ledger access add NAME` | Grants the request of `NAME` |
| `ledger access add NAME KEY` | Gives a public key access, for one of the people |
| `ledger access remove NAME` | Takes access away, with a new project key |
| `ledger access rotate` | Adds a new project key, removing no one |
| `ledger access list` | Lists who has access |

A diff writes plain text to a temporary folder for a moment, as git's textconv always does.

Each command has a doc with its flags and refusals:

- [`ledger key`: make the key that opens encrypted records](commands/key.md)
- [`ledger encrypt`: keep the record encrypted in git](commands/encrypt.md)
- [`ledger access`: choose who can read the record](commands/access.md)

## Related

- [Settings: what `.ledger.toml` holds](settings.md)
- [Checks: a broken record never reaches a commit](checks.md)
- [The record is locked on this machine](troubleshooting/record-locked.md)
