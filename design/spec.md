# Ledger: the build spec

What Claude builds, from the record. Each section cites the decisions behind it; the reasons stay in the record. Written for Claude and its agents, not for Lee (D27). Placeholders such as `D<n>` stand for any id.

## Scope

- One Go command-line tool, `ledger`, installed through Homebrew as `leeovery/tools/ledger` and released with mint (D1, D3, D31).
- It keeps a project's design record and stops before planning (D5). A light touch: it records, reports and refuses a broken record, and does nothing else (D4, D12).
- No plugins, no skills, no per-machine state, no knowledge of any other tool (D15, D31).
- Everything it writes and prints is read by Claude (D27).

## In a project

```
.ledger.toml                 settings (D25)
.ledger/record.jsonl         the log: every entry, in order (D10, D26)
.ledger/sessions/<date>.md   one file a day of talk
.ledger/research/NN-*.md     research reports, R<n> by the number
.ledger/product.md           the current picture (D12)
.ledger/plan.md
.ledger/glossary.md
```

A project adds any other files it likes under `.ledger/`. Paths in `.ledger.toml` are relative to the repository's root, and `check --staged` or `--commit` reads `.ledger.toml` from what it checks; paths inside the record (`said`, `evidence`, `cites`) are relative to `.ledger/`.

## Settings: `.ledger.toml`

```toml
format = 1                       # the record's format; migrate moves it on
owner  = "Lee"                   # whose agreement Claude's calls wait on
people = ["Dalia"]               # others who decide or answer; Claude is always one
pages  = ["CLAUDE.md", "docs/*.md"] # checked beyond .ledger/product.md, plan.md, glossary.md
frozen = [".ledger/history/"]    # files that never change once committed
page_limit = 800                 # lines; a page past it is reported, never refused
```

Only `format` and `owner` are required (D17, D25). Where git names no default branch (no remote HEAD, no `main`, no `master`, as in a fork without `origin`, a single-branch clone or a CI checkout), Ledger says so only where it matters: `renumber` refuses, and `check` adds it to a duplicate-id refusal, each naming what Ledger looked for and the commands that name it, fetching the branch first where the clone lacks it (`git fetch <remote> <branch>:refs/remotes/<remote>/<branch>`, then `git remote set-head <remote> <branch>`); it never advises renaming a branch. Elsewhere it says nothing, and a pushed tip is checked without being held to the remote's, except that the pre-push hook still holds a push to the remote's `main`, else `master`, where git's stdin shows the remote holds it, since that branch is provably there. A `pages` entry is a path or a pattern (`*` within one folder); a page that is a symlink, as `CLAUDE.md` to `AGENTS.md`, is read through its target in the repository, following a chain of links as git stores them, and a file reached through two entries is checked once. Ledger follows a link only to a file the subject itself lists; any other link (its target not yet added, inside a submodule, through a linked folder, outside the repository, a folder, nowhere) is reported, saying which, and isn't checked, so a link never refuses a commit, matched against the files of what's checked; it may name files under `.ledger/`, such as `.ledger/spec.md`, but not `.ledger.toml` or the log. An entry matching no file is refused by `check`, since it would turn the check off without a word. The default branch comes from git: the remote is `origin`, else the only remote; the branch is that remote's `HEAD`; else, in a bare repository, the branch the repository's own `HEAD` names, where that branch holds a commit; else, with nothing committed in the repository, the branch `HEAD` names; else `main`, else `master`, on the remote or locally; else there is none, and Ledger says so where it matters rather than name a branch that isn't there. The one branch a single-branch clone holds is never taken for the default. Its refs are the remote one and the local one of that name; the checks and `renumber` read them as their sections say. A repository is set up when `.ledger.toml` exists at its root (D31).

## Entries

One JSON object a line, in the order made (D10). Kinds are a table in the code: prefix, name, the entry types that make and change them (D22). The four kinds (D7, D11):

| Prefix | Kind | Made by | Changed by |
|---|---|---|---|
| D | decision | `decision` | `agree`, `retag`; replaced or updated by a later decision |
| Q | question | `question` | `note`, `answer`, `assign`, `retag` |
| F | finding | `finding` | `retag`; replaced by a later finding |
| E | experiment | `experiment` | `progress`, `retag` |

R ids are research reports: `R<n>` exists when `.ledger/research/` holds a file named with the number, two digits or more, then a hyphen: `01-survey.md` is R1.

