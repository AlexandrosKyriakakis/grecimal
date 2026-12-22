package grecimal

import (
	"math"
	"math/bits"
)

const divOffset = maxPrec

type power struct {
	value, hi, lo, odd, m5, half uint64
	shift, left, right           uint8
	norm                         uint64
}

func newPower(d, hi, lo, odd, _ uint64, k int) power {
	shift := bits.Len64(odd) - k
	m5, _ := bits.Div64(1<<shift-1, ^uint64(0), odd)
	return power{value: d, hi: hi, lo: lo, odd: odd, m5: m5 + 1, half: d >> 1, shift: uint8(shift)}
}

func (m *power) correction(d Decimal, k, q uint64) uint64 {
	r := (d.lo>>(k&63) | d.hi<<(-k&63)) - q*m.odd
	fix, _ := bits.Mul64(r, m.m5)
	return fix >> (m.shift & 63)
}

func (d Decimal) fullRound(p, mode uint8) Decimal { return roundWide(d, p, mode) }

func roundWide(d Decimal, p, mode uint8) Decimal {
	k := uint64(d.flags-uint32(p)) & 31
	m := &powers[k]
	hi, lo, mid := d.quotientParts(m)
	fix := m.correction(d, k, lo+mid)
	lo, c := bits.Add64(lo, mid+fix, 0)
	hi, _ = bits.Add64(hi, 0, c)
	if mode != 0 {
		r := d.lo - lo*m.value
		_, c = bits.Add64(^m.half, r+(lo|uint64(mode))&1, 0)
		lo, c = bits.Add64(lo, 0, c)
		hi, _ = bits.Add64(hi, 0, c)
	}
	return Decimal{lo, hi, d.flags - uint32(k)}
}

func (d Decimal) round(p, mode uint8, small narrowRound, large wideRound) Decimal {
	if p >= uint8(d.flags) {
		return d
	}
	if d.hi != 0 {
		return large(d, p, mode)
	}
	k := (uint8(d.flags) - p) & 31
	return small(d, mode, k, &powers[k])
}

func (d Decimal) trunc64(_, k uint8, m *power) Decimal {
	q, _ := bits.Mul64(d.lo>>k, m.m5)
	q >>= m.shift & 63
	if q == 0 {
		return Decimal{}
	}
	return Decimal{lo: q, flags: d.flags - uint32(k)}
}

func (d Decimal) round64(mode, k uint8, m *power) Decimal {
	b := m.half - 1 + ((d.lo>>k)&1 | uint64(mode&1))
	x := (d.lo & b) + ((d.lo ^ b) >> 1)
	q, _ := bits.Mul64(x>>((k-1)&63), m.m5)
	q >>= m.shift & 63
	d.lo = q
	d.flags -= uint32(k)
	if q == 0 {
		d.flags = 0
	}
	return d
}

func (d Decimal) round128(p, mode uint8) Decimal {
	return d.roundScaled(p, mode, (d.flags-uint32(p))&31, Decimal.roundTo64, Decimal.fullRound)
}

func (d Decimal) roundScaled(p, mode uint8, k uint32, fast narrowRound, slow wideRound) Decimal {
	m := &powers[k]
	if k < maxPrec && d.hi < m.value-1 {
		return fast(d, mode, uint8(k), m)
	}
	return slow(d, p, mode)
}

func correctRound(d Decimal, mode, k uint8, m *power, q uint64) Decimal {
	n := m.value
	r := d.lo
	if mode != 0 {
		r += m.half - 1 + ((d.lo>>k)&1 | uint64(mode&1))
	}
	r -= q * n
	big := r >= 2*n
	if big {
		q += 2
	}
	if big {
		r -= 2 * n
	}
	if r >= n {
		q++
	}
	return Decimal{q, 0, d.flags - uint32(k)}
}

// fastDiv is true from Ice Lake and Zen 3 on, the first processors with VAES. They divide 128 by 64 bits in at most
// 18 cycles, the ones before them in up to 90.
var fastDiv = detectFastDiv()

