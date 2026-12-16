package crypt_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
)

func TestSealThenOpenGivesBackEveryByte(t *testing.T) {
	tests := []struct {
		name  string
		plain string
	}{
		{"a last line with a newline", "one\ntwo\n"},
		{"a last line with no newline", "one\ntwo"},
		{"blank lines", "\n\none\n\n"},
		{"a lone newline", "\n"},
		{"carriage returns", "one\r\ntwo\r\n\r\nthree\r"},
		{"an empty file", ""},
		{"bytes that aren't UTF-8", "\xff\xfe\n\x00bad\x80\n"},
	}
	_, newer := fixtureKeys(t)
	ring := ringOf(t, newer)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sealed := seal(t, ring, tt.plain)

			if got := string(ring.Open([]byte(sealed))); got != tt.plain {
				t.Errorf("Open(Seal(%q)) = %q, want it back", tt.plain, got)
			}
			if strings.Count(sealed, "\n") != strings.Count(tt.plain, "\n") || strings.HasSuffix(sealed, "\n") != strings.HasSuffix(tt.plain, "\n") {
				t.Errorf("Seal(%q) = %q, want a line for each line, ending as it ends", tt.plain, sealed)
			}
			for _, line := range lines(sealed) {
				if !strings.HasPrefix(line, "L1:7a7b2a85:") {
					t.Errorf("Seal(%q) holds the line %q, want each line sealed with 7a7b2a85", tt.plain, line)
				}
			}
		})
	}
}

func TestSealPinsTheStoredForm(t *testing.T) {
	_, newer := fixtureKeys(t)

	got := seal(t, ringOf(t, newer), "hello\n\n")

	want := "L1:7a7b2a85:qIwXanfbeLgLGyr23kxNW_23pLJu\nL1:7a7b2a85:g123FsNw1zReS23xM3MRnA\n"
	if got != want {
		t.Errorf("Seal(%q) = %q, want %q", "hello\n\n", got, want)
	}
}

func TestSealGivesEqualLinesUnderOneKeyEqualCiphertext(t *testing.T) {
	_, newer := fixtureKeys(t)
	ring := ringOf(t, newer)

	twice := lines(seal(t, ring, "same\nsame\n"))
	elsewhere := lines(seal(t, ring, "other\nsame\n"))

	if twice[0] != twice[1] || twice[0] != elsewhere[1] {
		t.Errorf("Seal sealed %q as %q, %q and, in another file, %q; want one ciphertext", "same", twice[0], twice[1], elsewhere[1])
	}
}

func TestSealUnderAnotherKeyGivesOtherCiphertext(t *testing.T) {
	older, newer := fixtureKeys(t)

	underOlder := seal(t, ringOf(t, older), "same\n")
	underNewer := seal(t, ringOf(t, newer), "same\n")

	if strings.TrimPrefix(underOlder, "L1:bebbd409:") == strings.TrimPrefix(underNewer, "L1:7a7b2a85:") {
		t.Errorf("Seal(%q) gave %q under one key and %q under another, want other ciphertext", "same\n", underOlder, underNewer)
	}
}

func TestOpenPassesThroughALineNoKeyInTheRingOpens(t *testing.T) {
	older, newer := fixtureKeys(t)
	sealed := seal(t, ringOf(t, older), "kept\nsecret\n")
	stored := sealed + "plain\n"

	got := string(ringOf(t, newer).Open([]byte(stored)))

	if got != stored {
		t.Errorf("Open(%q) under a ring without its key = %q, want it unchanged", stored, got)
	}
}

func TestOpenPassesThroughALineItsKeyDoesntOpen(t *testing.T) {
	older, newer := fixtureKeys(t)
	underOlder := strings.TrimPrefix(lines(seal(t, ringOf(t, older), "secret\n"))[0], "L1:bebbd409:")
	forged := "L1:7a7b2a85:" + underOlder + "\n"

	got := string(ringOf(t, older, newer).Open([]byte(forged)))

	if got != forged {
		t.Errorf("Open(%q), a line 7a7b2a85 didn't seal = %q, want it unchanged", forged, got)
	}
}

