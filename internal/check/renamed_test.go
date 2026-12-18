package check

import (
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

// renamesLog is git's search of the history code ends for renames.
const renamesLog = "log -M --diff-filter=RD --name-status --no-relative --no-color -z --format= --end-of-options " + code + " --"

// judgeRenamed is what judge reports of the log of a commit, code, whose
// D1 cites ../notes.md, which the commit lacks, git searching its history
// for renames as fake answers.
func judgeRenamed(t *testing.T, fake *gittest.Runner) []Finding {
	t.Helper()
	v := inCommitOf(newProject(t, plainSettings), ledgerTree([]string{dec("D1", "evidence", `["../notes.md"]`)}), fake)
	v.tip = code
	j, err := judge(t.Context(), v)
	if err != nil {
		t.Fatalf("judge() error = %v", err)
	}
	return j.reports
}

func TestJudgeNamesWhereGitSawMissingEvidenceRenamed(t *testing.T) {
	got := judgeRenamed(t, gittest.New().Stdout(renamesLog, "R100\x00notes.md\x00docs/notes.md\x00"))

	want := []Finding{{File: logPath, Line: 1, Text: "evidence ../notes.md is not in this commit; git saw it renamed to ../docs/notes.md: " +
		"if it moved there, record the move, with said as the heading of today's session file where the move is talked of: " +
		`ledger add {"type":"moved","by":"Claude","said":"<heading>","path":"../notes.md","to":"../docs/notes.md"}`}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() reports %+v, want %+v", got, want)
	}
}

// git can fail to search, as a clone without its blobs does offline: the
// hint goes, and the plain report stands, never failing the check.
func TestJudgeKeepsThePlainReportWhereGitFailsToSearchForRenames(t *testing.T) {
	fake := gittest.New().Seed(renamesLog, git.Result{Stderr: []byte("fatal: unable to read 1bfe740\n")}, &gittest.ExitError{Code: 128})

	got := judgeRenamed(t, fake)

	want := []Finding{{File: logPath, Line: 1, Text: "evidence ../notes.md is not in this commit"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() reports %+v, want %+v", got, want)
	}
}
