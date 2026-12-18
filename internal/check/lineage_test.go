package check

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

const (
	logPath     = ".ledger/record.jsonl"
	sessionPath = ".ledger/sessions/2026/12/01-p4tq8n.md"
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

// holding is a lineage of these refs, with no line free to change.
func holding(refs ...ref) lineage { return lineage{refs: refs, sc: record.DefaultKinds().Scanner()} }

const (
	// lines is what a check says the log keeps of a ref other than HEAD
	// with no merge under way.
	lines = "the log is only ever added to: a line committed never changes or goes"
	// mainKept is what a check says of the default branch's text not kept.
	mainKept = "changes what origin/main holds: " + lines + "; put origin/main's text back"
)

func TestKeepsPassesWhatOnlyAddsAtTheEnd(t *testing.T) {
	tests := []struct {
		name string
		now  fstest.MapFS
	}{
		{"the same text", files(logPath, "one\n", sessionPath, session, historyPath, "# Old\n")},
		{"text added at the end of the log and a session file", files(logPath, "one\ntwo\n", sessionPath, session+"\n## Later\n", historyPath, "# Old\n")},
		{"a new session file and a new frozen file", files(logPath, "one\n", sessionPath, session, historyPath, "# Old\n",
			".ledger/sessions/2026/12/02-p4tq8n.md", "# 2 Dec\n", ".ledger/history/new.md", "# New\n")},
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
			Finding{File: historyPath, Line: 2, Text: "changes what HEAD holds: a frozen file never changes once committed; put HEAD's text back" +
				"; to change it on purpose, with the person's go, see ledger agent"},
		},
		{
			"a frozen file removed",
			files(logPath, "one\ntwo\n", sessionPath, session),
			Finding{File: historyPath, Text: "removed, though HEAD holds it: a frozen file never changes once committed" +
				"; to change it on purpose, with the person's go, see ledger agent"},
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

// mending is l with what a mend of a clash may change, as mendOf gives it.
func mending(t *testing.T, l lineage) lineage {
	t.Helper()
	m, err := mendOf(l.refs, record.DefaultKinds(), l.sc)
	if err != nil {
		t.Fatal(err)
	}
	l.mend = m
	return l
}

// heldByDefault is rf, marked as the default branch holding it.
func heldByDefault(rf ref) ref {
	rf.onDefault = true
	return rf
}

func TestKeepsLetsAMendChangeOnlyTheLinesOfTheEntryTheDefaultBranchDoesntHold(t *testing.T) {
	shared, other := dec("D1"), dec("D9mnpq", "title", q("the branch's other"))
	mains, branchs := dec("D7k2mx", "title", q("main's")), dec("D7k2mx", "title", q("the branch's"))
	relies := dec("D8abcd", "title", q("relies"), "relies_on", `["D7k2mx"]`)
	mended, reliesMended := dec("D3pqrs", "title", q("the branch's")), dec("D8abcd", "title", q("relies"), "relies_on", `["D3pqrs"]`)
	mainHolds, branchHolds := files(logPath, shared+mains), files(logPath, shared+other+branchs+relies)
	note := entry("note", "date", q("2026-12-01"), "by", q(lee), "said", said, "id", q("D1"), "text", q("Sam says refunds pro-rate."))
	notedHolds := files(logPath, shared+branchs+note)
	headKept := "changes what HEAD holds: " + lines + "; put HEAD's text back"
	tests := []struct {
		name string
		l    lineage
		now  string
		want []Finding
	}{
		{"merging main into the branch, the branch's entry and its mention mended",
			holding(mergingHeadRef(branchHolds), heldByDefault(mergeRef(mainHolds)), onMain(files(logPath, shared))),
			shared + other + mended + reliesMended + mains, nil},
		{"merging main into the branch, a line of the branch's own changed too",
			holding(mergingHeadRef(branchHolds), heldByDefault(mergeRef(mainHolds)), onMain(files(logPath, shared))),
			shared + strings.Replace(other, "other", "rewritten", 1) + mended + reliesMended + mains,
			[]Finding{{File: logPath, Line: 2, Text: headKept}}},
		{"merging main into the branch, a line of the branch's own after the mend changed too, named",
			holding(mergingHeadRef(files(logPath, shared+branchs+other)), heldByDefault(mergeRef(mainHolds)), onMain(files(logPath, shared))),
			shared + mended + strings.Replace(other, "other", "rewritten", 1) + mains,
			[]Finding{{File: logPath, Line: 3, Text: headKept}}},
		{"merging main into the branch, the entry's mention taken out, not renamed",
			holding(mergingHeadRef(branchHolds), heldByDefault(mergeRef(mainHolds)), onMain(files(logPath, shared))),
			shared + other + mended + mains,
			[]Finding{{File: logPath, Line: 4, Text: headKept}}},
		{"merging main into the branch, the entry renamed and retitled",
			holding(mergingHeadRef(branchHolds), heldByDefault(mergeRef(mainHolds)), onMain(files(logPath, shared))),
			shared + other + dec("D3pqrs", "title", q("retitled")) + reliesMended + mains,
			[]Finding{{File: logPath, Line: 3, Text: headKept}}},
		{"merging main into the branch, a note on D1 rewritten while D7k2mx clashes",
			holding(mergingHeadRef(notedHolds), heldByDefault(mergeRef(mainHolds)), onMain(files(logPath, shared))),
			shared + mended + strings.Replace(note, "refunds pro-rate", "refunds never pro-rate", 1) + mains,
			[]Finding{{File: logPath, Line: 3, Text: headKept}}},
		{"merging main into the branch, a note on D1 moved to the mended id while D7k2mx clashes",
			holding(mergingHeadRef(notedHolds), heldByDefault(mergeRef(mainHolds)), onMain(files(logPath, shared))),
			shared + mended + strings.Replace(note, `"id":"D1"`, `"id":"D3pqrs"`, 1) + mains,
			[]Finding{{File: logPath, Line: 3, Text: headKept}}},
		{"merging the branch into main, with no remote, the branch's entry mended",
			holding(heldByDefault(mergingHeadRef(mainHolds)), mergeRef(branchHolds)),
			shared + mains + other + mended + reliesMended, nil},
		{"merging the branch into main, with no remote, main's entry changed instead",
			holding(heldByDefault(mergingHeadRef(mainHolds)), mergeRef(branchHolds)),
			shared + dec("D3pqrs", "title", q("main's")) + other + branchs + relies,
			[]Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: " + lines + "; put HEAD's text back"}}},
		{"on main after a pull, its own entry mended",
			holding(head(files(logPath, shared+mains+branchs)), onMain(files(logPath, shared+mains))),
			shared + mains + mended, nil},
		{"on main after a pull, its own entry taken out, not renamed",
			holding(head(files(logPath, shared+mains+branchs)), onMain(files(logPath, shared+mains))),
			shared + mains,
			[]Finding{{File: logPath, Line: 3, Text: "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"}}},
		{"on main after a pull, its own entry mended and an older line of its own taken out",
			holding(head(files(logPath, shared+other+mains+branchs)), onMain(files(logPath, shared+mains))),
			shared + mains + mended,
			[]Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(files(logPath, tt.now), mending(t, tt.l), settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

// mendingAt is l, mended as lineageOf mends a subject at format.
func mendingAt(t *testing.T, l lineage, format int) lineage {
	t.Helper()
	l = mending(t, l)
	l.mend.apart = l.mend.rewrittenApart(format, record.DefaultKinds())
	return l
}

// Two branches that each ran format 9's migration rewrote a note two ways:
// the branch's line may go where the log keeps the default branch's in its
// place, and no other.
func TestKeepsLetsABranchsLineGoWhereTheLogKeepsItsEntryRewrittenOtherwise(t *testing.T) {
	shared := dec("D2")
	note := func(commit string) string {
		return change("note", "id", q("D2"), "text", q("Built."), "commits", `["`+strings.Repeat(commit, 40)+`"]`)
	}
	mains, branchs := note("1"), note("2")
	merging := holding(mergingHeadRef(files(logPath, shared+branchs)), heldByDefault(mergeRef(files(logPath, shared+mains))))
	merged := holding(head(files(logPath, shared+branchs+mains)), onMain(files(logPath, shared+mains)))
	tests := []struct {
		name   string
		l      lineage
		format int
		now    string
		want   []Finding
	}{
		{"merging main in, the branch's line gone", merging, 9, shared + mains, nil},
		{"merging main in, main's line gone", merging, 9, shared + branchs,
			[]Finding{{File: logPath, Line: 2, Text: "changes what the branch being merged holds: " + lines + "; put the merged branch's text back"}}},
		{"merging main in, both gone", merging, 9, shared,
			[]Finding{{File: logPath, Line: 1, Text: "changes what HEAD holds: " + lines + "; put HEAD's text back"}}},
		{"main merged in, the branch's line gone after", merged, 9, shared + mains, nil},
		{"main merged in, the branch's line moved after main's", merged, 9, shared + mains + branchs,
			[]Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"}}},
		{"merging main in, before format 9", merging, 8, shared + mains,
			[]Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: " + lines + "; put HEAD's text back"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(files(logPath, tt.now), mendingAt(t, tt.l, tt.format), settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

func TestFreeLinesAreTheLinesOfTheEntryTheDefaultBranchDoesntHold(t *testing.T) {
	shared := dec("D1")
	mains, branchs := dec("D7k2mx", "title", q("main's")), dec("D7k2mx", "title", q("the branch's"))
	relies := dec("D8abcd", "title", q("relies"), "relies_on", `["D7k2mx"]`)
	bare := func(l string) string { return strings.TrimSuffix(l, "\n") }
	tests := []struct {
		name string
		refs []ref
		want []string
	}{
		{"no clash", []ref{head(files(logPath, shared+branchs)), onMain(files(logPath, shared+dec("D8abcd")))}, nil},
		{"the branch's entry and its mention, beside main's", []ref{
			mergingHeadRef(files(logPath, shared+branchs+relies)), heldByDefault(mergeRef(files(logPath, shared+mains))), onMain(files(logPath, shared)),
		}, []string{bare(branchs), bare(relies)}},
		{"no clash, a line mentioning an id another line makes", []ref{
			head(files(logPath, shared+relies)), onMain(files(logPath, shared+dec("D7k2mx"))),
		}, nil},
		{"a line the default branch holds, never", []ref{
			head(files(logPath, shared+mains+branchs)), onMain(files(logPath, shared+mains)),
		}, []string{bare(branchs)}},
		{"while D7k2mx clashes, a note on D1 the branch made, never", []ref{
			mergingHeadRef(files(logPath, shared+branchs+dec("D9mnpq", "relies_on", `["D1"]`))), heldByDefault(mergeRef(files(logPath, shared+mains))), onMain(files(logPath, shared)),
		}, []string{bare(branchs)}},
		{"two sides neither the default branch holds, both entries", []ref{
			mergingHeadRef(files(logPath, shared+branchs)), mergeRef(files(logPath, shared+mains)), onMain(files(logPath, shared)),
		}, []string{bare(branchs), bare(mains)}},
		{"a log that doesn't parse", []ref{head(files(logPath, shared+branchs)), onMain(files(logPath, "nope\n"+mains))}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mendOf(tt.refs, record.DefaultKinds(), record.DefaultKinds().Scanner())

			if free := slices.Sorted(maps.Keys(got.free)); err != nil || !slices.Equal(free, slices.Sorted(slices.Values(tt.want))) {
				t.Errorf("mendOf() frees %q, %v; want %q", free, err, tt.want)
			}
		})
	}
}

// TestKeepsHoldsEveryLineWhereNoIDClashes rewrites or drops a line that
// mentions an id another line makes, as a note, an answer or a decision
// relying on another does, with no two entries having one id.
func TestKeepsHoldsEveryLineWhereNoIDClashes(t *testing.T) {
	shared, mine := dec("D1"), dec("D8abcd")
	cites := entry("note", "date", q("2026-12-01"), "by", q(lee), "said", said, "id", q("D1"), "text", q("Sam says refunds pro-rate."))
	rewritten := strings.Replace(cites, "refunds pro-rate", "refunds never pro-rate", 1)
	headKept := "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"
	tests := []struct {
		name string
		l    lineage
		now  string
		want []Finding
	}{
		{"a branch's commit rewriting it", holding(head(files(logPath, shared+cites)), onMain(files(logPath, shared))),
			shared + rewritten, []Finding{{File: logPath, Line: 2, Text: headKept}}},
		{"a commit on main with no remote rewriting it", holding(head(files(logPath, shared+cites))),
			shared + rewritten, []Finding{{File: logPath, Line: 2, Text: headKept}}},
		{"a merge rewriting HEAD's", merging(files(logPath, shared+cites), files(logPath, shared+mine), files(logPath, shared)),
			shared + rewritten + mine, []Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: " + lines + "; put HEAD's text back"}}},
		{"a merge dropping the merged branch's", merging(files(logPath, shared+mine), files(logPath, shared+cites), files(logPath, shared)),
			shared + mine, []Finding{{File: logPath, Line: 2, Text: "changes what the branch being merged holds: " + lines + "; put the merged branch's text back"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(files(logPath, tt.now), mending(t, tt.l), settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

// TestKeepsRefusesACopyOfAHeldLineBeforeALineNamingItsID retags D1 to b,
// then back to a: the log reads a line at its first copy, so a copy of the
// second before the first would leave D1 in b.
func TestKeepsRefusesACopyOfAHeldLineBeforeALineNamingItsID(t *testing.T) {
	retag := func(area string) string {
		return entry("retag", "date", q("2026-12-01"), "by", q(lee), "ids", `["D1"]`, "area", q(area), "why", q("w"))
	}
	d1, toB, toA, other := dec("D1"), retag("b"), retag("a"), dec("D8abcd")
	tests := []struct {
		name, holds, now string
		want             []Finding
	}{
		{"a copy after its line", d1 + toB + toA, d1 + toB + toA + toB, nil},
		{"a copy before a line naming its id", d1 + toB + toA, d1 + toA + toB + toA, []Finding{{File: logPath, Line: 2, Text: mainKept}}},
		{"a copy before a line naming none of its ids", d1 + other + toB, d1 + toB + other + toB, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(files(logPath, tt.now), holding(onMain(files(logPath, tt.holds))), settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

func TestHeldLinesAreThoseARefHoldsWhereverTheyAre(t *testing.T) {
	l := merging(files(logPath, "shared\nours\n"), files(logPath, "shared\ntheirs\n"), files(logPath, "shared\n"))

	got, err := heldLines(files(logPath, "shared\nmine\nours\ntheirs\nmine too\nours\n"), l)

	if want := map[int]bool{1: true, 3: true, 4: true}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("heldLines() = %v, %v; want %v: the first copy of each line a ref holds", got, err, want)
	}
}

func TestHeldLinesOfACommitBeforeTheFormatAreEveryLineItHas(t *testing.T) {
	l := holding(head(files(logPath, "shared\n")))
	l.before = true

	got, err := heldLines(files(logPath, "shared\nmine\nmine too\n"), l)

	if want := map[int]bool{1: true, 2: true, 3: true}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("heldLines() of a commit before the format = %v, %v; want %v: every line it has", got, err, want)
	}
}

func TestBlankLinesRefusesABlankLineNoRefHolds(t *testing.T) {
	tests := []struct {
		name string
		now  string
		want []int
	}{
		{"one a ref holds", "one\n\ntwo\n", nil},
		{"one a ref holds, moved by union", "one\nmine\n\ntwo\n", nil},
		{"a second", "one\n\ntwo\n\n", []int{4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree := files(logPath, tt.now)
			held, err := heldLines(tree, holding(onMain(files(logPath, "one\n\ntwo\n"))))
			if err != nil {
				t.Fatal(err)
			}

			got, err := blankLines(tree, held)

			var lines []int
			for _, f := range got {
				lines = append(lines, f.Line)
			}
			if err != nil || !slices.Equal(lines, tt.want) {
				t.Errorf("blankLines() refused lines %v, %v; want %v", lines, err, tt.want)
			}
		})
	}
}

func TestKeepsLetsACommitTakeOutALaterCopyOfASectionWhole(t *testing.T) {
	const (
		top    = "# 1 Dec 2026\n\n## Keys\n\nKeys talk.\n"
		copied = "## Keys\n\nKeys talk.\n"
		sync   = "\n## Sync\n\nSync talk.\n"
	)
	sessionKept := "changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back"
	tests := []struct {
		name, committed, now string
		want                 []Finding
	}{
		{"a copy at the end, taken out", top + copied, top, nil},
		{"a copy among other sections, taken out from its heading to the next", top + sync + copied + "\n## Next\n\nMore.\n", top + sync + "## Next\n\nMore.\n", nil},
		{"a section with a line of its own, taken out", top + sync + "## Keys\n\nKeys talk.\nNew.\n", top + sync, []Finding{{File: sessionPath, Line: 10, Text: sessionKept}}},
		{"a copy taken out, and a line of the first changed", top + copied, "# 1 Dec 2026\n\n## Keys\n\nOther talk.\n", []Finding{{File: sessionPath, Line: 5, Text: sessionKept}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(files(sessionPath, tt.now), holding(head(files(sessionPath, tt.committed))), settings.Settings{})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("keeps() = %+v, %v;\nwant %+v", got, err, tt.want)
			}
		})
	}
}

func TestKeepsLetsAMergeTakeOutALaterCopyUnionMade(t *testing.T) {
	const top = "# 1 Dec 2026\n"
	first, second, mains := "\n## First\n\nFirst talk.\n", "\n## Second\n\nSecond talk.\n", "\n## Main\n\nMain talk.\n"
	ours, theirs := files(sessionPath, top+first+second), files(sessionPath, top+mains+strings.TrimPrefix(first, "\n"))
	tests := []struct {
		name, now string
		want      []Finding
	}{
		{"the later copy taken out", top + first + second + mains, nil},
		{"the earlier copy taken out", top + second + mains + strings.TrimPrefix(first, "\n"), []Finding{{File: sessionPath, Line: 12,
			Text: "changes what HEAD holds: a session file is only ever added to: a line committed never changes or goes; put HEAD's text back"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := keeps(files(sessionPath, tt.now), holding(mergingHeadRef(ours), mergeRef(theirs)), settings.Settings{})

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
	committed := files(logPath, "one\n", ".ledger/sessions/2026/12/02-p4tq8n.md", "b\n", sessionPath, "a\n")

	got, err := keeps(files(), holding(head(committed)), settings.Settings{})

	var order []string
	for _, f := range got {
		order = append(order, f.File)
	}
	if want := []string{logPath, sessionPath, ".ledger/sessions/2026/12/02-p4tq8n.md"}; err != nil || !reflect.DeepEqual(order, want) {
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

func TestDefaultTipsAreWhereTheDefaultBranchIs(t *testing.T) {
	remote := git.Branch{Name: "origin/main", Commit: "c1"}
	tests := []struct {
		name string
		d    git.DefaultBranch
		want []string
	}{
		{"its remote and local branches, on another branch", git.DefaultBranch{Refs: []git.Branch{remote, {Name: "main", Commit: "c2"}}}, []string{"c1", "c2"}},
		{"its remote branch alone, where its local branch is checked out", git.DefaultBranch{Refs: []git.Branch{remote}}, []string{"c1"}},
		{"its local branch, where no remote holds it", git.DefaultBranch{Unshared: git.Branch{Name: "main", Commit: "c2"}}, []string{"c2"}},
		{"each once", git.DefaultBranch{Refs: []git.Branch{remote, {Name: "main", Commit: "c1"}}}, []string{"c1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := defaultTips(tt.d); !slices.Equal(got, tt.want) {
				t.Errorf("defaultTips() = %v, want %v", got, tt.want)
			}
		})
	}
}
