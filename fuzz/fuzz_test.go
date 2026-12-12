package fuzz

import (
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
		{false, 0, 37, 0},
		{true, 0, 12575, 2},
		{false, 0, 7531849, 6},
		{false, 0, 123455139, 4},
		{false, 0, 17225345135, 8},
		{true, 124, 987654321, 19},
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
			g := grecimal.NewFromHiLo(neg, hi, lo, prec)
			zero, _ := z.NewFromHiLo(neg, hi, lo, prec)
			other, _ := u.NewFromHiLo(neg, hi, lo, prec)
			check(t, "String", g, zero, other)
			var buf [48]byte
			if text := g.Append(buf[:0]); string(text) != zero.String() {
				t.Fatalf("Append: grecimal=%s zerodecimal=%s udecimal=%s", text, zero.String(), other.String())
			}
			s := zero.StringFixed(prec)
			check(t, "NewFromString", grecimal.NewFromString(s), z.RequireFromString(s), u.MustParse(s))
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
		if r, err := za.Add(zb); err == nil {
			check(t, "Add", a.Add(b), r, ua.Add(ub))
		}
		if r, err := za.Sub(zb); err == nil {
			check(t, "Sub", a.Sub(b), r, ua.Sub(ub))
		}
		if r, err := za.Mul(zb); err == nil {
			check(t, "Mul", a.Mul(b), r, ua.Mul(ub))
		}
		if r, err := za.Div(zb); err == nil {
			check(t, "Div", a.Div(b), r, ua.MustDiv(ub).Trunc(r.Prec()))
		}
		if r, err := za.Mod(zb); err == nil {
			check(t, "Mod", a.Mod(b), r, ua.MustMod(ub))
		}
		p := bp % 20
		check(t, "Round", a.Round(p), za.Round(p), ua.RoundHAZ(p))
		check(t, "RoundBank", a.RoundBank(p), za.RoundBank(p), ua.RoundBank(p))
		check(t, "Truncate", a.Truncate(p), za.Truncate(p), ua.Trunc(p))
		i := int64(bl)
		if r, err := z.Sum(za, zb, z.NewFromInt(i)); err == nil {
			check(t, "Sum", grecimal.Sum([]grecimal.Decimal{a, b, grecimal.NewFromInt(i)}), r, ua.Add(ub).Add(u.MustFromInt64(i, 0)))
		}
	})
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
			gs[i] = grecimal.New(v, x.Prec)
			zs[i] = a
			us = us.Add(c)
			zd = zd.MustAdd(a.MustMul(b))
			ud = ud.Add(c.Mul(d))
			check(t, "Column.Add", grecimal.New(sums.Coeffs[i], sums.Prec), a.MustAdd(b), c.Add(d))
			check(t, "Column.Sub", grecimal.New(diffs.Coeffs[i], diffs.Prec), a.MustSub(b), c.Sub(d))
			check(t, "Column.Mul", grecimal.New(products.Coeffs[i], products.Prec), a.MustMul(b), c.Mul(d))
		}
		total := z.MustSum(zs[0], zs[1:]...)
		check(t, "Sum", grecimal.Sum(gs), total, us)
		check(t, "Column.Sum", x.Sum(), total, us)
		check(t, "Column.Dot", x.Dot(y), zd, ud)

		x.Prec, y.Prec = p%10, q%10
		var dot z.Decimal
		var mixed, wide u.Decimal
		for i, v := range x.Coeffs {
			prec := data[2*i+1] % 20
			gs[i] = grecimal.New(v, prec)
			zs[i] = z.MustNew(v, -int32(prec))
			mixed = mixed.Add(u.MustFromInt64(v, prec))
			a, b := v*4_500_001, y.Coeffs[i]*960_013
			x.Coeffs[i], y.Coeffs[i] = a, b
			dot = dot.MustAdd(z.MustNew(a, -int32(x.Prec)).MustMul(z.MustNew(b, -int32(y.Prec))))
			wide = wide.Add(u.MustFromInt64(a, x.Prec).Mul(u.MustFromInt64(b, y.Prec)))
		}
		check(t, "Sum", grecimal.Sum(gs), z.MustSum(zs[0], zs[1:]...), mixed)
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
	f.Add(uint32(5912597), uint32(51327333), uint8(4), uint8(6))
	f.Fuzz(func(t *testing.T, x, y uint32, p, q uint8) {
		a, b := int64(x>>1), int64(y>>2)+1
		p, q = p%10, q%10
		da, db := grecimal.New(a, p), grecimal.New(b, q)
		za, zb := z.MustNew(a, -int32(p)), z.MustNew(b, -int32(q))
		ua, ub := u.MustFromInt64(a, p), u.MustFromInt64(b, q)
		check(t, "Div", da.Div(db), za.MustDiv(zb), ua.MustDiv(ub))
		check(t, "Mod", da.Mod(db), za.MustMod(zb), ua.MustMod(ub))
	})
}