Every entry has `type`, `date` (the day it was added, `YYYY-MM-DD`) and `by`, which is the owner, Claude or one of `people`. Every entry but a retag has `said`. An entry that makes an id has `id` and `area`. Fields beyond those listed for its type are refused.

| Type | Required | Optional |
|---|---|---|
| decision | title, text | why, rules_out, alternatives, grounds, replaces, updates, reason, relies_on, sources, evidence, agreed, related, cites, product_wide, origin |
| question | text | for, related, relies_on, part_of, cites, origin |
| note | id, text | |
| answer | id; one of decision, decisions, dropped | origin |
| assign | ids, for | |
| agree | ids | |
| finding | text, known | how, command, result, relies_on, replaces, reason, evidence, sources, related, cites, product_wide, origin |
| experiment | title, question, method, status | prediction, rule, results, evidence, sources, why, related, relies_on |
| progress | id | status, results, why, evidence, sources, related |
| retag | ids, area, why | |

The rules replay checks, entry by entry:

- **Ids** are the prefix and a number, assigned by `add` as the highest for that kind plus one, never reused, and linear: a sub-question names its parent in `part_of` (D11, D21). Replay refuses a malformed or reused id; a gap is allowed. No entry names itself, and no list names an id twice.
- **Replacing:** `replaces` names entries of the same kind still in force, and needs `reason`, one of `new-fact`, `another-decision`, `changed-mind`, `was-wrong` (D8). An entry replaced is out of force. `updates` names decisions in force, which stay in force.
- **Claude's calls:** a decision by Claude without the owner in `agreed` is Claude's call. It can't replace or update a decision; it names what it rests on in `relies_on`. Only the owner agrees, by `agreed` on the decision or a later `agree` entry naming any number of decisions already recorded, so a section of the picture can be agreed at once.
- **Questions:** `for` defaults to the owner. A question for the owner is answered by the owner, or by decisions each the owner's or agreed. An answer closes a question once.
- **Experiments** move forward only: planned, running, then done, or planned straight to done where it ran within one sitting; or dropped from planned or running. A move to running or done needs `prediction` and `rule` on the experiment, done needs `results`, dropped needs `why`. A progress without `status` is a note, which needs `why` and gives no results (D8).
- **References** in `relies_on`, `related`, `part_of`, `sources` and `answer` name ids that exist, judged on the whole replayed log. An `agree` names decisions already recorded, not the owner's own.
- **said** names `sessions/<YYYY-MM-DD>.md#<slug>`, a heading in that file, or a heading path in a frozen file, `<path>#<slug>/<slug>`, with `~<n>` for the nth match. A slug is the heading lower-cased, stripped of all but letters, marks, digits, underscores, hyphens and spaces (in any script, unnormalised), spaces turned to hyphens. Headings in fenced code don't count. `cites` takes the same form, for further places.
- **Area** is a free label; a retag moves ids of one kind or several.
- **origin** is free-form provenance from an import, kept and shown, never read.

## Writing

`ledger add` reads one JSON object on stdin, gives it its id and today's date, puts `type`, `id`, `date`, `by`, `said` and `area` first, then the rest in this order: ids, for, title, text, question, method, status, prediction, rule, results, known, how, command, result, why, rules_out, alternatives, grounds, replaces, updates, reason, relies_on, part_of, decision, decisions, dropped, sources, evidence, agreed, related, cites, product_wide, origin; replays the log with it, checks its `said` and references, and appends one line (D26). It holds a lock, a file in the git common directory, from reading the log to the append, so sessions in one checkout never take the same id. A worktree's branch has its own log, so its new ids can clash with the default branch's; `renumber` resolves that after a rebase (D24). It is the only writer; the guard hook refuses Edit and Write on `record.jsonl` (D8, D26).

## Checks

`ledger check` checks the working tree; `--staged` what the next commit holds; `--commit <rev>` a commit's tree. It refuses, with exit 1 (D12):

