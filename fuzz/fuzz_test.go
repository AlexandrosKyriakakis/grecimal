package fuzz

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"github.com/AlexandrosKyriakakis/grecimal"
	z "github.com/AlexandrosKyriakakis/zerodecimal"
	u "github.com/quagmt/udecimal"
)

func FuzzDecimal(f *testing.F) {
	seeds := []struct {
		neg    bool
		hi, lo uint64
		prec   uint8
	}{
		{false, 0, 0, 0},
		{false, 0, 37, 0},
		{true, 0, 12575, 2},
		{false, 0, 7531849, 6},
		{false, 0, 123455139, 4},
		{false, 0, 17225345135, 8},
		{true, 124, 987654321, 19},
		{false, 1<<31 - 1, ^uint64(0), 19},
		{true, 1 << 31, 0, 19},
		{false, 0, 1, 19},
		{false, 67324128, 1445952430545048392, 19},
		{true, 53491, 13597864269159712460, 19},
		{false, 11716274389478047744, 156450265686877, 18},
		{false, 0, 155385612153281505, 18},
		{false, 15372649087531268412, 9715682, 8},
	}
	for _, a := range seeds {
		for _, b := range seeds {
			f.Add(a.neg, a.hi, a.lo, a.prec, b.neg, b.hi, b.lo, b.prec)
		}
	}
	for i, x := range divisionEdges {
		f.Add(i&1 != 0, x.ah, x.al, x.ap, false, x.bh, x.bl, x.bp)
	}
	for a, b := range boundaries(10000) {
		f.Add(a.neg, a.hi, a.lo, a.prec, b.neg, b.hi, b.lo, b.prec)
	}

	f.Fuzz(func(t *testing.T, an bool, ah, al uint64, ap uint8, bn bool, bh, bl uint64, bp uint8) {
		decimals(t, raw{an, ah, al, ap % 20}, raw{bn, bh, bl, bp % 20})
		// The fuzzer moves a number by at most 100 per step and so stays close to the seeds. This pair can be anywhere.
		a, b := generate(rand.New(rand.NewPCG(ah^bl, al^bh)))
		decimals(t, a, b)
	})
}

func logOperands(t *testing.T, x, y raw) {
	if t.Failed() {
		t.Logf("operands: %+v and %+v", x, y)
	}
}

