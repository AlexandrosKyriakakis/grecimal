package grecimal

import "math/bits"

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
	if len(rest) >= 6 && len(rest) < 1<<31-1 && first.hi|rest[0].hi|rest[1].hi == 0 {
		raceRead(rest)
		var block Decimal
		if kernelAdds(rest) {
			block = sum(rest[:min(len(rest), sumSize())])
			if len(rest) <= sumSize() && !block.IsZero() {
				return first.Add(block)
			}
		}
		if len(rest) >= 12 {
			if total, err := sumBlocks(first, rest, block); err == nil {
				return total, nil
			}
		}
	}
	total, flags := aggregate(first, rest)
	return total.result(flags)
}

// sum adds 64-bit coefficients of one scale. It returns zero for a zero total and if it cannot add them.
//
//go:noescape
func sum(x []Decimal) Decimal

// sumSize returns the number of values to pass to the kernel at once. A block costs little when the
// kernel gives up on it. The AVX-512 kernel adds mixed scales itself and gets as many as column kernels.
func sumSize() int {
	if useAVX512 {
		return chunk
	}
	return 512
}

// kernelAdds predicts from two values whether the kernel can add x. The AVX-512 kernel also adds mixed
// scales, from 32 values on.
func kernelAdds(x []Decimal) bool {
	return len(x) > 1 && x[1].Prec() == x[0].Prec() || useAVX512 && len(x) >= 32
}

// sumBlocks adds 64-bit coefficients. A block of one scale goes through the kernel, any other into one
// int64 per scale. block is the kernel's result for the first one, or zero. The error says that a
// coefficient is too large for the int64 totals, not that the sum overflows.
//
// The AVX-512 kernel adds mixed scales only for coefficients below 2^32. Fewer than 2^31 of them stay
// below 2^63 * 10^19 < 2^127, so lo and hi cannot overflow.
func sumBlocks(first Decimal, rest []Decimal, block Decimal) (Decimal, error) {
	// n coefficients below 2^width cannot overflow an int64.
	n := len(rest)
	width := uint(bits.LeadingZeros64(uint64(n+1)) - 1)
	// Neighbours often share a scale, and an addition then waits for the store before it. Long lists
	// take turns on four sets.
	var bins [32]int64
	b1, b2, b3 := &bins, &bins, &bins
	if n >= 48 {
		var more [3][32]int64
		b1, b2, b3 = &more[0], &more[1], &more[2]
	}
	var low, high uint64
	var seen uint64
	put := func(bins *[32]int64, d *Decimal) {
		// Copies, because the compiler would load d again after the write to bins.
		lo, hi, flags := d.lo, d.hi, d.flags
		v := int64(lo)
		if int32(flags) < 0 {
			v = -v
		}
		bins[flags&31] += v
		low |= lo
		high |= hi
		seen |= 1 << (flags & 63) // 63 costs no instruction
	}
	wide := func() bool { return high|low>>(width&63) != 0 }
	put(&bins, &first)
	var lo, hi uint64
	var p uint8
	same := 0 // values in lo and hi, all of scale p
	for {
		x := rest[:min(len(rest), sumSize())]
		rest = rest[len(x):]
		if !block.IsZero() && (same == 0 || block.Prec() == p) {
			p, same = block.Prec(), same+len(x)
			lo, hi = accumulate(lo, hi, block)
		} else {
			i := 0
			for ; i <= len(x)-4; i += 4 {
				x := (*[4]Decimal)(x[i:])
				put(&bins, &x[0])
				put(b1, &x[1])
				put(b2, &x[2])
				put(b3, &x[3])
			}
			for ; i < len(x); i++ {
				put(&bins, &x[i])
			}
			if wide() {
				return Decimal{}, ErrOverflow
			}
		}
		if len(rest) == 0 {
			break
		}
		block = Decimal{}
		if kernelAdds(rest) {
			block = sum(rest[:min(len(rest), sumSize())])
		}
	}
	if same > 0 {
		total := signed(lo, hi, p)
		if wide() || total.hi != 0 || total.lo>>(width&63) >= uint64(same) {
			if same < n || total.IsZero() { // a zero would lose its scale
				return Decimal{}, ErrOverflow
			}
			return first.Add(total)
		}
		bins[p&31] += int64(lo)
		seen |= 1 << (p & 31)
	}
	p = uint8(bits.Len64(seen)-1) & 31
	lo, hi = 0, 0
	for i, v := range bins[:p+1] {
		if b1 != &bins {
			v += b1[i] + b2[i] + b3[i]
		}
		top, x := bits.Mul64(lo, 10)
		var c uint64
		lo, c = bits.Add64(x, uint64(v), 0)
		hi = hi*10 + top + uint64(v>>63) + c
	}
	return signed(lo, hi, p), nil
}

