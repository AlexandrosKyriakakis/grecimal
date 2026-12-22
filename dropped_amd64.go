package grecimal

import "math/bits"

// mulFew512 and mulMany512 set dst to x*y/d, truncated, and report whether every result fits int64. mulFew512 is for
// up to 12 dropped digits, mulMany512 for more.
//
//go:noescape
func mulFew512(dst, x, y []int64, c *drop) bool

//go:noescape
func mulMany512(dst, x, y []int64, c *drop) bool

// dotFew512 and dotMany512 add up x*y/d, truncated, for the same numbers of digits. The total is
// s1*2^(a+b) + s2*2^b + s3, where 8 rows, or less at the end, have added 8*magic to s1, s2 and, in dotFew512, s3.
//
//go:noescape
func dotFew512(x, y []int64, c *drop) (s1, s2, s3 int64)

//go:noescape
func dotMany512(x, y []int64, c *drop) (s1, s2, s3 int64)

// mulFew256 and dotFew256 take a positive multiple of 4 rows and up to 11 and 12 digits. They return the number of
// rows before the first 4 that they cannot decide: a factor is beyond 2^51, a result close to or beyond the limits of
// Mul, or a product for Dot beyond about 2^101. The total is s1*2^b + s2, where each row has added magic-1 to both.
//
//go:noescape
func mulFew256(dst, x, y []int64, c *drop) int

//go:noescape
func dotFew256(x, y []int64, c *drop) (s1, s2 int64, rows int)

const magic = 0x4338000000000000 // the bits of 1.5*2^52

// dropped sets dst to x*y without the last p-19 digits and reports whether every result fits int64.
func dropped(dst, x, y []int64, p uint8) bool {
	k := p - MaxPrec
	c := &drops[k&31]
	switch {
	case useAVX512 && k <= 12:
		return mulFew512(dst, x, y, c)
	case useAVX512:
		return mulMany512(dst, x, y, c)
	case k > 12:
		return dropExact(dst, x, y, p)
	case !useAVX2 || k == 12 || len(x) < 4:
		return dropEach(dst, x, y, p)
	}
	for step := 64; ; step *= 2 { // rows for dropEach after the kernel stops, as in dotDropped
		if n := len(x) &^ 3; n != 0 && size(x[0])|size(y[0]) < 1<<51 {
			if n = mulFew256(dst[:n], x[:n], y[:n], c); n >= 8 {
				step = 4
			}
			dst, x, y = dst[n:], x[n:], y[n:]
		}
		if len(x) <= step {
			return len(x) == 0 || dropEach(dst, x, y, p)
		}
		if !dropEach(dst[:step], x[:step], y[:step], p) {
			return false
		}
		dst, x, y = dst[step:], x[step:], y[step:]
	}
}

// fewDropped reports whether dot64 is faster for n rows than the start of a kernel.
func fewDropped(n int) bool { return n < 3 || n < 8 && !useAVX512 }

// dotDropped adds up the products without their last p-19 digits.
func dotDropped(x, y []int64, p uint8) (Decimal, error) {
	const most = 2048 // rows whose digits, up to 2^51, add up to an int64
	k := p - MaxPrec
	c := &drops[k&31]
	var t total
	for useAVX512 {
		n := min(len(x), most)
		m := int64(n+7) &^ 7 * magic
		var s1, s2, s3 int64
		if k <= 12 {
			s1, s2, s3 = dotFew512(x[:n], y[:n], c)
			s3 -= m
		} else {
			s1, s2, s3 = dotMany512(x[:n], y[:n], c)
		}
		t = t.add(c.join(s1-m, s2-m, s3))
		if n == len(x) {
			return t.decimal(MaxPrec)
		}
		x, y = x[n:], y[n:]
	}
	// step is the number of rows for dot64 after the kernel stops. It grows while the kernel does not get on.
	room := min(chunk, 2<<(3*k))
	for step := min(256, room); useAVX2 && k <= 12 && len(x) >= 8; step = min(2*step, room) {
		if size(x[0])|size(y[0]) < 1<<51 {
			n := min(len(x)&^3, most)
			s1, s2, rows := dotFew256(x[:n], y[:n], c)
			m := int64(rows) * (magic - 1)
			t = t.add(c.join(0, s1-m, s2-m))
			x, y = x[rows:], y[rows:]
			if rows >= 8 {
				step = 4
			}
			if rows == most {
				continue
			}
		}
		if len(x) <= step {
			break
		}
		t = t.add(widen(dot64(x[:step], y[:step], p)))
		x, y = x[step:], y[step:]
	}
	return dotPieces(t, x, y, p)
}

// join returns s1*2^(a+b) + s2*2^b + s3 for s1*2^a + s2 below 2^127.
func (c *drop) join(s1, s2, s3 int64) total {
	a, b := c.a&63, c.b&63
	lo, k := bits.Add64(uint64(s1)<<a, uint64(s2), 0)
	hi := s1>>1>>(63-a) + s2>>63 + int64(k)
	l, k := bits.Add64(lo<<b, uint64(s3), 0)
	h, k := bits.Add64(uint64(hi)<<b|lo>>1>>(63-b), uint64(s3>>63), k)
	return total{l, h, uint64(hi>>1>>(63-b)+s3>>63) + k}
}