- an index with unmerged entries, reported alone;
- a log line that isn't JSON, or an entry that fails replay;
- two entries with one id, pointing to `ledger renumber` (D24);
- text the record or a session file held, changed or removed: the log and each session file must open with what HEAD holds (the log, or with what `renumber` makes of it), and with what each of the default branch's refs holds, the remote one and the local one unless it is what's checked out, where that ref is part of the commit's history, or with the merge base where it isn't; during a merge, with what the branch being merged holds too, so a diverged merge is refused with the advice to rebase (D24); a file put back to the default branch's text isn't held to a HEAD that broke it;
- a frozen file changed once committed;
- a heading used twice in one session file;
- nothing about the files a log line names: `add`, the log's only writer, refuses a `said` or `cites` that names no heading, an `evidence` path that doesn't exist (relative to `.ledger/`, as every path in the record is), and an R id with no report, when the line is written; `check` reports any of them it finds on any line, never refusing, so a file deleted or a rebase never blocks a commit or a push (D12);
- in the pages (the three defaults and `pages`): an id that doesn't exist, a decision or finding out of force, a question answered; a Claude's call in force without " (Claude's call)" right after its id, or after a code span holding the id alone, or that marker after an id that isn't one (the marker quoted in prose is fine); an id range, two ids of one kind joined by "to", "through", a dash or an ellipsis, or an id joined with no space to a bare number by a dash or an ellipsis. Ids in a fenced code block, or in a code span holding more than the id, aren't read as citations: so a word that looks like an id but isn't, such as a quarter or a product name, goes in a code span with what goes with it, such as a quarter's year beside it, as the refusal says.

A commit or an index holding no `.ledger.toml` has nothing to check, and passes, so pushing a branch from before Ledger was set up works; but where HEAD, the default branch at its merge base, or for a push the remote's tip, holds one, removing it is refused, so a force push back to before Ledger was set up can't drop the record. The pre-push hook also holds a pushed tip of the default branch to what the remote held of it, so rewriting pushed history and forcing the push is refused.

It reports, without failing: a page longer than `page_limit`; git hooks not turned on.

Ledger's git hooks live in git's own hooks folder inside the repository's git directory (`.git/hooks/` where `core.hooksPath` is unset), never in the working tree, so no checkout, reset or branch from before Ledger can take them away; Ledger never sets `core.hooksPath`. Each is one line, calling `ledger` by the full path init found it at on `PATH` (so a Git client started from the Dock, without Homebrew on its `PATH`, still runs it; init rewrites Ledger's own hooks when that path changes), `ledger hook pre-commit`, `ledger hook pre-merge-commit` or `ledger hook pre-push "$@"`, so the checks live in the binary and an upgrade reaches every project: the first two run `check --staged`, and pre-push reads git's stdin (skipping a tag of a tree or a blob) and runs `check --commit` on each pushed tip, holding a pushed tip of the default branch to what the remote held. Ledger confirms only what it can read whole: the hooks count as on where each of the three in git's hooks folder is executable and is Ledger's own one-line hook. Where the repository uses Git LFS (its root `.gitattributes` names `filter=lfs`, or git's hooks folder holds LFS's own stock hooks) and git-lfs is installed, init puts Ledger's LFS variant in place of LFS's stock pre-push or Ledger's plain one, a variant that runs `git lfs pre-push` with the same arguments and stdin once its own check passes; it counts as Ledger's. Where the repository uses LFS but git-lfs isn't installed, init writes the plain hook and says so; a plain hook in a repository using LFS is reported, since a push then sends no LFS objects. A project whose hooks are its own (`core.hooksPath` set, as husky, lefthook or a committed hooks folder do, or another hook of that name already in `.git/hooks/`) is told, once, that Ledger can't confirm them, and what each must run before anything else: `ledger hook pre-commit`, `ledger hook pre-merge-commit`, and `ledger hook pre-push "$@"` given git's stdin, saved first where another command reads it too, such as Git LFS, and with `use_stdin: true` in lefthook; where a tool makes the hooks git runs, as husky makes `.husky/_/`, the change goes in its source, such as `.husky/pre-commit`, whether or not the generated folder is there yet. The advice is chosen hook by hook, from each hook's own file, and names each file the line goes in that isn't there yet, to create, executable. In a shell hook, each line ends `|| exit 1`, so its failure stops the hook even without `set -e`; a hook manager's command, such as lefthook's, fails the hook by itself and needs none; a hook file Ledger names that isn't there yet must be made executable. A line for a file in the working tree, such as `.husky/pre-commit` or `lefthook.yml`, calls `ledger` by name, since the file is committed and each machine's ledger lives where it lives; a line for a hook in git's own folder calls it by its full path, as Ledger's own do. An empty `core.hooksPath` means git runs no hooks, and is said so. Every hook writes its reasons to stderr, which git shows for a push as for a commit. Ledger keeps saying it can't confirm them, at every session start and in every `check` (though not from `ledger hook`, run by the very hook in question, where it would only be noise), since such hooks live in the working tree or in one clone and can lapse without a word: a reset to before they existed, a fresh clone, a folder regenerated. Ledger never judges another tool's hooks, since it can't tell from the text whether its line runs, or runs with git's stdin; it reads them only to word its advice (husky's source file, lefthook's `lefthook.yml` with `{1} {2}` and `use_stdin: true`). Ledger's own three hooks in a folder outside the working tree, such as a global `core.hooksPath`, count as on; in a folder inside it they lapse on a reset, so they can't be confirmed. One owner says whether they're on and what to do, and `init`, `check` and the summary use its words.

