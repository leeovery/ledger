# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.14.0] - 2026-12-28

Claude now checks the whole record against what was said every 100 decisions, to catch missed, misstated or outdated entries.

💥 Breaking
- The record moves to format 10, so after upgrading run `ledger migrate` and commit, including on each branch before it merges.

✨ Added
- A closing read of the whole record comes due every 100 decisions — the summary says so, and Claude runs it in the background without asking and records that it ran.

🔧 Changed
- After a closing read, Claude fixes some findings itself and brings others to you, depending on whose words would change.
- Closing reads also look for contradicting or overtaken entries, say whether your messages confirm each finding, and put work under way first.
- A session-start summary too long to show in full still keeps its line about pages past their limit.

## [0.13.2] - 2026-12-28

🔧 Changed

- Claude records something measured, tested or checked as a finding when a decision rests on it or is likely to — the decision names the finding it relies on.

🐛 Fixed

- Open questions settled by what you lock in no longer stay open — Claude's offer names the ones each point would answer, and your yes answers them.

## [0.13.1] - 2026-12-27

🐛 Fixed

- When an edit to a locked record is refused, the error now explains how to set the edit aside so git works again, where the file can safely be checked out again.
- Suggested commands for checking files out again now quote file names where needed, so they're safe to paste into a shell.

## [0.13.0] - 2026-12-27

What you agreed is now checked before Claude locks it in, and each spec is checked against your decisions before you sign it off.

✨ Added

- Claude goes back over the talk before offering to lock in or writing a spec, using a fresh agent for longer talks, and lists what you agreed and any decisions it would replace, apart from its own suggestions.
- Each spec is checked against your decisions and code before sign-off, and you get one short list of what it would replace or remove and the calls Claude made.
- Built work is checked against your decisions again before it reaches the default branch, so disagreements are settled before it lands.
- When Claude shows you an agreed design, it takes it from the session files rather than memory and keeps any changes it would make separate.

🔧 Changed

- The closing read also checks your own messages where your machine has the conversations, catching points the session files miss or misreport and agreements you were never offered to lock in.

## [0.12.0] - 2026-12-22

Claude now talks new ideas through with you and asks before locking them in as decisions.

✨ Added
- Open Claude Code conversations are told when an upgrade changes Ledger's guidance — the next `ledger` command, commit or push prompts Claude to reread it.
- New `ledger agent entries` and `ledger agent merge` topics — Claude reads how to record entries or mend a refused merge only when it needs to.

🔧 Changed
- While you're shaping something new, agreeing to an idea no longer counts as a decision until you say it's decided or accept Claude's one-time offer to lock it in.
- Hedged agreement such as "I think so" is kept in the session notes as a lean, and the closing check doesn't report it as a missed decision.

🐛 Fixed
- Tidying your docs records a proposal from Claude that you accepted unchanged as Claude's decision marked agreed, not as your own.

## [0.11.0] - 2026-12-20

Session-start hook now fits within Claude Code's output cap, so Claude sees what goes where in full at every session start.

✨ Added
- "What goes where" opens the practice — the talk goes in today's session file, and decisions are recorded as the talk converges.

🔧 Changed
- The session-start hook prints the summary and only the practice's opening, then sends Claude to run `ledger agent` for the rest — `ledger agent` still prints the summary and the whole practice.
- The session-start hook output is capped at 8,000 bytes — a long summary lists fewer questions and ids, says how many it left out, and past that is cut at a line.
- The practice no longer tells Claude to record whenever something settles — decisions lock in as the talk converges, and ideas set aside for later become open questions.

## [0.10.0] - 2026-12-19

Format 9 lets entries name code by the commits it was built or read at, and moves the record there with a one-off migration.

💥 Breaking
- The record moves to format 9, and the migration rewrites committed log lines once — run `ledger migrate`, have Claude fill in `.ledger/migrate-9.toml`, run it again and commit; until then every commit is refused and the record stays at format 8.
- Branches made before format 7 can't come across format 9 — start them again from the default branch.
- Code paths in `evidence` are now named in `commits` instead; the migration moves them for you.
- A merge of more than one branch at once, as `git merge a b` makes, is refused — merge one branch at a time.
- A commit that moves the format back, such as from 9 to 8, is refused — put `format = 9` back.
- Two branches that each ran the format 9 migration can't merge — undo the merge and start the branch again from the default branch.

