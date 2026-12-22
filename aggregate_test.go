package grecimal

import (
	"math/big"
	"math/bits"
	"math/rand/v2"
	"testing"
)

// list returns values that share a scale and a width, so that Sum starts on its fast paths, and then
// changes a few of them, so that it has to leave those paths at any position.
func (s source) list() []value {
	sizes := [...]int{1, 2, 3, 4, 7, 8, 9, 16, 17, 31, 32, 33, 64, 65, 512, 513, 1023, 1024}
	x := make([]value, sizes[s.IntN(len(sizes))]+s.IntN(2))
	limit := uint(63 - bits.Len(uint(len(x)))) // the greatest width at which an int64 total cannot overflow
	widths := [...]uint{8, 31, 32, 40, limit, limit + 1, limit + 2, 63, 64, 100, 128}
	type run struct {
		width      uint
		prec, fill int
	}
	random := func() run { return run{widths[s.IntN(len(widths))], s.IntN(20), s.IntN(4)} }
	main, signs := random(), s.IntN(5)
	other := main // for the first value and those after 512, the block that Sum gives to its kernel
	if s.IntN(2) == 0 {
		other = random()
	}
	for i := range x {
		r := main
		if i == 0 || i > 512 {
			r = other
		}
		m := new(big.Int).SetUint64(s.Uint64())
		m.Add(m.Lsh(m, 64), new(big.Int).SetUint64(s.Uint64())).Rsh(m, 128-r.width)
		switch r.fill {
		case 0:
			m.Sub(m.Lsh(integer(1), r.width), integer(1))
		case 1:
			m.Lsh(integer(1), r.width-1)
		}
		x[i] = value{signs == 0 || signs == 1 && s.IntN(2) == 0, m, r.prec}
		// The values after the first one can cancel, each with its neighbour or with one in another block.
		if signs == 2 && i > 0 && i%2 == 0 {
			x[i] = value{!x[i-1].neg, x[i-1].m, x[i-1].prec}
		} else if j := len(x) - i; signs == 3 && j < i {
			x[i] = value{!x[j].neg, x[j].m, x[j].prec}
		}
	}
	kind := s.IntN(5)
	for range [...]int{0, 0, 1, 1, 2, len(x) / 8, len(x)}[s.IntN(7)] {
		v, k := &x[s.IntN(len(x))], kind
		if k == 4 {
			k = s.IntN(4)
		}
		switch k {
		case 0:
			v.m = new(big.Int)
		case 1:
			v.prec = s.IntN(20)
		case 2:
			v.m = new(big.Int).And(s.edge(128), most)
		case 3:
			x[0].prec = s.IntN(other.prec + 1)
		}
	}
	for i := range x {
		if x[i].m.Sign() == 0 {
			x[i] = value{m: x[i].m}
		}
	}
	return x
}

func TestAggregates(t *testing.T) {
	s := source{rand.New(rand.NewPCG(3, 4))}
	for range 4000 {
		x, p := s.list(), 0
		d := make([]Decimal, len(x))
		for i, v := range x {
			d[i], _ = v.canonical()
			p = max(p, v.prec)
		}
		total, low, high := new(big.Int), 0, 0
		var least, greater *big.Int
		for i, v := range x {
			n := new(big.Int).Mul(v.num(), ten[p-v.prec])
			total.Add(total, n)
			if i == 0 || n.Cmp(least) < 0 {
				least, low = n, i
			}
			if i == 0 || n.Cmp(greater) > 0 {
				greater, high = n, i
			}
		}
		neg, sum, count := total.Sign() < 0, new(big.Int).Abs(total), new(big.Int).Mul(integer(int64(len(x))), ten[p])
		places, mode := s.IntN(20), s.IntN(6)
		check := func(op string, got Decimal, err error, want Decimal, werr error) {
			if got != want || err != werr {
				t.Fatalf("%s of %d values, places %d, mode %d: %+v\n got %+v %v\nwant %+v %v", op, len(d), places, mode, d[:min(len(d), 12)], got, err, want, werr)
			}
		}

		want, werr := bigSigned(total, p).canonical()
		got, err := Sum(d[0], d[1:]...)
		check("Sum", got, err, want, werr)
		if werr == nil {
			check("MustSum", MustSum(d[0], d[1:]...), nil, want, nil)
		}
		v, _ := greatest(neg, sum, count, 19)
		want, werr = v.canonical()
		got, err = Avg(d[0], d[1:]...)
		check("Avg", got, err, want, werr)
		check("MustAvg", MustAvg(d[0], d[1:]...), nil, want, nil)
		want, werr = exactly(neg, sum, count, 19)
		got, err = AvgExact(d[0], d[1:]...)
		check("AvgExact", got, err, want, werr)
		want, werr = quotient(neg, new(big.Int).Mul(sum, ten[places]), count, places, mode).canonical()
		got, err = AvgRound(d[0], uint8(places), RoundingMode(mode), d[1:]...)
		check("AvgRound", got, err, want, werr)
		check("Min", Min(d[0], d[1:]...), nil, d[low], nil)
		check("Max", Max(d[0], d[1:]...), nil, d[high], nil)
	}
}

