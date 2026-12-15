package crypt_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
)

// fixtureRing is a ring of two keys whose secrets are the bytes 0x00 to 0x3f
// and 0x40 to 0x7f, as EncodeRing writes it.
const fixtureRing = `{"keys":[` +
	`{"id":"bebbd409","made":"2026-12-01T09:00:00Z","key":"AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8gISIjJCUmJygpKissLS4vMDEyMzQ1Njc4OTo7PD0+Pw=="},` +
	`{"id":"7a7b2a85","made":"2026-12-15T21:00:00Z","key":"QEFCQ0RFRkdISUpLTE1OT1BRUlNUVVZXWFlaW1xdXl9gYWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXp7fH1+fw=="}` +
	`]}`

// fixtureKeys are the fixture ring's keys, the older first.
func fixtureKeys(t *testing.T) (older, newer crypt.Key) {
	t.Helper()
	r, err := crypt.DecodeRing([]byte(fixtureRing))
	if err != nil {
		t.Fatalf("DecodeRing(the fixture) error = %v", err)
	}
	keys := r.Keys()
	if len(keys) != 2 {
		t.Fatalf("DecodeRing(the fixture) holds %d keys, want 2", len(keys))
	}
	return keys[0], keys[1]
}

// newKey is a fresh project key made at made.
func newKey(t *testing.T, made time.Time) crypt.Key {
	t.Helper()
	k, err := crypt.NewKey(made)
	if err != nil {
		t.Fatalf("NewKey(%v) error = %v", made, err)
	}
	return k
}

// seal is text sealed under r with no prior version.
func seal(t *testing.T, r crypt.Ring, text string) string {
	t.Helper()
	return sealOver(t, r, text, "")
}

// sealOver is text sealed under r over the prior stored version.
func sealOver(t *testing.T, r crypt.Ring, text, prior string) string {
	t.Helper()
	got, err := r.Seal(crypt.File{Plain: []byte(text), Prior: []byte(prior)})
	if err != nil {
		t.Fatalf("Seal(%q over %q) under %v error = %v", text, prior, r, err)
	}
	return string(got)
}

// lines are the lines of text, each without its newline.
func lines(text string) []string {
	var out []string
	for line := range bytes.Lines([]byte(text)) {
		out = append(out, string(bytes.TrimSuffix(line, []byte("\n"))))
	}
	return out
}