func TestOpenPassesThroughEveryLineUnderAnEmptyRing(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "secret\n")

	got := string(crypt.Ring{}.Open([]byte(stored)))

	if got != stored {
		t.Errorf("Open(%q) under an empty ring = %q, want it unchanged", stored, got)
	}
}

func TestOpenedNamesTheFirstLineItLeftSealed(t *testing.T) {
	older, newer := fixtureKeys(t)
	underOlder := seal(t, ringOf(t, older), "secret\n")
	forged := "L1:7a7b2a85:" + strings.TrimPrefix(underOlder, "L1:bebbd409:")
	pastedAsText := sealOver(t, ringOf(t, older, newer), underOlder)
	tests := []struct {
		name     string
		stored   string
		wantLeft crypt.Left
		wantOK   bool
	}{
		{"every line opened", seal(t, ringOf(t, newer), "one\ntwo\n"), crypt.Left{}, false},
		{"plain lines", "one\ntwo\n", crypt.Left{}, false},
		{"a line under a key the ring doesn't hold", "plain\n" + underOlder, crypt.Left{Line: 2, Key: "bebbd409"}, true},
		{"a line its key doesn't open", forged, crypt.Left{Line: 1, Key: "7a7b2a85"}, true},
		{"two lines left sealed", "\n" + underOlder + forged, crypt.Left{Line: 2, Key: "bebbd409"}, true},
		{"a stored line pasted in and sealed as text", pastedAsText, crypt.Left{}, false},
	}
	ring := ringOf(t, newer)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, left, ok := ring.Opened([]byte(tt.stored)); left != tt.wantLeft || ok != tt.wantOK {
				t.Errorf("Opened(%q) left %+v, %v sealed; want %+v, %v", tt.stored, left, ok, tt.wantLeft, tt.wantOK)
			}
		})
	}
}

func TestSealLeavesAStoredLineUnderAKeyTheRingDoesntHoldAsItIs(t *testing.T) {
	older, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, older), "under the older key\n")

	got := sealOver(t, ringOf(t, newer), stored)

	if got != stored {
		t.Errorf("Seal(%q) under a ring without its key = %q, want it unchanged", stored, got)
	}
}

// TestSealKeepsAStoredLineThePriorVersionHolds is a file checked out before
// its key arrived, a line typed below its stored ones: once the key is
// here, the stored lines stay as git holds them.
func TestSealKeepsAStoredLineThePriorVersionHolds(t *testing.T) {
	older, newer := fixtureKeys(t)
	prior := seal(t, ringOf(t, older), "one\ntwo\n")

	got := sealOver(t, ringOf(t, older, newer), prior+"three\n", prior)

	now := lines(got)
	if strings.Join(now[:2], "\n")+"\n" != prior || !strings.HasPrefix(now[2], "L1:7a7b2a85:") {
		t.Errorf("Seal(%q over %q) = %q, want the stored lines kept and the third sealed with 7a7b2a85", prior+"three\n", prior, got)
	}
}

// TestSealKeepsLinesLeftSealedAtCheckoutThoughTheirTextIsTypedAboveThem is
// a teammate's lines under a key the machine lacked at checkout, left
// sealed, and the same text typed above them before the key arrived: the
// lines left sealed stay as git holds them, and read as written.
func TestSealKeepsLinesLeftSealedAtCheckoutThoughTheirTextIsTypedAboveThem(t *testing.T) {
	older, newer := fixtureKeys(t)
	ring := ringOf(t, older, newer)
	mine := seal(t, ringOf(t, older), "mine\n")
	theirs := seal(t, ringOf(t, newer), "\nfoo\n")
	plain := "mine\n\nfoo\n" + theirs

	got := sealOver(t, ring, plain, mine+theirs)

	if !strings.HasSuffix(got, theirs) {
		t.Errorf("Seal(%q over %q) = %q, want the lines left sealed kept as they are, %q", plain, mine+theirs, got, theirs)
	}
	if opened := string(ring.Open([]byte(got))); opened != "mine\n\nfoo\n\nfoo\n" {
		t.Errorf("Open(Seal(%q)) = %q, want %q", plain, opened, "mine\n\nfoo\n\nfoo\n")
	}
}

