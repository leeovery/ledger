# Entries: every field `ledger add` takes

An entry is one JSON object, one line of `.ledger/record.jsonl`. This doc lists the fields each of the fourteen entry types takes, and what `ledger add` refuses. Claude writes entries as you talk, so you'll mostly read them, not write them.

```sh
# Sam changes their mind on billing
ledger add <<'EOF'
{"type": "decision", "by": "Sam",
 "said": "billing",
 "area": "billing",
 "title": "Bill yearly",
 "text": "Each customer pays once a year.",
 "why": "Customers asked for one bill a year.",
 "replaces": ["D7hdmh"],
 "reason": "changed-mind"}
EOF
```

`ledger add` prints the new id, `D5qmcp`, and the log gains this line:

```text
{"type":"decision","id":"D5qmcp","date":"2026-12-16","by":"p545sb","said":{"day":"2026-12-16","person":"p545sb","heading":"billing"},"area":"billing","title":"Bill yearly","text":"Each customer pays once a year.","why":"Customers asked for one bill a year.","replaces":["D7hdmh"],"reason":"changed-mind"}
```

The log holds Sam by id, `p545sb`, and `said` as the day, the person and the heading. Claude writes names and the heading, and `ledger add` stores the rest.

For a decision, question, finding or experiment, never give `id`. Never give `date` or `with`. `ledger add` gives them all. A field the type doesn't take is refused, such as `unknown field colour on a decision`.

## Fields the types share

| Field | Needed on | Holds |
|---|---|---|
| `type` | Every entry | One of the fourteen types below |
| `by` | Every entry | Who made it: a person, by name or id, or `Claude` |
| `said` | Every entry but a retag | The heading where it settled, in a session file or a frozen file |
| `with` | Never given | On each entry by Claude, the person whose session made it. `ledger add` gives it |
| `from` | No | The contact whose word the entry records, by name or id |
| `area` | A decision, question, finding or experiment | A free label, such as `billing` |
| `id` | A note, answer, progress, keep or withdraw entry | The id of an existing entry it changes |
| `date` | Never given | The day it was added, such as `2026-12-12`. `ledger add` gives it |

An entry missing a field it needs is refused, such as `missing area`.

## Four kinds of id

Four types make an id. Eight more change an entry already made, and name it in `id` or `ids`. Two name no entry. A moved entry follows a file or a commit to where it is now, and a read entry says a closing read ran.

| Prefix | Kind | Made by | Changed by |
|---|---|---|---|
| D | Decision | `decision` | `note`, `agree`, `retag`, `keep`, `withdraw`, and a later decision that replaces or updates it |
| Q | Question | `question` | `note`, `answer`, `assign`, `retag`, `keep`, `withdraw` |
| F | Finding | `finding` | `retag`, `keep`, `withdraw`, and a later finding that replaces it |
| E | Experiment | `experiment` | `progress`, `retag`, `keep`, `withdraw` |

`ledger add` gives each a random id the log doesn't hold, such as D7k2mx, in the shape the [Glossary](glossary.md) gives. Ledger never changes an id, and you rename one by hand only to mend a clash. A record from before format 6 keeps its numbered ids, such as D4, and they stay valid.

R ids are research reports, numbered by file name: `research/01-survey.md` is R1. An entry draws on a report by naming it in `sources`.

## The entry types

In the tables, "list" means a JSON array of strings. Every id named must exist.

### decision

It also needs `type`, `by`, `said` and `area`. Never give `id` or `date`.

| Field | Needed | Holds |
|---|---|---|
| `title`, `text` | Yes | The choice, short and in full |
| `why` | No | Why it was decided |
| `rules_out`, `alternatives`, `grounds` | No | Lists of free text: what it rules out, the alternatives weighed, and its grounds |
| `replaces` | No | A list of decisions in force that this one takes out of force |
| `reason` | With `replaces` | One of the four reasons below |
| `updates` | No | A list of decisions in force that this one adds to. Both stay in force |
| `relies_on` | No | A list of ids it rests on, of any of the four kinds |
| `agreed` | No | A list of the people who agreed a decision by Claude as it stood |
| `sources`, `evidence`, `commits`, `specs`, `related`, `cites` | No | See shared fields below |
| `product_wide` | No | `true` to mark it product-wide. Ledger keeps and shows it, but never acts on it |
| `origin` | No | Any JSON, from an import. Ledger keeps and shows it. A `was` string in it is the old id, and Ledger reads nothing else of it |

