# Encrypting the record in a public repository

A survey of ways to keep `.ledger/` unreadable to the public while the code beside it stays public, written on 15 Dec 2026. Two research agents surveyed the existing tools and git's own mechanisms. They tested the promising ones in scratch repositories with git 2.56.1, Go 1.27 and age v1.4.0. Claude re-ran the two results the rest turns on: git-crypt in a linked worktree, and a conflict under line-level encryption.

Each claim says how it's known: tested, read in docs or source, or seen in an issue. Versions and dates are as of 15 Dec 2026.

## What Ledger needs

- **One repository.** Lee ruled out a private repository for each project's record on 15 Dec: "I'm doubling my Git surface. It just creates a load of noise."
- **Plain files on disk** on Lee's machines, since Claude reads and edits them with its own file tools.
- **Linked worktrees,** since every build agent and Claude Code's worktree isolation run `git worktree add`.
- **Rebasing as now:** a branch where both sides added entries keeps main's lines first, then the branch's.
- **Ledger's git hooks** still check the record before each commit and push.
- **Several Macs,** and a cloud session given the key.
- **Better still:** file names and commit messages hidden too, and no single key whose loss loses the record.

## What no approach does

Ledger's own record has been public, in plain history, since 12 Dec. Every approach protects only what is committed after it starts. Hiding older history means rewriting it, and copies already exist.

## The tools

| Tool | How it works | Fit for Ledger |
|---|---|---|
| git-crypt | whole-file filter | breaks worktrees and merges |
| transcrypt | whole-file filter, merge driver | weak cipher, password in config |
| git-agecrypt | whole-file filter with age | no merge driver |
| git-secret | hide and reveal by hand | leaks names; stale |
| BlackBox | GPG, edit by hand | abandoned |
| git-remote-gcrypt | encrypts a whole remote | code can't stay public |
| SOPS | an editor for structured files | not a filter |

### git-crypt