// TestSealKeepsACopyOfTheFilesOwnStoredLineWhicheverVersionsHoldIt is a
// line as git stores it in this file, pasted into it: it stays as it is,
// and reads as its text, whether the index alone holds it or HEAD too.
func TestSealKeepsACopyOfTheFilesOwnStoredLineWhicheverVersionsHoldIt(t *testing.T) {
	_, newer := fixtureKeys(t)
	ring := ringOf(t, newer)
	head := seal(t, ring, "secret\n")
	index := seal(t, ring, "secret\nmore\n")
	pasted := lines(head)[0]
	plain := "secret\nmore\n" + pasted + "\n"
	tests := []struct {
		name  string
		prior []string
	}{
		{"the index alone", []string{index}},
		{"the index, then HEAD", []string{index, head}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sealOver(t, ring, plain, tt.prior...)

			if want := index + pasted + "\n"; got != want {
				t.Errorf("Seal(%q over %q) = %q, want the copy kept as it is, %q", plain, tt.prior, got, want)
			}
			if opened := string(ring.Open([]byte(got))); opened != "secret\nmore\nsecret\n" {
				t.Errorf("Open(Seal(%q)) = %q, want the copy read as its text", plain, opened)
			}
		})
	}
}

func TestSealWithNoKeyKeepsAFileOfStoredLines(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "one\n\ntwo")

	got := sealOver(t, crypt.Ring{}, stored)

	if got != stored {
		t.Errorf("Seal(%q) with no key = %q, want it unchanged", stored, got)
	}
}

func TestSealRefusesAPlainLineWithNoKey(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "one\n")

	_, err := crypt.Ring{}.Seal(crypt.File{Plain: []byte(stored + "plain\n"), Prior: [][]byte{[]byte(stored)}})

	if !errors.Is(err, crypt.ErrLocked) {
		t.Errorf("Seal(a plain line) with no key error = %v, want ErrLocked", err)
	}
}

func TestSealSealsALineThatOnlyLooksStored(t *testing.T) {
	_, newer := fixtureKeys(t)
	real := lines(seal(t, ringOf(t, newer), "x\n"))[0]
	body := strings.TrimPrefix(real, "L1:7a7b2a85:")
	tests := []struct {
		name string
		line string
	}{
		{"a version other than L1", "L2:7a7b2a85:" + body},
		{"a lower-case prefix", "l1:7a7b2a85:" + body},
		{"an id in upper case", "L1:7A7B2A85:" + body},
		{"an id of 7 digits", "L1:7a7b2a8:" + body},
		{"an id of 9 digits", "L1:7a7b2a850:" + body},
		{"an id that isn't hex", "L1:7a7b2a8g:" + body},
		{"no ciphertext", "L1:7a7b2a85:"},
		{"ciphertext too short for a tag", "L1:7a7b2a85:" + body[:20]},
		{"padding", "L1:7a7b2a85:" + body + "=="},
		{"base64's plus", "L1:7a7b2a85:+" + body[1:]},
		{"base64's slash", "L1:7a7b2a85:/" + body[1:]},
		{"a carriage return after it", real + "\r"},
		{"a space after it", real + " "},
		{"a length base64 can't have", "L1:7a7b2a85:" + body + "AA"},
		{"stray bits in its last digit", "L1:7a7b2a85:" + body[:len(body)-1] + "B"},
	}
	ring := ringOf(t, newer)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sealed := seal(t, ring, tt.line+"\n")

			if sealed == tt.line+"\n" {
				t.Errorf("Seal(%q) left it as it is, want it sealed", tt.line)
			}
			if got := string(ring.Open([]byte(sealed))); got != tt.line+"\n" {
				t.Errorf("Open(Seal(%q)) = %q, want it back", tt.line, got)
			}
		})
	}
}

