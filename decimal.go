package grecimal

import (
	"math/bits"
	"runtime"
)

const maxPrec = 19
const MaxPrec uint8 = maxPrec
const DefaultPrec uint8 = MaxPrec
const negative = uint32(1) << 31

type Decimal struct {
	lo, hi uint64
	flags  uint32
}

var Zero = Decimal{}
var One = NewFromInt(1)

func NewFromInt(v int64) Decimal {
	mask := v >> 63
	return Decimal{lo: uint64((v ^ mask) - mask), flags: uint32(mask) & negative}
}

func NewFromInt32(v int32) Decimal { return NewFromInt(int64(v)) }

func NewFromUint64(v uint64) Decimal { return Decimal{lo: v} }

func New(value int64, exp int32) (Decimal, error) {
	d := NewFromInt(value)
	if value == 0 || exp == 0 {
		return d, nil
	}
	if exp > 0 {
		if exp > 38 {
			return Decimal{}, ErrOverflow
		}
		if exp <= maxPrec {
			hi, lo := bits.Mul64(d.lo, divisors[exp&31])
			return Decimal{lo, hi, d.flags}, nil
		}
		return product(d, tenPower(uint8(exp))).result(d.flags)
	}
	for exp < -maxPrec && d.lo%10 == 0 {
		d.lo /= 10
		exp++
	}
	if exp < -maxPrec {
		return Decimal{}, ErrPrecOutOfRange
	}
	d.flags |= uint32(-exp)
	return d, nil
}

func NewFromHiLo(neg bool, hi, lo uint64, prec uint8) (Decimal, error) {
	if prec > MaxPrec {
		return Decimal{}, ErrPrecOutOfRange
	}
	flags := uint32(prec)
	if neg {
		flags |= negative
	}
	return decimal(lo, hi, flags), nil
}

func decimal(lo, hi uint64, flags uint32) Decimal {
	if hi|lo == 0 {
		flags = 0
	}
	return Decimal{lo, hi, flags}
}

func (d Decimal) ToHiLo() (neg bool, hi, lo uint64, prec uint8) {
	return d.IsNegative(), d.hi, d.lo, d.Prec()
}

func (d Decimal) Prec() uint8 { return uint8(d.flags) }

func (d Decimal) IsZero() bool { return d.lo|d.hi == 0 }

func (d Decimal) IsNegative() bool { return d.flags&negative != 0 }

func (d Decimal) IsPositive() bool { return !d.IsNegative() && !d.IsZero() }

func (d Decimal) Sign() int {
	if d.IsNegative() {
		return -1
	}
	if d.IsZero() {
		return 0
	}
	return 1
}

func (d Decimal) Neg() Decimal {
	if !d.IsZero() {
		d.flags ^= negative
	}
	return d
}

func (d Decimal) Abs() Decimal {
	d.flags &^= negative
	return d
}

var powers = func() [32]power {
	var table [32]power
	table[0].value = 1
	d := uint64(1)
	for i := 1; i <= maxPrec; i++ {
		d *= 10
		hi := ^uint64(0) / d
		lo, rem := bits.Div64(^uint64(0)%d, ^uint64(0), d)
		p := &table[i]
		*p = newPower(d, hi, lo, d>>i, rem, i)
		p.left = uint8(bits.LeadingZeros64(d))
		p.right = 64 - p.left
		p.norm = hi<<p.right | lo>>p.left
	}
	return table
}()

// divisors[k&63] is 10^k, or 1 if k is negative.
var divisors = func() (a [64]uint64) {
	for i := range a {
		a[i] = 1
	}
	for i := range maxPrec + 1 {
		a[i] = powers[i].value
	}
	return
}()

func (d Decimal) scaled(p uint8) (lo, hi, top uint64) {
	factor := divisors[(p-d.Prec())&31]
	hi, lo = bits.Mul64(d.lo, factor)
	top, mid := bits.Mul64(d.hi, factor)
	hi, c := bits.Add64(hi, mid, 0)
	return lo, hi, top + c
}

type operation func(Decimal, Decimal) Decimal

type checked func(Decimal, Decimal) (Decimal, error)

func (d Decimal) Add(e Decimal) (Decimal, error) {
	return d.add(e, Decimal.plus, Decimal.align)
}

func (d Decimal) Sub(e Decimal) (Decimal, error) {
	return d.subtract(e, Decimal.minusSmall, Decimal.subScaled)
}

func (d Decimal) subtract(e Decimal, same operation, scaled checked) (r Decimal, err error) {
	if d.flags == e.flags {
		r = same(d, e)
	} else {
		e.flags ^= negative
		r, err = scaled(d, e)
	}
	return
}

