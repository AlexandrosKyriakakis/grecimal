package grecimal

import (
	"math/bits"
	"runtime"
	"unsafe"
)

const zeros = 0x3030_3030_3030_3030
const maxParseLen = 200

// textKernel says that parseText and writeText exist. They need AVX2 and leave everything else to Go code.
const textKernel = runtime.GOOS == "linux" && runtime.GOARCH == "amd64"

//go:noescape
func parseText(s string, trunc bool) (Decimal, error)

func NewFromString(s string) (Decimal, error) {
	if textKernel {
		return parseText(s, false)
	}
	return decode(s, parseNarrow, parseDecimal)
}

func NewFromStringTrunc(s string) (Decimal, error) {
	if textKernel {
		return parseText(s, true)
	}
	return parseDecimal(s, true)
}

// unscale holds 5^-z modulo 2^64 and 10^(16-z). If 10^z divides v = a*10^16 + b, it divides b too,
// and v/10^z = a*unscale[1][z] + (b>>z)*unscale[0][z].
var unscale = [2][17]uint64{
	{
		0x1, 0xcccccccccccccccd, 0x8f5c28f5c28f5c29, 0x1cac083126e978d5, 0xd288ce703afb7e91,
		0x5d4e8fb00bcbe61d, 0x790fb65668c26139, 0xe5032477ae8d46a5, 0xc767074b22e90e21,
		0x8e47ce423a2e9c6d, 0x4fa7f60d3ed61f49, 0xfee64690c913975, 0x3662e0e1cf503eb1,
		0xa47a2cf9f6433fbd, 0x54186f653140a659, 0x7738164770402145, 0xe4a4d1417cd9a041,
	},
	{1e16, 1e15, 1e14, 1e13, 1e12, 1e11, 1e10, 1e9, 1e8, 1e7, 1e6, 1e5, 1e4, 1e3, 1e2, 10, 1},
}

func ParseBytes(b []byte) (Decimal, error) { return NewFromString(view(b)) }

func ParseBytesTrunc(b []byte) (Decimal, error) { return NewFromStringTrunc(view(b)) }

