package agent

import (
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// Close is what a closing read covers: the session files to read, and which
// of them they are.
type Close struct {
	Owner string
	Files []string // the session files, from the repository's root, oldest first
	// Since narrows the read to the session files on or after it; Area, to
	// those the area's entries name. Neither is every session file.
	Since record.Date
	Area  record.Area
}

// scope words which session files the read covers, after "session files":
// nothing where it is every one.
func (c Close) scope() string {
	switch {
	case c.Since != "":
		return fmt.Sprintf(" dated %s or later", c.Since)
	case c.Area != "":
		return fmt.Sprintf(" where an entry of the area %s was said, or that one cites", c.Area)
	}
	return ""
}

// Brief is what a fresh agent is sent to do the closing read with: what to
// read, what to look for, and what to return, writing nothing itself.
func Brief(c Close) string {
	if len(c.Files) == 0 {
		return fmt.Sprintf("no session files%s: there is nothing to read\n", c.scope())
	}
	files := "- " + strings.Join(c.Files, "\n- ")
	return strings.NewReplacer("{owner}", c.Owner, "{scope}", c.scope(), "{files}", files).Replace(brief)
}

// brief is written for the fresh agent, which knows nothing of the talk.
const brief = `# Closing read

You are a fresh reader, sent to read this project's design record against the talk it came from. You weren't in the talk, so go by what is written. {owner} is the owner; Claude talked with {owner} and kept the record.

## Read
Each session file{scope}, whole:
{files}

Then the record: .ledger/product.md and .ledger/now.md; ` + "`ledger overview`" + `; ` + "`ledger area NAME`" + ` and ` + "`ledger show ID`" + ` for what the files touch; ` + "`ledger search WORDS`" + ` to find an entry by its words.

## Look for
- Said and settled in the talk, but never recorded: a decision with no entry, or an answer {owner} gave that never landed.
- An entry that misstates or overstates what was said: a detail no one discussed, a pushback of {owner}'s softened, a point still being thought through recorded as a decision.
- A decision recorded as {owner}'s that was Claude's: Claude proposed it and {owner} took it as it stood, or {owner} never agreed it, which makes it Claude's call.
- A question left open that the talk answered or dropped.
- product.md out of step with the record: a point missing a decision, saying more than its entries, or citing what is no longer in force.

## Return
Each finding, on its own:
- where it was said: the session file's path and the section's heading, as sessions/<year>/<month>/<day>-<person id>.md#<section>;
- the entry it concerns, by id, or "no entry";
- what is wrong, and what the record should say instead, or that the entry should be withdrawn.

If you find nothing, say so. Write nothing yourself: no ` + "`ledger add`" + `, and no edit to any file. The session that sent you records what you find.
`
