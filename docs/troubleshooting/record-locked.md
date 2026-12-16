# The record is locked on this machine

The summary at each session start opens with this, in a clone of an encrypted record:

```text
# Where the record stands
the record is locked on this machine, so what follows is only what it can read: .ledger/glossary.md:1 is sealed with key e5a6b5f0, which no key here opens
fix: ask someone who can read the record to give your key access; your keys are in /Users/dana/.config/ledger/keys, where ledger key new makes one, and ledger key list prints its public key
```

Every command that writes, such as `ledger add`, refuses:

```console
$ ledger add < entry.json
ledger: the record is locked on this machine, so ledger add can't write it: .ledger/glossary.md:1 is sealed with key e5a6b5f0, which no key here opens
fix: ask someone who can read the record to give your key access; where this machine has no key, ledger key new makes one, and ledger key list prints its public key
```

A command that reads, such as `ledger list`, prints what it can. One line on stderr comes first:

```text
ledger: the record is locked on this machine, so only what it can read is shown: .ledger/glossary.md:1 is sealed with key e5a6b5f0, which no key here opens
```

Claude says the record is locked, and records nothing until your key has access.

## Cause: no key here opens the record

The record is encrypted in git, and the files in `.ledger/` hold sealed lines that start `L1:`. The line names the project key that sealed it. No key in your keys folder opens that project key, for one of these reasons:

- this machine has no key yet;
- your key has never been given access;
- someone removed your access, and the line was sealed after that.

## Fix: get your key access

If this machine has no key, make one, then send its public key to someone who can read the record:

```sh
# Make a key, and print its public key
ledger key new dana
```

They save that public key as `dana.pub`, then give it access:

```sh
# Give Dana's public key access
ledger access add dana "$(cat dana.pub)"

# Commit the access file, and share it
git commit -m "Give Dana access" && git push
```

Once you pull their commit, `ledger list` or any command that reads the record opens it by itself:

```text
ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/glossary.md, .ledger/now.md, .ledger/product.md
```

If you already have a key on another machine, copy its file into this keys folder instead. `ledger key list` shows the public key of each key you have.

## Related

- [Encryption: a private record in a public repository](../encryption.md)
- [`ledger access`: choose who can read the record](../commands/access.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
