package grecimal

import (
	"math/rand/v2"
	"runtime"
	"testing"
	"unsafe"
)

// The NEON kernel and the portable parser are separate implementations of one
// contract, and a Mac only ever runs the first. Compare them directly: same
// verdict, value and precision for every 17..32-byte body.
func TestWideParsersAgree(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	n, accepted := 0, 0
	check := func(b []byte) {
		n++
		s := string(b)
		k := parse(uintptr(unsafe.Pointer(unsafe.StringData(s))), len(s))
		runtime.KeepAlive(s)
		p := parseOther(wideWords(s))
		// parseDecimal sends any precision above 19 to the literal parser, so
		// that is the only verdict that matters.
		kr, pr := k.Prec() > MaxPrec, p.Prec() > MaxPrec
		if !kr {
			accepted++
		}
		if kr != pr || !kr && k != p {
			t.Fatalf("%q: kernel {%d %d %#x}, portable {%d %d %#x}", s, k.lo, k.hi, k.flags, p.lo, p.hi, p.flags)
		}
	}
	for l := 17; l <= 32; l++ {
		for dot := -1; dot < l; dot++ {
			for range 40 {
				b := make([]byte, l)
				for i := range b {
					b[i] = byte('0' + r.IntN(10))
				}
				if dot >= 0 {
					b[dot] = '.'
				}
				if b[l-1] == '0' {
					b[l-1] = '7'
				}
				check(b)
				i := r.IntN(l)
				old := b[i]
				for v := range 256 {
					b[i] = byte(v)
					check(b)
				}
				b[i] = old
			}
		}
	}
	t.Logf("%d bodies, %d accepted", n, accepted)
}