func decimals(t *testing.T, x, y raw) {
	defer logOperands(t, x, y)
	operand := func(v raw) (grecimal.Decimal, z.Decimal, u.Decimal) {
		neg, hi, lo, prec := v.neg, v.hi, v.lo, v.prec
		g, err := grecimal.NewFromHiLo(neg, hi, lo, prec)
		zero, want := z.NewFromHiLo(neg, hi, lo, prec)
		compare(t, "NewFromHiLo", result(g, err), result(zero, want))
		other, _ := u.NewFromHiLo(neg, hi, lo, prec)
		check(t, "String", g, zero, other)
		var buf [48]byte
		text, err := g.AppendText(buf[:1])
		wantText, want := zero.AppendText([]byte{0})
		refText, ref := other.AppendText([]byte{0})
		if err != want || err != ref || !bytes.Equal(text, wantText) || !bytes.Equal(text, refText) {
			t.Fatalf("AppendText: grecimal=%q zerodecimal=%q udecimal=%q", text, wantText, refText)
		}
		compare(t, "Neg", result(g.Neg(), nil), result(zero.Neg(), nil), other.Neg())
		compare(t, "Abs", result(g.Abs(), nil), result(zero.Abs(), nil), other.Abs())
		compare(t, "Floor", result(g.Floor(), nil), result(zero.Floor(), nil), other.Floor())
		compare(t, "Ceil", result(g.Ceil(), nil), result(zero.Ceil(), nil), other.Ceil())
		if g.Sign() != zero.Sign() || g.IsZero() != zero.IsZero() || g.IsPositive() != zero.IsPositive() || g.IsNegative() != zero.IsNegative() {
			t.Fatalf("sign of %s: grecimal=%d zerodecimal=%d", zero, g.Sign(), zero.Sign())
		}
		s := zero.StringFixed(prec)
		compare(t, "NewFromString", result(grecimal.NewFromString(s)), result(z.NewFromString(s)), u.MustParse(s))
		return g, zero, other
	}
	a, za, ua := operand(x)
	b, zb, ub := operand(y)
	if got, want, ref := a.Cmp(b), za.Cmp(zb), ua.Cmp(ub); got != want || got != ref {
		t.Fatalf("Cmp: grecimal=%d zerodecimal=%d udecimal=%d", got, want, ref)
	}
	if b.Cmp(a) != zb.Cmp(za) || a.LessThan(b) != za.LessThan(zb) || a.LessThanOrEqual(b) != za.LessThanOrEqual(zb) ||
		a.GreaterThan(b) != za.GreaterThan(zb) || a.GreaterThanOrEqual(b) != za.GreaterThanOrEqual(zb) {
		t.Fatalf("order of %s and %s differs from zerodecimal", za, zb)
	}
	if got, want, ref := a.Equal(b), za.Equal(zb), ua.Equal(ub); got != want || got != ref || b.Equal(a) != got {
		t.Fatalf("Equal: grecimal=%v zerodecimal=%v udecimal=%v", got, want, ref)
	}
	compare(t, "Add", result(a.Add(b)), result(za.Add(zb)), ua.Add(ub))
	compare(t, "Sub", result(a.Sub(b)), result(za.Sub(zb)), ua.Sub(ub))
	compare(t, "Mul", result(a.Mul(b)), result(za.Mul(zb)), ua.Mul(ub))
	division(t, a, b, za, zb, ua, ub)
	p := y.prec
	compare(t, "Round", result(a.Round(p), nil), result(za.Round(p), nil), ua.RoundHAZ(p))
	compare(t, "RoundBank", result(a.RoundBank(p), nil), result(za.RoundBank(p), nil), ua.RoundBank(p))
	compare(t, "RoundUp", result(a.RoundUp(p), nil), result(za.RoundUp(p), nil), ua.RoundAwayFromZero(p))
	compare(t, "Truncate", result(a.Truncate(p), nil), result(za.Truncate(p), nil), ua.Trunc(p))
	i := int64(y.lo)
	compare(t, "Sum", result(grecimal.Sum(a, b, grecimal.NewFromInt(i))), result(z.Sum(za, zb, z.NewFromInt(i))), ua.Add(ub).Add(u.MustFromInt64(i, 0)))
}