// aggregate sums exactly in 256-bit two's complement. Terms at the scale of the first one need no
// multiplication; a term with a greater scale first raises the running total to that scale.
func aggregate(first Decimal, rest []Decimal) (uint256, uint32) {
	p := uint8(first.flags)
	mask := uint64(int64(int32(first.flags) >> 31))
	lo, c := bits.Add64(first.lo^mask, mask&1, 0)
	mid, c := bits.Add64(first.hi^mask, 0, c)
	hi := mask + c
	i := 0
	for ; i < len(rest) && uint8(rest[i].flags) == p; i++ {
		d := &rest[i]
		mask := uint64(int64(int32(d.flags) >> 31))
		lo, c = bits.Add64(lo, d.lo^mask, mask&1)
		mid, c = bits.Add64(mid, d.hi^mask, c)
		hi += mask + c
	}
	if i < len(rest) && len(rest) <= 64 && hi == mid && rest[i].hi|rest[i].lo>>56 == 0 {
		if lo, hi, p, ok := sumSmall(lo, mid, p, rest[i:]); ok {
			return absolute(lo, hi, p)
		}
	}
	total := uint256{lo, mid, hi, uint64(int64(hi) >> 63)}
	for ; i < len(rest); i++ {
		d := &rest[i]
		k := p - uint8(d.flags)
		if int8(k) < 0 {
			total, p, k = total.times(divisors[-k&31]), uint8(d.flags), 0
		}
		factor := divisors[k&31]
		mask := uint64(int64(int32(d.flags) >> 31))
		h, a := bits.Mul64(d.lo, factor)
		t, b := bits.Mul64(d.hi, factor)
		b, c = bits.Add64(b, h, 0)
		t += c
		total.w0, c = bits.Add64(total.w0, a^mask, mask&1)
		total.w1, c = bits.Add64(total.w1, b^mask, c)
		total.w2, c = bits.Add64(total.w2, t^mask, c)
		total.w3 += mask + c
	}
	flags := uint32(p)
	if int64(total.w3) < 0 {
		flags |= negative
		total.w0, c = bits.Sub64(0, total.w0, 0)
		total.w1, c = bits.Sub64(0, total.w1, c)
		total.w2, c = bits.Sub64(0, total.w2, c)
		total.w3 = -total.w3 - c
	}
	return total, flags
}

// sumSmall adds up to 64 values to a two's complement total of scale p in 128 bits. It gives up unless the total
// fits int64 and every coefficient is below 2^56, because (2^63 + 64 * 2^56) * 10^19 is below 2^127.
func sumSmall(lo, hi uint64, p uint8, x []Decimal) (uint64, uint64, uint8, bool) {
	large := hi ^ uint64(int64(lo)>>63)
	for i := range x {
		d := &x[i]
		k := p - uint8(d.flags)
		if int8(k) < 0 {
			f := divisors[-k&31]
			h, l := bits.Mul64(lo, f)
			lo, hi, p, k = l, hi*f+h, uint8(d.flags), 0
		}
		h, l := bits.Mul64(d.lo, divisors[k&31])
		mask := uint64(int64(int32(d.flags) >> 31))
		var c uint64
		lo, c = bits.Add64(lo, l^mask, mask&1)
		hi, _ = bits.Add64(hi, h^mask, c)
		large |= d.hi | d.lo>>56
	}
	return lo, hi, p, large == 0
}

func absolute(lo, hi uint64, p uint8) (uint256, uint32) {
	d := signed(lo, hi, p)
	return uint256{w0: d.lo, w1: d.hi}, d.flags
}

func (n uint256) times(v uint64) uint256 {
	h0, w0 := bits.Mul64(n.w0, v)
	h1, w1 := bits.Mul64(n.w1, v)
	h2, w2 := bits.Mul64(n.w2, v)
	w1, c := bits.Add64(w1, h0, 0)
	w2, c = bits.Add64(w2, h1, c)
	return uint256{w0, w1, w2, n.w3*v + h2 + c}
}

func (n uint256) averageAt(count uint64, p, places uint8) (uint256, uint256) {
	if places >= p {
		return n.times(divisors[places-p]), uint256{w0: count}
	}
	h, l := bits.Mul64(count, divisors[p-places])
	return n, uint256{w0: l, w1: h}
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
	for p := MaxPrec; ; {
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
		p -= min(p, uint8(excess(n.w3, n.w2, Decimal{lo: den.w0, hi: den.w1})))
	}
}

func AvgRound(first Decimal, places uint8, mode RoundingMode, rest ...Decimal) (Decimal, error) {
	if err := checkMode(places, mode); err != nil {
		return Decimal{}, err
	}
	if total, err := Sum(first, rest...); err == nil {
		return total.DivRound(NewFromUint64(uint64(len(rest))+1), places, mode)
	}
	total, flags := aggregate(first, rest)
	n, den := total.averageAt(uint64(len(rest))+1, uint8(flags), places)
	return n.rounded(den, flags&negative|uint32(places), mode)
}
