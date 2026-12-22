package grecimal

import (
	"math/bits"
	"os"
	"unsafe"
)

// slowMul reports a Neoverse N1 (AWS Graviton2, Google T2A), which starts a MUL every 3 cycles and a SMULH every 4.
// Later cores start two per cycle.
var slowMul = isN1(os.ReadFile("/sys/devices/system/cpu/cpu0/regs/identification/midr_el1"))

// isN1 looks for implementer 0x41 and part 0xd0c in a register that Linux prints as 0x00000000413fd0c1.
func isN1(midr []byte, _ error) bool {
	return len(midr) > 16 && string(midr[10:12]) == "41" && string(midr[14:17]) == "d0c"
}

// mix64 sets dst to x*m + y or x*m - y for a positive multiple of 4 rows and returns the number of rows. It
// stops before the 4 rows where a value of x is outside +-limit or a result does not fit int64, so the inputs are
// intact from there on.
//
//go:noescape
func mix64(dst, x, y []int64, m int64, limit uint64, op uint8) (rows int)

// mix32 sets dst to x*m + y, x*m - y or x*y, where m fits int32, in blocks of at most 256 rows. It takes a
// positive multiple of 8 rows and returns the number of rows before the first block where a factor does not fit
// int32 or a result int64. The rows of that block are undefined in dst.
//
//go:noescape
func mix32(dst, x, y []int64, m int64, op uint8) (rows int)

// dot32 and dot128 take a positive multiple of 8 rows, at most chunk, and return their total. dot32 covers the
// rows before the first block where a factor does not fit int32 or the sum of 4 products int64. dot128 fails if a
// partial sum needs more than 128 bits.
//
//go:noescape
func dot32(x, y []int64) (t total, rows int)

//go:noescape
func dot128(x, y []int64) (t total, ok bool)

// add64, sub64 and mul64 take a positive multiple of 8 rows and report whether every result fits int64.
//
//go:noescape
func add64(dst, x, y []int64) bool

//go:noescape
func sub64(dst, x, y []int64) bool

//go:noescape
func mul64(dst, x, y []int64) bool

// long is the number of rows from which on the int32 kernels are tried. Where they stop, the exact kernels do the
// next 4*long rows, so columns with many large values lose little.
const long = 1024

// large reports whether v or w does not fit int32.
func large(v, w int64) bool { return uint64((v+1<<31)|(w+1<<31)) >= 1<<32 }

// add, sub and mul set dst to x + y, x - y and x*y for 1 to chunk rows and report whether every result fits int64.
func add(dst, x, y *int64, n int) bool { return rows(dst, x, y, n, addRows) }
func sub(dst, x, y *int64, n int) bool { return rows(dst, x, y, n, subRows) }
func mul(dst, x, y *int64, n int) bool { return rows(dst, x, y, n, mulRows) }

// mix does the same for x*10^k + y, or x*10^k - y if op is 1, or y - x*10^k if op is 2.
func mix(dst, x, y *int64, n int, k, op uint8) bool {
	d, v, w := unsafe.Slice(dst, n), unsafe.Slice(x, n), unsafe.Slice(y, n)
	i, m, o := 0, int64(divisors[k&31]), op
	if op == 2 { // y - x*m is x*-m + y
		m, o = -m, addRows
	}
	if k < 19 { // 10^19 does not fit int64
		i = mixed(d, v, w, m, o)
	}
	return i == n || mixExact(&d[i], &v[i], &w[i], n-i, k, op)
}

func rows(dst, x, y *int64, n int, op uint8) bool {
	d, v, w := unsafe.Slice(dst, n), unsafe.Slice(x, n), unsafe.Slice(y, n)
	k, ok := n&^7, true
	if k != 0 {
		ok = whole(d[:k], v[:k], w[:k], op)
	}
	var bad int64
	var high uint64
	if op == mulRows {
		for ; k < n; k++ {
			h, l := signedMul(v[k], w[k])
			high |= h ^ uint64(int64(l)>>63)
			d[k] = int64(l)
		}
	}
	for ; k < n; k++ {
		a, b := v[k], w[k]
		r := a + b
		if op == addRows {
			bad |= (a ^ r) & (b ^ r)
		} else {
			r = a - b
			bad |= (a ^ b) & (a ^ r)
		}
		d[k] = r
	}
	return ok && bad >= 0 && high == 0
}

