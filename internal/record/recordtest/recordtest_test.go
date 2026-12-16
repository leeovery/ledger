package recordtest_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/record/recordtest"
)

func TestNumberedGivesTheNumberPastTheHighestOfItsKind(t *testing.T) {
	var log strings.Builder
	for _, id := range append(numbers("D", 150), "D7k2mx") {
		log.WriteString(`{"type":"decision","id":"` + id + `","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#a","area":"a","title":"t","text":"x"}` + "\n")
	}
	log.WriteString(`{"type":"question","id":"Q4","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#a","area":"a","text":"t"}` + "\n")
	path := filepath.Join(t.TempDir(), record.LogFile)
	if err := os.WriteFile(path, []byte(log.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	source := recordtest.Numbered(t, path)

	if got := []record.ID{source("D"), source("Q"), source("F")}; got[0] != "D151" || got[1] != "Q5" || got[2] != "F1" {
		t.Errorf("Numbered() after D1 to D150, D7k2mx and Q4 gave D, Q and F %v; want D151, Q5 and F1", got)
	}
}

func TestNumberedGivesTheFirstWhereThereIsNoLog(t *testing.T) {
	source := recordtest.Numbered(t, filepath.Join(t.TempDir(), record.LogFile))

	if got := source("D"); got != "D1" {
		t.Errorf("Numbered() with no log = %s, want D1", got)
	}
}

// numbers are the numbered ids of prefix p from 1 to n.
func numbers(p string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = p + strconv.Itoa(i+1)
	}
	return out
}

func TestDrawnGivesEachKindItsOwnIdsInTurn(t *testing.T) {
	source := recordtest.Drawn(t, "D7k2mx", "Q3vb8n", "D4hq9r")

	if got := []record.ID{source("D"), source("Q"), source("D")}; got[0] != "D7k2mx" || got[1] != "Q3vb8n" || got[2] != "D4hq9r" {
		t.Errorf("Drawn(D7k2mx, Q3vb8n, D4hq9r) gave D, Q and D %v; want them in turn", got)
	}
}
