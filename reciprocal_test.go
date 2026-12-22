package grecimal

import (
	"math/big"
	"testing"
)

// The three tests in this file and its architecture-specific half cover every division by a
// power of ten that is done with a reciprocal:
//
//   - TestPowerTables compares each stored constant with its definition.
//   - TestReciprocalBounds checks, in exact integers and for each power, the inequality that
//     makes the correction step right for every input. It is the proof, not a sample.
//   - TestWorstQuotients runs the inputs whose estimate is furthest below the true quotient.
//     They were found by solving for the largest remainder, which random inputs do not reach.

var one = big.NewInt(1)

func words(w ...uint64) *big.Int {
	n := new(big.Int)
	for _, x := range w {
		n.Lsh(n, 64).Or(n, new(big.Int).SetUint64(x))
	}
	return n
}

func pow(b, e int) *big.Int { return new(big.Int).Exp(big.NewInt(int64(b)), big.NewInt(int64(e)), nil) }

func threeWords(n *big.Int) (h, mid, lo uint64) {
	mask := words(^uint64(0))
	at := func(i uint) uint64 { x := new(big.Int).Rsh(n, i); return x.And(x, mask).Uint64() }
	return at(128), at(64), at(0)
}

// inverseError checks m = ceil(2^(64+s)/5^k) and returns e = m*5^k - 2^(64+s).
// floor(r*m / 2^(64+s)) == floor(r / 5^k) for every r with r*e < 2^(64+s).
func inverseError(t *testing.T, k int, m uint64, s uint) *big.Int {
	t.Helper()
	e := new(big.Int).Mul(words(m), pow(5, k))
	e.Sub(e, pow(2, 64+int(s)))
	if e.Sign() <= 0 || e.Cmp(pow(5, k)) >= 0 {
		t.Fatalf("k=%d: %#x is not the rounded-up reciprocal of 5^k at shift %d", k, m, s)
	}
	return e
}

func holds(t *testing.T, what string, k int, r, e *big.Int, s uint) {
	t.Helper()
	if new(big.Int).Mul(r, e).Cmp(pow(2, 64+int(s))) >= 0 {
		t.Fatalf("%s k=%d: correction is not exact for every input", what, k)
	}
}

func TestPowerTables(t *testing.T) {
	for k := 1; k <= maxPrec; k++ {
		p, d := &powers[k], pow(10, k)
		m := new(big.Int).Div(new(big.Int).Sub(pow(2, 128), one), d)
		n := new(big.Int).Div(new(big.Int).Sub(pow(2, 128), one), new(big.Int).Lsh(d, uint(p.left)))
		_, hi, lo := threeWords(m)
		_, top, norm := threeWords(n)
		if p.value != d.Uint64() || divisors[k] != p.value || p.hi != hi || p.lo != lo ||
			p.value<<p.left>>63 != 1 || p.left+p.right != 64 || top != 1 || p.norm != norm {
			t.Fatalf("powers[%d] = %+v", k, *p)
		}
		checkTable(t, k, p)
	}
	for k := range divisors {
		if (k == 0 || k > maxPrec) && divisors[k] != 1 {
			t.Fatalf("divisors[%d] = %d", k, divisors[k])
		}
	}
	for k := range 2*maxPrec + 1 { // limit is the largest word that 10^k scales to at most 128 bits
		s, limit := divScales[(k+divOffset-maxPrec)&63], new(big.Int).Sub(pow(2, 128), one)
		if limit.Div(limit, pow(10, k)); limit.BitLen() > 64 {
			limit.Sub(pow(2, 64), one)
		}
		if words(s.hi, s.lo).Cmp(pow(10, k)) != 0 || s.limit != limit.Uint64() {
			t.Fatalf("10^%d: %+v", k, s)
		}
	}
}

func TestReciprocalBounds(t *testing.T) {
	for k := 1; k <= maxPrec; k++ {
		p, d := &powers[k], pow(10, k)
		// quotientParts drops less than 2 + lo/2^64 + rho/10^k from the quotient,
		// with rho = 2^128 - 10^k*(hi:lo) in 1..10^k.
		rest := new(big.Int).Mul(words(p.lo), d)
		rest.Rsh(rest, 64).Add(rest, one).Add(rest, pow(2, 128)).Sub(rest, new(big.Int).Mul(d, words(p.hi, p.lo)))
		rest.Add(rest, new(big.Int).Lsh(d, 1))
		// its middle word cannot wrap, even after a correction of up to 4
		if mid := new(big.Int).Add(words(p.hi), words(p.lo)); mid.Add(mid, big.NewInt(4)).BitLen() > 64 {
			t.Fatalf("k=%d: middle word can wrap", k)
		}
		checkBounds(t, k, p, d, rest)
	}
}

