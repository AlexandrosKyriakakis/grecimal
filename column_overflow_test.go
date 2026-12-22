package grecimal

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

// TestColumnOverflow compares every Column method with math/big on coefficients of all sizes, many of them
// next to the limits. dst is a new slice, one of the inputs or both.
func TestColumnOverflow(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	coefficient := func(size int) int64 {
		v := int64(r.Uint64() >> 1 >> (63 - size))
		switch r.IntN(8) {
		case 0:
			v = 1<<size - 1
		case 1:
			v = -1 << size
		}
		if r.IntN(2) == 0 && v != -1<<63 {
			v = -v
		}
		return v
	}
	var ok, bad [4]int
	for range 60_000 {
		n := r.IntN(70)
		p, q := r.IntN(20), r.IntN(20)
		if r.IntN(3) == 0 {
			q = p
		}
		sx, sy := r.IntN(64), r.IntN(64)
		if r.IntN(2) == 0 { // products and shifted sums next to int64
			sy = min(max(63-sx+max(p+q-19, 0)*10/3+r.IntN(3)-1, 0), 63)
		}
		x, y := Column{make([]int64, n), uint8(p)}, Column{make([]int64, n), uint8(q)}
		change := r.IntN(4) == 0
		for i := range n {
			x.Coeffs[i], y.Coeffs[i] = coefficient(sx), coefficient(sy)
			if n > 1 && r.IntN(4) != 0 { // mostly one large row, so that one row decides
				x.Coeffs[i] >>= min(r.IntN(8), sx)
			}
			if change && r.IntN(16) == 0 { // a kernel for small y must notice
				x.Coeffs[i], y.Coeffs[i] = y.Coeffs[i], x.Coeffs[i]
			}
		}
		same := r.IntN(8) == 0
		if same {
			q, y = p, x
		}
		finest, a, b, dropped := max(p, q), ten[max(q-p, 0)], ten[max(p-q, 0)], ten[max(p+q-19, 0)]
		total, want, fits := new(big.Int), [3][]*big.Int{}, [3]bool{true, true, true}
		for i := range n {
			v, w := integer(x.Coeffs[i]), integer(y.Coeffs[i])
			product := new(big.Int).Mul(v, w)
			total.Add(total, product.Quo(product, dropped))
			v.Mul(v, a)
			w.Mul(w, b)
			for op, z := range []*big.Int{new(big.Int).Add(v, w), new(big.Int).Sub(v, w), product} {
				want[op] = append(want[op], z)
				fits[op] = fits[op] && z.IsInt64()
			}
		}
		for op, f := range []func(Column, []int64, Column) (Column, error){Column.Add, Column.Sub, Column.Mul} {
			xs, ys := slices.Clone(x.Coeffs), slices.Clone(y.Coeffs)
			dst, place := make([]int64, 0, n+r.IntN(3)), r.IntN(4)
			switch {
			case same && place < 2:
				ys, dst = xs, xs
			case place == 0:
				dst = xs
			case place == 1:
				dst = ys
			}
			got, err := f(Column{xs, uint8(p)}, dst, Column{ys, uint8(q)})
			if place != 0 && !(same && place == 1) && !slices.Equal(xs, x.Coeffs) || place != 1 && !(same && place == 0) && !slices.Equal(ys, y.Coeffs) {
				t.Fatalf("operation %d on %v and %v changed an input that is not its destination", op, x, y)
			}
			if !fits[op] {
				if bad[op]++; err != ErrOverflow || got.Coeffs != nil || got.Prec != 0 {
					t.Fatalf("operation %d on %v and %v: %v, %v; want ErrOverflow", op, x, y, got, err)
				}
				continue
			}
			prec := finest
			if op == 2 {
				prec = min(p+q, 19)
			}
			if ok[op]++; err != nil || int(got.Prec) != prec || len(got.Coeffs) != n || n > 0 && &got.Coeffs[0] != &dst[:1][0] {
				t.Fatalf("operation %d on %v and %v: %v, %v", op, x, y, got, err)
			}
			for i, v := range got.Coeffs {
				if want[op][i].Int64() != v {
					t.Fatalf("operation %d on %v and %v, row %d: %d, want %s", op, x, y, i, v, want[op][i])
				}
			}
			for _, v := range dst[n:cap(dst)] {
				if v != 0 {
					t.Fatalf("operation %d on %d rows wrote behind them", op, n)
				}
			}
		}
		checkDot(t, x, y, total, &ok[3], &bad[3])
	}
	t.Logf("add, sub, mul, dot: %v fit, %v overflow", ok, bad)
	if slices.Min(ok[:]) < 5_000 || slices.Min(bad[:3]) < 5_000 {
		t.Error("too few cases on one side of the limit")
	}
}

