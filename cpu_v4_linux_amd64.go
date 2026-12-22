//go:build amd64.v4

package grecimal

const useAVX512, useAVX2 = true, true

func cpuid(leaf, sub uint32) (a, b, c, d uint32)

// hasIFMA is false on Skylake and Cascade Lake, which run GOAMD64=v4 builds, too.
var hasIFMA = func() bool { _, b, _, _ := cpuid(7, 0); return b>>21&1 == 1 }()
