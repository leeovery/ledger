# Entries: every field `ledger add` takes

An entry is one JSON object, one line of `.ledger/record.jsonl`. This doc lists the fields each of the twelve entry types takes, and what `ledger add` refuses. Claude writes entries as you talk, so you'll mostly read them, not write them.

```sh
# Sam changes their mind on billing
ledger add <<'EOF'
{"type": "decision", "by": "Sam",
 "said": "sessions/2026-12-16.md#billing",
 "area": "billing",
 "title": "Bill yearly",
 "text": "Each customer pays once a year.",
 "why": "Customers asked for one bill a year.",
 "replaces": ["D47ybn"],
 "reason": "changed-mind"}
EOF
```

`ledger add` prints the new id, `D4fxk6`, and the log gains this line:

```text
{"type":"decision","id":"D4fxk6","date":"2026-12-16","by":"Sam","said":"sessions/2026-12-16.md#billing","area":"billing","title":"Bill yearly","text":"Each customer pays once a year.","why":"Customers asked for one bill a year.","replaces":["D47ybn"],"reason":"changed-mind"}
```

For a decision, question, finding or experiment, never give `id`. Never give `date`. `ledger add` gives both. A field the type doesn't take is refused, such as `unknown field colour on a decision`.

## Fields the types share

| Field | Needed on | Holds |
|---|---|---|
| `type` | Every entry | One of the twelve types below |
| `by` | Every entry | Who made it: the owner, `Claude`, or one of `people` |
| `said` | Every entry but a retag | The heading where it settled, in a session file or a frozen file |
| `area` | A decision, question, finding or experiment | A free label, such as `billing` |
| `id` | A note, answer, progress, keep or withdraw entry | The id of an existing entry it changes |
| `date` | Never given | The day it was added, such as `2026-12-12`. `ledger add` gives it |

An entry missing a field it needs is refused, such as `missing area`.

## Four kinds of id

Four types make an id. The other eight change an entry already made, and name it in `id` or `ids`.

| Prefix | Kind | Made by | Changed by |
|---|---|---|---|
| D | Decision | `decision` | `note`, `agree`, `retag`, `keep`, `withdraw`, and a later decision that replaces or updates it |
| Q | Question | `question` | `note`, `answer`, `assign`, `retag`, `keep`, `withdraw` |
| F | Finding | `finding` | `retag`, `keep`, `withdraw`, and a later finding that replaces it |
| E | Experiment | `experiment` | `progress`, `retag`, `keep`, `withdraw` |

A new id is the prefix, a digit from 2 to 9, then four characters, such as D7k2mx. Each character is a digit from 2 to 9, or a lower-case letter other than i, l and o, so none is mistaken for another. `ledger add` picks one at random that the log doesn't hold, and an id never changes once given. A record from before format 6 keeps its numbered ids, such as D4, and they stay valid.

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
| `agreed` | No | A list holding the owner, if the owner agreed a decision by Claude as it stood |
| `sources`, `evidence`, `related`, `cites` | No | See shared fields below |
| `product_wide` | No | `true` to mark it product-wide. Ledger keeps and shows it, but never acts on it |
| `origin` | No | Any JSON, from an import. Ledger keeps and shows it. A `was` string in it is the old id, and Ledger reads nothing else of it |

A decision by Claude without the owner in `agreed` is a Claude's call. It can't replace or update a decision. It should name what it rests on in `relies_on`, though Ledger doesn't enforce that.

### question

It also needs `type`, `by`, `said` and `area`. Never give `id` or `date`.

| Field | Needed | Holds |
|---|---|---|
| `text` | Yes | The question |
| `for` | No | Who answers it. The owner if not given |
| `part_of` | No | The question this one belongs to |
| `relies_on`, `related`, `cites`, `origin` | No | As on a decision |

### note

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing question or decision it adds to |
| `text` | Yes | The note, such as a lean on an open question, or where a decision was built |

A note on a decision usually says where it was built, if no spec cites it. Work built from its decisions alone has no spec, and a built spec is frozen, so neither can gain the citation. A note on a finding or an experiment is refused.

### answer

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing question it closes |
| `decision`, `decisions` or `dropped` | One of the three | The decision, or list of decisions, that settle it; or why it's dropped |
| `origin` | No | As on a decision |

A question is answered once. If the question is for the owner, one of these closes it:

