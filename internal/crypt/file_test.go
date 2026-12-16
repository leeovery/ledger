package crypt_test

import (
	"errors"
	"slices"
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

func TestOpenedSaysWhetherItLeftALineSealed(t *testing.T) {
	older, newer := fixtureKeys(t)
	underOlder := seal(t, ringOf(t, older), "secret\n")
	forged := "L1:7a7b2a85:" + strings.TrimPrefix(underOlder, "L1:bebbd409:")
	pastedAsText := sealOver(t, ringOf(t, older, newer), underOlder, "")
	tests := []struct {
		name   string
		stored string
		want   bool
	}{
		{"every line opened", seal(t, ringOf(t, newer), "one\ntwo\n"), false},
		{"plain lines", "one\ntwo\n", false},
		{"a line under a key the ring doesn't hold", "plain\n" + underOlder, true},
		{"a line its key doesn't open", forged, true},
		{"a stored line pasted in and sealed as text", pastedAsText, false},
	}
	ring := ringOf(t, newer)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, got := ring.Opened([]byte(tt.stored)); got != tt.want {
				t.Errorf("Opened(%q) left a line sealed = %v, want %v", tt.stored, got, tt.want)
			}
		})
	}
}

func TestSealLeavesAStoredLineUnderAKeyTheRingDoesntHoldAsItIs(t *testing.T) {
	older, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, older), "under the older key\n")

	got := sealOver(t, ringOf(t, newer), stored, "")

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

func TestSealWithNoKeyKeepsAFileOfStoredLines(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "one\n\ntwo")

	got := sealOver(t, crypt.Ring{}, stored, "")

	if got != stored {
		t.Errorf("Seal(%q) with no key = %q, want it unchanged", stored, got)
	}
}

func TestSealRefusesAPlainLineWithNoKey(t *testing.T) {
	_, newer := fixtureKeys(t)
	stored := seal(t, ringOf(t, newer), "one\n")

	_, err := crypt.Ring{}.Seal(crypt.File{Plain: []byte(stored + "plain\n"), Prior: []byte(stored)})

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

func TestSealWithSealsWithTheSealingRingsNewestAndKeepsLinesAnyKeyHereOpens(t *testing.T) {
	older, newer := fixtureKeys(t)
	held, sealing := ringOf(t, older, newer), ringOf(t, older)
	prior := seal(t, ringOf(t, newer), "kept\n")

	got, err := held.SealWith(sealing, crypt.File{Plain: []byte("kept\nnew\n"), Prior: []byte(prior)})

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
