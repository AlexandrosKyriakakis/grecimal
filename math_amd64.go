package grecimal

import "math/bits"

const divOffset = MaxPrec

func avx512() bool

var useAVX512 = avx512()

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

func (d Decimal) add(e Decimal, fallback operation) Decimal {
	if d.flags != e.flags {
		return fallback(d, e)
	}
	return d.plus(e)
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
	if k < MaxPrec && d.hi < m.value-1 {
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

func divSplit(h, l, v uint64, flags uint32, high, low divider) Decimal {
	if h>>32 != 0 || v-1 >= 1<<31-1 || h >= v<<21 {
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

func reciprocal(n uint64) uint64 {
	x := uint64(rcp10[n>>21&1023])
	return x * (2<<46 - n*x) >> 30
}

func divLow(h, l, v uint64, flags uint32) Decimal {
	return divSeed(h, l, v, flags, divRefine)
}

type refinement func(uint64, uint64, uint64, uint32, uint64, uint64, int) Decimal

func divSeed(h, l, v uint64, flags uint32, refine refinement) Decimal {
	lz := bits.LeadingZeros32(uint32(v))
	n := v << lz
	return refine(h, l, v, flags, reciprocal(n), n, lz)
}

func divRefine(h, l, v uint64, flags uint32, x, n uint64, lz int) Decimal {
	inv, _ := bits.Mul64(x<<32, 1<<63-n*x)
	return divStep(h, l, v, flags, inv<<3, lz, divTail)
}

type divCorrection func(uint64, uint64, uint64, uint64, uint32) Decimal
type divisionStep func(uint64, uint64, uint64, uint32, uint64, int, divCorrection) Decimal

func divStep(h, l, v uint64, flags uint32, inv uint64, s int, tail divisionStep) Decimal {
	q, _ := bits.Mul64(h<<32|l>>32, inv)
	q >>= (31 - s) & 63
	return tail(q, l, v, flags, inv, s, divFinish)
}

func divTail(q, l, v uint64, flags uint32, inv uint64, s int, finish divCorrection) Decimal {
	r := l - (q<<32)*v
	low, _ := bits.Mul64(r, inv)
	low >>= (31 - s) & 63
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

func (d Decimal) modEstimate(e Decimal) Decimal { return d.modWords(e, divRem64, Decimal.modFinish) }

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

func divRem64(a, v uint64) (uint64, uint64) {
	return remSplit(a, v, remFast)
}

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

func (d Decimal) Sub(e Decimal) Decimal {
	return d.subtract(e, Decimal.minusSmall, Decimal.subScaled)
}

func (d Decimal) subtract(e Decimal, same, fallback operation) Decimal {
	if d.flags == e.flags {
		return same(d, e)
	}
	return fallback(d, e)
}

func (d Decimal) subScaled(e Decimal) Decimal { return d.addMixed(e, Decimal.fastSub, Decimal.wideSub) }

func (d Decimal) fastSub(e Decimal) Decimal { return d.applyAdd(e, Decimal.minusSmall, Decimal.plus) }

func (d Decimal) wideSub(e Decimal) Decimal {
	e.flags ^= negative
	return alignAdd(d, e)
}

func rem128(h, l, v uint64) uint64 { return bits.Rem64(h, l, v) }

type productPower struct {
	hi, lo, odd, m5    uint64
	left, right, shift uint8
	_                  [29]byte
}

var productPowers = func() [32]productPower {
	var table [32]productPower
	for k := 1; k <= MaxPrec; k++ {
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
	k := uint64(flags-MaxPrec) & 31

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