func TestSealKeepsTheCiphertextOfLinesNobodyChanged(t *testing.T) {
	older, newer := fixtureKeys(t)
	prior := seal(t, ringOf(t, older), "one\ntwo\nthree\n")

	got := sealOver(t, ringOf(t, older, newer), "one\nTWO\nthree\n", prior)

	was, now := lines(prior), lines(got)
	if now[0] != was[0] || now[2] != was[2] {
		t.Errorf("Seal over %q = %q, want lines 1 and 3 kept under the older key", prior, got)
	}
	if !strings.HasPrefix(now[1], "L1:7a7b2a85:") {
		t.Errorf("Seal over %q = %q, want line 2 sealed with the newest key, 7a7b2a85", prior, got)
	}
}

// TestSealKeepsEachRepeatedLinesCiphertextAsLinesComeAndGoAroundIt is a
// file whose repeated line was sealed under one key above and another
// below: a line added or taken out above them leaves each where it was.
func TestSealKeepsEachRepeatedLinesCiphertextAsLinesComeAndGoAroundIt(t *testing.T) {
	older, newer := fixtureKeys(t)
	ring := ringOf(t, older, newer)
	for _, repeated := range []string{"", "---", "- the same item"} {
		r := repeated + "\n"
		first := seal(t, ringOf(t, older), "title\n"+r+"a\n")
		prior := sealOver(t, ring, "title\n"+r+"a\n"+r+"b\n", first)
		was := lines(prior)
		if was[1] == was[3] {
			t.Fatalf("the repeated line %q has one ciphertext, %q, want one under each key", repeated, was[1])
		}
		tests := []struct {
			name  string
			plain string
			want  []string // nil for a new line sealed with 7a7b2a85
		}{
			{"one added above", r + "title\n" + r + "a\n" + r + "b\n", []string{"", was[0], was[1], was[2], was[3], was[4]}},
			{"the first taken out", "title\na\n" + r + "b\n", []string{was[0], was[2], was[3], was[4]}},
			{"one added between", "title\n" + r + r + "a\n" + r + "b\n", []string{was[0], was[1], "", was[2], was[3], was[4]}},
		}
		for _, tt := range tests {
			t.Run(fmt.Sprintf("%q %s", repeated, tt.name), func(t *testing.T) {
				got := lines(sealOver(t, ring, tt.plain, prior))

				if len(got) != len(tt.want) {
					t.Fatalf("Seal(%q over %q) = %q, want %d lines", tt.plain, prior, got, len(tt.want))
				}
				for i, want := range tt.want {
					if want == "" && !strings.HasPrefix(got[i], "L1:7a7b2a85:") || want != "" && got[i] != want {
						t.Errorf("Seal(%q over %q) line %d = %q, want %q (empty: sealed with 7a7b2a85)", tt.plain, prior, i+1, got[i], want)
					}
				}
			})
		}
	}
}

func TestSealKeepsTheCiphertextOfAMovedLine(t *testing.T) {
	older, newer := fixtureKeys(t)
	prior := seal(t, ringOf(t, older), "one\ntwo\nthree\n")

	got := sealOver(t, ringOf(t, older, newer), "three\none\ntwo\n", prior)

	was := lines(prior)
	if want := strings.Join([]string{was[2], was[0], was[1]}, "\n") + "\n"; got != want {
		t.Errorf("Seal(%q over %q) = %q, want each line's ciphertext moved with it, %q", "three\none\ntwo\n", prior, got, want)
	}
}

// TestSealAlignsAStoredLineNoKeyHereOpensAsItIsStored is a line typed at
// the end of a file that opens with a line under a key not held: that line
// aligns as it is stored, so the line after it keeps its ciphertext and the
// line typed is the one sealed.
func TestSealAlignsAStoredLineNoKeyHereOpensAsItIsStored(t *testing.T) {
	older, newer := fixtureKeys(t)
	foreign := lines(seal(t, ringOf(t, newKey(t, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))), "f\n"))[0]
	prior := foreign + "\n" + seal(t, ringOf(t, older), "x\n")
	plain := foreign + "\nx\nx\n"

	got := sealOver(t, ringOf(t, older, newer), plain, prior)

	if want := prior + seal(t, ringOf(t, newer), "x\n"); got != want {
		t.Errorf("Seal(%q over %q) = %q, want %q", plain, prior, got, want)
	}
}

