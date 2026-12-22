//go:build !race

package grecimal

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"testing"
)

// Results go to package variables, so the compiler cannot keep them on the stack or drop the call.
var (
	outD, outR Decimal
	outN       NullDecimal
	outT       StrictNullDecimal
	outQ       StrictSQLDecimal
	outC       Column
	outE       error
	outS       string
	outB       []byte
	outV       any
	outF       float64
	outI       int64
	outU       uint64
	outOK      bool
)

type operands struct {
	d, e        Decimal
	rest        []Decimal
	text        string
	raw, quoted []byte
	binary      []byte
	src         any
	f           float64
	places      uint8
	x, y        Column
	rows        []int64
	buf         []byte
	null        NullDecimal
}

// allocations are the only heap allocations of the package: each of these functions returns new text or bytes.
var allocations = map[string]float64{
	"Decimal.String": 1, "Decimal.StringFixed": 1, "Decimal.MarshalText": 1, "Decimal.MarshalJSON": 1, "Decimal.MarshalBinary": 1,
	"Decimal.Value": 1, "NullDecimal.Value": 1, "StrictNullDecimal.Value": 1, "StrictSQLDecimal.Value": 1,
	"NullDecimal.MarshalText": 1, "NullDecimal.MarshalJSON": 1, "StrictNullDecimal.MarshalText": 1, "StrictNullDecimal.MarshalJSON": 1,
}