// divisionEdges holds one pair for every constant and guard of the division estimates.
// Each pair gives a wrong result when the constant or guard named beside it is loosened.
var divisionEdges = []struct {
	ah, al uint64
	ap     uint8
	bh, bl uint64
	bp     uint8
}{
	{0x104619, 0x968e9af88eb3add9, 19, 0x45, 0xff482897d681ec02, 19},                  // divWide: bias below 2^-50
	{0xa, 0x27ffffffffffb, 16, 0x2, 0x7fffffffffff, 16},                               // divWide: +0.75 too small
	{0x7, 0xfffffffffffffffe, 15, 0x3, 0xffffffffffffffff, 15},                        // divWide: +0.75 too small
	{0x2, 0xffffffffffffffe, 4, 0x1, 0x7ffffffffffffff, 4},                            // divWide: divisor below 2^65
	{0x100000000ffff, 0xfffffffffffffffc, 12, 0x100000001, 0x0, 12},                   // divWide: divisor from 2^94
	{0xc000000000000, 0x7ffffffffffffe, 10, 0x3, 0x20, 10},                            // div128: reciprocal not biased
	{0x178ea22726, 0x87a2e5a8a59bd716, 3, 0xc3d83941a6e4, 0xbb2e532f31, 13},           // div128: reciprocal not biased, quotient below 2^88
	{0x31ffffffffffffff, 0xfd00000000000000, 7, 0x31, 0xfffffffffffffffd, 7},          // div128: no +0.5
	{0x2d99ce2e444323, 0x4d2e47e04f484046, 2, 0xffffffffffffffff, 0x0, 16},            // div128: first stage skipped
	{0x22073a8, 0x515171d5da22bffa, 0, 0x3fffffffffff, 0xffffffffffffffff, 18},        // div128: first stage skipped
	{0x212caeab6f99, 0x3dcdf7f6f60d9afa, 0, 0x40000000000002, 0xffffffffffffffff, 18}, // mod: quotient from 2^48
	{0x13, 0x92756bbce77c7b7c, 7, 0x60566e, 0x5, 14},                                  // mod: no +0.5
	{0x157bbd5, 0x474ca3d4c6878d97, 0, 0x8000000000000001, 0x40000000001, 18},         // mod: divisor from 2^127
	{0x7, 0xa1f56be1799ecd01, 0, 0x5, 0x19099759cb3bf5f, 19},                          // wideDigit: two corrections
	{0x155e, 0xd31cb30f918d4a3b, 0, 0x1, 0xfd354d1409160c01, 19},                      // wideDigit: top word equals the divisor's
	{0x3, 0xfffffffffffffff7, 11, 0x1, 0xfffffffffffffffd, 11},                        // modReduce: quotient above the high word
	{0x1, 0xb49505e1f137e57f, 19, 0x0, 0x8000000000000001, 19},                        // digitEstimate: reciprocal not biased
	{0x1, 0x134d7dbeda40f7f7, 15, 0x0, 0x89a6bedf6d207bfe, 15},                        // digitEstimate: bias below 2^-50
	{0xf97cda71407fdbfd, 0x683258ebf8023ff, 9, 0x0, 0xf97cda71407fdbfe, 9},            // digitEstimate: bias below 2^-50
	{0x1fffffffffffff, 0xffe0000000000001, 6, 0x0, 0x20000000000000, 6},               // digitFinish: no +0.5
	{0xdbd, 0xf00000000000dbde, 12, 0x0, 0xdbdf, 12},                                  // digitFinish: remainder not corrected
	{0x0, 0xc0000001, 14, 0x0, 0x80000001, 14},                                        // divLow: divisor from 2^31
	{0x3fffff8007ff, 0xfff00000007fffff, 6, 0x800000, 0x10000000000001, 6},            // remFast: quotient from 2^20
	{0x31, 0x6ffffffffb, 1, 0x7, 0xfffffffff, 1},                                      // remFast: one correction
	{0x51c23ac7a, 0x7ba4f6ab9ff43ea5, 2, 0x242af, 0xfffffffffffffffe, 2},              // reciprocal: Newton step
}

func division(t *testing.T, a, b grecimal.Decimal, za, zb z.Decimal, ua, ub u.Decimal) {
	q, r, err := a.QuoRem(b)
	zq, zr, ze := za.QuoRem(zb)
	uq, ur, ue := ua.QuoRem(ub)
	ud, de := ua.Div(ub)
	if (ze == z.ErrDivideByZero) != (ue == u.ErrDivideByZero) || de != ue {
		t.Fatalf("QuoRem: zerodecimal=%v udecimal=%v Div=%v", ze, ue, de)
	}
	compare(t, "QuoRem quotient", result(q, err), result(zq, ze), uq)
	compare(t, "QuoRem remainder", result(r, err), result(zr, ze))
	compare(t, "Mod", result(a.Mod(b)), result(za.Mod(zb)))
	if ze == nil {
		check(t, "Mod", r, zr, ur)
	}
	zd := result(za.Div(zb))
	compare(t, "Div", result(a.Div(b)), zd, ud.Trunc(zd.value.Prec()))
}

