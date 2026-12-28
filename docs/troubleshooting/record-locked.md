# The record is locked on this machine

The summary at each session start opens with this, in a clone of an encrypted record:

```text
# Where the record stands
onboard first, as ledger agent people says: this machine's person isn't one of the project's people, as git's config names no ledger.person; ask their name, offering Sam, or someone new, run ledger join --name NAME, commit and push if it says to, then run ledger agent again
the record is locked on this machine, so the summary leaves out what the record holds until it opens here: .ledger/glossary.md:1 is sealed with key 058f303a, which no key here opens
fix: joining asks for access too, with your key or one it makes, for someone with access to grant; your keys folder, /Users/dana/.config/ledger/keys, isn't made yet: joining makes it with a key, or make it with mkdir -m 700 -p /Users/dana/.config/ledger/keys to bring one in
read first: .ledger/now.md, then the latest session files: .ledger/sessions/2026/12/16-p545sb.md (Sam)
today's session file: none until this machine's person joins
```

The summary leaves out the counts, the questions, the calls and the specs, because it can't read them.

The `fix:` line follows where your access stands. Once you have joined and asked, it names your request:

```text
fix: your request, .ledger/access/p57dyh.request, waits on someone with access, who grants it with ledger access add Dana; once you pull that, the record opens here
```

Every command that writes, such as `ledger add`, refuses:

```console
$ ledger add < entry.json
ledger: the record is locked on this machine, so ledger add can't write it: .ledger/glossary.md:1 is sealed with key 058f303a, which no key here opens
fix: ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder
```

A command that reads, such as `ledger list`, prints what it can. One line on stderr comes first:

```text
ledger: the record is locked on this machine, so only what it can read is shown: .ledger/glossary.md:1 is sealed with key 058f303a, which no key here opens
```

Claude says the record is locked, and records nothing until your key has access.

## Cause: no key here opens the record

The record is encrypted in git, and the files in `.ledger/` hold sealed lines that start `L1:`. The line names the project key that sealed it. No key in your keys folder opens that project key, for one of these reasons:

- you haven't joined, so you haven't asked for access;
- your request waits for someone to grant it;
- someone removed your access, and the line was sealed after that.

## Fix: join, and get your request granted

Join, which writes a request for access holding the public key of your key. Joining makes a key if this machine has none:

```sh
# Join, which asks for access
ledger join --name Dana

# Commit the request, and share it
git commit -m "Dana joins" && git push
```

Someone who can read the record pulls it, then grants it:

```sh
# Grant Dana's request
ledger access add Dana

# Commit the access file, and share it
git commit -m "Give Dana access" && git push
```

Once you pull their commit, `ledger list` or any command that reads the record opens it by itself:

```text
ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/glossary.md, .ledger/now.md, .ledger/product.md
```

If you already have access, or have asked, with a key on another machine, copy that key into this keys folder instead. If the folder isn't there yet, make it first, as the `fix:` line says. Joining sets your id on this machine, then refuses until you do, because each person keeps one key. `ledger key list` shows the public key of each key you have.

## Fix: take out an edit git refuses

If you edit a file in `.ledger/` while the record is locked, git refuses to store it:

```console
$ git add .ledger/now.md
ledger: can't store .ledger/now.md: the record is locked on this machine, so no plain line can be stored
fix: copy your edits aside, then rm .ledger/now.md && git checkout -- .ledger/now.md, so git works here again, and make them again once the record opens on this machine; ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder
fatal: .ledger/now.md: clean filter 'ledger' failed
```

From git 2.98, `git status` fails the same way. So can a `git pull`, even the one that brings your access. Copy your edits somewhere outside the repository, then put the file back:

```sh
# Put the sealed file back, from the root
rm .ledger/now.md
git checkout -- .ledger/now.md
```

If you edited several files, git names the next one, and the same steps clear each.

Git then works again. Pull your access once someone grants it, and run `ledger list` to open the record. Then make your edits again.

For a new file, or one in a merge conflict, the `fix:` line says only how to get access. Leave a new file unstaged until the record opens.

In a merge conflict, copy your edits aside and run `git merge --abort`, because git can't pull your access until then. Merge again once the record opens.

## An older record waits on someone with access

If the record is at an older format too, this machine can't migrate it, and no one joins an older record. The summary ends with:

```text
.ledger.toml: the record is format 6, older than this Ledger, which writes format 10, and locked on this machine, which can't migrate it
fix: its migration waits on someone with access: once they run ledger migrate, commit and push it, and you pull it, ledger join asks for access
```

Ask someone with access to migrate the record and push it. Once you pull their commit, join as above.

## Related

- [Encryption: a private record in a public repository](../encryption.md)
- [`ledger access`: choose who can read the record](../commands/access.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
