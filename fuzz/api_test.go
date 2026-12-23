package fuzz

import (
	"bytes"
	"math"
	"math/big"
	"math/rand/v2"
	"strings"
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
	i := uint8(0)
	for a, b := range boundaries(10000) {
		i++
		// The second precision doubles as the exponent of New, so it covers all of int8.
		if b.prec += i % 7 * 20; b.prec > 127 {
			b.prec %= 20
		}
		if a.neg {
			a.prec |= 128
		}
		if b.neg {
			b.prec |= 128
		}
		f.Add(a.hi, a.lo, a.prec, b.hi, b.lo, b.prec, i%22, i%7)
	}
	f.Add(uint64(9), uint64(18446744073709551612), uint8(11), uint64(0), uint64(18446744073709551612), uint8(3), uint8(10), uint8(1))
	f.Add(uint64(0), uint64(99022565), uint8(0), uint64(1), uint64(16411057980213793524), uint8(0), uint8(10), uint8(1))
	f.Add(uint64(1), uint64(5), uint8(11), uint64(18446744073709551614), uint64(18446744073709551613), uint8(139), uint8(1), uint8(3))
	f.Add(uint64(39062500000000000), uint64(610351562500000), uint8(19), uint64(255), uint64(18446744073709551612), uint8(19), uint8(19), uint8(4))
	f.Add(uint64(36028797018963968), uint64(922703901628039170), uint8(147), uint64(18410715276690587647), uint64(17524040172081512448), uint8(147), uint8(0), uint8(3))
	f.Add(uint64(1), math.Float64bits(-123.45), uint8(0), uint64(0), uint64(math.Float32bits(12.375)), uint8(4), uint8(2), uint8(3))
	f.Add(uint64(0), uint64(0), uint8(0), uint64(0), uint64(math.Float32bits(0x1p-12)), uint8(0), uint8(0), uint8(0))
	// Smallest accepted float, a float past 2^53 whose shortest form is not its
	// exact value, and coefficients past 2^53 that a plain division misrounds.
	f.Add(uint64(0), math.Float64bits(1e-19), uint8(0), uint64(0), uint64(math.Float32bits(1e-18)), uint8(0), uint8(0), uint8(0))
	f.Add(uint64(0), math.Float64bits(1<<60), uint8(0), uint64(0), uint64(math.Float32bits(1<<60)), uint8(0), uint8(0), uint8(0))
	f.Add(uint64(0), uint64(16386572662133369), uint8(9), uint64(0), uint64(17771616702344601), uint8(4), uint8(60), uint8(0))
	f.Fuzz(func(t *testing.T, ah, al uint64, ap uint8, bh, bl uint64, bp, places, mode uint8) {
		exact(t, raw{ap > 127, ah, al, ap % 128 % 20}, raw{bp > 127, bh, bl, bp % 128 % 20}, int8(bp), places, mode)
		r := rand.New(rand.NewPCG(ah^bl, al^bh)) // see FuzzDecimal
		a, b := generate(r)
		n := r.Uint32()
		exact(t, a, b, int8(n), uint8(n>>8), uint8(n>>16))
	})
}