// Many values are equal at different scales, and the first one counts. The last ones are often too wide for the kernel.
func TestLeast(t *testing.T) {
	s := source{rand.New(rand.NewPCG(5, 6))}
	for n := range 3000 {
		d := make([]Decimal, 1+s.IntN(1+n%40)+n/2999*chunk)
		low, high, wide := 0, 0, s.IntN(2*len(d))
		for i := range d {
			k, m := s.IntN(1+n%18), uint64(s.IntN(4))
			if d[i] = decimal(m*divisors[k], 0, uint32(k+n%3)|uint32(s.IntN(2))<<31); i >= wide {
				d[i] = [...]Decimal{{lo: 1<<63 - 1}, {lo: 1<<64 - 1}, {hi: 1}, {hi: 10, flags: 1}, {lo: 1<<64 - 1, flags: 19 | negative}}[s.IntN(5)]
			}
			if d[i].Cmp(d[low]) < 0 {
				low = i
			}
			if d[i].Cmp(d[high]) > 0 {
				high = i
			}
		}
		if got := [...]Decimal{Min(d[0], d[1:]...), Max(d[0], d[1:]...)}; got != [...]Decimal{d[low], d[high]} {
			t.Fatalf("%v\ngot %v, want %v %v", d[:min(len(d), 50)], got, d[low], d[high])
		}
	}
}

// Sum adds in int64 or in 128 bits while no total can overflow. Equal coefficients reach these limits exactly.
func TestSumLimit(t *testing.T) {
	for _, n := range [...]int{3, 4, 8, 9, 12, 13, 14, 63, 64, 65, 66, 512, 513, 514, 1023, 1024, 1025, 1026, 2048, 2049} {
		for width := range 65 {
			for _, scales := range [...][2]int{{3, 3}, {3, 4}, {0, 19}, {19, 0}} { // in turn
				d, total, lo, p := make([]Decimal, n), new(big.Int), uint64(1)<<width-1, max(scales[0], scales[1])
				for i := range d {
					d[i] = decimal(lo, 0, uint32(scales[i%2]))
					total.Add(total, new(big.Int).Mul(new(big.Int).SetUint64(lo), ten[p-scales[i%2]]))
				}
				want, werr := bigSigned(total, p).canonical()
				if got, err := Sum(d[0], d[1:]...); got != want || err != werr {
					t.Fatalf("%d values of width %d at %v places: got %+v %v, want %+v %v", n, width, scales, got, err, want, werr)
				}
			}
		}
	}
}

// The values of the first block add up to zero, but their scale counts.
func TestSumZeroBlock(t *testing.T) {
	x := make([]Decimal, chunk+9)
	for i := range x {
		if x[i].lo = 1; i < chunk {
			x[i].flags = 4 | uint32(i&1)<<31
		}
	}
	for _, first := range []uint64{0, 5} {
		if got, err := Sum(Decimal{lo: first}, x...); got != (Decimal{lo: (first + 9) * 1e4, flags: 4}) || err != nil {
			t.Errorf("%d and zeros: %+v %v", first, got, err)
		}
	}
	// Nothing is left after the first block.
	if got, err := Sum(One, x[9:]...); got != (Decimal{lo: 10*1e4 - 1, flags: 4}) || err != nil {
		t.Errorf("one block: %+v %v", got, err)
	}
}

// TestSumShort changes the scale after totals around 2^63, 2^64 and 2^128. A short list is added in 128 bits only
// if the total fits int64 and no later coefficient is large, wherever it is.
func TestSumShort(t *testing.T) {
	near := func(n uint, d int64) *big.Int { return new(big.Int).Add(new(big.Int).Lsh(integer(1), n), integer(d)) }
	for _, start := range [][]*big.Int{
		{near(63, -1)}, {near(63, 0)}, {near(63, 1)}, {near(62, 0), near(62, -1)}, {near(62, 0), near(62, 0)}, {near(56, 0)},
		{near(64, -1)}, {near(64, 0)}, {near(128, -1), near(64, 6)}, {near(128, -1), near(128, -1)}, {near(128, -1), near(0, 0)}, {near(0, 4)},
	} {
		for _, next := range []*big.Int{near(0, 0), near(56, -1), near(56, 0), near(60, -1), near(64, 1)} {
			for _, k := range [...]int{1, 2, 3, 62, 63, 64} {
				for _, scale := range [...][2]int{{0, 5}, {0, 19}, {7, 5}, {7, 19}, {19, 0}} {
					for kind := range 8 {
						var d []Decimal
						total, p := new(big.Int), max(scale[0], scale[1])
						add := func(neg bool, m *big.Int, prec int) {
							v := value{neg, m, prec}
							c, _ := v.canonical()
							d = append(d, c)
							total.Add(total, new(big.Int).Mul(v.num(), ten[p-prec]))
						}
						for _, m := range start {
							add(kind&1 != 0, m, scale[0])
						}
						if kind&4 != 0 {
							add(false, integer(1), scale[1])
						}
						for range k {
							add(kind&2 != 0, next, scale[1])
						}
						want, werr := bigSigned(total, p).canonical()
						if got, err := Sum(d[0], d[1:]...); got != want || err != werr {
							t.Fatalf("%v at %d places and %d times %v at %d, kind %d: got %+v %v, want %+v %v", start, scale[0], k, next, scale[1], kind, got, err, want, werr)
						}
					}
				}
			}
		}
	}
}

