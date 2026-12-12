package markdown

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestSlug(t *testing.T) {
	tests := []struct {
		name    string
		heading string
		want    string
	}{
		{"lower-cases and joins words with hyphens", "The iPad Key", "the-ipad-key"},
		{"strips punctuation", "Later: what’s next? (D3, Q2)", "later-whats-next-d3-q2"},
		{"keeps hyphens and digits", "2026-10-25 — revised", "2026-10-25--revised"},
		{"turns each space to a hyphen", "a  b", "a--b"},
		{"keeps underscores", "relies_on rule", "relies_on-rule"},
		{"keeps letters beyond ASCII", "Café Ölçü", "café-ölçü"},
		{"keeps letters and digits in any script", "Ελληνικά ٣ 日本語 ४२", "ελληνικά-٣-日本語-४२"},
		{"keeps the marks of a script that writes vowels with them", "हिन्दी भाषा", "हिन्दी-भाषा"},
		{"keeps a decomposed letter's mark, unnormalised", "E\u0301t\u00e9", "e\u0301t\u00e9"},
		{"strips tabs and trims the ends", "  \tTabbed\theading ", "tabbedheading"},
		{"gives nothing for no words", "—", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Slug(tt.heading)

			if got != tt.want {
				t.Errorf("Slug(%q) = %q, want %q", tt.heading, got, tt.want)
			}
			if got != "" && !slugPattern.MatchString(got) {
				t.Errorf("Slug(%q) = %q, which SlugPattern doesn't match", tt.heading, got)
			}
		})
	}
}

func TestHeadingsNestByLevelAndSkipFencedAndIndentedCode(t *testing.T) {
	got := paths(Headings(fixture(t, "history.md")))

	want := []string{
		"1 space-homing",
		"3 space-homing/placement-route",
		"5 space-homing/placement-route/decision",
		"9 space-homing/other-route",
		"11 space-homing/other-route/decision",
		"13 space-homing/other-route/indented-note",
		"15 space-homing/other-route/indented-note/2026-10-25--revised",
		"23 space-homing/other-route/indented-note/2026-10-25--revised",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Headings(history.md) = %q, want %q", got, want)
	}
}

func TestHeadingsCloseAFenceOnlyOnItsOwnCharacterAtLeastAsLong(t *testing.T) {
	got := paths(Headings(fixture(t, "session.md")))

	want := []string{"1 1-dec-2026", "3 1-dec-2026/the-ipad-key", "16 1-dec-2026/later-whats-next-d3-q2"}
	if !slices.Equal(got, want) {
		t.Errorf("Headings(session.md) = %q, want %q", got, want)
	}
}

func TestHeadingsReadWindowsLineEndings(t *testing.T) {
	got := paths(Headings(fixture(t, "crlf.md")))

	want := []string{"1 title", "3 title/windows-line", "8 title/after"}
	if !slices.Equal(got, want) {
		t.Errorf("Headings(crlf.md) = %q, want %q", got, want)
	}
}

func TestSlugKeepsHeadingsApartThatDifferInAMarkAlone(t *testing.T) {
	for _, pair := range [][2]string{{"कम", "कुम"}, {"Resume", "Re\u0301sume\u0301"}} {
		if a, b := Slug(pair[0]), Slug(pair[1]); a == b {
			t.Errorf("Slug(%q) = Slug(%q) = %q, want slugs of their own", pair[0], pair[1], a)
		}
	}
}

func TestHeadingsReadOnlyATXHeadings(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{"one to six hashes and a space", "###### Six", []string{"1 six"}},
		{"a tab after the hashes", "##\tTabbed", []string{"1 tabbed"}},
		{"hashes alone, with no words", "##", []string{"1 "}},
		{"up to three spaces of indent", "   # Indented", []string{"1 indented"}},
		{"not seven hashes", "####### Seven", nil},
		{"not hashes joined to a word", "#hashtag", nil},
		{"not four spaces of indent", "    # Code", nil},
		{"not a hash mid-line", "a # b", nil},
		{"a closing run of hashes left out", "## Billing ##", []string{"1 billing"}},
		{"a closing run of any length, spaces after it", "## Billing #####  ", []string{"1 billing"}},
		{"a closing run after a tab", "## Billing\t#", []string{"1 billing"}},
		{"a closing run that is all the words", "### ###", []string{"1 "}},
		{"hashes joined to the last word kept", "# Ledger#2", []string{"1 ledger2"}},
		{"hashes joined to the last word, then a closing run", "# Ledger#2 #", []string{"1 ledger2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := paths(Headings(tt.line)); !slices.Equal(got, tt.want) {
				t.Errorf("Headings(%q) = %q, want %q", tt.line, got, tt.want)
			}
		})
	}
}

func FuzzHeadings(f *testing.F) {
	for _, name := range []string{"history.md", "session.md", "crlf.md"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			f.Fatalf("read seed %s: %v", name, err)
		}
		f.Add(string(data))
	}
	f.Fuzz(func(t *testing.T, text string) {
		lines := strings.Count(text, "\n") + 1
		last := 0
		for _, h := range Headings(text) {
			if h.Line <= last || h.Line > lines {
				t.Errorf("Headings(%q): heading on line %d after line %d of %d", text, h.Line, last, lines)
			}
			last = h.Line
			if h.Level < 1 || h.Level > 6 || len(h.Path) < 1 || len(h.Path) > h.Level {
				t.Errorf("Headings(%q): line %d has level %d and path %q", text, h.Line, h.Level, h.Path)
			}
			if h.Path[len(h.Path)-1] != Slug(h.Text) {
				t.Errorf("Headings(%q): line %d path %q doesn't end in Slug(%q)", text, h.Line, h.Path, h.Text)
			}
		}
		for _, r := range Slug(text) {
			if r != '-' && r != '_' && !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r) {
				t.Errorf("Slug(%q) holds %q, which is not a letter, a mark, a digit, an underscore or a hyphen", text, r)
			}
		}
		if s := Slug(text); s != "" && !slugPattern.MatchString(s) {
			t.Errorf("Slug(%q) = %q, which SlugPattern doesn't match", text, s)
		}
	})
}

var slugPattern = regexp.MustCompile("^" + SlugPattern + "$")

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// paths are each heading as its line and its slug path, for comparing.
func paths(hs []Heading) []string {
	var out []string
	for _, h := range hs {
		out = append(out, fmt.Sprintf("%d %s", h.Line, strings.Join(h.Path, "/")))
	}
	return out
}
