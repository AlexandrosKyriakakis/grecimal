package grecimal

import "unsafe"

// add, sub and mul set dst to x + y, x - y and x*y for 1 to chunk rows and report whether every result fits int64.
//
//go:noescape
func add(dst, x, y *int64, n int) bool

//go:noescape
func sub(dst, x, y *int64, n int) bool

//go:noescape
func mul(dst, x, y *int64, n int) bool

// mix does the same for x*10^k + y, or x*10^k - y if op is 1, or y - x*10^k if op is 2.
//
//go:noescape
func mix(dst, x, y *int64, n int, k, op uint8) bool

// dot returns the sum of 1 to chunk products.
//
//go:noescape
func dot(x, y *int64, n int) total

// dot128 is dot without AVX-512. It leaves partial sums of more than 128 bits to dotExact.
//
//go:noescape
func dot128(x, y *int64, n int) total

// dot256 and dot512 take a positive multiple of 8 rows. dot256 fails if a partial sum needs more than 128 bits.
//
//go:noescape
func dot256(x, y []int64) (lo, hi uint64, ok bool)

//go:noescape
func dot512(x, y []int64) (lo, hi, top uint64)

// dotWide is dot for more rows than that computes itself.
func dotWide(x, y *int64, n int) (t total) {
	k := n &^ 7
	xs, ys := unsafe.Slice(x, n), unsafe.Slice(y, n)
	if useAVX512 && hasIFMA {
		t.lo, t.hi, t.top = dot512(xs[:k], ys[:k])
	} else {
		ok := false
		if useAVX2 {
			t.lo, t.hi, ok = dot256(xs[:k], ys[:k])
			t.top = uint64(int64(t.hi) >> 63)
		}
		if !ok {
			return dot128(x, y, n)
		}
	}
	if k < n {
		t = t.add(dot(&xs[k], &ys[k], n-k))
	}
	return t
}

// sum256 and sumRust are sum64 for 0 to chunk rows.
//
//go:noescape
func sum256(x []int64, p uint8) Decimal

//go:noescape
func sumRust(x []int64, p uint8) Decimal
