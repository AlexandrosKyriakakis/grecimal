package fuzz

import (
	"database/sql"
	"database/sql/driver"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AlexandrosKyriakakis/grecimal"
	z "github.com/AlexandrosKyriakakis/zerodecimal"
)

// TestInterfaces decodes every kind of SQL value and difficult texts into the four types, with and without
// an old value, and into nil pointers of them, and compares the errors, the stored values and all encodings with zerodecimal.
func TestInterfaces(t *testing.T) {
	const none, one = "\x00\x00\x00\x00\x00\x00\x00\x00", "\x00\x00\x00\x00\x00\x00\x00\x01"
	inputs := []any{
		nil, true, time.Time{}, struct{}{}, "", "null", "1.5", "-0.50", "1e3", "1E3", "1e+", "1e-x", "1e:", "0e5", "x", []byte("12.30"), []byte(nil),
		int(-1), int8(-8), int16(-16), int32(-32), int64(math.MinInt64), uint(1), uint8(8), uint16(16), uint32(32), uint64(math.MaxUint64),
		float32(0.1), 0.1, math.NaN(), math.Inf(-1), 1e-20, 1e39,
		`""`, `"1.5"`, `"-12.340"`, ` "1"`, `"1" `, `"`, `"1`, `1"`, `nul`, `NULL`, `"null"`, `[1]`, "\"1\n\"", "\"1\x1f\"", "\"\xff\"",
		`"\u0031\u002e5"`, `"\u0031"`, `"\u002d\u0031"`, `"1\/2"`, `"\n1"`, `"\q"`, `"\`, `"\"`, `"\u"`, `"\u12"`, `"\u12g4"`, `"\ud83d\ude00"`, `"\ud83d"`, `"\ud83d\n"`, `"\ud83d\u0031"`, `"\ude00"`, "\"\\u0031\n\"",
		"0", "-0", "0.5", "-0.5", "00", "01", "-01", "+1", ".5", "5.", "09", "0:", "-", strings.Repeat("0", 199) + "1", strings.Repeat("0", 200) + "1", strings.Repeat("0", 201), `"` + strings.Repeat("1", 198) + `"`, `"` + strings.Repeat("1", 201) + `"`, `"` + strings.Repeat(`\u0030`, 201) + `"`, `"\u0031` + strings.Repeat("0", 200) + `"`, `"\u0030` + strings.Repeat("0", 199) + `"`,
		"\x00\x02" + one, "\x01\x01" + one, "\x01\x00" + none, "\x02\x01" + one, "\x04\x01" + one, "\x00\x13" + one, "\x00\x14" + one, "\x00\x02\x00", "\x07",
		"\x02\x02" + one + one, "\x03\x01" + one + none, "\x02\x01" + none + one, "\x01\x01" + one + one, "\x04\x01" + one + one, "\x02\x14" + one + one, "\x02\x13" + one + one + "\x00",
	}
	// Escapes, bad bytes and one more character just below and at the limits of 200 decoded and 1200 raw characters.
	for _, tail := range []string{``, `0`, `0"`, `\u0030`, `\n`, `\t`, `\"`, `"`, `\x`, `\u003`, `\u003g`, `\ud83d`, `\ud83d\u0030`, `\ud83d\ude00`, `\ud83dxxxxxx`, "\x01", "\xff", "\ufffd", "\u00e9", " "} {
		for _, n := range []int{0, 1, 195, 196, 197, 198, 199, 200, 1199 - len(tail), 1200 - len(tail)} {
			inputs = append(inputs, `"`+strings.Repeat("0", n)+tail+`"`, `"\u0030`+strings.Repeat("0", max(n-6, 0))+tail+`"`, `"\u0030`+strings.Repeat("0", max(n-1, 0))+tail+`"`, `"`+tail+strings.Repeat("0", n)+`"`, `"`+strings.Repeat(`\u0030`, n)+tail+`"`)
		}
	}
	types := []func(null bool) (any, any){
		func(null bool) (any, any) { return pointer[grecimal.Decimal](null), pointer[z.Decimal](null) },
		func(null bool) (any, any) { return pointer[grecimal.NullDecimal](null), pointer[z.NullDecimal](null) },
		func(null bool) (any, any) {
			return pointer[grecimal.StrictSQLDecimal](null), pointer[z.StrictSQLDecimal](null)
		},
		func(null bool) (any, any) {
			return pointer[grecimal.StrictNullDecimal](null), pointer[z.StrictNullDecimal](null)
		},
	}
	decoders := map[string]func(target, input any) error{
		"Scan":          func(x, in any) error { return x.(sql.Scanner).Scan(in) },
		"UnmarshalJSON": func(x, in any) error { return x.(json.Unmarshaler).UnmarshalJSON(text(in)) },
		"UnmarshalText": func(x, in any) error { return x.(encoding.TextUnmarshaler).UnmarshalText(text(in)) },
		"UnmarshalBinary": func(x, in any) error {
			if b, ok := x.(encoding.BinaryUnmarshaler); ok { // the nullable types have no binary form
				return b.UnmarshalBinary(text(in))
			}
			return nil
		},
	}
	for _, create := range types {
		for name, decode := range decoders {
			for _, in := range inputs {
				for _, start := range []string{"", "nil", "7.5"} {
					got, want := create(start == "nil")
					if start == "7.5" {
						if err := errors.Join(decoders["Scan"](got, start), decoders["Scan"](want, start)); err != nil {
							t.Fatal(err)
						}
					}
					err, werr := decode(got, in), decode(want, in)
					if e, ok := equivalent[werr]; !ok && fmt.Sprint(err) != fmt.Sprint(werr) || ok && err != e {
						t.Fatalf("%T.%s(%q) into %q: grecimal=%v zerodecimal=%v", got, name, in, start, err, werr)
					}
					if a, b := state(got), state(want); a != b {
						t.Fatalf("%T.%s(%q) into %q:\n   grecimal=%s\nzerodecimal=%s", got, name, in, start, a, b)
					}
				}
			}
		}
	}
	for want, got := range equivalent {
		for target, same := range equivalent {
			if errors.Is(got, same) != errors.Is(want, target) || fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("errors.Is(%v, %v) = %v", got, same, errors.Is(got, same))
			}
		}
	}
	if got, want := grecimal.RequireFromFloat(-12.34).String(), z.RequireFromFloat(-12.34).String(); got != want {
		t.Fatalf("RequireFromFloat: grecimal=%s zerodecimal=%s", got, want)
	}
}