A decision by Claude with no one in `agreed` is a Claude's call, waiting on the person in `with`. It can't replace or update a decision. It should name what it rests on in `relies_on`, though Ledger doesn't enforce that.

### question

It also needs `type`, `by`, `said` and `area`. Never give `id` or `date`.

| Field | Needed | Holds |
|---|---|---|
| `text` | Yes | The question |
| `for` | No | Who answers it: a person, or `Claude`. The person at the keyboard if not given |
| `ask` | No | A contact the person asks, by name or id |
| `part_of` | No | The question this one belongs to |
| `relies_on`, `related`, `cites`, `origin` | No | As on a decision |

### note

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing question or decision it adds to |
| `text` | Yes | The note, such as a lean on an open question, or where a decision was built |
| `commits` | No | The commits the note names, such as where a decision was built |

A note on a decision usually says where it was built, if no spec cites it. Work built from its decisions alone has no spec, and a built spec is frozen, so neither can gain the citation. So the note gives, in `commits`, the commit or commits on the default branch where the work landed. A note on a finding or an experiment is refused.

### answer

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing question it closes |
| `decision`, `decisions` or `dropped` | One of the three | The decision, or list of decisions, that settle it; or why it's dropped |
| `origin` | No | As on a decision |

A question is answered once. Any person may answer any question. Claude answers only a question for Claude. A question for a person waits on a person, or on an assign that gives it to Claude.

### assign

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `ids` | Yes | A list of questions |
| `for` | Yes | Who answers them now: a person, or `Claude` |
| `ask` | No | A contact the person asks |

### agree

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `ids` | Yes | A list of decisions the person agrees |

Any person makes an agree entry, never Claude. It names decisions already in the log that the person didn't make, usually Claude's calls.

### finding

It also needs `type`, `by`, `said` and `area`. Never give `id` or `date`.

| Field | Needed | Holds |
|---|---|---|
| `text` | Yes | The fact |
| `known` | Yes | How it's known: `read`, `documented`, `measured` or `spike` |
| `how`, `command`, `result` | No | How it was found, the command run, and what it printed |
| `replaces` and `reason` | No | As on a decision, naming findings |
| `relies_on`, `product_wide`, `origin` | No | As on a decision |
| `sources`, `evidence`, `commits`, `specs`, `related`, `cites` | No | See shared fields below |

### experiment

It also needs `type`, `by`, `said` and `area`. Never give `id` or `date`.

| Field | Needed | Holds |
|---|---|---|
| `title`, `question`, `method` | Yes | The test, what it asks, and how it runs |
| `status` | Yes | `planned`, `running`, `done` or `dropped` |
| `prediction`, `rule` | To run | What you expect, and what you'll decide from the result |
| `results` | When done | What it found |
| `why` | When dropped | Why it stopped |
| `relies_on`, `sources`, `evidence`, `commits`, `specs`, `related` | No | As on a decision |

### progress

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing experiment it moves |
| `status` | No | `running`, `done` or `dropped` |
| `results` | When done | What it found |
| `why` | When dropped, or with no status | Why |
| `sources`, `evidence`, `commits`, `specs`, `related` | No | See shared fields below |

An experiment moves forward only:

| From | To | Needs |
|---|---|---|
| planned | running | `prediction` and `rule` on the experiment |
| planned or running | done | `prediction` and `rule`, and `results` |
| planned or running | dropped | `why` |

A progress entry with no `status` is a note on the experiment. It needs `why`, and gives no results.

### retag

It also needs `type` and `by`, and takes no `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `ids` | Yes | A list of ids, of one kind or several |
| `area` | Yes | The area they move to |
| `why` | Yes | Why they move |

### moved

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `path` or `commit` | One of the two | What moved: a path from `.ledger/`, or a commit by its hash |
| `to` | Yes | Where it is now: a path, a research report such as `R1`, or a commit |

A moved entry says where something entries name went, so `ledger show` and the check give the new place for each entry naming it. It makes no id, and no one agrees it. The section on moved files and commits, below, has an example of each.

### read

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `since` | Yes | The day the closing read read from, such as `2026-12-10`, no later than today |

```sh
# A closing read of the whole record ran
ledger add <<'EOF'
{"type": "read", "by": "Claude",
 "said": "billing",
 "since": "2026-12-10"}
