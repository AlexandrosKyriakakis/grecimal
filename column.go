package grecimal

import (
	"math/bits"
	"runtime"
)

type Column struct {
	Coeffs []int64
	Prec   uint8
}

func sum64(x []int64, p uint8) Decimal
func dot64(x, y []int64, p uint8) Decimal
func zip64(dst, x, y []int64, shift int8, op uint8)

func (x Column) Sum() Decimal { return sum64(x.Coeffs, x.Prec) }
func (x Column) Dot(y Column) Decimal {
	return dot64(x.Coeffs, y.Coeffs[:len(x.Coeffs)], x.Prec+y.Prec)
}

func (x Column) Add(dst []int64, y Column) Column { return x.combine(dst, y, false) }
func (x Column) Sub(dst []int64, y Column) Column { return x.combine(dst, y, true) }

func (x Column) combine(dst []int64, y Column, sub bool) Column {
	n := len(x.Coeffs)
	dst, ys := dst[:n], y.Coeffs[:n]
	p := max(x.Prec, y.Prec)
	if (x.Prec == y.Prec || useAVX512) && n >= 32 {
		var op uint8
		if sub {
			op = 1
		}
		zip64(dst, x.Coeffs, ys, int8(x.Prec)-int8(y.Prec), op)
	} else {
		a, b := int64(divisors[(p-x.Prec)&31]), int64(divisors[(p-y.Prec)&31])
		if sub {
			b = -b
		}
		i := 0
		for ; i <= n-8; i += 8 {
			l, r, t := (*[8]int64)(x.Coeffs[i:]), (*[8]int64)(ys[i:]), (*[8]int64)(dst[i:])
			t[0], t[1] = l[0]*a+r[0]*b, l[1]*a+r[1]*b
			t[2], t[3] = l[2]*a+r[2]*b, l[3]*a+r[3]*b
			t[4], t[5] = l[4]*a+r[4]*b, l[5]*a+r[5]*b
			t[6], t[7] = l[6]*a+r[6]*b, l[7]*a+r[7]*b
		}
		for ; i < n; i++ {
			dst[i] = x.Coeffs[i]*a + ys[i]*b
		}
	}
	return Column{dst, p}
}

func (x Column) Mul(dst []int64, y Column) Column {
	n := len(x.Coeffs)
	dst, ys := dst[:n], y.Coeffs[:n]
	p := x.Prec + y.Prec
	if useAVX512 && p <= MaxPrec && n >= 32 {
		zip64(dst, x.Coeffs, ys, 0, 2)
	} else if p <= MaxPrec {
		i := 0
		for ; i <= n-16; i += 16 {
			a, b, d := (*[16]int64)(x.Coeffs[i:]), (*[16]int64)(ys[i:]), (*[16]int64)(dst[i:])
			d[0], d[1] = a[0]*b[0], a[1]*b[1]
			d[2], d[3] = a[2]*b[2], a[3]*b[3]
			d[4], d[5] = a[4]*b[4], a[5]*b[5]
			d[6], d[7] = a[6]*b[6], a[7]*b[7]
			d[8], d[9] = a[8]*b[8], a[9]*b[9]
			d[10], d[11] = a[10]*b[10], a[11]*b[11]
			d[12], d[13] = a[12]*b[12], a[13]*b[13]
			d[14], d[15] = a[14]*b[14], a[15]*b[15]
		}
		for ; i < n; i++ {
			dst[i] = x.Coeffs[i] * ys[i]
		}
	} else {
		for i, v := range x.Coeffs {
			b := ys[i]
			sa, sb := v>>63, b>>63
			h, l := bits.Mul64(uint64((v^sa)-sa), uint64((b^sb)-sb))
			k := (p - MaxPrec) & 31
			if h != 0 {
				l = reduceSmall(Decimal{l, h, uint32(p)}).lo
			} else if runtime.GOARCH == "amd64" {
				m := &powers[k]
				q, _ := bits.Mul64(l>>k, m.m5)
				l = q >> (m.shift & 63)
			} else {
				l /= divisors[k]
			}
			mask := sa ^ sb
			dst[i] = int64(l) ^ mask - mask
		}
	}
	return Column{dst, min(p, MaxPrec)}
}