func detectFastDiv() bool

func divSplit(h, l, v uint64, flags uint32, high, low divider) Decimal {
	if fastDiv || h>>32 != 0 || v>>31 != 0 {
		return high(h, l, v, flags)
	}
	return low(h, l, v, flags)
}

var rcp10 = func() [1024]uint16 {
	var r [1024]uint16
	for i := range r {
		mid := uint64(2049+2*i) << 20
		r[i] = uint16((1<<46 + mid/2) / mid)
	}
	return r
}()

// reciprocal returns at most 2^62/n, and less than 2^-21.9 below it in relative terms, for a
// normalized 32-bit n: a table lookup and one Newton step. Verified for every n.
func reciprocal(n uint64) uint64 {
	x := uint64(rcp10[n>>21&1023])
	return x * (2<<46 - n*x) >> 30
}

// divLow divides h:l by v, for h < 2^32 and v < 2^31, through a 53-bit reciprocal in integers. The
// numerator is the float64 before 1, so the rounded reciprocal is below 1/v for every v.
// What the first digit misses goes to the second one, which is at most one too small, and
// divFinish corrects it.
func divLow(h, l, v uint64, flags uint32) Decimal {
	r := math.Float64bits(0x1.fffffffffffffp-1 / float64(int32(v)))
	return divStep(h, l, v, flags, r<<11|1<<63, 1022-int(r>>52), divTail)
}

type divCorrection func(uint64, uint64, uint64, uint64, uint32) Decimal
type divisionStep func(uint64, uint64, uint64, uint32, uint64, int, divCorrection) Decimal

func divStep(h, l, v uint64, flags uint32, inv uint64, s int, tail divisionStep) Decimal {
	q, _ := bits.Mul64(h<<32|l>>32, inv)
	q >>= s & 63
	return tail(q, l, v, flags, inv, s, divFinish)
}

func divTail(q, l, v uint64, flags uint32, inv uint64, s int, finish divCorrection) Decimal {
	r := l - (q<<32)*v
	low, _ := bits.Mul64(r, inv)
	low >>= s & 63
	return finish(q, low, r, v, flags)
}

func divFinish(q, low, r, v uint64, flags uint32) Decimal {
	_, b := bits.Sub64(v-1, r-low*v, 0)
	lo, c := bits.Add64(q<<32, low, b)
	hi, _ := bits.Add64(q>>32, 0, c)
	return decimal(lo, hi, flags)
}

func divHigh(h, l, v uint64, flags uint32) Decimal {
	var hi uint64
	if h >= v {
		hi, h = h/v, h%v
	}
	lo, _ := bits.Div64(h, l, v)
	return decimal(lo, hi, flags)
}

type modStep func(Decimal, Decimal, uint64, uint64) Decimal

func (d Decimal) modWide(e Decimal) Decimal {
	return d.modCheck(e, Decimal.modEstimate, Decimal.modSlow)
}

func (d Decimal) modCheck(e Decimal, fast, slow operation) Decimal {
	if e.hi != 0 && (d.flags^e.flags)&31 == 0 {
		e.flags = d.flags
		return fast(d, e)
	}
	return slow(d, e)
}

func (d Decimal) modEstimate(e Decimal) Decimal { return d.modWords(e, divRemWide, Decimal.modFinish) }

func (d Decimal) modWords(e Decimal, divide divRem, finish modStep) Decimal {
	q, r := divide(d.hi, e.hi)
	return finish(d, e, q, r)
}

func (d Decimal) modFinish(e Decimal, q, r uint64) Decimal {
	return d.modCorrect(e, q, r, Decimal.modReduce, Decimal.modSlow)
}

func (d Decimal) modCorrect(e Decimal, q, r uint64, fast func(Decimal, Decimal, uint64) Decimal, slow operation) Decimal {
	if q <= e.hi {
		d.hi = r
		return fast(d, e, q)
	}
	return slow(d, e)
}

func divRem64(a, v uint64) (uint64, uint64) { return a / v, a % v }