// TestSealAlignsWhatTheFirstVersionDoesntWithTheNext is a merge: the line
// ours stores keeps ours' ciphertext, though theirs stores it too, and the
// line only theirs stores keeps theirs'.
func TestSealAlignsWhatTheFirstVersionDoesntWithTheNext(t *testing.T) {
	older, newer := fixtureKeys(t)
	ours := seal(t, ringOf(t, older), "b\n")
	theirs := seal(t, ringOf(t, newer), "a\nb\n")

	got := sealOver(t, ringOf(t, older, newer), "a\nb\n", ours, theirs)

	if want := lines(theirs)[0] + "\n" + ours; got != want {
		t.Errorf("Seal(%q over ours %q, theirs %q) = %q, want %q", "a\nb\n", ours, theirs, got, want)
	}
}

// TestSealTakesAMovedVersionHoldingHalfItsLinesOrMoreAsItsPrior is files
// moved with plain mv after a key change: each keeps the ciphertext of the
// gone file it shares most lines with, however the files' blank lines were
// sealed, and none of a gone file holding under half its lines.
func TestSealTakesAMovedVersionHoldingHalfItsLinesOrMoreAsItsPrior(t *testing.T) {
	older, newer := fixtureKeys(t)
	ring := ringOf(t, older, newer)
	spec := seal(t, ringOf(t, older), "# Spec\n\nshared\n\nbuilt\n")
	notes := seal(t, ringOf(t, newer), "# Spec\n\nshared\n\nkept\n")
	tests := []struct {
		name  string
		plain string
		moved []string
		want  string
	}{
		{"the gone file holding the most, whatever the order", "# Spec\n\nshared\n\nkept\n", []string{spec, notes}, notes},
		{"the other gone file, so", "# Spec\n\nshared\n\nbuilt\n", []string{notes, spec}, spec},
		{"none holding half its lines", "# Other\n\nnew\nlines\nhere\n", []string{spec}, seal(t, ringOf(t, newer), "# Other\n\nnew\nlines\nhere\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			moved := make([][]byte, len(tt.moved))
			for i, m := range tt.moved {
				moved[i] = []byte(m)
			}

			got, err := ring.Seal(crypt.File{Plain: []byte(tt.plain), Moved: moved})

			if err != nil || string(got) != tt.want {
				t.Errorf("Seal(%q, moved from %q) = %q, %v; want %q", tt.plain, tt.moved, got, err, tt.want)
			}
		})
	}
}

func TestSealTakesRepeatedLinesFromThePriorVersionInOrder(t *testing.T) {
	older, newer := fixtureKeys(t)
	underOlder := lines(seal(t, ringOf(t, older), "x\n"))[0]
	underNewer := lines(seal(t, ringOf(t, newer), "x\n"))[0]
	tests := []struct {
		name  string
		prior string
	}{
		{"the older key's first", underOlder + "\n" + underNewer + "\n"},
		{"the newer key's first", underNewer + "\n" + underOlder + "\n"},
	}
	ring := ringOf(t, older, newer)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sealOver(t, ring, "x\nx\n", tt.prior)

			if got != tt.prior {
				t.Errorf("Seal(%q over %q) = %q, want the prior version unchanged", "x\nx\n", tt.prior, got)
			}
		})
	}
}

func TestSealSealsALineThePriorVersionHoldsTooFewTimesWithTheNewestKey(t *testing.T) {
	older, newer := fixtureKeys(t)
	prior := seal(t, ringOf(t, older), "x\n")

	got := sealOver(t, ringOf(t, older, newer), "x\nx\n", prior)

	now := lines(got)
	if now[0] != lines(prior)[0] || !strings.HasPrefix(now[1], "L1:7a7b2a85:") {
		t.Errorf("Seal(%q over %q) = %q, want the first kept and the second sealed with 7a7b2a85", "x\nx\n", prior, got)
	}
}

