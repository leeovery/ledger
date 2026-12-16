package crypt

// align pairs the elements of a with those of b along a longest common
// subsequence: for each element of a, the index of the element of b it is
// paired with, or -1. It is Myers' diff, in linear space (E. Myers, "An
// O(ND) Difference Algorithm and Its Variations", 1986): its time grows with
// the length of the sequences times the edits between them, so a file with
// a few lines changed aligns at once, however long.
func align(a, b []int) []int {
	match := make([]int, len(a))
	for i := range match {
		match[i] = -1
	}
	alignFrom(a, b, 0, 0, match)
	return match
}

// alignFrom pairs a with b in match, where a starts at element ao of the
// whole sequence and b at element bo.
func alignFrom(a, b []int, ao, bo int, match []int) {
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		match[ao] = bo
		a, b, ao, bo = a[1:], b[1:], ao+1, bo+1
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		match[ao+len(a)-1] = bo + len(b) - 1
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	if len(a) == 0 || len(b) == 0 {
		return
	}
	// Both differ at each end, so at least two edits part them, and each
	// side of the middle snake needs fewer: the recursion ends.
	x, y, u, v := middleSnake(a, b)
	alignFrom(a[:x], b[:y], ao, bo, match)
	for i := range u - x {
		match[ao+x+i] = bo + y + i
	}
	alignFrom(a[u:], b[v:], ao+u, bo+v, match)
}

// middleSnake is the run of equal elements, a[x:u] and b[y:v], halfway
// along a shortest edit script from a to b: found by following the
// furthest-reaching paths forward from the start and back from the end,
// one edit at a time, until they overlap. Diagonal k holds the points
// where x - y is k.
func middleSnake(a, b []int) (x, y, u, v int) {
	n, m := len(a), len(b)
	delta := n - m
	odd := delta%2 != 0
	most := (n + m + 1) / 2
	off := most + 1
	// forward[off+k] is the furthest x the forward paths reach on diagonal
	// k; back[off+c] the least x the backward paths reach on diagonal
	// delta+c.
	forward := make([]int, 2*most+3)
	back := make([]int, 2*most+3)
	back[off-1] = n
	for d := 0; d <= most; d++ {
		for k := -d; k <= d; k += 2 {
			if k == -d || (k != d && forward[off+k-1] < forward[off+k+1]) {
				x = forward[off+k+1]
			} else {
				x = forward[off+k-1] + 1
			}
			y = x - k
			u, v = x, y
			for u < n && v < m && a[u] == b[v] {
				u, v = u+1, v+1
			}
			forward[off+k] = u
			if odd && k-delta >= -(d-1) && k-delta <= d-1 && u >= back[off+k-delta] {
				return x, y, u, v
			}
		}
		for c := -d; c <= d; c += 2 {
			k := c + delta
			if c == d || (c != -d && back[off+c-1] < back[off+c+1]) {
				u = back[off+c-1]
			} else {
				u = back[off+c+1] - 1
			}
			v = u - k
			x, y = u, v
			for x > 0 && y > 0 && a[x-1] == b[y-1] {
				x, y = x-1, y-1
			}
			back[off+c] = x
			if !odd && k >= -d && k <= d && x <= forward[off+k] {
				return x, y, u, v
			}
		}
	}
	panic("crypt: no middle snake within (n+m+1)/2 edits, which Myers proves can't happen")
}
