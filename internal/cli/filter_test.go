package cli_test

import (
	"fmt"
	"strings"
	"testing"
)

// packets is git's pkt-line framing of lines, each a text packet, then a
// flush.
func packets(lines ...string) string {
	var out strings.Builder
	for _, line := range lines {
		fmt.Fprintf(&out, "%04x%s\n", len(line)+5, line)
	}
	return out.String() + "0000"
}

func TestFilterKeepsGitsStdoutToTheProtocolAndSaysWhyItRefusesOnStderr(t *testing.T) {
	l := newLedger(t)
	git := packets("git-filter-client", "version=2") + packets("capability=clean", "capability=smudge") +
		packets("command=clean", "pathname=.ledger/now.md") + packets("a plain line")

	code, stdout, stderr := l.run(t.Context(), git, "filter")

	wantOut := packets("git-filter-server", "version=2") + packets("capability=clean", "capability=smudge") + packets("status=error")
	wantErr := "ledger: can't store .ledger/now.md: the record is locked on this machine, so no plain line can be stored\n" +
		"fix: ask someone who can read the record to give your key access; ledger key list prints its public key\n"
	if code != 0 || stdout != wantOut || stderr != wantErr {
		t.Errorf("ledger filter with no key, cleaning a plain line = %d, stdout %q, stderr %q; want 0, %q and %q", code, stdout, stderr, wantOut, wantErr)
	}
}