func (d Decimal) subScaled(e Decimal) (Decimal, error) {
	return d.add(e, Decimal.plus, Decimal.addScaled)
}

func (d Decimal) add(e Decimal, same, align checked) (r Decimal, err error) {
	if d.flags == e.flags {
		r, err = same(d, e)
	} else {
		r, err = align(d, e)
	}
	return
}

func (d Decimal) plus(e Decimal) (Decimal, error) {
	lo, c := bits.Add64(d.lo, e.lo, 0)
	hi, c := bits.Add64(d.hi, e.hi, c)
	if c != 0 {
		return Decimal{}, ErrOverflow
	}
	return Decimal{lo, hi, d.flags}, nil
}

func (d Decimal) align(e Decimal) (Decimal, error) {
	return d.alignScale(e, Decimal.minusSmall, Decimal.addScaled)
}

func (d Decimal) alignScale(e Decimal, minus operation, mixed checked) (r Decimal, err error) {
	if d.Prec() == e.Prec() {
		r = minus(d, e)
	} else {
		r, err = mixed(d, e)
	}
	return
}

func (d Decimal) addScaled(e Decimal) (Decimal, error) {
	return d.addMixed(e, Decimal.fastAdd, Decimal.addCoarse)
}

// addCoarse adds d to the value with more decimals. Data mixes both orders, and mixed is a call.
func (d Decimal) addCoarse(e Decimal) (Decimal, error) {
	return d.addFlipped(e, Decimal.fastAdd, Decimal.mixed)
}

func (d Decimal) addFlipped(e Decimal, fast, slow checked) (r Decimal, err error) {
	if d.hi == 0 && uint8(e.flags) > uint8(d.flags) {
		r, err = fast(e, d)
	} else {
		r, err = slow(d, e)
	}
	return
}

func (d Decimal) addMixed(e Decimal, fast, slow checked) (r Decimal, err error) {
	if e.hi|uint64((d.flags-e.flags)&32) == 0 {
		r, err = fast(d, e)
	} else {
		r, err = slow(d, e)
	}
	return
}

func (d Decimal) fastAdd(e Decimal) (Decimal, error) {
	return d.scaleAndAdd(e, Decimal.chooseSign)
}

func (d Decimal) scaleAndAdd(e Decimal, next checked) (Decimal, error) {
	delta := d.flags - e.flags
	e.hi, e.lo = bits.Mul64(e.lo, divisors[delta&31])
	return next(d, e)
}

func (d Decimal) chooseSign(e Decimal) (Decimal, error) {
	return d.alignSign(e, Decimal.minusSmall, Decimal.plus)
}

func (d Decimal) alignSign(e Decimal, minus operation, plus checked) (r Decimal, err error) {
	if (d.flags-e.flags)&negative == 0 {
		r, err = plus(d, e)
	} else {
		r = minus(d, e)
	}
	return
}

func (d Decimal) mixed(e Decimal) (Decimal, error) {
	if d.Prec() < e.Prec() {
		d, e = e, d
	}
	var top uint64
	e.lo, e.hi, top = e.scaled(d.Prec())
	if top == 0 {
		return d.chooseSign(e)
	}
	if top != 1 || (d.flags^e.flags)&negative == 0 {
		return Decimal{}, ErrOverflow
	}
	lo, c := bits.Sub64(e.lo, d.lo, 0)
	hi, c := bits.Sub64(e.hi, d.hi, c)
	if c == 0 {
		return Decimal{}, ErrOverflow
	}
	return Decimal{lo, hi, d.flags ^ negative}, nil
}

func (d Decimal) minusSmall(e Decimal) Decimal {
	lo, c := bits.Sub64(d.lo, e.lo, 0)
	hi, c := bits.Sub64(d.hi, e.hi, c)
	if c == 0 {
		if lo|hi == 0 {
			return Decimal{}
		}
		return Decimal{lo, hi, d.flags}
	}
	lo, c = bits.Sub64(0, lo, 0)
	return Decimal{lo, -hi - c, d.flags ^ negative}
}

func (d Decimal) Mul(e Decimal) (Decimal, error) {
	return d.multiply(e, Decimal.mulSmall, Decimal.mulWide)
}

func (d Decimal) multiply(e Decimal, small operation, wide checked) (r Decimal, err error) {
	if d.hi|e.hi != 0 || uint8(d.flags+e.flags) > DefaultPrec {
		r, err = wide(d, e)
	} else {
		r = small(d, e)
	}
	return
}

func (d Decimal) mulSmall(e Decimal) Decimal {
	hi, lo := bits.Mul64(d.lo, e.lo)
	return decimal(lo, hi, d.flags+e.flags)
}

