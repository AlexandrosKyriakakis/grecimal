package fuzz

import (
	"bytes"
	"math"
	"testing"

	"github.com/AlexandrosKyriakakis/grecimal"
	z "github.com/AlexandrosKyriakakis/zerodecimal"
	u "github.com/quagmt/udecimal"
)

func FuzzExact(f *testing.F) {
	for mode := range uint8(7) {
		f.Add(uint64(0), uint64(125), uint8(130), uint64(0), uint64(8), uint8(0), uint8(1), mode)
		f.Add(uint64(67324128), uint64(1445952430545048392), uint8(19), uint64(53491), uint64(13597864269159712460), uint8(19), uint8(12), mode)
	}
	f.Add(uint64(0), uint64(1), uint8(19), uint64(0), uint64(0), uint8(0), uint8(19), uint8(1))
	f.Add(uint64(1), math.Float64bits(-123.45), uint8(0), uint64(0), uint64(math.Float32bits(12.375)), uint8(4), uint8(2), uint8(3))
	f.Fuzz(func(t *testing.T, ah, al uint64, ap uint8, bh, bl uint64, bp, places, mode uint8) {
		makeValue := func(h, l uint64, p uint8) (grecimal.Decimal, z.Decimal, u.Decimal) {
			neg := p&128 != 0
			p = (p & 127) % 20
			d, _ := grecimal.NewFromHiLo(neg, h, l, p)
			a, _ := z.NewFromHiLo(neg, h, l, p)
			b, _ := u.NewFromHiLo(neg, h, l, p)
			return d, a, b
		}
		a, za, ua := makeValue(ah, al, ap)
		b, zb, ub := makeValue(bh, bl, bp)
		left, zl, ul := makeValue(ah&0x7fffffff, al, ap&128|19)
		right, zr, ur := makeValue(bh&0x7fffffff, bl, bp&128|19)
		compare(t, "Mul", result(left.Mul(right)), result(zl.Mul(zr)), ul.Mul(ur))
		p := places % 22
		m, zm := grecimal.RoundingMode(mode%7), z.RoundingMode(mode%7)
		compare(t, "MulExact", result(a.MulExact(b)), result(za.MulExact(zb)))
		compare(t, "DivExact", result(a.DivExact(b)), result(za.DivExact(zb)))
		compare(t, "MulRound", result(a.MulRound(b, p, m)), result(za.MulRound(zb, p, zm)))
		compare(t, "DivRound", result(a.DivRound(b, p, m)), result(za.DivRound(zb, p, zm)))
		compare(t, "Rescale", result(a.Rescale(p)), result(za.Rescale(p)))
		compare(t, "Trim", result(a.Trim(), nil), result(za.Trim(), nil))
		compare(t, "RoundCeil", result(a.RoundCeil(p), nil), result(za.RoundCeil(p), nil))
		compare(t, "RoundFloor", result(a.RoundFloor(p), nil), result(za.RoundFloor(p), nil))
		c, zc, uc := grecimal.NewFromUint64(bl), z.NewFromUint64(bl), u.MustFromUint64(bl, 0)
		avg := result(z.Avg(za, zb, zc))
		compare(t, "Avg", result(grecimal.Avg(a, b, c)), avg, u.Avg(ua, ub, uc).Trunc(avg.value.Prec()))
		compare(t, "AvgExact", result(grecimal.AvgExact(a, b, c)), result(z.AvgExact(za, zb, zc)))
		compare(t, "AvgRound", result(grecimal.AvgRound(a, p, m, b, c)), result(z.AvgRound(za, p, zm, zb, zc)))
		check(t, "Min", grecimal.Min(a, b, c), z.Min(za, zb, zc), u.Min(ua, ub, uc))
		check(t, "Max", grecimal.Max(a, b, c), z.Max(za, zb, zc), u.Max(ua, ub, uc))
		if a.StringFixed(places) != za.StringFixed(places) || !bytes.Equal(a.AppendFixed(nil, places), za.AppendFixed(nil, places)) {
			t.Fatalf("fixed %s at %d: grecimal=%q zerodecimal=%q", za, places, a.StringFixed(places), za.StringFixed(places))
		}
		exp := int32(int8(bp))
		compare(t, "New", result(grecimal.New(int64(al), exp)), result(z.New(int64(al), exp)))
		compare(t, "NewFromHiLo", result(grecimal.NewFromHiLo(false, ah, al, p)), result(z.NewFromHiLo(false, ah, al, p)))
		v := math.Float64frombits(al)
		compare(t, "NewFromFloat", result(grecimal.NewFromFloat(v)), result(z.NewFromFloat(v)))
		w := math.Float32frombits(uint32(bl))
		compare(t, "NewFromFloat32", result(grecimal.NewFromFloat32(w)), result(z.NewFromFloat32(w)))
		if got, want := result(a.IntPart()), result(za.IntPart()); got.value != want.value || got.err != equivalent[want.err] {
			t.Fatalf("IntPart(%s): grecimal=%v zerodecimal=%v", za, got, want)
		}
		if got, want, ref := a.InexactFloat64(), za.InexactFloat64(), ua.InexactFloat64(); got != want || got != ref {
			t.Fatalf("InexactFloat64(%s): grecimal=%g zerodecimal=%g udecimal=%g", za, got, want, ref)
		}
	})
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"0", "-0.000000", "+172.25345135", "-123456789.1234567890123456789", "1.2e-7", "12.34e+20",
		"1.12345678901234567891", "340282366920938463463374607431768211456", "1.2.3", "", "null", `"123.45"`, `"1\u002e25"`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		data := []byte(s)
		got, want := result(grecimal.NewFromString(s)), result(z.NewFromString(s))
		compare(t, "NewFromString", got, want)
		compare(t, "ParseBytes", result(grecimal.ParseBytes(data)), result(z.ParseBytes(data)))
		compare(t, "NewFromStringTrunc", result(grecimal.NewFromStringTrunc(s)), result(z.NewFromStringTrunc(s)))
		compare(t, "ParseBytesTrunc", result(grecimal.ParseBytesTrunc(data)), result(z.ParseBytesTrunc(data)))
		if ref, err := u.Parse(s); err == nil && want.err == nil {
			check(t, "Parse", got.value, want.value, ref)
		}
		g, a := grecimal.NewFromInt(17), z.NewFromInt(17)
		decoded := func(op string, err, ze error) { compare(t, op, result(g, err), result(a, ze)) }
		decoded("UnmarshalText", g.UnmarshalText(data), a.UnmarshalText(data))
		decoded("UnmarshalJSON", g.UnmarshalJSON(data), a.UnmarshalJSON(data))
		decoded("UnmarshalBinary", g.UnmarshalBinary(data), a.UnmarshalBinary(data))
		decoded("Scan", g.Scan(s), a.Scan(s))
		sg, sa := grecimal.NewStrictSQLDecimal(g), z.NewStrictSQLDecimal(a)
		ng, na := grecimal.NewNullDecimal(g), z.NewNullDecimal(a)
		tg, ta := grecimal.NewStrictNullDecimal(g), z.NewStrictNullDecimal(a)
		n := len(data)
		src := [...]any{nil, data, s, int32(-n), uint64(n), float32(n), float64(n) / 10}[n%7]
		err, ze := sg.Scan(src), sa.Scan(src)
		compare(t, "StrictSQLDecimal.Scan", result(sg.Decimal, err), result(sa.Decimal, ze))
		err, ze = ng.Scan(src), na.Scan(src)
		compare(t, "NullDecimal.Scan", result(ng.Decimal, err), result(na.Decimal, ze))
		err, ze = tg.Scan(src), ta.Scan(src)
		compare(t, "StrictNullDecimal.Scan", result(tg.Decimal, err), result(ta.Decimal, ze))
		if ng.Valid != na.Valid || tg.Valid != ta.Valid || result(tg.Value()) != result(ta.Value()) {
			t.Fatalf("nullable scan mismatch for %T(%v)", src, src)
		}
		err, ze = ng.UnmarshalJSON(data), na.UnmarshalJSON(data)
		compare(t, "NullDecimal.UnmarshalJSON", result(ng.Decimal, err), result(na.Decimal, ze))
		if ng.Valid != na.Valid {
			t.Fatalf("nullable JSON validity mismatch for %q", s)
		}
		if want.err != nil {
			return
		}
		d, b := got.value, want.value
		encoded := func(op string, x, y reply[[]byte]) {
			if x.err != nil || y.err != nil || !bytes.Equal(x.value, y.value) {
				t.Fatalf("%s: grecimal=%q zerodecimal=%q", op, x.value, y.value)
			}
		}
		encoded("MarshalText", result(d.MarshalText()), result(b.MarshalText()))
		encoded("MarshalJSON", result(d.MarshalJSON()), result(b.MarshalJSON()))
		buf := result(b.MarshalBinary())
		encoded("MarshalBinary", result(d.MarshalBinary()), buf)
		encoded("AppendBinary", result(d.AppendBinary([]byte{1})), result(b.AppendBinary([]byte{1})))
		decoded("UnmarshalBinary", g.UnmarshalBinary(buf.value), a.UnmarshalBinary(buf.value))
		if result(d.Value()) != result(b.Value()) {
			t.Fatalf("Value: grecimal=%s zerodecimal=%s", d, b)
		}
	})
}
