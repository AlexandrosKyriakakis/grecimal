package grecimal

import (
	"math/bits"
	"runtime"
	"unsafe"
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
	raceRead(x.Coeffs)
	return sum64(x.Coeffs, x.Prec), nil
}

// sumLong is where sum64 sends more than chunk rows.
func sumLong(s []int64, p uint8) Decimal {
	var t total
	for len(s) > 0 {
		k := min(len(s), chunk)
		t = t.add(widen(sum64(s[:k], 0)))
		s = s[k:]
	}
	return signed(t.lo, t.hi, p)
}

// Dot truncates each product to 19 decimals and returns their sum.
func (x Column) Dot(y Column) (Decimal, error) {
	n, p := len(x.Coeffs), x.Prec+y.Prec
	if x.Prec > MaxPrec || y.Prec > MaxPrec || n != len(y.Coeffs) || uint(n-1) >= chunk {
		return x.dotLong(y)
	}
	raceRead(x.Coeffs)
	raceRead(y.Coeffs)
	if p > MaxPrec {
		if fewDropped(n) {
			return dot64(x.Coeffs, y.Coeffs, p), nil
		}
		return dotDropped(x.Coeffs, y.Coeffs, p)
	}
	return dot(unsafe.SliceData(x.Coeffs), unsafe.SliceData(y.Coeffs), n).decimal(p)
}

// dotLong does what Dot leaves: errors, no rows and more rows than one call can add.
func (x Column) dotLong(y Column) (Decimal, error) {
	if err := x.check(y, len(x.Coeffs)); err != nil {
		return Decimal{}, err
	}
	raceRead(x.Coeffs)
	raceRead(y.Coeffs)
	p := x.Prec + y.Prec
	if p > MaxPrec {
		return dotDropped(x.Coeffs, y.Coeffs, p)
	}
	var t total
	for v, w := x.Coeffs, y.Coeffs; len(v) > 0; {
		k := min(len(v), chunk)
		t = t.add(dot(&v[0], &w[0], k))
		v, w = v[k:], w[k:]
	}
	return t.decimal(p)
}

// dotPieces returns t plus the products without their last p-19 digits. Each digit leaves room for 8 times as many
// products in the 127 bits of dot64.
func dotPieces(t total, x, y []int64, p uint8) (Decimal, error) {
	rows := min(chunk, 2<<(3*(p-MaxPrec)))
	if t == (total{}) && uint(len(x)-1) < uint(rows) {
		return dot64(x, y, p), nil
	}
	for len(x) > 0 {
		k := min(len(x), rows)
		t = t.add(widen(dot64(x[:k], y[:k], p)))
		x, y = x[k:], y[k:]
	}
	return t.decimal(MaxPrec)
}

// dotExact is dot in three words.
func dotExact(x, y *int64, n int) (t total) {
	ys := unsafe.Slice(y, n)
	for i, v := range unsafe.Slice(x, n) {
		h, l := bits.Mul64(size(v), size(ys[i]))
		t = t.add(widen(Decimal{l, h, uint32((v^ys[i])>>63) & negative}))
	}
	return t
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
	mask := uint64(int64(t.top) >> 63)
	lo, b := bits.Sub64(t.lo^mask, mask, 0)
	hi, b := bits.Sub64(t.hi^mask, mask, b)
	if t.top^mask-mask != b {
		return Decimal{}, ErrOverflow
	}
	return decimal(lo, hi, uint32(p)|uint32(mask)&negative), nil
}

func (x Column) Add(dst []int64, y Column) (Column, error) { return x.combine(y, addRows, dst) }
func (x Column) Sub(dst []int64, y Column) (Column, error) { return x.combine(y, subRows, dst) }

// Mul truncates each product to 19 decimals.
func (x Column) Mul(dst []int64, y Column) (Column, error) { return x.combine(y, mulRows, dst) }

// combine takes dst last because only x, y and op fit into registers.
func (x Column) combine(y Column, op uint8, dst []int64) (Column, error) {
	n, p := len(x.Coeffs), x.Prec
	if n > cap(dst) || n != len(y.Coeffs) || p > MaxPrec || y.Prec > MaxPrec || uint(n-1) >= chunk {
		p, err := x.combineLong(y, op, dst)
		if err != nil {
			return Column{}, err
		}
		return Column{dst[:n], p}, nil
	}
	dst = dst[:n]
	raceRead(x.Coeffs)
	raceRead(y.Coeffs)
	raceWrite(dst)
	d, a, b := unsafe.SliceData(dst), unsafe.SliceData(x.Coeffs), unsafe.SliceData(y.Coeffs)
	var ok bool
	switch {
	case op == mulRows && p+y.Prec > MaxPrec:
		ok, p = dropped(dst, x.Coeffs, y.Coeffs, p+y.Prec), MaxPrec
	case op == mulRows:
		ok, p = mul(d, a, b, n), p+y.Prec
	case p < y.Prec:
		ok, p = mix(d, a, b, n, y.Prec-p, op), y.Prec
	case p > y.Prec:
		ok = mix(d, b, a, n, p-y.Prec, 2*op)
	case op == addRows:
		ok = add(d, a, b, n)
	default:
		ok = sub(d, a, b, n)
	}
	if !ok {
		return Column{}, ErrOverflow
	}
	return Column{dst, p}, nil
}

// combineLong does what combine leaves: errors, no rows and more than chunk rows.
// It returns the scale only: with dst in its result, dst would escape to the heap.
func (x Column) combineLong(y Column, op uint8, dst []int64) (uint8, error) {
	if err := x.check(y, cap(dst)); err != nil {
		return 0, err
	}
	dst = dst[:len(x.Coeffs)]
	p := max(x.Prec, y.Prec)
	if op == mulRows {
		p = min(x.Prec+y.Prec, MaxPrec)
	}
	for i := 0; i < len(dst); i += chunk {
		j := min(i+chunk, len(dst))
		if _, err := (Column{x.Coeffs[i:j], x.Prec}).combine(Column{y.Coeffs[i:j], y.Prec}, op, dst[i:j]); err != nil {
			return 0, err
		}
	}
	return p, nil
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

// mixExact is mix in 128 bits.
func mixExact(dst, x, y *int64, n int, k, op uint8) bool {
	d, ys, m := unsafe.Slice(dst, n), unsafe.Slice(y, n), divisors[k&31]
	p, q := -uint64(op>>1), -uint64(op&1) // -v is ^v + 1
	var bad uint64
	for i, v := range unsafe.Slice(x, n) {
		w := ys[i] ^ int64(q)
		h, l := bits.Mul64(uint64(v), m)
		h -= uint64(v>>63) & m // signed times unsigned
		l, c := bits.Add64(l^p, uint64(w), (p|q)&1)
		h, _ = bits.Add64(h^p, uint64(w>>63), c)
		bad |= h ^ uint64(int64(l)>>63)
		d[i] = int64(l)
	}
	return bad == 0
}

// dropExact is dropped in integers.
func dropExact(dst, x, y []int64, p uint8) bool {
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
