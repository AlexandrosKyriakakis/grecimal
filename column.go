package grecimal

import (
	"math/bits"
	"runtime"
)

// Column holds packed coefficients at one precision: value i is Coeffs[i] / 10^Prec. Its methods check
// their arguments and results instead of panicking or wrapping around:
//   - ErrPrecOutOfRange: a precision is above 19.
//   - ErrLengthMismatch: the columns differ in length, or dst has less capacity than x has rows.
//   - ErrOverflow: a result does not fit int64, or 128 bits for Dot.
//
// Add, Sub and Mul may write to the slice of x or y. After an error the values in dst are undefined.
type Column struct {
	Coeffs []int64
	Prec   uint8
}

//go:noescape
func sum64(x []int64, p uint8) Decimal

//go:noescape
func dot64(x, y []int64, p uint8) Decimal

// add64, sub64 and mul64 take a positive multiple of 8 rows and report whether every result fits int64.
//
//go:noescape
func add64(dst, x, y []int64) bool

//go:noescape
func sub64(dst, x, y []int64) bool

//go:noescape
func mul64(dst, x, y []int64) bool

// chunk bounds the values one assembly call processes. Assembly cannot be preempted, so an
// unbounded call would delay every stop-the-world until it returns.
const chunk = 1 << 15

const (
	addRows uint8 = iota
	subRows
	mulRows
)

func (x Column) Sum() (Decimal, error) {
	if x.Prec > MaxPrec {
		return Decimal{}, ErrPrecOutOfRange
	}
	s := x.Coeffs
	raceRead(s)
	if len(s) <= chunk {
		return sum64(s, x.Prec), nil
	}
	var lo, hi uint64
	for len(s) > 0 {
		k := min(len(s), chunk)
		lo, hi = accumulate(lo, hi, sum64(s[:k], 0))
		s = s[k:]
	}
	return signed(lo, hi, x.Prec), nil
}

// Dot truncates each product to 19 decimals and returns their sum.
func (x Column) Dot(y Column) (Decimal, error) {
	if err := x.check(y, len(x.Coeffs)); err != nil {
		return Decimal{}, err
	}
	xs, ys, p, rows := x.Coeffs, y.Coeffs, x.Prec+y.Prec, chunk
	raceRead(xs)
	raceRead(ys)
	if p > MaxPrec { // each dropped digit leaves room for 8 times as many products in 127 bits
		rows = min(chunk, 2<<(3*(p-MaxPrec)))
	}
	var t total
	for len(xs) > 0 {
		k := min(len(xs), rows)
		u, done := dotRows(xs[:k], ys[:k], p)
		t = t.add(u)
		for i := done; i < k; i++ {
			h, l := bits.Mul64(size(xs[i]), size(ys[i]))
			t = t.add(widen(Decimal{l, h, uint32((xs[i]^ys[i])>>63) & negative}))
		}
		xs, ys = xs[k:], ys[k:]
	}
	return t.decimal(min(p, MaxPrec))
}

// total is a two's complement sum with room for any number of products.
type total struct{ lo, hi, top uint64 }

func (t total) add(u total) total {
	lo, c := bits.Add64(t.lo, u.lo, 0)
	hi, c := bits.Add64(t.hi, u.hi, c)
	return total{lo, hi, t.top + u.top + c}
}

// widen returns the coefficient of d with its sign.
func widen(d Decimal) total {
	mask := uint64(int64(int32(d.flags) >> 31))
	lo, c := bits.Add64(d.lo^mask, mask&1, 0)
	hi, c := bits.Add64(d.hi^mask, 0, c)
	return total{lo, hi, mask + c}
}

func (t total) decimal(p uint8) (Decimal, error) {
	flags := uint32(p)
	if int64(t.top) < 0 {
		var b uint64
		t.lo, b = bits.Sub64(0, t.lo, 0)
		t.hi, b = bits.Sub64(0, t.hi, b)
		t.top = -t.top - b
		flags |= negative
	}
	if t.top != 0 {
		return Decimal{}, ErrOverflow
	}
	return decimal(t.lo, t.hi, flags), nil
}

func (x Column) Add(dst []int64, y Column) (Column, error) { return x.combine(dst, y, addRows) }
func (x Column) Sub(dst []int64, y Column) (Column, error) { return x.combine(dst, y, subRows) }

// Mul truncates each product to 19 decimals.
func (x Column) Mul(dst []int64, y Column) (Column, error) { return x.combine(dst, y, mulRows) }

