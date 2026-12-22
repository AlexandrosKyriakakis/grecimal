package grecimal

// Scalar operations against math/big. Every expected value is computed from
// the documented contract, never from this package or another decimal library.

import (
	"encoding/binary"
	"flag"
	"math/big"
	"math/rand/v2"
	"testing"
)

var contractPairs = flag.Int("contract.pairs", 200_000, "operand pairs that TestContract checks")

func integer(v int64) *big.Int { return big.NewInt(v) }

var most = new(big.Int).Sub(new(big.Int).Lsh(integer(1), 128), integer(1))

var ten = func() (p [60]*big.Int) {
	for i := range p {
		p[i] = new(big.Int).Exp(integer(10), integer(int64(i)), nil)
	}
	return
}()

// value is ±m/10^prec; canonical is its only valid representation.
type value struct {
	neg  bool
	m    *big.Int
	prec int
}

func (v value) canonical() (Decimal, error) {
	if v.m.BitLen() > 128 {
		return Decimal{}, ErrOverflow
	}
	var b [16]byte
	v.m.FillBytes(b[:])
	d := Decimal{lo: binary.BigEndian.Uint64(b[8:]), hi: binary.BigEndian.Uint64(b[:8])}
	if d.lo|d.hi != 0 {
		d.flags = uint32(v.prec)
		if v.neg {
			d.flags |= negative
		}
	}
	return d, nil
}

func (v value) num() *big.Int { // m with its sign
	if v.neg {
		return new(big.Int).Neg(v.m)
	}
	return v.m
}

func bigSigned(n *big.Int, prec int) value {
	return value{n.Sign() < 0, new(big.Int).Abs(n), prec}
}

// quotient rounds n/d (d > 0) toward zero, or away from it as mode demands.
func quotient(neg bool, n, d *big.Int, prec, mode int) value {
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	half := r.Lsh(r, 1).Cmp(d)
	up := [...]bool{half >= 0, half > 0 || half == 0 && q.Bit(0) == 1, true, false, !neg, neg}[mode]
	if up && r.Sign() != 0 {
		q.Add(q, integer(1))
	}
	return value{neg, q, prec}
}

// greatest returns n/d truncated at the largest precision that fits.
func greatest(neg bool, n, d *big.Int, top int) (v value, exact bool) {
	for p := top; p >= 0; p-- {
		q, r := new(big.Int).QuoRem(new(big.Int).Mul(n, ten[p]), d, new(big.Int))
		if v = (value{neg, q, p}); q.BitLen() <= 128 || p == 0 {
			return v, r.Sign() == 0
		}
	}
	return
}

func exactly(neg bool, n, d *big.Int, top int) (Decimal, error) { // MulExact, DivExact
	v, exact := greatest(neg, n, d, top)
	got, err := v.canonical()
	switch {
	case err != nil || exact:
		return got, err
	case v.m.Sign() == 0:
		return Decimal{}, ErrUnderflow
	case v.prec == 0 && v.m.Cmp(most) == 0:
		return Decimal{}, ErrOverflow
	}
	return Decimal{}, ErrInexact
}

type source struct{ *rand.Rand }

// edge is 0, 2^i, 10^i, 2^64/10^j, 2^128/10^j or random, off by at most 2.
func (s source) edge(bits int) *big.Int {
	z := new(big.Int)
	switch s.IntN(6) {
	case 0:
	case 1:
		z.Lsh(integer(1), uint(s.IntN(bits+1)))
	case 2:
		z.Set(ten[s.IntN(39)])
	case 3: // the largest m with m*10^j below 2^64 or 2^128
		z.Quo(z.Lsh(integer(1), uint(64+64*s.IntN(2))), ten[s.IntN(39)])
	default:
		for range 3 {
			z.Lsh(z, 64).Add(z, new(big.Int).SetUint64(s.Uint64()))
		}
		z.Rsh(z, uint(192-s.IntN(bits+1)))
		if k := s.IntN(39); s.IntN(2) == 0 { // c*10^k, or the tie above it
			z.Mul(z.Quo(z, ten[k]), ten[k])
			if s.IntN(2) == 0 {
				z.Add(z, new(big.Int).Rsh(ten[k], 1))
			}
		}
	}
	z.Add(z, integer(int64(s.IntN(5)-2)))
	return z.Abs(z)
}

