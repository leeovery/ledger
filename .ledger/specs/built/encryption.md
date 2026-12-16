# Encrypting the record

What this builds: a project can keep its record encrypted in git while every machine with a key reads and writes it plain, with nothing to lock or unlock (D100). Each project has its own key, locked for each person who can read it (D101). Removing someone or changing a key works forward (D102). One command turns it on and off (D103), and a machine without a key can't commit plain lines (D104). The research behind it is R2.

Written for Claude and its agents. Build it as `.ledger/specs/built/first-build.md` says the code is built: Lee's Go skills, the repo's gates, the full suite once per pull request.

## What changes

1. Lines are encrypted on their own, under a ring of project keys.
2. `ledger filter` is the git filter, set once in the global git config.
3. Each person's keys sit in a keys folder, made with `ledger key`.
4. `ledger encrypt` turns it on and off; `ledger access` gives, takes and changes keys.
5. Ledger decrypts what it reads of its own record out of git, and its checks refuse plain lines.
6. A record a machine can't open is locked, and opens by itself once a key arrives.
7. Format 5.
8. The practice and the docs follow.

## What the prototype showed

A prototype on 15 Dec, with git 2.56.1, settled what the design rests on:
- **The commit in the request finds the key during a checkout.** Git names the commit it is writing (`treeish`) in each smudge request, for a clone, a worktree, a switch, `reset --hard` and a restore from a commit. The access files on disk and the index aren't written yet at that point, and HEAD still names the old branch during a switch. Git sends no commit for a cherry-pick or rebase pick; reading every branch tip covered that.
- **Unchanged lines keep their ciphertext after a key change** when the clean side reuses the stored version's lines. `touch` on every file, `git add --renormalize` and a rebase across a key change all left nothing changed.
- **The stored version must be read fresh.** A long-running `git cat-file` caches the index, which goes stale between the steps of a rebase and broke it.
- **One filter process per git command is required.** It added 0.1 to 0.2 seconds for 400 files; a process per file was 45 to 60 times slower.
- **Binding the file's name into the encryption breaks renames:** a renamed file's lines no longer decrypt.
- **`required = true` is needed,** or git stores plain content when the filter fails.
- **A key that arrives after a clone opens nothing by itself:** git sees no change, so the files stay ciphertext until checked out again.

## 1. Lines and keys

- Every line of every file under `.ledger/` is stored on its own as `L1:<key id>:<base64url>`, blank lines included (D100). A final line with no newline, and any `\r`, come back byte for byte.
- The cipher is AES-SIV (RFC 5297) with 64-byte keys, from tink-go's `daead/subtle`, which is deterministic: the same line under the same key always gives the same ciphertext.
- No associated data is bound in. A line's ciphertext depends on its text and the key alone, so moving or renaming a file keeps it. Equal lines anywhere in one project look equal; that is the price of renames.
- A line already in stored form passes through unchanged.
- A project's keys form a **ring**: every project key it has had, newest last, each with a short id and when it was made. The ring only grows.
- **An access file**, `.ledger/access/<name>`, holds a `recipient:` line with one public key, then the ring encrypted with age to that key, armored (D101). One file per key.
- Keys are age's hybrid post-quantum keys (`age1pq1…`), since a public repository's ciphertext can be kept for years. A public key runs to about 2,000 characters. age v1.4.0 refuses to mix these with classic keys in one file, which one key per file avoids.

## 2. The filter

- `ledger filter` speaks git's long-running process protocol, clean and smudge, one process per git command. It is hidden from help and never takes `--json`, since stdout is git's.
- The global git config gets `filter.ledger.process = ledger filter`, `filter.ledger.required = true` and `diff.ledger.textconv = cat`. Git hands textconv the decrypted file, so diffs read plain; `cachetextconv` is never set, since it would store plain text in git.
- `.ledger/.gitattributes` holds `* filter=ledger diff=ledger -text`, `.gitattributes -filter -diff` and `access/** -filter -diff`. `-text` keeps git's line-ending conversion away, so a machine converting line endings never sees ciphertext it can't recognise and seals it twice.
- **Finding the ring.** The filter keeps every ring this machine has opened in a cache in the repository's shared git folder, `$(git rev-parse --git-common-dir)/ledger/keys`, which every worktree shares. When a line names a key the cache lacks, it opens access files from, in turn: the commit in the request, HEAD, then every branch tip, local and remote. What it opens joins the cache.
- **Which keys seal** (D108). Keys found anywhere open lines, which is harmless. Only keys on the default branch, local or remote, or made on this machine by `ledger encrypt` or `ledger access`, seal new lines: the cache marks which those are. Anyone who can push a branch can lock a ring to a public key in the repository, so a key found only on another branch never seals. A key made on this machine seals only while an access file in the index locks it, so a key from an `encrypt on` undone or failed never seals. With no remote default set (`origin/HEAD`), only local branches count as the default branch.
- **Smudge** decrypts each line a key opens and passes the rest through, so a clone without a key still succeeds (D104). Smudge never fails: a problem finding keys, such as a bad `LEDGER_KEY` or a corrupt cache, leaves lines sealed and says so once on stderr, with the fix and how to check them out again once fixed: remove the files still holding sealed lines, then `git checkout -- .ledger`. Git skips a file whose stat matches the index, so a plain checkout leaves them sealed. Section 6 makes this automatic. Clean fails, since it is what stores.
- **Clean**, for each line:
  - a line in stored form stays as it is;
  - a plain line found in the stored version of the path keeps that line's ciphertext, taken in order, so nothing churns (D102);
  - a stored-form line under a key the machine holds stays only if the stored version holds that same line; otherwise it was typed or pasted in, and is sealed as text;
  - any other plain line is encrypted with the newest key that seals (D108), so a branch that started before a key change writes under the new one once the default branch has been fetched (D102);
  - with no usable key, a plain line fails the clean, saying the record is locked, and the commit fails (D104).