func checkDot(t *testing.T, x, y Column, sum *big.Int, ok, bad *int) {
	t.Helper()
	want, werr := bigSigned(sum, int(min(x.Prec+y.Prec, 19))).canonical()
	if werr == nil {
		*ok++
	} else {
		*bad++
	}
	if got, err := x.Dot(y); got != want || err != werr {
		t.Fatalf("Dot of %d rows at %d and %d places: %+v, %v; want %+v, %v", len(x.Coeffs), x.Prec, y.Prec, got, err, want, werr)
	}
}

// TestColumnTotals checks Sum, Dot and Mul with values around 2^51 and 2^55, totals around 2^127 and 2^128, and columns
// longer than one kernel call. All rows are equal, so no lane of a register can hide the error of another one.
func TestColumnTotals(t *testing.T) {
	var ok, bad int
	for _, n := range []int{1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 31, 32, 33, 64, 65, 128, 129, chunk - 1, chunk, chunk + 1, 2*chunk + 7} {
		for _, v := range [][2]int64{
			{-1 << 63, -1 << 63}, {-1 << 63, 1<<63 - 1}, {1<<63 - 1, 1<<63 - 1}, {1 << 62, 1 << 62},
			{1 << 56, 1 << 56}, {1<<56 - 1, 1 << 56}, {1 << 56, -1 << 55}, {1 << 63 / 3, 1<<56 + 1}, {-5, 3}, {0, 7},
			{1<<51 - 1, 1<<51 - 1}, {1<<55 - 1, 1<<55 - 1}, {-1 << 55, -1 << 55}, {1 << 55, 1 << 55}, {-1<<55 - 1, 1<<55 - 1}, {-1 << 55, 1<<55 - 1},
			{1 << 51, 10 << 47}, {1 << 50, 10 << 47}, {1 << 50, 1e13}, // the largest digits in dotDropped
			{1 << 62, -2}, {1<<62 + 1, -2}, {1<<62 + 1, 2}, // products next to -2^63 and 2^63
			{-1 << 31, -1 << 31}, {1518500249, 1518500249}, {1518500250, -1518500250}, // 4 products next to 2^63
		} {
			for _, p := range [][2]uint8{{0, 0}, {9, 10}, {19, 1}, {19, 13}, {19, 19}} {
				x, y := Column{make([]int64, n), p[0]}, Column{make([]int64, n), p[1]}
				one := new(big.Int).Mul(integer(v[0]), integer(v[1]))
				one.Quo(one, ten[max(int(p[0]+p[1])-19, 0)])
				for i := range n {
					x.Coeffs[i], y.Coeffs[i] = v[0], v[1]
				}
				want, _ := bigSigned(new(big.Int).Mul(integer(v[0]), integer(int64(n))), int(p[0])).canonical()
				if got, err := x.Sum(); got != want || err != nil {
					t.Fatalf("Sum of %d times %d at %d places: %+v, %v; want %+v", n, v[0], p[0], got, err, want)
				}
				if got, err := x.Mul(make([]int64, n), y); one.IsInt64() != (err == nil) || err == nil && (slices.Min(got.Coeffs) != one.Int64() || slices.Max(got.Coeffs) != one.Int64()) {
					t.Fatalf("Mul of %d rows of %d and %d at %d and %d places: %v, %v; want %s", n, v[0], v[1], p[0], p[1], got, err, one)
				}
				checkDot(t, x, y, new(big.Int).Mul(one, integer(int64(n))), &ok, &bad)
				x.Coeffs[0], y.Coeffs[0] = 0, 0 // kernels may choose their way by the first row
				checkDot(t, x, y, new(big.Int).Mul(one, integer(int64(n-1))), &ok, &bad)
				if v[0] != -1<<63 {
					for i := range n / 2 { // cancels to zero or one product
						x.Coeffs[n-1-i] = -v[0]
					}
					checkDot(t, x, y, new(big.Int).Mul(one, integer(int64(n-1-n/2*2))), &ok, &bad)
				}
			}
		}
	}
	t.Logf("%d totals fit, %d do not", ok, bad)
	if ok < 100 || bad < 50 {
		t.Error("too few cases on one side of the limit")
	}
}