## Commands

Every read command prints compact plain text, and JSON with `--json` (D28). Exit codes: 0 done, 1 failed or refused, 2 usage (anything judged without reading the record, such as an unknown kind or status word), 130 interrupted.

| Command | Does |
|---|---|
| `setup` | the guide Claude follows to set the project up for the owner (below) |
| `init [--owner NAME]` | sets the project up (below) |
| `migrate` | moves the record to the current format; every other command refuses to write until it has |
| `add` | appends one entry |
| `overview` | each area with what's in force, open and running; what waits on the owner |
| `area NAME` | an area's decisions and findings in force, open questions and experiments |
| `show ID` | an entry with its history: replaced or updated by, agreed, notes, answer, progress, relied on by |
| `list [KIND] [--area A] [--open] [--for WHO] [--status S] [--unagreed]` | entries filtered |
| `affected` | what's in force or open but relies on something since replaced |
| `search WORDS` | entries in force or open whose text holds every word, any case; `--all` takes in the rest |
| `refs [FILE]` | each id in a file, or stdin, with where it stands: in force, replaced by, answered by, dropped, its status, not found. Exits 0 whatever the ids' standing (D13); 2 for a FILE it can't read; 1 where the record can't be read |
| `check [--staged \| --commit REV]` | as above |
| `renumber` | once a rebase has finished, gives the branch's own entries the next free ids in the log, and prints each line of the pages and session files that mentions a moved id, to fix by hand (D24). Below |
| `agent` | the summary and the practice (below) |
| `agent close [--area A \| --since DATE]` | the brief for a fresh agent to read the record against the session files (D8) |
| `hook pre-commit`, `hook pre-merge-commit`, `hook pre-push [--lfs] REMOTE URL` | the git hooks: the first two check the index, pre-push each pushed tip, read from stdin, then with `--lfs` runs `git lfs pre-push`; silent where there's nothing to check |
| `hook session-start`, `hook guard` | what the Claude Code hooks run |

"In force or open", in `search` and in `list --open`, means a decision or finding in force, a question open, or an experiment planned or running.

Outside a set-up repository, every command but `setup`, `init` and `hook` says the project isn't set up, with `ledger setup` as the fix; on a branch from before Ledger was set up on another branch, it says that instead, naming that branch, with the advice to rebase onto or merge it (on the default branch itself, to merge that branch once it's ready), and `init` refuses there rather than start a second record.

## Renumbering

Design branches rebase onto the default branch, never merge (D24). Git runs no hooks while a rebase continues, so its steps may hold duplicate ids for a while. `renumber` rewrites only what it can read exactly, the log, and reports the rest, in keeping with a light touch (D4):

