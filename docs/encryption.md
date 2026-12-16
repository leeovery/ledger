# Encryption: a private record in a public repository

If your repository is public, or shared with people who shouldn't read the design, Ledger can keep the record encrypted in git. Every machine with a key still reads and writes the record as plain text, so Claude keeps it as before. You never unlock anything before you work, and a clone without a key sees only ciphertext.

## Try it

Sam makes a key, once, then turns encryption on in the project:

```sh
# Make your key, and print its public key
ledger key new sam

# Encrypt the record, then commit it
ledger encrypt on
git commit -m "Encrypt the record"
```

`ledger encrypt on` makes the project key, encrypts it for Sam's key and stages the record again:

```text
made the project key e5a6b5f0, locked for your key sam
wrote .ledger/access/sam, .ledger/.gitattributes, .ledger.toml
staged what git tracks of .ledger/ again, encrypted, and .ledger.toml
next: commit .ledger.toml and .ledger/, which git stores encrypted, and keeps plain on disk
```

`ledger key new` says to keep a copy of the key itself somewhere safe, and a password manager is a good place for it.

To let Dana read the record, Dana runs `ledger key new dana` and sends Sam the public key it prints. Sam saves it as `dana.pub`, then gives it access:

```sh
# Give Dana's public key access
ledger access add dana "$(cat dana.pub)"
git commit -m "Give Dana access"
git push
```

Once Dana pulls that commit, the next `ledger` command opens the record on Dana's machine:

```text
ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/glossary.md, .ledger/now.md, .ledger/product.md
```

## What happens

- Git stores each line of `.ledger/` encrypted on its own, such as `L1:e5a6b5f0:WkqGoYgpRyxB1EuoxNZi3buWqkDO`.
- On disk, in `git diff` and in `git log -p`, the record reads as plain text on every machine with a key.
- A one-line edit changes one stored line, so commits stay as small as before.
- A clone without a key holds sealed lines. The summary at session start says the record is locked, and Claude records nothing until someone gives that machine's key access.
- A commit or a push holding a plain line in the record is refused, with the fix. See [A plain line is refused at commit or push](troubleshooting/plain-line-refused.md).
- `ledger access remove dana` takes Dana off, and new lines seal with a new project key from then on.

## Good to know

- Removing someone works forward. They can still open every line sealed before, until that line changes. A machine that hasn't fetched the change keeps sealing with the old key.
- A diff writes plain text to a temporary folder for a moment, as git's textconv does for every diff.
- A machine without Ledger runs no hooks and no filter, so it can commit plain lines to `.ledger/` and push them. The next commit on a machine with Ledger is refused until those lines are sealed, but history keeps them plain.
- Ledger can't rewrite history after a key leaks. `ledger access remove` stops the key opening new lines, but what was pushed before stays readable to it.

## Reference

| Command | What it does |
|---|---|
| `ledger key new NAME` | Makes your key, and prints its public key |
| `ledger key list` | Lists your keys, each with its public key |
| `ledger encrypt on` | Encrypts the record in git |
| `ledger encrypt off` | Keeps the record plain in git again |
| `ledger access add NAME KEY` | Gives a public key access |
| `ledger access remove NAME` | Takes access away, with a new project key |
| `ledger access rotate` | Adds a new project key, removing no one |
| `ledger access list` | Lists who has access |

Each command has a doc with its flags and refusals:

- [`ledger key`: make the key that opens encrypted records](commands/key.md)
- [`ledger encrypt`: keep the record encrypted in git](commands/encrypt.md)
- [`ledger access`: choose who can read the record](commands/access.md)

## Related

- [Settings: what `.ledger.toml` holds](settings.md)
- [Checks: a broken record never reaches a commit](checks.md)
- [The record is locked on this machine](troubleshooting/record-locked.md)
