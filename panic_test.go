package grecimal

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// functions holds every exported function. Methods are found by reflection.
var functions = map[string]any{
	"Avg": Avg, "AvgExact": AvgExact, "AvgRound": AvgRound, "Max": Max, "Min": Min, "MustAvg": MustAvg, "MustNew": MustNew,
	"MustSum": MustSum, "New": New, "NewFromFloat": NewFromFloat, "NewFromFloat32": NewFromFloat32, "NewFromHiLo": NewFromHiLo,
	"NewFromInt": NewFromInt, "NewFromInt32": NewFromInt32, "NewFromString": NewFromString, "NewFromStringTrunc": NewFromStringTrunc,
	"NewFromUint64": NewFromUint64, "NewNullDecimal": NewNullDecimal, "NewStrictNullDecimal": NewStrictNullDecimal,
	"NewStrictSQLDecimal": NewStrictSQLDecimal, "ParseBytes": ParseBytes, "ParseBytesTrunc": ParseBytesTrunc,
	"RequireFromFloat": RequireFromFloat, "RequireFromString": RequireFromString, "Sum": Sum,
}

var receivers = []reflect.Type{
	reflect.TypeFor[Decimal](), reflect.TypeFor[NullDecimal](), reflect.TypeFor[StrictNullDecimal](),
	reflect.TypeFor[StrictSQLDecimal](), reflect.TypeFor[Column](),
}

// exported lists the exported functions and methods that the source declares: "Sum", "Decimal.Add".
func exported(t *testing.T) (names []string) {
	files, _ := filepath.Glob("*.go")
	if len(files) == 0 {
		t.Log("no source files here, so the list of functions is not checked for gaps")
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			f, ok := d.(*ast.FuncDecl)
			if !ok || !f.Name.IsExported() {
				continue
			}
			name := f.Name.Name
			if f.Recv != nil {
				r := f.Recv.List[0].Type
				if star, ok := r.(*ast.StarExpr); ok {
					r = star.X
				}
				if !r.(*ast.Ident).IsExported() {
					continue
				}
				name = r.(*ast.Ident).Name + "." + name
			}
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// mayPanic holds for MustAdd, RequireFromString and the like, whose only purpose is to panic with the error
// that the function returned by twin reports.
func mayPanic(name string) bool {
	name = name[strings.IndexByte(name, '.')+1:]
	return strings.HasPrefix(name, "Must") || strings.HasPrefix(name, "Require")
}

func twin(name string) string {
	return strings.NewReplacer("Must", "", "Require", "New").Replace(name)
}

type pool map[reflect.Type][]reflect.Value

func put[T any](p pool, values ...T) {
	for i := range values {
		p[reflect.TypeFor[T]()] = append(p[reflect.TypeFor[T]()], reflect.ValueOf(&values[i]).Elem())
	}
}

// hostile returns arguments of every type in the API, most of them at or past a limit.
func hostile() pool {
	p, r := pool{}, rand.New(rand.NewPCG(3, 4))
	ds := []Decimal{{}, {lo: 1}, {lo: 1, flags: negative}, {lo: 1, flags: 19}, {lo: 1, flags: negative | 19}, {lo: 5, flags: 1}, {lo: 1e19}, {lo: 1e19, flags: 19}}
	for _, hi := range []uint64{0, 1, 9, 1<<63 - 1, 1 << 63, ^uint64(0)} {
		for _, lo := range []uint64{0, 1 << 63, ^uint64(0)} {
			for _, flags := range []uint32{0, 7, 18, 19, negative, negative | 19} {
				if hi|lo != 0 {
					ds = append(ds, Decimal{lo, hi, flags})
				}
			}
		}
	}
	for range 40 {
		ds = append(ds, Decimal{r.Uint64() >> r.IntN(64), r.Uint64() >> r.IntN(64), uint32(r.IntN(20)) | uint32(r.IntN(2))<<31})
	}
	put(p, ds...)
	put(p, nil, ds[:1], ds[1:3], ds[8:9], ds, slices.Repeat([]Decimal{{lo: ^uint64(0), hi: ^uint64(0)}}, 40), slices.Repeat([]Decimal{{lo: 1, flags: 19}}, 100))
	for _, d := range ds[:12] {
		put(p, NewNullDecimal(d), NullDecimal{Decimal: d})
		put(p, NewStrictNullDecimal(d), StrictNullDecimal{})
		put(p, NewStrictSQLDecimal(d))
	}
	put[uint8](p, 0, 1, 9, 18, 19, 20, 31, 32, 50, 127, 128, 255)
	put[RoundingMode](p, 0, 1, 2, 3, 4, 5, 6, 7, 128, 255)
	put(p, false, true)
	put[int32](p, 0, 1, -1, 19, -19, -20, 38, 39, math.MaxInt32, math.MinInt32)
	put[int64](p, 0, 1, -1, 10, math.MaxInt64, math.MinInt64)
	put[uint64](p, 0, 1, 1e19, 1<<63, math.MaxUint64)
	floats := []float64{0, math.Copysign(0, -1), 1, 0.1, -123.456, 1e15, 1e19, 1 << 53, 1 << 63, 3.4e38, 3.5e38, 1e-19, 9e-20, 5e-324, math.MaxFloat64, -math.MaxFloat64, math.Inf(1), math.Inf(-1), math.NaN(), 0x1p-1022}
	put(p, floats...)
	for _, f := range floats {
		put(p, float32(f))
	}
	texts := []string{"", "0", "-", "+", ".", "-.", "1.", ".1", "+1", "-0", "--1", "1.5", "0.5\x00", "1e5", "NaN", "null", `"`, `""`, `"1.5"`, `"1.5`, `1.5"`, `"null"`, "{}", "[1]", "\xff\xfe", "１２",
		"123456789012345678901234567890123456789", "340282366920938463463374607431768211455", "340282366920938463463374607431768211456", "0." + strings.Repeat("0", 18) + "1", "0." + strings.Repeat("0", 19) + "1", "1." + strings.Repeat("9", 20)}
	for _, n := range []int{8, 16, 17, 31, 32, 33, 199, 200, 201, 5000} {
		texts = append(texts, strings.Repeat("9", n), strings.Repeat("0", n), "-"+strings.Repeat("0", n-3)+".5", strings.Repeat(".", n), strings.Repeat("9", n-1)+"x")
	}
	const alphabet = "0123456789999....+-\"eE \x00\x80n"
	for range 200 {
		b := make([]byte, r.IntN(45))
		for i := range b {
			b[i] = alphabet[r.IntN(len(alphabet))]
		}
		texts = append(texts, string(b))
	}
	put(p, texts...)
	put(p, nil, []byte{}, make([]byte, 0, 4), make([]byte, 0, 400), make([]byte, 7, 8))
	for _, s := range texts {
		put(p, []byte(s))
	}
	for n := range 24 { // binary data
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.Uint32())
		}
		if n > 0 {
			b[0] &= 0x9f
		}
		put(p, b)
	}
	put[any](p, nil, int64(-5), int(3), uint64(7), math.NaN(), 1.5, float32(2.5), math.MaxFloat64, "1.5", "x", "", []byte("2.5"), []byte(nil), []byte("NaN"), true, time.Time{}, (*int)(nil), (*Decimal)(nil), Decimal{}, &Decimal{}, struct{}{}, []int{1}, map[string]int(nil), func() {})
	rows := make([]int64, 100)
	for i := range rows {
		rows[i] = r.Int64()>>r.IntN(64) ^ -int64(r.IntN(2))
	}
	rows[5], rows[6] = math.MinInt64, math.MaxInt64
	for _, s := range [][]int64{nil, {}, rows[:1], rows[:7:7], rows[:7], rows[:8], rows[:40], rows[40:80], rows[:41:41], rows[5:5], rows[1:41], make([]int64, 40), make([]int64, 0, 40)} {
		put(p, s)
		for _, prec := range []uint8{0, 4, 9, 10, 19, 20, 128, 255} {
			put(p, Column{s, prec})
		}
	}
	return p
}

