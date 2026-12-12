package grecimal

import (
	"math/bits"
	"runtime"
)

func div(d, e Decimal) Decimal {
	if runtime.GOARCH == "amd64" && e.hi-2 < (1<<30)-2 && d.hi>>16 < e.hi && (d.flags-e.flags)&32 == 0 {
		return d.divFast(e)
	}
	if runtime.GOARCH == "arm64" && e.hi == 0 && e.Prec() <= d.Prec() {
		lo, mid, top := d.scaled(MaxPrec + e.Prec())
		if top < e.lo {
			qh, ql, _ := divide64(top, mid, lo, e.lo)
			return decimal(ql, qh, (d.flags^e.flags)&negative|MaxPrec)
		}
	}
	return divScaled(d, e)
}

func divScaled(d, e Decimal) Decimal {
	for p := uint32(MaxPrec); ; p-- {
		m := &divScales[(divOffset+e.flags-d.flags+p-MaxPrec)&63]
		mid, lo := bits.Mul64(d.lo, m.lo)
		top, x := bits.Mul64(d.hi, m.lo)
		mid, c := bits.Add64(mid, x, 0)
		top += c
		var high uint64
		if m.hi != 0 {
			a, b := bits.Mul64(d.lo, m.hi)
			mid, c = bits.Add64(mid, b, 0)
			top, c = bits.Add64(top, a, c)
			u, v := bits.Mul64(d.hi, m.hi)
			high = u + c
			top, c = bits.Add64(top, v, 0)
			high += c
		}
		if high < e.hi || high == e.hi && top < e.lo || p == 0 {
			var qh, ql uint64
			if e.hi == 0 {
				qh, ql, _ = divide64(top, mid, lo, e.lo)
			} else {
				qh, ql = div128(high, top, mid, lo, e)
			}
			return decimal(ql, qh, (d.flags^e.flags)&negative|p)
		}
	}
}

func mod(d, e Decimal) Decimal {
	if e.hi-1 < 1<<63-1 && d.hi != 0 && d.Prec() <= e.Prec() {
		n := divisors[(e.flags-d.flags)&31]
		x := (float64(d.hi) + float64(int64(d.lo>>1))*0x1p-63) * float64(n)
		y := float64(int64(e.hi)) + float64(int64(e.lo>>1))*0x1p-63
		if f := x / y; f < 0x1p48 {
			q := uint64(int64(f + 0.5))
			h, l := bits.Mul64(d.lo, n)
			a, b := bits.Mul64(e.lo, q)
			l, c := bits.Sub64(l, b, 0)
			h = h + d.hi*n - a - e.hi*q - c
			sign := uint64(int64(h) >> 63)
			l, c = bits.Add64(l, e.lo&sign, 0)
			h += e.hi&sign + c
			return decimal(l, h, d.flags&negative|e.flags&31)
		}
	}
	return modFull(d, e)
}

func modFull(d, e Decimal) Decimal {
	p := max(d.Prec(), e.Prec())
	var top uint64
	e.lo, e.hi, top = e.scaled(p)
	if top != 0 {
		return d
	}
	lo, mid, top := d.scaled(p)
	hi, lo := wideRem(top, mid, lo, e)
	return decimal(lo, hi, d.flags&negative|uint32(p))
}

func wideRem(b, c, d uint64, e Decimal) (uint64, uint64) {
	if e.hi == 0 {
		return 0, rem128(rem128(b, c, e.lo), d, e.lo)
	}
	_, _, hi, lo := wideQuotient(0, b, c, d, e)
	return hi, lo
}

func wideDigit(top, mid, lo, u, v uint64) (uint64, uint64, uint64) {
	q, r, carry := ^uint64(0), mid, uint64(0)
	if top == 0 {
		q, r = mid/u, mid%u
	} else if top < u {
		q, r = bits.Div64(top, mid, u)
	} else {
		r, carry = bits.Add64(mid, u, 0)
	}
	a, b := bits.Mul64(q, v)
	lo, c := bits.Sub64(lo, b, 0)
	mid, c = bits.Sub64(r, a, c)
	for c > carry {
		q--
		lo, carry = bits.Add64(lo, v, 0)
		mid, carry = bits.Add64(mid, u, carry)
	}
	return q, mid, lo
}

func wideQuotient(a, b, c, d uint64, e Decimal) (qh, ql, h, l uint64) {
	s := bits.LeadingZeros64(e.hi)
	t := 64 - s
	u, v := e.hi<<s|e.lo>>t, e.lo<<s
	h, l = b<<s|c>>t, c<<s|d>>t
	if a != 0 || b >= e.hi {
		qh, h, l = wideDigit(a<<s|b>>t, h, l, u, v)
	}
	ql, h, l = wideDigit(h, l, d<<s, u, v)
	return qh, ql, h >> s, l>>s | h<<t
}

func div128(a, b, c, d uint64, e Decimal) (uint64, uint64) {
	inv := (1 - 0x1p-49) / (float64(e.hi)*0x1p64 + float64(e.lo))
	x := ((float64(a)*0x1p64+float64(b))*0x1p64+float64(c))*0x1p64 + float64(d)
	var high uint64
	if a >= 1<<24 || a<<40|b>>24 >= e.hi {
		if runtime.GOARCH == "amd64" {
			hi, lo, _, _ := wideQuotient(a, b, c, d, e)
			return hi, lo
		}
		high = uint64(x * (inv * 0x1p-88))
		h, l := bits.Mul64(high, e.lo)
		upper, mid := bits.Mul64(high, e.hi)
		h, k1 := bits.Add64(h, mid, 0)
		upper += k1
		var carry uint64
		c, carry = bits.Sub64(c, l<<24, 0)
		b, carry = bits.Sub64(b, h<<24|l>>40, carry)
		a -= (upper<<24 | h>>40) + carry
		x = ((float64(a)*0x1p64+float64(b))*0x1p64+float64(c))*0x1p64 + float64(d)
	}
	q := uint64(x * (inv * 0x1p-44))
	mid, lo := bits.Mul64(q, e.lo)
	top, m := bits.Mul64(q, e.hi)
	mid, k := bits.Add64(mid, m, 0)
	top += k
	d, k = bits.Sub64(d, lo<<44, 0)
	c, k = bits.Sub64(c, mid<<44|lo>>20, k)
	b -= (top<<44 | mid>>20) + k
	r := (float64(b)*0x1p64+float64(c))*0x1p64 + float64(d)
	t := uint64(r*inv + 0.5)
	mid, lo = bits.Mul64(t, e.lo)
	top, m = bits.Mul64(t, e.hi)
	mid, k = bits.Add64(mid, m, 0)
	_, j := bits.Sub64(d, lo, 0)
	_, j = bits.Sub64(c, mid, j)
	_, j = bits.Sub64(b, top+k, j)
	lo, k = bits.Add64(q<<44, t-j, 0)
	return high<<24 + q>>20 + k, lo
}
