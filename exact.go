package grecimal

import (
	"math/bits"
	"runtime"
)

type RoundingMode uint8

const (
	ToNearestAway RoundingMode = iota
	ToNearestEven
	AwayFromZero
	TowardZero
	TowardPositive
	TowardNegative
)

func checkMode(places uint8, mode RoundingMode) error {
	if places > MaxPrec {
		return ErrPrecOutOfRange
	}
	if mode > TowardNegative {
		return ErrInvalidRoundingMode
	}
	return nil
}

type uint256 struct{ w0, w1, w2, w3 uint64 }

func tenPower(k uint8) Decimal {
	p := &divScales[(int(k)+divOffset-maxPrec)&63]
	return Decimal{lo: p.lo, hi: p.hi}
}

func product(x, y Decimal) uint256 {
	mid, lo := bits.Mul64(x.lo, y.lo)
	a, b := bits.Mul64(x.lo, y.hi)
	c, d := bits.Mul64(x.hi, y.lo)
	high, top := bits.Mul64(x.hi, y.hi)
	mid, k := bits.Add64(mid, b, 0)
	top, k = bits.Add64(top, a, k)
	high += k
	mid, k = bits.Add64(mid, d, 0)
	top, k = bits.Add64(top, c, k)
	return uint256{lo, mid, top, high + k}
}

func (n uint256) result(flags uint32) (Decimal, error) {
	if n.w2|n.w3 != 0 {
		return Decimal{}, ErrOverflow
	}
	return decimal(n.w0, n.w1, flags), nil
}

func (d Decimal) magnitude() uint256 { return uint256{w0: d.lo, w1: d.hi} }

func (n uint256) quo(den uint256) (q, r Decimal, ok bool) {
	if den.w2|den.w3 != 0 {
		return Decimal{}, Decimal{lo: n.w0, hi: n.w1}, true
	}
	if n.w3 > den.w1 || n.w3 == den.w1 && n.w2 >= den.w0 {
		return q, r, false
	}
	if den.w1 == 0 {
		q.hi, q.lo, r.lo = divide64(n.w2, n.w1, n.w0, den.w0)
	} else {
		q.hi, q.lo, r.hi, r.lo = wideQuotient(n.w3, n.w2, n.w1, n.w0, Decimal{lo: den.w0, hi: den.w1})
	}
	return q, r, true
}

func (d Decimal) ratio(e Decimal, p uint8) (uint256, uint256) {
	f := p + e.Prec()
	if f == d.Prec() {
		return d.magnitude(), e.magnitude()
	}
	if f < d.Prec() {
		return d.magnitude(), product(e, tenPower(d.Prec()-f))
	}
	return product(d, tenPower(f-d.Prec())), e.magnitude()
}

// align64 brings two 64-bit coefficients to their common scale p and reports whether both still fit 64 bits.
func (d Decimal) align64(e Decimal) (n, v uint64, p uint32, ok bool) {
	k := int(d.Prec()) - int(e.Prec())
	a, n := bits.Mul64(d.lo, divisors[max(-k, 0)&31])
	b, v := bits.Mul64(e.lo, divisors[max(k, 0)&31])
	return n, v, uint32(max(d.Prec(), e.Prec())), a|b == 0
}

func (d Decimal) QuoRem(e Decimal) (Decimal, Decimal, error) {
	if e.IsZero() {
		return Decimal{}, Decimal{}, ErrDivideByZero
	}
	if d.hi|e.hi == 0 {
		if n, v, p, ok := d.align64(e); ok {
			q := n / v
			return decimal(q, 0, (d.flags^e.flags)&negative), decimal(n-q*v, 0, d.flags&negative|p), nil
		}
	}
	n, den := d.ratio(e, 0)
	q, r, ok := n.quo(den)
	if !ok {
		return Decimal{}, Decimal{}, ErrOverflow
	}
	return decimal(q.lo, q.hi, (d.flags^e.flags)&negative), decimal(r.lo, r.hi, d.flags&negative|uint32(max(d.Prec(), e.Prec()))), nil
}

func (d Decimal) MulExact(e Decimal) (Decimal, error) {
	if d.hi|e.hi == 0 && uint8(d.flags+e.flags) <= MaxPrec {
		return d.mulSmall(e), nil
	}
	v := product(d, e)
	prec := d.Prec() + e.Prec()
	for p := min(prec, MaxPrec); ; {
		den := tenPower(prec - p)
		q, r, ok := v.quo(den.magnitude())
		if ok {
			return exactResult(q, r, (d.flags^e.flags)&negative|uint32(p))
		}
		if p == 0 {
			return Decimal{}, ErrOverflow
		}
		p -= min(p, uint8(excess(v.w3, v.w2, den)))
	}
}

func (d Decimal) DivExact(e Decimal) (Decimal, error) {
	if e.IsZero() {
		return Decimal{}, ErrDivideByZero
	}
	for p := MaxPrec; ; {
		n, den := d.ratio(e, p)
		q, r, ok := n.quo(den)
		if ok {
			return exactResult(q, r, (d.flags^e.flags)&negative|uint32(p))
		}
		if p == 0 {
			return Decimal{}, ErrOverflow
		}
		p -= min(p, uint8(excess(n.w3, n.w2, Decimal{lo: den.w0, hi: den.w1})))
	}
}

