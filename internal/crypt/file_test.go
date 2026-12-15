package crypt_test

import (
	"errors"
	"strings"
	"testing"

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
	ring := crypt.NewRing(newer)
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

	got := seal(t, crypt.NewRing(newer), "hello\n\n")

	want := "L1:7a7b2a85:qIwXanfbeLgLGyr23kxNW_23pLJu\nL1:7a7b2a85:g123FsNw1zReS23xM3MRnA\n"
	if got != want {
		t.Errorf("Seal(%q) = %q, want %q", "hello\n\n", got, want)
	}
}

func TestSealGivesEqualLinesUnderOneKeyEqualCiphertext(t *testing.T) {
	_, newer := fixtureKeys(t)
	ring := crypt.NewRing(newer)

	twice := lines(seal(t, ring, "same\nsame\n"))
	elsewhere := lines(seal(t, ring, "other\nsame\n"))

	if twice[0] != twice[1] || twice[0] != elsewhere[1] {
		t.Errorf("Seal sealed %q as %q, %q and, in another file, %q; want one ciphertext", "same", twice[0], twice[1], elsewhere[1])
	}
}

func TestSealUnderAnotherKeyGivesOtherCiphertext(t *testing.T) {
	older, newer := fixtureKeys(t)

	underOlder := seal(t, crypt.NewRing(older), "same\n")
	underNewer := seal(t, crypt.NewRing(newer), "same\n")

	if strings.TrimPrefix(underOlder, "L1:bebbd409:") == strings.TrimPrefix(underNewer, "L1:7a7b2a85:") {
		t.Errorf("Seal(%q) gave %q under one key and %q under another, want other ciphertext", "same\n", underOlder, underNewer)
	}
}

func TestOpenPassesThroughALineNoKeyInTheRingOpens(t *testing.T) {
	older, newer := fixtureKeys(t)
	sealed := seal(t, crypt.NewRing(older), "kept\nsecret\n")
	stored := sealed + "plain\n"

	got := string(crypt.NewRing(newer).Open([]byte(stored)))

	if got != stored {
		t.Errorf("Open(%q) under a ring without its key = %q, want it unchanged", stored, got)
	}
}

func TestOpenPassesThroughALineItsKeyDoesntOpen(t *testing.T) {
	older, newer := fixtureKeys(t)
	underOlder := strings.TrimPrefix(lines(seal(t, crypt.NewRing(older), "secret\n"))[0], "L1:bebbd409:")
	forged := "L1:7a7b2a85:" + underOlder + "\n"

	got := string(crypt.NewRing(older, newer).Open([]byte(forged)))

	if got != forged {
		t.Errorf("Open(%q), a line 7a7b2a85 didn't seal = %q, want it unchanged", forged, got)
	}
}

func TestOpenPassesThroughEveryLineUnderAnEmptyRing(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, crypt.NewRing(newer), "secret\n")

	got := string(crypt.Ring{}.Open([]byte(stored)))

	if got != stored {
		t.Errorf("Open(%q) under an empty ring = %q, want it unchanged", stored, got)
	}
}

func TestSealLeavesALineInStoredFormAsItIs(t *testing.T) {
	older, newer := fixtureKeys(t)
	stored := seal(t, crypt.NewRing(older), "under the older key\n")

	got := sealOver(t, crypt.NewRing(newer), stored, "")

	if got != stored {
		t.Errorf("Seal(%q) under a ring without its key = %q, want it unchanged", stored, got)
	}
}

func TestSealWithNoKeyKeepsAFileOfStoredLines(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, crypt.NewRing(newer), "one\n\ntwo")

	got := sealOver(t, crypt.Ring{}, stored, "")

	if got != stored {
		t.Errorf("Seal(%q) with no key = %q, want it unchanged", stored, got)
	}
}

func TestSealRefusesAPlainLineWithNoKey(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, crypt.NewRing(newer), "one\n")

	_, err := crypt.Ring{}.Seal(crypt.File{Plain: []byte(stored + "plain\n"), Prior: []byte(stored)})

	if !errors.Is(err, crypt.ErrLocked) {
		t.Errorf("Seal(a plain line) with no key error = %v, want ErrLocked", err)
	}
}

func TestSealSealsALineThatOnlyLooksStored(t *testing.T) {
	_, newer := fixtureKeys(t)
	real := lines(seal(t, crypt.NewRing(newer), "x\n"))[0]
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
	ring := crypt.NewRing(newer)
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
	prior := seal(t, crypt.NewRing(older), "one\ntwo\nthree\n")

	got := sealOver(t, crypt.NewRing(older, newer), "one\nTWO\nthree\n", prior)

	was, now := lines(prior), lines(got)
	if now[0] != was[0] || now[2] != was[2] {
		t.Errorf("Seal over %q = %q, want lines 1 and 3 kept under the older key", prior, got)
	}
	if !strings.HasPrefix(now[1], "L1:7a7b2a85:") {
		t.Errorf("Seal over %q = %q, want line 2 sealed with the newest key, 7a7b2a85", prior, got)
	}
}

func TestSealTakesRepeatedLinesFromThePriorVersionInOrder(t *testing.T) {
	older, newer := fixtureKeys(t)
	underOlder := lines(seal(t, crypt.NewRing(older), "x\n"))[0]
	underNewer := lines(seal(t, crypt.NewRing(newer), "x\n"))[0]
	tests := []struct {
		name  string
		prior string
	}{
		{"the older key's first", underOlder + "\n" + underNewer + "\n"},
		{"the newer key's first", underNewer + "\n" + underOlder + "\n"},
	}
	ring := crypt.NewRing(older, newer)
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
	prior := seal(t, crypt.NewRing(older), "x\n")

	got := sealOver(t, crypt.NewRing(older, newer), "x\nx\n", prior)

	now := lines(got)
	if now[0] != lines(prior)[0] || !strings.HasPrefix(now[1], "L1:7a7b2a85:") {
		t.Errorf("Seal(%q over %q) = %q, want the first kept and the second sealed with 7a7b2a85", "x\nx\n", prior, got)
	}
}

func TestSealReusesNothingFromAPriorVersionNoKeyOpens(t *testing.T) {
	older, newer := fixtureKeys(t)
	prior := seal(t, crypt.NewRing(older), "x\n")

	got := sealOver(t, crypt.NewRing(newer), "x\n", prior)

	if want := seal(t, crypt.NewRing(newer), "x\n"); got != want {
		t.Errorf("Seal(%q over %q) under a ring without its key = %q, want %q", "x\n", prior, got, want)
	}
}

func FuzzSealThenOpen(f *testing.F) {
	for _, seed := range []string{"", "\n", "one\ntwo", "a\r\n\r\n", "\xff\x00\n", "L1:7a7b2a85:AAAAAAAAAAAAAAAAAAAAAA\n"} {
		f.Add(seed)
	}
	r, err := crypt.DecodeRing([]byte(fixtureRing))
	if err != nil {
		f.Fatalf("DecodeRing(the fixture) error = %v", err)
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
