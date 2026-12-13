package project

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/record"
)

// pagesTree is a repository's files: the current picture but its glossary,
// pages beside them, and files no page may be.
func pagesTree() listedTree {
	files := []string{
		".ledger.toml", ".ledger/now.md", ".ledger/product.md", ".ledger/record.jsonl", ".ledger/spec.md",
		"CLAUDE.md", "README.md", "design/a/x.md", "design/b/x.md", "docs/flow.md", "docs/keys.md", "docs/notes.txt", "docs/old/flow.md",
	}
	return listedTree{FS: fstest.MapFS{}, files: files}
}

// pagesOf are the pages of a project whose settings' pages are entries.
func pagesOf(t *testing.T, entries ...string) Pages {
	t.Helper()
	quoted := make([]string, len(entries))
	for i, e := range entries {
		quoted[i] = strconv.Quote(e)
	}
	text := "format = 2\nowner = \"Lee\"\npages = [" + strings.Join(quoted, ", ") + "]\n"
	p, ok, err := Project{writes: record.Format}.As(fstest.MapFS{".ledger.toml": {Data: []byte(text)}}, "the tree")
	if err != nil || !ok {
		t.Fatalf("As(pages = %q) = %v, %v", entries, ok, err)
	}
	return p.Pages()
}

func TestPagesInAreTheCurrentPictureThenEachEntrysMatchesOnce(t *testing.T) {
	tests := []struct {
		name    string
		entries []string
		want    []string
	}{
		{"a path", []string{"CLAUDE.md"}, []string{"CLAUDE.md"}},
		{"a path written two ways", []string{"./docs/flow.md", "docs/flow.md"}, []string{"docs/flow.md"}},
		{"a pattern within one folder", []string{"docs/*.md"}, []string{"docs/flow.md", "docs/keys.md"}},
		{"a pattern of folders", []string{"design/*/x.md"}, []string{"design/a/x.md", "design/b/x.md"}},
		{"a pattern at the root", []string{"*.md"}, []string{"CLAUDE.md", "README.md"}},
		{"a pattern with a star mid-name", []string{"docs/f*w.md"}, []string{"docs/flow.md"}},
		{"a file in .ledger/", []string{".ledger/spec.md"}, []string{".ledger/spec.md"}},
		{"a pattern over .ledger/, the log and the settings left out", []string{".ledger/*", ".*"}, []string{".ledger/spec.md"}},
		{"a page of the current picture named again", []string{".ledger/now.md"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pagesOf(t, tt.entries...).In(pagesTree())

			want := append([]string{".ledger/product.md", ".ledger/now.md"}, tt.want...)
			if !slices.Equal(got, want) {
				t.Errorf("Pages(%q).In() = %q, want %q", tt.entries, got, want)
			}
		})
	}
}

func TestPagesUnmatchedAreTheEntriesMatchingNoFile(t *testing.T) {
	ps := pagesOf(t, "CLAUDE.md", "docs/missing.md", "docs/*.rst", "docs", "nowhere/*.md", ".ledger/*.jsonl")

	got := ps.Unmatched(pagesTree())

	want := []string{"docs/missing.md", "docs/*.rst", "docs", "nowhere/*.md", ".ledger/*.jsonl"}
	if !slices.Equal(got, want) {
		t.Errorf("Unmatched() = %q, want %q", got, want)
	}
}

// linkedTree is a repository whose CLAUDE.md links to AGENTS.md, and
// whose OLD.md, a page by its name, links outside it.
func linkedTree() listedTree {
	return listedTree{
		FS:      fstest.MapFS{},
		files:   []string{"AGENTS.md", "CLAUDE.md", "README.md"},
		through: map[string]string{"CLAUDE.md": "AGENTS.md"},
		links:   []git.Link{{Path: "OLD.md", Target: "../old.md", Leads: git.LeadsOutside}, {Path: "notes", Target: "docs", Leads: git.LeadsToFolder}},
	}
}

func TestPagesInHoldAFileTwoEntriesReachOnceUnderTheFirst(t *testing.T) {
	tests := []struct {
		entries []string
		want    []string
	}{
		{[]string{"CLAUDE.md", "AGENTS.md"}, []string{"CLAUDE.md"}},
		{[]string{"AGENTS.md", "CLAUDE.md"}, []string{"AGENTS.md"}},
		{[]string{"*.md"}, []string{"AGENTS.md", "README.md"}},
	}
	for _, tt := range tests {
		if got := pagesOf(t, tt.entries...).In(linkedTree()); !slices.Equal(got, tt.want) {
			t.Errorf("Pages(%q).In() = %q, want %q", tt.entries, got, tt.want)
		}
	}
}

