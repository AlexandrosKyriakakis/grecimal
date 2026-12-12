package grecimal

import (
	"math"
	"strconv"
	"unsafe"
)

func NewFromFloat(f float64) (Decimal, error) { return fromFloat(f, 64) }

func NewFromFloat32(f float32) (Decimal, error) { return fromFloat(float64(f), 32) }

func RequireFromFloat(f float64) Decimal { return must(NewFromFloat(f)) }

func fromFloat(f float64, size int) (Decimal, error) {
	a := math.Abs(f)
	switch {
	case math.IsNaN(f) || math.IsInf(f, 0):
		return Decimal{}, ErrInvalidFloat
	case a >= 0x1p128:
		return Decimal{}, ErrOverflow
	case a != 0 && a < 1e-19:
		return Decimal{}, ErrPrecOutOfRange
	case a < 1<<24 || size == 64 && a < 1<<53:
		if n := int64(f); float64(n) == f {
			return NewFromInt(n), nil
		}
	}
	var buf [32]byte
	return ParseBytes(strconv.AppendFloat(buf[:0], f, 'g', -1, size))
}

func (d Decimal) InexactFloat64() float64 {
	if d.hi == 0 && (d.lo <= 1<<53 || d.Prec() == 0) {
		f := float64(d.lo) / float64(divisors[d.Prec()])
		if d.IsNegative() {
			return -f
		}
		return f
	}
	var buf [48]byte
	b := d.Append(buf[:0])
	f, _ := strconv.ParseFloat(unsafe.String(unsafe.SliceData(b), len(b)), 64)
	return f
}
