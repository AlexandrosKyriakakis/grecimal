package grecimal

import "math/bits"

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

type uint256 [4]uint64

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
	if n[2]|n[3] != 0 {
		return Decimal{}, ErrOverflow
	}
	return decimal(n[0], n[1], flags), nil
}

func (d Decimal) magnitude() uint256 { return uint256{d.lo, d.hi} }

func (n uint256) quo(den uint256) (q, r Decimal, ok bool) {
	if den[2]|den[3] != 0 {
		return Decimal{}, Decimal{lo: n[0], hi: n[1]}, true
	}
	if n[3] > den[1] || n[3] == den[1] && n[2] >= den[0] {
		return q, r, false
	}
	if den[1] == 0 {
		q.hi, q.lo, r.lo = divide64(n[2], n[1], n[0], den[0])
	} else {
		q.hi, q.lo, r.hi, r.lo = wideQuotient(n[3], n[2], n[1], n[0], Decimal{lo: den[0], hi: den[1]})
	}
	return q, r, true
}

func (d Decimal) ratio(e Decimal, p uint8) (uint256, uint256) {
	f := p + e.Prec()
	if f < d.Prec() {
		return d.magnitude(), product(e, tenPower(d.Prec()-f))
	}
	return product(d, tenPower(f-d.Prec())), e.magnitude()
}

func (d Decimal) QuoRem(e Decimal) (Decimal, Decimal, error) {
	if e.IsZero() {
		return Decimal{}, Decimal{}, ErrDivideByZero
	}
	n, den := d.ratio(e, 0)
	q, r, ok := n.quo(den)
	if !ok {
		return Decimal{}, Decimal{}, ErrOverflow
	}
	return decimal(q.lo, q.hi, (d.flags^e.flags)&negative), decimal(r.lo, r.hi, d.flags&negative|uint32(max(d.Prec(), e.Prec()))), nil
}

func (d Decimal) MulExact(e Decimal) (Decimal, error) {
	v := product(d, e)
	prec := d.Prec() + e.Prec()
	for p := min(prec, MaxPrec); ; p-- {
		q, r, ok := v.quo(tenPower(prec - p).magnitude())
		if ok {
			return exactResult(q, r, (d.flags^e.flags)&negative|uint32(p))
		}
		if p == 0 {
			return Decimal{}, ErrOverflow
		}
	}
}

func (d Decimal) DivExact(e Decimal) (Decimal, error) {
	if e.IsZero() {
		return Decimal{}, ErrDivideByZero
	}
	for p := MaxPrec; ; p-- {
		n, den := d.ratio(e, p)
		q, r, ok := n.quo(den)
		if ok {
			return exactResult(q, r, (d.flags^e.flags)&negative|uint32(p))
		}
		if p == 0 {
			return Decimal{}, ErrOverflow
		}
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
	v := product(d, e)
	p := d.Prec() + e.Prec()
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

func (d Decimal) DivRound(e Decimal, places uint8, mode RoundingMode) (Decimal, error) {
	if err := checkMode(places, mode); err != nil {
		return Decimal{}, err
	}
	if e.IsZero() {
		return Decimal{}, ErrDivideByZero
	}
	n, den := d.ratio(e, places)
	return n.rounded(den, (d.flags^e.flags)&negative|uint32(places), mode)
}

func (n uint256) rounded(den uint256, flags uint32, mode RoundingMode) (Decimal, error) {
	q, r, ok := n.quo(den)
	if !ok {
		return Decimal{}, ErrOverflow
	}
	if !r.IsZero() && r.roundAway(den, flags, q.lo, mode) {
		var c uint64
		q.lo, c = bits.Add64(q.lo, 1, 0)
		q.hi, c = bits.Add64(q.hi, 0, c)
		if c != 0 {
			return Decimal{}, ErrOverflow
		}
	}
	return decimal(q.lo, q.hi, flags), nil
}

func (r Decimal) roundAway(den uint256, flags uint32, lo uint64, mode RoundingMode) bool {
	switch mode {
	case AwayFromZero:
		return true
	case TowardZero:
		return false
	case TowardNegative:
		return flags&negative != 0
	case TowardPositive:
		return flags&negative == 0
	}
	l, c := bits.Add64(r.lo, r.lo, 0)
	h, t := bits.Add64(r.hi, r.hi, c)
	if t != den[2] {
		return t > den[2]
	}
	if h != den[1] {
		return h > den[1]
	}
	if l != den[0] {
		return l > den[0]
	}
	return mode == ToNearestAway || lo&1 != 0
}