1. While rebasing, a conflict in the log is resolved by keeping the default branch's lines first, then the branch's. A session file both sides started is resolved the same way, leaving out the branch's copy of a heading the default branch's text already has, such as the day's title.
2. Once the rebase has finished, `ledger renumber` runs once, over the whole branch; mid-rebase it is refused, and `check` mid-rebase reports duplicate ids without refusing them. The default branch's text is the log at the newest of the merge bases HEAD has with the default branch's refs, the local one counting only when it isn't what's checked out; on the default branch itself after `git pull --rebase`, that's the remote one. A fetch between renumbering and committing leaves it as it was, since the merge base doesn't move.
3. The branch's own entries are the log's lines after the default branch's log, by position. In order, each takes the next free id of its kind; one already next keeps its id, so a second run changes nothing. Every mention of a moved id in the branch's own log lines, in id fields and prose, follows it: before the rebase the branch couldn't name the default branch's newer entries, so there it means the branch's own.
4. It never rewrites a page or a session file, where a mention can't be told apart. It prints the branch's own lines, found by a line diff against the default branch, that mention a moved id, in the pages and the session files, asking whether each means the branch's entry. Claude fixes the pages by hand where it does; a session file's line stays as it is, and the moves are noted at the end of today's session file. Until the renumbering is committed, running `renumber` again repeats the moves and the questions, and `check` reports them.
5. The result is a pure function of the default branch's log and HEAD's, which `check` also calls, to accept the commit that renumbers the log.
6. Refused, writing nothing: two of the branch's own entries with one id; a log that doesn't open with the default branch's; and two of the branch's own entries that make ids and are the same but for their ids, the sign that a later rebase replayed an earlier renumbering. "The same but for their ids" means one becomes the other under one mapping of the branch's own moved ids: the line's own id and its mentions of other branch entries; a mention of a default-branch id that differs makes them different entries. The advice for that: go back to before the rebase, squash the branch into one commit, and rebase again. A design branch is best rebased once, just before it lands.

## `setup`

`ledger setup` prints the guide Claude follows to set Ledger up for the owner, and changes nothing (D38). It runs in any folder, set up or not, at any format, and exits 0 unless it can't ask git or write. It speaks to Claude, as `agent` does.

It opens with what it sees from the folder it runs in:

- whether the folder is in a git repository's working tree, saying so where it is inside a git directory or a bare repository; and whether this is the main checkout or a linked worktree, naming the main checkout's path where it isn't;
- whether the repository is set up already, as in a teammate's fresh clone, where init only writes Ledger's git hooks and the record's empty folders, naming the record's owner, or saying `.ledger.toml` can't be read and must be mended first; where it's set up, setup gives none of the directions for setting a repository up, such as where init must run; and, on a branch from before Ledger was set up, that the default branch is set up and this branch isn't;
- the branch the checkout is on, and whether it's the default branch, or that git names none; in a linked worktree where the repository isn't set up, the main checkout's branch too, since init runs there;
- the owner init would take, from git's `user.name`, or that there is none and Claude must ask;
- where the record is at a format newer than this Ledger knows, that it is, before anything else is done;
- what `ledger init` would do here, found by init's own code without writing, so the two never disagree: each file it would write or leave, the owner it would take, where its git hooks would go or why none would, and the `ledger` first on the PATH; or, where init would refuse, its reason and fix, as init prints them. A missing owner isn't a refusal here, since the guide always gives `--owner`: the preview plans with the owner left to ask, so it still shows the files and any other refusal. Every failure init can name is a refusal with a fix, shown in place of the preview; setup exits 1 only where it can't ask git or write.

Then the steps, in order. Where the repository is set up already, as in a teammate's clone, only steps 4, 5, 6, 8 and 9 apply, step 8 is a line, and everything happens where the session is, a linked worktree included. Where it isn't set up and the session is in a linked worktree, steps 4 to 7 happen in the main checkout, at the path setup names, and steps 6 and 9 again here once this branch is up to date with the default branch. A bare repository with linked worktrees has no main checkout: there, steps 4 to 7 happen in the linked worktree on the default branch.

1. Tell the owner, in a line, that Claude is setting Ledger up, and that they needn't learn any of it.
2. Confirm with the owner whose agreement Claude's calls will wait on: the name init would take, or another. Ask in the conversation, or with a question tool where Claude has one. Skip this where the repository is set up already.
3. Where the project already keeps its design somewhere else, such as memories or a design document, raise it with the owner. Ledger starts empty and moves nothing in by itself; leave it as it is unless the owner says otherwise.
4. Run `ledger init --owner NAME` from the main checkout, or `ledger init` alone where the repository is set up already. Where the repository isn't set up and the checkout init runs in isn't on the default branch, or git names no default branch, ask the owner first: setting up there puts the record on that branch, reaching the default branch only when it merges. In a linked worktree's main checkout, also look at `git status` there, and ask before going on where the owner has work under way.
5. Read what init prints: each file it wrote or left, and whether git's hooks check the record. Where init refuses, or the hooks don't check the record, find the case below and put it right with the owner.
6. Check that `ledger check` passes, and that `ledger agent`'s opening lines say nothing of the git hooks being off or unconfirmed. Where the project's hooks are its own, Ledger can't confirm them and keeps saying so by design: check instead that each of the project's hooks runs its line first, that a failure of the line stops the hook, and that each hook file is executable, and say so in step 8.
7. Commit what init made, by the project's own conventions for commits: `.ledger.toml`, `.ledger/`, `.claude/settings.json` and `CLAUDE.md`, and any of the project's own hook files Claude changed. Git's hooks live in git's own folder and are never committed; each clone gets them from its own `ledger setup`. A repository set up already has nothing to commit.
8. Tell the owner it's done, in a line or two: what's set up, and anything left for them to do. Where the project's hooks are its own, say that Ledger can't confirm them and will keep saying so; where init advised protecting the default branch against force pushes on the remote, pass that on.
9. Run `ledger agent` and follow it, since the section init added to `CLAUDE.md` may not be read again this session. Then carry on with the conversation where it was. Ledger stays out of the talk itself.