func exact(t *testing.T, x, y raw, exp int8, places, mode uint8) {
	defer logOperands(t, x, y)
	makeValue := func(v raw) (grecimal.Decimal, z.Decimal, u.Decimal) {
		d, _ := grecimal.NewFromHiLo(v.neg, v.hi, v.lo, v.prec)
		a, _ := z.NewFromHiLo(v.neg, v.hi, v.lo, v.prec)
		b, _ := u.NewFromHiLo(v.neg, v.hi, v.lo, v.prec)
		return d, a, b
	}
	a, za, ua := makeValue(x)
	b, zb, ub := makeValue(y)
	left, zl, ul := makeValue(raw{x.neg, x.hi & 0x7fffffff, x.lo, 19})
	right, zr, ur := makeValue(raw{y.neg, y.hi & 0x7fffffff, y.lo, 19})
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
	c, zc, uc := grecimal.NewFromUint64(y.lo), z.NewFromUint64(y.lo), u.MustFromUint64(y.lo, 0)
	avg := result(z.Avg(za, zb, zc))
	compare(t, "Avg", result(grecimal.Avg(a, b, c)), avg, u.Avg(ua, ub, uc).Trunc(avg.value.Prec()))
	compare(t, "AvgExact", result(grecimal.AvgExact(a, b)), result(z.AvgExact(za, zb)))
	compare(t, "AvgExact", result(grecimal.AvgExact(a, b, c)), result(z.AvgExact(za, zb, zc)))
	compare(t, "AvgRound", result(grecimal.AvgRound(a, p, m, b, c)), result(z.AvgRound(za, p, zm, zb, zc)))
	compare(t, "Min", result(grecimal.Min(a, b, c), nil), result(z.Min(za, zb, zc), nil), u.Min(ua, ub, uc))
	compare(t, "Max", result(grecimal.Max(a, b, c), nil), result(z.Max(za, zb, zc), nil), u.Max(ua, ub, uc))
	if a.StringFixed(places) != za.StringFixed(places) || !bytes.Equal(a.AppendFixed([]byte("7.5 "), places), za.AppendFixed([]byte("7.5 "), places)) {
		t.Fatalf("fixed %s at %d: grecimal=%q zerodecimal=%q", za, places, a.StringFixed(places), za.StringFixed(places))
	}
	compare(t, "New", result(grecimal.New(int64(x.lo), int32(exp))), result(z.New(int64(x.lo), int32(exp))))
	compare(t, "NewFromHiLo", result(grecimal.NewFromHiLo(false, x.hi, x.lo, p)), result(z.NewFromHiLo(false, x.hi, x.lo, p)))
	for _, v := range []float64{math.Float64frombits(x.lo), float64(int64(x.lo)) / float64(uint64(1)<<(y.lo&63))} {
		compare(t, "NewFromFloat", result(grecimal.NewFromFloat(v)), result(z.NewFromFloat(v)))
	}
	compare(t, "NewFromInt32", result(grecimal.NewFromInt32(int32(x.lo)), nil), result(z.NewFromInt32(int32(x.lo)), nil))
	w := math.Float32frombits(uint32(y.lo))
	if math.Abs(float64(w)) == 0x1p-12 { // zerodecimal v1.1.0 ends in 3 here; strconv, the reference of both, in 2
		want := grecimal.MustNew(24414062, -11)
		if w < 0 {
			want = want.Neg()
		}
		if got, err := grecimal.NewFromFloat32(w); got != want || err != nil {
			t.Fatalf("NewFromFloat32(%g) = %v, %v", w, got, err)
		}
	} else if math.Abs(float64(w)) == float64(float32(1e-19)) { // zerodecimal v1.1.0 rejects float32(1e-19); strconv prints 1e-19
		want := grecimal.MustNew(1, -19)
		if w < 0 {
			want = want.Neg()
		}
		if got, err := grecimal.NewFromFloat32(w); got != want || err != nil {
			t.Fatalf("NewFromFloat32(%g) = %v, %v", w, got, err)
		}
	} else {
		compare(t, "NewFromFloat32", result(grecimal.NewFromFloat32(w)), result(z.NewFromFloat32(w)))
	}
	if got, want := result(a.IntPart()), result(za.IntPart()); got.value != want.value || got.err != equivalent[want.err] {
		t.Fatalf("IntPart(%s): grecimal=%v zerodecimal=%v", za, got, want)
	}
	if got, want, ref := a.InexactFloat64(), za.InexactFloat64(), ua.InexactFloat64(); got != want || got != ref {
		t.Fatalf("InexactFloat64(%s): grecimal=%g zerodecimal=%g udecimal=%g", za, got, want, ref)
	}
}

