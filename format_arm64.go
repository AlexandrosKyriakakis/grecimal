package grecimal

import (
	"encoding/binary"
	"math/bits"
	"unsafe"
)

type text struct {
	start, end uint8
	buf        [46]byte
}

func format(d Decimal) text

func ascii8(x uint32) uint64 {
	return uint64(quads[x/10_000]) | uint64(quads[x%10_000])<<32
}

func padding(a, b uint64) int {
	if a == zeros {
		return 8 + bits.TrailingZeros64(b^zeros)/8
	}
	return bits.TrailingZeros64(a^zeros) / 8
}

func (d Decimal) finish(buf []byte, start, end int) string {
	if d.IsNegative() {
		start--
		buf[start] = '-'
	}
	return unsafe.String(&buf[start], end-start)
}

func (d Decimal) longText() string {
	return d.wideString()
}

func (d Decimal) split16() (uint64, uint64) {
	q, _ := bits.Mul64(d.hi<<20|d.lo>>44, (1<<108)/base16)
	r := d.lo - q*base16
	if r >= base16 {
		q++
		r -= base16
	}
	return q, r
}

func (d Decimal) wideString() string {
	if d.isDigit() {
		return d.digitText()
	}
	var full *[48]byte
	var buf *[32]byte
	var high uint64
	if d.hi < 1e30>>64 {
		buf = new([32]byte)
	} else {
		full = new([48]byte)
		buf = (*[32]byte)(full[16:])
		const top = base16 * base16
		const topHi, topLo = top >> 64, top & (1<<64 - 1)
		if d.hi >= topHi {
			high, _ = bits.Mul64(d.hi, (1<<128)/top)
			a, b := bits.Mul64(high, topLo)
			lo, c := bits.Sub64(d.lo, b, 0)
			hi := d.hi - high*topHi - a - c
			x, c := bits.Sub64(lo, topLo, 0)
			y, c := bits.Sub64(hi, topHi, c)
			if c == 0 {
				high++
				lo, hi = x, y
			}
			d.lo, d.hi = lo, hi
		}
	}
	mid, low := d.split16()
	a, b := ascii8(uint32(mid/100_000_000)), ascii8(uint32(mid%100_000_000))
	c, e := ascii8(uint32(low/100_000_000)), ascii8(uint32(low%100_000_000))
	p := int(d.Prec())

	start := padding(a, b)
	if a|b == zeros {
		start += padding(c, e)
	}
	point := 31 - p
	start = min(start-1, point-1)
	end := 32 - bits.LeadingZeros64(e^zeros)/8
	if e == zeros {
		end -= bits.LeadingZeros64(c^zeros) / 8
		if c == zeros {
			end -= bits.LeadingZeros64(b^zeros) / 8
		}
	}
	if end <= point+1 {
		end = point
	}
	u := masks[p&31:]
	mask := func(x, y uint64, m uint64) uint64 {
		return x&^m | (x>>8|y<<56)&m
	}

	binary.LittleEndian.PutUint64(buf[:], a>>8|b<<56)
	binary.LittleEndian.PutUint64(buf[8:], mask(b, c, u[0]))
	binary.LittleEndian.PutUint64(buf[16:], mask(c, e, u[8]))
	binary.LittleEndian.PutUint64(buf[24:], mask(e, 0, u[16]))
	buf[point] = '.'
	if full != nil {
		full[15] = byte(a)
		start += 16
		end += 16
		if high != 0 {
			w := ascii8(uint32(high))
			binary.LittleEndian.PutUint64(full[7:], w)
			start = 7 + bits.TrailingZeros64(w^zeros)/8
		}
		return d.finish(full[:], start, end)
	}

	return d.finish(buf[:], start, end)
}

func (d Decimal) appendWide(dst []byte) []byte {
	t := format(d)
	return append(dst, t.buf[t.start:t.end]...)
}