func TestSealReusesNothingFromAPriorVersionNoKeyOpens(t *testing.T) {
	older, newer := fixtureKeys(t)
	prior := seal(t, ringOf(t, older), "x\n")

	got := sealOver(t, ringOf(t, newer), "x\n", prior)

	if want := seal(t, ringOf(t, newer), "x\n"); got != want {
		t.Errorf("Seal(%q over %q) under a ring without its key = %q, want %q", "x\n", prior, got, want)
	}
}

func TestSealSealsAPastedStoredLineAsText(t *testing.T) {
	older, newer := fixtureKeys(t)
	ring := ringOf(t, older, newer)
	pasted := lines(seal(t, ringOf(t, older), "secret\n"))[0]
	plain := "before\n" + pasted + "\n"

	sealed := sealOver(t, ring, plain, seal(t, ring, "before\n"))

	if got := lines(sealed)[1]; !strings.HasPrefix(got, "L1:7a7b2a85:") {
		t.Errorf("Seal(%q) made line 2 %q, want the pasted line sealed as text with 7a7b2a85", plain, got)
	}
	if got := string(ring.Open([]byte(sealed))); got != plain {
		t.Errorf("Open(Seal(%q)) = %q, want it back as it was typed", plain, got)
	}
}

func TestSealKeepsTheCiphertextOfALinePastedEarlier(t *testing.T) {
	older, newer := fixtureKeys(t)
	pasted := lines(seal(t, ringOf(t, older), "secret\n"))[0] + "\n"
	prior := seal(t, ringOf(t, older), pasted)
	if prior == pasted {
		t.Fatalf("Seal(%q) left the pasted line as it is, want it sealed as text", pasted)
	}

	got := sealOver(t, ringOf(t, older, newer), pasted, prior)

	if got != prior {
		t.Errorf("Seal(%q over %q) = %q, want the pasted line's ciphertext kept", pasted, prior, got)
	}
}

// TestSealNeverTurnsAPastedStoredLineIntoTheLineItSeals is a stored line
// pasted in, then the text it seals typed below it: from then on the file
// holds that stored line twice, once as a pasted line's text and once as
// the typed line's ciphertext, and each keeps its own.
func TestSealNeverTurnsAPastedStoredLineIntoTheLineItSeals(t *testing.T) {
	_, newer := fixtureKeys(t)
	ring := ringOf(t, newer)
	pasted := lines(seal(t, ring, "secret\n"))[0] + "\n"
	typed := pasted + "secret\n"

	first := sealOver(t, ring, pasted)
	second := sealOver(t, ring, typed, first)
	third := sealOver(t, ring, typed, second)

	if lines(second)[1]+"\n" != pasted {
		t.Fatalf("Seal(%q over %q) = %q, want the typed line sealed to the pasted line", typed, first, second)
	}
	if third != second {
		t.Errorf("Seal(%q over %q) = %q, want it unchanged", typed, second, third)
	}
	if got := string(ring.Open([]byte(third))); got != typed {
		t.Errorf("Open(%q) = %q, want %q, as it was typed", third, got, typed)
	}
}

func TestSealWithSealsWithTheSealingRingsNewestAndKeepsLinesAnyKeyHereOpens(t *testing.T) {
	older, newer := fixtureKeys(t)
	held, sealing := ringOf(t, older, newer), ringOf(t, older)
	prior := seal(t, ringOf(t, newer), "kept\n")

	got, err := held.SealWith(sealing, crypt.File{Plain: []byte("kept\nnew\n"), Prior: [][]byte{[]byte(prior)}})

	now := lines(string(got))
	if err != nil || len(now) != 2 || now[0] != lines(prior)[0] || !strings.HasPrefix(now[1], "L1:bebbd409:") {
		t.Errorf("SealWith(%v) = %q, %v; want line 1 kept under 7a7b2a85 and line 2 sealed with bebbd409, the sealing ring's newest", sealing, got, err)
	}
}

func TestSealWithNoKeyThatSealsRefusesAPastedStoredLine(t *testing.T) {
	_, newer := fixtureKeys(t)
	held := ringOf(t, newer)
	pasted := lines(seal(t, held, "secret\n"))[0] + "\n"

	_, err := held.SealWith(crypt.Ring{}, crypt.File{Plain: []byte(pasted)})

	if !errors.Is(err, crypt.ErrLocked) {
		t.Errorf("SealWith(no key) of a pasted stored line error = %v, want ErrLocked", err)
	}
}