var calls = map[string]func(a *operands){
	"New":                  func(a *operands) { outD, outE = New(int64(a.d.lo), int32(a.places)-19) },
	"NewFromInt":           func(a *operands) { outD = NewFromInt(int64(a.d.lo)) },
	"NewFromInt32":         func(a *operands) { outD = NewFromInt32(int32(a.d.lo)) },
	"NewFromUint64":        func(a *operands) { outD = NewFromUint64(a.d.lo) },
	"NewFromHiLo":          func(a *operands) { outD, outE = NewFromHiLo(true, a.d.hi, a.d.lo, a.places) },
	"NewFromFloat":         func(a *operands) { outD, outE = NewFromFloat(a.f) },
	"NewFromFloat32":       func(a *operands) { outD, outE = NewFromFloat32(float32(a.f)) },
	"NewFromString":        func(a *operands) { outD, outE = NewFromString(a.text) },
	"NewFromStringTrunc":   func(a *operands) { outD, outE = NewFromStringTrunc(a.text) },
	"ParseBytes":           func(a *operands) { outD, outE = ParseBytes(a.raw) },
	"ParseBytesTrunc":      func(a *operands) { outD, outE = ParseBytesTrunc(a.raw) },
	"NewNullDecimal":       func(a *operands) { outN = NewNullDecimal(a.d) },
	"NewStrictNullDecimal": func(a *operands) { outT = NewStrictNullDecimal(a.d) },
	"NewStrictSQLDecimal":  func(a *operands) { outQ = NewStrictSQLDecimal(a.d) },
	"Sum":                  func(a *operands) { outD, outE = Sum(a.d, a.rest...) },
	"Avg":                  func(a *operands) { outD, outE = Avg(a.d, a.rest...) },
	"AvgExact":             func(a *operands) { outD, outE = AvgExact(a.d, a.rest...) },
	"AvgRound":             func(a *operands) { outD, outE = AvgRound(a.d, a.places, ToNearestEven, a.rest...) },
	"Max":                  func(a *operands) { outD = Max(a.d, a.rest...) },
	"Min":                  func(a *operands) { outD = Min(a.d, a.rest...) },

	"Decimal.Abs":                func(a *operands) { outD = a.d.Abs() },
	"Decimal.Neg":                func(a *operands) { outD = a.d.Neg() },
	"Decimal.Add":                func(a *operands) { outD, outE = a.d.Add(a.e) },
	"Decimal.Sub":                func(a *operands) { outD, outE = a.d.Sub(a.e) },
	"Decimal.Mul":                func(a *operands) { outD, outE = a.d.Mul(a.e) },
	"Decimal.MulExact":           func(a *operands) { outD, outE = a.d.MulExact(a.e) },
	"Decimal.MulRound":           func(a *operands) { outD, outE = a.d.MulRound(a.e, a.places, AwayFromZero) },
	"Decimal.Div":                func(a *operands) { outD, outE = a.d.Div(a.e) },
	"Decimal.DivExact":           func(a *operands) { outD, outE = a.d.DivExact(a.e) },
	"Decimal.DivRound":           func(a *operands) { outD, outE = a.d.DivRound(a.e, a.places, TowardNegative) },
	"Decimal.Mod":                func(a *operands) { outD, outE = a.d.Mod(a.e) },
	"Decimal.QuoRem":             func(a *operands) { outD, outR, outE = a.d.QuoRem(a.e) },
	"Decimal.Cmp":                func(a *operands) { outI = int64(a.d.Cmp(a.e)) },
	"Decimal.Equal":              func(a *operands) { outOK = a.d.Equal(a.e) },
	"Decimal.GreaterThan":        func(a *operands) { outOK = a.d.GreaterThan(a.e) },
	"Decimal.GreaterThanOrEqual": func(a *operands) { outOK = a.d.GreaterThanOrEqual(a.e) },
	"Decimal.LessThan":           func(a *operands) { outOK = a.d.LessThan(a.e) },
	"Decimal.LessThanOrEqual":    func(a *operands) { outOK = a.d.LessThanOrEqual(a.e) },
	"Decimal.IsNegative":         func(a *operands) { outOK = a.d.IsNegative() },
	"Decimal.IsPositive":         func(a *operands) { outOK = a.d.IsPositive() },
	"Decimal.IsZero":             func(a *operands) { outOK = a.d.IsZero() },
	"Decimal.Sign":               func(a *operands) { outI = int64(a.d.Sign()) },
	"Decimal.Prec":               func(a *operands) { outU = uint64(a.d.Prec()) },
	"Decimal.ToHiLo":             func(a *operands) { outOK, _, outU, _ = a.d.ToHiLo() },
	"Decimal.IntPart":            func(a *operands) { outI, outE = a.d.IntPart() },
	"Decimal.InexactFloat64":     func(a *operands) { outF = a.d.InexactFloat64() },
	"Decimal.Round":              func(a *operands) { outD = a.d.Round(a.places) },
	"Decimal.RoundBank":          func(a *operands) { outD = a.d.RoundBank(a.places) },
	"Decimal.RoundUp":            func(a *operands) { outD = a.d.RoundUp(a.places) },
	"Decimal.RoundDown":          func(a *operands) { outD = a.d.RoundDown(a.places) },
	"Decimal.RoundCeil":          func(a *operands) { outD = a.d.RoundCeil(a.places) },
	"Decimal.RoundFloor":         func(a *operands) { outD = a.d.RoundFloor(a.places) },
	"Decimal.Truncate":           func(a *operands) { outD = a.d.Truncate(a.places) },
	"Decimal.Ceil":               func(a *operands) { outD = a.d.Ceil() },
	"Decimal.Floor":              func(a *operands) { outD = a.d.Floor() },
	"Decimal.Trim":               func(a *operands) { outD = a.d.Trim() },
	"Decimal.Rescale":            func(a *operands) { outD, outE = a.d.Rescale(a.places) },

	"Decimal.Append":          func(a *operands) { outB = a.d.Append(a.buf) },
	"Decimal.AppendText":      func(a *operands) { outB, outE = a.d.AppendText(a.buf) },
	"Decimal.AppendFixed":     func(a *operands) { outB = a.d.AppendFixed(a.buf, a.places) },
	"Decimal.AppendBinary":    func(a *operands) { outB, outE = a.d.AppendBinary(a.buf) },
	"Decimal.String":          func(a *operands) { outS = a.d.String() },
	"Decimal.StringFixed":     func(a *operands) { outS = a.d.StringFixed(a.places) },
	"Decimal.MarshalText":     func(a *operands) { outB, outE = a.d.MarshalText() },
	"Decimal.MarshalJSON":     func(a *operands) { outB, outE = a.d.MarshalJSON() },
	"Decimal.MarshalBinary":   func(a *operands) { outB, outE = a.d.MarshalBinary() },
	"Decimal.UnmarshalText":   func(a *operands) { outE = outD.UnmarshalText(a.raw) },
	"Decimal.UnmarshalJSON":   func(a *operands) { outE = outD.UnmarshalJSON(a.quoted) },
	"Decimal.UnmarshalBinary": func(a *operands) { outE = outD.UnmarshalBinary(a.binary) },
	"Decimal.Scan":            func(a *operands) { outE = outD.Scan(a.src) },
	"Decimal.Value":           func(a *operands) { outV, outE = a.d.Value() },

	"NullDecimal.Scan":                func(a *operands) { outE = outN.Scan(a.src) },
	"NullDecimal.UnmarshalText":       func(a *operands) { outE = outN.UnmarshalText(a.raw) },
	"NullDecimal.UnmarshalJSON":       func(a *operands) { outE = outN.UnmarshalJSON(a.quoted) },
	"NullDecimal.Value":               func(a *operands) { outV, outE = a.null.Value() },
	"NullDecimal.MarshalText":         func(a *operands) { outB, outE = a.null.MarshalText() },
	"NullDecimal.MarshalJSON":         func(a *operands) { outB, outE = a.null.MarshalJSON() },
	"StrictNullDecimal.Scan":          func(a *operands) { outE = outT.Scan(a.src) },
	"StrictNullDecimal.UnmarshalText": func(a *operands) { outE = outT.UnmarshalText(a.raw) },
	"StrictNullDecimal.UnmarshalJSON": func(a *operands) { outE = outT.UnmarshalJSON(a.quoted) },
	"StrictNullDecimal.Value":         func(a *operands) { outV, outE = NewStrictNullDecimal(a.d).Value() },
	"StrictNullDecimal.MarshalText":   func(a *operands) { outB, outE = NewStrictNullDecimal(a.d).MarshalText() },
	"StrictNullDecimal.MarshalJSON":   func(a *operands) { outB, outE = NewStrictNullDecimal(a.d).MarshalJSON() },
	"StrictSQLDecimal.Scan":           func(a *operands) { outE = outQ.Scan(a.src) },
	"StrictSQLDecimal.UnmarshalText":  func(a *operands) { outE = outQ.UnmarshalText(a.raw) },
	"StrictSQLDecimal.UnmarshalJSON":  func(a *operands) { outE = outQ.UnmarshalJSON(a.quoted) },
	"StrictSQLDecimal.UnmarshalBinary": func(a *operands) {
		outE = outQ.UnmarshalBinary(a.binary)
	},
	"StrictSQLDecimal.Value": func(a *operands) { outV, outE = NewStrictSQLDecimal(a.d).Value() },

	"MustNew":             func(a *operands) { outD = MustNew(int64(a.d.lo), int32(a.places)-19) },
	"MustSum":             func(a *operands) { outD = MustSum(a.d, a.rest...) },
	"MustAvg":             func(a *operands) { outD = MustAvg(a.d, a.rest...) },
	"RequireFromString":   func(a *operands) { outD = RequireFromString(a.text) },
	"RequireFromFloat":    func(a *operands) { outD = RequireFromFloat(a.f) },
	"Decimal.MustAdd":     func(a *operands) { outD = a.d.MustAdd(a.e) },
	"Decimal.MustSub":     func(a *operands) { outD = a.d.MustSub(a.e) },
	"Decimal.MustMul":     func(a *operands) { outD = a.d.MustMul(a.e) },
	"Decimal.MustDiv":     func(a *operands) { outD = a.d.MustDiv(a.e) },
	"Decimal.MustMod":     func(a *operands) { outD = a.d.MustMod(a.e) },
	"Decimal.MustQuoRem":  func(a *operands) { outD, outR = a.d.MustQuoRem(a.e) },
	"Decimal.MustRescale": func(a *operands) { outD = a.d.MustRescale(a.places) },

	"Column.Sum": func(a *operands) { outD, outE = a.x.Sum() },
	"Column.Dot": func(a *operands) { outD, outE = a.x.Dot(a.y) },
	"Column.Add": func(a *operands) { outC, outE = a.x.Add(a.rows, a.y) },
	"Column.Sub": func(a *operands) { outC, outE = a.x.Sub(a.rows, a.y) },
	"Column.Mul": func(a *operands) { outC, outE = a.x.Mul(a.rows, a.y) },
}