func (d Decimal) mulWide(e Decimal) (Decimal, error) {
	return d.mulLimit(e, Decimal.mulMax, Decimal.mulOther)
}

func (d Decimal) mulLimit(e Decimal, fast operation, slow checked) (v Decimal, err error) {
	if uint8(d.flags+e.flags) == 2*maxPrec && (d.hi|e.hi)>>31 == 0 {
		v = fast(d, e)
	} else {
		v, err = slow(d, e)
	}
	return
}

func (d Decimal) mulOther(e Decimal) (Decimal, error) {
	flags := d.flags + e.flags
	if d.hi|e.hi == 0 {
		hi, lo := bits.Mul64(d.lo, e.lo)
		return reduceSmall(Decimal{lo, hi, flags}), nil
	}
	v := product(d, e)
	if uint8(flags) <= DefaultPrec {
		return v.result(flags)
	}
	if v.w3 != 0 || v.w2 >= divisors[(flags-maxPrec)&31] {
		return Decimal{}, ErrOverflow
	}
	if v.w2 == 0 {
		return reduceSmall(Decimal{v.w0, v.w1, flags}), nil
	}
	return reduceProduct(v.w2, v.w1, v.w0, flags), nil
}

func (d Decimal) mulMax(e Decimal) Decimal { return d.fullProduct(e, combineProduct) }

type productSum func(mid, lo, x, a, y, b, top uint64, flags uint32) Decimal

func (d Decimal) fullProduct(e Decimal, sum productSum) Decimal {
	mid, lo := bits.Mul64(d.lo, e.lo)
	x, a := bits.Mul64(d.lo, e.hi)
	y, b := bits.Mul64(d.hi, e.lo)
	return sum(mid, lo, x, a, y, b, d.hi*e.hi, d.flags+e.flags)
}

func combineProduct(mid, lo, x, a, y, b, top uint64, flags uint32) Decimal {
	return combineWords(mid, lo, x, a, y, b, top, flags, finishMax)
}

type reducer func(uint64, uint64, uint64, uint32) Decimal

func combineWords(mid, lo, x, a, y, b, top uint64, flags uint32, reduce reducer) Decimal {
	mid, c := bits.Add64(mid, a, 0)
	h, _ := bits.Add64(x, y, c)
	mid, c = bits.Add64(mid, b, 0)
	h, _ = bits.Add64(h, top, c)
	return reduce(h, mid, lo, flags)
}

func finishMax(h, mid, lo uint64, flags uint32) Decimal { return reduceMax(h, mid, lo, flags) }

func reduceMax(h, mid, lo uint64, flags uint32) Decimal {
	const scale = 10_000_000_000_000_000_000
	const odd = scale >> maxPrec
	const inv = (1 << 192) / scale
	const a = inv >> 64 & (1<<64 - 1)
	const b = inv & (1<<64 - 1)
	hi, q := bits.Mul64(h, a)
	u, _ := bits.Mul64(h, b)
	v, _ := bits.Mul64(mid, a)
	q, c := bits.Add64(q, u, 0)
	hi, _ = bits.Add64(hi, 0, c)
	low, c := bits.Add64(mid, v, 0)
	h, _ = bits.Add64(h, 0, c)
	q, c = bits.Add64(q, low, 0)
	hi, _ = bits.Add64(hi, h, c)
	r := (lo>>maxPrec | mid<<(64-maxPrec)) - q*odd
	fix, _ := bits.Mul64(r, (1<<108)/odd+1)
	q, c = bits.Add64(q, fix>>44, 0)
	hi, _ = bits.Add64(hi, 0, c)
	return decimal(q, hi, flags-maxPrec)
}

func (d Decimal) quotientParts(m *power) (uint64, uint64, uint64) {
	hi, lo := bits.Mul64(d.hi, m.hi)
	a, _ := bits.Mul64(d.lo, m.hi)
	b, _ := bits.Mul64(d.hi, m.lo)
	return hi, lo, a + b
}

func reduceSmall(d Decimal) Decimal {
	k := uint64(d.flags-maxPrec) & 31
	m := &powers[k]
	hi, lo, mid := d.quotientParts(m)
	fix := m.correction(d, k, lo+mid)
	lo, c := bits.Add64(lo, mid+fix, 0)
	hi, _ = bits.Add64(hi, 0, c)
	return decimal(lo, hi, d.flags-uint32(k))
}

type comparison func(Decimal, Decimal) int

func (d Decimal) Cmp(e Decimal) int {
	return d.compare(e, Decimal.compareScaled)
}

