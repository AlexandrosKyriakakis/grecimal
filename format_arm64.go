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

var quads [10_000]uint32
var masks [48]uint64

func init() {
	for p := range masks {
		masks[p] = ^uint64(0) >> uint(8*max(0, p-16))
	}
	for i := range uint32(10_000) {
		quads[i] = 0x3030_3030 + i/1000 + (i/100%10)<<8 + (i/10%10)<<16 + (i%10)<<24
	}
}

func ascii8(x uint32) uint64 {
	return uint64(quads[x/10_000]) | uint64(quads[x%10_000])<<32
}

const base16 = 10_000_000_000_000_000
const zeros = 0x3030_3030_3030_3030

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

func (d Decimal) String() string {
	return d.text(shortText, Decimal.longText)
}

func (d Decimal) longText() string {
	return d.wideString()
}

func (d Decimal) text(small func(uint64, uint32) string, wide func(Decimal) string) string {
	if d.hi != 0 || d.Prec() > 8 || d.lo >= 100_000_000_000_000 {
		return wide(d)
	}
	return small(d.lo, d.flags)
}

func shortText(lo uint64, flags uint32) string {
	return unsafe.String(narrow(new([16]byte), lo, flags))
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

var digitReciprocals = [...]uint64{
	(1<<64)/(1_000_000_000_000>>12) + 1,
	(1<<64)/(100_000_000>>8) + 1,
	(1<<64)/10_000 + 1,
}

func narrow(buf *[16]byte, lo uint64, flags uint32) (*byte, uint8) {
	p := int(flags & 15)
	q1, _ := bits.Mul64(lo>>12, digitReciprocals[0])
	q2, _ := bits.Mul64(lo>>8, digitReciprocals[1])
	q3, _ := bits.Mul64(lo, digitReciprocals[2])
	q := func(x uint64) uint64 { return uint64(*(*uint32)(unsafe.Add(unsafe.Pointer(&quads), x*4))) }
	a := q(q1) | q(q2-q1*10_000)<<32
	b := q(q3-q2*10_000) | q(lo-q3*10_000)<<32
	start := bits.TrailingZeros64(a^zeros) / 8
	if lo < 100_000_000 {
		start = 8 + bits.TrailingZeros64(b^zeros)/8
	}
	point := 15 - p
	start = min(start, point) - 1
	tail := bits.LeadingZeros64(b^zeros) / 8
	end := 16 - tail
	if tail >= p {
		end = point
	}
	mask := masks[16+p]
	binary.LittleEndian.PutUint64(buf[:8], a>>8|b<<56)
	binary.LittleEndian.PutUint64(buf[8:], b&^mask|(b>>8)&mask)
	buf[point] = '.'
	buf[(start-1)&15] = '-'
	start -= int(flags >> 31)
	return &buf[start&15], uint8(end - start)
}

type appender func(Decimal, []byte) []byte

func (d Decimal) Append(dst []byte) []byte {
	return d.appendTo(dst, shortText, Decimal.appendWide)
}

func (d Decimal) appendTo(dst []byte, small func(uint64, uint32) string, wide appender) []byte {
	if d.lo >= 100_000_000_000_000 || d.hi != 0 || d.Prec() > 8 {
		return wide(d, dst)
	}
	return append(dst, small(d.lo, d.flags)...)
}

func (d Decimal) appendWide(dst []byte) []byte {
	t := format(d)
	return append(dst, t.buf[t.start:t.end]...)
}