EOF
```

A read entry says a [closing read](glossary.md) of the whole record ran. `ledger add` prints `read`. The entry makes no id, and no one agrees it.

Ledger counts the decisions recorded after the last read entry, whoever made it. At 100, the summary says the next closing read is due. A closing read sent to check a list before a lock-in gets no read entry, because it covers only that thread.

### keep

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing entry it keeps, in force or open |
| `relies_on` | Yes | A list of ids it rests on now, each in force or open |

A keep says an entry still holds, and names what it rests on now. `ledger affected` and the summary read the latest keep's `relies_on` in place of the entry's own. Nothing else about the entry changes. A keep may come at any time, even for an entry that isn't affected.

A person may keep any entry. Claude keeps only an entry of its own that no one agreed. A keep naming an entry no longer in force or open, or relying on one, is refused.

### withdraw

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing entry it withdraws, in force or open |
| `why` | Yes | Why it comes out, such as "Recorded before it was settled." |

A withdraw takes back an entry recorded too soon, or one saying what wasn't said. The entry leaves force as if it had never been recorded, and nothing takes its place. The log keeps both lines. Once an entry is withdrawn:

- anything it replaced is in force again, and its `updates` no longer apply;
- a question it answered opens again, once every decision the answer named is withdrawn;
- an entry relying on it is affected, as if it had been replaced;
- the summary and `ledger overview` leave it out, and so do `ledger area` and `ledger list`;
- `ledger show` gives the withdrawal: who made it, when and why.

Who may withdraw an entry depends on whose it is:

| If the entry is | Who may withdraw it |
|---|---|
| A person's entry, of any kind | Any person, never Claude |
| An entry of Claude's that a person agreed | Any person, never Claude |
| An entry of Claude's that no one agreed | Anyone |

A withdrawal is by whoever makes it, in their own name. Claude withdraws a person's entry, or one a person agreed, only on the word of the person at the keyboard, saying whose it was. Claude records the withdrawal, by that person.

`ledger add` refuses a withdraw naming an entry no longer in force or open. Once an entry is withdrawn, `ledger add` also refuses:

- a decision or finding that replaces the entry, or a decision that updates it;
- a keep of the entry, or a keep resting on it;
- an answer to the entry, or an answer naming it;
- a progress entry moving the withdrawn experiment to another status.

## Shared fields

| Field | Holds |
|---|---|
| `sources` | A list of research reports, such as `["R1"]` |
| `related` | A list of ids of any kind, or research reports |
| `evidence` | A list of artefacts Ledger doesn't place, such as a doc, a file in a history folder, data or an image, each a path from `.ledger/` that must exist. A web address or a path starting `~` is kept, never checked. An absolute path, or one outside the repository, is refused |
| `commits` | A list of commits, each by its hash, short or full. Code, config included, is named this way, never by a path in `evidence` |
| `specs` | A list of specs by name, such as `["billing"]` for `specs/billing.md`, live or built |
| `cites` | A list of further places, in the same form as `said` |

`ledger add` refuses an `evidence` path that isn't there. Later, `ledger check` reports a missing path only for an entry in force. A replaced entry's evidence is history, so Ledger stops looking for its files.

A spec named in `specs` is found in `specs/` or `specs/built/`. So a sign-off keeps pointing at its spec after the work is built.

## Commits name code

```sh
# Claude read the invoicing code at c6e90c2
ledger add <<'EOF'
{"type": "finding", "by": "Claude",
 "said": "billing",
 "area": "billing",
 "text": "Invoices go out on the first.",
 "known": "read",
 "commits": ["c6e90c2"]}
EOF
```

`ledger add` stores each commit as its full hash, and refuses one the repository doesn't hold. `ledger show` prints the first 12 characters, such as `commits: c6e90c247a43`.

Evidence names an artefact by a path, and code by the commits that hold it. Code changes from one commit to the next, config included. A commit never changes. Ledger can't tell code from a doc, so `ledger agent entries` tells Claude which goes where. A commit that Claude has to give goes in `commits`, never in the text:

- a sign-off gives the commit the spec was agreed at;
- a decision scrapping a spec gives the last commit that held it;
- a note on a decision built that no spec cites gives the commits where the work landed;
- a finding read from the code gives the commit it was read at.

## Moved files and commits

```sh
# The refunds doc moved into docs/
ledger add <<'EOF'
{"type": "moved", "by": "Claude",
 "said": "tidying",
 "path": "../notes/refunds.md",
 "to": "../docs/refunds.md"}