func (x Column) combine(dst []int64, y Column, op uint8) (Column, error) {
	if err := x.check(y, cap(dst)); err != nil {
		return Column{}, err
	}
	n := len(x.Coeffs)
	dst = dst[:n]
	raceRead(x.Coeffs)
	raceRead(y.Coeffs)
	raceWrite(dst)
	for i := 0; i < n; i += chunk {
		j := min(i+chunk, n)
		a, b, d := x.Coeffs[i:j], y.Coeffs[i:j], dst[i:j]
		var ok bool
		if op == mulRows {
			ok = products(d, a, b, x.Prec+y.Prec)
		} else {
			ok = sums(d, a, b, x.Prec, y.Prec, op)
		}
		if !ok {
			return Column{}, ErrOverflow
		}
	}
	p := max(x.Prec, y.Prec)
	if op == mulRows {
		p = min(x.Prec+y.Prec, MaxPrec)
	}
	return Column{dst, p}, nil
}

func (x Column) check(y Column, room int) error {
	if max(x.Prec, y.Prec) > MaxPrec {
		return ErrPrecOutOfRange
	}
	if len(x.Coeffs) != len(y.Coeffs) || len(x.Coeffs) > room {
		return ErrLengthMismatch
	}
	return nil
}

// sums sets dst to x + y or x - y at the greater precision and reports whether every result fits int64.
func sums(dst, x, y []int64, p, q, op uint8) bool {
	a, b := divisors[(max(p, q)-p)&31], divisors[(max(p, q)-q)&31]
	k, ok := len(x)&^7, true
	if p != q {
		k, ok = mixed(dst, x, y, a, b, op)
	} else if k != 0 {
		ok = whole(dst[:k], x[:k], y[:k], op)
	}
	if !ok || k == len(x) {
		return ok
	}
	x = x[k:]
	n := len(x)
	dst, y = dst[k:][:n], y[k:][:n]
	var flip, bad uint64
	if op == subRows {
		flip = ^flip
	}
	for i, v := range x {
		w := y[i]
		h, l := bits.Mul64(uint64(v), a)
		g, k := bits.Mul64(uint64(w), b)
		h, g = h-uint64(v>>63)&a, g-uint64(w>>63)&b // signed times unsigned
		l, c := bits.Add64(l, k^flip, flip&1)
		h, _ = bits.Add64(h, g^flip, c)
		bad |= h ^ uint64(int64(l)>>63)
		dst[i] = int64(l)
	}
	return bad == 0
}

// products sets dst to x*y, dropping the decimals after 19, and reports whether every result fits int64.
func products(dst, x, y []int64, p uint8) bool {
	n := len(x)
	dst, y = dst[:n], y[:n]
	if p > MaxPrec {
		return dropped(dst, x, y, p)
	}
	k := n &^ 7
	if k != 0 && !whole(dst[:k], x[:k], y[:k], mulRows) {
		return false
	}
	var high, bad uint64
	for i := k; i < n; i++ {
		sign := (x[i] ^ y[i]) >> 63
		h, l := bits.Mul64(size(x[i]), size(y[i]))
		r := int64(l) ^ sign - sign
		high |= h
		bad |= l & uint64(r^sign)
		dst[i] = r
	}
	return high == 0 && bad>>63 == 0
}

func dropped(dst, x, y []int64, p uint8) bool {
	n := len(x)
	dst, y = dst[:n], y[:n]
	k := (p - MaxPrec) & 31
	m := &powers[k]
	var bad uint64
	for i, v := range x {
		w := y[i]
		sv, sw := v>>63, w>>63
		sign := sv ^ sw
		h, l := bits.Mul64(uint64(v^sv-sv), uint64(w^sw-sw))
		if h != 0 {
			d := reduceSmall(Decimal{l, h, uint32(p)})
			if d.hi != 0 {
				return false
			}
			l = d.lo
		} else if runtime.GOARCH == "amd64" {
			q, _ := bits.Mul64(l>>k, m.m5)
			l = q >> (m.shift & 63)
		} else {
			l /= divisors[k]
		}
		r := int64(l) ^ sign - sign
		bad |= l & uint64(r^sign) // from 2^63 on, only -2^63 has the sign it needs
		dst[i] = r
	}
	return bad>>63 == 0
}

func size(v int64) uint64 {
	s := v >> 63
	return uint64(v ^ s - s)
}

// accumulate adds d, ignoring its scale, to the two's complement total hi:lo.
func accumulate(lo, hi uint64, d Decimal) (uint64, uint64) {
	mask := uint64(int64(int32(d.flags) >> 31))
	lo, c := bits.Add64(lo, d.lo^mask, mask&1)
	hi, _ = bits.Add64(hi, d.hi^mask, c)
	return lo, hi
}

func signed(lo, hi uint64, p uint8) Decimal {
	flags := uint32(p)
	if int64(hi) < 0 {
		var b uint64
		lo, b = bits.Sub64(0, lo, 0)
		hi = -hi - b
		flags |= negative
	}
	return decimal(lo, hi, flags)
}
