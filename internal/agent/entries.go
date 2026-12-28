package agent

import (
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// Entries is the fields every entry takes and the shape of each kind,
// spoken to the person at the keyboard, person, or, where person is "", as
// no one the record knows, with entries of kinds, as ledger agent entries
// prints it. The words the record judges entries by, its kinds, reasons,
// knowns and statuses, come from the record's own tables.
func Entries(person string, kinds record.Kinds) string {
	var ids []string
	for _, k := range kinds.All() {
		ids = append(ids, fmt.Sprintf("%s %ss", k.Prefix, k.Name))
	}
	return strings.NewReplacer(append(speaker(person),
		"{ids}", strings.Join(ids, ", "),
		"{reasons}", record.OrList(words(record.Reasons())),
		"{knowns}", record.OrList(words(record.Knowns())),
		"{planned}", string(record.StatusPlanned),
		"{running}", string(record.StatusRunning),
		"{done}", string(record.StatusDone),
		"{dropped}", string(record.StatusDropped),
	)...).Replace(entries)
}

// words are a vocabulary's members as they are written.
func words[W ~string](members []W) []string {
	out := make([]string, len(members))
	for i, m := range members {
		out[i] = string(m)
	}
	return out
}

// entries is written for Claude, who reads it before the first entry of a
// sitting, as the practice says. Its examples are entries ledger add
// accepts, in order, on a record holding D7k2mx and Q3vb8n of the person at
// the keyboard, Claude's call D4hq9r, open question Q9fz2c, finding F5tw7p,
// experiment E8mj3d designed but not run, the contact counsel, and Dana, one
// of the people, whose session file for today has the heading billing; in a
// repository holding the commits they name, docs/billing.md and
// .ledger/history/billing.md.
const entries = `# The entries ` + "`ledger add`" + ` takes

- Every entry has "by": who said it, by name, or Claude. "for" names a person or Claude, "agreed" people, and "ask" and "from" contacts: "from" names whose word an entry records, as "by {name}, from counsel". ` + "`ledger add`" + ` gives yours "with", the person at the keyboard.
- Every entry but a retag has "said": the heading of the section of today's session file where it settled, as "billing", lower-cased, its punctuation dropped, spaces turned to hyphens. For an earlier day, give the day too, as {"day":"2026-12-10","heading":"billing"}; for someone else's file, their name, as {"person":"Dana","heading":"billing"}.
- When an experiment finishes, record what it measured as a finding, where one is worth stating, with the experiment in its relies_on. Record the decision its rule gives only where it decides one, relying on the finding. A page cites the finding or the decision, never a finished experiment.
- An entry that makes an id has "area", a free label. Ids are {ids}; R<n> is the research report numbered n in research/, which an entry draws on by naming it in "sources".
- "evidence" names an artefact Ledger doesn't place, such as a doc, a history file, data or an image, by its path from .ledger/: a file at the repository's root is "../notes.md". "specs" names specs, live or built, by name, as "billing" for specs/billing.md.
- Code, config included, is never evidence. "commits" names it, by the commits it was built or read at: where a decision was built, or the commit a finding read the code at. ` + "`ledger add`" + ` stores each as its full hash. A hash goes in a field, never in an entry's text.
- A moved entry says where a file an entry cites went, as "path" and "to", or a commit after a history rewrite, as "commit" and "to". Entries recorded before it read the new one; an entry recorded after it names the new one itself.
- A change of mind is a new entry: "replaces" with a "reason" ({reasons}) takes the old one out of force; a decision's "updates" leaves it in force.
- An entry recorded too soon, or saying what wasn't said, is withdrawn: a withdraw entry takes it out of force or open, with nothing in its place, and a question it answered opens again. "Who speaks" in ` + "`ledger agent`" + ` says who withdraws it.
- Your own call names what it rests on in "relies_on", and can't replace or update a decision.
- An entry the summary names as affected rests on something since replaced or withdrawn. If it no longer holds, replace it. If it still holds, keep it: a keep entry names what it rests on now, and the summary stops naming it. "Who speaks" in ` + "`ledger agent`" + ` says who keeps it.

decision: title, text; why, relies_on, replaces, reason, updates, agreed, rules_out, alternatives, sources, evidence, commits, specs, related, cites
{"type":"decision","by":"{name}","said":"billing","area":"billing","title":"Bill monthly","text":"Each customer pays at the start of the month.","why":"{name}: \"one bill a month keeps support simple.\"","relies_on":["F5tw7p"],"evidence":["../docs/billing.md"]}
question: text; for, who answers it; ask, a contact to ask; part_of, the question it belongs to
{"type":"question","by":"Claude","said":"billing","area":"billing","text":"Do refunds pro-rate?","ask":"counsel"}
note: id, text, such as your lean on an open question, or where a decision was built; commits
{"type":"note","by":"Claude","said":{"person":"Dana","heading":"billing"},"id":"Q3vb8n","text":"Leaning yes, by the day."}
answer: id; decision, decisions, or dropped saying why
{"type":"answer","by":"{name}","said":"billing","id":"Q3vb8n","decision":"D7k2mx"}
assign: ids, for; ask
{"type":"assign","by":"{name}","said":"billing","ids":["Q9fz2c"],"for":"Claude"}
agree: ids, your decisions a person agrees, by them
{"type":"agree","by":"{name}","said":"billing","ids":["D4hq9r"]}
finding: text, known ({knowns}); how, command, result, sources, evidence, commits, specs
{"type":"finding","by":"Claude","said":"billing","area":"billing","text":"Each invoice line rounds to the penny.","known":"read","how":"Read in the invoicing code.","commits":["5c9e2f4000000000000000000000000000000000"]}
experiment: title, question, method, status {planned}; prediction and rule before it runs; evidence, commits, specs
{"type":"experiment","by":"Claude","said":"billing","area":"billing","title":"Retry timing","question":"Does a retry on day 3 recover more?","method":"Split failed payments by retry day.","status":"planned","prediction":"Day 3 recovers a third more.","rule":"Retry on day 3 if it recovers a fifth more."}
progress: id; status {running}, {done} with results, or {dropped} with why; no status is a note, with why; evidence, commits, specs
{"type":"progress","by":"Claude","said":"billing","id":"E8mj3d","status":"running"}
retag: ids, area, why; no said
{"type":"retag","by":"Claude","ids":["D7k2mx","Q9fz2c"],"area":"payments","why":"Billing became payments."}
moved: path or commit, to; no id, and no one agrees it
{"type":"moved","by":"Claude","said":"billing","path":"../docs/billing.md","to":"history/billing.md"}
read: since, the day a closing read of the whole record read from; no id, and no one agrees it. One sent to check a list before a lock-in gets none
{"type":"read","by":"Claude","said":"billing","since":"2026-12-10"}
keep: id, relies_on, what it rests on now
{"type":"keep","by":"{name}","said":"billing","id":"D7k2mx","relies_on":["F5tw7p"]}
withdraw: id, why
{"type":"withdraw","by":"{name}","said":"billing","id":"D7k2mx","why":"Recorded before it was settled."}
`
