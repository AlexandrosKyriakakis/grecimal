package grecimal

import (
	"math"
	"math/big"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// TestDrops checks in exact arithmetic what the divisions with drops rely on. Errors are in units of 2^-52 of the
// constant: a rounding adds at most 1/2, and 1 in a kernel that rounds toward zero.
func TestDrops(t *testing.T) {
	for k := 1; k <= maxPrec; k++ {
		c, d, few := &drops[k], float64(divisors[k]), k <= 12
		power := func(v float64, shift uint64) bool {
			n, accuracy := big.NewFloat(v).Int(nil)
			return accuracy == big.Exact && n.Cmp(new(big.Int).Lsh(ten[k], uint(shift))) == 0
		}
		off := func(v float64, shift int) float64 { // the error of v = 1/(d*2^shift)
			x := new(big.Float).SetPrec(200).SetFloat64(math.Ldexp(v, shift+52))
			e, _ := x.Mul(x, new(big.Float).SetInt(ten[k])).Sub(x, big.NewFloat(1<<52)).Float64()
			return e
		}
		a, b, last := int(c.a), int(c.b), off(c.last, 0)
		rest := max(4-off(c.down, 0), 1.5-off(c.low, 0))*2048 + 1 // of a quotient below 2^63 after its first digit
		coarse := off(c.i12, 12)
		for what, ok := range map[string]bool{
			"powers":          c.d == divisors[k] && power(c.e1, c.a+c.b) && power(c.e2, c.b) && power(float64(c.n2), c.b) && power(c.e12, 12),
			"inverses":        max(math.Abs(off(c.i1, a+b)), math.Abs(off(c.i2, b))) <= 0.5,
			"lower words":     a+b+k >= 64 && b+k >= 13, // 2^a*e2 and magic*n2 are multiples of 2^64
			"half":            !few || 2*c.half+1 == d,
			"second digit":    !few && b == 0 && a+k == 64 && (0.5+math.Ldexp(1, a-53))*d < min(d, 1<<63) || few && a == 51 && c.e2 >= 1<<50 && c.e2 < 1<<51,
			"first digit":     !few || off(c.down, 0) < -0x1p-11 && off(c.low, 0) <= -1.5 && rest*d < 1<<53,
			"last digit":      !few || last >= -0.25 && (rest+1)*d*(last+0.5) < 1<<52 && math.Abs(last)*(1<<51+d/2) < 1<<51,
			"coarse quotient": k > 11 || coarse > 1.5 && d*(2048+(coarse+0.5)*2048+0.5) < 1<<51,
		} {
			if !ok {
				t.Errorf("10^%d: %s: %+v", k, what, *c)
			}
		}
	}
}

// TestDropped compares Mul and Dot with exact integers where they drop digits. Most products are a multiple of 10^k or
// one away from it. In half of the columns, one product is next to the limit of Mul, on either side.
func TestDropped(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	var ok, bad, fits, not int
	for i := range 19_000 {
		k, n := i%19+1, 1+r.IntN(40)
		if i%16 == 0 {
			n += r.IntN(700)
		}
		d, p := divisors[k], 19-r.IntN(20-k)
		x, y := Column{make([]int64, n), uint8(p)}, Column{make([]int64, n), uint8(19 + k - p)}
		wide := r.IntN(64)
		for j := range n {
			a := wide
			if r.IntN(32) == 0 {
				a = r.IntN(64)
			}
			v, w := r.Int64()>>(63-a), r.Int64()>>max(a+2-bits.Len64(d), r.IntN(2)*r.IntN(64))
			switch r.IntN(4) {
			case 0:
				five := int64(d >> k)
				v, w = max(v&^(1<<k-1), 1<<k), max(w-w%five, five)
			case 1, 2:
				if v |= 1; v%5 == 0 {
					v += 2
				}
				u := uint64(w) - uint64(w)%d + new(big.Int).ModInverse(integer(v), ten[k]).Uint64()
				if u >= 1<<63 {
					u -= d
				}
				w = int64(u)
			}
			x.Coeffs[j], y.Coeffs[j] = v*int64(r.IntN(2)*2-1), w*int64(r.IntN(2)*2-1)
		}
		if k < 19 && r.IntN(2) == 0 {
			j, v, sign := r.IntN(n), d+r.Uint64N((1<<63-d)>>r.IntN(60)), r.IntN(2)
			limit := new(big.Int).Mul(ten[k], words(1<<63+uint64(sign)))
			w := limit.Div(limit.Sub(limit, one), words(v)).Int64() // the last factor within the limit
			x.Coeffs[j], y.Coeffs[j] = int64(v), (w+int64(r.IntN(2)))*int64(1-2*sign)
		}
		want, sum, over := make([]int64, n), new(big.Int), false
		for j := range n {
			q := new(big.Int).Mul(integer(x.Coeffs[j]), integer(y.Coeffs[j]))
			sum.Add(sum, q.Quo(q, ten[k]))
			want[j], over = q.Int64(), over || !q.IsInt64()
		}
		checkDot(t, x, y, sum, &ok, &bad)
		behind := []int64{1, 2, 3, 4, 5, 6, 7} // no kernel may write there
		xs, ys := append(slices.Clone(x.Coeffs), behind...), append(slices.Clone(y.Coeffs), behind...)
		dst := [][]int64{append(make([]int64, n), behind...), xs, ys}[r.IntN(3)]
		got, err := Column{xs[:n], x.Prec}.Mul(dst, Column{ys[:n], y.Prec})
		if over {
			if not++; err != ErrOverflow {
				t.Fatalf("Mul of %v and %v: %v, %v; want ErrOverflow", x, y, got, err)
			}
		} else if fits++; err != nil || got.Prec != 19 || !slices.Equal(got.Coeffs, want) || !slices.Equal(dst[n:], behind) {
			t.Fatalf("Mul of %v and %v: %v, %v; want %v", x, y, got, err, want)
		}
	}
	t.Logf("Mul: %d fit, %d do not. Dot: %d fit, %d do not", fits, not, ok, bad)
	if min(fits, not) < 3_000 {
		t.Error("too few columns on one side of the limit")
	}
}