✨ Added
- `ledger agent tidy` — Claude sorts a project's existing docs in one pass, and nothing moves until you agree the proposal.
- A `commits` field on decisions, findings, experiments, progress entries and notes — `ledger add` stores each as a full hash and refuses one the repository doesn't hold, and `ledger show` prints the first 12 characters.
- A moved entry records that a file, folder or commit an entry cites has moved — `ledger show` prints where each is now with "moved from" beside it, and `--json` adds a `moved` map.
- `ledger check` reports commits the repository doesn't hold, and a sign-off or scrapping whose commit holds none of its specs — it never blocks a commit.
- `ledger check` offers the moved entry to add where git saw an evidence file renamed.
- `ledger list research` lists research reports by id, path and title, and `ledger show R4` shows the entries and specs drawing on one.
- `ledger check` and `ledger migrate` report a format 9 worksheet left over once the record is at format 9.
- When a merge or rebase across the migration keeps a line twice, the check says which to keep and how to mend it.

🔧 Changed
- A doc registered in `pages` has no size limit unless `page_limits` sets one — Ledger's own pages keep theirs.
- A refused change to a frozen file says how to change it on purpose, and a built spec's refusal says it never changes.
- The practice and setup guide now cover catching the record up, evidence by path and code by commits, and offer a tidy after setup.

🐛 Fixed
- Claude can no longer keep or withdraw a person's question, finding or experiment — it keeps or withdraws only an entry of its own that no one agreed.

## [0.9.0] - 2026-12-17

Run the same check on GitHub that runs on your machine, on every pull request.

✨ Added
- `ledger github on` and `ledger github off` — set up or remove a GitHub check that runs `ledger check` on each pull request and each push to the default branch, with the key kept only as a repository secret on an encrypted record.
- `ledger service add` and `ledger service remove` — give a service, such as a check on GitHub, its own key to an encrypted record, and take it away again.
- `ledger check --commit REV --since BASE` — judges every commit a pull request or push brings, as the pre-push check does on your machine.
- `ledger access list` marks services, and a new project key now locks the ring for each service too.
- `ledger encrypt on` tells you to run `ledger github on` again when the GitHub check was set up while the record was plain.

🔧 Changed
- Record format is now 8 — run `ledger migrate` to add the empty services list to `.ledger/people.toml`.
- `ledger migrate` rewrites the GitHub workflow to install this Ledger, so the check reads the new format.
- `ledger check` on a record locked on this machine now still judges what stays plain, such as the people file, access files, file names and merge access, instead of skipping everything.
- `ledger check` no longer reports git hooks as off when run on GitHub Actions.
- A person, a contact and a service can never share a name.
- `ledger access remove`, `ledger leave` and merge rotation refuse to leave the people without an access file of their own — a service's access file never counts.
- Ledger now also undoes its work when stopped by SIGTERM or SIGHUP, not only Ctrl-C.

## [0.8.0] - 2026-12-17

Several people can now work on one design record as equals, each in their own Claude sessions.

💥 Breaking
- The owner is gone: `ledger init --owner` becomes `--name`, and `owner` and `people` no longer belong in `.ledger.toml` — run `ledger migrate` to move to format 7.
- Every command that reads or writes a record at an older format now refuses until migrated, and the git hooks refuse every commit — run `ledger migrate`, which also stages what it changes.
- Session files move to `.ledger/sessions/<year>/<month>/<day>-<person id>.md`, one per person per day, and `said` now names just a heading — `ledger migrate` moves existing files.
- Specs are named in a new `specs` field instead of by path in `evidence`, and access files are named by person id instead of key name — `ledger migrate` converts the owner's, and any other access file must be taken out by hand first.
- `ledger access add NAME KEY` now accepts only a person who has joined, and `ledger list --for` and `show --json` name people by id, with `waiting.owner` becoming `waiting.person` in `overview --json`.
- Branches made before format 7 must run `ledger migrate` before merging, and pushes or merges bringing in their old lines are refused with an undo.