// TestColumnDotRounding misleads kernels that add rounded products: by two huge ones 8 rows or a multiple of that
// apart that cancel, and by products below 2^108 with alternating signs whose rounding errors have the same sign. In
// the last columns, one block of small products takes a total from 2^127 - 2^64 + 1 past 2^127.
func TestColumnDotRounding(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	var ok, bad int
	check := func(x, y []int64) {
		t.Helper()
		sum := new(big.Int)
		for i, v := range x {
			sum.Add(sum, new(big.Int).Mul(integer(v), integer(y[i])))
		}
		checkDot(t, Column{x, 0}, Column{y, 0}, sum, &ok, &bad)
	}
	for n := 9; n <= 72; n++ {
		for i := range n - 8 {
			x, y := make([]int64, n), make([]int64, n)
			for k := range n {
				x[k], y[k] = r.Int64()>>20, r.Int64()>>20
			}
			j := i + 8*(1+r.IntN((n-i-1)/8))
			x[i], y[i], x[j], y[j] = 1<<63-1, 1<<63-1, 1<<63-1, 1-1<<63
			check(x, y)
		}
	}
	for n := 8; n <= 512; n *= 2 {
		x, y := make([]int64, n), make([]int64, n)
		for i := range n {
			sign, most := int64(1-i/8%2*2), int64(0)
			for range 200 {
				v, w := int64(1<<54+r.IntN(1<<40)), int64(1<<54-1<<44-r.IntN(1<<40))
				if i < 8 || i >= n-8 {
					w /= 2 // from the middle of a sum's range to one end, whichever row is first
				}
				rounded := (int64(float64(v))*int64(float64(w)) + 1<<55) &^ (1<<56 - 1)
				if e := (rounded - v*w) * sign; e > most {
					most, x[i], y[i] = e, v, w*sign
				}
			}
		}
		check(x, y)
	}
	for _, small := range [][][2]int64{{{1 << 32, 1 << 32}}, {{8191 << 20, 1 << 31}, {1 << 50, 1}, {1 << 50, 1}}} {
		x, y := make([]int64, 40), make([]int64, 40)
		x[0], y[0], x[1], y[1] = -1<<63, -1<<63, 1<<63-1, 1<<63-1
		for i, v := range small {
			x[8+i], y[8+i] = v[0], v[1]
		}
		check(x, y)
	}
}