// pair solves for an operand that puts the sum, difference, product, quotient
// or remainder of the pair next to an edge.
func (s source) pair() (x, y value) {
	x, y = value{s.IntN(2) == 0, s.edge(128), s.IntN(20)}, value{s.IntN(2) == 0, s.edge(128), s.IntN(20)}
	if s.IntN(3) == 0 {
		y.prec = x.prec
	}
	t, p := s.edge(129), max(x.prec, y.prec)
	switch s.IntN(8) {
	case 0:
		t.Sub(t, new(big.Int).Mul(x.m, ten[p-x.prec]))
		y.m = t.Quo(t.Abs(t), ten[p-y.prec])
	case 1:
		t.Add(t, new(big.Int).Mul(x.m, ten[p-x.prec]))
		y.m = t.Quo(t, ten[p-y.prec])
	case 2:
		if x.m.Sign() != 0 {
			y.m = t.Quo(t.Mul(t, ten[max(0, x.prec+y.prec-19)]), x.m)
		}
	case 3, 4: // x*10^a = t*y*10^b + r
		f := y.prec - x.prec
		if s.IntN(2) == 0 {
			f += 19
		}
		d, r := new(big.Int).Mul(y.m, ten[max(0, -f)]), s.edge(128)
		if d.Sign() != 0 {
			x.m = t.Quo(t.Add(t.Mul(t, d), r.Mod(r, d)), ten[max(0, f)])
		}
	case 5: // equal once aligned, or equal only modulo 2^128
		y.m, y.prec = t.And(t.Mul(x.m, ten[p-x.prec]), most), p
	case 6: // x*10^19 next to 2^128 at the scale of a short divisor
		x.m = t.Quo(t.Lsh(integer(1), 128), ten[19+y.prec-x.prec]).Add(t, integer(int64(s.IntN(3)-1)))
		y.m.Rsh(y.m, uint(max(0, y.m.BitLen()-32)))
	}
	y.m.Add(y.m, integer(int64(s.IntN(2))))
	for _, v := range []*value{&x, &y} {
		if v.m.BitLen() > 128 {
			v.m.Rsh(v.m, uint(v.m.BitLen()-128))
		}
		if v.m.Sign() == 0 {
			v.neg, v.prec = false, 0
		}
	}
	return
}

