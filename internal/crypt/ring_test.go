package crypt_test

import (
	"bytes"
	"errors"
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

func merge(t *testing.T, r, o crypt.Ring) crypt.Ring {
	t.Helper()
	merged, err := r.Merge(o)
	if err != nil {
		t.Fatalf("%v.Merge(%v) error = %v", r, o, err)
	}
	return merged
}

func add(t *testing.T, r crypt.Ring, k crypt.Key) crypt.Ring {
	t.Helper()
	added, err := r.Add(k)
	if err != nil {
		t.Fatalf("%v.Add(%v) error = %v", r, k, err)
	}
	return added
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

	r := add(t, merge(t, ringOf(t, highTie), ringOf(t, lowTie)), first)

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

	got := ids(add(t, merge(t, ringOf(t, a, b), ringOf(t, b, c)), a))

	if want := []crypt.KeyID{a.ID(), b.ID(), c.ID()}; !slices.Equal(got, want) {
		t.Errorf("{a b} merged with {b c}, then a added = %v, want %v", got, want)
	}
}

func TestRingMergeLeavesBothRingsAsTheyWere(t *testing.T) {
	older, newer := fixtureKeys(t)
	r, o := ringOf(t, older), ringOf(t, newer)

	_ = merge(t, r, o)

	if len(r.Keys()) != 1 || len(o.Keys()) != 1 {
		t.Errorf("after a merge the rings hold %v and %v, want a key each", r, o)
	}
}

func TestRingRefusesAKeyWhoseIDItGivesAnotherKey(t *testing.T) {
	clash, err := crypt.DecodeRing([]byte(clashingRings[0]))
	if err != nil {
		t.Fatalf("DecodeRing(%s) error = %v", clashingRings[0], err)
	}
	other, err := crypt.DecodeRing([]byte(clashingRings[1]))
	if err != nil {
		t.Fatalf("DecodeRing(%s) error = %v", clashingRings[1], err)
	}
	theirs := other.Keys()[0]
	tests := []struct {
		name string
		run  func() (crypt.Ring, error)
	}{
		{"on a merge", func() (crypt.Ring, error) { return clash.Merge(other) }},
		{"on an add", func() (crypt.Ring, error) { return clash.Add(theirs) }},
		{"on a new ring", func() (crypt.Ring, error) { return crypt.NewRing(clash.Keys()[0], theirs) }},
		{"on decoding one ring", func() (crypt.Ring, error) {
			return crypt.DecodeRing([]byte(strings.Replace(clashingRings[0], "]}", ",", 1) + strings.TrimPrefix(clashingRings[1], `{"keys":[`)))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.run()

			if !errors.Is(err, crypt.ErrIDTaken) {
				t.Errorf("two keys with the id 73932828 = %v, %v; want ErrIDTaken", got, err)
			}
		})
	}
}

func TestRingMergeRefusesOneKeyMadeAtTwoTimesEitherWay(t *testing.T) {
	older, _ := fixtureKeys(t)
	later, err := crypt.DecodeRing([]byte(strings.Replace(fixtureRing, "2026-12-01T09:00:00Z", "2026-12-20T09:00:00Z", 1)))
	if err != nil {
		t.Fatalf("DecodeRing(the fixture, made later) error = %v", err)
	}
	early := ringOf(t, older)
	tests := []struct {
		name string
		run  func() (crypt.Ring, error)
	}{
		{"the earlier ring first", func() (crypt.Ring, error) { return early.Merge(later) }},
		{"the later ring first", func() (crypt.Ring, error) { return later.Merge(early) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.run()

			if !errors.Is(err, crypt.ErrIDTaken) {
				t.Errorf("bebbd409 made at two times, merged = %v, %v; want ErrIDTaken", got, err)
			}
		})
	}
}

func TestRingRefusesTheZeroKey(t *testing.T) {
	older, _ := fixtureKeys(t)
	tests := []struct {
		name string
		run  func() (crypt.Ring, error)
	}{
		{"on a new ring", func() (crypt.Ring, error) { return crypt.NewRing(crypt.Key{}) }},
		{"on an add", func() (crypt.Ring, error) { return ringOf(t, older).Add(crypt.Key{}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.run()

			if !errors.Is(err, crypt.ErrNoSecret) {
				t.Errorf("a ring given Key{} = %v, %v; want ErrNoSecret", got, err)
			}
		})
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

func TestEncodeRingRefusesAnEmptyRing(t *testing.T) {
	got, err := crypt.EncodeRing(crypt.Ring{})

	if !errors.Is(err, crypt.ErrEmptyRing) {
		t.Errorf("EncodeRing(Ring{}) = %s, %v; want ErrEmptyRing", got, err)
	}
}

func TestDecodeRingGivesBackWhatEncodeRingWrote(t *testing.T) {
	made := time.Date(2026, 12, 15, 21, 30, 15, 123456789, time.UTC)
	r := ringOf(t, newKey(t, made), newKey(t, made.Add(time.Minute)))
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

func TestDecodeRingRefusesARingWithNoKeys(t *testing.T) {
	r, err := crypt.DecodeRing([]byte(`{"keys":[]}`))

	if !errors.Is(err, crypt.ErrEmptyRing) {
		t.Errorf("DecodeRing(no keys) = %v, %v; want ErrEmptyRing", r, err)
	}
}

// verbs are every fmt verb a byte or a slice of them prints with.
var verbs = []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%o", "%b", "%x", "%X", "%c", "%U"}

func TestKeysAndRingsPrintAsTheirIDs(t *testing.T) {
	older, newer := fixtureKeys(t)
	ring := ringOf(t, older, newer)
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
			for _, verb := range verbs {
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

func TestNoVerbPrintsASecretHeldInsideAnotherValue(t *testing.T) {
	older, newer := fixtureKeys(t)
	ring := ringOf(t, older, newer)
	type holder struct {
		ring crypt.Ring
		key  crypt.Key
		keys []crypt.Key
	}
	tests := []struct {
		name  string
		value any
	}{
		{"the ring's keys", ring.Keys()},
		{"unexported fields", holder{ring: ring, key: newer, keys: ring.Keys()}},
		{"a pointer to unexported fields", &holder{ring: ring, key: newer, keys: ring.Keys()}},
		{"a map of keys", map[string]crypt.Key{"older": older}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, verb := range verbs {
				got := fmt.Sprintf(verb, tt.value)
				for _, secret := range fixtureSecrets() {
					if part := shown(verb, secret[8:16]); strings.Contains(got, part) {
						t.Errorf("Sprintf(%q) = %q, want no secret; it holds %q", verb, got, part)
					}
				}
			}
		})
	}
}

// shown is the bytes b as verb prints a slice of them, without the brackets,
// braces or quotes around them.
func shown(verb string, b []byte) string {
	return strings.Trim(strings.TrimPrefix(fmt.Sprintf(verb, b), "[]byte{"), `[]{}"`)
}
