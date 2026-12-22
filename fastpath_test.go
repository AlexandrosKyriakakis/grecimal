package grecimal

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// A fast path that gives up changes no result, only the speed, so no other test can see it.
func TestFastPaths(t *testing.T) {
	const digits = "12345678912345678912345678912345"
	for n := 4; n <= len(digits); n++ {
		for point := max(n-1-maxPrec, 0); point < n-1; point++ { // 0 for none
			s := []byte(digits[:n])
			if point > 0 {
				s[point] = '.'
			}
			var v Decimal
			switch text := string(s); {
			case n <= 8:
				v = parseShort(text)
			case n <= 16:
				v = parseJoin(parseDots(text))
			default:
				v = parseOther(wideWords(text))
			}
			if uint8(v.flags) > MaxPrec {
				t.Errorf("the fast parser rejects %s", s)
			}
		}
	}
	for _, base := range []uint64{0, 1 << 40} {
		x := make([]Decimal, 512)
		for i := range x {
			x[i] = Decimal{lo: base + uint64(i), flags: 4}
		}
		if got, want := sum(x), (Decimal{lo: 512*base + 511*256, flags: 4}); got != want {
			t.Errorf("the summation kernel returns %+v, want %+v", got, want)
		}
	}
}

// Where NewFromString is assembly, it must read every text as the Go code does.
func TestParseText(t *testing.T) {
	check := func(s string) {
		b := []byte(s)
		d, err := ParseBytes(b) // calls NewFromString
		if want, wantErr := decode(s, parseNarrow, parseDecimal); d != want || err != wantErr {
			t.Fatalf("%q: %+v %v, want %+v %v", s, d, err, want, wantErr)
		}
		var text, scan Decimal
		if e1, e2 := text.UnmarshalText(b), scan.Scan(b); text != d || e1 != err || scan != d || e2 != err {
			t.Fatalf("%q: UnmarshalText %+v %v, Scan %+v %v, want %+v %v", s, text, e1, scan, e2, d, err)
		}
		d, err = ParseBytesTrunc(b) // calls NewFromStringTrunc
		if want, wantErr := parseDecimal(s, true); d != want || err != wantErr {
			t.Fatalf("%q truncated: %+v %v, want %+v %v", s, d, err, want, wantErr)
		}
	}
	if d, err := NewFromStringTrunc("-1.23456789012345678999"); d != RequireFromString("-1.2345678901234567899") || err != nil {
		t.Errorf("20 decimals truncated: %v %v", d, err)
	}
	for n := range 70 {
		check(strings.Repeat("x", n) + "5")
	}
	const other = ".....-+e/:\x00\x80\xff"
	r := rand.New(rand.NewPCG(3, 5))
	for range 2_000_000 {
		b := []byte("-000000000000000000000000000000000000")[r.IntN(2):][:r.IntN(36)]
		for i := range r.IntN(2*len(b) + 1) { // the rest stays 0
			if i < len(b) && b[i] == '0' {
				b[i] += byte(r.IntN(10))
			}
		}
		for range min(len(b), r.IntN(4)) {
			b[r.IntN(len(b))] = other[r.IntN(len(other))]
		}
		check(string(b))
	}
}

// Where writeText is assembly, it must write what the Go code does, and nothing outside the text.
func TestShortText(t *testing.T) {
	const blank = "####################"
	r := rand.New(rand.NewPCG(3, 5))
	for range 1_000_000 {
		d := Decimal{lo: r.Uint64N(100_000_000_000_000) >> r.IntN(47), flags: uint32(r.IntN(9))}
		if r.IntN(2) == 0 {
			d.lo = d.lo / 1000 * 1000
		}
		if d.lo > 0 && r.IntN(2) == 0 {
			d.flags |= negative
		}
		write, last := Decimal.Append, uint64(0)
		if r.IntN(2) == 0 {
			write, last = func(d Decimal, b []byte) []byte { return d.AppendFixed(b, d.Prec()) }, fixedWidth
		}
		var buf [16]byte
		n := writeNarrow(&buf[0], d.lo, d.flags, last|tight)
		text, room, b := "###"+string(buf[:n]), r.IntN(17), []byte(blank)
		got, want := write(d, b[:3:3+room]), blank
		if room >= n {
			want = text + blank[len(text):]
		}
		if string(got) != text || string(b) != want || last == 0 && d.lo > 9 && "###"+d.String() != text {
			t.Fatalf("%+v: %s in %s, want %s in %s", d, got, b, text, want)
		}
	}
}

// StringFixed and AppendFixed round to the places that they show, or fill them up with zeros.
func TestFixed(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	for range 200_000 {
		d, places := decimal(r.Uint64()>>r.IntN(64), r.Uint64()>>r.IntN(128), uint32(r.IntN(20))|r.Uint32N(2)<<31), r.IntN(24)
		want := d.Round(uint8(places)).String()
		if places > 0 {
			whole, fraction, _ := strings.Cut(want, ".")
			want = whole + "." + fraction + strings.Repeat("0", places-len(fraction))
		}
		if got := d.StringFixed(uint8(places)); got != want {
			t.Fatalf("%v at %d places: %s, want %s", d, places, got, want)
		}
		if got := string(d.AppendFixed([]byte("#"), uint8(places))); got != "#"+want {
			t.Fatalf("%v at %d places: %s, want #%s", d, places, got, want)
		}
	}
}

// The result of MarshalText belongs to the caller, also where String returns static memory.
func TestMarshalText(t *testing.T) {
	for _, want := range []string{"7", "-7", "42", "0.5", "123456789012345678901234567890.5"} {
		d := RequireFromString(want)
		b, err := d.MarshalText()
		if string(b) != want || err != nil {
			t.Fatalf("%s: %s %v", want, b, err)
		}
		clear(b)
		if d.String() != want {
			t.Fatalf("%s: String returns %q after a write to the result of MarshalText", want, d)
		}
	}
}

// Value builds its interface from memory that holds the text, too.
func TestValue(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	for range 100_000 {
		d := Decimal{lo: r.Uint64() >> r.IntN(64), hi: r.Uint64() >> r.IntN(128), flags: negative | uint32(r.IntN(20))}
		if v, err := d.Value(); v != d.String() || err != nil {
			t.Fatalf("%+v: %v %v, want %s", d, v, err, d)
		}
	}
}
