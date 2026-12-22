//go:build !amd64.v4

package grecimal

import (
	"fmt"
	"os"
	"slices"
	"testing"
)

type cpuModel struct {
	name                   string
	max, ext               uint32
	ecx1, ebx7, ecx7, ecx8 uint32
	xcr0                   uint32
	want                   int
}

func (m cpuModel) cpuid(leaf, sub uint32) (a, b, c, d uint32) {
	switch leaf {
	case 0:
		return m.max, 0, 0, 0
	case 1:
		return 0, 0, m.ecx1, 0
	case 7:
		return 0, m.ebx7, m.ecx7, 0
	case 0x8000_0000:
		return m.ext, 0, 0, 0
	case 0x8000_0001:
		return 0, 0, m.ecx8, 0
	}
	panic("unexpected leaf")
}

func TestDetectLevel(t *testing.T) {
	const (
		c1 = 0x7ffafbff // Skylake-SP leaf 1 ECX
		b7 = 0xd39ffffb // Skylake-SP leaf 7 EBX: AVX2 BMI1 BMI2 AVX512 F DQ CD BW VL
		i7 = b7 | 1<<21 // Ice Lake adds AVX512 IFMA
		h7 = 0x000037ab // Haswell
		v2 = 1 << 6     // leaf 7 ECX: AVX512 VBMI2
		c8 = 0x121
	)
	models := []cpuModel{
		{"ice lake", 27, 0x80000008, c1, i7, v2, c8, 0x2e7, 4},
		{"zen 5", 16, 0x80000028, 0x7eda320b | 1<<9 | 1<<0, 0xf1bf97a9, v2, 0x75c237ff, 0x2e7, 4},
		{"skylake-sp: slow 512-bit multiplies", 22, 0x80000008, c1, b7, 0, c8, 0x2e7, 3},
		{"haswell: AVX2 only", 13, 0x80000008, c1, h7, 0, c8, 0x7, 3},
		{"alder lake: AVX-512 fused off", 32, 0x80000008, c1, 0x239c27eb, 0, c8, 0x207, 3},
		{"knights landing: no DQ BW VL", 13, 0x80000008, c1, 0x1c0d23ab, 0, c8, 0xe7, 3},
		{"kernel without ZMM state", 27, 0x80000008, c1, i7, v2, c8, 0x7, 3},
		{"kernel without opmask state", 27, 0x80000008, c1, i7, v2, c8, 0xc7, 3},
		{"kernel without YMM state", 13, 0x80000008, c1, h7, 0, c8, 0x3, 0},
		{"OSXSAVE off", 27, 0x80000008, c1 &^ (1 << 27), i7, v2, c8, 0xe7, 0},
		{"no FMA", 13, 0x80000008, c1 &^ (1 << 12), h7, 0, c8, 0x7, 0},
		{"no LAHF and SAHF", 27, 0x80000008, c1, i7, v2, 0x120, 0xe7, 0},
		{"no LZCNT", 27, 0x80000008, c1, i7, v2, 0x101 &^ 0x20, 0xe7, 0},
		{"max leaf 6", 6, 0x80000008, c1, i7, v2, c8, 0xe7, 0},
		{"no extended leaf", 27, 0x80000000, c1, i7, v2, c8, 0xe7, 0},
	}
	for _, m := range models {
		got := detectLevel(m.cpuid, func() uint32 {
			if m.ecx1&(1<<27) == 0 {
				t.Errorf("%s: XGETBV without OSXSAVE is an illegal instruction", m.name)
			}
			return m.xcr0
		})
		if got != m.want {
			t.Errorf("%s: got %d want %d", m.name, got, m.want)
		}
	}
	for bit := range 32 { // each required leaf 7 bit is necessary
		if m := models[0]; m.ebx7>>bit&1 == 1 {
			m.ebx7 &^= 1 << bit
			want := 4
			if uint32(1<<16|1<<17|1<<21|1<<28|1<<30|1<<31)>>bit&1 == 1 {
				want = 3
			} else if uint32(1<<3|1<<5|1<<8)>>bit&1 == 1 {
				want = 0
			}
			if got := detectLevel(m.cpuid, func() uint32 { return m.xcr0 }); got != want {
				t.Errorf("leaf 7 EBX bit %d cleared: got %d want %d", bit, got, want)
			}
		}
	}
	t.Logf("this machine: level %d, useAVX512=%v useAVX2=%v", cpuLevel, useAVX512, useAVX2)
}

