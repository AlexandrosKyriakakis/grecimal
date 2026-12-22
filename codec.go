package grecimal

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

func (d Decimal) MarshalText() ([]byte, error) {
	s := d.String()
	if len(s) < 2 && d.flags == 0 { // static storage
		return []byte(s), nil
	}
	return unsafe.Slice(unsafe.StringData(s), len(s)), nil
}

func (d Decimal) MarshalJSON() ([]byte, error) {
	var b []byte
	switch {
	case d.hi != 0: // at most 39 digits, a minus, a point and the quotes
		b = new([48]byte)[:1]
	case d.lo >= 1_000_000_000_000 || d.Prec() > 8: // at most 20 digits
		b = new([24]byte)[:1]
	default: // at most 12 digits
		b = new([16]byte)[:1]
	}
	b[0] = '"'
	return append(d.Append(b), '"'), nil
}

func (d *Decimal) setDecoded(v Decimal, err error) error {
	if err == nil {
		*d = v
	}
	return err
}

func (d *Decimal) UnmarshalText(b []byte) error {
	if d == nil {
		return ErrNilReceiver
	}
	return d.setDecoded(NewFromString(view(b)))
}

func (d *Decimal) UnmarshalJSON(b []byte) error {
	if d == nil {
		return ErrNilReceiver
	}
	if string(b) == "null" {
		return ErrJSONNull
	}
	if len(b) >= 2 && b[0] == '"' && b[len(b)-1] == '"' {
		body := b[1 : len(b)-1]
		if len(body) > 6*maxParseLen {
			return ErrMaxStrLen
		}
		err := d.UnmarshalText(body)
		if err != nil && bytes.IndexByte(body, '\\') >= 0 {
			return d.unescapeJSON(body)
		}
		return err
	}
	if len(b) > 0 && len(b) <= maxParseLen {
		s := b
		if s[0] == '-' {
			s = s[1:]
		}
		if b[0] == '+' || len(s) > 1 && s[0] == '0' && s[1]-'0' < 10 {
			return ErrInvalidFormat
		}
	}
	return d.UnmarshalText(b)
}

func jsonCode(s []byte) rune {
	var b [2]byte
	if _, err := hex.Decode(b[:], s[:4]); err != nil {
		return -1
	}
	return rune(binary.BigEndian.Uint16(b[:]))
}

func (d *Decimal) unescapeJSON(s []byte) error {
	var buf [maxParseLen]byte
	out := buf[:0]
	for len(s) > 0 {
		r, n := utf8.DecodeRune(s)
		s = s[n:]
		switch {
		case r == '"' || r < ' ' || r == utf8.RuneError && n == 1:
			return ErrInvalidFormat
		case r == '\\':
			if len(s) == 0 {
				return ErrInvalidFormat
			}
			if i := strings.IndexByte(`"\/bfnrt`, s[0]); i >= 0 {
				r = rune("\"\\/\b\f\n\r\t"[i])
				s = s[1:]
			} else if s[0] == 'u' && len(s) >= 5 {
				r = jsonCode(s[1:])
				s = s[5:]
				if r < 0 {
					return ErrInvalidFormat
				}
				if utf16.IsSurrogate(r) {
					if len(s) < 6 || s[0] != '\\' || s[1] != 'u' {
						return ErrInvalidFormat
					}
					r = utf16.DecodeRune(r, jsonCode(s[2:]))
					if r == utf8.RuneError {
						return ErrInvalidFormat
					}
					s = s[6:]
				}
			} else {
				return ErrInvalidFormat
			}
		}
		if len(out)+utf8.RuneLen(r) > len(buf) {
			return ErrMaxStrLen
		}
		out = utf8.AppendRune(out, r)
	}
	return d.setDecoded(ParseBytes(out))
}

func (d Decimal) MarshalBinary() ([]byte, error) {
	size := 10
	if d.hi != 0 {
		size = 18
	}
	return d.AppendBinary(make([]byte, 0, size))
}

func (d Decimal) AppendBinary(dst []byte) ([]byte, error) {
	b := [18]byte{byte(d.flags >> 31), d.Prec()}
	binary.BigEndian.PutUint64(b[2:], d.lo)
	if d.hi == 0 {
		return append(dst, b[:10]...), nil
	}
	b[0] |= 2
	binary.BigEndian.PutUint64(b[10:], d.hi)
	return append(dst, b[:]...), nil
}

func (d *Decimal) UnmarshalBinary(b []byte) error {
	if d == nil {
		return ErrNilReceiver
	}
	if len(b) != 10 && len(b) != 18 || b[1] > MaxPrec {
		return ErrInvalidBinaryData
	}
	var hi uint64
	if len(b) == 18 {
		hi = binary.BigEndian.Uint64(b[10:])
		if b[0]&^1 != 2 || hi == 0 {
			return ErrInvalidBinaryData
		}
	} else if b[0] > 1 {
		return ErrInvalidBinaryData
	}
	*d = decimal(binary.BigEndian.Uint64(b[2:]), hi, uint32(b[0])<<31|uint32(b[1]))
	return nil
}