func (d Decimal) compare(e Decimal, scaled comparison) int {
	if d.flags == e.flags {
		return d.order(e, 1|int(int32(d.flags)>>31))
	}
	return scaled(d, e)
}

func (d Decimal) compareAligned(e Decimal) int { return d.compareFinal(e, 0) }

func (d Decimal) compareScaled(e Decimal) int {
	return d.compareMixed(e, Decimal.compareAligned, Decimal.compareWide)
}

func (d Decimal) compareMixed(e Decimal, same, wide comparison) int {
	if k := d.flags - e.flags; k <= maxPrec && e.hi == 0 {
		e.hi, e.lo = bits.Mul64(e.lo, divisors[k&31])
		return same(d, e)
	}
	return wide(d, e)
}

func (d Decimal) compareWide(e Decimal) int {
	return d.compareSign(e, Decimal.reverseCmp)
}

func (d Decimal) compareSign(e Decimal, reverse comparison) int {
	if (d.flags^e.flags)&negative != 0 {
		return 1 | int(int32(d.flags)>>31)
	}
	return reverse(d, e)
}

func (d Decimal) reverseCmp(e Decimal) int {
	return d.reverseMixed(e, Decimal.compareAligned, Decimal.fallbackCmp)
}

func (d Decimal) reverseMixed(e Decimal, same, wide comparison) int {
	if k := e.flags - d.flags; k <= maxPrec && d.hi == 0 {
		d.hi, d.lo = bits.Mul64(d.lo, divisors[k&31])
		return same(d, e)
	}
	return wide(d, e)
}

func (d Decimal) order(e Decimal, sign int) int {
	if d.hi != e.hi {
		if runtime.GOARCH == "amd64" {
			if d.hi < e.hi {
				return -sign
			}
			return sign
		}
		d.lo, e.lo = d.hi, e.hi
	}
	if d.lo == e.lo {
		return 0
	}
	if d.lo < e.lo {
		return -sign
	}
	return sign
}

type finishComparison func(Decimal, Decimal, uint64) int
type scaleWords func(Decimal, uint8) (uint64, uint64, uint64)

func (d Decimal) fallbackCmp(e Decimal) int {
	return d.compareWords(e, Decimal.scaled, Decimal.compareFinal)
}

func (d Decimal) compareWords(e Decimal, scale scaleWords, final finishComparison) int {
	if d.flags > e.flags {
		d, e = e, d
		d.flags ^= negative
	}
	var top uint64
	d.lo, d.hi, top = scale(d, e.Prec())
	return final(d, e, top)
}

func (d Decimal) compareFinal(e Decimal, extra uint64) int {
	sign := 1 | int(int32(d.flags)>>31)
	if d.hi != e.hi {
		d.lo, e.lo = d.hi, e.hi
	}
	result := sign
	if d.lo < e.lo {
		result = -sign
	}
	if d.lo == e.lo {
		result = 0
	}
	if extra != 0 {
		result = sign
	}
	return result
}

func (d Decimal) Equal(e Decimal) bool {
	return d.equal(e, Decimal.matchScale)
}

func (d Decimal) equal(e Decimal, scaled func(Decimal, Decimal) bool) bool {
	if d.flags == e.flags {
		return d.lo == e.lo && d.hi == e.hi
	}
	if (d.flags^e.flags)&negative != 0 {
		return false
	}
	if d.flags > e.flags {
		d, e = e, d
	}
	if e.lo&1 != 0 {
		return false
	}
	return scaled(d, e)
}

func (d Decimal) matchScale(e Decimal) bool {
	lo, hi, top := d.scaled(uint8(e.flags))
	return lo == e.lo && hi == e.hi && top == 0
}

type narrowRound func(Decimal, uint8, uint8, *power) Decimal
type wideRound func(Decimal, uint8, uint8) Decimal

func (d Decimal) Round(places uint8) Decimal {
	return d.round(places, 1, Decimal.round64, Decimal.round128)
}

func (d Decimal) RoundBank(places uint8) Decimal {
	return d.round(places, 2, Decimal.round64, Decimal.round128)
}

func (d Decimal) Truncate(places uint8) Decimal {
	return d.round(places, 0, Decimal.trunc64, Decimal.round128)
}

func (d Decimal) roundTo64(mode, k uint8, m *power) Decimal {
	return d.roundApprox(mode, k, m, correctRound)
}

type correction func(Decimal, uint8, uint8, *power, uint64) Decimal

func (d Decimal) roundApprox(mode, k uint8, m *power, fix correction) Decimal {
	x := d.hi<<(m.left&63) | d.lo>>(m.right&63)
	q, _ := bits.Mul64(x, m.norm)
	return fix(d, mode, k, m, q+x)
}
