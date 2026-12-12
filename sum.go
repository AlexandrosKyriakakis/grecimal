package grecimal

import "math/bits"

func signedTotal(lo, hi uint64, neg bool, p uint8) Decimal {
	if neg {
		var c uint64
		lo, c = bits.Sub64(0, lo, 0)
		hi = -hi - c
	}
	return NewFromHiLo(neg, hi, lo, p)
}

func Sum(xs []Decimal) Decimal {
	if len(xs) == 0 {
		return Decimal{}
	}
	p := xs[0].Prec()
	if len(xs) == 1 {
		return xs[0]
	}
	if useAVX512 || xs[1].Prec() == p {
		if total := sum(xs); total.Prec() <= MaxPrec {
			return total
		}
	}
	if !useAVX512 && len(xs) < 1<<31 {
		var bins [32]int64
		var mismatch uint64
		var seen uint32
		put := func(d Decimal) {
			v := int64(d.lo)
			if int32(d.flags) < 0 {
				v = -v
			}
			bins[d.flags&31] += v
			mismatch |= d.hi | d.lo>>32
			seen |= 1 << (d.flags & 31)
		}
		i := 0
		for ; i <= len(xs)-4; i += 4 {
			x := (*[4]Decimal)(xs[i:])
			put(x[0])
			put(x[1])
			put(x[2])
			put(x[3])
		}
		for ; i < len(xs); i++ {
			put(xs[i])
		}
		if mismatch == 0 {
			p = uint8(bits.Len32(seen) - 1)
			var lo, hi uint64
			for _, v := range bins[:p+1] {
				top, x := bits.Mul64(lo, 10)
				var c uint64
				lo, c = bits.Add64(x, uint64(v), 0)
				hi = hi*10 + top + uint64(v>>63) + c
			}
			return signedTotal(lo, hi, int64(hi) < 0, p)
		}
	}
	return sumWide(xs)
}

func sumWide(xs []Decimal) Decimal {
	var p uint8
	for _, d := range xs {
		p = max(p, d.Prec())
	}
	var lo, hi, top, c uint64
	for _, d := range xs {
		a, b, t := d.scaled(p)
		if int32(d.flags) < 0 {
			lo, c = bits.Sub64(lo, a, 0)
			hi, c = bits.Sub64(hi, b, c)
			top -= t + c
		} else {
			lo, c = bits.Add64(lo, a, 0)
			hi, c = bits.Add64(hi, b, c)
			top += t + c
		}
	}
	return signedTotal(lo, hi, int64(top) < 0, p)
}

func sum(xs []Decimal) Decimal
