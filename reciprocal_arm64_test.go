package grecimal

import (
	"math/big"
	"math/bits"
	"testing"
)

func roundSlow(d Decimal, k, mode uint8) Decimal { return d.roundEstimate(mode, k, &powers[k]) }

func checkTable(t *testing.T, k int, p *power) {
	d := pow(10, k)
	_, _, tail := threeWords(new(big.Int).Div(new(big.Int).Sub(pow(2, 192), one), d))
	limit := p.value - 1
	if k == maxPrec {
		limit = 0
	}
	if int(p.shift) != bits.Len64(p.value>>k)-1 || p.total != p.shift+uint8(k) || p.tail != tail || p.limit != limit {
		t.Fatalf("powers[%d] = %+v", k, *p)
	}
	inverseError(t, k, p.m5, uint(p.shift))
}

func checkBounds(t *testing.T, k int, p *power, d, rest *big.Int) {
	s := uint(p.shift)
	e := inverseError(t, k, p.m5, s)
	half := new(big.Int).Rsh(rest, 1)
	holds(t, "correction", k, half, e, s)
	half.Add(half, words(p.value>>2+1)) // the largest rounding bias, halved
	if half.BitLen() > 64 {
		t.Fatalf("finishRound k=%d: remainder plus bias can wrap", k)
	}
	if k < maxPrec {
		holds(t, "correctRound", k, new(big.Int).Lsh(d, 2), e, s)
	}
	r := new(big.Int).Add(pow(2, 64), new(big.Int).Lsh(d, 2)) // reduceProduct ignores the low word
	holds(t, "reduceProduct", k, r.Rsh(r, uint(k)), e, s)
}

// Largest estimate error of reduceProduct: 192-bit product with a top word below 10^k.
var worstProduct = [32][3]uint64{
	1:  {0x5, 0xfffffffffffffffe, 0xffffffffffffffff},
	2:  {0x4b, 0xffffffffffffffed, 0xffffffffffffffff},
	3:  {0x36b, 0xfffffffffffffff3, 0xffffffffffffffff},
	4:  {0x249f, 0xfffffffffffffdf2, 0xffffffffffffffff},
	5:  {0x17a6b, 0xfffffffffffffbe4, 0xffffffffffffffff},
	6:  {0xf0537, 0xffffffffffffd329, 0xffffffffffffffff},
	7:  {0x976553, 0xffffffffffff6949, 0xffffffffffffffff},
	8:  {0x5efeb1f, 0xfffffffffffc7038, 0xffffffffffffffff},
	9:  {0x3b7cfc9b, 0xfffffffffff2ea8f, 0xffffffffffffffff},
	10: {0x25376e107, 0xffffffffffc807b9, 0xffffffffffffffff},
	11: {0x17458dd923, 0xfffffffffe660980, 0xffffffffffffffff},
	12: {0xe8cffb3a80, 0xfffffffff410e669, 0xffffffffffffffff},
	13: {0x918202ed777, 0xffffffffcb073830, 0xffffffffffffffff},
	14: {0x5af276456617, 0xfffffffebbc715a1, 0xffffffffffffffff},
	15: {0x38d7c6e4da7c2, 0xfffffffd3920498b, 0xffffffffffffffff},
	16: {0x2386f23cdd979e, 0xffffffffb255c22b, 0xffffffffffffffff},
	17: {0x16345770bd7dbeb, 0xfffffffe69743eda, 0xffffffffffffffff},
	18: {0xde0b6b358b7c17d, 0xfffffffefe107b76, 0xffffffffffffffff},
	19: {0x8ac72301df807b56, 0xffffffffcac24a63, 0xffffffffffffffff},
}
