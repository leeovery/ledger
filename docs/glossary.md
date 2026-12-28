# Glossary

Ledger's words, one meaning each. Every doc uses them only in the sense given here.

**Access file:** the file in `.ledger/access/` that lets one person or service read an encrypted record, named by their id, such as `.ledger/access/p57dyh`. It holds their public key, then the ring, encrypted so only their key opens it. A person has one access file at most, and a request beside it asks for nothing. `ledger encrypt off` cuts each access file to its public key alone. `ledger access` adds, removes and lists them, but only `ledger service` adds and removes a service's.

**Affected:** an entry in force or open that rests, through `relies_on`, on something since replaced or withdrawn. `ledger affected` lists them, and the summary names them. A keep entry settles one that still holds.

**Agreed:** a decision Claude made that a person has agreed. That person is named in `agreed` on the decision, or in a later agree entry. Any person may agree one, never Claude. An agreed decision is no longer a Claude's call.

**Answered:** a question closed by an answer entry. The answer names the decisions that settle the question, or drops it, saying why. A question is answered once.

**Area:** a free label on each entry that makes an id, such as `billing`. `ledger area billing` shows what's in force and open there. A retag entry moves entries to another area.

**Built spec:** a spec whose work is built, moved into `.ledger/specs/built/` with `git mv`. A built spec is frozen, so Ledger no longer checks what it cites. Later decisions replace the decisions it draws on without touching the built spec.

**Check on GitHub:** the workflow `ledger github on` writes, `.github/workflows/ledger.yml`, which runs `ledger check` on each pull request and each push to the default branch, judging every commit each brings. On an encrypted record it runs as the service GitHub checks, whose key is kept only as the repository's `LEDGER_KEY` secret. `ledger github off` takes it away.

**Clash:** two different entries with one id, most often one from each side of a merge or rebase. `ledger check` and the git hooks refuse it, naming the line to rename, and you mend it by hand. [Two entries with one id after a merge or rebase](troubleshooting/duplicate-ids.md) has the steps.

**Claude's call:** a decision Claude made that no person has agreed. It waits on the person whose session made it, named in `with`. A page that cites it writes "(Claude's call)" right after its id. A Claude's call can't replace or update another decision.

**Claude Code hooks:** the two hooks `ledger init` adds to `.claude/settings.json`. One, the session-start hook, prints the summary and the opening of the practice, then sends Claude to `ledger agent`. The other, the guard, refuses any edit Claude makes to the log through its edit tools.

**Closing read:** a fresh agent's read of the record against the session files, and against your own messages if the machine has the conversations. `ledger agent close` prints the brief for it. One comes due after every 100 decisions, and Claude sends it without asking you. The agent writes nothing itself: Claude records what it finds, or offers it to you.

**Commits:** the field that names code, config included, by the commits it was built or read at, never by a path. A decision, finding, experiment, progress entry or note may hold it. `ledger add` stores each commit as its full hash. A sign-off gives in `commits` the commit the spec was agreed at, and a moved entry keeps each commit accurate after a history rewrite.

**Config entry:** a hook set in the repository's git config, never a line of the log. `ledger init` writes one for each git hook, such as `hook.ledger-pre-commit`, each with an event and a command. Git runs them in every worktree, beside any other hooks. A clone doesn't copy them, so `ledger init` writes them again there.

**Contact:** someone outside Ledger whose answer or word the record carries, such as counsel or a supplier. A contact has an id starting with c, such as c5ax4c, and a name, listed in `.ledger/people.toml`. A question names a contact to ask in `ask`, and an entry recording their word names them in `from`. `ledger contact add` adds one.

**Decision:** an entry for a choice, with who made it and why. Decision ids start with D, such as D7k2mx.

**Default branch:** the branch work lands on, such as `main`. Ledger reads it as this clone last fetched it: origin's HEAD (or the only remote's), else `main`, else `master`.

**Design branch:** a branch you shape part of the design on, apart from the default branch. It merges or rebases as the rest of your project does, because git merges the log and the session files by union.

**Entry:** one line of the log. Entries of the four kinds make an id. The other entries change one, such as an answer to a question.

**Experiment:** an entry for a test designed before it runs. It needs a prediction and a rule for what to decide before it runs. It moves forward only: from planned to running to done, or straight from planned to done, or to dropped. Once done, what it measured is recorded as a finding. Experiment ids start with E.

