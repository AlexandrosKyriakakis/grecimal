//go:build !amd64.v4

package grecimal

import (
	"os"
	"strings"
)

func cpuid(leaf, sub uint32) (a, b, c, d uint32)
func xgetbv() uint32

// useAVX512 selects the kernels of column_avx512_amd64.s and vector_linux_amd64.syso. They need AVX512 IFMA and what
// the Go runtime checks for GOAMD64=v4: every x86-64-v4 feature and an operating system that saves the opmask and
// ZMM registers. CPUs before Ice Lake and Zen 4 lower their clock for 512-bit multiplications and do without them.
// useAVX2 needs the same for x86-64-v3 and the YMM registers: Haswell, Zen and later.
// Of the switches of the Go runtime, GODEBUG=cpu.avx512f=off and cpu.avx2=off turn the kernels off, each its own.
var (
	cpuLevel  = detectLevel(cpuid, xgetbv)
	useAVX512 = cpuLevel >= 4 && !strings.Contains(os.Getenv("GODEBUG"), "cpu.avx512f=off")
	useAVX2   = cpuLevel >= 3 && !strings.Contains(os.Getenv("GODEBUG"), "cpu.avx2=off")
)

const hasIFMA = true // level 4 requires it

func detectLevel(cpuid func(leaf, sub uint32) (a, b, c, d uint32), xgetbv func() uint32) int {
	const (
		// SSE3 SSSE3 FMA CMPXCHG16B SSE4.1 SSE4.2 MOVBE POPCNT OSXSAVE AVX F16C
		leaf1 = 1<<0 | 1<<9 | 1<<12 | 1<<13 | 1<<19 | 1<<20 | 1<<22 | 1<<23 | 1<<27 | 1<<28 | 1<<29
		// BMI1 AVX2 BMI2
		leaf7 = 1<<3 | 1<<5 | 1<<8
		// AVX512F AVX512DQ AVX512_IFMA AVX512CD AVX512BW AVX512VL
		avx512 = 1<<16 | 1<<17 | 1<<21 | 1<<28 | 1<<30 | 1<<31
		vbmi2  = 1 << 6             // new in Ice Lake and Zen 4
		ext    = 1<<0 | 1<<5        // LAHF and SAHF, LZCNT
		ymm    = 1<<1 | 1<<2        // the state of XMM and YMM
		zmm    = 1<<5 | 1<<6 | 1<<7 // of the opmask, the upper halves of ZMM0-15 and ZMM16-31
	)
	if max, _, _, _ := cpuid(0, 0); max < 7 {
		return 0
	}
	if _, _, c, _ := cpuid(1, 0); c&leaf1 != leaf1 {
		return 0
	}
	_, b, c7, _ := cpuid(7, 0)
	if b&leaf7 != leaf7 {
		return 0
	}
	if max, _, _, _ := cpuid(0x8000_0000, 0); max < 0x8000_0001 {
		return 0
	}
	if _, _, c, _ := cpuid(0x8000_0001, 0); c&ext != ext {
		return 0
	}
	state := xgetbv()
	if state&ymm != ymm {
		return 0
	}
	if b&avx512 != avx512 || c7&vbmi2 == 0 || state&zmm != zmm {
		return 3
	}
	return 4
}
