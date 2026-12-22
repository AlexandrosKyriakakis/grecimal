package grecimal

import "testing"

// A fast path that gives up changes no result, only the speed, so no other test can see it.
func TestFastPaths(t *testing.T) {
	const digits = "12345678912345678912345678912345"
	for n := 4; n <= len(digits); n++ {
		for point := max(n-1-maxPrec, 0); point < n-1; point++ { // 0 for none
			s := []byte(digits[:n])
			if point > 0 {
				s[point] = '.'
			}
			var v Decimal
			switch text := string(s); {
			case n <= 8:
				v = parseShort(text)
			case n <= 16:
				v = parseJoin(parseDots(text))
			default:
				v = parseOther(wideWords(text))
			}
			if uint8(v.flags) > MaxPrec {
				t.Errorf("the fast parser rejects %s", s)
			}
		}
	}
	for _, base := range []uint64{0, 1 << 40} {
		x := make([]Decimal, 512)
		for i := range x {
			x[i] = Decimal{lo: base + uint64(i), flags: 4}
		}
		if got, want := sum(x), (Decimal{lo: 512*base + 511*256, flags: 4}); got != want {
			t.Errorf("the summation kernel returns %+v, want %+v", got, want)
		}
	}
}
