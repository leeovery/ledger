package crypt_test

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/crypt"
)

// lcsLength is the length of a longest common subsequence of a and b, the
// slow way, to check Align against.
func lcsLength(a, b []int) int {
	row := make([]int, len(b)+1)
	for _, x := range a {
		diagonal := 0
		for j, y := range b {
			above := row[j+1]
			if x == y {
				row[j+1] = diagonal + 1
			} else {
				row[j+1] = max(row[j+1], row[j])
			}
			diagonal = above
		}
	}
	return row[len(b)]
}

// checkAlignment fails where match doesn't pair a with b along a longest
// common subsequence: each pair equal, both sides in order, and as many
// pairs as the longest has.
func checkAlignment(t *testing.T, a, b, match []int) {
	t.Helper()
	paired, last := 0, -1
	for i, j := range match {
		if j < 0 {
			continue
		}
		if j <= last || j >= len(b) || a[i] != b[j] {
			t.Fatalf("Align(%v, %v) = %v: element %d paired with %d, out of order or unequal", a, b, match, i, j)
		}
		paired, last = paired+1, j
	}
	if want := lcsLength(a, b); paired != want {
		t.Fatalf("Align(%v, %v) = %v pairs %d elements, want a longest common subsequence's %d", a, b, match, paired, want)
	}
}

func TestAlignPairsALongestCommonSubsequence(t *testing.T) {
	tests := []struct {
		name string
		a, b []int
		want []int
	}{
		{"both empty", nil, nil, []int{}},
		{"one empty", []int{1, 2}, nil, []int{-1, -1}},
		{"equal", []int{1, 2, 3}, []int{1, 2, 3}, []int{0, 1, 2}},
		{"a line added", []int{1, 9, 2}, []int{1, 2}, []int{0, -1, 1}},
		{"a line taken out", []int{1, 3}, []int{1, 2, 3}, []int{0, 2}},
		{"nothing shared", []int{1, 2}, []int{3, 4}, []int{-1, -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := crypt.Align(tt.a, tt.b); !slices.Equal(got, tt.want) {
				t.Errorf("Align(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

// TestAlignAgreesWithTheSlowWayOnRandomSequences runs Align over sequences
// of few values, so most repeat, as blank lines do, checked against the
// quadratic longest common subsequence.
func TestAlignAgreesWithTheSlowWayOnRandomSequences(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	random := func(n, values int) []int {
		s := make([]int, n)
		for i := range s {
			s[i] = r.IntN(values)
		}
		return s
	}
	for range 20000 {
		values := 1 + r.IntN(6)
		a, b := random(r.IntN(25), values), random(r.IntN(25), values)

		checkAlignment(t, a, b, crypt.Align(a, b))
	}
}

func TestAlignAgreesWithTheSlowWayOnAnEditedLongSequence(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	b := make([]int, 3000)
	for i := range b {
		b[i] = r.IntN(40)
	}
	a := slices.Clone(b)
	for range 30 {
		i := r.IntN(len(a))
		switch r.IntN(3) {
		case 0:
			a = slices.Delete(a, i, i+1)
		case 1:
			a = slices.Insert(a, i, r.IntN(40))
		default:
			a[i] = r.IntN(40)
		}
	}

	checkAlignment(t, a, b, crypt.Align(a, b))
}
