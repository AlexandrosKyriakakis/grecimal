package grecimal

import (
	"math/bits"
	"runtime"
	"strings"
	"unsafe"
)

func digits8(w uint64) uint64 {
	p := (w & 0x0f0f0f0f0f0f0f0f) * 2561
	if runtime.GOARCH == "amd64" {
		const mask = 0xff000000ff
		return ((p>>8&mask)*(1_000_000<<32|100) + (p>>24&mask)*(10_000<<32|1)) >> 32
	}
	q := ((p & 0xff00ff00ff00ff00) >> 8) * (100<<16 | 1)
	return ((q & 0xffff0000ffff0000) >> 16) * (10_000<<32 | 1) >> 32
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

const zeros = 0x3030_3030_3030_3030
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

func parseWide(s string) Decimal { return parseSelect(s, parseNative, parseScalar) }

func parseSelect(s string, fast, slow func(string) Decimal) Decimal {
	if (useAVX512 || runtime.GOARCH == "arm64" && runtime.GOOS == "darwin") && uint(len(s)-8) <= 24 && (len(s) <= 16 || s[len(s)-1] != '0') {
		if runtime.GOARCH == "arm64" || len(s) != 8 || s[0] > '-' {
			return fast(s)
		}
	}
	return slow(s)
}

func parseNative(s string) Decimal { return parse(s) }

func parseScalar(s string) Decimal {
	if len(s) > 16 && len(s) <= 40 && s[len(s)-1] != '0' {
		return parseLong(s)
	}
	return parseOther(s)
}

func parseOther(s string) Decimal {
	var flags uint32
	if s[0] == '-' {
		flags = negative
	}
	if s[0] <= '-' {
		s = s[1:]
	}
	if len(s) > 16 {
		if s[len(s)-1] == '0' && strings.IndexByte(s, '.') >= 0 {
			for s[len(s)-1] == '0' {
				s = s[:len(s)-1]
			}
		}
		if len(s) > 16 {
			d := parseLong(s[max(0, len(s)-40):])
			return decimal(d.lo, d.hi, d.flags|flags)
		}
	}
	var d Decimal
	if len(s) == 8 {
		w := *(*uint64)(unsafe.Pointer(unsafe.StringData(s)))
		if dot := ^w & dots; dot != 0 {
			d.flags = uint32(bits.LeadingZeros64(dot) >> 3)
			w = squash(w, dot)
		}
		d.lo = digits8(w)
	} else if len(s) >= 9 {
		d = parseNarrow(s)
	} else {
		for i := range len(s) {
			if s[i] == '.' {
				d.flags = uint32(len(s) - i - 1)
			} else {
				d.lo = d.lo*10 + uint64(s[i]-'0')
			}
		}
	}
	for d.flags != 0 && d.lo%10 == 0 {
		d.lo /= 10
		d.flags--
	}
	return decimal(d.lo, 0, d.flags|flags)
}

func parseLong(s string) Decimal {
	n := len(s)
	ptr := unsafe.Pointer(unsafe.StringData(s))
	load := func(i int) uint64 { return *(*uint64)(unsafe.Add(ptr, i)) }
	var flags uint32
	w := load(0)
	if uint8(w) == '-' {
		flags = negative
	}
	if uint8(w) <= '-' {
		w = w&^255 | '0'
	}
	first := (w^zeros)<<(uint(-n*8)&63) ^ zeros
	a, b := uint64(0), first
	if n > 24 {
		a, b = first, load(n-24)
	}
	if n > 32 {
		a = load(n - 32)
	}
	c, d := load(n-16), load(n-8)
	x, y, scale := divisors[8], divisors[8], divisors[16]
	if dot := ^b & dots; dot != 0 {
		b, x = squash(b, dot), divisors[7]
		flags |= 16 + uint32(bits.LeadingZeros64(dot)>>3)
	} else if dot := ^c & dots; dot != 0 {
		c, scale = squash(c, dot), divisors[15]
		flags |= 8 + uint32(bits.LeadingZeros64(dot)>>3)
	} else if dot := ^d & dots; dot != 0 {
		d, y, scale = squash(d, dot), divisors[7], divisors[15]
		flags |= uint32(bits.LeadingZeros64(dot) >> 3)
	}
	hi, lo := bits.Mul64(digits8(a)*x+digits8(b), scale)
	lo, carry := bits.Add64(lo, digits8(c)*y+digits8(d), 0)
	hi += carry
	if n > 32 {
		upper := digits8(first)
		f := &divScales[(divOffset+13)&63]
		if x != 1e8 || scale != 1e16 {
			f = &divScales[(divOffset+12)&63]
		}
		h, l := bits.Mul64(f.lo, upper)
		lo, carry = bits.Add64(lo, l, 0)
		hi += h + f.hi*upper + carry
	}
	return decimal(lo, hi, flags)
}
