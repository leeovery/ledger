# Glossary

Ledger's words, one meaning each. Every doc uses them only in the sense given here.

**Affected:** an entry in force or open that rests, through `relies_on`, on something since replaced. `ledger affected` lists them, and the summary names them.

**Agreed:** a decision Claude made that the owner has agreed. The owner is named in `agreed` on the decision, or in a later agree entry. An agreed decision is no longer a Claude's call.

**Answered:** a question closed by an answer entry. The answer names the decisions that settle the question, or drops it, saying why. A question is answered once.

**Area:** a free label on each entry that makes an id, such as `billing`. `ledger area billing` shows what's in force and open there. A retag entry moves entries to another area.

**Claude's call:** a decision Claude made that the owner hasn't agreed. A page that cites it writes "(Claude's call)" right after its id. A Claude's call can't replace or update another decision.

**Claude Code hooks:** the two hooks `ledger init` adds to `.claude/settings.json`. One prints the summary and the practice at each session start, after a `/clear` and after a compaction. The other refuses any edit Claude makes to the log through its edit tools.

**Decision:** an entry for a choice, with who made it and why. Decision ids start with D, such as D4.

**Default branch:** the branch every design branch rebases onto. Ledger reads it from git, as this clone last fetched it, and usually takes the branch origin's HEAD names. [Ledger can't find the default branch](troubleshooting/no-default-branch.md) gives the full order, and what happens if git names none.

**Design branch:** a branch you shape part of the design on, apart from the default branch. It rebases onto the default branch right before it lands, and never merges. `ledger renumber` then gives its new entries the next free ids.

**Entry:** one line of the log. Entries of the four kinds make an id. The other entries change one, such as an answer to a question.

**Experiment:** an entry for a test designed before it runs. It needs a prediction and a rule for what to decide before it runs. It moves forward only: from planned to running to done, or straight from planned to done, or to dropped. Experiment ids start with E.

**Finding:** an entry for a fact the design rests on, not a choice. It says how the fact is known: read, documented, measured, or seen in a spike. Finding ids start with F.

**Frozen file:** a file you keep for its history, such as notes from before Ledger, named in `frozen` in `.ledger.toml`. Once it's committed, `ledger check` and the hooks refuse any change to it.

**Format:** the version of the layout the record is written in, set by `format` in `.ledger.toml`. If a newer Ledger moves the format on, `ledger migrate` brings the record up to it.

**In force:** a decision or finding that no later entry has replaced. A decision that's been updated is still in force.

**Kind:** one of the four sorts of entry that make an id. Each has a prefix, and its ids run up from 1:

| Kind | Ids |
|---|---|
| Decision | D1, D2, D3 and on |
| Question | Q1, Q2, Q3 and on |
| Finding | F1, F2, F3 and on |
| Experiment | E1, E2, E3 and on |

**Open:** a question not yet answered, or an experiment planned or running.

**Out of force:** replaced. See Replaced.

**Page:** a Markdown file that cites the record. The pages are `.ledger/product.md`, `plan.md` and `glossary.md`, and any file that `pages` in `.ledger.toml` names. Ledger checks every id a page cites before each commit.

**Question:** an entry for something not yet settled, with who answers it. That's the owner, unless the question names someone else. Question ids start with Q.

**Refusal:** Ledger stopping a command, a commit or a push, or blocking an edit Claude tries. Where there's a fix, the next line starts `fix:`.

**Renumber:** `ledger renumber`, run once a branch has been rebased. It gives the entries the branch added the next free ids, so they don't clash with ids added on the default branch in the meantime.

**Replaced:** out of force, because a later entry of the same kind names it in `replaces`, with a reason. The replaced entry stays in the log, and `ledger show` says what replaced it.

**Report:** a message that stops nothing. `ledger check`, the git hooks and `ledger init` print it after `report:`, and the summary gives the same words without the prefix.

**Research report:** a Markdown file in `.ledger/research/`, numbered by its name: `01-survey.md` is R1. An entry draws on it by naming R1 in `sources`.

**Session-start hook:** the Claude Code hook that `ledger init` adds to `.claude/settings.json`. It runs `ledger hook session-start`, which prints the summary and the practice when you start a new session, after a `/clear` and after a compaction. A resumed session gets nothing.

**Session file:** one file a day of talk, `.ledger/sessions/<date>.md`. Claude writes it as you talk, and once it's committed, only adds to its end. An entry names the section where it settled.

**Setup guide:** what `ledger setup` prints, for Claude to follow. It says what Ledger sees from the folder, and what `ledger init` would do there. Then it gives the steps Claude takes with the owner, and the fix for each thing that can go wrong. Printing it changes nothing.

**Setup prompt:** the few lines in the README's quick start that you paste into Claude Code. They have Claude install Ledger if it's missing, then run `ledger setup` and follow the setup guide.

**The hooks:** the three git hooks `ledger init` writes: pre-commit, pre-merge-commit and pre-push. Each runs `ledger hook`, which refuses a commit, a merge or a push that would break the record.

**The log:** `.ledger/record.jsonl`, which holds every entry in the order made, one a line. Only `ledger add` adds to it, at its end. Only `ledger renumber` and `ledger migrate` change a line already there.

**The owner:** the person `owner` names in `.ledger.toml`, such as Sam. Claude's calls wait on the owner to agree them, and questions go to the owner unless they name someone else.

**The practice:** the second part of what `ledger agent` prints, after the summary: how Claude keeps the record. [`ledger agent`: what Claude reads at each session start](commands/agent.md) lists its seven sections.

**The record:** the log, the session files and the research reports in `.ledger/`, and the pages that cite them. A page can live outside `.ledger/`, such as `CLAUDE.md`.

**The summary:** the first part of what `ledger agent` prints, before the practice. It says what to read first, how much is in force and running, and what waits on the owner.

**Type:** what an entry is, named in its `type` field. There are ten. Decision, question, finding and experiment make an id of their kind; note, answer, assign, agree, progress and retag change an entry already made.

**Updated:** a decision that a later decision names in `updates`, adding to it. Both stay in force.