func divRemWide(a, v uint64) (uint64, uint64) {
	return remSplit(a, v, remFast)
}

// remSplit uses the reciprocal while the quotient is below 2^20. Its relative error of 2^-21.9 then
// costs less than one unit, which remFast corrects.
func remSplit(a, v uint64, fast divRem) (uint64, uint64) {
	if v-2 < 1<<31-2 && a>>20 < v {
		return fast(a, v)
	}
	return a / v, a % v
}

func remFast(a, v uint64) (q, r uint64) {
	lz := uint(bits.LeadingZeros32(uint32(v)))
	q, _ = bits.Mul64(a, reciprocal(v<<(lz&63))<<32)
	q >>= (30 - lz) & 63
	r = a - q*v
	if r >= v {
		q++
		r -= v
	}
	return
}

func rem128(h, l, v uint64) uint64 { return bits.Rem64(h, l, v) }

type productPower struct {
	hi, lo, odd, m5    uint64
	left, right, shift uint8
	_                  [29]byte
}

var productPowers = func() [32]productPower {
	var table [32]productPower
	for k := 1; k <= maxPrec; k++ {
		p := &powers[k]
		n := p.value << p.left
		hi, rem := bits.Div64(-n, 0, n)
		lo, _ := bits.Div64(rem, 0, n)
		shift := bits.Len64(p.odd) - 1
		m5, _ := bits.Div64(1<<shift-1, ^uint64(0), p.odd)
		table[k] = productPower{
			hi: hi, lo: lo, odd: p.odd, m5: m5 + 1,
			left: p.left, right: p.right - 1, shift: uint8(shift),
		}
	}
	return table
}()

func reduceProduct(h, mid, lo uint64, flags uint32) Decimal {
	k := uint64(flags-maxPrec) & 31

	p := &productPowers[k]
	xhi := h<<(p.left&63) | (mid>>1)>>(p.right&63)
	xlo := mid<<(p.left&63) | (lo>>1)>>(p.right&63)
	hi, q := bits.Mul64(xhi, p.hi)
	u, _ := bits.Mul64(xhi, p.lo)
	v, _ := bits.Mul64(xlo, p.hi)

	q, c := bits.Add64(q, u, 0)
	hi, _ = bits.Add64(hi, 0, c)
	xlo, c = bits.Add64(xlo, v, 0)
	xhi, _ = bits.Add64(xhi, 0, c)
	q, c = bits.Add64(q, xlo, 0)
	hi, _ = bits.Add64(hi, xhi, c)
	r := (lo>>k | mid<<(-k&63)) - q*p.odd
	fix, _ := bits.Mul64(r, p.m5)
	q, c = bits.Add64(q, fix>>(p.shift&63), 0)
	hi, _ = bits.Add64(hi, 0, c)
	return Decimal{q, hi, flags - uint32(k)}
}

func divide64(h, m, l, v uint64) (uint64, uint64, uint64) {
	q, r := bits.Div64(h, m, v)
	x, r := bits.Div64(r, l, v)
	return q, x, r
}

func (d Decimal) GreaterThan(e Decimal) bool        { return e.lessThan(d, Decimal.lessScaled) }
func (d Decimal) GreaterThanOrEqual(e Decimal) bool { return !d.lessThan(e, Decimal.lessScaled) }
func (d Decimal) LessThan(e Decimal) bool           { return d.lessThan(e, Decimal.lessScaled) }
func (d Decimal) LessThanOrEqual(e Decimal) bool    { return !e.lessThan(d, Decimal.lessScaled) }

type test func(Decimal, Decimal) bool

// lessThan compares equal scales with the borrow of d-e. Below zero it takes the borrow of d-e-1, which says that the
// coefficient of d is not the greater one.
func (d Decimal) lessThan(e Decimal, scaled test) bool {
	if d.flags != e.flags {
		return scaled(d, e)
	}
	sign := uint64(d.flags >> 31)
	_, b := bits.Sub64(d.lo, e.lo, sign)
	_, b = bits.Sub64(d.hi, e.hi, b)
	return b != sign
}