**Finding:** an entry for a fact the design rests on, not a choice. It says how the fact is known: read, documented, measured, or seen in a spike. Finding ids start with F.

**Frozen file:** a file you keep for its history, such as notes from before Ledger, named in `frozen` in `.ledger.toml`. Every file in `.ledger/specs/built/` is frozen too. Once a frozen file is committed, `ledger check` and the hooks refuse any change to it, or its deletion. A tidy moves replaced docs into a frozen history folder.

**Format:** the version of the layout the record is written in, set by `format` in `.ledger.toml`. If a newer Ledger moves the format on, `ledger migrate` brings the record up to it.

**Guidance:** all that `ledger agent` teaches Claude of keeping the record: the practice, its opening and the topics. An upgrade can change it, and Ledger then tells a Claude Code conversation still open to read it again.

**Id:** the name `ledger add` gives a decision, question, finding or experiment, such as D7k2mx. It is the kind's prefix, a digit from 2 to 9, then four characters picked at random. Each character is a digit from 2 to 9, or a lower-case letter other than i, l and o, so none is mistaken for another. Ledger never changes an id, and you rename one by hand only to mend a clash. A record from before format 6 keeps its numbered ids, such as D4, and they stay valid.

**In force:** a decision or finding that no later entry has replaced or withdrawn. A decision that's been updated is still in force.

**Keep entry:** an entry saying an entry in force or open still holds, naming in `relies_on` what it rests on now. Ledger reads the latest keep's `relies_on` in place of the entry's own, and nothing else about the entry changes.

**Key:** your own key, the one `ledger key new` makes in your keys folder. You give out its public key, and someone who can read a record gives that public key access. It is not a project key, which seals the record itself.

**Keys folder:** where your own keys live, one file a key, readable by you only. It is `~/.config/ledger/keys`, or `$XDG_CONFIG_HOME/ledger/keys` if that is set. `ledger key new` makes a key there. One key opens every encrypted record you're given access to.

**Kind:** one of the four sorts of entry that make an id. Each has a prefix:

| Kind | Prefix | Example |
|---|---|---|
| Decision | D | D7k2mx |
| Question | Q | Q3vb8n |
| Finding | F | F5tw7p |
| Experiment | E | E8mj3d |

**Lean:** a view that isn't settled, yours or Claude's, such as "I quite like that". A lean stays in the session file and calls for more talk. Claude may also put its own lean on an open question in a note.

**Left:** marked as having left the project, by `ledger leave`. Their line in `.ledger/people.toml` keeps its id and name, and gains `left`, the day they left. Ledger prints them as Dana (left), and no new entry names them. They hold no access file and no request, so they read nothing recorded after, except lines on a branch cut before they left, until it merges. The summary lists what still waits on them.

**Live spec:** a spec in `.ledger/specs/` whose work isn't built yet. It is a page, so a commit is refused while it cites a replaced decision. The summary lists each one.

**Lock in:** to make decisions of what a thread of talk settled, while something new is being shaped. Claude goes back over the session files first, then asks once, listing what you agreed. Your yes locks it in. Saying it's decided does too. A locked record is something else.

**Locked:** an encrypted record holding a line no key on this machine opens. The summary says so, says how access comes to you, and names your keys folder, then leaves out what the record holds. Commands that write refuse, and commands that read show what they can. Claude records nothing while the record is locked.

**Moved entry:** an entry saying a file that entries cite as evidence has moved, or that a history rewrite replaced a commit they name. It gives the old path or commit and the new one, or the research report the file became. It makes no id, and no one agrees it. Ledger reads the evidence and commits recorded before it through the move.

**`now.md`:** the page of what's in flight, `.ledger/now.md`. The first line under its heading is the project's phase, such as shaping, design or build. Each line after it is a thread under way, build or talk, saying where it stands and what's next. A line goes once its thread is done, so `now.md` holds no history. Format 1 called it `plan.md`.

**Old id:** the id an entry had before an import brought it into the record, such as B22, kept as `was` in the entry's `origin`. `ledger show B22` and `ledger search B22` find the entry by its old id, unless B22 is an id the record has now.

**Open:** a question not yet answered, or an experiment planned or running, and not withdrawn.

**Out of force:** replaced or withdrawn. See Replaced and Withdrawn.

**Page:** a Markdown file that cites the record. Every project has these pages:

- `.ledger/product.md`, `now.md` and `glossary.md`;
- `.ledger/roadmap.md`, if there is one;
- each Markdown file in `.ledger/product/` and `.ledger/specs/`, but not `.ledger/specs/built/`;
- any file that `pages` in `.ledger.toml` names.