func TestContract(t *testing.T) {
	s := source{rand.New(rand.NewPCG(1, 2))}
	var x, y value
	var a, b Decimal
	var arg any
	check := func(op string, got Decimal, err error, want Decimal, werr error) {
		if got != want || err != werr {
			t.Fatalf("%s: %+v %+v %v\n got %+v %v\nwant %+v %v", op, a, b, arg, got, err, want, werr)
		}
	}
	truth := func(op string, ok bool) {
		if !ok {
			t.Fatalf("%s: %+v %+v %v", op, a, b, arg)
		}
	}
	for range *contractPairs {
		x, y = s.pair()
		a, _ = x.canonical()
		b, _ = y.canonical()
		p, neg := max(x.prec, y.prec), x.neg != y.neg
		n, d := new(big.Int).Mul(x.m, ten[y.prec]), new(big.Int).Mul(y.m, ten[x.prec]) // |a/b|
		ax, ay := new(big.Int).Mul(x.num(), ten[p-x.prec]), new(big.Int).Mul(y.num(), ten[p-y.prec])

		both := func(op string, v value, f, must any) {
			want, werr := v.canonical()
			got, err := f.(func(Decimal, Decimal) (Decimal, error))(a, b)
			check(op, got, err, want, werr)
			if werr == nil {
				check("Must"+op, must.(func(Decimal, Decimal) Decimal)(a, b), nil, want, nil)
			}
		}
		both("Add", bigSigned(new(big.Int).Add(ax, ay), p), Decimal.Add, Decimal.MustAdd)
		both("Sub", bigSigned(new(big.Int).Sub(ax, ay), p), Decimal.Sub, Decimal.MustSub)
		product, natural := new(big.Int).Mul(x.m, y.m), x.prec+y.prec
		both("Mul", quotient(neg, product, ten[max(0, natural-19)], min(natural, 19), 3), Decimal.Mul, Decimal.MustMul)

		c := ax.Cmp(ay)
		truth("Cmp", a.Cmp(b) == c && b.Cmp(a) == -c)
		truth("Equal", a.Equal(b) == (c == 0) && b.Equal(a) == (c == 0))
		low, high := a, a
		if c > 0 {
			low = b
		}
		if c < 0 {
			high = b
		}
		truth("Min/Max", Min(a, b) == low && Max(a, b) == high)
		truth("order", a.GreaterThan(b) == (c > 0) && a.GreaterThanOrEqual(b) == (c >= 0) && a.LessThan(b) == (c < 0) && a.LessThanOrEqual(b) == (c <= 0))

		places, mode := s.IntN(20), s.IntN(6)
		arg = [2]int{places, mode}
		want, werr := exactly(neg, product, ten[natural], min(natural, 19))
		got, err := a.MulExact(b)
		check("MulExact", got, err, want, werr)
		want, werr = quotient(neg, new(big.Int).Mul(product, ten[places]), ten[natural], places, mode).canonical()
		got, err = a.MulRound(b, uint8(places), RoundingMode(mode))
		check("MulRound", got, err, want, werr)

		if y.m.Sign() == 0 {
			for _, f := range []func(Decimal, Decimal) (Decimal, error){Decimal.Div, Decimal.Mod, Decimal.DivExact} {
				got, err = f(a, b)
				check("zero divisor", got, err, Decimal{}, ErrDivideByZero)
			}
			got, err = a.DivRound(b, uint8(places), RoundingMode(mode))
			check("DivRound", got, err, Decimal{}, ErrDivideByZero)
			q, r, err := a.QuoRem(b)
			check("QuoRem quotient", q, err, Decimal{}, ErrDivideByZero)
			check("QuoRem remainder", r, err, Decimal{}, ErrDivideByZero)
		} else {
			v, _ := greatest(neg, n, d, 19)
			both("Div", v, Decimal.Div, Decimal.MustDiv)
			q, r := new(big.Int).QuoRem(ax, ay, new(big.Int))
			wq, werr := bigSigned(q, 0).canonical()
			wr, _ := bigSigned(r, p).canonical()
			if werr != nil {
				wr = Decimal{}
			}
			gq, gr, err := a.QuoRem(b)
			check("QuoRem quotient", gq, err, wq, werr)
			check("QuoRem remainder", gr, err, wr, werr)
			got, err = a.Mod(b)
			check("Mod", got, err, wr, werr)
			want, werr = exactly(neg, n, d, 19)
			got, err = a.DivExact(b)
			check("DivExact", got, err, want, werr)
			want, werr = quotient(neg, new(big.Int).Mul(n, ten[places]), d, places, mode).canonical()
			got, err = a.DivRound(b, uint8(places), RoundingMode(mode))
			check("DivRound", got, err, want, werr)
		}

		truth("Sign", a.Sign() == x.num().Sign() && a.IsZero() == (x.m.Sign() == 0) && a.IsNegative() == x.neg && a.IsPositive() == (x.num().Sign() > 0))
		want, _ = value{!x.neg, x.m, x.prec}.canonical()
		check("Neg", a.Neg(), nil, want, nil)
		want, _ = value{false, x.m, x.prec}.canonical()
		check("Abs", a.Abs(), nil, want, nil)
		for _, r := range []struct {
			op           string
			mode, places int
			got          Decimal
		}{
			{"Round", 0, places, a.Round(uint8(places))},
			{"RoundBank", 1, places, a.RoundBank(uint8(places))},
			{"RoundUp", 2, places, a.RoundUp(uint8(places))},
			{"RoundDown", 3, places, a.RoundDown(uint8(places))},
			{"Truncate", 3, places, a.Truncate(uint8(places))},
			{"RoundCeil", 4, places, a.RoundCeil(uint8(places))},
			{"RoundFloor", 5, places, a.RoundFloor(uint8(places))},
			{"Ceil", 4, 0, a.Ceil()},
			{"Floor", 5, 0, a.Floor()},
		} {
			want = a
			if r.places < x.prec {
				want, _ = quotient(x.neg, x.m, ten[x.prec-r.places], r.places, r.mode).canonical()
			}
			check(r.op, r.got, nil, want, nil)
		}
		want, werr = quotient(x.neg, new(big.Int).Mul(x.m, ten[places]), ten[x.prec], places, 1).canonical()
		got, err = a.Rescale(uint8(places))
		check("Rescale", got, err, want, werr)
		v, _ := greatest(x.neg, x.m, ten[x.prec], 0)
		for v.prec < x.prec && new(big.Int).Mul(v.m, ten[x.prec-v.prec]).Cmp(x.m) != 0 {
			v = quotient(x.neg, x.m, ten[x.prec-v.prec-1], v.prec+1, 3)
		}
		want, _ = v.canonical()
		check("Trim", a.Trim(), nil, want, nil)
		i := new(big.Int).Quo(x.num(), ten[x.prec])
		gi, err := a.IntPart()
		truth("IntPart", i.IsInt64() && gi == i.Int64() && err == nil || !i.IsInt64() && gi == 0 && err == ErrIntPartOverflow)

		w, exp := int64(a.lo), s.IntN(100)-50
		arg = [2]int64{w, int64(exp)}
		n = integer(w)
		for e := exp; e < -19 && n.Sign() != 0; e++ {
			if _, r := new(big.Int).QuoRem(n, ten[1], new(big.Int)); r.Sign() != 0 {
				break
			}
			n = n.Quo(n, ten[1])
			exp++
		}
		want, werr = bigSigned(new(big.Int).Mul(n, ten[max(0, exp)]), max(0, -exp)).canonical()
		if exp < -19 && w != 0 {
			want, werr = Decimal{}, ErrPrecOutOfRange
		}
		got, err = New(w, int32(arg.([2]int64)[1]))
		check("New", got, err, want, werr)
	}
}