// FuzzSealThenOpen checks that Open gives back what Seal stored, for every
// text: a genuine stored line among them, which Seal seals as text, as no
// prior version holds it.
func FuzzSealThenOpen(f *testing.F) {
	r, err := crypt.DecodeRing([]byte(fixtureRing))
	if err != nil {
		f.Fatalf("DecodeRing(the fixture) error = %v", err)
	}
	genuine, err := r.Seal(crypt.File{Plain: []byte("secret\n")})
	if err != nil {
		f.Fatalf("Seal(the fixture's line) error = %v", err)
	}
	for _, seed := range []string{"", "\n", "one\ntwo", "a\r\n\r\n", "\xff\x00\n", "L1:7a7b2a85:AAAAAAAAAAAAAAAAAAAAAA\n", "before\n" + string(genuine)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, plain string) {
		sealed, err := r.Seal(crypt.File{Plain: []byte(plain)})
		if err != nil {
			t.Fatalf("Seal(%q) error = %v", plain, err)
		}
		if got := string(r.Open(sealed)); got != plain {
			t.Errorf("Open(Seal(%q)) = %q, want it back", plain, got)
		}
	})
}

func TestLacksNamesEachKeyAStoredLineNamesThatTheRingLacks(t *testing.T) {
	older, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "one\n") + seal(t, ringOf(t, older), "two\n") + seal(t, ringOf(t, newer), "three\n") +
		"L1:not-a-key-id\nplain\n"

	got := ringOf(t, older).Lacks([]byte(stored))

	if want := []crypt.KeyID{newer.ID()}; !slices.Equal(got, want) {
		t.Errorf("Lacks(%q) under a ring of %s = %v, want %v", stored, older.ID(), got, want)
	}
}

func TestLacksNothingWhereTheRingHoldsEveryKey(t *testing.T) {
	older, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, older), "one\n") + seal(t, ringOf(t, newer), "two")

	if got := ringOf(t, older, newer).Lacks([]byte(stored)); len(got) != 0 {
		t.Errorf("Lacks(%q) under a ring of both keys = %v, want none", stored, got)
	}
}

func TestSealedFindsALineStillInStoredForm(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "secret\n")
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"plain lines", "# Now\n\n- one\n", false},
		{"an empty file", "", false},
		{"a line that only looks stored", "L1:7a7b2a85:not base64!\n", false},
		{"a stored line among plain ones", "before\n" + stored + "after", true},
		{"a stored last line with no newline", strings.TrimSuffix(stored, "\n"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := crypt.Sealed([]byte(tt.text)); got != tt.want {
				t.Errorf("Sealed(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestFirstPlainFindsALineGitStoredWithoutSealingIt(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "one\n\ntwo\n")
	tests := []struct {
		name     string
		text     string
		wantLine int
		wantOK   bool
	}{
		{"every line sealed", stored, 0, false},
		{"an empty file", "", 0, false},
		{"a plain line below sealed ones", stored + "plain\n", 4, true},
		{"a plain blank line", stored + "\n", 4, true},
		{"a plain last line with no newline", stored + "plain", 4, true},
		{"a line that only looks stored", "L1:7a7b2a85:not base64!\n", 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if line, ok := crypt.FirstPlain([]byte(tt.text)); line != tt.wantLine || ok != tt.wantOK {
				t.Errorf("FirstPlain(%q) = %d, %v; want %d, %v", tt.text, line, ok, tt.wantLine, tt.wantOK)
			}
		})
	}
}

func TestBlankStoredEmptiesEachLineInStoredFormKeepingItsPlace(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "cites Q4\n")
	text := "# Spec\n" + stored + "cites D1\n" + strings.TrimSuffix(stored, "\n")

	got := string(crypt.BlankStored([]byte(text)))

	if want := "# Spec\n\ncites D1\n"; got != want {
		t.Errorf("BlankStored(%q) = %q, want %q", text, got, want)
	}
}
