package grecimal

import (
	"math/bits"
	"runtime"
)

type divScale struct{ lo, hi, limit, _ uint64 }

var divScales = func() [64]divScale {
	var a [64]divScale
	p := powers[maxPrec]
	for i := range maxPrec + 1 {
		v := powers[i].value
		a[(i+divOffset-maxPrec)&63] = divScale{lo: v, limit: ^uint64(0)}
		if i != 0 {
			hi, lo := bits.Mul64(p.value, v)
			limit, _ := bits.Div64(p.hi, p.lo, v)
			a[divOffset+i] = divScale{lo: lo, hi: hi, limit: limit}
		}
	}
	return a
}()

func (d Decimal) Div(e Decimal) (Decimal, error) {
	if runtime.GOARCH == "amd64" {
		return d.checked(e, Decimal.quotient, Decimal.divChecked)
	}
	return d.checkDiv(e, Decimal.divOverflow, Decimal.quotient)
}

func (d Decimal) divChecked(e Decimal) (Decimal, error) {
	return d.checkDiv(e, Decimal.divOverflow, Decimal.divLarge)
}

func (d Decimal) checkDiv(e Decimal, overflow func(Decimal, Decimal) bool, fn operation) (Decimal, error) {
	if e.hi|e.lo == 0 {
		return Decimal{}, ErrDivideByZero
	}
	if d.hi != 0 && overflow(d, e) {
		return Decimal{}, ErrOverflow
	}
	return fn(d, e), nil
}

func (d Decimal) divOverflow(e Decimal) bool {
	return d.checkScale(e, Decimal.scaled)
}

func (d Decimal) checkScale(e Decimal, scale scaleWords) bool {
	if e.hi != 0 || d.Prec() >= e.Prec() {
		return false
	}
	_, _, top := scale(d, e.Prec())
	return top >= e.lo
}

func (d Decimal) quotient(e Decimal) Decimal { return d.divide(e, Decimal.divSmall, Decimal.divLarge) }

func (d Decimal) divide(e Decimal, small, large operation) Decimal {
	if runtime.GOARCH == "arm64" && (d.hi|e.hi != 0 || e.lo>>32 != 0) || d.lo > divScales[(divOffset+e.flags-d.flags)&63].limit {
		return large(d, e)
	}
	return small(d, e)
}

func (d Decimal) divSmall(e Decimal) Decimal { return d.scaledDiv(e, divWords) }

type divider func(uint64, uint64, uint64, uint32) Decimal

func (d Decimal) scaledDiv(e Decimal, words divider) Decimal {
	p := &divScales[(divOffset+e.flags-d.flags)&63]
	h, l := bits.Mul64(d.lo, p.lo)
	return words(h+d.lo*p.hi, l, e.lo, (d.flags^e.flags)&negative|maxPrec)
}

func divWords(h, l, v uint64, flags uint32) Decimal {
	return divSplit(h, l, v, flags, divHigh, divLow)
}

func (d Decimal) Mod(e Decimal) (Decimal, error) {
	if runtime.GOARCH == "amd64" {
		return d.checked(e, Decimal.mod64, Decimal.modFallback)
	}
	return d.checkDiv(e, Decimal.divOverflow, Decimal.modulo)
}

func (d Decimal) checked(e Decimal, small operation, large checked) (Decimal, error) {
	if d.hi|e.hi == 0 && e.lo != 0 {
		return small(d, e), nil
	}
	return large(d, e)
}

func (d Decimal) modFallback(e Decimal) (Decimal, error) {
	return d.checkDiv(e, Decimal.divOverflow, Decimal.modWide)
}

func (d Decimal) modulo(e Decimal) Decimal {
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

// modReduce subtracts q*e for q = d.hi/e.hi. If q <= e.hi, then q*e.lo < e.hi*2^64 <= e, so q is at
// most one above the true quotient and one addition of e is enough.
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

func (d Decimal) divLarge(e Decimal) Decimal {
	if runtime.GOARCH == "amd64" {
		return div(d, e)
	}
	return d.divFit(e, Decimal.divFast, Decimal.divFallback)
}

func (d Decimal) divFallback(e Decimal) Decimal { return div(d, e) }

// divFit selects divWide when its quotient fits in two estimates: d.hi>>16 < e.hi keeps it below
// 2^80, e.hi < 2^30 keeps the partial remainder below 2^128, and e.hi >= 2 lets divWide ignore the
// low word of that remainder.
func (d Decimal) divFit(e Decimal, fast, slow operation) Decimal {
	if e.hi-2 < (1<<30)-2 && d.hi>>16 < e.hi && (d.flags-e.flags)&32 == 0 {
		return fast(d, e)
	}
	return slow(d, e)
}

func (d Decimal) divFast(e Decimal) Decimal {
	return d.divWide(e, divisors[(maxPrec+e.flags-d.flags)&31])
}

// divWide computes d*n/e under the conditions of divFit, in digits of 48 and 32 bits.
// The first estimate has an error of 5.9u and the reciprocal is 8u low: it is at most 0.24 too small.
// The second one ignores the low word of the remainder, which costs less than 1/e.hi <= 1/2,
// so adding 0.75 puts it between 0.24 and 0.76 above the true value.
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
	return decimal(lo, q>>32+c, (d.flags^e.flags)&negative|maxPrec)
}