- **Worktrees:** `git worktree add` fails, since the key is looked up in the new worktree's own git folder (tested). The issue has been open since 2017 ([#105](https://github.com/AGWA/git-crypt/issues/105)), with two fixes unmerged. Naming the key file by its full path in the filter config fixes it (tested).
- **Merges:** a rebase where both sides appended leaves a binary conflict, with one side's lines on disk and no markers (tested). A merge driver that decrypts the three versions and runs `git merge-file` gives ordinary markers, and the file is encrypted again on `git add` (tested). A merge-driver pull request has been open since 2019 ([#180](https://github.com/AGWA/git-crypt/pull/180)).
- **Storage:** `record.jsonl` is 80 KB after three days, and its 37 versions add up to 2.5 MB. Ciphertext neither deltas nor compresses, so git would store all of it, and the store grows with the square of the record's age (measured, then inferred).
- **What it hides:** content only. File names, commit messages, sizes and when each file changes stay readable (docs).
- **Status:** 0.8.0, in Sep 2025, was its first release since 2022. An open issue asks whether it is still maintained ([#326](https://github.com/AGWA/git-crypt/issues/326)).

### transcrypt

- A bash script over openssl: a deterministic whole-file filter, with a merge driver that decrypts the three versions, merges them and encrypts the result (source).
- Worktrees work since 2.3.2, in May 2026 (changelog).
- The default cipher, aes-256-cbc, is unauthenticated, and the password sits in plain text in `.git/config` (source).
- Its pre-commit hook refuses plain text in a file that should be encrypted (changelog).

### git-agecrypt and other age filters

- git-agecrypt, in Rust, filters whole files with age and keeps a cache so unchanged files keep their ciphertext (source). It has no merge driver.
- Several small age and SOPS filters appeared in 2024 to 2026. One wraps a single repository key for each person and adds a three-way merge driver (docs). None has wide use.

### git-secret, BlackBox, git-remote-gcrypt and SOPS

- **git-secret** commits `file.secret` beside an ignored plain file, encrypted by hand. Its mapping file leaks each name and an unsalted hash of each plain file (source). The last release was in Jun 2022.
- **BlackBox** says in its README: "THIS PROJECT IS ABANDONED. DO NOT USE."
- **git-remote-gcrypt** pushes a whole repository as encrypted packs, hiding names and messages too (docs). Everything goes through it, so the code can't stay public in the same repository.
- **SOPS** encrypts values in YAML or JSON and treats JSONL and markdown as one opaque value (docs). Each run picks fresh nonces, so a filter would see every file change ([#1137](https://github.com/getsops/sops/issues/1137)).

## age

- **A Go library:** filippo.io/age is the reference implementation, v1.4.0 from 1 Dec 2026, so Ledger could build it in (docs).
- **Not deterministic, by design:** each file gets a fresh random key and nonce ([spec](https://c2sp.org/age)). Used directly as a filter, every `git status` would show changes (tested). Tools work round it with a cache, by reusing the committed ciphertext, or by encrypting content with a project key and using age only to wrap that key.
- **Recipients:** post-quantum hybrid, X25519, a passphrase, SSH ed25519 and RSA keys, and plugins (docs). v1.4.0 refuses to mix post-quantum and classic recipients, SSH keys included (tested).
- **No ssh-agent:** age can't decrypt through an agent, since the agent protocol only signs ([#7](https://github.com/FiloSottile/age/issues/7)).
- **Plugins** cover the Mac's Secure Enclave, YubiKeys and password managers, and the Go library can call them (docs).

## Git's own mechanisms

- **One filter process:** with `filter.<name>.process`, one `ledger filter` serves a whole git command. 400 files checked out in 0.62 s, against 8.9 s with a process for each file (tested).
- **A key shared by every worktree:** inside a filter, `git rev-parse --git-common-dir` finds the main checkout's git folder. `git worktree add` then worked with no setup (tested).
- **A clone without the filter commits plain text:** a filter missing from a clone's config is a no-op (docs), and a test commit stored a new line in plain text (tested). Setting `required` doesn't help, since it lives in the same missing config.
- **Refs outside `refs/heads`:** `git ls-remote` lists them, a default clone doesn't fetch them, and `git push --all` skips them (tested against a local bare repository). GitHub was not tested.
- **Claude Code's cloud sessions** push only branches through their GitHub proxy ([docs](https://code.claude.com/docs/en/cloud-environments)).
- **No help:**
  - `transfer.hideRefs`, since GitHub's servers can't be configured, and a hidden ref isn't a secret one.
  - Notes and replace refs, since they are plain like any ref.
  - Partial clone and sparse checkout, since they control what is fetched or checked out, not what can be read.
  - git-annex, since it stores each version whole.
  - Submodules and nested repositories, since each is a second repository.

## Three designs that work

### Lines encrypted inside the tree

`ledger filter` encrypts each line on its own, deterministically: the same line in the same file always gives the same ciphertext. Each line is padded to a multiple of 32 bytes.

- **The log merges with no key:** with `merge=union` on `record.jsonl`, a rebase where both sides appended gave main's lines, then the branch's, with no conflict (tested three times).
- **Pages merge as now:** unchanged lines keep their ciphertext, so git's ordinary three-way merge works on the stored form (tested).
- **A conflict arrives plain:** git runs the filter on a conflicted file as it writes it, and the filter passes the marker lines through. The page on disk had plain text inside ordinary markers (tested twice).
- **Storage stays small:** the stored form is 1.7 times the plain size, and an appended entry is one new line to git (tested).
- **Leaks:**
  - file names and commit messages;
  - each file's line count, and each line's length to within 32 bytes;
  - which lines repeat within a file, mostly blank ones;
  - which lines changed in each commit.
- **The hole:** a clone without Ledger's filter config commits plain text. Ledger's hooks can refuse a plain line under `.ledger/`, and its session-start hook can set the filter up. Neither reaches a clone where Ledger isn't installed.

### Fields encrypted in the log

The same, except each line of `record.jsonl` keeps its ids, types, dates and links plain and seals the text (tested).

- **Gain:** a clone without the key can still check the record's structure.
- **Leaks:** the whole graph of decisions, with their areas, dates and who made them.
- **Covers only the log:** the markdown still needs line encryption.

### The record off the code branches, published sealed

The record lives in the shared git folder, at `.git/ledger/`, which each worktree reaches through a `.ledger` link. Ledger commits it to a ref of its own, `refs/ledger/record`, with git's plumbing (tested).

- **Publishing:** Ledger pushes the record's history as an encrypted git bundle, in a branch of its own such as `ledger-sealed`. Each machine fetches it, decrypts it and merges (tested locally; incremental bundles chain).
- **Merging between machines:** `git merge-tree` merges two machines' records with no checkout, the log by union (tested).
- **Leaks:** only the sealed size, and when each push happened.
- **Nothing plain enters the code tree,** so a careless commit can't leak the record.
- **Costs:**
  - Ledger owns a sync: seal, push, fetch, merge, and a retry when two machines push at once.
  - The record no longer moves with branches and pull requests.
  - Claude Code may guard writes inside `.git/`, untested.

## Keys

- One key for each project encrypts the content. That key, wrapped with age for each holder, is committed beside the record.
- A holder could be each Mac, or one personal key kept in a password manager and copied onto each Mac once. With one personal key, every project opens on a Mac that has it.
- A second wrap, for a recovery key kept offline, means losing a Mac loses nothing.
- A cloud session takes its key from an environment variable, which the model and anyone using that environment can read (docs).

## Sources

- git-crypt: [README](https://github.com/AGWA/git-crypt), [#105](https://github.com/AGWA/git-crypt/issues/105), [#180](https://github.com/AGWA/git-crypt/pull/180), [#326](https://github.com/AGWA/git-crypt/issues/326)
- transcrypt: [repository](https://github.com/elasticdog/transcrypt)
- git-agecrypt: [repository](https://github.com/vlaci/git-agecrypt)
- git-secret: [repository](https://github.com/sobolevn/git-secret)
- BlackBox: [repository](https://github.com/StackExchange/blackbox)
- git-remote-gcrypt: [README](https://github.com/spwhitton/git-remote-gcrypt)
- SOPS: [repository](https://github.com/getsops/sops), [#1137](https://github.com/getsops/sops/issues/1137)
- age: [spec](https://c2sp.org/age), [library](https://pkg.go.dev/filippo.io/age), [#7](https://github.com/FiloSottile/age/issues/7)
- git: [gitattributes](https://git-scm.com/docs/gitattributes), [git-config](https://git-scm.com/docs/git-config)
- Claude Code: [cloud environments](https://code.claude.com/docs/en/cloud-environments)
