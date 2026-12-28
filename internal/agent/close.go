package agent

import (
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// Close is what a closing read covers: the session files to read, and which
// of them they are.
type Close struct {
	Files []File // oldest first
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

// File is a session file the closing read covers: its path from the
// repository's root, and the name of the person whose talk it holds.
type File struct {
	Path   string
	Person string
}

// Brief is what a fresh agent is sent to do the closing read with: what to
// read, what to look for, and what to return, writing nothing itself.
func Brief(c Close) string {
	if len(c.Files) == 0 {
		return fmt.Sprintf("no session files%s: there is nothing to read\n", c.scope())
	}
	files := make([]string, len(c.Files))
	for i, f := range c.Files {
		files[i] = fmt.Sprintf("- %s (%s)", f.Path, f.Person)
	}
	return strings.NewReplacer("{scope}", c.scope(), "{files}", strings.Join(files, "\n")).Replace(brief)
}

// brief is written for the fresh agent, which knows nothing of the talk.
const brief = `# Closing read

You are a fresh reader, sent to read this project's design record against the talk it came from. You weren't in the talk, so go by what is written. Each session file is one person's day of talk with Claude, who kept the record as they talked. The project has no owner: its people are equals.

## Read
Each session file{scope}, whole, with the person whose talk it holds:
{files}

An entry may say it settled in another person's file, as when one person records what another said: ` + "`ledger show ID`" + ` prints the file and heading each entry names.

Then the conversations themselves, where this machine has them. A session file is Claude's account of the talk, and a conversation holds the person's own words. Claude Code keeps each conversation as a JSON Lines file under ~/.claude/projects, or under projects in the folder CLAUDE_CONFIG_DIR names, in a folder named after the path it was started in. Look first in the one named after this repository's path. Where a section's conversation isn't there, search the others for the section's heading. A file can run to hundreds of megabytes, so never read one whole: pull out the person's own messages on the session files' days with a script. Include the ones sent while Claude was working, which are stored apart from the rest. Skip the summaries Claude Code writes when it compacts a conversation, which are stored as if the person sent them. The times are UTC, and a session file's day is the person's own, so allow for the difference. Quote no more of a message than a finding needs. Where this machine has none of them, go by the session files and say so.

Then the record: .ledger/product.md and .ledger/now.md; ` + "`ledger overview`" + `; ` + "`ledger area NAME`" + ` and ` + "`ledger show ID`" + ` for what the files touch; ` + "`ledger search WORDS`" + ` to find an entry by its words.

## Look for
Judge what was settled by how the talk went. Agreement that hedges is a lean, not a decision. While the talk was shaping something new, a plain yes to a proposal, Claude's included, was no decision until the person said it was decided, or said yes to an offer to lock it in. On a small change to something that exists, a plain yes settled it.

- Said and settled in the talk, but never recorded: a decision with no entry, or an answer a person gave that never landed.
- Agreed while the talk was shaping something new, by a plain yes or in the person's own words, and neither recorded nor offered since to lock in. Read the later session files and the specs before you say so: a point a signed-off spec holds is covered. Leave out talk the person framed as exploring, or as a first pass, and hasn't moved on from. Give the latest agreement on the point. The session offers it to the person, and doesn't record it as it stands.
- Said by the person, and missing from the session file or told differently there.
- An entry that misstates or overstates what was said: a detail no one discussed, a pushback softened, a point still being thought through recorded as a decision.
- A decision recorded as a person's that was Claude's: Claude proposed it and the person took it as it stood, or no one agreed it, which makes it Claude's call.
- An entry by someone other than the person who said it in the talk, Claude's entries aside.
- A question left open that the talk answered or dropped.
- Entries in force that contradict each other, or that later talk or a later entry overtook, with nothing naming it. Say which is the later, and what was said.
- product.md out of step with the record: a point missing a decision, saying more than its entries, or citing what is no longer in force.

Where a list follows this brief, it is what the session means to offer on one thread. The person has moved on from that thread or asked to lock it in, so leave none of it out as exploring. Check each point on it, say what it has wrong and what it misses, and keep what you find on other threads apart.

## Return
Each finding, on its own:
- where it was said: the session file's path and the section's heading, as .ledger/sessions/<year>/<month>/<day>-<person id>.md#<section>; for a point no session file holds, the conversation's file and the time;
- the entry it concerns, by id, or "no entry";
- whether the person's own messages confirm it, contradict it, or weren't there to read;
- what is wrong, and what the record should say instead, or that the entry should be withdrawn.

Put first what bears on work under way, which .ledger/now.md names.

If you find nothing, say so. Write nothing yourself: no ` + "`ledger add`" + `, and no edit to any file. The session that sent you records what you find, or offers it to the person.
`