- the owner, dropping it;
- decisions the owner made;
- decisions the owner has agreed.

### assign

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `ids` | Yes | A list of questions |
| `for` | Yes | Who answers them now: the owner, `Claude`, or one of `people` |

### agree

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `ids` | Yes | A list of decisions the owner agrees |

Only the owner makes an agree entry. It names decisions already in the log that the owner didn't make, usually Claude's calls.

### finding

It also needs `type`, `by`, `said` and `area`. Never give `id` or `date`.

| Field | Needed | Holds |
|---|---|---|
| `text` | Yes | The fact |
| `known` | Yes | How it's known: `read`, `documented`, `measured` or `spike` |
| `how`, `command`, `result` | No | How it was found, the command run, and what it printed |
| `replaces` and `reason` | No | As on a decision, naming findings |
| `relies_on`, `product_wide`, `origin` | No | As on a decision |
| `sources`, `evidence`, `related`, `cites` | No | See shared fields below |

### experiment

It also needs `type`, `by`, `said` and `area`. Never give `id` or `date`.

| Field | Needed | Holds |
|---|---|---|
| `title`, `question`, `method` | Yes | The test, what it asks, and how it runs |
| `status` | Yes | `planned`, `running`, `done` or `dropped` |
| `prediction`, `rule` | To run | What you expect, and what you'll decide from the result |
| `results` | When done | What it found |
| `why` | When dropped | Why it stopped |
| `relies_on`, `sources`, `evidence`, `related` | No | As on a decision |

### progress

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing experiment it moves |
| `status` | No | `running`, `done` or `dropped` |
| `results` | When done | What it found |
| `why` | When dropped, or with no status | Why |
| `sources`, `evidence`, `related` | No | See shared fields below |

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

### keep

It also needs `type`, `by` and `said`. Never give `date`.

| Field | Needed | Holds |
|---|---|---|
| `id` | Yes | The existing entry it keeps, in force or open |
| `relies_on` | Yes | A list of ids it rests on now, each in force or open |

A keep says an entry still holds, and names what it rests on now. `ledger affected` and the summary read the latest keep's `relies_on` in place of the entry's own. Nothing else about the entry changes. A keep may come at any time, even for an entry that isn't affected.

Of the decisions, Claude keeps only its own calls, because a Claude's call can't change another decision. Anyone but Claude may keep any decision, and anyone may keep a question, finding or experiment. A keep naming an entry no longer in force or open, or relying on one, is refused.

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
| Your decision, or one you agreed | You only |
| Claude's call you haven't agreed | Anyone |
| Another person's decision | Anyone but Claude |
| A question, finding or experiment | Anyone |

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
| `evidence` | A list of files or folders, each a path from `.ledger/` that must exist. A web address or a path starting `~` is kept, never checked. An absolute path, or one outside the repository, is refused |
| `cites` | A list of further places, in the same form as `said` |

`ledger add` refuses an `evidence` path that isn't there. Later, `ledger check` reports a missing path only for an entry in force. A replaced entry's evidence is history, so Ledger stops looking for its files.

A path in `evidence` or `cites` naming a spec, such as `specs/billing.md`, still finds the spec once it moves into `specs/built/`. So a sign-off keeps pointing at its spec after the work is built.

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

`said` names a heading in a session file, or in a frozen file under `.ledger/`. The part after `#` is a slug: the heading in lower case, with punctuation dropped and spaces turned to hyphens. So `## Billing` is `#billing`.

| Form | Points to |
|---|---|
| `sessions/2026-12-12.md#billing` | The heading Billing in that session file |
| `history/notes.md#tax/refunds` | Refunds under Tax, in the frozen file `.ledger/history/notes.md` |
| `history/notes.md#refunds~2` | The second heading Refunds, in that frozen file |

`ledger add` refuses a `said` whose heading isn't there yet, so Claude writes the session file first. A heading inside fenced code doesn't count. A frozen file is one `frozen` names, as [Settings: what `.ledger.toml` holds](settings.md) says.

## Paths start inside `.ledger/`

Every path in an entry starts inside `.ledger/`: `said`, `cites` and `evidence`. A session file is `sessions/2026-12-12.md`, not `.ledger/sessions/2026-12-12.md`. A file at the root of the repository is `../main.go`.

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Recording: what settles today is written down today](recording.md)
- [`ledger add`: append one entry to the log](commands/add.md)