What can go wrong, each with what Claude sees, in the words the code prints, and the fix:

- no git repository: ask the owner, then `git init`, then `ledger setup` again;
- inside a git directory or a bare repository: run setup from the repository's working tree;
- a linked worktree: as the steps say, in the main checkout setup names;
- `ledger` not on the PATH, or another program of that name first, as Homebrew core's unrelated `ledger` would be: install with `brew install leeovery/tools/ledger`, put it first on the PATH, then `ledger setup` again;
- a branch from before Ledger was set up, where git holds settings the working tree doesn't, setup naming the branch that holds them: bring the branch up to date with the default branch, then run setup again;
- `core.hooksPath` set, or another hook of one of Ledger's names already there, as husky or lefthook leave: init leaves each such hook as it is, writing none of Ledger's in its place, and prints the line each must run; with the owner's agreement, add the lines to the project's own hooks, then check again;
- a `.ledger/` that isn't Ledger's: init stops; ask the owner what to do with it, and move nothing alone;
- Git LFS: init runs LFS from Ledger's pre-push; where the project takes LFS up later, run `ledger init` again;
- git's hooks off, as `ledger agent` reports them: follow what it says; unconfirmed, where the hooks are the project's own: as step 6 says;
- a record at a newer format than this Ledger knows: `brew upgrade leeovery/tools/ledger`, then `ledger setup` again;
- any other refusal: do what its fix line says, with the owner's agreement, but run `ledger setup` again where it says to run `ledger init`.

## `init`

In a repository's main checkout, or, where the repository is bare with linked worktrees, in the linked worktree on the default branch (D31, D38). Every path init reads, writes or needs as a folder is checked before anything is written: a link leading nowhere or round to itself, a file where a folder should be or the reverse, a path it can't read, or a folder it can't write into, is refused with a fix naming the path at fault (`.claude`, not `.claude/settings.json`, where `.claude` is a file), in a set-up repository as in a new one; any other error is returned as it is:

