# A page cites an entry out of force

A commit is refused, and the hook names the page, the line and the id:

```console
$ git commit -m "Bill yearly"
.ledger/product.md:3: cites D7hdmh, which is out of force: cite D5qmcp, which stands in its place
```

## Cause: a page still cites the old entry

D5qmcp replaced D7hdmh, so D7hdmh is out of force. A page describes the product as it stands, so it may cite only what holds now. Before each commit, Ledger checks every id each page cites. The pages are:

- `.ledger/product.md`, `now.md` and `glossary.md`;
- `.ledger/roadmap.md`, if there is one;
- each Markdown file in `.ledger/product/`;
- each live spec, in `.ledger/specs/`;
- any file `pages` in `.ledger.toml` names.

## Fix: cite what stands in its place

Ask Claude to fix the line, or edit it yourself. Either way, rewrite the point to match the new entry, citing it:

```sh
# See what replaced D7hdmh, and why
ledger show D7hdmh
```

Then change `(D7hdmh)` to `(D5qmcp)` on that line, along with what the point says. Commit again. The history of D7hdmh stays in the log and the session files, which are not pages.

## Other refusals of a page

Each starts with the page and the line, as above:

| The refusal says | Fix |
|---|---|
| `which is answered by D7jdby` | Cite D7jdby, the decision that answered the question |
| `which was dropped` | Take the citation out |
| `which is done`, of an experiment | Cite the finding of what it measured, or the decision it led to |
| `which was dropped`, of an experiment | Take the citation out |
| `which is withdrawn, with nothing in its place` | Rewrite the point without it |
| `which does not exist` | Fix the id, or put a word like `Q4 2027` in a code span |
| `Claude's call, without " (Claude's call)"` | Write ` (Claude's call)` right after the id |
| `marks D89cwm as Claude's call, but it isn't one` | Take the marker out |
| `names the range "D1 to D4"` | Name each id |

To find what's affected before you commit, run `ledger check`. It prints every refusal at once.

## Related

- [Checks: a broken record never reaches a commit](../checks.md)
- [Claude's calls: see what Claude decided without you](../claudes-calls.md)
- [`ledger refs`: where each cited id stands](../commands/refs.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
