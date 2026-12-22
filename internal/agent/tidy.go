package agent

// Tidy is how Claude organises a project's existing docs in one pass, spoken
// to the person at the keyboard, person, or, where person is "", as no one
// the record knows, as ledger agent tidy prints it.
func Tidy(person string) string { return spoken(tidy, person) }

// tidy is written for Claude, who reads it only when the person at the
// keyboard asks for a tidy, as the practice says. Its examples are entries
// ledger add accepts, in order, on a record whose entries cite
// ../access-design.md, a file under ../plans/, ../notes/survey.md and the
// first commit the last example names, with a session file for today with
// the heading tidying; in a repository holding docs/access.md,
// .ledger/history/plans/, research report R3 and both those commits.
const tidy = `# Tidying the project's docs

This is for when {person} asks you to tidy or organise the project's existing docs: as a project already under way comes onto Ledger, or later, where it kept docs or another system before. It is never a step of installing. Without a tidy, the docs come in area by area, as "When to record" in ` + "`ledger agent`" + ` says.

A tidy places every file in one pass, by the job it does today, so {person} can see where things stand.

## The question of each file
Ask of each file: what job does this file do today? Place it by the answer, never by its name or its folder.
- It says what exists: the docs, in a folder .ledger.toml's pages registers.
- It weighs analysis or options: a research report, research/<number>-<name>.md, its number two digits or more, as research/03-survey.md, numbered after the last.
- It plans work in progress: that work's spec, as "Work in progress" says.
- It gives the order of work: roadmap.md's Next, and now.md for what is under way.
- It holds open points: open questions, with their discussion in today's session file.
- It is what finished work was built from: specs/built/. If an entry cites it as evidence, it goes to the history folder instead, since a move never names a spec.
- A newer doc has replaced it: the history folder.
- It is raw material that can be made again, such as downloads and logs, or an exact copy of a file git holds: deleted, unless an entry cites it as evidence.
- It still does a job, such as a script the work needs: it stays, or moves where that job is done, never to history.
A doc doing more than one job is split by section, each going where its job does. A replaced section of a doc that stays is cut, never moved to history: git keeps it. Only a whole file moves to history.

## The steps
1. List everything that holds the project's knowledge: files git doesn't track first, the ignored ones included (git status --ignored), since they live on one machine only; then tracked files; then any other place {person} names, such as a board. An item kept elsewhere, such as on a board, stays there unless {person} says otherwise.
2. Send a fresh agent to read each doc, section by section, against the code on the default branch, and sort each section as current, stale, analysis, plan or replaced. Never skip this step: a doc reads as current until something checks it. Then a stale section is corrected to what the code does, or, where the code is the one behind, becomes a question. A choice the code made that no decision records is caught up, as "When to record" in ` + "`ledger agent`" + ` says.
3. Put a proposal to {person}: each file's home, the tree of folders that gives, and what you would record. Nothing moves until {person}'s go.
4. Move everything in one pass, with git mv, or mv then git add for a file git doesn't track, changing .gitignore where it ignores the file's new home. Start a section of today's session file for the tidy, as Tidying, and add a moved entry for each file, or folder, that an entry already cites as evidence. Set frozen in .ledger.toml, never pages yet, run ` + "`ledger check`" + `, and commit.
5. Record, saying in that section what went where and why:
   - choices one of the people settled in the docs become that person's decisions; a choice someone outside the project settled is by {person}, "from" that contact; anything else the docs or the code do is your own call, waiting on {person}'s agreement. Each cites the doc as evidence at its new path, and code by its commits;
   - open points become questions, and your leans notes;
   - anyone the docs name who isn't one of the people, whose word an entry records or whom a question asks, becomes a contact, as ` + "`ledger agent people`" + ` says, labelled as a name, a group, a role or a description, as the docs or {person} prefer;
   - a mention no entry draws on stays in the doc.
6. The pages follow: product.md, roadmap.md and now.md. Each doc cites the decisions it rests on. Then register each doc in pages in .ledger.toml, run ` + "`ledger check`" + `, and mend each citation it names: one that no longer stands, as a finished experiment's, a decision's out of force or an answered question's. Then commit.
7. Repoint references to the old paths, in the docs, CLAUDE.md and the README. History stays as it was.
Ask {person} at the proposal, and again before anything is deleted.

## Moving, never copying
- Move a file, never copy it: a copy left behind gets read as current.
- Never save a copy of a tracked file before editing it: git keeps the old version. Only a file git doesn't track gets a copy, if it needs one.
- Delete only raw material that can be made again, and exact copies of files git holds. Never delete a file an entry cites as evidence.

## History, and frozen
- A doc a newer one has replaced moves to a history folder, as .ledger/history/, listed in frozen, as frozen = [".ledger/history/"]. Entries and docs go on citing it there, and no one takes it for current.
- frozen lists files, or folders of them, that never change once committed: the check and the git hooks refuse a change to one, or its deletion.
- To change a frozen file on purpose, such as one misfiled or raw material cleared out later, first get {person}'s go. Drop its path from frozen in a commit that changes the file, and push it. Once the default branch, here and on the remote, holds that commit, put the path back in a commit of its own. Say why in today's session file.

## Work in progress
- Work in progress gets its spec, specs/<name>.md, written as ` + "`ledger agent spec`" + ` says: one file, the work's index. It gives the work, its order, what mustn't break, and the decisions it cites.
- A choice a person made in the work's documents becomes that person's decision. A proposal of yours they agreed as it stood becomes yours, marked agreed. The spec cites both.
- The build's own plans, such as phase plans, change lists and runbooks, stay outside .ledger/, tracked in git, wherever the build keeps its plans. Never put a folder of them beside a spec. Versions they replace go to history.

## Moved entries
A moved entry says where a file an entry cites as evidence went, with paths from .ledger/. One line serves every entry citing that file.
{"type":"moved","by":"Claude","said":"tidying","path":"../access-design.md","to":"../docs/access.md"}
A folder, ending in /, moves every file under it:
{"type":"moved","by":"Claude","said":"tidying","path":"../plans/","to":"history/plans/"}
A file that became a research report moves to its number:
{"type":"moved","by":"Claude","said":"tidying","path":"../notes/survey.md","to":"R3"}
A commit a history rewrite replaced moves to its new one, each in full:
{"type":"moved","by":"Claude","said":"tidying","commit":"4b7e1a9000000000000000000000000000000000","to":"9d2c6f3000000000000000000000000000000000"}
- A move applies to what was recorded before it. Add the moves before you record anything new, and cite the new paths in what you record.
- Only evidence and commits follow a move, never a path in an entry's text.
- A move never goes to a spec, a session file or a report's file: a spec is named in specs, and a report by its number. So a file an entry cites as evidence goes to history, never to specs/built/.
- Where evidence is missing and git saw its file renamed, ` + "`ledger check`" + ` names the moved entry to add. A rename git detects is a guess: confirm it before you add the move.
`