✨ Added
- `ledger join --name NAME` joins a person to a project, onboarding at their first session and asking for access to an encrypted record.
- People are listed with ids and names in `.ledger/people.toml`, merged by union, so a rename changes one line everywhere.
- `ledger contact add NAME` adds contacts outside Ledger, asked with `ask` and recorded with `from`, and `ledger list --ask` lists what waits on them.
- `ledger leave NAME` marks someone as having left, keeping their name on their entries as "(left)", taking their access and making a new project key.
- `ledger access add NAME` grants a person's request for access, and `ledger access list` shows requests.
- `ledger access rotate` settles a merge where both sides changed access, and checks refuse such a merge until it has run.
- `ledger agent people` and `ledger agent encryption` hold rarely needed guidance, read only when a session needs it.
- The session summary names who is at the keyboard, lists what waits on them, their latest session file and others' since, and who is waiting for access.
- Checks refuse stray files under sessions, shared research report numbers, duplicate people ids and misnamed access files.

🔧 Changed
- Claude's calls wait on the person whose session made them, and any person may agree, replace or withdraw anyone's decision, with Claude saying whose it was first.
- `ledger show` prints people by current name and paths from the repository root, and `--json` gains `paths`.
- `ledger migrate` stages what it writes, and a locked record at an older format waits for someone with access to migrate it.

🐛 Fixed
- A merge no longer lets someone who left, or whose access was removed, keep the newest project key unnoticed.

## [0.7.0] - 2026-12-16

Design branches now merge or rebase like any other branch, with no renumbering step.

💥 Breaking
- `ledger renumber` is removed, and the record moves to format 6 — run `ledger migrate` and commit `.ledger/.gitattributes` and `.ledger.toml`; an older Ledger will ask you to upgrade rather than read the record.
- A branch made before the format 6 migration conflicts once in the log and session files when it merges the default branch — keep both sides' lines, or rebase the branch instead.

✨ Added
- New decisions, questions, findings and experiments get random ids such as `D7k2mx` — branches almost never take the same id, and numbered ids from before stay valid.
- `.ledger/.gitattributes` makes git merge the log and session files by union — branches merge or rebase with no conflict in them; `ledger init` writes it and `ledger migrate` adds it to existing records.
- Two entries with one id are refused, naming the line to rename — the refusal explains how to mend it, and the guard lets the edit through while the clash stands.
- A repeated session-file section is refused with steps to delete the later copy — this covers repeats left by union merges or replayed commits.
- `ledger key list --json` and `ledger access list --json` — print names and public keys (and `locks_ring` for access files) as JSON.

🔧 Changed
- `ledger add` refuses an entry whose line the log already holds, saying how to tell it apart — an identical repeated line reads as one entry.
- Merge commits, merging pulls and local squashes pass the checks when they keep each side's lines.
- `ledger encrypt on` and `off` add and remove only their own lines in `.ledger/.gitattributes` — the union lines and any lines of your own are kept, where `on` used to refuse an existing file.
- `ledger migrate` prints a `next:` line naming the files to stage and commit.
- The practice Claude reads at session start describes random ids, merging by union and mending a clash.

🗑️ Removed
- The "can't find the default branch" and "rebase replayed an earlier renumbering" refusals are gone along with `ledger renumber`.

## [0.6.1] - 2026-12-16

🔧 Changed
- The check's refusal for a page citing a finished experiment now says what to cite instead — the finding of what it measured, or the decision it led to — and a dropped experiment says it leads to nothing a page cites.
- The guidance Ledger gives the agent now says to record a finished experiment's result as a finding, and a decision where its rule gives one, so pages cite those rather than the experiment.

## [0.6.0] - 2026-12-16

Keep the design record encrypted in git while everyone with a key still reads and writes it as plain text.

💥 Breaking
- Ledger's git hooks are now entries in the repository's git config instead of hook files — run `ledger init` again in each clone to write them; it refuses on a git older than 2.54.
- The record is now format 5 — run `ledger migrate` before any command that writes will work.

