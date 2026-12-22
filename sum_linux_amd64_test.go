package grecimal

import (
	"math/rand/v2"
	"testing"
	"unsafe"
)

// TestTextKernels reads and writes texts that touch an inaccessible page.
func TestTextKernels(t *testing.T) {
	mem := guarded(t, 1)
	r := rand.New(rand.NewPCG(7, 8))
	for i := range 200_000 {
		b := mem[r.IntN(2)*(len(mem)-1-i%40):][:1+i%40]
		for j := range b {
			b[j] = '0' + byte(r.IntN(10))
		}
		b[r.IntN(len(b))] = ".-5"[r.IntN(3)]
		got, err := parseText(unsafe.String(&b[0], len(b)), false)
		if want, wantErr := parseDecimal(string(b), false); got != want || err != wantErr {
			t.Fatalf("%q: %+v %v, want %+v %v", b, got, err, want, wantErr)
		}
		lo, flags := r.Uint64N(100_000_000_000_000)>>r.IntN(47)|1, uint32(r.IntN(9))|r.Uint32N(2)<<31
		for _, last := range []uint64{0, tight, fixedWidth} {
			var buf [16]byte
			want := buf[:writeNarrow(&buf[0], lo, flags, last)]
			size := len(want)
			if last == 0 {
				size = len(buf)
			}
			for _, b := range [][]byte{mem, mem[len(mem)-size:]} {
				if n := writeText(&b[0], lo, flags, last); string(b[:n]) != string(want) {
					t.Fatalf("%d, flags %#x, last %#x: %s, want %s", lo, flags, last, b[:n], want)
				}
			}
		}
	}
}

// TestListKernels calls the kernels on lists that touch an inaccessible page. They give up on what they cannot prove,
// and giving up too often costs only speed, so no other test sees it.
func TestListKernels(t *testing.T) {
	const most = 1<<60 - 1
	mem := guarded(t, 16)
	size := len(mem)
	widths := []bool{false, true}[:1]
	if useAVX512 {
		widths = append(widths, true)
	} else if !useAVX2 {
		widths = nil
	}
	r := rand.New(rand.NewPCG(7, 8))
	for i := range 6000 {
		n := 1 + i%60
		if i%8 == 0 {
			n = 1 + r.IntN(size/24)
		} else if i%8 == 1 {
			n = 832*(1+r.IntN(2)) + r.IntN(9) // full blocks after the first few values
		}
		at := r.IntN(2) * (size - 24*n)
		x := unsafe.Slice((*Decimal)(unsafe.Pointer(&mem[at])), n)
		scale, sign, bits := r.IntN(17), r.IntN(3), r.IntN(61)
		value := func() (d Decimal) {
			d = Decimal{lo: most >> bits, flags: uint32(scale)}
			if i%3 > 0 {
				d.lo = r.Uint64N(d.lo + 1)
			}
			if scale == 16 {
				d.flags = r.Uint32N(16)
			}
			if sign == 0 || sign == 1 && r.IntN(2) == 0 {
				d.flags |= negative
			}
			return decimal(d.lo, 0, d.flags)
		}
		for i := range x {
			x[i] = value()
			*(*uint32)(unsafe.Pointer(&mem[at+24*i+20])) = r.Uint32() // padding
		}
		first := value()
		first.hi = r.Uint64() >> r.IntN(70) >> r.IntN(70)
		first.lo |= min(first.hi, 1)
		sum, flags := aggregate(first, x)
		want, _ := sum.result(flags)
		sum = sum.times(divisors[15-uint8(flags)])
		for _, wide := range widths {
			got, ok := sumMixed(first, x, wide)
			if fits := sum.w2|sum.w3 == 0; ok != fits || ok && got != want {
				t.Fatalf("sumMixed of %d values, wide %v, scale %d: %+v %v, want %+v %v", n, wide, scale, got, ok, want, fits)
			}
		}
		if best := first; leastKey(&best, x, 1) != (first.hi == 0) {
			t.Fatalf("leastKey of %d values gives up", n)
		}
	}
	x := unsafe.Slice((*Decimal)(unsafe.Pointer(&mem[0])), 40)
	for i := range x {
		x[i] = Decimal{lo: most, flags: 15}
	}
	for i := range x {
		for _, d := range []Decimal{{lo: most, flags: 15}, {lo: most + 1}, {hi: 1}, {lo: 1, flags: 16}} {
			for _, wide := range widths {
				x[i] = d
				if _, ok := sumMixed(Decimal{}, x, wide); ok != (d == x[(i+1)%40]) {
					t.Errorf("sumMixed, wide %v, with %+v at %d: %v", wide, d, i, ok)
				}
			}
			x[i].lo = 1 << 63
			if best := x[0]; leastKey(&best, x, 1) {
				t.Errorf("leastKey takes %+v at %d", x[i], i)
			}
			x[i] = x[(i+1)%40]
		}
	}
	if _, ok := sumScaled(Decimal{lo: 1}, make([]Decimal, chunk+1)); ok != (widths != nil) {
		t.Error("Sum does not use its kernel")
	}
}