- **The stored version** is, in turn: the blob this process last smudged for the path, the index read fresh (stages 2 and 3 during a merge), then HEAD.

## 3. Keys

- **The keys folder** is `$XDG_CONFIG_HOME/ledger/keys`, by default `~/.config/ledger/keys`: one file per key, readable by its owner alone. Ledger tries each (D101).
- **`LEDGER_KEY`**, if set, holds one more key, for a cloud session (D104). Only `cmd/ledger` reads the environment.
- **`ledger key new <name>`** makes a key in the folder, prints its public half to give out, and says a password manager is a good place to keep the key itself (D101).
- **`ledger key list`** prints each key's name and public half.
- **The global git config** is written by `ledger key new`, and by any command in an encrypted project that finds the filter missing, with a line saying so (D100, D101).

## 4. On and off, and access

- `.ledger.toml` gains `encrypt`, true or false (D100).
- **`ledger encrypt on`** refuses on a machine with no key. Otherwise it makes the ring, writes an access file for each key in the folder chosen with `--key`, by default the only one, writes `.ledger/.gitattributes`, sets `encrypt = true` and stores `.ledger/` again encrypted (D101, D103).
- **`ledger encrypt off`** refuses while any file under `.ledger/` holds a stored-form line on disk, so ciphertext is never committed as plain. Otherwise it removes `.ledger/.gitattributes`, cuts each access file to its `recipient:` line, sets `encrypt = false` and stores `.ledger/` again plain (D103).
- **Turning it back on** makes a new ring, locked for every recipient kept (D103).
- **`ledger access add <name> <public key>`** locks the ring for that key (D101).
- **`ledger access remove <name>`** deletes that file, adds a new key to the ring, and locks the ring again for every file left (D102). Nothing is re-encrypted.
- **`ledger access rotate`** adds a new key without removing anyone (D102).
- **`ledger access list`** names each file and its public key.
- Each refuses on a machine where the record is locked, and leaves its changes for Claude to commit, as `ledger add` does.

## 5. Ledger reading its own record

- Every read of `.ledger/` out of git objects goes through `Repo.blobs` in `internal/git`. In an encrypted project it decrypts with the machine's rings, in process, so the checks, lineage, frozen files and renumber work on plain text.
- **Checks** refuse a staged or committed file under `.ledger/`, other than `.gitattributes` and `access/`, holding a plain line, in an encrypted project (D104). It joins what blocks a commit (D106).
- **The guard** refuses an edit to a locked log, as it does to one that loads.

## 6. Locked, and opened

- **Locked:** in an encrypted project, a record file holding a line no key on the machine opens. The session-start summary says the record is locked and that access comes from someone who can read it, naming the keys folder. Writers refuse; readers say so and go on (D104).
- **Opened:** once a key opens such lines, any command, and the session start, checks those files out again, so the record is plain with nothing to run (D100).

## 7. Format 5

A migration to format 5 brings nothing else, so an older Ledger refuses an encrypted project's settings with the newer-format notice rather than an unknown key.

## 8. The practice and the docs

- `ledger agent` gains a line: in an encrypted project the record is plain on disk and is kept as usual; when the summary says it is locked, Claude says so and records nothing until access is given.
- A feature doc, `docs/encryption.md`, written as "Writing the docs" says, and entries for the new commands, the setting and the glossary's new words: project key, ring, access file, keys folder, locked.

## Tests

- **Units:** a line round-trips byte for byte; equal lines under one key give equal ciphertext; a wrong key opens nothing; rings merge; an access file round-trips.
- **Integration, with real git and an isolated global config:**
  - a clone and a worktree check out plain, with parallel checkout on and off;
  - a rebase where both sides added lines, and a conflict that reaches the disk plain;
  - a key change, then `touch`, `--renormalize`, a rebase and a cherry-pick, changing nothing;
  - a one-line edit stores only that line;
  - a machine with no key clones, reads ciphertext and can't commit a plain line;
  - a key arriving opens the record by itself;
  - off refuses while locked, and off then on keeps the people;
  - Ledger's checks read an encrypted record's history.
- **Speed:** checking out 400 files of 40 lines takes under a second.

## Known limits

- A machine that hasn't fetched a key change writes under the old key, and those lines stay readable to anyone removed until they change. A key change made on a branch seals only on the machine that made it until it reaches the default branch.
- The same edit on two branches either side of a key change conflicts, where plain text would merge.
- Key changes on two branches at once conflict on the access files. Taking both rings and changing the key again settles it.
- An access change checks its ring against the record at HEAD and in the index, so it can't see a key change on a branch not yet merged. A ring made stale that way, by a later merge, is mended by someone who holds the newer key changing the key again.
- A copy of a file's own stored line, pasted whole into that file, reads as the text it seals: it can't be told from a line checked out before its key arrived. A stored line from anywhere else, or one with something before it on the line, reads as typed.
- A diff writes plain text briefly to the system's temporary folder, as git's textconv does.
- A machine without Ledger can still commit plain text to `.ledger/` (D104).

## Not in this build

- A history rewrite after a leaked key (Q10).
- People tied to git identities, and new ids (Q12).
- Turning it on for Ledger's own record, which follows the release (D105).