func TestPagesLinksAreTheLinksLeadingToNoFileThatAreAPage(t *testing.T) {
	ps := pagesOf(t, "*.md", "gone.md")
	tree := linkedTree()

	if got, want := ps.Links(tree), tree.links[:1]; !reflect.DeepEqual(got, want) {
		t.Errorf("Links() = %+v, want %+v", got, want)
	}
	if got := ps.Unmatched(tree); !slices.Equal(got, []string{"gone.md"}) {
		t.Errorf("Unmatched() = %q, want an entry matching a link matched, gone.md alone not", got)
	}
}

func TestPagesHolds(t *testing.T) {
	ps := pagesOf(t, "CLAUDE.md", "docs/*.md", ".ledger/*")
	tests := []struct {
		path string
		want bool
	}{
		{".ledger/glossary.md", true},
		{"CLAUDE.md", true},
		{"docs/keys.md", true},
		{"docs/old/flow.md", false},
		{"docs/notes.txt", false},
		{".ledger/spec.md", true},
		{".ledger/record.jsonl", false},
		{"README.md", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := ps.Holds(tt.path); got != tt.want {
				t.Errorf("Holds(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestPagesUnderAreWhereEachEntryCanMatch(t *testing.T) {
	got := pagesOf(t, "CLAUDE.md", "docs/*.md", "design/*/x.md", "*.md").Under()

	want := []string{".ledger/product.md", ".ledger/now.md", ".ledger/glossary.md", ".ledger/roadmap.md", ".ledger/product", ".ledger/specs", "CLAUDE.md", "docs", "design", "."}
	if !slices.Equal(got, want) {
		t.Errorf("Under() = %q, want %q", got, want)
	}
}

// specsTree is a repository's files: the current picture, the roadmap, an
// area's own page, a live spec and a built one, and files beside them that
// are no page.
func specsTree() listedTree {
	files := []string{
		".ledger/glossary.md", ".ledger/now.md", ".ledger/product.md", ".ledger/product/keys.md", ".ledger/product/notes.txt", ".ledger/roadmap.md",
		".ledger/specs/billing.md", ".ledger/specs/built/first.md", "docs/flow.md",
	}
	return listedTree{FS: fstest.MapFS{}, files: files}
}

func TestPagesInHoldTheRoadmapTheAreasPagesAndTheLiveSpecsByDefault(t *testing.T) {
	tests := []struct {
		name    string
		entries []string
		want    []string
	}{
		{"with no settings' pages", nil, nil},
		{"with the settings naming the defaults too, each file once", []string{".ledger/specs/*.md", ".ledger/product/keys.md", ".ledger/roadmap.md"}, nil},
		{"with a page of the settings' own", []string{"docs/*.md"}, []string{"docs/flow.md"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pagesOf(t, tt.entries...).In(specsTree())

			want := append([]string{".ledger/product.md", ".ledger/now.md", ".ledger/glossary.md", ".ledger/roadmap.md", ".ledger/product/keys.md", ".ledger/specs/billing.md"}, tt.want...)
			if !slices.Equal(got, want) {
				t.Errorf("Pages(%q).In() = %q, want %q", tt.entries, got, want)
			}
		})
	}
}

func TestPagesUnmatchedNeverHoldAnEntryThatIsADefaultPattern(t *testing.T) {
	tree := listedTree{FS: fstest.MapFS{}, files: []string{".ledger/product.md", ".ledger/specs/built/first.md"}}

	got := pagesOf(t, ".ledger/specs/*.md", "./.ledger/product/*.md", ".ledger/roadmap.md", "docs/*.md").Unmatched(tree)

	if want := []string{"docs/*.md"}; !slices.Equal(got, want) {
		t.Errorf("Unmatched() in a tree with no roadmap, live specs nor areas' pages = %q, want %q", got, want)
	}
}

func TestPagesHoldTheDefaultsButNoBuiltSpec(t *testing.T) {
	ps := pagesOf(t, ".ledger/specs/*/*.md")
	tests := []struct {
		path string
		want bool
	}{
		{".ledger/roadmap.md", true},
		{".ledger/product/keys.md", true},
		{".ledger/specs/billing.md", true},
		{".ledger/specs/built/first.md", false},
		{".ledger/product/keys/more.md", false},
		{".ledger/specs/notes.txt", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := ps.Holds(tt.path); got != tt.want {
				t.Errorf("Holds(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestOpenRefusesAPageThatIsTheSettingsTheLogOrABuiltSpec(t *testing.T) {
	tests := []struct {
		page  string
		names string
	}{
		{".ledger.toml", ".ledger.toml"},
		{"./.ledger/record.jsonl", ".ledger/record.jsonl"},
		{".ledger/specs/built/*.md", ".ledger/specs/built/*.md"},
	}
	for _, tt := range tests {
		t.Run(tt.page, func(t *testing.T) {
			root := newProject(t, fmt.Sprintf("format = 1\nowner = \"Lee\"\npages = [%q]\n", tt.page))

			_, err := Open(t.Context(), repoAt(root), record.Format)

			want := fmt.Sprintf(".ledger.toml: pages entry %q names %s, which is no page", tt.page, tt.names)
			if err == nil || err.Error() != want {
				t.Errorf("Open() with pages = [%q] = %v, want %q", tt.page, err, want)
			}
		})
	}
}

func TestOpenTakesAPageInTheRecordsFolder(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\npages = [\".ledger/spec.md\", \".ledger/*.md\"]\n")

	_, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Errorf("Open() with pages in .ledger/ = %v, want them taken", err)
	}
}

func TestSeenWorkingTreeListsTheFilesGitSeesThatAreThere(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\n")
	for _, f := range []string{"docs/a.md", "docs/ignored.md", "outside.md"} {
		write(t, filepath.Join(root, filepath.FromSlash(f)), "text\n")
	}
	links := map[string]string{
		"docs/link.md":  "a.md",
		"docs/chain.md": "link.md",
		"docs/out.md":   "../../outside.md",
		"docs/dir.md":   ".",
		"docs/none.md":  "nowhere.md",
		"docs/loop.md":  "loop.md",
	}
	for link, target := range links {
		if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(link))); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().Stdout("ls-files --cached --others --exclude-standard --full-name -z -- :(top,literal)docs",
		"docs/a.md\x00docs/chain.md\x00docs/deleted.md\x00docs/dir.md\x00docs/gone.txt\x00docs/link.md\x00docs/loop.md\x00docs/none.md\x00docs/out.md\x00")
	wanted := func(f string) bool { return strings.HasSuffix(f, ".md") }

	tree, err := p.SeenWorkingTree(t.Context(), fake, []string{"docs"}, wanted)

	if err != nil || !slices.Equal(tree.Files(), []string{"docs/a.md", "docs/chain.md", "docs/link.md"}) {
		t.Fatalf("SeenWorkingTree() = %v, %v; want docs/a.md and the links to it: not a file git ignores, one deleted, "+
			"a link out of the repository, to a folder or to nothing", tree, err)
	}
	for _, link := range []string{"docs/link.md", "docs/chain.md"} {
		if data, err := fs.ReadFile(tree, link); err != nil || string(data) != "text\n" || tree.Target(link) != "docs/a.md" {
			t.Errorf("reading %s from the tree = %q, %v, target %q; want a.md's text, and docs/a.md", link, data, err, tree.Target(link))
		}
	}
	wantLinks := []git.Link{
		{Path: "docs/dir.md", Target: "docs", Leads: git.LeadsToFolder},
		{Path: "docs/loop.md", Target: "docs/loop.md", Leads: git.LeadsOn},
		{Path: "docs/none.md", Target: "docs/nowhere.md", Leads: git.LeadsUnlisted},
		{Path: "docs/out.md", Target: "../../outside.md", Leads: git.LeadsOutside},
	}
	if got := tree.Links(); !reflect.DeepEqual(got, wantLinks) {
		t.Errorf("Links() = %+v,\nwant %+v", got, wantLinks)
	}
	if tree.Holds("docs/deleted.md") || !tree.Holds("docs/gone.txt") {
		t.Errorf("Holds(docs/deleted.md, docs/gone.txt) = %v, %v; want a file looked at gone, and one not looked at held as git lists it",
			tree.Holds("docs/deleted.md"), tree.Holds("docs/gone.txt"))
	}
}

func TestTheCurrentPictureFollowsTheFormat(t *testing.T) {
	tests := []struct {
		format      int
		inFlight    string
		notInFlight string
	}{
		{1, ".ledger/plan.md", ".ledger/now.md"},
		{2, ".ledger/now.md", ".ledger/plan.md"},
	}
	for _, tt := range tests {
		t.Run(tt.inFlight, func(t *testing.T) {
			text := fmt.Sprintf("format = %d\nowner = \"Lee\"\n", tt.format)
			p, ok, err := Project{writes: record.Format}.As(fstest.MapFS{".ledger.toml": {Data: []byte(text)}}, "the tree")
			if err != nil || !ok {
				t.Fatalf("As(format = %d) = %v, %v", tt.format, ok, err)
			}

			want := []string{".ledger/product.md", tt.inFlight, ".ledger/glossary.md"}
			if got := CurrentPicture(tt.format); !slices.Equal(got, want) {
				t.Errorf("CurrentPicture(%d) = %q, want %q", tt.format, got, want)
			}
			if got := InFlight(tt.format); got != tt.inFlight {
				t.Errorf("InFlight(%d) = %q, want %q", tt.format, got, tt.inFlight)
			}
			if pages := p.Pages(); !pages.Holds(tt.inFlight) || pages.Holds(tt.notInFlight) {
				t.Errorf("at format %d, Holds(%s) = %v and Holds(%s) = %v; want true and false",
					tt.format, tt.inFlight, pages.Holds(tt.inFlight), tt.notInFlight, pages.Holds(tt.notInFlight))
			}
		})
	}
}
