package grecimal

import (
	"math"
	"math/bits"
	"strconv"
)

// NewFromFloat first tries n/10^p with 15 or 16 digits. As n < 2^52, all n/10^p convert to different
// floats, and the division is correctly rounded because 10^p is exact too. A match is therefore the
// only decimal with p places or fewer that converts to f, and so the shortest one.
func NewFromFloat(f float64) (Decimal, error) {
	a := math.Abs(f)
	n := uint64(int64(a))
	if float64(n) == a && a < 1<<53 {
		return NewFromInt(int64(f)), nil
	}
	if a < 1e15 {
		p := uint32(min(14-(int(math.Float64bits(a)>>52)-1023)*1233>>12, maxPrec)) & 31
		scale := float64(divisors[p])
		n = uint64(a*scale + 0.5)
		if float64(n)/scale == a {
			return trimFloat(n, p, f), nil
		}
		if p == maxPrec {
			return Decimal{}, ErrPrecOutOfRange // n would have matched
		}
	}
	return fromFloat(f, 64)
}

func NewFromFloat32(f float32) (Decimal, error) { return fromFloat(float64(f), 32) }

func RequireFromFloat(f float64) Decimal { return must(NewFromFloat(f)) }

func fromFloat(f float64, size int) (Decimal, error) {
	a := math.Abs(f)
	switch {
	case math.IsNaN(f) || math.IsInf(f, 0):
		return Decimal{}, ErrInvalidFloat
	case a >= 0x1p128:
		return Decimal{}, ErrOverflow
	case a != 0 && (a < float64(float32(1e-19)) || size == 64 && a < 1e-19):
		return Decimal{}, ErrPrecOutOfRange
	case a < 1<<24 || size == 64 && a < 1<<53:
		if n := int64(f); float64(n) == f {
			return NewFromInt(n), nil
		}
		b := math.Float64bits(a)
		m, e := b&(1<<52-1)|1<<52, int(b>>52)-1075
		if size == 32 {
			m, e = m>>29, e+29
		}
		n, p := shortest(m, e)
		d := Decimal{lo: n, flags: uint32(math.Float64bits(f)>>32)&negative | p}
		if n%10 == 0 {
			d = trimFloat(n, p, f)
		}
		if d.Prec() > MaxPrec {
			return Decimal{}, ErrPrecOutOfRange
		}
		return d, nil
	}
	var buf [32]byte
	return ParseBytes(strconv.AppendFloat(buf[:0], f, 'g', -1, size))
}

// trimFloat returns n/10^p with the sign of f and without its trailing zeros, of which there are at
// most 15.
func trimFloat(n uint64, p uint32, f float64) Decimal {
	if q := n / 100_000_000; q*100_000_000 == n {
		n, p = q, p-8
	}
	if q := n / 10_000; q*10_000 == n {
		n, p = q, p-4
	}
	if q := n / 100; q*100 == n {
		n, p = q, p-2
	}
	if q := n / 10; q*10 == n {
		n, p = q, p-1
	}
	return Decimal{lo: n, flags: uint32(math.Float64bits(f)>>32)&negative | p}
}

// shortest returns the decimal n/10^p with the fewest digits that converts to the float m*2^e, and of
// those the nearest one, for -87 <= e < 0. It may end in zeros.
//
// This is the Schubfach method (R. Giulietti, The Schubfach way to render doubles). Its p is the
// least for which some n/10^p, and so the nearest one, always lies between the midpoints to the
// neighbors. At most one n/10^(p-1) does. As p <= 27, 5^p fits a word and all values are exact. A
// midpoint has more than p places, so it is never one of these decimals. For a power of two, the
// lower neighbor is half as far away, so the interval has width 3/4 of a normal ULP (shifting p by
// log10(4/3) ≈ 512/4096) and the lower midpoint is 4*m - 1 instead of 4*m - 2.
func shortest(m uint64, e int) (n uint64, p uint32) {
	step, bias := uint64(2), 0
	if m&(m-1) == 0 {
		step, bias = 1, 512
	}
	p = uint32(-((e*1233 - bias) >> 12)) // minus the floor of log10(2^e), or log10(3/4 * 2^e) for a power of two
	ten := tenPower(uint8(p))
	five := ten.hi<<(-p&63) | ten.lo>>(p&63)
	s := bits.LeadingZeros64(five)
	five <<= s & 63
	h := (64 + e + int(p) - s) & 63             // 1 to 4
	v, rest := bits.Mul64(4*m<<h, five)         // 4*m*2^e*10^p and its fraction
	lower, _ := bits.Mul64((4*m-step)<<h, five) // the same for the midpoints
	upper, _ := bits.Mul64((4*m+2)<<h, five)
	if rest != 0 {
		v |= 1
	}
	n = (v + 1 + v>>2&1) / 4 // the nearest integer, or the even one of two
	if 4*n <= lower {
		n++
	}
	q := v / 40
	if q*40+40 <= upper {
		q++
	}
	if lower < q*40 { // a multiple of ten lies between the midpoints
		n, p = q, p-1
	}
	return n, p
}

func (d Decimal) InexactFloat64() float64 {
	if d.hi == 0 && (d.lo <= 1<<53 || d.Prec() == 0) {
		f := float64(d.lo) / float64(divisors[d.Prec()])
		if d.IsNegative() {
			return -f
		}
		return f
	}
	return d.divideFloat()
}

// divideFloat returns the float64 nearest to a nonzero d, ties to even. Shifting the coefficient to
// fill 128 bits and 10^prec to fill 64 makes the quotient at least 2^63, so it has 64 significant
// bits or more. Any remainder is folded into the lowest of them, 10 places below the rounding bit,
// where it can only break a false tie; the conversion to float64 then rounds once, correctly.
// Scaling by 2^e is exact because 10^-19 <= |d| < 2^128.
func (d Decimal) divideFloat() float64 {
	v := divisors[d.Prec()&31]
	left := bits.LeadingZeros64(v)
	v <<= left
	hi, lo, e := d.hi, d.lo, left
	if hi == 0 {
		hi, lo, e = lo, 0, left-64
	}
	s := bits.LeadingZeros64(hi)
	hi, lo, e = hi<<s|lo>>(64-s), lo<<s, e-s
	carry := hi >= v
	if carry {
		hi -= v
	}
	q, r := bits.Div64(hi, lo, v)
	if carry {
		q, r, e = 1<<63|q>>1, r|q&1, e+1
	}
	if r != 0 {
		q |= 1
	}
	f := float64(q) * math.Float64frombits(uint64(1023+e)<<52)
	if d.IsNegative() {
		return -f
	}
	return f
}