func FuzzColumn(f *testing.F) {
	f.Add([]byte("AAPL BTCUSD EURUSD"), uint8(4), uint8(2))
	f.Add([]byte("123456789"), uint8(14), uint8(17))
	f.Add([]byte("AUDCAD AUDCHF AUDJPY AUDUSD CADCHF CADJPY EURGBP EURJPY EURUSD GBPUSD"), uint8(6), uint8(4))
	f.Fuzz(func(t *testing.T, data []byte, p, q uint8) {
		n := len(data) / 2
		if n == 0 {
			return
		}
		p %= 20
		q = (p/10)*10 + q%10
		x := grecimal.Column{Coeffs: make([]int64, n), Prec: p}
		y := grecimal.Column{Coeffs: make([]int64, n), Prec: q}
		for i := range n {
			x.Coeffs[i], y.Coeffs[i] = int64(int8(data[2*i]))*15481357, int64(int8(data[2*i+1]))*13317617
		}
		gs := make([]grecimal.Decimal, n)
		zs := make([]z.Decimal, n)
		var zd z.Decimal
		var us, ud u.Decimal
		sums := column(x.Add(make([]int64, n), y))
		diffs := column(x.Sub(make([]int64, n), y))
		products := column(x.Mul(make([]int64, n), y))
		for i, v := range x.Coeffs {
			a, b := z.MustNew(v, -int32(x.Prec)), z.MustNew(y.Coeffs[i], -int32(y.Prec))
			c, d := u.MustFromInt64(v, x.Prec), u.MustFromInt64(y.Coeffs[i], y.Prec)
			gs[i] = grecimal.MustNew(v, -int32(x.Prec))
			zs[i] = a
			us = us.Add(c)
			zd = zd.MustAdd(a.MustMul(b))
			ud = ud.Add(c.Mul(d))
			check(t, "Column.Add", grecimal.MustNew(sums.Coeffs[i], -int32(sums.Prec)), a.MustAdd(b), c.Add(d))
			check(t, "Column.Sub", grecimal.MustNew(diffs.Coeffs[i], -int32(diffs.Prec)), a.MustSub(b), c.Sub(d))
			check(t, "Column.Mul", grecimal.MustNew(products.Coeffs[i], -int32(products.Prec)), a.MustMul(b), c.Mul(d))
		}
		total := z.MustSum(zs[0], zs[1:]...)
		check(t, "Sum", grecimal.MustSum(gs[0], gs[1:]...), total, us)
		check(t, "Column.Sum", decimal(x.Sum()), total, us)
		check(t, "Column.Dot", decimal(x.Dot(y)), zd, ud)

		x.Prec, y.Prec = p%10, q%10
		var dot z.Decimal
		var mixed, wide u.Decimal
		for i, v := range x.Coeffs {
			prec := data[2*i+1] % 20
			gs[i] = grecimal.MustNew(v, -int32(prec))
			zs[i] = z.MustNew(v, -int32(prec))
			mixed = mixed.Add(u.MustFromInt64(v, prec))
			a, b := v*4_500_001, y.Coeffs[i]*960_013
			x.Coeffs[i], y.Coeffs[i] = a, b
			dot = dot.MustAdd(z.MustNew(a, -int32(x.Prec)).MustMul(z.MustNew(b, -int32(y.Prec))))
			wide = wide.Add(u.MustFromInt64(a, x.Prec).Mul(u.MustFromInt64(b, y.Prec)))
		}
		check(t, "Sum", grecimal.MustSum(gs[0], gs[1:]...), z.MustSum(zs[0], zs[1:]...), mixed)
		check(t, "Column.Dot", decimal(x.Dot(y)), dot, wide)

		x.Prec, y.Prec = 16, 16
		sums, diffs, products = column(x.Add(sums.Coeffs, y)), column(x.Sub(diffs.Coeffs, y)), column(x.Mul(products.Coeffs, y))
		if sums.Prec != 16 || diffs.Prec != 16 || products.Prec != 19 {
			t.Fatalf("precisions %d %d %d, want 16 16 19", sums.Prec, diffs.Prec, products.Prec)
		}
		zd, ud = z.Decimal{}, u.Decimal{}
		for i, v := range x.Coeffs {
			a, b := z.MustNew(v, -16), z.MustNew(y.Coeffs[i], -16)
			c, d := u.MustFromInt64(v, 16), u.MustFromInt64(y.Coeffs[i], 16)
			zd, ud = zd.MustAdd(a), ud.Add(c)
			check(t, "Column.Add", grecimal.MustNew(sums.Coeffs[i], -16), a.MustAdd(b), c.Add(d))
			check(t, "Column.Sub", grecimal.MustNew(diffs.Coeffs[i], -16), a.MustSub(b), c.Sub(d))
			check(t, "Column.Mul", grecimal.MustNew(products.Coeffs[i], -19), a.MustMul(b), c.Mul(d))
		}
		check(t, "Column.Sum", decimal(x.Sum()), zd, ud)
	})
}

