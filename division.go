package grecimal

import (
	"math/bits"
	"runtime"
)

type divScale struct{ lo, hi, limit, _ uint64 }

var divScales = func() [64]divScale {
	var a [64]divScale
	p := powers[MaxPrec]
	for i := range MaxPrec + 1 {
		v := powers[i].value
		a[(i+divOffset-MaxPrec)&63] = divScale{lo: v, limit: ^uint64(0)}
		if i != 0 {
			hi, lo := bits.Mul64(p.value, v)
			limit, _ := bits.Div64(p.hi, p.lo, v)
			a[divOffset+i] = divScale{lo: lo, hi: hi, limit: limit}
		}
	}
	return a
}()

func (d Decimal) Div(e Decimal) Decimal { return d.divide(e, Decimal.divSmall, Decimal.divLarge) }

func (d Decimal) divide(e Decimal, small, large operation) Decimal {
	if d.hi|e.hi != 0 || runtime.GOARCH == "arm64" && e.lo>>32 != 0 || d.lo > divScales[(divOffset+e.flags-d.flags)&63].limit {
		return large(d, e)
	}
	return small(d, e)
}

func (d Decimal) divSmall(e Decimal) Decimal { return d.scaledDiv(e, divWords) }

type divider func(uint64, uint64, uint64, uint32) Decimal

func (d Decimal) scaledDiv(e Decimal, words divider) Decimal {
	p := &divScales[(divOffset+e.flags-d.flags)&63]
	h, l := bits.Mul64(d.lo, p.lo)
	return words(h+d.lo*p.hi, l, e.lo, (d.flags^e.flags)&negative|MaxPrec)
}

func divWords(h, l, v uint64, flags uint32) Decimal {
	return divSplit(h, l, v, flags, divHigh, divLow)
}

func (d Decimal) Mod(e Decimal) Decimal {
	return d.mod(e, Decimal.mod64, Decimal.modWide)
}

func (d Decimal) mod(e Decimal, small, wide operation) Decimal {
	if d.hi|e.hi == 0 {
		return small(d, e)
	}
	return wide(d, e)
}

func (d Decimal) mod64(e Decimal) Decimal {
	return d.modScale(e, Decimal.modShift, Decimal.modAdjust)
}

func (d Decimal) modScale(e Decimal, shift, adjust operation) Decimal {
	if (d.flags-e.flags)&32 == 0 {
		return shift(d, e)
	}
	return adjust(d, e)
}

func (d Decimal) modShift(e Decimal) Decimal {
	return d.remainder(e, divRem64)
}

type divRem func(uint64, uint64) (uint64, uint64)

func (d Decimal) remainder(e Decimal, rem divRem) Decimal {
	if k := (d.flags - e.flags) & 31; k != 0 {
		var hi uint64
		hi, e.lo = bits.Mul64(e.lo, divisors[k])
		if hi != 0 {
			return d
		}
	}
	_, d.lo = rem(d.lo, e.lo)
	if d.lo == 0 {
		d.flags = 0
	}
	return d
}

func (d Decimal) modSlow(e Decimal) Decimal { return alignMod(d, e) }

func (d Decimal) modReduce(e Decimal, q uint64) Decimal {
	hi, lo := bits.Mul64(q, e.lo)
	lo, b := bits.Sub64(d.lo, lo, 0)
	if runtime.GOARCH == "arm64" {
		d.hi -= q * e.hi
	}
	hi, b = bits.Sub64(d.hi, hi, b)
	if b != 0 {
		lo, b = bits.Add64(lo, e.lo, 0)
		hi, _ = bits.Add64(hi, e.hi, b)
	}
	if hi|lo == 0 {
		d.flags = 0
	}
	return Decimal{lo, hi, d.flags}
}

func (d Decimal) modAdjust(e Decimal) Decimal {
	return d.modScaled(e, Decimal.modSlow)
}

func (d Decimal) modScaled(e Decimal, slow operation) Decimal {
	k := (e.flags - d.flags) & 31
	d.hi, d.lo = bits.Mul64(d.lo, divisors[k])
	d.flags += k
	if d.hi != 0 {
		return slow(d, e)
	}
	d.lo %= e.lo
	if d.lo == 0 {
		d.flags = 0
	}
	return d
}

func alignMod(d, e Decimal) Decimal {
	if e.hi == 0 && d.Prec() == e.Prec() {
		return decimal(rem128(d.hi, d.lo, e.lo), 0, d.flags)
	}
	return mod(d, e)
}
