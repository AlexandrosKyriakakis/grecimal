package grecimal

import (
	"math/bits"
	"runtime"
	"unsafe"
)

func digits8(w uint64) uint64 {
	const mask = 0xff000000ff
	p := (w & 0x0f0f0f0f0f0f0f0f) * 2561 >> 8
	if runtime.GOARCH == "amd64" {
		return ((p&mask)*(1_000_000<<32|100) + (p>>16&mask)*(10_000<<32|1)) >> 32
	}

	return ((p&mask)*100 + (p >> 16 & mask)) * (10_000<<32 | 1) >> 32
}

func squash(w, dot uint64) uint64 {
	return w<<8 ^ (w<<8^w)&-(dot<<4)
}

func NewFromString(s string) Decimal {
	return decode(s, parseShort, parseWide)
}

func decode(s string, small, large func(string) Decimal) Decimal {
	if len(s) < 9 || len(s) > 17 || s[len(s)-1] == '0' {
		return large(s)
	}
	return small(s)
}

func parseShort(s string) Decimal { return unsigned(s, parseNarrow, parseSigned) }

func unsigned(s string, small, signed func(string) Decimal) Decimal {
	if s[0] >= '0' && len(s) <= 16 {
		return small(s)
	}
	return signed(s)
}

func parseSigned(s string) Decimal { return signed(s, parseNarrow, parseWide) }

func signed(s string, small, large func(string) Decimal) Decimal {
	if len(s) < 10 || s[0] > '-' {
		return large(s)
	}
	d := small(s[1:])
	if s[0] == '-' {
		d.flags |= negative
	}
	return d
}

const dots = 0x1010101010101010

type digitPair struct {
	a, b, factor uint64
	prec         int
}

type splitDigits func(uint64, uint64, int) digitPair

func parseNarrow(s string) Decimal { return parseLoad(s, parsePair, parseJoin) }

func parseLoad(s string, split splitDigits, join func(digitPair) Decimal) Decimal {
	p := unsafe.Pointer(unsafe.StringData(s))
	v := split(*(*uint64)(p), *(*uint64)(unsafe.Add(p, len(s)-8)), len(s))
	v.a <<= uint(-len(s)*8) & 63
	return join(v)
}

func parsePair(a, b uint64, n int) digitPair {
	return parseRight(a, b, n, parseLeft)
}

func parseRight(a, b uint64, n int, left splitDigits) digitPair {
	if dot := ^b & dots; dot != 0 {
		return digitPair{a, squash(b, dot), 10_000_000, bits.LeadingZeros64(dot) >> 3}
	}
	return left(a, b, n)
}

func parseLeft(a, b uint64, n int) digitPair {
	p := 0
	if dot := ^a & dots; dot != 0 {
		a = squash(a, dot)
		p = n - 8 + bits.LeadingZeros64(dot)>>3
	}
	return digitPair{a, b, 100_000_000, p}
}

func parseJoin(v digitPair) Decimal {
	return Decimal{lo: digits8(v.a)*v.factor + digits8(v.b), flags: uint32(v.prec)}
}

func parse(s string) Decimal

func parseWide(s string) Decimal { return parse(s) }