✨ Added
- `ledger encrypt on` and `ledger encrypt off` — keep the record encrypted line by line in git and plain on disk, and turn it back to plain, each staged for you to commit.
- `ledger key new` and `ledger key list` — make and list your keys, which open every encrypted record you're given access to; `LEDGER_KEY` supplies a key in cloud sessions.
- `ledger access add`, `remove`, `rotate` and `list` — give a teammate's key access, take it away, or change the project key without re-encrypting.
- A locked record (no key here opens it) is named with its first sealed line and how to get access — readers show what they can, writers refuse, and Claude records nothing.
- Pre-commit and pre-push refuse a plain line in an encrypted record, and the push check names the commit and how to rewrite it.
- Commands check out again, plain, files a checkout left sealed once a key here opens them.
- `ledger init` in an already set-up repository now adds missing Claude Code hooks and the `CLAUDE.md` section, skipping with a fix any file it can't read.
- `ledger check` and the session summary report missing Claude Code hooks or `CLAUDE.md` section.
- `ledger check` reports a research report a page cites that doesn't exist.
- Guides for encryption, the new commands and four troubleshooting pages.

🔧 Changed
- The session-start summary lists every live spec instead of the first ten.
- A page citing a finished experiment is refused.
- A `pages` entry in `.ledger.toml` that matches no file is now reported, never refused.
- The git hooks print the older-format notice once a run, telling you to migrate without asking you to run the command again.
- A git hook's own run leaves out the "can't confirm" reports.
- Claude commits each change to the record as it's made, and keeps the record on the default branch while work is built on another.
- `ledger init` setup guide is shorter, and the practice now says git hooks are config entries.

🗑️ Removed
- Git LFS handling in the pre-push hook, `ledger hook pre-push --lfs`, and `core.hooksPath` support — Ledger no longer writes, reads or advises about hook files.
- The troubleshooting pages on hooks Ledger can't confirm and Git LFS after Ledger.

## [0.5.0] - 2026-12-15

Withdraw entries take back what was recorded too soon, with nothing left in its place.

💥 Breaking
- The record moves to format 4 — run `ledger migrate` and commit, since a Ledger from before it refuses a format 4 record and asks you to upgrade.

✨ Added
- Withdraw entry — takes a decision, question, finding or experiment out of force or open as if never recorded, restores what it replaced, and reopens a question it answered.
- Withdrawal rules — your decisions, or ones you agreed, are withdrawn only by you; Claude's calls by anyone; others' decisions by anyone but Claude.
- `ledger show` gives a withdrawal, who made it and why, in text and JSON.
- `ledger refs` and `ledger affected` report an entry as withdrawn, and entries relying on one are flagged as affected.
- `ledger check` flags pages citing a withdrawn entry — rewrite the point without it.

🔧 Changed
- Recording waits for your agreement — leanings and open doubts go in the session file instead of the log, and "perhaps" or "I think" no longer turn into questions.
- Withdrawn entries are left out of `ledger area`, `ledger list`, `ledger overview` and the summary, and appear in `ledger search` only with `--all`.
- `ledger add` refuses a replace, update, keep, answer or status move on a withdrawn entry, and an answer naming a withdrawn decision, saying "is withdrawn".
- The closing read can recommend withdrawing an entry that misstates or overstates what was said.

## [0.4.1] - 2026-12-14

🔧 Changed

- Git hooks written by an older Ledger are rewritten in the current form on your next commit or push, with a one-line notice — no need to run `ledger init`; a failed rewrite never stops the commit, and hooks in a `core.hooksPath` folder are left untouched.

## [0.4.0] - 2026-12-14

✨ Added
- `ledger show` and `ledger search` find an entry by its old id from an import, such as `B22`.
- Git hooks pass with a one-line warning where Ledger has been uninstalled, instead of failing every commit and push.
- Ledger reports when git ignores a file of the record or the `.ledger/` folder, in `check`, the git hooks and `migrate`, and `init` refuses to write until the rule is mended.
- Setup writes `product.md` for a product already under way, naming its areas and pointing to the docs you already keep, and the practice brings an area's past into the record when work first touches it.
- `ledger init` adds its section to `.claude/CLAUDE.md` where that is the project's only one.

🔧 Changed
- Entries by someone since taken out of `people` stay valid, and only new entries by or for them are refused.
- `ledger init` rewrites hooks an older Ledger wrote, and `check` and the summary report them once, in one line.
- The summary and overview list at most ten of Claude's unagreed calls and ten affected entries, with the count and the command that lists them all.
- A `core.hooksPath` naming git's own hooks folder counts as unset, so Ledger writes its hooks there.