// TestColumnTiers runs the column tests with the kernels of older CPUs.
func TestColumnTiers(t *testing.T) {
	defer func(a, b bool) { useAVX512, useAVX2 = a, b }(useAVX512, useAVX2)
	useAVX512 = false
	for _, useAVX2 = range []bool{false, cpuLevel >= 3} {
		t.Run(fmt.Sprintf("AVX2=%v", useAVX2), func(t *testing.T) {
			t.Run("Columns", TestColumns)
			t.Run("Overflow", TestColumnOverflow)
			t.Run("Totals", TestColumnTotals)
			t.Run("DotRounding", TestColumnDotRounding)
			t.Run("DotLarge", TestColumnDotLarge)
			t.Run("MulLimit", TestColumnMulLimit)
			t.Run("EveryRow", TestColumnEveryRow)
			t.Run("Dropped", TestDropped)
			t.Run("Aggregates", TestAggregates)
			t.Run("ParseText", TestParseText)
			t.Run("ShortText", TestShortText)
			t.Run("GuardPages", TestGuardPages)
		})
	}
}

// TestDroppedRows checks that the AVX2 kernels take rows close to their limits. To stop early would only cost time.
func TestDroppedRows(t *testing.T) {
	if cpuLevel < 3 {
		t.Skip("no AVX2")
	}
	x := slices.Repeat([]int64{1 << 51, 1 - 1<<51}, 4)
	for k := 1; k <= 12; k++ {
		c := &drops[k]
		if _, _, rows := dotFew256(x, slices.Repeat([]int64{int64(c.n2 - 2)}, 8), c); rows != 8 {
			t.Errorf("Dot, %d digits: %d rows", k, rows)
		}
		if y := slices.Repeat([]int64{int64(c.d<<12 - 1)}, 8); k < 12 && mulFew256(y, x, y, c) != 8 {
			t.Errorf("Mul, %d digits: it stops", k)
		}
	}
}

// TestForced runs one kernel with the flag forced on. On a CPU without AVX-512 it must die with SIGILL
// inside the gr4_ version, which shows that the bridge tests the flag and picks the right symbol.
func TestForced(t *testing.T) {
	name := os.Getenv("GRE_FORCE")
	if name == "" {
		t.Skip("set GRE_FORCE")
	}
	if useAVX512 {
		t.Skip("this CPU has AVX-512")
	}
	narrow, wide := RequireFromString("1234567.891234567"), Decimal{1<<64 - 1, 1<<64 - 1, 19} // 39 digits need format48
	useAVX512 = true
	x := make([]int64, 64)
	d := NewFromInt(12345)
	switch name {
	case "sum":
		sum(make([]Decimal, 64))
	case "sumMixed":
		Sum(d, d, d, d, d, d, d, d, d, d)
	case "sum64":
		sum64(x, 2)
	case "sumRust":
		sumRust(x, 2)
	case "dot64":
		dot64(x, x, 4)
	case "add512":
		add(&x[0], &x[0], &x[0], 64)
	case "sub512":
		sub(&x[0], &x[0], &x[0], 64)
	case "mul512":
		mul(&x[0], &x[0], &x[0], 64)
	case "mix512":
		mix(&x[0], &x[0], &x[0], 64, 1, 0)
	case "dot512":
		dot(&x[0], &x[0], 64)
	case "mulFew512":
		dropped(x, x, x, 31)
	case "mulMany512":
		dropped(x, x, x, 32)
	case "dotFew512":
		dotDropped(x, x, 31)
	case "dotMany512":
		dotDropped(x, x, 32)
	case "format32":
		_ = narrow.String()
	case "format48":
		_ = wide.String()
	}
	t.Fatal("no illegal instruction")
}