func column(rows int, value int64, prec uint8) Column {
	return Column{slices.Repeat([]int64{value}, rows), prec}
}

// TestAllocations counts the allocations of every exported function and method, with results and with errors.
func TestAllocations(t *testing.T) {
	d := RequireFromString
	wide := Decimal{lo: ^uint64(0), hi: ^uint64(0)}
	good := []operands{
		{d: d("12.5"), e: d("-3"), rest: []Decimal{d("1"), d("2.25")}, text: "12.5", src: "12.5", f: 12.5, places: 2, x: column(40, 5, 2), y: column(40, 7, 2)},
		{d: d("-43250.12345678"), e: d("0.00012345"), rest: slices.Repeat([]Decimal{d("43250.10"), d("1.5")}, 50), text: "43250.10000000", src: []byte("43250.1"), f: 43250.12, places: 8, x: column(5000, 4325012345678, 8), y: column(5000, 12345, 4)},
		{d: d("-123456789.123456789012345"), e: d("98765432109876543210.5"), rest: slices.Repeat([]Decimal{d("12345678901234567890.123")}, 9), text: "-123456789.123456789012345", src: int64(-5), f: 1.0 / 3, places: 19, x: column(chunk+9, 1<<62, 19), y: column(chunk+9, 1<<40, 19)},
		{d: wide, e: d("0.0000000000000000001"), rest: []Decimal{{lo: 1}, wide, d("-1.5")}, text: "340282366920938463463374607431768211455", src: 1e18, f: 1e19, places: 0, x: column(1, 1, 0), y: column(1, 1, 19)},
	}
	bad := []operands{ // most calls return an error
		{d: wide, rest: []Decimal{wide}, text: "1e5", quoted: []byte("null"), binary: []byte{1}, f: math.NaN(), places: 20, x: column(9, 1<<62, 0), y: column(9, 1<<62, 0)},
		{d: d("0"), text: "", quoted: []byte(`"1`), src: true, f: math.Inf(-1), places: 255, x: column(9, 1, 20), y: column(9, 1, 0)},
		{d: d("1"), e: d("3"), text: strings.Repeat("9", 40), quoted: []byte("1.5"), binary: make([]byte, 30), src: struct{}{}, f: 1e300, places: 1, x: column(40, 1<<62, 0), y: column(39, 1, 0)},
		{d: d("7"), e: wide, text: "0." + strings.Repeat("1", 25), src: "x", f: 5e-324, places: 3, x: column(100, -1<<63, 3), y: column(100, 10, 3)},
	}
	for i, set := range [][]operands{good, bad} {
		for _, a := range set {
			a.raw, a.rows, a.buf, a.null = []byte(a.text), make([]int64, len(a.x.Coeffs)), make([]byte, 0, 320), NewNullDecimal(a.d)
			if a.quoted == nil {
				a.quoted = []byte(`"` + a.text + `"`)
			}
			if a.binary == nil {
				a.binary, _ = a.d.MarshalBinary()
			}
			for name, call := range calls {
				got := testing.AllocsPerRun(5, func() {
					if mayPanic(name) {
						defer func() { recover() }()
					}
					call(&a)
				})
				if want := allocations[name]; got > want || i == 0 && got < want {
					t.Errorf("%s: %v allocations for %v and %q, want %v", name, got, a.d, a.text, want)
				}
			}
		}
	}
	for _, s := range []string{"0", "7"} { // one digit needs no new memory
		a := operands{d: d(s)}
		if got := testing.AllocsPerRun(5, func() { outS = a.d.String() }); got != 0 {
			t.Errorf("String(%s): %v allocations, want 0", s, got)
		}
	}
	for _, a := range []operands{{d: d("7")}, {d: Decimal{lo: 20, flags: 1}}, {d: Decimal{flags: 2}}} { // 7, 2.0 and 0.00
		if got := testing.AllocsPerRun(5, func() { outB, outE = a.d.MarshalText() }); got != 1 {
			t.Errorf("MarshalText(%+v): %v allocations, want 1", a.d, got)
		}
	}
	for _, name := range exported(t) {
		if calls[name] == nil {
			t.Errorf("%s is not tested", name)
		}
	}
	t.Logf("%d functions and methods, %d of them return new memory", len(calls), len(allocations))
}

