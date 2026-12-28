package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/agent"
)

// startBudget is the most bytes the session-start hook prints. Claude Code
// shows Claude only the first 2,000 characters of a hook's output past
// 10,000, counted in UTF-16 units (F6dxjw). A text's bytes are never fewer
// than its UTF-16 units, so this keeps under the cap with room to spare.
const startBudget = 8000

// cutSummary ends a summary cut to fit the session-start hook.
const cutSummary = "ledger agent prints the rest of the summary, cut here to fit this hook\n"

// writeStart prints what the session-start hook shows Claude, as
// readBriefing reads it, in startBudget bytes at most: the summary, then
// what is kept after it, and, where the practice follows, its opening and
// the line sending Claude to ledger agent for the rest. The summary lists
// fewer of each list until it fits, and past that is cut at a line; the
// rest is never cut. Its error is a folder not set up for Ledger, or a
// failure to ask git or to write.
func writeStart(ctx context.Context, deps Deps) error {
	b, err := readBriefing(ctx, deps)
	if err != nil {
		return err
	}
	var rest strings.Builder
	out := &lines{w: &rest}
	b.kept(out)
	if b.practice {
		out.say("")
		out.say("%s", strings.TrimSuffix(agent.Opening(b.me.spoken()), "\n"))
	}
	_, err = fmt.Fprint(deps.Out, fitSummary(b.summary, startBudget-rest.Len())+rest.String())
	return err
}

// fitSummary is summary in room bytes at most: listing the first
// firstListed of each list, or fewer, stepping down to none, until it fits;
// or, where even none doesn't, cut after its last whole line that leaves
// room to say so.
func fitSummary(summary func(out *lines, first int), room int) string {
	var text string
	for _, first := range []int{firstListed, 5, 3, 1, 0} {
		if text = summaryText(summary, first); len(text) <= room {
			return text
		}
	}
	// text runs past room, so text[:room] is in range.
	room = max(room-len(cutSummary), 0)
	return text[:strings.LastIndexByte(text[:room], '\n')+1] + cutSummary
}

// summaryText is summary written listing the first of each list.
func summaryText(summary func(out *lines, first int), first int) string {
	var b strings.Builder
	summary(&lines{w: &b}, first)
	return b.String()
}