// TestNeverPanics calls every exported function and method with arguments that no caller should pass. Only
// Must and Require functions may panic, and only with the error of the function they wrap.
func TestNeverPanics(t *testing.T) {
	type callable struct {
		f        reflect.Value
		receiver []reflect.Value
	}
	p, all := hostile(), map[string]callable{}
	for name, f := range functions {
		all[name] = callable{f: reflect.ValueOf(f)}
	}
	for _, typ := range receivers {
		pointer := reflect.PointerTo(typ)
		for i := range pointer.NumMethod() {
			m := pointer.Method(i)
			if byValue, ok := typ.MethodByName(m.Name); ok {
				all[typ.Name()+"."+m.Name] = callable{byValue.Func, p[typ]}
				continue
			}
			all[typ.Name()+"."+m.Name] = callable{m.Func, []reflect.Value{reflect.Zero(pointer), reflect.New(typ)}}
		}
	}
	calls, r := 0, rand.New(rand.NewPCG(5, 6))
	call := func(name string, c callable, args []reflect.Value) (result []reflect.Value, recovered any) {
		defer func() { recovered = recover() }()
		calls++
		if c.f.Type().IsVariadic() {
			return c.f.CallSlice(args), nil
		}
		return c.f.Call(args), nil
	}
	for name, c := range all {
		choices, combinations := [][]reflect.Value{}, 1
		for i := range c.f.Type().NumIn() {
			values := p[c.f.Type().In(i)]
			if i == 0 && c.receiver != nil {
				values = c.receiver
			}
			if len(values) == 0 {
				t.Fatalf("%s: no arguments of type %v", name, c.f.Type().In(i))
			}
			choices, combinations = append(choices, values), min(combinations*len(values), 1<<30)
		}
		for n := range min(combinations, 20_000) {
			args, k := make([]reflect.Value, len(choices)), n
			for i, values := range choices { // every combination, or a random sample
				if combinations > 20_000 {
					k = r.IntN(len(values))
				}
				args[i], k = values[k%len(values)], k/len(values)
			}
			_, got := call(name, c, args)
			if !mayPanic(name) {
				if got != nil {
					t.Fatalf("%s(%v) panics: %v", name, args, got)
				}
				continue
			}
			result, _ := call(twin(name), all[twin(name)], args)
			if want := result[len(result)-1].Interface(); got != want {
				t.Fatalf("%s(%v) panics with %v, want %v", name, args, got, want)
			}
		}
	}
	t.Logf("%d calls of %d functions and methods", calls, len(all))
	for _, name := range exported(t) {
		if _, ok := all[name]; !ok {
			t.Errorf("%s is not tested", name)
		}
	}
}
