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

func (d Decimal) Trim() Decimal {
	for d.Prec() != 0 && d.lo&1 == 0 {
		q, r := bits.Div64(d.hi%10, d.lo, 10)
		if r != 0 {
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

func (d Decimal) RoundUp(places uint8) Decimal {
	if places >= d.Prec() {
		return d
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
	if d.IsNegative() {
		return d.RoundUp(places)
	}
	return d.Truncate(places)
}

func (d Decimal) RoundCeil(places uint8) Decimal {
	if d.IsNegative() {
		return d.Truncate(places)
	}
	return d.RoundUp(places)
}

func (d Decimal) Floor() Decimal { return d.RoundFloor(0) }
func (d Decimal) Ceil() Decimal  { return d.RoundCeil(0) }
