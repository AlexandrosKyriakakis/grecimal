package grecimal

import (
	"math/big"
	"math/bits"
	"testing"
)

// TestDivisionTiers divides as the processors on the other side of fastDiv do.
func TestDivisionTiers(t *testing.T) {
	defer func(fast bool) { fastDiv = fast }(fastDiv)
	fastDiv = !fastDiv
	t.Run("Contract", TestContract)
	t.Run("FastPaths", TestFastPaths)
}

func roundSlow(d Decimal, k, mode uint8) Decimal { return roundWide(d, uint8(d.flags)-k, mode) }

func checkTable(t *testing.T, k int, p *power) {
	q := &productPowers[k]
	_, hi, lo := threeWords(new(big.Int).Div(pow(2, 192), new(big.Int).Lsh(pow(10, k), uint(p.left))))
	if p.odd != p.value>>k || p.half != p.value/2 || q.hi != hi || q.lo != lo || q.odd != p.odd ||
		q.left != p.left || q.right != p.right-1 || int(q.shift) != bits.Len64(p.odd)-1 {
		t.Fatalf("powers[%d] = %+v, productPowers = %+v", k, *p, *q)
	}
	inverseError(t, k, p.m5, uint(p.shift))
	inverseError(t, k, q.m5, uint(q.shift))
}

func checkBounds(t *testing.T, k int, p *power, d, rest *big.Int) {
	s := uint(p.shift)
	e := inverseError(t, k, p.m5, s)
	holds(t, "correction", k, new(big.Int).Rsh(rest, uint(k)), e, s)
	r := new(big.Int).Add(words(^uint64(0)), words(p.half)) // trunc64, round64 and Column.Mul
	holds(t, "one word", k, r.Rsh(r, uint(k)), e, s)
	q := &productPowers[k]
	r.Mul(d, big.NewInt(6)).Rsh(r, uint(k))
	holds(t, "reduceProduct", k, r, inverseError(t, k, q.m5, uint(q.shift)), uint(q.shift))
}

// Largest estimate error of reduceProduct: 192-bit product with a top word below 10^k.
var worstProduct = [32][3]uint64{
	1:  {0x9, 0xffffffffffffffdf, 0xffffffffffffffef},
	2:  {0x63, 0xffffffffffffffff, 0xfffffffffffff77f},
	3:  {0x3e7, 0xfffffffffffe23ff, 0xffffffffffff5bff},
	4:  {0x270f, 0xffffffffffdebfff, 0xffffffffffc83fff},
	5:  {0x1869f, 0xffffffffed0fffff, 0xfffffffff0ebffff},
	6:  {0xf423f, 0xffffffff98dfffff, 0xfffffffe2a6fffff},
	7:  {0x98967f, 0xffffff6e23ffffff, 0xffffff9185ffffff},
	8:  {0x5f5e0ff, 0xffffe9e257ffffff, 0xffffd69b17ffffff},
	9:  {0x3b9ac9ff, 0xfffcb7113fffffff, 0xfffbf389bfffffff},
	10: {0x2540be3ff, 0xfebb7653ffffffff, 0xff9e7ee7ffffffff},
	11: {0x174876e7ff, 0xdea2ddbfffffffff, 0xb013699fffffffff},
	12: {0xe8d4a50ffd, 0xc92b65ffffffffff, 0x6026d3ffffffffff},
	13: {0x9184e729e89, 0x60793fffffffffa7, 0x708fcfffffffffff},
	14: {0x5af31079b05b, 0x2322ffffffffb68c, 0x6d8affffffffffff},
	15: {0x38d7ea4c0b11a, 0xd7fbfffffffe014c, 0x992fffffffffffff},
	16: {0x2386f26fb5202f, 0x9c3fffffff954273, 0x5cbfffffffffffff},
	17: {0x16345785d13d987, 0x5dfffffffb076195, 0x87ffffffffffffff},
	18: {0xde0b6b396e025b3, 0x6fffffffff315796, 0x5fffffffffffffff},
	19: {0x8ac72301df807b56, 0xffffffffcac24a63, 0xffffffffffffffff},
}
