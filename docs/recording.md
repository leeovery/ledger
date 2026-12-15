# Recording: what settles today is written down today

A design talked through over several sessions loses whatever nobody wrote down, and tomorrow's session can only start from what today's left behind. Claude keeps the record while you talk, so each point that settles is written down in the same sitting. You'd want this once a design runs over more days than you can hold in your head.

## Try it

In practice you talk, and Claude runs these. To run them yourself, carry on from [The record: every decision kept, with who and why](the-record.md), which recorded D1 and D2. Use today's date in place of 2026-12-12.

```sh
# Add a section to today's session file
printf '\n## Refunds\n' \
  >> .ledger/sessions/2026-12-12.md

# Claude raises a question. Ledger prints Q1.
ledger add <<'EOF'
{"type": "question", "by": "Claude",
 "said": "sessions/2026-12-12.md#refunds",
 "area": "billing",
 "text": "Do refunds pro-rate?"}
EOF

# Cite a section not yet written: refused
ledger add <<'EOF'
{"type": "question", "by": "Claude",
 "said": "sessions/2026-12-12.md#tax",
 "area": "billing",
 "text": "Do prices include VAT?"}
EOF
```

The first `ledger add` prints `Q1`, a question for Sam, the owner. The second is refused, and nothing is written:

```text
ledger: new entry: said sessions/2026-12-12.md#tax, but sessions/2026-12-12.md has no heading "tax"; its headings are "Billing" (billing), "Refunds" (refunds)
```

## What happens

- Claude records a point once you agree it, and keeps your leanings and open doubts in the session file.
- Each settled point lands in three places in one sitting:
  - an entry in the log, through `ledger add`;
  - the pages it changes, such as `product.md`, citing the new id;
  - the section of today's session file it settled in.
- Claude writes one session file a day, `.ledger/sessions/<date>.md`, with a section named for each topic.
- A heading is never used twice in one file. Once the file is committed, Claude adds only at its end.
- `ledger add` gives each entry its id and today's date, and prints the id.
- Before a compaction, Claude records whatever has settled, so nothing is lost with the old context.

## Older docs join by area

If your product had design docs before Ledger, those docs stay where they are until work first reaches their area. Claude then reads the docs and code for that area, and records the decisions the work rests on, dated today. A doc the code was built from moves into `.ledger/specs/built/`, and the rest stay. A doc you settled gives your decisions, and the rest become calls Claude made.

## Your part

Claude keeps the record, and you steer it:

- talk the design through;
- answer the questions Claude raises;
- agree the calls Claude made without you, or replace them;
- commit the record, which the hooks check.

## Whose decision it is

Every entry names who made it in `by`. A decision is yours if you made it, or reshaped a proposal of Claude's. A decision of yours says only what you said or agreed to.

| If | Then `by` is |
|---|---|
| Sam made it | Sam |
| Sam reshaped a proposal of Claude's | Sam |
| Sam took Claude's proposal as it stood | Claude, with `"agreed": ["Sam"]` |
| Claude made it, and Sam hasn't agreed it | Claude (a Claude's call) |
| It's unclear whose it is | Claude |

Claude decides by itself only within limits, which [Claude's calls: see what Claude decided without you](claudes-calls.md) sets out.

## Thinking aloud stays open

If you're thinking aloud, or you like an idea but still have a question, nothing is decided yet. Claude writes your leaning in today's session file and carries on talking. Claude records the point once you agree it.

## The closing read

Claude can miss a point while it talks, so a fresh agent checks the record against what was said. `ledger agent close` prints the brief for that agent, which [`ledger agent`: what Claude reads at each session start](commands/agent.md) covers.

## Good to know

- `ledger add` refuses a bad entry, says why, and exits 1. It refuses, for example:
  - a field the entry type doesn't take, such as `colour`;
  - a missing field, such as a decision with no `title`;
  - an `id` or `date` you give, because `add` gives them;
  - a `by` that isn't the owner, Claude, or one of `people` in `.ledger.toml`.
- A change of mind is a new entry that replaces the old one, never an edit. In a session file, the change of mind is new text at the end.
- Claude reads the practice, these rules in full, at every session start. See [Session start: Claude begins where you left off](session-start.md).

## Reference

- [Entries: every field `ledger add` takes](entries.md)
- [`ledger add`: append one entry to the log](commands/add.md)
- [`ledger agent`: what Claude reads at each session start](commands/agent.md)
- [Troubleshooting: what a refusal or report means](troubleshooting.md)
- [Glossary](glossary.md)

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Claude's calls: see what Claude decided without you](claudes-calls.md)
- [Session start: Claude begins where you left off](session-start.md)
