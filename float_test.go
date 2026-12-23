package grecimal

import (
	"math"
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// shortestText returns what strconv prints for f, which is the documented result of both conversions.
func shortestText(f float64, size int) (Decimal, error) {
	a := math.Abs(f)
	if math.IsInf(a, 0) || math.IsNaN(a) {
		return Decimal{}, ErrInvalidFloat
	}
	if a >= 0x1p128 {
		return Decimal{}, ErrOverflow
	}
	text, exponent, _ := strings.Cut(strconv.FormatFloat(a, 'e', -1, size), "e")
	digits := strings.Replace(text, ".", "", 1)
	e, _ := strconv.Atoi(exponent)
	m, _ := new(big.Int).SetString(digits, 10)
	p := len(digits) - 1 - e
	if p < 0 {
		m.Mul(m, ten[-p])
		p = 0
	}
	if a != 0 && p > maxPrec {
		return Decimal{}, ErrPrecOutOfRange
	}
	return value{f < 0, m, p}.canonical()
}

func TestFloats(t *testing.T) {
	check := func(f float64, size int) {
		got, err := NewFromFloat(f)
		if size == 32 {
			got, err = NewFromFloat32(float32(f))
		}
		if want, werr := shortestText(f, size); got != want || err != werr {
			t.Fatalf("%v with %d bits: got %+v %v, want %+v %v", f, size, got, err, want, werr)
		}
	}
	for _, f := range []float32{float32(1e-19), -float32(1e-19)} {
		check(float64(f), 32)
	}
	for k := -63; k < 0; k++ {
		f := float32(math.Ldexp(1, k))
		n, p := shortest(1<<23, k-23)
		for p > 0 && n%10 == 0 {
			n /= 10
			p--
		}
		text, expStr, _ := strings.Cut(strconv.FormatFloat(float64(f), 'e', -1, 32), "e")
		digits := strings.Replace(text, ".", "", 1)
		exp, _ := strconv.Atoi(expStr)
		wantN, _ := strconv.ParseUint(digits, 10, 64)
		wantP := uint32(len(digits) - 1 - exp)
		if n != wantN || p != wantP {
			t.Fatalf("shortest(2^%d) = %de-%d, want %de-%d", k, n, p, wantN, wantP)
		}
	}
	for e := -66; e < 132; e++ { // the next lower neighbor of a power of two is closer than the next higher one
		power := math.Ldexp(1, e)
		for k := range uint32(9) {
			check(math.Float64frombits(math.Float64bits(power)+uint64(k)-4), 64)
			check(float64(math.Float32frombits(math.Float32bits(float32(power))+k-4)), 32)
		}
	}
	s := source{rand.New(rand.NewPCG(5, 6))}
	for range 100_000 {
		n := float64(s.Uint64N(uint64(divisors[1+s.IntN(17)])))
		for _, f := range [...]float64{
			n / float64(divisors[s.IntN(20)]),                         // few digits
			math.Ldexp(float64(1<<52|s.Uint64()>>12), -1-s.IntN(120)), // all digits
			math.Ldexp(float64(1<<52|s.Uint64()>>12), -1-s.IntN(4)),   // often halfway between two decimals
			math.Ldexp(float64(1<<23|s.Uint32()>>9), -1-s.IntN(4)),    // and these with 32 bits
		} {
			check(f, 64)
			check(-float64(float32(f)), 32)
		}
	}
}
