package check

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/settings"
)

const (
	logPath     = ".ledger/record.jsonl"
	sessionPath = ".ledger/sessions/2026-12-01.md"
	historyPath = ".ledger/history/old.md"
	session     = "# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n"
)

// frozenHistory are settings freezing .ledger/history/.
func frozenHistory() settings.Settings {
	return settings.Settings{Frozen: []string{".ledger/history/"}}
}

// files is a tree holding these files, each a path then its text.
func files(kv ...string) fstest.MapFS {
	tree := fstest.MapFS{}
	for i := 0; i+1 < len(kv); i += 2 {
		tree[kv[i]] = &fstest.MapFile{Data: []byte(kv[i+1])}
	}
	return tree
}

func head(tree fstest.MapFS) ref { return headRef(tree) }

func onMain(tree fstest.MapFS) ref { return defaultRef(tree, "origin/main") }

// holding is a lineage of these refs, with nothing renumbered.
func holding(refs ...ref) lineage { return lineage{refs: refs} }

func TestKeepsPassesWhatOnlyAddsAtTheEnd(t *testing.T) {
	tests := []struct {
		name string
		now  fstest.MapFS
	}{
		{"the same text", files(logPath, "one\n", sessionPath, session, historyPath, "# Old\n")},
		{"text added at the end of the log and a session file", files(logPath, "one\ntwo\n", sessionPath, session+"\n## Later\n", historyPath, "# Old\n")},
		{"a new session file and a new frozen file", files(logPath, "one\n", sessionPath, session, historyPath, "# Old\n",
			".ledger/sessions/2026-12-02.md", "# 2 Dec\n", ".ledger/history/new.md", "# New\n")},
	}
	committed := files(logPath, "one\n", sessionPath, session, historyPath, "# Old\n")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(tt.now, holding(head(committed)), frozenHistory())

			if err != nil || len(got) != 0 {
				t.Errorf("keeps() = %+v, %v; want no problems", got, err)
			}
		})
	}
}

func TestKeepsRefusesCommittedTextChangedOrRemoved(t *testing.T) {
	committed := files(logPath, "one\ntwo\n", sessionPath, session, historyPath, "# Old\n")
	tests := []struct {
		name string
		now  fstest.MapFS
		want Finding
	}{
		{
			"a log line changed",
			files(logPath, "one\n2\n", sessionPath, session, historyPath, "# Old\n"),
			Finding{File: logPath, Line: 2, Text: "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"},
		},
		{
			"a log line removed",
			files(logPath, "two\n", sessionPath, session, historyPath, "# Old\n"),
			Finding{File: logPath, Line: 1, Text: "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"},
		},
		{
			"the log removed",
			files(sessionPath, session, historyPath, "# Old\n"),
			Finding{File: logPath, Text: "removed, though HEAD holds it: the log is only ever added to, at its end"},
		},
		{
			"a session file's text changed",
			files(logPath, "one\ntwo\n", sessionPath, "# 1 Dec 2026\n\n## The iPad key\n\nOther talk.\n", historyPath, "# Old\n"),
			Finding{File: sessionPath, Line: 5, Text: "changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back"},
		},
		{
			"a session file's text slipped in before its end",
			files(logPath, "one\ntwo\n", sessionPath, "# 1 Dec 2026\n\n## The iPad key\n\nSlipped in.\nTalk.\n", historyPath, "# Old\n"),
			Finding{File: sessionPath, Line: 5, Text: "changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back"},
		},
		{
			"a session file cut short",
			files(logPath, "one\ntwo\n", sessionPath, "# 1 Dec 2026\n", historyPath, "# Old\n"),
			Finding{File: sessionPath, Line: 2, Text: "changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back"},
		},
		{
			"a session file removed",
			files(logPath, "one\ntwo\n", historyPath, "# Old\n"),
			Finding{File: sessionPath, Text: "removed, though HEAD holds it: a session file is only ever added to, at its end"},
		},
		{
			"a frozen file added to",
			files(logPath, "one\ntwo\n", sessionPath, session, historyPath, "# Old\nMore.\n"),
			Finding{File: historyPath, Line: 2, Text: "changes what HEAD holds: a frozen file never changes once committed; put HEAD's text back"},
		},
		{
			"a frozen file removed",
			files(logPath, "one\ntwo\n", sessionPath, session),
			Finding{File: historyPath, Text: "removed, though HEAD holds it: a frozen file never changes once committed"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(tt.now, holding(head(committed)), frozenHistory())

			if want := []Finding{tt.want}; err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, want)
			}
		})
	}
}

