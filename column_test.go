package grecimal

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

// TestColumns compares every column operation with exact integers at all pairs of precisions. The results fit int64,
// and the destination is a new slice or one of the inputs.
func TestColumns(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for i := range 4000 {
		p, q, n := i%20, i/20%20, r.IntN(80)
		if i%499 == 0 {
			n += chunk // more than one kernel call
		}
		finest, dropped := max(p, q), ten[max(p+q-19, 0)]
		draw := func(width int) []int64 {
			v := make([]int64, n)
			for i := range v {
				v[i] = r.Int64() >> (63 - width)
				switch r.IntN(8) {
				case 0:
					v[i] = 1<<width - 1
				case 1, 2, 3:
					v[i] = ^v[i]
				}
			}
			return v
		}
		rows := func(op string, f func(Column, []int64, Column) (Column, error), xs, ys []int64, prec int, want func(x, y *big.Int) *big.Int) {
			x, y := Column{slices.Clone(xs), uint8(p)}, Column{slices.Clone(ys), uint8(q)}
			dst := [...][]int64{make([]int64, n+1), x.Coeffs, y.Coeffs}[r.IntN(3)]
			got, err := f(x, dst, y)
			if err != nil || int(got.Prec) != prec || len(got.Coeffs) != n || n > 0 && &got.Coeffs[0] != &dst[0] {
				t.Fatalf("Column.%s of %d rows at %d and %d: %d rows at %d, %v", op, n, p, q, len(got.Coeffs), got.Prec, err)
			}
			for i, v := range got.Coeffs {
				if w := want(integer(xs[i]), integer(ys[i])); !w.IsInt64() || w.Int64() != v {
					t.Fatalf("Column.%s, row %d of %d: %d at %d and %d at %d: got %d, want %v", op, i, n, xs[i], p, ys[i], q, v, w)
				}
			}
		}
		a, b := ten[finest-p], ten[finest-q]
		if left, right := 62-a.BitLen(), 62-b.BitLen(); min(left, right) >= 0 {
			rows("Add", Column.Add, draw(left), draw(right), finest, func(x, y *big.Int) *big.Int { return x.Add(x.Mul(x, a), y.Mul(y, b)) })
			rows("Sub", Column.Sub, draw(left), draw(right), finest, func(x, y *big.Int) *big.Int { return x.Sub(x.Mul(x, a), y.Mul(y, b)) })
		}
		both := min(62+dropped.BitLen(), 126)
		left := max(both-63, r.IntN(64))
		rows("Mul", Column.Mul, draw(left), draw(both-left), min(p+q, 19), func(x, y *big.Int) *big.Int { return x.Quo(x.Mul(x, y), dropped) })

		x, y := Column{draw(63 - r.IntN(2)*32), uint8(p)}, Column{draw(63 - r.IntN(2)*32), uint8(q)}
		sum, dot := new(big.Int), new(big.Int)
		for i, v := range x.Coeffs {
			sum.Add(sum, integer(v))
			product := new(big.Int).Mul(integer(v), integer(y.Coeffs[i]))
			dot.Add(dot, product.Quo(product, dropped))
		}
		want, _ := bigSigned(sum, p).canonical()
		if got, err := x.Sum(); got != want || err != nil {
			t.Fatalf("Column.Sum of %v at %d: got %+v %v, want %+v", x.Coeffs, p, got, err, want)
		}
		want, werr := bigSigned(dot, min(p+q, 19)).canonical()
		if got, err := x.Dot(y); got != want || err != werr {
			t.Fatalf("Column.Dot of %v at %d and %v at %d: got %+v %v, want %+v %v", x.Coeffs, p, y.Coeffs, q, got, err, want, werr)
		}
	}
}
