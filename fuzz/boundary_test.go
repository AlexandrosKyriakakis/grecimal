package fuzz

import (
	"iter"
	"math/big"
	"math/rand/v2"
)

type raw struct {
	neg    bool
	hi, lo uint64
	prec   uint8
}

// edges holds inputs that the random pairs below miss. Each one fails if a limit or a carry in mulLimit,
// divSplit, finishRound, result, wideDigit, div128, checkDiv, divFit, divWide or IntPart is off by one.
var edges = [][2]raw{
	{{false, 4117181023, 18319268718625622934, 19}, {false, 2428846325, 2305843009213693953, 19}},
	{{true, 4156506877, 1331061731609591280, 19}, {true, 2405866343, 18014398509481985, 19}},
	{{false, 0, 7922816251427, 11}, {true, 0, 1, 8}},
	{{false, 0, 79228162514264339, 11}, {true, 0, 2, 4}},
	{{false, 0, 7922816253, 19}, {true, 0, 134217728, 19}},
	{{false, 18446744073707255787, 18446744073709551615, 19}, {false, 0, 1, 0}},
	{{true, 17720403525807238021, 8116567384180496793, 17}, {true, 3, 36028797018963969, 19}},
	{{false, 5708990770823839602, 9829373055460301801, 10}, {true, 16777216, 4294967297, 18}},
	{{true, 285449538541207, 16586580664905675956, 3}, {false, 8388608, 8631877267713, 15}},
	{{false, 14615016373604322336, 8954322495413618062, 4}, {true, 68719476737, 7165854429587243008, 14}},
	{{true, 12760588759717394906, 14201005831719482267, 4}, {true, 33554432, 8837985752486957, 4}},
	{{false, 12980742146337069148, 13613068664001974074, 5}, {true, 128, 14574, 0}},
	{{false, 4, 9403315539855891192, 18}, {true, 1, 25211410323161336, 14}},
	{{true, 121859822, 14160585566037845256, 18}, {true, 1048576, 15896903533477423495, 18}},
	{{true, 0, 4555945976420893, 14}, {false, 2, 1541705462868469, 13}},
	{{true, 1, 3, 2}, {false, 18446744073709551614, 18446744073709551615, 2}},
	{{true, 0, 9223372036854775808, 0}, {true, 5557333160, 11316543406284964412, 13}},
	{{false, 5000000000000000000, 7499999999999999999, 19}, {true, 1, 18446744073709551613, 19}},
	{{false, 1, 18446744073709551615, 0}, {true, 0, 1, 19}},
}

// boundaries yields the edges and n generated pairs. The sequence is always the same.
func boundaries(n int) iter.Seq2[raw, raw] {
	return func(yield func(raw, raw) bool) {
		for _, e := range edges {
			if !yield(e[0], e[1]) {
				return
			}
		}
		r := rand.New(rand.NewPCG(1, 2))
		for range n {
			if !yield(generate(r)) {
				return
			}
		}
	}
}

// generate returns a pair of operands next to the limits of the arithmetic: word edges, quotients close to an integer,
// products and sums close to 2^128, rounding ties, and equal values at different precisions.
// A changed constant or comparison in a fast path rarely shows on other inputs.
func generate(r *rand.Rand) (raw, raw) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	pow := func(k int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil) }
	nudge := func(v *big.Int) { v.Add(v, big.NewInt(int64(r.IntN(5)-2))) }
	word := func() uint64 {
		w := r.IntN(65)
		return [...]uint64{1<<w - 1, 1 << (w & 63), 1<<(w&63) + 1, ^uint64(0) << (w & 63), ^uint64(0) - uint64(w&3), r.Uint64() >> (w & 63), r.Uint64(), 0}[r.IntN(8)]
	}
	magnitude := func() *big.Int {
		v := new(big.Int).SetUint64(word())
		if r.IntN(2) == 0 {
			v.Lsh(v, 64).Add(v, new(big.Int).SetUint64(word()))
		}
		if r.IntN(8) == 0 {
			k := pow(r.IntN(39))
			v.Div(v, k).Mul(v, k)
		}
		return v
	}
	encode := func(v *big.Int, prec int) raw {
		v.Abs(v).Rsh(v, uint(max(0, v.BitLen()-128)))
		hi := new(big.Int).Rsh(v, 64)
		return raw{r.IntN(2) == 0, hi.Uint64(), v.Uint64(), uint8(prec)}
	}
	p, q := r.IntN(20), r.IntN(20)
	switch r.IntN(6) {
	case 0:
		p, q = 19, 19
	case 1:
		q = p
	}
	a, b := magnitude(), magnitude()
	if b.Sign() == 0 {
		b.SetUint64(1)
	}
	switch r.IntN(8) {
	case 0, 1: // a / b just next to a value with 19 digits
		a.Mul(a, b).Rsh(a, uint(max(0, a.BitLen()-r.IntN(129))))
		a.Sub(a, new(big.Int).Mod(a, b))
		if r.IntN(2) == 0 {
			a.Add(a, pow(19+q-p)).Div(a, pow(19+q-p))
		}
	case 2: // a * b next to the largest coefficient
		a.Mul(limit, pow(max(0, p+q-19))).Div(a, b)
	case 3: // a tie when a is rounded to the precision of b
		if k := p - q; k > 0 {
			a.Div(a, pow(k)).Mul(a, pow(k)).Add(a, new(big.Int).Rsh(pow(k), 1))
		}
	case 4: // the same value at two precisions
		if p > q {
			b.Div(a, pow(p-q))
			a.Mul(b, pow(p-q))
		}
	case 5: // a + b next to the largest coefficient
		if p >= q {
			a.Sub(limit, new(big.Int).Mul(b, pow(p-q)))
		}
	case 6: // a equals b only modulo 2^128
		if p < q {
			b.Mul(a, pow(q-p)).Mod(b, limit)
		}
	}
	if r.IntN(3) != 0 {
		nudge(a)
	}
	return encode(a, p), encode(b, q)
}