func TestWorstQuotients(t *testing.T) {
	try := func(n *big.Int, k int) {
		d := pow(10, k)
		h, mid, lo := threeWords(n)
		want := func(mode uint8) *big.Int {
			q, r := new(big.Int).DivMod(n, d, new(big.Int))
			c := r.Lsh(r, 1).Cmp(d)
			if mode == 1 && c >= 0 || mode == 2 && (c > 0 || c == 0 && q.Bit(0) == 1) {
				q.Add(q, one)
			}
			return q
		}
		equal := func(what string, got Decimal, want *big.Int, prec uint32) {
			t.Helper()
			if want.Sign() == 0 {
				prec = 0
			}
			if words(got.hi, got.lo).Cmp(want) != 0 || got.flags != prec {
				t.Fatalf("%s(%#x) k=%d: got %#x prec %d, want %#x prec %d", what, n, k, words(got.hi, got.lo), got.flags, want, prec)
			}
		}
		switch {
		case h == 0 && mid|lo != 0:
			equal("reduceSmall", reduceSmall(Decimal{lo, mid, uint32(maxPrec + k)}), want(0), maxPrec)
			x := Decimal{lo, mid, maxPrec}
			p := uint8(maxPrec - k)
			equal("Truncate", x.Truncate(p), want(0), uint32(p))
			equal("Round", x.Round(p), want(1), uint32(p))
			equal("RoundBank", x.RoundBank(p), want(2), uint32(p))
			for mode := uint8(0); mid != 0 && mode < 3; mode++ {
				equal("wide rounding", roundSlow(x, uint8(k), mode), want(mode), uint32(p))
			}
			if x.hi>>31 == 0 && k == maxPrec {
				equal("Mul by one unit", must(x.Mul(Decimal{1, 0, maxPrec})), want(0), maxPrec)
			}
		case h != 0 && h < divisors[k]:
			equal("reduceProduct", reduceProduct(h, mid, lo, uint32(maxPrec+k)), want(0), maxPrec)
			if k == maxPrec && h>>62 == 0 {
				equal("reduceMax", reduceMax(h, mid, lo, 2*maxPrec), want(0), maxPrec)
			}
		}
	}
	near := func(k int, w ...uint64) {
		n, d := words(w...), pow(10, k)
		try(n, k)
		for j := int64(0); j < 4; j++ {
			base := new(big.Int).Div(n, d)
			base.Sub(base, big.NewInt(j)).Mul(base, d)
			for _, z := range []*big.Int{new(big.Int), new(big.Int).Rsh(d, 1)} {
				for s := int64(-1); s <= 1; s++ {
					x := new(big.Int).Add(base, z)
					if x.Add(x, big.NewInt(s)); x.Sign() > 0 {
						try(x, k)
					}
				}
			}
		}
	}
	for k := 1; k <= maxPrec; k++ {
		top := divisors[k] - 1
		near(k, worstSmall[k][:]...)
		near(k, worstFast[k][:]...)
		near(k, worstProduct[k][:]...)
		near(k, ^uint64(0))             // one word
		near(k, ^uint64(0), ^uint64(0)) // two words
		near(k, top, ^uint64(0))        // first input that must leave the one-word path
		near(k, top, ^uint64(0), ^uint64(0))
		for _, x := range []uint64{1, 3, 1234567890123456789, ^uint64(0)} { // exact multiples: x*10^k/10^k == x
			hi, lo := twoWords(x, divisors[k])
			near(k, hi, lo)
		}
	}
	near(maxPrec, worstMax[:]...)
}

func twoWords(x, y uint64) (hi, lo uint64) {
	_, hi, lo = threeWords(new(big.Int).Mul(words(x), words(y)))
	return
}

// Largest estimate error of quotientParts: high and low word, by power of ten.
var worstSmall = [32][2]uint64{
	1:  {0xfffffffffffffff9, 0xfffffffffffffff5},
	2:  {0xffffffffffffffed, 0xffffffffffffffff},
	3:  {0xffffffffffffff76, 0xff959c427e567267},
	4:  {0xfffffffffffffb81, 0xffffffffffffffff},
	5:  {0xfffffffffffffbe4, 0xfffebaf60053ecff},
	6:  {0xffffffffffff9620, 0xffffffffffffffff},
	7:  {0xfffefa7a24567b07, 0xffffffffffffffff},
	8:  {0xfffffffffff67a57, 0xfffffffffa0a1eff},
	9:  {0xfffff4d17a22db65, 0xfffffffcf923bdff},
	10: {0xffffffffffc807b9, 0xffffffffffffffff},
	11: {0xfffffffffe660980, 0xffffffffffffffff},
	12: {0xfffffffff410e669, 0xffffffffffffffff},
	13: {0xffffffffcb073830, 0xffffffffffffffff},
	14: {0xfffffffebbc715a1, 0xffffffffffffffff},
	15: {0xfffffffd3920498b, 0xffffffffffffffff},
	16: {0xffffffffb255c22b, 0xffffffffffffffff},
	17: {0xfffffffe69743eda, 0xffffffffffffffff},
	18: {0xfffffffefe107b76, 0xffffffffffffffff},
	19: {0xffffffffcac24a63, 0xffffffffffffffff},
}

// Largest estimate error of roundApprox with a high word below 10^k-1.
var worstFast = [32][2]uint64{
	1:  {0x8, 0xffffffffffffffef},
	2:  {0x62, 0xfffffffffffff87f},
	3:  {0x3e6, 0xffffffffffff9bff},
	4:  {0x270e, 0xffffffffffa8bfff},
	5:  {0x1869e, 0xfffffffff0b5ffff},
	6:  {0xf423e, 0xffffffff348fffff},
	7:  {0x98967e, 0xffffff73b0ffffff},
	8:  {0x5f5e0fe, 0xffffeac99fffffff},
	9:  {0x3b9ac9fe, 0xfffceba57fffffff},
	10: {0x2540be3fe, 0xff5fa5f7ffffffff},
	11: {0x174876e7fe, 0xf0be31dfffffffff},
	12: {0xe8d4a50ff9, 0x84edd7ffffffffff},
	13: {0x9184e729f8c, 0x1e4f0fffffffffff},
	14: {0x5af3107a1ac5, 0x3689ffffffffffff},
	15: {0x38d7ea4c63d3b, 0x9d53ffffffffffff},
	16: {0x2386f26f5ab509, 0x5fffffffffffffff},
	17: {0x163457859d69054, 0x45ffffffffffffff},
	18: {0xde0b6b3a5f38de4, 0x2fffffffffffffff},
}

// Largest estimate error of reduceMax with a product below 2^190.
var worstMax = [3]uint64{0x3fffffff5f1a41d0, 0xffffffffcac24a63, 0xffffffffffffffff}
