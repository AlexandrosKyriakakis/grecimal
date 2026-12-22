package grecimal

//go:noescape
func add512(dst, x, y []int64) bool

//go:noescape
func sub512(dst, x, y []int64) bool

//go:noescape
func mul512(dst, x, y []int64) bool

// mix64 sets dst to x*a + y*b for a positive multiple of 4 rows and returns the number of rows. It stops before
// the 4 rows where a product or a sum does not fit int64, so the inputs are intact from there on.
//
//go:noescape
func mix64(dst, x, y []int64, a, b int64) int

// mix512 sets dst to x*a + y*b for a positive multiple of 8 rows and reports whether every result fits int64.
// One of a and b is 1 or -1, and fa and fb are the same numbers.
//
//go:noescape
func mix512(dst, x, y []int64, a, b int64, fa, fb float64) bool

// dot128 and dot512 take a positive multiple of 8 rows, at most chunk. The two's complement total is right if
// ok is true. dot128 fails if a partial sum needs more than 128 bits, dot512 if a product reaches about 2^111.
//
//go:noescape
func dot128(x, y []int64) (lo, hi uint64, ok bool)

//go:noescape
func dot512(x, y []int64) (lo, hi uint64, ok bool)

// whole computes a positive multiple of 8 rows without rescaling and reports whether every result fits int64.
func whole(dst, x, y []int64, op uint8) bool {
	switch {
	case useAVX512 && op == addRows:
		return add512(dst, x, y)
	case useAVX512 && op == subRows:
		return sub512(dst, x, y)
	case useAVX512:
		return mul512(dst, x, y)
	case op == addRows:
		return add64(dst, x, y)
	case op == subRows:
		return sub64(dst, x, y)
	}
	return mul64(dst, x, y)
}

// mixed sets dst to x*a + y*b or x*a - y*b, where a or b is 1, for the first rows and returns their number. ok is
// false if a result does not fit int64.
func mixed(dst, x, y []int64, a, b uint64, op uint8) (rows int, ok bool) {
	c, f := int64(b), float64(b)
	if op == subRows {
		c, f = -c, -f
	}
	k := len(x) &^ 7
	switch {
	case k == 0:
		return 0, true
	case useAVX512:
		return k, mix512(dst[:k], x[:k], y[:k], int64(a), c, float64(a), f)
	case a|b >= 1<<63:
		return 0, true
	}
	return mix64(dst[:k], x[:k], y[:k], int64(a), c), true
}

// dotRows returns the total of the first rows and their number.
func dotRows(x, y []int64, p uint8) (total, int) {
	k := len(x) &^ 7
	if p > MaxPrec {
		return widen(dot64(x, y, p)), len(x)
	}
	if k == 0 {
		return total{}, 0
	}
	var lo, hi uint64
	ok := false
	if useAVX512 && k >= 32 {
		lo, hi, ok = dot512(x[:k], y[:k])
	}
	if !ok {
		lo, hi, ok = dot128(x[:k], y[:k])
	}
	if !ok {
		return total{}, 0
	}
	return total{lo, hi, uint64(int64(hi) >> 63)}, k
}