EOF
```

`ledger add` prints `moved`. Each entry recorded before it that names `../notes/refunds.md` in `evidence` now reads `docs/refunds.md`. One line serves them all, so no entry is replaced. A move follows one of four things:

| What moved | `path` or `commit` | `to` |
|---|---|---|
| A file | `"../notes/refunds.md"` | `"../docs/refunds.md"` |
| A folder | `"../plans/"` | `"history/plans/"` |
| A file that became a report | `"../notes/survey.md"` | `"R1"` |
| A rewritten commit | Its old full hash | Its new hash |

A folder ends in `/`, and moves every path under it, so its `to` is a folder too. A commit moves after a history rewrite, such as one that purged a file. Its old hash is given in full, because the repository no longer holds it.

`ledger show` prints each path or commit where it is now, with the one recorded beside it:

```text
evidence: docs/refunds.md (moved from notes/refunds.md); R1 (moved from notes/survey.md); .ledger/history/plans/v1.md (moved from plans/v1.md)
```

With `--json`, the entry keeps each field as recorded, and `moved` maps each recorded value to where it is now:

```text
"moved":{"../notes/refunds.md":"../docs/refunds.md","../notes/survey.md":"R1","../plans/v1.md":"history/plans/v1.md"}
```

A move applies to what was recorded before it. An entry recorded after it names the new place itself. Ledger follows a chain of moves to its end, in the order they were recorded, and a move back is a move like any other. Only `evidence` and `commits` follow a move: a path in the text of an entry stays as written.

`ledger add` refuses a moved entry that:

- moves nothing an entry names now, as `path ../nothing.md changes nothing: no entry's evidence stands at it now`;
- goes to a path not there, a report the record lacks, or a commit the repository doesn't hold;
- goes to a spec, a session file or the file of a research report, which an entry names by name or number;
- moves a path or a commit to itself;
- gives both `path` and `commit`, or neither.

`ledger add` refuses new evidence that isn't on disk. If a move took the file away, the refusal says where it went: `a move took it to ../docs/refunds.md: name that, where it is now`. A path a move left can be cited again once a new file is there.

## Replacing an entry

A decision replaces decisions, and a finding replaces findings. `replaces` names entries still in force, and `reason` says why, as one of four words:

| Reason | Use it when |
|---|---|
| `new-fact` | A new fact changed the answer |
| `another-decision` | Another decision forced the change |
| `changed-mind` | Whoever decided changed their mind |
| `was-wrong` | The old entry was wrong |

A replaced entry stays in the log, out of force. `ledger show` says what replaced it.

## Where `said` points

`said` names a heading in a session file, or in a frozen file under `.ledger/`. A heading is a slug: the heading in lower case, with punctuation dropped and spaces turned to hyphens. So `## Billing` is `billing`.

| Form | Points to |
|---|---|
| `"billing"` | Billing in today's session file of the person at the keyboard |
| `{"day": "2026-12-12", "heading": "billing"}` | Billing in that day's session file of the same person |
| `"history/notes.md#tax/refunds"` | Refunds under Tax, in the frozen file `.ledger/history/notes.md` |
| `"history/notes.md#refunds~2"` | The second Refunds, in that frozen file |

The log stores a session section as its day, its person's id and its heading, and Ledger builds the path when it reads. `ledger show` prints it from the root of the repository, such as `.ledger/sessions/2026/12/12-p545sb.md#billing`. A `said` that gives a session file by its path is refused, naming the heading to give instead.

`ledger add` refuses a `said` whose heading isn't there yet, so Claude writes the session file first. A heading inside fenced code doesn't count. A frozen file is one `frozen` names, as [Settings: what `.ledger.toml` holds](settings.md) says.

## Paths start inside `.ledger/`

Every path in an entry starts inside `.ledger/`. That holds for `evidence`, for the `path` and `to` of a moved entry, and for a `said` or `cites` naming a frozen file. A frozen file is `history/notes.md`, not `.ledger/history/notes.md`. A file at the root of the repository is `../README.md`. Session files and specs have no path in an entry, because Ledger places them itself.

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Recording: what settles today is written down today](recording.md)
- [`ledger add`: append one entry to the log](commands/add.md)
