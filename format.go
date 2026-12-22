package grecimal

import (
	"encoding/binary"
	"math/bits"
	"unsafe"
)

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

const base16 = 10_000_000_000_000_000

func (d Decimal) String() string {
	return d.text(shortText, Decimal.longText)
}

// text passes a coefficient below 10 to wide, where the check for a digit slows down fewer values.
func (d Decimal) text(small func(uint64, uint32) string, wide func(Decimal) string) string {
	if d.hi != 0 || d.Prec() > 8 || d.lo-10 >= 100_000_000_000_000-10 {
		return wide(d)
	}
	return small(d.lo, d.flags)
}

func (d Decimal) isDigit() bool { return d.hi == 0 && d.lo < 10 && d.Prec() <= 8 }

// digitText returns a single digit from static storage, as strconv.Itoa does.
func (d Decimal) digitText() string {
	if d.flags == 0 {
		return "0123456789"[d.lo : d.lo+1]
	}
	return shortText(d.lo, d.flags)
}

func shortText(lo uint64, flags uint32) string {
	return unsafe.String(narrow(new([16]byte), lo, flags, 0))
}

var digitReciprocals = [...]uint64{
	(1<<64)/(1_000_000_000_000>>12) + 1,
	(1<<64)/(100_000_000>>8) + 1,
	(1<<64)/10_000 + 1,
}

const fixedWidth = 1 << 63 // for narrow: a last digit that is not 0, so trailing zeros stay

func narrow(buf *[16]byte, lo uint64, flags uint32, last uint64) (*byte, uint8) {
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
	tail := bits.LeadingZeros64(b^zeros|last) / 8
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

func (d Decimal) AppendText(b []byte) ([]byte, error) { return d.Append(b), nil }

// fixedNarrow reports the coefficient and flags of d rounded to places when narrow can print them.
func (d Decimal) fixedNarrow(places uint8) (uint64, uint32, bool) {
	d = d.Round(places)
	h, l := bits.Mul64(d.lo, divisors[(places-d.Prec())&31])
	return l, d.flags&negative | uint32(places), d.hi|h == 0 && l < 100_000_000_000_000
}

func (d Decimal) AppendFixed(b []byte, places uint8) []byte {
	if places <= 8 && d.hi == 0 {
		if l, flags, ok := d.fixedNarrow(places); ok {
			var buf [16]byte
			p, n := narrow(&buf, l, flags, fixedWidth)
			return append(b, unsafe.Slice(p, n)...)
		}
	}
	return d.appendPadded(b, places)
}

func (d Decimal) appendPadded(b []byte, places uint8) []byte {
	start := len(b)
	b = d.Round(places).Append(b)
	if places == 0 {
		return b
	}
	i := len(b)
	for i > start && b[i-1] != '.' {
		i--
	}
	if i == start {
		b = append(b, '.')
		i = len(b)
	}
	const zeros = "00000000000000000000000000000000"
	for n := int(places) - (len(b) - i); n > 0; n -= len(zeros) {
		b = append(b, zeros[:min(n, len(zeros))]...)
	}
	return b
}

func (d Decimal) StringFixed(places uint8) string {
	if places <= 8 && d.hi == 0 {
		if l, flags, ok := d.fixedNarrow(places); ok {
			return unsafe.String(narrow(new([16]byte), l, flags, fixedWidth))
		}
	}
	var buf [296]byte
	return string(d.appendPadded(buf[:0], places))
}
