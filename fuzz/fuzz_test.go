package fuzz

import (
	"bytes"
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

	f.Fuzz(func(t *testing.T, an bool, ah, al uint64, ap uint8, bn bool, bh, bl uint64, bp uint8) {
		operand := func(neg bool, hi, lo uint64, prec uint8) (grecimal.Decimal, z.Decimal, u.Decimal) {
			prec %= 20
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
			s := zero.StringFixed(prec)
			compare(t, "NewFromString", result(grecimal.NewFromString(s)), result(z.NewFromString(s)), u.MustParse(s))
			return g, zero, other
		}
		a, za, ua := operand(an, ah, al, ap)
		b, zb, ub := operand(bn, bh, bl, bp)
		if got, want, ref := a.Cmp(b), za.Cmp(zb), ua.Cmp(ub); got != want || got != ref {
			t.Fatalf("Cmp: grecimal=%d zerodecimal=%d udecimal=%d", got, want, ref)
		}
		if got, want, ref := a.Equal(b), za.Equal(zb), ua.Equal(ub); got != want || got != ref || b.Equal(a) != got {
			t.Fatalf("Equal: grecimal=%v zerodecimal=%v udecimal=%v", got, want, ref)
		}
		compare(t, "Add", result(a.Add(b)), result(za.Add(zb)), ua.Add(ub))
		compare(t, "Sub", result(a.Sub(b)), result(za.Sub(zb)), ua.Sub(ub))
		compare(t, "Mul", result(a.Mul(b)), result(za.Mul(zb)), ua.Mul(ub))
		division(t, a, b, za, zb, ua, ub)
		p := bp % 20
		check(t, "Round", a.Round(p), za.Round(p), ua.RoundHAZ(p))
		check(t, "RoundBank", a.RoundBank(p), za.RoundBank(p), ua.RoundBank(p))
		check(t, "RoundUp", a.RoundUp(p), za.RoundUp(p), ua.RoundAwayFromZero(p))
		check(t, "Truncate", a.Truncate(p), za.Truncate(p), ua.Trunc(p))
		i := int64(bl)
		compare(t, "Sum", result(grecimal.Sum(a, b, grecimal.NewFromInt(i))), result(z.Sum(za, zb, z.NewFromInt(i))), ua.Add(ub).Add(u.MustFromInt64(i, 0)))
	})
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
		sums := x.Add(make([]int64, n), y)
		diffs := x.Sub(make([]int64, n), y)
		products := x.Mul(make([]int64, n), y)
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
		check(t, "Column.Sum", x.Sum(), total, us)
		check(t, "Column.Dot", x.Dot(y), zd, ud)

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
		check(t, "Column.Dot", x.Dot(y), dot, wide)
	})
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