// TestColumnDotLarge puts a large product into every row of a column of small ones, alone and with a later row that
// cancels it. The AVX-512 kernel must then leave its loop for small products, in any of its blocks of 512 rows.
func TestColumnDotLarge(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	var ok, bad int
	for _, n := range []int{16, 40, 1100} {
		x, y, sum := Column{make([]int64, n), 2}, Column{make([]int64, n), 2}, new(big.Int)
		set := func(i int, v, w int64) (int64, int64) {
			a, b := x.Coeffs[i], y.Coeffs[i]
			sum.Sub(sum, new(big.Int).Mul(integer(a), integer(b))).Add(sum, new(big.Int).Mul(integer(v), integer(w)))
			x.Coeffs[i], y.Coeffs[i] = v, w
			return a, b
		}
		for i := range n {
			set(i, r.Int64()>>23, r.Int64()>>23)
		}
		for i := range n {
			for _, v := range []int64{1 << 46, 1<<52 - 1, 1 << 55, 1<<63 - 1} {
				a, b := set(i, v, -v)
				checkDot(t, x, y, sum, &ok, &bad)
				if j := i + 32; j < n { // the same lane of the same register
					c, d := set(j, v, v)
					checkDot(t, x, y, sum, &ok, &bad)
					set(j, c, d)
				}
				set(i, a, b)
			}
		}
	}
}

// TestColumnBlocks puts a few values next to the limits of int32 into long columns that fit int32. Kernels for
// int32 must leave every block with a larger value to the exact kernels, also if dst is one of the inputs.
func TestColumnBlocks(t *testing.T) {
	r, limits := rand.New(rand.NewPCG(3, 4)), []int64{1<<31 - 1, 1 << 31, -1 << 31, -1<<31 - 1}
	var ok, bad int
	for range 2000 {
		n, p, q := 1000+r.IntN(1400), r.IntN(10), r.IntN(10)
		x, y, total := make([]int64, n), make([]int64, n), new(big.Int)
		for i := range n {
			x[i], y[i] = int64(int32(r.Uint32())), int64(int32(r.Uint32()))
		}
		for range r.IntN(4) {
			i, v, w := r.IntN(n-2), limits[r.IntN(4)], limits[r.IntN(4)]
			x[i], y[i], x[i^2], y[i^2] = v, w, v, w // Dot adds these products first: 2^63 for -2^31
		}
		for i, v := range x {
			total.Add(total, integer(v*y[i]))
		}
		checkDot(t, Column{x, uint8(p)}, Column{y, uint8(q)}, total, &ok, &bad)
		a, b := int64(divisors[max(q-p, 0)]), int64(divisors[max(p-q, 0)])
		for op, f := range []func(Column, []int64, Column) (Column, error){Column.Add, Column.Sub, Column.Mul} {
			xs, ys := slices.Clone(x), slices.Clone(y)
			got, err := f(Column{xs, uint8(p)}, [][]int64{make([]int64, n), xs, ys}[r.IntN(3)], Column{ys, uint8(q)})
			if err != nil {
				t.Fatalf("operation %d on %d rows at %d and %d: %v", op, n, p, q, err)
			}
			for i, v := range got.Coeffs {
				if want := []int64{x[i]*a + y[i]*b, x[i]*a - y[i]*b, x[i] * y[i]}[op]; v != want {
					t.Fatalf("operation %d on %d and %d at %d and %d, row %d of %d: %d, want %d", op, x[i], y[i], p, q, i, n, v, want)
				}
			}
		}
	}
}

// TestColumnInPlace has a row with a product that does not fit int64 and a sum that does. The rows before it must
// not be computed again, because dst is x.
func TestColumnInPlace(t *testing.T) {
	for n := range 600 {
		x, y, want := make([]int64, n+1), make([]int64, n+1), make([]int64, n+1)
		for i := range x {
			x[i], y[i], want[i] = int64(i), 7, int64(i)*10+7
		}
		row := n * 5 / 7
		x[row], y[row], want[row] = 1<<63/10+1, -10, 1<<63-8
		if got, err := (Column{x, 3}).Add(x, Column{y, 4}); err != nil || !slices.Equal(got.Coeffs, want) {
			t.Fatalf("row %d of %d: %v, %v", row, n+1, got, err)
		}
	}
}