1. If `.ledger/` exists: "already set up" where `.ledger.toml` exists, exit 0, writing any of Ledger's git hooks that are missing as step 3 does, as in a fresh clone, and making the record's folders git dropped as empty, and nothing else; otherwise a clash, exit 1, writing nothing.
2. Writes `.ledger.toml` with `format` and `owner` (from `--owner`, else the first word of git's `user.name`), `.ledger/record.jsonl` empty, `sessions/`, `research/`, and `product.md`, `plan.md`, `glossary.md` with a heading each.
3. Where it would write a git hook, it first finds `ledger` on the `PATH` and checks it is this Ledger, links resolved; where none is found, or another program is first, it refuses and writes nothing, since the hooks would have nothing right to call. Where `core.hooksPath` is unset, it writes the three git hooks into git's hooks folder where none of that name exists; it says which it skipped, and where any hook isn't Ledger's, prints what Checks says each must run. Where `core.hooksPath` is set, it writes none and prints the same.
4. Adds to `.claude/settings.json`, merging, never replacing: a SessionStart hook for `startup`, `clear` and `compact` running `ledger hook session-start`, and a PreToolUse hook for `Edit|Write|MultiEdit|NotebookEdit` running `ledger hook guard`.
5. Appends a short Ledger section to `CLAUDE.md`, creating it if missing: the record is kept with Ledger, `ledger agent` says how, and the session-start hook prints it.

## Claude's surface

- `hook session-start` prints what `agent` prints (D29, D38), and nothing where Ledger isn't set up, so a project without it starts quietly.
- Where Ledger isn't set up, `agent` says so and points to `ledger setup`, teaching nothing of setup itself (D38). Every command's not-set-up fix names `ledger setup`, and `git init, then ledger setup` outside a repository.
- `hook guard` reads the hook's JSON on stdin and exits 2, with a line saying to use `ledger add`, when the tool's file is the repository's `.ledger/record.jsonl`, unless the log is being mended: a rebase, merge, cherry-pick or revert under way, the log unmerged in the index, or the log not loading for a reason other than duplicate ids, which `renumber` mends; otherwise exits 0 silently.
- `agent`, like the session-start hook, prints the practice even when the record doesn't load, with the error where the summary would be and, during a rebase, a line pointing to the practice's Branches part.
- `agent` prints the summary, then the practice, together under about a page (D29). The summary: what to read first (`plan.md`, the latest session file); whether today's session file is started; whether the git hooks are off (as Checks says), and what to do; counts in force and running; what waits on the owner (open questions, Claude's calls not agreed, entries affected); the first ten open questions for the owner, id and text.
- The practice is a text in the binary, so an upgrade reaches every project (D38). It says:
  - talk freely and record when something settles, not every turn; in the same sitting add the entry, update `product.md` and `plan.md`, and write today's session file; flush before a compaction;
  - a session file a day, sections named for what they cover, no heading twice, added to only at its end once committed; a change of mind is new text;
  - `product.md` holds what's decided or plainly open, each point citing its ids; `plan.md`'s "where we are" is rewritten, never appended;
  - whose decision it is: the owner's if they made it or reshaped Claude's proposal; Claude's if Claude made it, agreed when the owner took it as it stood, Claude's own call otherwise; when unsure, Claude's; a page citing Claude's own call marks it;
  - a hedge ("perhaps", "maybe", "I wonder") leaves a point open: a question with a note; "I think" before a clear position is a position;
  - Claude decides alone only what follows from decisions in force or a finding, says so in the chat, and takes anything new about the product to the owner;
  - decisions made while planning or building go into the record the same day;
  - the entry formats, with one example each;
  - when Ledger lacks something a project needs, open an issue or a pull request on `leeovery/ledger`, without asking (D23).

## Formats over time

`format` in `.ledger.toml` names the record's format. Each migration is numbered, applies once, rewrites what it must in one step, and stops rather than half-apply (D8). The first release is format 1 and ships the mechanism with no migration:

- `migrate` runs every step in memory, replays the result, then writes the changed files under the log's lock, changing only the `format` line of `.ledger.toml`, last.
- Every writer checks the format under the log's lock. A newer format is named before any other setting is judged, so an older Ledger says to upgrade rather than failing on a setting it doesn't know. A record at a newer format is refused by every command but `setup`, `init`, `agent` and `hook`, reads and `check` included (`agent` and the session-start hook print the reason in place of the summary, the practice after it, and the guard still runs), with the fix to upgrade Ledger, since this Ledger can't tell whether it reads it right; the summary says so before the practice, and the guard treats the log as healthy. A record at an older format reads as it is, and writers refuse it with the fix `ledger migrate`.
- The session-start summary says when the record needs `ledger migrate`, or a newer Ledger.

The first migration that rewrites existing text must add, before it ships:

1. `check` accepting the commit that migrates: the log and session files opening with what the migrations make of HEAD's text, as it accepts what `renumber` makes;
2. `migrate` converting a design branch's own lines after a rebase onto a migrated default branch, found as `renumber` finds them;
3. `check` judging an older commit by the format it names;
4. steps that are idempotent, or a way to tell a half-applied migration, since a crash between renames can leave the files migrated and the format old.

## The code

- Go 1.27, module `github.com/leeovery/ledger`, cobra for the command tree, BurntSushi/toml for the settings, `encoding/json/v2`. Lee's Go skills in `.claude/skills/go-*` govern every line, and their five gates pass before anything is done.
- `cmd/ledger` wires and exits. One package per job under `internal/`, such as the record and its replay, the kinds table, the log store and its lock, settings, markdown headings and slugs, git, the checks, refs, the agent text, init and the commands.
- Git runs through one runner seam; tests fake it, and an integration suite runs real git in temporary repositories.
- Behaviour to match is in `design/bin/record` and its 95 tests, Fumi's script, which this replaces; read it, write Ledger's own. Tick, in `~/Code/tick`, is Lee's own prior art for a Go tool over JSONL.
- Fuzz the log's line parser and the heading parser. Golden files pin the text output.
