package grecimal

import (
	"math/bits"
	"runtime"
	"unsafe"
)

const zeros = 0x3030_3030_3030_3030
const maxParseLen = 200

func NewFromString(s string) (Decimal, error) { return parseDecimal(s, false) }

func NewFromStringTrunc(s string) (Decimal, error) { return parseDecimal(s, true) }

func ParseBytes(b []byte) (Decimal, error) {
	return NewFromString(unsafe.String(unsafe.SliceData(b), len(b)))
}

func ParseBytesTrunc(b []byte) (Decimal, error) {
	return NewFromStringTrunc(unsafe.String(unsafe.SliceData(b), len(b)))
}

func RequireFromString(s string) Decimal { return must(NewFromString(s)) }

func digits8(w uint64) uint64 {
	p := (w & 0x0f0f0f0f0f0f0f0f) * 2561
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
	if n <= 8 {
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
	if n > 32 || s[n-1]-'1' > 8 {
		return parseLiteral(s, sign, trunc)
	}
	if n > 16 {
		v := parse(wideWords(s))
		if v.Prec() > MaxPrec {
			return parseLiteral(s, sign, trunc)
		}
		v.flags |= sign
		return v, nil
	}
	a, b := digitWord(s, 0)<<(uint(-8*n)&63), digitWord(s, n-8)
	u, v := nonDigits(a), nonDigits(b)
	factor := uint64(100_000_000)
	if v != 0 {
		if u|v&(v-1) != 0 || byte(b>>(bits.TrailingZeros64(v)&56)) != '.'^'0' {
			return parseLiteral(s, sign, trunc)
		}
		b = squash(b, v)
		factor = 10_000_000
		sign |= uint32(bits.LeadingZeros64(v) >> 3)
	} else if u != 0 {
		if u&(u-1) != 0 || byte(a>>(bits.TrailingZeros64(u)&56)) != '.'^'0' {
			return parseLiteral(s, sign, trunc)
		}
		a = squash(a, u)
		sign |= 8 + uint32(bits.LeadingZeros64(u)>>3)
	}
	return Decimal{lo: digits8(a)*factor + digits8(b), flags: sign}, nil
}

func parse(a, b, c, d uint64) Decimal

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
		i := bits.LeadingZeros64(bad)
		p = uint32(i/8 + (i&3)*8)
		if byte([3]uint64{d, c, b}[i&3]>>(56-(i&56))) != '.'^'0' {
			return Decimal{flags: 255}
		}
		switch {
		case u != 0:
			b, x = squash(b, u), 1e7
		case v != 0:
			c, scale = squash(c, v), 1e15
		default:
			d, y, scale = squash(d, w), 1e7, 1e15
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
