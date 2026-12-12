package grecimal

import (
	"math/bits"
	"runtime"
)

const divOffset = 0

type power struct {
	norm, limit, value, m5, hi, lo uint64
	shift, total, left, right      uint8
	tail                           uint64
}

func newPower(d, hi, lo, odd, rem uint64, k int) power {
	shift := bits.Len64(odd) - 1
	m5, _ := bits.Div64(1<<shift-1, ^uint64(0), odd)
	tail, _ := bits.Div64(rem, ^uint64(0), d)
	limit := d - 1
	if k == MaxPrec {
		limit = 0
	}
	return power{value: d, tail: tail, hi: hi, lo: lo, m5: m5 + 1, limit: limit, shift: uint8(shift), total: uint8(shift + k)}
}

func (m *power) correction(d Decimal, _, q uint64) uint64 {
	r := (d.lo>>1 | d.hi<<63) - q*(m.value>>1)
	fix, _ := bits.Mul64(r, m.m5)
	return fix >> ((m.total - 1) & 63)
}

func (d Decimal) add(e Decimal, fallback operation) Decimal {
	if d.flags == e.flags {
		return d.plus(e)
	}
	return fallback(d, e)
}

func (d Decimal) round(p, mode uint8, small narrowRound, large wideRound) Decimal {
	if p < uint8(d.flags) {
		if d.hi == 0 {
			k := (d.flags - uint32(p)) & 31
			return small(d, mode, uint8(k), &powers[k])
		}
		return large(d, p, mode)
	}
	return d
}

func (d Decimal) trunc64(_, k uint8, _ *power) Decimal {
	n := divisors[k&31]
	d.flags -= uint32(k)
	d.lo /= n
	if d.lo == 0 {
		d.flags = 0
	}
	return d
}

func (d Decimal) round64(mode, k uint8, _ *power) Decimal {
	n := divisors[k&31] >> 1
	if mode == 2 {
		d.lo -= (^d.lo >> k) & 1
	}
	d.lo = (d.lo/n + 1) >> 1
	d.flags -= uint32(k)
	if d.lo == 0 {
		d.flags = 0
	}
	return d
}

func (d Decimal) round128(p, mode uint8) Decimal {
	return d.roundScaled(mode, (d.flags-uint32(p))&31, Decimal.roundTo64, Decimal.roundEstimate)
}

func (d Decimal) roundScaled(mode uint8, k uint32, fast, slow narrowRound) Decimal {
	m := &powers[k]
	if d.hi >= m.limit {
		return slow(d, mode, uint8(k), m)
	}
	return fast(d, mode, uint8(k), m)
}

type roundAdjustment func(Decimal, uint8, uint8, *power, uint64, uint64, uint64) Decimal
type roundResult func(Decimal, uint8, *power, uint64, uint64, uint64, uint64) Decimal

func (d Decimal) roundEstimate(mode, k uint8, m *power) Decimal {
	return d.estimateQuotient(mode, k, m, Decimal.quotientParts, adjustWide)
}

func (d Decimal) estimateQuotient(mode, k uint8, m *power, parts func(Decimal, *power) (uint64, uint64, uint64), adjust roundAdjustment) Decimal {
	hi, lo, mid := parts(d, m)
	return adjust(d, mode, k, m, hi, lo, mid)
}

func adjustWide(d Decimal, mode, k uint8, m *power, hi, lo, mid uint64) Decimal {
	return applyBias(d, mode, k, m, hi, lo, mid, finishRound)
}

func applyBias(d Decimal, mode, k uint8, m *power, hi, lo, mid uint64, finish roundResult) Decimal {
	n := m.value >> 1
	var bias uint64
	if mode != 0 {
		bias = (n - 1 + (d.lo & 1) + ((d.lo>>k)&1 | uint64(mode&1))) >> 1
	}
	return finish(d, k, m, hi, lo, mid, bias)
}

func finishRound(d Decimal, k uint8, m *power, hi, lo, mid, bias uint64) Decimal {
	n := m.value >> 1
	r := bias + ((d.lo>>1 | d.hi<<63) - (lo+mid)*n)
	correction := r / n
	lo, c := bits.Add64(lo, mid+correction, 0)
	hi += c
	return Decimal{lo, hi, d.flags - uint32(k)}
}

func correctRound(d Decimal, mode, k uint8, m *power, q uint64) Decimal {
	n := m.value
	r := d.lo - q*n
	if mode != 0 {
		r += m.limit>>1 + ((d.lo>>k)&1 | uint64(mode&1))
	}
	if runtime.GOOS == "darwin" {
		q += r / n
	} else {
		fix, _ := bits.Mul64(r, m.m5)
		q += fix >> (m.total & 63)
	}
	return Decimal{q, 0, d.flags - uint32(k)}
}

func (d Decimal) divLarge(e Decimal) Decimal {
	return d.divFit(e, Decimal.divFast, Decimal.divRust)
}

