# Lines are left sealed after a checkout

After a clone, a pull or a switch, files in `.ledger/` hold lines like these in place of text:

```text
L1:a3be9f8b:z5Oc9hm-gYRHj8fp3_uNjiPsz4c5
```

Each is a sealed line: the text as git stores it, encrypted with the project key the line names. Git checked it out without opening it, for one of the reasons below.

## Cause: no key opened it at checkout

| If | Then |
|---|---|
| Your key had no access yet | The record is locked. See [The record is locked on this machine](record-locked.md) |
| Your key got access after the checkout | The next command that reads or writes the record opens the lines |
| The checkout printed `were left sealed` | Mend what it names, then run `ledger list` |

Git sees no change once a key arrives, so it never checks the files out again by itself. Ledger does that instead. Any command that reads or writes the record, and the session start, checks out again each file holding lines a key here now opens:

```text
ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/glossary.md, .ledger/product.md
```

## Fix: mend a key Ledger can't use

A checkout can print why it left lines sealed, such as a `LEDGER_KEY` that holds no key:

```text
ledger: lines of .ledger were left sealed, as finding the keys to open them failed: LEDGER_KEY isn't a key Ledger can use: error at line 1: unknown identity type
fix: set LEDGER_KEY to the whole of a key file ledger key new made, or unset it; then any ledger command checks them out again, opened
```

Follow the fix it prints. Then run a command that reads or writes the record, such as `ledger list`, and the lines open.

## Fix: a file with edits of your own

Ledger never checks out again a file you edited beside its sealed lines, because your edits would be lost. It names the file, and the fix:

```text
ledger: not checked out again, as each holds edits of your own beside lines a checkout left sealed that a key here now opens: .ledger/now.md
fix: copy your edits aside, then rm .ledger/now.md && git checkout -- .ledger/now.md, and make them again
```

## Related

- [The record is locked on this machine](record-locked.md)
- [`ledger key`: make the key that opens encrypted records](../commands/key.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