// TestLimits runs the checks of FuzzExact on the numbers next to every power of two and ten, the greatest that a power
// of ten scales without overflow, and halfway between two neighbouring floats, at every precision.
func TestLimits(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	one := big.NewInt(1)
	var numbers []*big.Int
	for i := range uint(129) {
		numbers = append(numbers, new(big.Int).Lsh(one, i))
		if i < 39 {
			power := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(i)), nil)
			numbers = append(numbers, power, new(big.Int).Div(new(big.Int).Lsh(one, 64), power), new(big.Int).Div(new(big.Int).Lsh(one, 128), power))
		}
		if i < 75 {
			numbers = append(numbers, new(big.Int).Lsh(big.NewInt(r.Int64N(1<<52)<<1|1<<53|1), i))
		}
	}
	for _, m := range numbers {
		for d := int64(-1); d <= 1; d++ {
			n := new(big.Int).Add(m, big.NewInt(d))
			if n.BitLen() > 128 {
				continue
			}
			for p := range uint8(20) {
				x := raw{d == 0, new(big.Int).Rsh(n, 64).Uint64(), new(big.Int).And(n, new(big.Int).SetUint64(math.MaxUint64)).Uint64(), p}
				exact(t, x, raw{false, 0, r.Uint64() >> r.IntN(64), uint8(r.IntN(20))}, 0, uint8(r.IntN(22)), uint8(r.IntN(6)))
			}
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"0", "-0.000000", "+172.25345135", "-123456789.1234567890123456789", "1.2e-7", "12.34e+20",
		"1.12345678901234567891", "340282366920938463463374607431768211456", "1.2.3", "", "null", `"123.45"`, `"1\u002e25"`,
		// Every word parser, with the point in each word and one bad byte.
		"12.", "12345.6700", "12345,678", "12345\u00e978", "123456.7890123456", "1234567890123.456",
		"1234567890123,456", "123456789.12345678901234567", "1x345678901234567890123456", "43250.10000000", "1.500000000000000000",
		// Length, exponent and leading-zero limits.
		strings.Repeat("0", 199) + "1", strings.Repeat("0", 200) + "1", "0." + strings.Repeat("0", 190) + "1e191",
		"09", `"` + strings.Repeat(`\u0030`, 190) + `1"`, `"` + strings.Repeat("0", 199) + `\u0031"`,
		// Binary: precision 20, unknown flag, and a wide form with an empty high word.
		"\x00\x14\x00\x00\x00\x00\x00\x00\x00\x01", "\x02\x02\x00\x00\x00\x00\x00\x00\x00\x01",
		"\x02\x00" + strings.Repeat("\x00", 7) + "\x01" + strings.Repeat("\x00", 8),
	} {
		f.Add(s)
	}
	f.Fuzz(texts)
}

// TestTexts parses texts of every length with every byte that is close to a digit or a point in ASCII at every place.
func TestTexts(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for n := 1; n <= 42; n++ {
		for i := range n {
			for _, c := range []byte("/:.-+,e0z\x00\xb0") {
				for zeros := range 4 {
					b := make([]byte, n)
					for j := range b {
						b[j] = byte('0' + r.IntN(10))
						if zeros == 0 && j > n/2 {
							b[j] = '0'
						}
					}
					if r.IntN(2) == 0 {
						b[r.IntN(n)] = '.'
					}
					b[i] = c
					texts(t, string(b))
					texts(t, `"`+string(b)+`"`)
				}
			}
		}
	}
}

// TestShortTexts parses every text of up to four characters that can be part of a number.
func TestShortTexts(t *testing.T) {
	short := []string{""}
	for len(short[0]) < 4 {
		var longer []string
		for _, s := range short {
			for _, c := range "0123456789.-+e" {
				texts(t, s+string(c))
				longer = append(longer, s+string(c))
			}
		}
		short = longer
	}
}

func texts(t *testing.T, s string) {
	defer func() {
		if t.Failed() {
			t.Logf("text: %q", s)
		}
	}()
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
}
