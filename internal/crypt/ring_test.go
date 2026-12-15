package crypt_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
)

func ids(r crypt.Ring) []crypt.KeyID {
	var out []crypt.KeyID
	for _, k := range r.Keys() {
		out = append(out, k.ID())
	}
	return out
}

func TestNewKeyMakesAKeyWithAnIDOf8LowerCaseHexDigits(t *testing.T) {
	made := time.Date(2026, 12, 15, 21, 0, 0, 0, time.FixedZone("CET", 3600))

	k := newKey(t, made)

	if !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(string(k.ID())) {
		t.Errorf("NewKey(%v).ID() = %q, want 8 lower-case hex digits", made, k.ID())
	}
	if !k.Made().Equal(made) || k.Made().Location() != time.UTC {
		t.Errorf("NewKey(%v).Made() = %v, want the same instant in UTC", made, k.Made())
	}
}

func TestNewKeyMakesADifferentKeyEachTime(t *testing.T) {
	made := time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC)
	a, b := newKey(t, made), newKey(t, made)

	if a.ID() == b.ID() {
		t.Errorf("NewKey twice gave the id %s both times, want two keys", a.ID())
	}
}

func TestRingOrdersItsKeysByWhenMadeThenByID(t *testing.T) {
	early := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	first := newKey(t, early)
	tiedA, tiedB := newKey(t, late), newKey(t, late)
	lowTie, highTie := tiedA, tiedB
	if highTie.ID() < lowTie.ID() {
		lowTie, highTie = highTie, lowTie
	}

	r := crypt.NewRing(highTie).Merge(crypt.NewRing(lowTie)).Add(first)

	want := []crypt.KeyID{first.ID(), lowTie.ID(), highTie.ID()}
	if got := ids(r); !slices.Equal(got, want) {
		t.Errorf("ring ids = %v, want %v", got, want)
	}
	if newest, ok := r.Newest(); !ok || newest.ID() != highTie.ID() {
		t.Errorf("Newest() = %v, %t; want %s", newest, ok, highTie.ID())
	}
}

func TestRingMergeHoldsAKeyBothRingsHoldOnce(t *testing.T) {
	made := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	a, b, c := newKey(t, made), newKey(t, made.Add(time.Hour)), newKey(t, made.Add(2*time.Hour))

	got := ids(crypt.NewRing(a, b).Merge(crypt.NewRing(b, c)).Add(a))

	if want := []crypt.KeyID{a.ID(), b.ID(), c.ID()}; !slices.Equal(got, want) {
		t.Errorf("{a b} merged with {b c}, then a added = %v, want %v", got, want)
	}
}

func TestRingMergeLeavesBothRingsAsTheyWere(t *testing.T) {
	older, newer := fixtureKeys(t)
	r, o := crypt.NewRing(older), crypt.NewRing(newer)

	_ = r.Merge(o)

	if len(r.Keys()) != 1 || len(o.Keys()) != 1 {
		t.Errorf("after a merge the rings hold %v and %v, want a key each", r, o)
	}
}

func TestAnEmptyRingHasNoNewestKey(t *testing.T) {
	if k, ok := (crypt.Ring{}).Newest(); ok {
		t.Errorf("Ring{}.Newest() = %v, true; want none", k)
	}
}

func TestEncodeRingPinsItsFormat(t *testing.T) {
	r, err := crypt.DecodeRing([]byte(fixtureRing))
	if err != nil {
		t.Fatalf("DecodeRing(the fixture) error = %v", err)
	}

	got, err := crypt.EncodeRing(r)

	if err != nil || string(got) != fixtureRing {
		t.Errorf("EncodeRing(the fixture) = %s, %v; want\n%s", got, err, fixtureRing)
	}
}

func TestEncodeRingWritesAnEmptyRingAsNoKeys(t *testing.T) {
	got, err := crypt.EncodeRing(crypt.Ring{})

	if want := `{"keys":[]}`; err != nil || string(got) != want {
		t.Errorf("EncodeRing(Ring{}) = %s, %v; want %s", got, err, want)
	}
}

func TestDecodeRingGivesBackWhatEncodeRingWrote(t *testing.T) {
	made := time.Date(2026, 12, 15, 21, 30, 15, 123456789, time.UTC)
	r := crypt.NewRing(newKey(t, made), newKey(t, made.Add(time.Minute)))
	sealed := seal(t, r, "secret\n")
	encoded, err := crypt.EncodeRing(r)
	if err != nil {
		t.Fatalf("EncodeRing(%v) error = %v", r, err)
	}

	got, err := crypt.DecodeRing(encoded)

	if err != nil {
		t.Fatalf("DecodeRing(%s) error = %v", encoded, err)
	}
	if !slices.Equal(ids(got), ids(r)) {
		t.Errorf("DecodeRing(EncodeRing(%v)) = %v, want the same keys", r, got)
	}
	for i, k := range got.Keys() {
		if !k.Made().Equal(r.Keys()[i].Made()) {
			t.Errorf("DecodeRing(EncodeRing(%v)) key %s made %v, want %v", r, k.ID(), k.Made(), r.Keys()[i].Made())
		}
	}
	if opened := string(got.Open([]byte(sealed))); opened != "secret\n" {
		t.Errorf("the decoded ring opens %q as %q, want %q", sealed, opened, "secret\n")
	}
}

func TestDecodeRingRefuses(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{"text that isn't JSON", `keys`},
		{"a key whose id isn't its own", `{"keys":[{"id":"00000000","made":"2026-12-01T09:00:00Z","key":"AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8gISIjJCUmJygpKissLS4vMDEyMzQ1Njc4OTo7PD0+Pw=="}]}`},
		{"a key of 32 bytes", `{"keys":[{"id":"bebbd409","made":"2026-12-01T09:00:00Z","key":"AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if r, err := crypt.DecodeRing([]byte(tt.json)); err == nil {
				t.Errorf("DecodeRing(%s) = %v, want refused", tt.json, r)
			}
		})
	}
}

func TestKeysAndRingsKeepTheirSecretsOutOfPrint(t *testing.T) {
	older, newer := fixtureKeys(t)
	ring := crypt.NewRing(older, newer)
	tests := []struct {
		name  string
		value any
		want  string
	}{
		{"a key", older, "project key bebbd409"},
		{"a ring", ring, "ring [bebbd409 7a7b2a85]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
				if got := fmt.Sprintf(verb, tt.value); got != tt.want {
					t.Errorf("Sprintf(%q) = %q, want %q", verb, got, tt.want)
				}
			}
			var log bytes.Buffer
			slog.New(slog.NewTextHandler(&log, nil)).Info("held", "it", tt.value)
			if !strings.Contains(log.String(), fmt.Sprintf("it=%q", tt.want)) {
				t.Errorf("a log line holding it = %q, want it=%q", log.String(), tt.want)
			}
		})
	}
}