func column(c grecimal.Column, err error) grecimal.Column {
	if err != nil {
		panic(err)
	}
	return c
}

func decimal(d grecimal.Decimal, err error) grecimal.Decimal {
	if err != nil {
		panic(err)
	}
	return d
}

func check(t *testing.T, op string, g grecimal.Decimal, zero z.Decimal, other u.Decimal) {
	got, want, ref := g.String(), zero.String(), other.String()
	if got != want || got != ref {
		t.Fatalf("%s: grecimal=%s zerodecimal=%s udecimal=%s", op, got, want, ref)
	}
}

func FuzzDivMod(f *testing.F) {
	f.Add(uint32(1722534513), uint32(871203), uint8(8), uint8(4))
	f.Add(uint32(123456), uint32(0), uint8(6), uint8(2))
	f.Add(uint32(5912597), uint32(51327333), uint8(4), uint8(6))
	f.Fuzz(func(t *testing.T, x, y uint32, p, q uint8) {
		a, b := int64(x>>1), int64(y>>2)
		p, q = p%10, q%10
		da, db := grecimal.MustNew(a, -int32(p)), grecimal.MustNew(b, -int32(q))
		za, zb := z.MustNew(a, -int32(p)), z.MustNew(b, -int32(q))
		ua, ub := u.MustFromInt64(a, p), u.MustFromInt64(b, q)
		division(t, da, db, za, zb, ua, ub)
	})
}

type reply[T any] struct {
	value T
	err   error
}

func result[T any](v T, err error) reply[T] { return reply[T]{v, err} }

var equivalent = map[error]error{
	nil:                      nil,
	z.ErrOverflow:            grecimal.ErrOverflow,
	z.ErrDivideByZero:        grecimal.ErrDivideByZero,
	z.ErrUnderflow:           grecimal.ErrUnderflow,
	z.ErrInexact:             grecimal.ErrInexact,
	z.ErrInvalidRoundingMode: grecimal.ErrInvalidRoundingMode,
	z.ErrPrecOutOfRange:      grecimal.ErrPrecOutOfRange,
	z.ErrEmptyString:         grecimal.ErrEmptyString,
	z.ErrMaxStrLen:           grecimal.ErrMaxStrLen,
	z.ErrInvalidFormat:       grecimal.ErrInvalidFormat,
	z.ErrInvalidBinaryData:   grecimal.ErrInvalidBinaryData,
	z.ErrJSONNull:            grecimal.ErrJSONNull,
	z.ErrScanFloat:           grecimal.ErrScanFloat,
	z.ErrScanNil:             grecimal.ErrScanNil,
	z.ErrScanType:            grecimal.ErrScanType,
	z.ErrInvalidFloat:        grecimal.ErrInvalidFloat,
	z.ErrIntPartOverflow:     grecimal.ErrIntPartOverflow,
}

func compare(t *testing.T, op string, got reply[grecimal.Decimal], want reply[z.Decimal], ref ...u.Decimal) {
	if err, ok := equivalent[want.err]; !ok || got.err != err {
		t.Fatalf("%s: grecimal=%v zerodecimal=%v", op, got.err, want.err)
	}
	n, h, l, p := got.value.ToHiLo()
	zn, zh, zl, zp := want.value.ToHiLo()
	if n != zn || h != zh || l != zl || p != zp {
		t.Fatalf("%s: grecimal=%#v zerodecimal=%#v", op, got.value, want.value)
	}
	if len(ref) > 0 {
		if got.err == nil {
			check(t, op, got.value, want.value, ref[0])
		} else if _, _, _, _, fits := ref[0].ToHiLo(); got.err == grecimal.ErrOverflow && fits {
			t.Fatalf("%s: unexpected overflow, udecimal=%s", op, ref[0])
		}
	}
}
