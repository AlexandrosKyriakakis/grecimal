package grecimal

import "math/bits"

func (d Decimal) IntPart() (int64, error) {
	q := d.Truncate(0)
	if q.hi != 0 || q.lo >= 1<<63 && !(q.IsNegative() && q.lo == 1<<63) {
		return 0, ErrIntPartOverflow
	}
	if q.IsNegative() {
		return -int64(q.lo), nil
	}
	return int64(q.lo), nil
}

// Trim divides by 10 with the inverse of 5 modulo 2^64: q is the lower word of the quotient if there is no
// remainder, which multiplying back confirms.
func (d Decimal) Trim() Decimal {
	for d.Prec() != 0 {
		q := (d.lo>>1 | d.hi<<63) * (1<<64/5*4 + 1)
		if h, l := bits.Mul64(q, 10); h != d.hi%10 || l != d.lo {
			break
		}
		d.lo, d.hi = q, d.hi/10
		d.flags--
	}
	return d
}

func (d Decimal) Rescale(prec uint8) (Decimal, error) {
	if prec > MaxPrec {
		return Decimal{}, ErrPrecOutOfRange
	}
	if prec <= d.Prec() {
		return d.RoundBank(prec), nil
	}
	lo, hi, top := d.scaled(prec)
	if top != 0 {
		return Decimal{}, ErrOverflow
	}
	return decimal(lo, hi, d.flags&negative|uint32(prec)), nil
}

func (d Decimal) RoundDown(places uint8) Decimal { return d.Truncate(places) }

// directed drops k digits of a 64-bit magnitude and rounds to the integer multiple above (away 1) or below
// (away 0): ceil(n/v) is floor((n-1)/v)+1 for nonzero n.
func (d Decimal) directed(k uint8, away uint64) Decimal {
	d.lo -= away
	q := d.trunc64(0, k, &powers[k&31]).lo + away
	if q == 0 {
		return Decimal{}
	}
	return Decimal{q, 0, d.flags - uint32(k)}
}

func (d Decimal) RoundUp(places uint8) Decimal {
	if places >= d.Prec() {
		return d
	}
	if d.hi == 0 {
		return d.directed((uint8(d.flags)-places)&31, 1)
	}
	q := d.Truncate(places)
	if d.lo != q.lo*divisors[(d.Prec()-places)&31] {
		var c uint64
		q.lo, c = bits.Add64(q.lo, 1, 0)
		q.hi += c
		q.flags = d.flags&negative | uint32(places)
	}
	return q
}

func (d Decimal) RoundFloor(places uint8) Decimal {
	if places >= d.Prec() {
		return d
	}
	if d.hi == 0 {
		return d.directed((uint8(d.flags)-places)&31, uint64(d.flags>>31))
	}
	if d.IsNegative() {
		return d.RoundUp(places)
	}
	return d.Truncate(places)
}

func (d Decimal) RoundCeil(places uint8) Decimal {
	if places >= d.Prec() {
		return d
	}
	if d.hi == 0 {
		return d.directed((uint8(d.flags)-places)&31, uint64(^d.flags>>31))
	}
	if d.IsNegative() {
		return d.Truncate(places)
	}
	return d.RoundUp(places)
}

func (d Decimal) Floor() Decimal { return d.RoundFloor(0) }
func (d Decimal) Ceil() Decimal  { return d.RoundCeil(0) }
