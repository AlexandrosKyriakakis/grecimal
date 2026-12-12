package grecimal

import (
	"math/bits"
	"runtime"
	"unsafe"
)

func Min(first Decimal, rest ...Decimal) Decimal {
	for _, v := range rest {
		if v.LessThan(first) {
			first = v
		}
	}
	return first
}

func Max(first Decimal, rest ...Decimal) Decimal {
	for _, v := range rest {
		if v.GreaterThan(first) {
			first = v
		}
	}
	return first
}

func Sum(first Decimal, rest ...Decimal) (Decimal, error) {
	switch len(rest) {
	case 0:
		return first, nil
	case 1:
		return first.Add(rest[0])
	}
	if useAVX512 || rest[1].Prec() == rest[0].Prec() {
		total := sum(uintptr(unsafe.Pointer(unsafe.SliceData(rest))), len(rest))
		runtime.KeepAlive(rest)
		if total.Prec() <= MaxPrec && !total.IsZero() {
			return first.Add(total)
		}
	}
	if !useAVX512 && len(rest) < 1<<31-1 {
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
		put(first)
		i := 0
		for ; i <= len(rest)-4; i += 4 {
			x := (*[4]Decimal)(rest[i:])
			put(x[0])
			put(x[1])
			put(x[2])
			put(x[3])
		}
		for ; i < len(rest); i++ {
			put(rest[i])
		}
		if mismatch == 0 {
			p := uint8(bits.Len32(seen) - 1)
			var lo, hi uint64
			for _, v := range bins[:p+1] {
				top, x := bits.Mul64(lo, 10)
				var c uint64
				lo, c = bits.Add64(x, uint64(v), 0)
				hi = hi*10 + top + uint64(v>>63) + c
			}
			if int64(hi) < 0 {
				lo, c := bits.Sub64(0, lo, 0)
				return decimal(lo, -hi-c, negative|uint32(p)), nil
			}
			return decimal(lo, hi, uint32(p)), nil
		}
	}
	total, flags := aggregate(first, rest)
	return total.result(flags)
}

func sum(ptr uintptr, n int) Decimal

func aggregate(first Decimal, rest []Decimal) (uint256, uint32) {
	p := first.Prec()
	for _, d := range rest {
		p = max(p, d.Prec())
	}
	var total uint256
	add := func(d Decimal) {
		a, b, t := d.scaled(p)
		mask := uint64(int64(int32(d.flags) >> 31))
		var c uint64
		total[0], c = bits.Add64(total[0], a^mask, mask&1)
		total[1], c = bits.Add64(total[1], b^mask, c)
		total[2], c = bits.Add64(total[2], t^mask, c)
		total[3] += mask + c
	}
	add(first)
	for _, d := range rest {
		add(d)
	}
	flags := uint32(p)
	if int64(total[3]) < 0 {
		flags |= negative
		var c uint64
		for i, x := range total {
			total[i], c = bits.Sub64(0, x, c)
		}
	}
	return total, flags
}

func (n uint256) times(v uint64) uint256 {
	var carry uint64
	for i, x := range n {
		h, l := bits.Mul64(x, v)
		l, c := bits.Add64(l, carry, 0)
		n[i], carry = l, h+c
	}
	return n
}

func (n uint256) averageAt(count uint64, p, places uint8) (uint256, uint256) {
	if places >= p {
		return n.times(divisors[places-p]), uint256{count}
	}
	h, l := bits.Mul64(count, divisors[p-places])
	return n, uint256{l, h}
}

func Avg(first Decimal, rest ...Decimal) (Decimal, error) {
	if total, err := Sum(first, rest...); err == nil {
		return total.Div(NewFromUint64(uint64(len(rest)) + 1))
	}
	return average(first, rest, false)
}

func AvgExact(first Decimal, rest ...Decimal) (Decimal, error) {
	return average(first, rest, true)
}

func average(first Decimal, rest []Decimal, exact bool) (Decimal, error) {
	total, flags := aggregate(first, rest)
	for p := MaxPrec; ; p-- {
		n, den := total.averageAt(uint64(len(rest))+1, uint8(flags), p)
		q, r, ok := n.quo(den)
		if ok {
			f := flags&negative | uint32(p)
			if exact {
				return exactResult(q, r, f)
			}
			return decimal(q.lo, q.hi, f), nil
		}
		if p == 0 {
			return Decimal{}, ErrOverflow
		}
	}
}

func AvgRound(first Decimal, places uint8, mode RoundingMode, rest ...Decimal) (Decimal, error) {
	if err := checkMode(places, mode); err != nil {
		return Decimal{}, err
	}
	total, flags := aggregate(first, rest)
	n, den := total.averageAt(uint64(len(rest))+1, uint8(flags), places)
	return n.rounded(den, flags&negative|uint32(places), mode)
}