// An exact result between 2^128-1 and 2^128 overflows; it is not merely inexact.
func TestExactAtTheLimit(t *testing.T) {
	limit := new(big.Int).Lsh(integer(1), 128)
	for _, f := range []*big.Int{new(big.Int).Sub(ten[19], integer(1)), new(big.Int).Add(ten[19], integer(1))} {
		b, _ := value{m: f, prec: 19}.canonical()
		n := new(big.Int).Mul(limit, f) // a / b and a * b just below the limit
		a, err := value{m: n.Quo(n, ten[19])}.canonical()
		if err == nil {
			if got, err := a.DivExact(b); err != ErrOverflow {
				t.Errorf("%v / %v = %v, %v", a, b, got, err)
			}
		}
		n = new(big.Int).Mul(limit, ten[19])
		a, err = value{m: n.Quo(n, f)}.canonical()
		if err == nil {
			if got, err := a.MulExact(b); err != ErrOverflow {
				t.Errorf("%v * %v = %v, %v", a, b, got, err)
			}
		}
	}
}

// The total of a few coefficients near 2^128 needs more than 192 bits at a greater scale.
func TestWideAverages(t *testing.T) {
	for n := 2; n < 20; n++ {
		d := make([]Decimal, n+1)
		for i := range n {
			d[i] = Decimal{lo: ^uint64(0), hi: ^uint64(0)}
		}
		d[n] = Decimal{lo: 1, flags: 19}
		total := new(big.Int).Mul(most, integer(int64(n)))
		total.Mul(total, ten[19]).Add(total, integer(1))
		v, _ := greatest(false, total, new(big.Int).Mul(integer(int64(n+1)), ten[19]), 19)
		want, werr := v.canonical()
		if got, err := Avg(d[0], d[1:]...); got != want || err != werr {
			t.Errorf("average of %d wide values: got %+v %v, want %+v %v", n, got, err, want, werr)
		}
	}
}

func TestMust(t *testing.T) {
	top, a, b := Decimal{lo: ^uint64(0), hi: ^uint64(0)}, Decimal{lo: 75, flags: 1}, Decimal{lo: 2}
	if q, r := a.MustQuoRem(b); q != (Decimal{lo: 3}) || r != (Decimal{lo: 15, flags: 1}) {
		t.Errorf("7.5 / 2 = %v, remainder %v", q, r)
	}
	if got := [...]Decimal{MustNew(75, -1), a.MustMod(b), a.MustRescale(3)}; got != [...]Decimal{a, {lo: 15, flags: 1}, {lo: 7500, flags: 3}} {
		t.Errorf("New, Mod, Rescale: %v", got)
	}
	if One != MustNew(1, 0) || Zero != MustNew(0, 0) {
		t.Errorf("One = %v, Zero = %v", One, Zero)
	}
	for op, c := range map[string]struct {
		want error
		f    func()
	}{
		"New":     {ErrPrecOutOfRange, func() { MustNew(1, -20) }},
		"Sum":     {ErrOverflow, func() { MustSum(top, top, top) }},
		"Add":     {ErrOverflow, func() { top.MustAdd(top) }},
		"Sub":     {ErrOverflow, func() { top.MustSub(top.Neg()) }},
		"Mul":     {ErrOverflow, func() { top.MustMul(top) }},
		"Div":     {ErrDivideByZero, func() { a.MustDiv(Decimal{}) }},
		"Mod":     {ErrDivideByZero, func() { a.MustMod(Decimal{}) }},
		"QuoRem":  {ErrDivideByZero, func() { a.MustQuoRem(Decimal{}) }},
		"Rescale": {ErrOverflow, func() { top.MustRescale(1) }},
	} {
		func() {
			defer func() {
				if got := recover(); got != c.want {
					t.Errorf("Must%s: panic %v, want %v", op, got, c.want)
				}
			}()
			c.f()
		}()
	}
}