// signedMul returns x*y in two's complement.
func signedMul(x, y int64) (hi, lo uint64) {
	h, l := bits.Mul64(uint64(x), uint64(y))
	return h - uint64(x>>63&y) - uint64(y>>63&x), l
}

// whole computes a positive multiple of 8 rows without rescaling and reports whether every result fits int64.
func whole(dst, x, y []int64, op uint8) bool {
	switch {
	case op == addRows:
		return add64(dst, x, y)
	case op == subRows:
		return sub64(dst, x, y)
	case len(x) < long || overlap(dst, x) || overlap(dst, y):
		return mul64(dst, x, y)
	}
	return blocks(dst, x, y, y, 0, 0, op) == len(x)
}

// mixed sets dst to x*m + y or x*m - y for the first rows and returns their number. The other rows are fewer than 4 or
// have a product or a result that does not fit int64.
func mixed(dst, x, y []int64, m int64, op uint8) int {
	k := len(x) &^ 3
	if k == 0 {
		return 0
	}
	dst, x, y = dst[:k], x[:k], y[:k]
	a := size(m)
	limit := (1<<63 - 1) / a
	if a >= 1<<31 || k < long || overlap(dst, x) || overlap(dst, y) {
		return mix64(dst, x, y, m, limit, op)
	}
	return blocks(dst, x, y, x, m, limit, op)
}

// blocks sets dst to x*m + y, x*m - y or x*y and returns the number of rows before a result that does not fit. dst
// must not overlap x and y, because the exact kernels compute again what mix32 has written after its last row. x and
// factor are what must fit int32.
func blocks(dst, x, y, factor []int64, m int64, limit uint64, op uint8) (rows int) {
	for {
		if k := (len(x) - rows) &^ 7; k > 0 && !large(x[rows], factor[rows]) {
			rows += mix32(dst[rows:][:k], x[rows:][:k], y[rows:][:k], m, op)
		}
		k := min(len(x)-rows, 4*long)
		if k == 0 {
			return rows
		}
		d, s, t := dst[rows:][:k], x[rows:][:k], y[rows:][:k]
		if op != mulRows {
			if done := mix64(d, s, t, m, limit, op); done < k {
				return rows + done
			}
		} else if !mul64(d, s, t) {
			return rows
		}
		rows += k
	}
}

func overlap(x, y []int64) bool {
	p, q := uintptr(unsafe.Pointer(&x[0])), uintptr(unsafe.Pointer(&y[0]))
	return max(p, q)-min(p, q) < uintptr(8*len(x))
}

func dropped(dst, x, y []int64, p uint8) bool { return dropEach(dst, x, y, p) }

func dotDropped(x, y []int64, p uint8) (Decimal, error) { return dotPieces(total{}, x, y, p) }

// fewDropped reports whether one call of dot64 can add n rows, however many digits it drops.
func fewDropped(n int) bool { return n <= 16 }

// dot returns the sum of 1 to chunk products.
func dot(x, y *int64, n int) (t total) {
	v, w := unsafe.Slice(x, n), unsafe.Slice(y, n)
	k := n &^ 7
	switch ok := true; {
	case k == 0:
	case k >= long:
		t, k = dotBlocks(v[:k], w[:k])
	default:
		if t, ok = dot128(v[:k], w[:k]); !ok {
			return dotExact(x, y, n)
		}
	}
	for ; k < n; k++ {
		h, l := signedMul(v[k], w[k])
		t = t.add(total{l, h, uint64(int64(h) >> 63)})
	}
	return t
}

// dotBlocks returns the total of the first rows and their number. It uses the int32 kernel like blocks.
func dotBlocks(x, y []int64) (t total, rows int) {
	for rows < len(x) {
		if !large(x[rows], y[rows]) {
			u, k := dot32(x[rows:], y[rows:])
			t, rows = t.add(u), rows+k
		}
		if k := min(len(x)-rows, 4*long); k > 0 {
			u, ok := dot128(x[rows:][:k], y[rows:][:k])
			if !ok {
				break
			}
			t, rows = t.add(u), rows+k
		}
	}
	return t, rows
}
