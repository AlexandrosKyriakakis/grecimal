//go:build !linux

package grecimal

const useAVX512, hasIFMA, useAVX2 = false, false, false
