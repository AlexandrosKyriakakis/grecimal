//go:build !amd64.v4

package grecimal

import (
	"os"
	"testing"
)

type cpuModel struct {
	name                   string
	max, ext               uint32
	ecx1, ebx7, ecx7, ecx8 uint32
	xcr0                   uint32
	want                   bool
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

func TestDetectV4(t *testing.T) {
	const (
		c1 = 0x7ffafbff // Skylake-SP leaf 1 ECX
		b7 = 0xd39ffffb // Skylake-SP leaf 7 EBX: AVX2 BMI1 BMI2 AVX512 F DQ CD BW VL
		v2 = 1 << 6     // leaf 7 ECX: AVX512 VBMI2
		c8 = 0x121
	)
	models := []cpuModel{
		{"ice lake", 27, 0x80000008, c1, b7, v2, c8, 0x2e7, true},
		{"zen 5", 16, 0x80000028, 0x7eda320b | 1<<9 | 1<<0, 0xf1bf97a9, v2, 0x75c237ff, 0x2e7, true},
		{"skylake-sp: slow 512-bit multiplies", 22, 0x80000008, c1, b7, 0, c8, 0x2e7, false},
		{"haswell: AVX2 only", 13, 0x80000008, c1, 0x000037ab, 0, c8, 0x7, false},
		{"alder lake: AVX-512 fused off", 32, 0x80000008, c1, 0x239c27eb, 0, c8, 0x207, false},
		{"knights landing: no DQ BW VL", 13, 0x80000008, c1, 0x1c0d23ab, 0, c8, 0xe7, false},
		{"kernel without ZMM state", 27, 0x80000008, c1, b7, v2, c8, 0x7, false},
		{"kernel without opmask state", 27, 0x80000008, c1, b7, v2, c8, 0xc7, false},
		{"OSXSAVE off", 27, 0x80000008, c1 &^ (1 << 27), b7, v2, c8, 0xe7, false},
		{"no LAHF and SAHF", 27, 0x80000008, c1, b7, v2, 0x120, 0xe7, false},
		{"no LZCNT", 27, 0x80000008, c1, b7, v2, 0x101 &^ 0x20, 0xe7, false},
		{"max leaf 6", 6, 0x80000008, c1, b7, v2, c8, 0xe7, false},
		{"no extended leaf", 27, 0x80000000, c1, b7, v2, c8, 0xe7, false},
	}
	for _, m := range models {
		read := false
		got := detectV4(m.cpuid, func() uint32 {
			read = true
			if m.ecx1&(1<<27) == 0 {
				t.Errorf("%s: XGETBV without OSXSAVE is an illegal instruction", m.name)
			}
			return m.xcr0
		})
		if got != m.want {
			t.Errorf("%s: got %v want %v (xgetbv read: %v)", m.name, got, m.want, read)
		}
	}
	for bit := range 32 { // each required leaf 7 bit is necessary
		if m := models[0]; m.ebx7>>bit&1 == 1 {
			m.ebx7 &^= 1 << bit
			need := uint32(1<<3|1<<5|1<<8|1<<16|1<<17|1<<28|1<<30|1<<31)>>bit&1 == 1
			if got := detectV4(m.cpuid, func() uint32 { return m.xcr0 }); got == need {
				t.Errorf("leaf 7 EBX bit %d cleared: got %v", bit, got)
			}
		}
	}
	t.Logf("this machine: useAVX512=%v", useAVX512)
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
		Sum(d, d, d, d, d, d, d, d, d, d)
	case "sum64":
		sum64(x, 2)
	case "dot64":
		dot64(x, x, 4)
	case "add512":
		whole(x, x, x, addRows)
	case "sub512":
		whole(x, x, x, subRows)
	case "mul512":
		whole(x, x, x, mulRows)
	case "mix512":
		mixed(x, x, x, 10, 1, addRows)
	case "dot512":
		dotRows(x, x, 4)
	case "format32":
		_ = narrow.String()
	case "format48":
		_ = wide.String()
	case "parse":
		RequireFromString("123456789012345678901.123456789")
	}
	t.Fatal("no illegal instruction")
}