Ledger checks every id a page cites before each commit.

**Page limit:** the lines a page may run to before Ledger reports it. `now.md` has 40, and the other pages Ledger keeps, such as `product.md`, have 300. A live spec has none, and neither has a doc that `pages` registers. `page_limits` in `.ledger.toml` sets a page's own limit. A page past its limit is Claude's to shorten, and never refuses a commit.

**Part:** a question that belongs to a larger one, naming it in `part_of`. `ledger show` lists a question's parts, and `ledger area` indents each part under its question.

**Person:** someone who uses Ledger: they join, and talk with Claude in sessions of their own. A person has an id starting with p, such as p545sb, and a name as a label, listed in `.ledger/people.toml`. Ledger prints the current name, so renaming someone changes one line. A person's line stays there for good, even once they've left. People are equals: there is no owner.

**Person at the keyboard:** the person this machine belongs to, by the id `ledger.person` gives in git's config. Claude talks to them by name, and the summary lists what waits on them. A question that names no one is for them, and they sign off a spec. If the id names no one in the project, Claude onboards them with `ledger join` first.

**Pow:** short for piece of work. Either means the same, and Claude reads both.

**Project key:** a key that seals the lines of one encrypted record. Each project has its own. `ledger encrypt on` makes the first, in a new ring, even when turning encryption on again after `off`. `ledger access remove` and `ledger access rotate` each add a new one to the ring.

**Question:** an entry for something not yet settled, with who answers it: a person, or Claude, named in `for`. A question that names no one is for the person at the keyboard. It may name a contact to ask, in `ask`. Question ids start with Q.

**Read entry:** an entry saying a closing read of the whole record ran, with the day it read from in `since`. It makes no id, and no one agrees it. Ledger counts the decisions recorded after the last one, to say when the next closing read is due.

**Refusal:** Ledger stopping a command, a commit or a push, or blocking an edit Claude tries. Where there's a fix, the next line starts `fix:`.

**Removed:** taken out of the project, for a service, by `ledger service remove`. The service keeps its line in `.ledger/people.toml`, which gains `removed`, the day it was taken out. It holds no access file, so its key opens nothing recorded after. `ledger service add` with its name brings it back, with the same id.

**Replaced:** out of force, because a later entry of the same kind names it in `replaces`, with a reason. The replaced entry stays in the log, and `ledger show` says what replaced it.

**Report:** a message that stops nothing. `ledger check`, the git hooks, `ledger init` and `ledger migrate` print it after `report:`, and the summary gives the same words without the prefix.

**Request:** a file in `.ledger/access/` asking for access to an encrypted record, named by the person's id and `.request`, such as `.ledger/access/p57dyh.request`. `ledger join` writes it, holding only the public key of your key. It gives no access, and nothing encrypts the ring for it. `ledger access add NAME` grants it, renaming it to your access file. A request beside your access file asks for nothing, so Ledger passes over it.

**Research report:** a Markdown file in `.ledger/research/`, numbered by its name: `01-survey.md` is R1. An entry draws on it by naming R1 in `sources`, or when a move takes its evidence to the report. `ledger list research` lists the reports, and `ledger show R1` shows what draws on one.

**Ring:** every project key an encrypted record has had, newest last. New lines seal with the newest, and each older key still opens the lines sealed with it. The ring only grows, and each access file holds a copy while encryption is on.

**`roadmap.md`:** the page of what you might build, `.ledger/roadmap.md`, which a project has only once it needs one. Next lists decided pieces of work in the order they're to be built. Later lists what's possible: open questions, and decisions not yet scheduled. Each line cites a decision or question, and leaves for `now.md` once work on it starts, or goes once it's dropped from Later. Nothing is on both pages.

**Scrapping:** a decision that replaces a sign-off when the work is dropped. It gives in `commits` the last commit that held the live spec, so the spec can be brought back.

**Sealed line:** a line of an encrypted record as git stores it. It starts `L1:` and the id of its project key, and the encrypted text follows. On a machine with the key, Ledger's filter opens it, so the file on disk reads plain.

**Service:** something that isn't a person, such as a check on GitHub, given access to an encrypted record with a key of its own. A service has an id starting with s, such as s52nvw, and a name. Both are listed under `services` in `.ledger/people.toml`. It holds an access file named by that id, but never joins, and no entry names it. `ledger service add` adds one, and `ledger service remove` takes away the access file and marks the line removed.

