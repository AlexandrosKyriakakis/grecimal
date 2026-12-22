//go:build !amd64.v4

package grecimal

import (
	"os"
	"strings"
)

func cpuid(leaf, sub uint32) (a, b, c, d uint32)
func xgetbv() uint32

// useAVX512 selects the kernels of vector_linux_amd64.syso. They need every x86-64-v4 feature and an
// operating system that saves the opmask and ZMM registers, the conditions the Go runtime checks for GOAMD64=v4.
// CPUs before Ice Lake and Zen 4 lower their clock for 512-bit multiplications and keep the baseline kernels.
// GODEBUG=cpu.avx512f=off, the switch of the Go runtime, turns the kernels off.
var useAVX512 = !strings.Contains(os.Getenv("GODEBUG"), "cpu.avx512f=off") && detectV4(cpuid, xgetbv)

func detectV4(cpuid func(leaf, sub uint32) (a, b, c, d uint32), xgetbv func() uint32) bool {
	const (
		// SSE3 SSSE3 FMA CMPXCHG16B SSE4.1 SSE4.2 MOVBE POPCNT OSXSAVE AVX F16C
		leaf1 = 1<<0 | 1<<9 | 1<<12 | 1<<13 | 1<<19 | 1<<20 | 1<<22 | 1<<23 | 1<<27 | 1<<28 | 1<<29
		// BMI1 AVX2 BMI2 AVX512F AVX512DQ AVX512CD AVX512BW AVX512VL
		leaf7 = 1<<3 | 1<<5 | 1<<8 | 1<<16 | 1<<17 | 1<<28 | 1<<30 | 1<<31
		vbmi2 = 1 << 6      // new in Ice Lake and Zen 4
		ext   = 1<<0 | 1<<5 // LAHF and SAHF, LZCNT
		// XMM YMM opmask ZMM0-15 upper halves ZMM16-31
		state = 1<<1 | 1<<2 | 1<<5 | 1<<6 | 1<<7
	)
	if max, _, _, _ := cpuid(0, 0); max < 7 {
		return false
	}
	if _, _, c, _ := cpuid(1, 0); c&leaf1 != leaf1 {
		return false
	}
	if _, b, c, _ := cpuid(7, 0); b&leaf7 != leaf7 || c&vbmi2 == 0 {
		return false
	}
	if max, _, _, _ := cpuid(0x8000_0000, 0); max < 0x8000_0001 {
		return false
	}
	if _, _, c, _ := cpuid(0x8000_0001, 0); c&ext != ext {
		return false
	}
	return xgetbv()&state == state
}
