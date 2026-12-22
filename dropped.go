package grecimal

import (
	"math"
	"math/bits"
	"runtime"
)

// drop has the constants to divide x*y by d = 10^k in floating point. TestDrops proves their bounds.
type drop struct {
	d          uint64
	last, half float64 // 1/d, at most 2^-54 of it too small or 2^-53 too large, and (d-1)/2
	down, low  float64 // 1/d or less, and less than 1/d by at least 1.5*2^-52 of it
	i1, e1     float64 // 1/d and d, times 2^-(a+b) and 2^(a+b)
	i2, e2     float64 // 1/d and d, times 2^-b and 2^b
	n2         uint64  // e2
	i12, e12   float64 // 1/d and d, times 2^-12 and 2^12, i12 too large by about 2^-50 of it
	a, b       uint64
}

var drops = func() (s [32]drop) {
	for k := 1; k <= maxPrec; k++ {
		d := divisors[k]
		f, a, b := float64(d), 64-k, 0
		if k <= 12 {
			a, b = 51, bits.LeadingZeros64(d)-13 // e2 has 51 bits
		}
		inv := 1 / f
		s[k] = drop{
			d: d, last: inv, half: (f - 1) / 2, down: inv, low: inv * (1 - 0x1.4p-51),
			i1: math.Ldexp(inv, -a-b), e1: math.Ldexp(f, a+b), i2: math.Ldexp(inv, -b), e2: math.Ldexp(f, b), n2: d << b,
			i12: inv * 0x1p-12 * (1 + 0x1p-50), e12: f * 0x1p12, a: uint64(a), b: uint64(b),
		}
		if e := math.FMA(inv, f, -1); e > 0 {
			s[k].down = math.Nextafter(inv, 0)
		} else if e < -0x1p-54 {
			s[k].last = math.Nextafter(inv, 1)
		}
	}
	return s
}()

// dropEach is dropped for one row after the other. With up to 12 digits, it finds the quotient in two steps like
// MUL_FEW in dropped_amd64.s. Its operations round to nearest, so it starts from c.low, which leaves room for three of
// them. The conversions of x and y never both round: from 2^53 on for both, the quotient does not fit.
func dropEach(dst, x, y []int64, p uint8) bool {
	const limit = 1<<63 - 1<<16
	k := p - MaxPrec
	n, c := len(x), &drops[k&31]
	// On AMD64, dropExact is faster for products below 2^64. The first one decides.
	if k > 12 || runtime.GOARCH == "amd64" && n > 4 && math.Abs(float64(x[0])*float64(y[0])) < 1<<64 {
		return dropExact(dst, x, y, p)
	}
	dst, y = dst[:n], y[:n]
	for i, v := range x {
		if f := float64(v) * float64(y[i]) * c.low; f > -limit && f < limit {
			q := int64(f)
			dst[i] = q + int64(float64(v*y[i]-q*int64(c.d))*c.last)
		} else if !dropExact(dst[i:i+1], x[i:i+1], y[i:i+1], p) {
			return false
		}
	}
	return true
}
