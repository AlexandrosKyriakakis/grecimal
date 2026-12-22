package grecimal

import "math/bits"

// bound64 ORs the magnitudes of a positive multiple of 16 values.
//
//go:noescape
func bound64(x []int64) uint64

// dot128 takes a positive multiple of 8 rows. ok is false if a partial sum needs more than 128 bits, otherwise
// hi:lo is the two's complement total.
//
//go:noescape
func dot128(x, y []int64) (lo, hi uint64, ok bool)

// whole computes a positive multiple of 8 rows without rescaling and reports whether every result fits int64.
func whole(dst, x, y []int64, op uint8) bool {
	switch op {
	case addRows:
		return add64(dst, x, y)
	case subRows:
		return sub64(dst, x, y)
	}
	return mul64(dst, x, y)
}

// mixed sets dst to x*a + y*b or x*a - y*b, where a or b is 1, for the first rows and returns their number: 0 if
// a result could overflow, judging by the largest magnitudes alone.
func mixed(dst, x, y []int64, a, b uint64, op uint8) (rows int, ok bool) {
	h, l := bits.Mul64(bound(x), a)
	g, k := bits.Mul64(bound(y), b)
	if t, c := bits.Add64(l, k, 0); h|g|c != 0 || t >= 1<<63 {
		return 0, true
	}
	c, d := int64(a), int64(b)
	if op == subRows {
		d = -d
	}
	n, i := len(x), 0
	dst, y = dst[:n], y[:n]
	for ; i <= n-8; i += 8 {
		l, r, t := (*[8]int64)(x[i:]), (*[8]int64)(y[i:]), (*[8]int64)(dst[i:])
		t[0], t[1] = l[0]*c+r[0]*d, l[1]*c+r[1]*d
		t[2], t[3] = l[2]*c+r[2]*d, l[3]*c+r[3]*d
		t[4], t[5] = l[4]*c+r[4]*d, l[5]*c+r[5]*d
		t[6], t[7] = l[6]*c+r[6]*d, l[7]*c+r[7]*d
	}
	for ; i < n; i++ {
		dst[i] = x[i]*c + y[i]*d
	}
	return n, true
}

// bound returns at least the largest magnitude in s and at most about twice that.
func bound(s []int64) uint64 {
	var wide, rest uint64
	if k := len(s) &^ 15; k != 0 {
		wide, s = bound64(s[:k]), s[k:]
	}
	for _, v := range s {
		rest |= uint64(v ^ v>>63) // |v| or |v| - 1
	}
	return wide | (rest + 1)
}

// dotRows returns the total of the first rows and their number.
func dotRows(x, y []int64, p uint8) (total, int) {
	if p > MaxPrec {
		return widen(dot64(x, y, p)), len(x)
	}
	if k := len(x) &^ 7; k != 0 {
		if lo, hi, ok := dot128(x[:k], y[:k]); ok {
			return total{lo, hi, uint64(int64(hi) >> 63)}, k
		}
	}
	return total{}, 0
}
