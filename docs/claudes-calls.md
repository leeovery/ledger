# Claude's calls: see what Claude decided without you

Claude makes small decisions while building or changing something that exists. Its proposals for something new wait with the rest of the talk. Ledger marks each small decision as a Claude's call until you agree it. One command lists them, and every page that cites one says so. None can overturn a decision of yours. You'd want this before you build on the record.

## Try it

This carries on from [The record: every decision kept, with who and why](the-record.md), where Sam replaced D7hdmh with D5qmcp. If you ran the steps in [Recording: what settles today is written down today](recording.md) too, the log also holds Q3arcf. Your ids differ from these, because each is picked at random. Sam is you, at the keyboard.

```sh
# Claude decides by itself.
# Ledger prints its id, D89cwm.
ledger add <<'EOF'
{"type": "decision", "by": "Claude",
 "said": "billing",
 "area": "billing",
 "title": "Invoices as PDF",
 "text": "Each bill goes out as a PDF.",
 "relies_on": ["D5qmcp"]}
EOF

# List what Claude decided without Sam
ledger list --unagreed
```

`ledger list --unagreed` prints:

```text
D89cwm (Claude's call) 2026-12-16, billing, in force: Invoices as PDF
```

You tell Claude yes in the chat. Claude records the agree entry, and Ledger prints `agree D89cwm`:

```sh
# Claude records the yes Sam gave
ledger add <<'EOF'
{"type": "agree", "by": "Sam",
 "said": "billing",
 "ids": ["D89cwm"]}
EOF
```

After the agree entry, `ledger list --unagreed` prints `no entries match`.

## What happens

- A decision by Claude is a Claude's call unless a person is named in `agreed` on it, or agrees it in a later agree entry.
- A page that cites a Claude's call writes the marker right after the id: `D89cwm (Claude's call)`. Before each commit, Ledger refuses a page that leaves the marker out.
- Once Sam agrees, the marker has to go. Ledger then refuses a page that still has it.
- At every session start, the summary lists the calls Claude made in Sam's sessions, waiting on Sam, so Claude can raise them. Each person sees the calls from their own sessions.
- One agree entry names any number of decisions, so Sam can agree a whole section of `product.md` at once.

If `product.md` cites D89cwm with no marker, `ledger check` prints this and exits 1:

```text
.ledger/product.md:4: cites D89cwm, Claude's call, without " (Claude's call)" right after it
```

## Calls can't overturn you

A Claude's call can't replace or update a decision. If Claude tries, `ledger add` refuses:

```text
ledger: new entry: a call of Claude's own can't replace or update a decision until Sam agrees it; give the ids it rests on as relies_on
```

Instead, the call names what it rests on in `relies_on`. Claude decides by itself only what follows from decisions in force or from a finding, and says so in the chat. Anything new about the product goes to Sam as a question.

## Seeing what Claude decided

| To see | Run |
|---|---|
| Every Claude's call not yet agreed | `ledger list --unagreed` |
| What waits on Sam, calls included | `ledger overview` |
| Whether one decision is agreed | `ledger show D89cwm` |

Until Sam agrees, the history `ledger show D89cwm` prints says `Claude's call, not yet agreed: it waits on Sam, whose session made it`. After that, the line reads `agreed, 2026-12-16, by Sam`.

## Good to know

- Any person may agree a call, never Claude. Ledger refuses an agree entry by Claude, and one naming a decision its own person made.
- If Sam agrees a proposal of Claude's, Claude records the decision as its own, with `"agreed": ["Sam"]`. That decision is never a Claude's call.
- If Sam disagrees with a Claude's call, a decision Sam makes replaces it, and the call goes out of force.

## Reference

- [Entries: every field `ledger add` takes](entries.md): `agreed`, `relies_on` and the agree entry.
- [`ledger list`: entries filtered by what you need](commands/list.md)
- [`ledger show`: one entry and what became of it](commands/show.md)
- [A page cites an entry out of force](troubleshooting/page-cites-out-of-force.md): the marker refusals.
- [Glossary](glossary.md): each term, defined once.

## Related

- [Recording: what settles today is written down today](recording.md)
- [Session start: Claude begins where you left off](session-start.md)
- [The record: every decision kept, with who and why](the-record.md)