// TestStackMemory checks that memory of the caller can stay on its stack.
func TestStackMemory(t *testing.T) {
	d := RequireFromString("-12.5")
	for name, call := range map[string]func() error{
		"Columns": func() error {
			x, y, dst := [8]int64{1, 2, 3}, [8]int64{4, 5, 6}, [8]int64{}
			a, b := Column{x[:], 2}, Column{y[:], 3}
			_, err1 := a.Add(dst[:], b)
			_, err2 := a.Sub(dst[:], b)
			_, err3 := a.Mul(dst[:], b)
			_, err4 := a.Sum()
			_, err5 := a.Dot(b)
			return cmp.Or(err1, err2, err3, err4, err5)
		},
		"Lists": func() error {
			list := [19]Decimal{d, d.Neg()}
			_, err1 := Sum(d, list[:]...)
			_, err2 := Avg(d, list[:]...)
			_, err3 := AvgExact(d, list[:]...)
			_, err4 := AvgRound(d, 2, ToNearestEven, list[:]...)
			outD, outR = Min(d, list[:]...), Max(d, list[:]...)
			return cmp.Or(err1, err2, err3, err4)
		},
		"Text": func() error {
			var b, c [64]byte
			var e, f, g Decimal
			text := d.AppendFixed(b[:0], 4)
			_, err1 := NewFromString(string(text))
			_, err2 := NewFromStringTrunc(string(text))
			_, err3 := ParseBytes(text)
			_, err4 := ParseBytesTrunc(text)
			err5, err6 := e.UnmarshalText(text), f.UnmarshalJSON(d.Append(c[:0]))
			_, err7 := d.AppendText(b[:0])
			binary, err8 := d.AppendBinary(c[:0])
			err9 := g.UnmarshalBinary(binary)
			outD, outR, outOK = e, f, g.Equal(e)
			return cmp.Or(err1, err2, err3, err4, err5, err6, err7, err8, err9)
		},
	} {
		if got := testing.AllocsPerRun(5, func() { outE = call() }); got != 0 || outE != nil {
			t.Errorf("%s: %v allocations, error %v", name, got, outE)
		}
	}
}