🐛 Fixed
- `ledger show` prints the evidence, sources and related ids on an experiment's progress.
- A commit that `main` holds before its first push no longer has its entries by someone since taken out of `people` refused by `check --commit` or the first push.

## [0.3.0] - 2026-12-13

Settle an affected entry that still holds with a new keep entry, instead of replacing it.

✨ Added
- Keep entries — record that an affected entry still holds and name what it rests on now, and `ledger affected` and the summary stop naming it.
- `ledger show` lists each keep on an entry, and `--json` output includes a `keeps` field.
- "pow" is read as short for piece of work in Claude's practice.

🔧 Changed
- `ledger migrate` now prints what each new format brings and tells Claude to rerun `ledger agent` and reread the practice, and `--json` adds a `brings` field to each migration applied.
- Commands that read a record at an older format now print a notice on stderr to run `ledger migrate`, and the refusal on writes says to migrate now and rerun the command.
- Claude now runs `ledger migrate` as soon as any command names it, then rereads the practice and reruns that command.
- The record format is now 3, and `ledger migrate` moves a format 2 record up by changing only the `format` line.

🐛 Fixed
- `ledger renumber` now refuses a record at an older format up front, before it looks at git.

## [0.2.1] - 2026-12-13

✨ Added
- Optional roadmap page (`.ledger/roadmap.md`) for what you might build, with decided work queued under Next and open possibilities under Later — Ledger checks its citations before each commit like any other page.
- `now.md` now opens with the project's phase, such as shaping, design or build, ahead of its thread lines.

🔧 Changed
- Claude's record-keeping guidance now covers the roadmap and the phase line, and keeps ideas that aren't yet threads out of `now.md`.

## [0.2.0] - 2026-12-13

Specs: Claude writes a spec for larger work, you sign it off, and it is built from that document.

💥 Breaking
- `page_limit` in `.ledger.toml` is refused from format 2 — run `ledger migrate`, which moves it into `page_limits` as the limit of `product.md`.
- `.ledger/plan.md` is now `.ledger/now.md`, and the record moves to format 2 — run `ledger migrate` before anything else can write; it renames the page and names any page or `CLAUDE.md` line still mentioning `plan.md`.

✨ Added
- Specs in `.ledger/specs/` — Claude writes one only when decisions alone aren't enough, you sign it off with a decision naming it in `evidence`, and Ledger refuses a commit while a live spec cites a replaced decision.
- Built specs move into `.ledger/specs/built/` and are frozen — a committed change to one is refused, and a sign-off still finds its spec there.
- `ledger agent spec` prints how Claude audits, writes, signs off, builds and scrapes a spec.
- The session-start summary lists live specs (first ten) with their sign-off and the open questions they cite, and names any pages past their limit.
- `ledger show` and `ledger area` name the specs citing each entry (`cited by specs:`), and their `--json` output gains `specs` and `parts`.
- Open questions that are parts of a larger question are listed under it in `ledger area` and under `parts:` in `ledger show`.
- Notes can now be added to decisions — such as where one was built — and `ledger show` and `ledger search` include them.
- Each Markdown file in `.ledger/product/` and `.ledger/specs/` is now a page checked against the record, so a large area can have a page of its own.
- `page_limits` in `.ledger.toml` sets a limit per page, with defaults of 40 lines for `now.md`, 300 for other pages, and none for live specs.
- `ledger migrate` can now rename and remove files, and checks that the migrated settings still read.

🔧 Changed
- Pages past their limit are reported to Claude to tidy, never raised with you, and the report now reads `past its limit of N`.
- `ledger check` reports a missing `evidence` path only for entries in force — a replaced entry's evidence is history.
- The practice Claude reads at session start now covers migrating, when to write a spec, what each page is for, and page sizes.
- The `ledger setup` guide is rewritten as eleven steps that speak to the person you're working with.
- `ledger init` creates `now.md` instead of `plan.md`, and the default page limit of 800 is gone.

## [0.1.0] - 2026-12-12

Initial release.