func pointer[T any](null bool) *T {
	if null {
		return nil
	}
	return new(T)
}

func text(v any) []byte {
	if b, ok := v.([]byte); ok {
		return b
	}
	return []byte(fmt.Sprint(v))
}

// state returns the coefficient, the precision, the validity and all encodings of the value x points to.
func state(x any) string {
	v := reflect.ValueOf(x)
	if v.IsNil() {
		return "nil"
	}
	var s strings.Builder
	d := v.Elem()
	if f := d.FieldByName("Decimal"); f.IsValid() {
		d = f
	}
	for _, r := range d.MethodByName("ToHiLo").Call(nil) {
		fmt.Fprint(&s, r, " ")
	}
	if f := v.Elem().FieldByName("Valid"); f.IsValid() {
		fmt.Fprint(&s, f, " ")
	}
	value, err := x.(driver.Valuer).Value()
	fmt.Fprintf(&s, "%T %v %v", value, value, err)
	encoders := []func() ([]byte, error){x.(json.Marshaler).MarshalJSON, x.(encoding.TextMarshaler).MarshalText}
	if b, ok := x.(encoding.BinaryMarshaler); ok {
		encoders = append(encoders, b.MarshalBinary)
	}
	for _, encode := range encoders {
		b, err := encode()
		fmt.Fprintf(&s, " %q %v", b, err)
	}
	return s.String()
}