func view(b []byte) string {
	if race && len(b) <= maxParseLen { // longer text is not read
		raceRead(b)
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}

func RequireFromString(s string) Decimal { return must(NewFromString(s)) }

func digits8(w uint64) uint64 {
	p := w * 2561
	if runtime.GOARCH == "amd64" {
		const mask = 0xff000000ff
		return ((p>>8&mask)*(1_000_000<<32|100) + (p>>24&mask)*(10_000<<32|1)) >> 32
	}
	q := ((p & 0xff00ff00ff00ff00) >> 8) * (100<<16 | 1)
	return ((q & 0xffff0000ffff0000) >> 16) * (10_000<<32 | 1) >> 32
}

func digitWord(s string, i int) uint64 {
	return *(*uint64)(unsafe.Add(unsafe.Pointer(unsafe.StringData(s)), i)) ^ zeros
}

func nonDigits(w uint64) uint64 {
	return (w | (w + 0x7676767676767676)) & 0x8080808080808080
}

func squash(w, dot uint64) uint64 {
	return w<<8 ^ (w<<8^w)&-(dot<<1)
}

func parseDecimal(s string, trunc bool) (Decimal, error) {
	if len(s) == 0 {
		return Decimal{}, ErrEmptyString
	}
	if len(s) > maxParseLen {
		return Decimal{}, ErrMaxStrLen
	}
	var sign uint32
	if s[0] == '-' || s[0] == '+' {
		if s[0] == '-' {
			sign = negative
		}
		s = s[1:]
	}
	n := len(s)
	if n == 0 || s[0]-'0' > 9 {
		return Decimal{}, ErrInvalidFormat
	}
	if n < 4 {
		return parseTiny(s, sign, trunc)
	}
	last := s[n-1] - '0'
	if n > 32 || last > 9 {
		return parseLiteral(s, sign, trunc)
	}
	if n <= 8 {
		v := parseShort(s)
		if v.flags == 255 {
			return parseLiteral(s, sign, trunc)
		}
		if last == 0 {
			v = v.dropZeros(digitTail(s))
			return decimal(v.lo, 0, sign|v.flags), nil
		}
		v.flags |= sign
		return v, nil
	}
	if n > 16 {
		var v Decimal
		if runtime.GOARCH == "arm64" && runtime.GOOS == "darwin" {
			v = parse(uintptr(unsafe.Pointer(unsafe.StringData(s))), n)
			runtime.KeepAlive(s)
		} else {
			v = parseOther(wideWords(s))
		}
		if v.Prec() > MaxPrec {
			return parseLiteral(s, sign, trunc)
		}
		if last == 0 {
			v = v.dropWideZeros(s)
			return decimal(v.lo, v.hi, sign|v.flags), nil
		}
		v.flags |= sign
		return v, nil
	}
	v := parseJoin(parseDots(s))
	if uint8(v.flags) == 255 {
		return parseLiteral(s, sign, trunc)
	}
	if last == 0 {
		v = v.dropZeros(digitWord(s, n-8))
		return decimal(v.lo, v.hi, sign|v.flags), nil
	}
	v.flags |= sign
	return v, nil
}

// parseShort reads 4 to 8 bytes with two overlapping loads.
func parseShort(s string) Decimal {
	x := digitTail(s)
	v := nonDigits(x)
	if v == 0 {
		return Decimal{lo: digits8(x)}
	}
	if v&(v-1) != 0 || byte(x>>(bits.TrailingZeros64(v)&56)) != '.'^'0' {
		return Decimal{flags: 255}
	}
	return Decimal{lo: digits8(squash(x, v)), flags: uint32(bits.LeadingZeros64(v) >> 3)}
}

// digitTail returns the digits of a string of 4 to 8 bytes in the high bytes of a word.
func digitTail(s string) uint64 {
	p := unsafe.Pointer(unsafe.StringData(s))
	lo := uint64(*(*uint32)(p))
	hi := uint64(*(*uint32)(unsafe.Add(p, len(s)-4)))
	return (hi<<32 | lo<<(uint(64-8*len(s))&63)) ^ zeros<<(uint(64-8*len(s))&63)
}

// dropZeros removes the fractional zeros that end the text whose last digits are in tail.
func (d Decimal) dropZeros(tail uint64) Decimal {
	k := min(uint32(bits.LeadingZeros64(tail)>>3), uint32(uint8(d.flags)))
	d.lo /= divisors[k&31]
	d.flags -= k
	for uint8(d.flags) != 0 && k == 8 && d.lo%10 == 0 {
		d.lo /= 10
		d.flags--
	}
	return d
}

// dropWideZeros does the same for a text of 17 to 32 bytes.
func (d Decimal) dropWideZeros(s string) Decimal {
	k := bits.LeadingZeros64(digitWord(s, len(s)-8)) >> 3
	if k == 8 {
		k += bits.LeadingZeros64(digitWord(s, len(s)-16)) >> 3
	}
	// The digits after the kept places are zeros, so truncation is exact.
	d = d.Truncate(uint8(max(int(d.Prec())-k, 0)))
	if k == 16 {
		d = d.Trim()
	}
	return d
}

func parseTiny(s string, sign uint32, trunc bool) (Decimal, error) {
	n := len(s)
	var lo uint64
	var p int
	for i := range n {
		if v := s[i] - '0'; v <= 9 {
			lo = lo*10 + uint64(v)
		} else if s[i] == '.' && p == 0 && i+1 < n {
			p = n - 1 - i
		} else {
			return parseLiteral(s, sign, trunc)
		}
	}
	for p > 0 && lo%10 == 0 {
		lo /= 10
		p--
	}
	return decimal(lo, 0, sign|uint32(p)), nil
}

func decode(s string, narrow func(string) Decimal, slow func(string, bool) (Decimal, error)) (d Decimal, err error) {
	if uint(len(s)-9) <= 7 {
		d = narrow(s)
		if d.flags != 255 {
			return
		}
	}
	d, err = slow(s, false)
	return
}

type digitPair struct {
	a, b, m uint64
	p       uint32
}

func parseNarrow(s string) Decimal { return parsePair(s, parseDots, parseJoin) }

func parsePair(s string, dots func(string) digitPair, join func(digitPair) Decimal) Decimal {
	if s[0] < '0' || s[len(s)-1] <= '0' {
		return Decimal{flags: 255}
	}
	return join(dots(s))
}

func parseDots(s string) digitPair { return parseLoad(s, parseMask) }

func parseLoad(s string, mask func(uint64, uint64, uint64) digitPair) digitPair {
	a := digitWord(s, 0) << (uint(-8*len(s)) & 63)
	return mask(a, digitWord(s, len(s)-8), nonDigits(a))
}

func parseMask(a, b, u uint64) digitPair { return parsePart(a, b, u, parseRight, parseLeft) }

type split func(uint64, uint64, uint64) digitPair

func parsePart(a, b, u uint64, right, left split) digitPair {
	if v := nonDigits(b); v != 0 {
		return right(a, b, v)
	}
	return left(a, b, u)
}

func parseRight(a, b, v uint64) digitPair {
	if nonDigits(a)|v&(v-1) != 0 || byte(b>>(bits.TrailingZeros64(v)&56)) != '.'^'0' {
		return digitPair{p: 255}
	}
	return digitPair{a, squash(b, v), 1e7, uint32(bits.LeadingZeros64(v) >> 3)}
}

func parseLeft(a, b, u uint64) digitPair {
	if u == 0 {
		return digitPair{a, b, 1e8, 0}
	}
	if u&(u-1) != 0 || byte(a>>(bits.TrailingZeros64(u)&56)) != '.'^'0' {
		return digitPair{p: 255}
	}
	return digitPair{squash(a, u), b, 1e8, 8 + uint32(bits.LeadingZeros64(u)>>3)}
}

func parseJoin(x digitPair) Decimal { return Decimal{lo: digits8(x.a)*x.m + digits8(x.b), flags: x.p} }

func parse(ptr uintptr, n int) Decimal

func wideWords(s string) (a, b, c, d uint64) {
	b = digitWord(s, 0) << (uint(-8*len(s)) & 63)
	if len(s) > 24 {
		a, b = b, digitWord(s, len(s)-24)
	}
	c, d = digitWord(s, len(s)-16), digitWord(s, len(s)-8)
	return
}

func parseOther(a, b, c, d uint64) Decimal {
	u, v, w := nonDigits(b), nonDigits(c), nonDigits(d)
	bad := u>>2 | v>>1 | w
	if nonDigits(a) != 0 || bad&(bad-1) != 0 {
		return Decimal{flags: 255}
	}
	x, y, scale := uint64(1e8), uint64(1e8), uint64(1e16)
	var p uint32
	if bad != 0 {
		pos := bits.LeadingZeros64(bad)
		p = uint32(pos>>3 + (pos&3)*8)
		word := d
		switch {
		case u != 0:
			word, b, x = b, squash(b, u), 1e7
		case v != 0:
			word, c, scale = c, squash(c, v), 1e15
		default:
			d, y, scale = squash(d, w), 1e7, 1e15
		}
		if byte(word>>(56-(pos&56))) != '.'^'0' {
			return Decimal{flags: 255}
		}
	}
	hi, lo := bits.Mul64(digits8(a)*x+digits8(b), scale)
	lo, carry := bits.Add64(lo, digits8(c)*y+digits8(d), 0)
	return Decimal{lo, hi + carry, p}
}

func parseLiteral(s string, sign uint32, trunc bool) (Decimal, error) {
	var digits [maxParseLen]byte
	n, point, i := 0, -1, 0
	for ; i < len(s); i++ {
		c := s[i]
		if c-'0' <= 9 {
			digits[n] = c
			n++
		} else if c == '.' && point < 0 {
			point = n
		} else {
			break
		}
	}
	if n == point {
		return Decimal{}, ErrInvalidFormat
	}
	p := 0
	if point >= 0 {
		p = n - point
	}
	if i < len(s) {
		if s[i] != 'e' && s[i] != 'E' {
			return Decimal{}, ErrInvalidFormat
		}
		i++
		neg := i < len(s) && s[i] == '-'
		if neg || i < len(s) && s[i] == '+' {
			i++
		}
		if i == len(s) {
			return Decimal{}, ErrInvalidFormat
		}
		exp := 0
		for ; i < len(s); i++ {
			d := s[i] - '0'
			if d > 9 {
				return Decimal{}, ErrInvalidFormat
			}
			if exp <= maxParseLen+39 {
				exp = exp*10 + int(d)
			}
		}
		if neg {
			exp = -exp
		}
		p -= exp
	}
	if trunc && p > int(MaxPrec) {
		n -= p - int(MaxPrec)
		p = int(MaxPrec)
	}
	start := 0
	for start < n && digits[start] == '0' {
		start++
	}
	if start >= n {
		return Decimal{}, nil
	}
	for p > 0 && digits[n-1] == '0' {
		n--
		p--
	}
	end := n - min(p, 0)
	if end-start > 39 {
		return Decimal{}, ErrOverflow
	}
	var lo, hi uint64
	for i := start; i < end; i++ {
		var digit uint64
		if i < n {
			digit = uint64(digits[i] - '0')
		}
		h, l := bits.Mul64(lo, 10)
		top, mid := bits.Mul64(hi, 10)
		var c uint64
		lo, c = bits.Add64(l, digit, 0)
		hi, c = bits.Add64(mid, h, c)
		if top|c != 0 {
			return Decimal{}, ErrOverflow
		}
	}
	if p > int(MaxPrec) {
		return Decimal{}, ErrPrecOutOfRange
	}
	return Decimal{lo, hi, sign | uint32(max(p, 0))}, nil
}