func (d Decimal) lessScaled(e Decimal) bool {
	return d.lessSplit(e, Decimal.lessNarrow, Decimal.lessWide)
}

func (d Decimal) lessSplit(e Decimal, narrow, wide test) (r bool) {
	if d.hi|e.hi == 0 {
		r = narrow(d, e)
	} else {
		r = wide(d, e)
	}
	return
}

func (d Decimal) lessWide(e Decimal) bool { return d.compareScaled(e) < 0 }

func (d Decimal) lessNarrow(e Decimal) bool { return d.scaleBoth(e, lessProduct) }

// scaleBoth multiplies both coefficients, one of them by 1, because no branch predictor knows the order of the scales
// or the signs of real data. If the signs differ, 0 stands for e.
func (d Decimal) scaleBoth(e Decimal, less func(x, f, y, g, sign uint64) bool) bool {
	k := d.flags - e.flags
	differ := uint64(int64(int32(d.flags^e.flags)) >> 63)
	return less(d.lo, divisors[-k&63], e.lo&^differ, divisors[k&63], uint64(d.flags>>31))
}

// lessProduct is lessThan for the coefficients x*f and y*g.
func lessProduct(x, f, y, g, sign uint64) bool {
	h, l := bits.Mul64(x, f)
	t, v := bits.Mul64(y, g)
	_, b := bits.Sub64(l, v, sign)
	_, b = bits.Sub64(h, t, b)
	return b != sign
}

func Min(first Decimal, rest ...Decimal) Decimal { return least(first, rest, 1) }

func Max(first Decimal, rest ...Decimal) Decimal { return least(first, rest, -1) }

// least returns the first of the least values, or of the greatest ones if sign is -1.
func least(first Decimal, rest []Decimal, sign int) Decimal {
	if len(rest) == 1 { // Here the compiler selects without a branch, in a loop it does not.
		v := rest[0]
		x, y := v, first
		if sign < 0 {
			x, y = first, v
		}
		if x.lessSplit(y, Decimal.lessNarrow, Decimal.LessThan) { // lessNarrow is exact for equal scales, too
			first = v
		}
		return first
	}
	best := first
	for len(rest) > 0 && best.hi|rest[0].hi == 0 {
		x := rest[:min(len(rest), chunk)]
		raceRead(x)
		if !leastKey(&best, x, sign) {
			break
		}
		rest = rest[len(x):]
	}
	first = best
	for _, v := range rest {
		if v.Cmp(first)*sign < 0 {
			first = v
		}
	}
	return first
}

// leastKey sets best to the first of the least values of best and x, or of the greatest ones if sign is -1. It returns
// false and changes nothing if a coefficient does not fit int64.
//
//go:noescape
func leastKey(best *Decimal, x []Decimal, sign int) bool

// inverses[k] is 5^-k modulo 2^128.
var inverses = func() (a [16][2]uint64) {
	a[0][0] = 1
	for i := range 15 {
		const x = 0xCCCCCCCCCCCCCCCC // 1/5 is x*2^64 + x+1
		h, l := bits.Mul64(a[i][0], x+1)
		a[i+1] = [2]uint64{l, h + a[i][0]*x + a[i][1]*(x+1)}
	}
	return
}()

// sumMixed adds one to chunk values of any scales to first. It fails if a scale is above 15, a coefficient of x is at
// least 2^60, or the total does not fit 128 bits at 15 decimals. wide selects AVX-512.
//
//go:noescape
func sumMixed(first Decimal, x []Decimal, wide bool) (d Decimal, ok bool)

// sumScaled adds in blocks. It gives up on a total of zero between two blocks, which has lost its scale.
func sumScaled(d Decimal, x []Decimal) (Decimal, bool) {
	if !useAVX512 && !useAVX2 {
		return d, false
	}
	for ok := true; len(x) > chunk; x = x[chunk:] {
		if d, ok = sumMixed(d, x[:chunk], useAVX512); !ok || d.IsZero() {
			return d, false
		}
	}
	return sumMixed(d, x, useAVX512)
}