func exactResult(q, r Decimal, flags uint32) (Decimal, error) {
	if r.IsZero() {
		return decimal(q.lo, q.hi, flags), nil
	}
	if q.IsZero() {
		return Decimal{}, ErrUnderflow
	}
	if uint8(flags) == 0 && q.hi&q.lo == ^uint64(0) {
		return Decimal{}, ErrOverflow
	}
	return Decimal{}, ErrInexact
}

func (d Decimal) MulRound(e Decimal, places uint8, mode RoundingMode) (Decimal, error) {
	if err := checkMode(places, mode); err != nil {
		return Decimal{}, err
	}
	p := d.Prec() + e.Prec()
	if d.hi|e.hi == 0 && uint8(p-places-1) < maxPrec {
		return d.mulSmall(e).roundMode(places, mode), nil
	}
	v := product(d, e)
	flags := (d.flags^e.flags)&negative | uint32(places)
	if places >= p {
		q, err := v.result(flags&negative | uint32(p))
		if err != nil {
			return Decimal{}, err
		}
		return q.Rescale(places)
	}
	return v.rounded(tenPower(p-places).magnitude(), flags, mode)
}

// roundMode drops 1 to 19 digits of d under any rounding mode.
func (d Decimal) roundMode(places uint8, mode RoundingMode) Decimal {
	switch mode {
	case ToNearestAway:
		return d.Round(places)
	case ToNearestEven:
		return d.RoundBank(places)
	case TowardZero:
		return d.Truncate(places)
	case TowardNegative:
		return d.RoundFloor(places)
	case TowardPositive:
		return d.RoundCeil(places)
	}
	return d.RoundUp(places)
}

func (d Decimal) DivRound(e Decimal, places uint8, mode RoundingMode) (Decimal, error) {
	if err := checkMode(places, mode); err != nil {
		return Decimal{}, err
	}
	if e.IsZero() {
		return Decimal{}, ErrDivideByZero
	}
	flags := (d.flags^e.flags)&negative | uint32(places)
	if k := places + e.Prec() - d.Prec(); d.hi|e.hi == 0 && k <= maxPrec {
		// With b < e more in the dividend, the quotient is one larger exactly if the remainder is at least e-b. So the
		// division itself rounds, without a branch that depends on the remainder.
		var b uint64
		if mode <= ToNearestEven {
			b = e.lo >> 1
		} else if mode.away(flags) {
			b = e.lo - 1
		}
		h, l := bits.Mul64(d.lo, divisors[k&31])
		l, b = bits.Add64(l, b, 0)
		if h += b; h < e.lo {
			var q, r uint64
			if h == 0 {
				q, r = l/e.lo, l%e.lo
			} else if runtime.GOARCH == "amd64" {
				q, r = bits.Div64(h, l, e.lo)
			} else {
				_, q, r = divide64(0, h, l, e.lo)
			}
			if mode == ToNearestEven { // Only a tie leaves no remainder of an even e.
				_, tie := bits.Sub64(r, 1, 0)
				q -= tie & q &^ e.lo & 1
			}
			return decimal(q, 0, flags), nil
		}
	}
	n, den := d.ratio(e, places)
	return n.rounded(den, flags, mode)
}

func (n uint256) rounded(den uint256, flags uint32, mode RoundingMode) (Decimal, error) {
	q, r, ok := n.quo(den)
	if !ok {
		return Decimal{}, ErrOverflow
	}
	var c uint64
	q.lo, c = bits.Add64(q.lo, r.roundUp(den, flags, q.lo, mode), 0)
	q.hi, c = bits.Add64(q.hi, 0, c)
	if c != 0 {
		return Decimal{}, ErrOverflow
	}
	return decimal(q.lo, q.hi, flags), nil
}

// away reports whether a directed mode moves an inexact value with the sign in flags away from zero.
func (mode RoundingMode) away(flags uint32) bool {
	return mode == AwayFromZero || mode == TowardNegative && flags&negative != 0 || mode == TowardPositive && flags&negative == 0
}

// roundUp returns 1 if the quotient with low word lo and remainder r of den moves away from zero.
func (r Decimal) roundUp(den uint256, flags uint32, lo uint64, mode RoundingMode) uint64 {
	tie := uint64(1)
	switch mode {
	case ToNearestAway:
	case ToNearestEven:
		tie = lo & 1
	default:
		if mode.away(flags) && !r.IsZero() {
			return 1
		}
		return 0
	}
	// den - 2r - tie borrows when 2r > den, and also when 2r == den and the tie rounds up.
	l, c := bits.Add64(r.lo, r.lo, 0)
	h, t := bits.Add64(r.hi, r.hi, c)
	_, b := bits.Sub64(den.w0, l, tie)
	_, b = bits.Sub64(den.w1, h, b)
	_, b = bits.Sub64(den.w2, t, b)
	return b
}