func TestKeepsHoldsTheSubjectToTheDefaultBranchToo(t *testing.T) {
	mainHolds := files(logPath, "shared\n")
	brokenInHEAD := files(logPath, "changed\n")

	got, err := keeps(files(logPath, "changed\nmore\n"), holding(head(brokenInHEAD), onMain(mainHolds)), settings.Settings{})

	want := []Finding{{File: logPath, Line: 1, Text: "changes what origin/main holds: the log is only ever added to, at its end; put origin/main's text back"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("keeps() of a commit that skipped the hook = %+v, %v;\nwant %+v", got, err, want)
	}
}

func TestKeepsLetsAFilePutBackToTheDefaultBranchsTextPassAHEADThatBrokeIt(t *testing.T) {
	tests := []struct {
		name string
		now  fstest.MapFS
	}{
		{"put back", files(logPath, "shared\n")},
		{"put back, then added to", files(logPath, "shared\nnext\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := holding(head(files(logPath, "changed\n")), onMain(files(logPath, "shared\n")))

			got, err := keeps(tt.now, l, settings.Settings{})

			if err != nil || len(got) != 0 {
				t.Errorf("keeps() = %+v, %v; want no problems", got, err)
			}
		})
	}
}

func TestKeepsHoldsAFileTheDefaultBranchLacksToHEAD(t *testing.T) {
	l := holding(head(files(logPath, "shared\n", sessionPath, session)), onMain(files(logPath, "shared\n")))

	got, err := keeps(files(logPath, "shared\n", sessionPath, "# Rewritten\n"), l, settings.Settings{})

	want := []Finding{{File: sessionPath, Line: 1, Text: "changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, want)
	}
}

func TestKeepsHoldsAMergeToTheBranchBeingMergedToo(t *testing.T) {
	const advice = "a design branch rebases onto origin/main, never merges: git merge --abort, then rebase"
	ours, theirs := files(logPath, "shared\nours\n"), files(logPath, "shared\ntheirs\n")
	tests := []struct {
		name string
		now  fstest.MapFS
		want []Finding
	}{
		{"its lines dropped", files(logPath, "shared\nours\n"), []Finding{
			{File: logPath, Line: 2, Text: "changes what the branch being merged holds: the log is only ever added to, at its end; " + advice},
		}},
		{"its lines first", files(logPath, "shared\ntheirs\nours\n"), []Finding{
			{File: logPath, Line: 2, Text: "changes what HEAD holds: the log is only ever added to, at its end; " + advice},
		}},
		{"HEAD's lines dropped, as a file put back would be", files(logPath, "shared\ntheirs\n"), []Finding{
			{File: logPath, Line: 2, Text: "changes what HEAD holds: the log is only ever added to, at its end; " + advice},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := holding(mergingHeadRef(ours, "origin/main"), mergeRef(theirs, "origin/main"), onMain(files(logPath, "shared\n")))

			got, err := keeps(tt.now, l, settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

func TestKeepsHoldsAMergeWhereGitNamesNoDefaultBranch(t *testing.T) {
	ours, theirs := files(logPath, "shared\nours\n"), files(logPath, "shared\ntheirs\n")
	l := holding(mergingHeadRef(ours, ""), mergeRef(theirs, ""))

	got, err := keeps(files(logPath, "shared\nours\n"), l, settings.Settings{})

	want := []Finding{{File: logPath, Line: 2, Text: "changes what the branch being merged holds: the log is only ever added to, at its end; " +
		"a design branch rebases onto the default branch, never merges: git merge --abort, then rebase"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, want)
	}
}

func TestKeepsAcceptsHEADsLogAsRenumberMakesItAndNothingElse(t *testing.T) {
	l := holding(head(files(logPath, "main\nD2\n", sessionPath, session+"D2\n")))
	l.renumberedLog = text{data: []byte("main\nD3\n"), ok: true}
	const sessionChanged = "changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back"
	tests := []struct {
		name string
		now  fstest.MapFS
		want []Finding
	}{
		{"the log renumbered", files(logPath, "main\nD3\n", sessionPath, session+"D2\n"), nil},
		{"the log renumbered, then added to", files(logPath, "main\nD3\nD4\n", sessionPath, session+"D2\nmore\n"), nil},
		{"the log changed some other way", files(logPath, "main\nD9\n", sessionPath, session+"D2\n"), []Finding{
			{File: logPath, Line: 2, Text: "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"},
		}},
		{"a session file renumbered by hand", files(logPath, "main\nD3\n", sessionPath, session+"D3\n"), []Finding{
			{File: sessionPath, Line: 6, Text: sessionChanged},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(tt.now, l, settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

func TestKeepsLetsALastLineWithNoLineBreakBeFollowedButNotExtended(t *testing.T) {
	committed := files(logPath, "", sessionPath, "# 1 Dec\n\nTalk")
	tests := []struct {
		name string
		now  string
		want []Finding
	}{
		{"as it was", "# 1 Dec\n\nTalk", nil},
		{"followed by a line", "# 1 Dec\n\nTalk\nMore.\n", nil},
		{"its last line extended", "# 1 Dec\n\nTalk more.\n", []Finding{
			{File: sessionPath, Line: 3, Text: "changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(files(logPath, "", sessionPath, tt.now), holding(head(committed)), settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

func TestKeepsNamesTheLogFirstThenEachFileByPath(t *testing.T) {
	committed := files(logPath, "one\n", ".ledger/sessions/2026-12-02.md", "b\n", sessionPath, "a\n")

	got, err := keeps(files(), holding(head(committed)), settings.Settings{})

	var order []string
	for _, f := range got {
		order = append(order, f.File)
	}
	if want := []string{logPath, sessionPath, ".ledger/sessions/2026-12-02.md"}; err != nil || !reflect.DeepEqual(order, want) {
		t.Errorf("keeps() names %q, %v; want %q", order, err, want)
	}
}

func TestKeepsIgnoresFilesThatAreNeitherTheRecordsNorFrozen(t *testing.T) {
	committed := files(".ledger/product.md", "# Product\n", ".ledger/sessions/notes.txt", "x\n", "README.md", "x\n")

	got, err := keeps(files(), holding(head(committed)), settings.Settings{})

	if err != nil || len(got) != 0 {
		t.Errorf("keeps() of pages and other files removed = %+v, %v; want no problems", got, err)
	}
}