func (d Decimal) divRust(e Decimal) Decimal { return div(d, e) }

func (d Decimal) divFit(e Decimal, fast, slow operation) Decimal {
	if e.hi-2 < (1<<30)-2 && d.hi>>16 < e.hi && (d.flags-e.flags)&32 == 0 {
		return fast(d, e)
	}
	return slow(d, e)
}

func (d Decimal) divFast(e Decimal) Decimal {
	return d.divWide(e, divisors[(MaxPrec+e.flags-d.flags)&31])
}

func (d Decimal) divWide(e Decimal, n uint64) Decimal {
	inv := (1 - 0x1p-50) / (float64(e.hi) + float64(e.lo)*0x1p-64)
	q := uint64((float64(d.hi) + float64(d.lo)*0x1p-64) * (float64(n) * 0x1p-32) * inv)
	h, l := bits.Mul64(d.lo, n)
	a, b := bits.Mul64(q, e.lo<<32)
	l, c := bits.Sub64(l, b, 0)
	h, _ = bits.Sub64(h+d.hi*n, a+q*(e.hi<<32|e.lo>>32), c)
	r := uint64(float64(h)*inv + 0.75)
	a, b = bits.Mul64(r, e.lo)
	_, c = bits.Sub64(l, b, 0)
	_, c = bits.Sub64(h, a+r*e.hi, c)
	lo, c := bits.Add64(q<<32, r-c, 0)
	return decimal(lo, q>>32+c, (d.flags^e.flags)&negative|MaxPrec)
}

func divSplit(h, l, v uint64, flags uint32, high, low divider) Decimal {
	if h-1 >= 1<<32-1 {
		return high(h, l, v, flags)
	}
	return low(h, l, v, flags)
}

func divLow(h, l, v uint64, flags uint32) Decimal {
	q := (h<<32 | l>>32) / v
	r := l - (q*v)<<32
	return Decimal{q<<32 | r/v, q >> 32, flags}
}

func divHigh(h, l, v uint64, flags uint32) Decimal {
	if h == 0 {
		return decimal(l/v, 0, flags)
	}
	hi, h := h/v, h%v
	q := (h<<32 | l>>32) / v
	r := l - (q*v)<<32
	return Decimal{q<<32 | r/v, hi, flags}
}

func (d Decimal) modWide(e Decimal) Decimal {
	return d.modCheck(e, Decimal.modReduce, Decimal.modSlow)
}

func (d Decimal) modCheck(e Decimal, fast func(Decimal, Decimal, uint64) Decimal, slow operation) Decimal {
	if e.hi != 0 && (d.flags^e.flags)&31 == 0 {
		if q := d.hi / e.hi; q <= e.hi {
			return fast(d, e, q)
		}
	}
	return slow(d, e)
}

func divRem64(a, v uint64) (uint64, uint64) {
	q := a / v
	return q, a - q*v
}

func (d Decimal) Sub(e Decimal) Decimal {
	return d.subtract(e, Decimal.minusSmall, Decimal.addScaled)
}

func (d Decimal) subtract(e Decimal, same, fallback operation) Decimal {
	if d.flags == e.flags {
		return same(d, e)
	}
	e.flags ^= negative
	return fallback(d, e)
}

func rem128(h, l, v uint64) uint64 {
	h %= v
	inv := (1 - 0x1p-50) / float64(v)
	q := uint64((float64(h)*0x1p64 + float64(l)) * inv)
	a, b := bits.Mul64(q, v)
	lo, c := bits.Sub64(l, b, 0)
	hi := h - a - c
	q = uint64((float64(hi)*0x1p64+float64(lo))*inv + 0.5)
	a, b = bits.Mul64(q, v)
	lo, c = bits.Sub64(lo, b, 0)
	return lo + v&(hi-a-c)
}

func reduceProduct(h, mid, lo uint64, flags uint32) Decimal {
	k := uint64(flags-MaxPrec) & 31
	p := &powers[k]
	hi, q := bits.Mul64(h, p.lo)
	upper, lower := bits.Mul64(mid, p.hi)
	u, _ := bits.Mul64(mid, p.lo)
	v, _ := bits.Mul64(h, p.tail)
	lower, c := bits.Add64(lower, u, 0)
	upper, _ = bits.Add64(upper, h*p.hi, c)
	q, c = bits.Add64(q, v, 0)
	hi, _ = bits.Add64(hi, 0, c)
	q, c = bits.Add64(q, lower, 0)
	hi, _ = bits.Add64(hi, upper, c)
	r := (lo>>k | mid<<(-k&63)) - q*(p.value>>k)
	fix, _ := bits.Mul64(r, p.m5)
	q, c = bits.Add64(q, fix>>(p.shift&63), 0)
	hi, _ = bits.Add64(hi, 0, c)
	return Decimal{q, hi, flags - uint32(k)}
}
