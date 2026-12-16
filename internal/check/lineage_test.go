package check

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/record"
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

// holding is a lineage of these refs, with no clash being mended.
func holding(refs ...ref) lineage { return lineage{refs: refs} }

// mainKept is what a check says of the default branch's text not kept.
const mainKept = "changes what origin/main holds: the log is only ever added to: a line committed never changes or goes; put origin/main's text back"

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

	want := []Finding{{File: logPath, Line: 1, Text: mainKept}}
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

func TestKeepsHoldsTheDefaultBranchsTextByItsLinesInOrder(t *testing.T) {
	mainHolds := files(logPath, "one\ntwo\n", sessionPath, session)
	tests := []struct {
		name string
		now  fstest.MapFS
		want []Finding
	}{
		{"its lines, with others after", files(logPath, "one\ntwo\nthree\n", sessionPath, session+"More.\n"), nil},
		{"its lines, with others among them", files(logPath, "one\nmine\ntwo\n", sessionPath, "Mine.\n"+session), nil},
		{"its lines out of order", files(logPath, "two\none\n", sessionPath, session), []Finding{{File: logPath, Line: 2, Text: mainKept}}},
		{"a line of it changed", files(logPath, "one\nmine\n2\n", sessionPath, session), []Finding{{File: logPath, Line: 2, Text: mainKept}}},
		{"a line of a session file gone", files(logPath, "one\ntwo\n", sessionPath, "# 1 Dec 2026\n\nTalk.\n"), []Finding{{File: sessionPath, Line: 3,
			Text: "changes what origin/main holds: a session file is only ever added to: a line committed never changes or goes; put origin/main's text back"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(tt.now, holding(onMain(mainHolds)), settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

// merging is a lineage of a merge under way: HEAD holding ours, the branch
// being merged theirs, and origin/main shared.
func merging(ours, theirs, shared fstest.MapFS) lineage {
	return holding(mergingHeadRef(ours), mergeRef(theirs), onMain(shared))
}

func TestKeepsPassesAMergeKeepingEachSidesLines(t *testing.T) {
	ours := files(logPath, "shared\nours\nours too\n", sessionPath, session+"Ours.\n")
	theirs := files(logPath, "shared\ntheirs\n", sessionPath, session+"Theirs.\n")
	tests := []struct {
		name string
		now  fstest.MapFS
	}{
		{"HEAD's lines first, as git's union rule puts them", files(logPath, "shared\nours\nours too\ntheirs\n", sessionPath, session+"Ours.\nTheirs.\n")},
		{"the merged branch's lines first", files(logPath, "shared\ntheirs\nours\nours too\n", sessionPath, session+"Theirs.\nOurs.\n")},
		{"each side's lines among the other's", files(logPath, "shared\nours\ntheirs\nours too\n", sessionPath, session+"Ours.\nTheirs.\n")},
		{"then added to", files(logPath, "shared\nours\nours too\ntheirs\nnext\n", sessionPath, session+"Ours.\nTheirs.\nNext.\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(tt.now, merging(ours, theirs, files(logPath, "shared\n", sessionPath, session)), settings.Settings{})

			if err != nil || len(got) != 0 {
				t.Errorf("keeps() = %+v, %v; want no problems", got, err)
			}
		})
	}
}

func TestKeepsRefusesAMergeThatDropsOrChangesASidesLine(t *testing.T) {
	const lines = "the log is only ever added to: a line committed never changes or goes"
	ours, theirs := files(logPath, "shared\nours\n"), files(logPath, "shared\ntheirs\n")
	tests := []struct {
		name string
		now  fstest.MapFS
		want []Finding
	}{
		{"the merged branch's lines dropped", files(logPath, "shared\nours\n"), []Finding{
			{File: logPath, Line: 2, Text: "changes what the branch being merged holds: " + lines + "; put the merged branch's text back"},
		}},
		{"HEAD's lines dropped", files(logPath, "shared\ntheirs\n"), []Finding{
			{File: logPath, Line: 2, Text: "changes what HEAD holds: " + lines + "; put HEAD's text back"},
		}},
		{"a line of the merged branch's changed", files(logPath, "shared\nours\ntheirs, changed\n"), []Finding{
			{File: logPath, Line: 2, Text: "changes what the branch being merged holds: " + lines + "; put the merged branch's text back"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(tt.now, merging(ours, theirs, files(logPath, "shared\n")), settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

func TestKeepsHoldsALogMendingAClashToTheDefaultBranchAlone(t *testing.T) {
	ours := files(logPath, "shared\nD7k2mx ours\n", sessionPath, session)
	theirs := files(logPath, "shared\nD7k2mx theirs\nrelies on D7k2mx\n", sessionPath, session)
	l := merging(ours, theirs, files(logPath, "shared\n", sessionPath, session))
	l.mending = true
	tests := []struct {
		name string
		now  fstest.MapFS
		want []Finding
	}{
		{"the merged branch's entry and its mention given a new id", files(logPath, "shared\nD7k2mx ours\nD8abcd theirs\nrelies on D8abcd\n", sessionPath, session), nil},
		{"the default branch's line changed", files(logPath, "changed\nD7k2mx ours\nD8abcd theirs\n", sessionPath, session), []Finding{
			{File: logPath, Line: 1, Text: mainKept},
		}},
		{"a session file changed too", files(logPath, "shared\nD7k2mx ours\nD8abcd theirs\n", sessionPath, "# Rewritten\n"), []Finding{
			{File: sessionPath, Line: 1, Text: "changes what HEAD holds: a session file is only ever added to: a line committed never changes or goes; put HEAD's text back"},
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

func TestClashingFindsTwoEntriesWithOneIDAcrossTheSidesOfAMerge(t *testing.T) {
	shared := dec("D1")
	tests := []struct {
		name string
		refs []ref
		want bool
	}{
		{"HEAD alone, each id once", []ref{head(files(logPath, shared+dec("D7k2mx")))}, false},
		{"HEAD alone, two entries with one id", []ref{head(files(logPath, shared+dec("D7k2mx")+dec("D7k2mx", "title", q("again"))))}, true},
		{"a merge, each side its own ids", []ref{
			mergingHeadRef(files(logPath, shared+dec("D7k2mx"))), mergeRef(files(logPath, shared+dec("D8abcd"))),
		}, false},
		{"a merge, each side holding one line", []ref{
			mergingHeadRef(files(logPath, shared+dec("D7k2mx"))), mergeRef(files(logPath, shared+dec("D7k2mx"))),
		}, false},
		{"a merge, each side giving its own entry one id", []ref{
			mergingHeadRef(files(logPath, shared+dec("D7k2mx"))), mergeRef(files(logPath, shared+dec("D7k2mx", "title", q("theirs")))),
		}, true},
		{"a log that doesn't parse", []ref{head(files(logPath, "nope\n"))}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := clashing(tt.refs, record.DefaultKinds())

			if err != nil || got != tt.want {
				t.Errorf("clashing() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestHeldLinesAreThoseARefHoldsWhereverTheyAre(t *testing.T) {
	l := merging(files(logPath, "shared\nours\n"), files(logPath, "shared\ntheirs\n"), files(logPath, "shared\n"))

	got, err := heldLines(files(logPath, "shared\nmine\nours\ntheirs\nmine too\n"), l)

	if want := map[int]bool{1: true, 3: true, 4: true}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("heldLines() = %v, %v; want %v", got, err, want)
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
