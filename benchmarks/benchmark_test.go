package benchmarks

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"testing"

	"github.com/AlexandrosKyriakakis/grecimal"
	z "github.com/AlexandrosKyriakakis/zerodecimal"
	u "github.com/quagmt/udecimal"
)

var (
	gOut    [256]grecimal.Decimal
	zOut    [256]z.Decimal
	uOut    [256]u.Decimal
	cmpOut  [256]int
	textOut [256]string
)

func each(n int, run func(uint8)) {
	for i := range n {
		run(uint8(i))
	}
}

func BenchmarkDecimal(b *testing.B) {
	for _, tc := range []struct{ name, x, y string }{
		{"same", "12345.%03d9", "87.%03d3"},
		{"mixed", "172.2534%03d5", "0.%02d5"},
		{"wide", "-123456789.123456789012345%03d9", "-98765.432109876543210%03d6"},
	} {
		var x, y [256]grecimal.Decimal
		var zx, zy [256]z.Decimal
		var ux, uy [256]u.Decimal
		var texts [256]string
		for i := range x {
			a, c := fmt.Sprintf(tc.x, (i*37+513)%1000), fmt.Sprintf(tc.y, (i*31+41)%99)
			texts[i] = a
			x[i], y[i] = grecimal.RequireFromString(a), grecimal.RequireFromString(c)
			zx[i], zy[i] = z.RequireFromString(a), z.RequireFromString(c)
			ux[i], uy[i] = u.MustParse(a), u.MustParse(c)
		}
		b.Run(tc.name+"/Add/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { gOut[i], _ = x[i].Add(y[i]) }) })
		b.Run(tc.name+"/Add/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { zOut[i], _ = zx[i].Add(zy[i]) }) })
		b.Run(tc.name+"/Add/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { uOut[i] = ux[i].Add(uy[i]) }) })

		b.Run(tc.name+"/Sub/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { gOut[i], _ = x[i].Sub(y[i]) }) })
		b.Run(tc.name+"/Sub/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { zOut[i], _ = zx[i].Sub(zy[i]) }) })
		b.Run(tc.name+"/Sub/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { uOut[i] = ux[i].Sub(uy[i]) }) })

		b.Run(tc.name+"/Mul/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { gOut[i], _ = x[i].Mul(y[i]) }) })
		b.Run(tc.name+"/Mul/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { zOut[i], _ = zx[i].Mul(zy[i]) }) })
		b.Run(tc.name+"/Mul/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { uOut[i] = ux[i].Mul(uy[i]) }) })

		b.Run(tc.name+"/Div/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { gOut[i], _ = x[i].Div(y[i]) }) })
		b.Run(tc.name+"/Div/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { zOut[i], _ = zx[i].Div(zy[i]) }) })
		b.Run(tc.name+"/Div/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { uOut[i], _ = ux[i].Div(uy[i]) }) })

		b.Run(tc.name+"/Mod/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { gOut[i], _ = x[i].Mod(y[i]) }) })
		b.Run(tc.name+"/Mod/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { zOut[i], _ = zx[i].Mod(zy[i]) }) })
		b.Run(tc.name+"/Mod/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { uOut[i], _ = ux[i].Mod(uy[i]) }) })

		b.Run(tc.name+"/Cmp/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { cmpOut[i] = x[i].Cmp(y[i]) }) })
		b.Run(tc.name+"/Cmp/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { cmpOut[i] = zx[i].Cmp(zy[i]) }) })
		b.Run(tc.name+"/Cmp/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { cmpOut[i] = ux[i].Cmp(uy[i]) }) })

		b.Run(tc.name+"/RoundBank/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { gOut[i] = x[i].RoundBank(2) }) })
		b.Run(tc.name+"/RoundBank/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { zOut[i] = zx[i].RoundBank(2) }) })
		b.Run(tc.name+"/RoundBank/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { uOut[i] = ux[i].RoundBank(2) }) })

		b.Run(tc.name+"/Truncate/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { gOut[i] = x[i].Truncate(2) }) })
		b.Run(tc.name+"/Truncate/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { zOut[i] = zx[i].Truncate(2) }) })
		b.Run(tc.name+"/Truncate/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { uOut[i] = ux[i].Trunc(2) }) })

		b.Run(tc.name+"/Parse/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { gOut[i], _ = grecimal.NewFromString(texts[i]) }) })
		b.Run(tc.name+"/Parse/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { zOut[i], _ = z.NewFromString(texts[i]) }) })
		b.Run(tc.name+"/Parse/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { uOut[i], _ = u.Parse(texts[i]) }) })

		b.Run(tc.name+"/String/grecimal", func(b *testing.B) { each(b.N, func(i uint8) { textOut[i] = x[i].String() }) })
		b.Run(tc.name+"/String/zerodecimal", func(b *testing.B) { each(b.N, func(i uint8) { textOut[i] = zx[i].String() }) })
		b.Run(tc.name+"/String/udecimal", func(b *testing.B) { each(b.N, func(i uint8) { textOut[i] = ux[i].String() }) })
	}
}

func BenchmarkSum(b *testing.B) {
	for _, tc := range []struct {
		name   string
		values []string
	}{
		{"same", []string{"1245.38", "-50.71", "762.17", "-236.86"}},
		{"mixed", []string{"1245.38", "-50.716932", "762.1", "-236.865"}},
	} {
		const n = 4096
		xs := make([]grecimal.Decimal, n)
		zs := make([]z.Decimal, n)
		us := make([]u.Decimal, n)
		for i := range xs {
			s := tc.values[i%len(tc.values)]
			xs[i], zs[i], us[i] = grecimal.RequireFromString(s), z.RequireFromString(s), u.MustParse(s)
		}
		b.Run(tc.name+"/grecimal", func(b *testing.B) {
			for b.Loop() {
				grecimal.Sum(xs[0], xs[1:]...)
			}
		})
		b.Run(tc.name+"/zerodecimal", func(b *testing.B) {
			for b.Loop() {
				z.Sum(zs[0], zs[1:]...)
			}
		})
		b.Run(tc.name+"/udecimal", func(b *testing.B) {
			for b.Loop() {
				total := us[0]
				for _, x := range us[1:] {
					total = total.Add(x)
				}
			}
		})
	}
}

func BenchmarkColumn(b *testing.B) {
	const n = 4096
	x, y := grecimal.Column{Coeffs: make([]int64, n), Prec: 4}, grecimal.Column{Coeffs: make([]int64, n), Prec: 4}
	dst := make([]int64, n) // on the heap, so its alignment does not depend on a stack frame
	zx, zy := make([]z.Decimal, n), make([]z.Decimal, n)
	ux, uy := make([]u.Decimal, n), make([]u.Decimal, n)
	for i := range n {
		a, c := int64(126531028+17*i), int64(i%373*51-8300)
		x.Coeffs[i], y.Coeffs[i] = a, c
		zx[i], zy[i] = z.MustNew(a, -4), z.MustNew(c, -4)
		ux[i], uy[i] = u.MustFromInt64(a, 4), u.MustFromInt64(c, 4)
	}
	b.Run("Sum/grecimal", func(b *testing.B) {
		for b.Loop() {
			x.Sum()
		}
	})
	b.Run("Sum/zerodecimal", func(b *testing.B) {
		for b.Loop() {
			z.Sum(zx[0], zx[1:]...)
		}
	})
	b.Run("Sum/udecimal", func(b *testing.B) {
		for b.Loop() {
			s := ux[0]
			for _, v := range ux[1:] {
				s = s.Add(v)
			}
		}
	})
	b.Run("Add/grecimal", func(b *testing.B) {
		for b.Loop() {
			x.Add(dst, y)
		}
	})
	b.Run("Add/zerodecimal", func(b *testing.B) {
		dst := make([]z.Decimal, n)
		for b.Loop() {
			for i := range n {
				dst[i], _ = zx[i].Add(zy[i])
			}
		}
	})
	b.Run("Add/udecimal", func(b *testing.B) {
		dst := make([]u.Decimal, n)
		for b.Loop() {
			for i := range n {
				dst[i] = ux[i].Add(uy[i])
			}
		}
	})
	b.Run("Sub/grecimal", func(b *testing.B) {
		for b.Loop() {
			x.Sub(dst, y)
		}
	})
	b.Run("Sub/zerodecimal", func(b *testing.B) {
		dst := make([]z.Decimal, n)
		for b.Loop() {
			for i := range n {
				dst[i], _ = zx[i].Sub(zy[i])
			}
		}
	})
	b.Run("Sub/udecimal", func(b *testing.B) {
		dst := make([]u.Decimal, n)
		for b.Loop() {
			for i := range n {
				dst[i] = ux[i].Sub(uy[i])
			}
		}
	})
	b.Run("Mul/grecimal", func(b *testing.B) {
		for b.Loop() {
			x.Mul(dst, y)
		}
	})
	b.Run("Mul/zerodecimal", func(b *testing.B) {
		dst := make([]z.Decimal, n)
		for b.Loop() {
			for i := range n {
				dst[i], _ = zx[i].Mul(zy[i])
			}
		}
	})
	b.Run("Mul/udecimal", func(b *testing.B) {
		dst := make([]u.Decimal, n)
		for b.Loop() {
			for i := range n {
				dst[i] = ux[i].Mul(uy[i])
			}
		}
	})
	b.Run("Dot/grecimal", func(b *testing.B) {
		for b.Loop() {
			x.Dot(y)
		}
	})
	b.Run("Dot/zerodecimal", func(b *testing.B) {
		for b.Loop() {
			var sum z.Decimal
			for i := range n {
				product, _ := zx[i].Mul(zy[i])
				sum, _ = sum.Add(product)
			}
		}
	})
	b.Run("Dot/udecimal", func(b *testing.B) {
		for b.Loop() {
			var sum u.Decimal
			for i := range n {
				sum = sum.Add(ux[i].Mul(uy[i]))
			}
		}
	})
}

func BenchmarkAddChain(b *testing.B) {
	for _, tc := range []struct {
		name string
		prec uint8
	}{{"same", 8}, {"mixed", 3}} {
		var x [256]grecimal.Decimal
		var zx [256]z.Decimal
		var ux [256]u.Decimal
		for i := range x {
			v := int64(131 + (i*31)%257)
			x[i] = grecimal.MustNew(v, -int32(tc.prec))
			zx[i] = z.MustNew(v, -int32(tc.prec))
			ux[i] = u.MustFromInt64(v, tc.prec)
		}
		b.Run(tc.name+"/grecimal", func(b *testing.B) {
			sum := grecimal.MustNew(126531028, -8)
			for i := range b.N {
				sum, _ = sum.Add(x[uint8(i)])
			}
			runtime.KeepAlive(sum)
		})
		b.Run(tc.name+"/zerodecimal", func(b *testing.B) {
			sum := z.MustNew(126531028, -8)
			for i := range b.N {
				sum, _ = sum.Add(zx[uint8(i)])
			}
			runtime.KeepAlive(sum)
		})
		b.Run(tc.name+"/udecimal", func(b *testing.B) {
			sum := u.MustFromInt64(126531028, 8)
			for i := range b.N {
				sum = sum.Add(ux[uint8(i)])
			}
			runtime.KeepAlive(sum)
		})
	}
}

var (
	variedG    [4096]grecimal.Decimal
	variedZ    [4096]z.Decimal
	variedU    [4096]u.Decimal
	variedCmp  [4096]int
	variedText [4096]string
)

func eachVaried(n int, run func(int)) {
	for i := range n {
		run(i & 4095)
	}
}

func BenchmarkVaried(b *testing.B) {
	var x, y [4096]grecimal.Decimal
	var zx, zy [4096]z.Decimal
	var ux, uy [4096]u.Decimal
	var texts [4096]string
	r := rand.New(rand.NewPCG(1234, 5678))
	operand := func(limit int64) (grecimal.Decimal, z.Decimal, u.Decimal) {
		n := r.Int64N(limit) + 1
		if r.Uint32()&1 == 1 {
			n = -n
		}
		p := uint8(2 + r.Uint32N(7))
		return grecimal.MustNew(n, -int32(p)), z.MustNew(n, -int32(p)), u.MustFromInt64(n, p)
	}
	for i := range x {
		x[i], zx[i], ux[i] = operand(100_000_000_000)
		y[i], zy[i], uy[i] = operand(1_000_000_000)
		texts[i] = zx[i].StringFixed(x[i].Prec())
	}
	b.Run("Add/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedG[i], _ = x[i].Add(y[i]) }) })
	b.Run("Add/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedZ[i], _ = zx[i].Add(zy[i]) }) })
	b.Run("Add/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedU[i] = ux[i].Add(uy[i]) }) })

	b.Run("Sub/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedG[i], _ = x[i].Sub(y[i]) }) })
	b.Run("Sub/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedZ[i], _ = zx[i].Sub(zy[i]) }) })
	b.Run("Sub/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedU[i] = ux[i].Sub(uy[i]) }) })

	b.Run("Mul/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedG[i], _ = x[i].Mul(y[i]) }) })
	b.Run("Mul/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedZ[i], _ = zx[i].Mul(zy[i]) }) })
	b.Run("Mul/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedU[i] = ux[i].Mul(uy[i]) }) })

	b.Run("Div/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedG[i], _ = x[i].Div(y[i]) }) })
	b.Run("Div/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedZ[i], _ = zx[i].Div(zy[i]) }) })
	b.Run("Div/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedU[i], _ = ux[i].Div(uy[i]) }) })

	b.Run("Mod/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedG[i], _ = x[i].Mod(y[i]) }) })
	b.Run("Mod/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedZ[i], _ = zx[i].Mod(zy[i]) }) })
	b.Run("Mod/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedU[i], _ = ux[i].Mod(uy[i]) }) })

	b.Run("Cmp/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedCmp[i] = x[i].Cmp(y[i]) }) })
	b.Run("Cmp/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedCmp[i] = zx[i].Cmp(zy[i]) }) })
	b.Run("Cmp/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedCmp[i] = ux[i].Cmp(uy[i]) }) })

	b.Run("RoundBank/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedG[i] = x[i].RoundBank(2) }) })
	b.Run("RoundBank/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedZ[i] = zx[i].RoundBank(2) }) })
	b.Run("RoundBank/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedU[i] = ux[i].RoundBank(2) }) })

	b.Run("Truncate/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedG[i] = x[i].Truncate(2) }) })
	b.Run("Truncate/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedZ[i] = zx[i].Truncate(2) }) })
	b.Run("Truncate/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedU[i] = ux[i].Trunc(2) }) })

	b.Run("Parse/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedG[i], _ = grecimal.NewFromString(texts[i]) }) })
	b.Run("Parse/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedZ[i], _ = z.NewFromString(texts[i]) }) })
	b.Run("Parse/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedU[i], _ = u.Parse(texts[i]) }) })

	b.Run("String/grecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedText[i] = x[i].String() }) })
	b.Run("String/zerodecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedText[i] = zx[i].String() }) })
	b.Run("String/udecimal", func(b *testing.B) { eachVaried(b.N, func(i int) { variedText[i] = ux[i].String() }) })
}