// TestColumnMulLimit covers products of exactly +-2^63 after dropping k digits.
func TestColumnMulLimit(t *testing.T) {
	for k := range uint8(19) {
		d := int64(divisors[k])
		for _, tc := range []struct {
			x, y int64
			ok   bool
		}{{-1 << 63, d, true}, {-1 << 63, -d, false}, {-1 << 63, 1 - d, true}, {1<<63 - 1, d, true}, {1<<63 - 1, -d, true}} {
			x, y := Column{[]int64{1, tc.x}, 19}, Column{[]int64{1, tc.y}, k}
			got, err := x.Mul(make([]int64, 2), y)
			want := new(big.Int).Mul(integer(tc.x), integer(tc.y))
			want.Quo(want, integer(d))
			if tc.ok != (err == nil) || err != nil && err != ErrOverflow || err == nil && got.Coeffs[1] != want.Int64() {
				t.Errorf("%d * %d without %d digits: %v, %v; want %s", tc.x, tc.y, k, got.Coeffs, err, want)
			}
		}
	}
}

// TestColumnEveryRow puts the only overflow in each row in turn, so no vector lane or tail can miss it.
func TestColumnEveryRow(t *testing.T) {
	const most, least = 1<<63 - 1, -1 << 63
	for n := range 69 {
		if n == 68 {
			n = 1100 // for kernels that take long columns only
		}
		for row := range n {
			for _, tc := range []struct {
				f       func(Column, []int64, Column) (Column, error)
				a, b    int64 // overflow
				c, d    int64 // the largest or smallest result that fits
				p, q    uint8
				largest int64
			}{
				{Column.Add, most, 1, most - 1, 1, 3, 3, most},
				{Column.Add, least, -1, least + 1, -1, 3, 3, least},
				{Column.Sub, least, 1, least + 1, 1, 3, 3, least},
				{Column.Sub, 0, least, -1, least, 3, 3, most},
				{Column.Add, most/10 + 1, 0, most / 10, 7, 3, 4, most},
				{Column.Sub, 0, least/10 - 1, 7, least / 10, 4, 3, most},
				{Column.Add, most / 10, 8, most / 10, 7, 3, 4, most},
				{Column.Sub, most / 10, -8, most / 10, -7, 3, 4, most},
				{Column.Sub, most, -1, most - 10, -1, 4, 3, most},
				{Column.Add, 1, most, -1, most, 3, 4, most - 10},
				{Column.Sub, 1, least, -1, least, 3, 4, most - 9},
				{Column.Sub, least, 1, least, -1, 4, 3, least + 10},
				{Column.Add, 1, 0, 1, least, 0, 19, 1e19 - 1<<63}, // 10^19 does not fit int64
				{Column.Sub, 0, 1, least, -1, 19, 0, 1e19 - 1<<63},
				{Column.Mul, 1 << 32, 1 << 31, 1 << 32, -1 << 31, 3, 3, least},
				{Column.Mul, least, -1, least, 1, 3, 3, least},
				{Column.Mul, 89547301328687144, 103, 89547301328687143, 103, 3, 3, most - 78}, // 2^63 + 24 rounds to 2^63 - 1024
				{Column.Add, -1392688886889162329, least + 1, 1392688886889162329, least + 1, 3, 4, 10*1392688886889162329 + least + 1},
				{Column.Mul, most, 10, most, 9, 19, 1, most/10*9 + 6},
			} {
				xs, ys, dst := make([]int64, n+1)[1:], make([]int64, n), make([]int64, n+1)[1:] // not aligned to 16 bytes
				xs[row], ys[row] = tc.a, tc.b
				if got, err := tc.f(Column{xs, tc.p}, dst, Column{ys, tc.q}); tc.q != 1 && err != ErrOverflow {
					t.Fatalf("row %d of %d, %d and %d: %v, %v; want ErrOverflow", row, n, tc.a, tc.b, got, err)
				}
				xs[row], ys[row] = tc.c, tc.d
				for i := range dst {
					dst[i] = 5 // stays if a kernel leaves the row out
				}
				got, err := tc.f(Column{xs, tc.p}, dst, Column{ys, tc.q})
				if err != nil {
					t.Fatalf("row %d of %d, %d and %d: %v", row, n, tc.c, tc.d, err)
				}
				for i, v := range got.Coeffs {
					if want := map[bool]int64{true: tc.largest}[i == row]; v != want {
						t.Fatalf("row %d of %d, %d and %d: row %d is %d, want %d", row, n, tc.c, tc.d, i, v, want)
					}
				}
			}
		}
	}
}

