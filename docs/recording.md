# Recording: what settles today is written down today

A design talked through over several sessions loses whatever nobody wrote down, and tomorrow's session can only start from what today's left behind. Claude keeps the record while you talk, so each point that settles is written down in the same sitting. You'd want this once a design runs over more days than you can hold in your head.

## Try it

In practice you talk, and Claude runs these. To run them yourself, carry on from [The record: every decision kept, with who and why](the-record.md), which recorded D7hdmh and D5qmcp. Use today's date in place of 2026-12-16, and your id from `ledger init` in place of `p545sb`.

```sh
# Add a section to today's session file
printf '\n## Refunds\n' \
  >> .ledger/sessions/2026/12/16-p545sb.md

# Claude raises a question.
# Ledger prints its id, Q3arcf.
ledger add <<'EOF'
{"type": "question", "by": "Claude",
 "said": "refunds",
 "area": "billing",
 "text": "Do refunds pro-rate?"}
EOF

# Cite a section not yet written: refused
ledger add <<'EOF'
{"type": "question", "by": "Claude",
 "said": "tax",
 "area": "billing",
 "text": "Do prices include VAT?"}
EOF
```

The first `ledger add` prints `Q3arcf`, a question for Sam, the person at the keyboard. The second is refused, and nothing is written:

```text
ledger: new entry: said .ledger/sessions/2026/12/16-p545sb.md#tax, but .ledger/sessions/2026/12/16-p545sb.md has no heading "tax"; its headings are "Billing" (billing), "Refunds" (refunds)
```

## What happens

- Claude talks as it would without Ledger, and keeps the talk, leanings and doubts included, in today's session file.
- Each settled point lands in three places in one sitting:
  - an entry in the log, through `ledger add`;
  - the pages it changes, such as `product.md`, citing the new id;
  - the section of today's session file it settled in.
- Claude pulls before it records, then commits each change at once, naming its files, and pushes.
- Each person has a session file a day, `.ledger/sessions/<year>/<month>/<day>-<person id>.md`, a section for each topic. Once it's committed, Claude adds only at its end.
- Before a compaction, Claude brings today's session file up to date.

## When a point becomes a decision

While you shape something new, agreeing with an idea is part of the talk, and proposals from Claude wait too. Once a thread has converged, or when you ask to lock in, Claude goes back through every session file since that talk began. If the talk ran past one sitting, a fresh agent reads them too, with your own messages.

Claude then asks, once, whether to lock in what you agreed. If you've already said it's decided, Claude records that, and asks only about what it found going back. It names any decision a point would replace and any open question it would answer, and keeps its own suggestions apart. Your yes makes the decisions, and a point you hold back stays in the session file.

| If you | Then Claude |
|---|---|
| Hedge, such as "I think so" | Keeps it in the session file as a lean, and talks on |
| Agree to a proposal for something new | Talks on until the thread converges, then asks |
| Say it's decided | Records the decision |
| Say a plain yes to a small change to something that exists | Records the decision |
| Say you're exploring, or on a first pass | Makes no offer until you move on, then goes back over the talk and offers what you agreed |

A question goes in the record when you set it aside, or when work waits on it.

A finding goes in once something has been measured, tested or checked, and a decision rests on it or is likely to. The decision then names the finding it relies on.

## Older docs join by area

Design docs from before Ledger stay put until work first reaches their area. Claude then reads the docs and code and records the decisions the work rests on, dated today. A doc the code was built from moves into `.ledger/specs/built/`, and the rest stay. A doc you settled gives your decisions, and the rest become calls Claude made.

## Whose decision it is

Every entry names who made it in `by`. A decision of yours says only what you said or agreed to.

| If | Then `by` is |
|---|---|
| Sam said it, or reshaped a proposal | Sam |
| Claude proposed it, and Sam agreed it as it stood | Claude, with `"agreed": ["Sam"]` |
| Claude proposed it, and Sam hasn't agreed it | Claude (a Claude's call) |
| It's unclear whose it is | Claude |

If you change someone else's decision, Claude first says whose it was.

## Good to know

- Claude can miss a point, so after every 100 decisions a fresh agent checks the record against the talk. It reads your own messages too, if this machine has them.
- `ledger add` refuses a bad entry, such as a decision with no `title`, says why, and exits 1.
- A change of mind is a new entry that replaces the old one, never an edit.

## Reference

- [Entries: every field `ledger add` takes](entries.md)
- [`ledger add`: append one entry to the log](commands/add.md)
- [`ledger agent`: what Claude reads at each session start](commands/agent.md)
- [Glossary](glossary.md)

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Claude's calls: see what Claude decided without you](claudes-calls.md)
- [Session start: Claude begins where you left off](session-start.md)