**Session-start hook:** the Claude Code hook that `ledger init` adds to `.claude/settings.json`. It runs `ledger hook session-start` when you start a new session, after a `/clear` and after a compaction. That prints the summary and the opening of the practice, and sends Claude to `ledger agent` for the rest. A resumed session gets nothing.

**Session file:** one file for each person's day of talk, `.ledger/sessions/<year>/<month>/<day>-<person id>.md`, such as `.ledger/sessions/2026/12/16-p545sb.md`. Claude writes it as you talk, and once it's committed, only adds to its end. An entry names in `said` the heading of the section where it settled.

**Setup guide:** what `ledger setup` prints, for Claude to follow: the steps Claude takes with whoever sets the project up for Ledger. Printing it changes nothing.

**Setup prompt:** the few lines in the README's quick start that you paste into Claude Code. They have Claude install Ledger if it's missing, then run `ledger setup` and follow the setup guide.

**Sign-off:** a decision titled `Sign off specs/<name>.md`, naming the spec in `specs`, with the commit the spec was agreed at in `commits`. The person at the keyboard signs off: the sign-off is their decision whenever they say go ahead, read or not. A spec with a sign-off in force is signed off.

**Spec:** a Markdown file in `.ledger/specs/` that a piece of work is built from, citing the decisions it draws on. Claude writes one only when the decisions alone aren't enough to build from. Ledger stops at the signed-off spec.

**The guard:** the Claude Code hook that runs `ledger hook guard` before each of Claude's edit tools. It refuses any edit of the log, so only `ledger add` writes it. It lets an edit through while the log is being mended by hand, such as during a merge, or while a clash stands.

**The hooks:** the three git hooks `ledger init` writes: pre-commit, pre-merge-commit and pre-push. Each is a config entry, such as `hook.ledger-pre-commit`. Each runs `ledger hook`, which refuses a commit, a merge or a push that would break the record.

**The log:** `.ledger/record.jsonl`, which holds every entry in the order made, one a line. Only `ledger add` adds to it, at its end. Only `ledger migrate` changes a line already there, besides a clash mended by hand.

**The practice:** the second part of what `ledger agent` prints, after the summary: how Claude keeps the record. [`ledger agent`: what Claude reads at each session start](commands/agent.md) lists what it covers and the topics it sends Claude to. `ledger agent spec` prints the practice for specs.

**The record:** the log, the session files and the research reports in `.ledger/`, and the pages that cite them. A page can live outside `.ledger/`, such as `CLAUDE.md`.

**The summary:** the first part of what `ledger agent` prints, before the practice. It names the person at the keyboard, and says what to read first, how much is in force and running, and what waits on them. It then lists the live specs, and any page past its limit, and says if a closing read is due.

**Tidy:** one pass in which Claude places every file that holds what a project knows, by the job each file does today. You ask for it, and nothing moves until you agree the proposal. Claude follows `ledger agent tidy`. [Tidying: every doc in its place, in one pass](tidying.md) shows one.

**Topic:** guidance Claude reads only once a session needs it. The practice says when to read each one. There are five, each printed by a command of its own:

- `ledger agent entries`;
- `ledger agent merge`;
- `ledger agent people`;
- `ledger agent encryption`;
- `ledger agent tidy`.

**Type:** what an entry is, named in its `type` field. There are fourteen. Decision, question, finding and experiment make an id of their kind; note, answer, assign, agree, progress, retag, keep and withdraw change an entry already made. A moved entry follows a file or a commit to where it is now, and a read entry says a closing read ran.

**Union:** the rule git merges the log, the session files and `.ledger/people.toml` by, set in `.ledger/.gitattributes`. Git keeps the lines both sides added, so the files don't conflict when you merge or rebase on your machine.

**Updated:** a decision that a later decision names in `updates`, adding to it. Both stay in force.

**Withdrawn:** an entry taken back by a withdraw entry, because it was recorded too soon or said what wasn't said. It leaves force as if it had never been recorded, and nothing takes its place. What it replaced is in force again, and a question it answered opens again. The withdrawn entry stays in the log, and `ledger show` gives the withdrawal.

**Worksheet:** `.ledger/migrate-9.toml`, which the first run of the move to format 9 writes. It asks what the migration needs judgement for, and Claude fills it in. Git ignores it, and the second run deletes it. [Formats: the record keeps up with Ledger](formats.md) shows one.