// TestColumnErrors covers arguments without a result. A shorter y must fail even if its slice has the
// capacity for more rows.
func TestColumnErrors(t *testing.T) {
	rows := func(n int) []int64 { return make([]int64, n) }
	backing := rows(100)
	for i := range backing {
		backing[i] = int64(i)
	}
	for _, tc := range []struct {
		name string
		x, y Column
		dst  []int64
		want error
	}{
		{"shorter y", Column{rows(40), 2}, Column{backing[:39], 2}, rows(40), ErrLengthMismatch},
		{"longer y", Column{rows(40), 2}, Column{backing[:41], 2}, rows(41), ErrLengthMismatch},
		{"no y", Column{rows(1), 2}, Column{nil, 2}, rows(1), ErrLengthMismatch},
		{"no x", Column{nil, 2}, Column{rows(1), 2}, rows(1), ErrLengthMismatch},
		{"precision of x", Column{rows(40), 20}, Column{rows(40), 2}, rows(40), ErrPrecOutOfRange},
		{"precision of y", Column{rows(40), 2}, Column{rows(40), 255}, rows(40), ErrPrecOutOfRange},
		{"precisions that add up to 2", Column{rows(40), 129}, Column{rows(40), 129}, rows(40), ErrPrecOutOfRange},
		{"precision without rows", Column{nil, 20}, Column{nil, 0}, nil, ErrPrecOutOfRange},
		{"short dst", Column{rows(40), 2}, Column{rows(40), 2}, backing[:39:39], ErrLengthMismatch},
		{"no dst", Column{rows(40), 2}, Column{rows(40), 2}, nil, ErrLengthMismatch},
		{"no rows", Column{nil, 2}, Column{rows(0), 2}, nil, nil},
		{"dst with capacity alone", Column{rows(40), 2}, Column{rows(40), 2}, make([]int64, 0, 40), nil},
	} {
		for op, f := range []func(Column, []int64, Column) (Column, error){Column.Add, Column.Sub, Column.Mul} {
			if got, err := f(tc.x, tc.dst, tc.y); err != tc.want || err != nil && (got.Coeffs != nil || got.Prec != 0) || len(got.Coeffs) != map[bool]int{true: len(tc.x.Coeffs)}[err == nil] {
				t.Errorf("%s, operation %d: %v, %v; want %v", tc.name, op, got, err, tc.want)
			}
		}
		want := tc.want
		if len(tc.x.Coeffs) == len(tc.y.Coeffs) && want == ErrLengthMismatch { // Dot has no destination
			want = nil
		}
		if got, err := tc.x.Dot(tc.y); err != want || got != (Decimal{}) {
			t.Errorf("%s, Dot: %v, %v; want %v", tc.name, got, err, want)
		}
	}
	for i, v := range backing {
		if v != int64(i) {
			t.Fatalf("row %d of another slice changed to %d", i, v)
		}
	}
	for _, p := range []uint8{20, 31, 32, 51, 128, 255} {
		for _, n := range []int{0, 1, 40, chunk + 1} {
			if got, err := (Column{rows(n), p}).Sum(); err != ErrPrecOutOfRange || got != (Decimal{}) {
				t.Errorf("Sum of %d rows at precision %d: %v, %v", n, p, got, err)
			}
		}
	}
}
