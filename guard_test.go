//go:build linux || darwin

package grecimal

import (
	"math/rand/v2"
	"os"
	"slices"
	"syscall"
	"testing"
	"unsafe"
)

// guarded returns memory between two pages without access.
func guarded(t *testing.T, pages int) []byte {
	page := os.Getpagesize()
	mem, err := syscall.Mmap(-1, 0, (pages+2)*page, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Munmap(mem) })
	for _, guard := range [][]byte{mem[:page], mem[page+pages*page:]} {
		if err := syscall.Mprotect(guard, syscall.PROT_NONE); err != nil {
			t.Fatal(err)
		}
	}
	return mem[page : page+pages*page]
}

// edge returns n values at the start or the end of mem.
func edge[T any](mem []byte, n int, end bool) []T {
	i := 0
	if end {
		i = len(mem) - n*int(unsafe.Sizeof(*new(T)))
	}
	return unsafe.Slice((*T)(unsafe.Pointer(&mem[i])), n)
}

// TestGuardPages puts arguments and results next to memory that crashes the program when a kernel touches it.
func TestGuardPages(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	mx, my, mdst := guarded(t, 1), guarded(t, 1), guarded(t, 1)
	for i := range 40_000 {
		n, p, q := 1+i%150, uint8(r.IntN(20)), uint8(r.IntN(20))
		x, y, dst := Column{edge[int64](mx, n, i&1 == 0), p}, Column{edge[int64](my, n, i&2 == 0), q}, edge[int64](mdst, n, i&4 == 0)
		shift := r.IntN(64)
		for i := range n {
			x.Coeffs[i], y.Coeffs[i] = int64(r.Uint64())>>shift, int64(r.Uint64())>>min(63, 80-shift)
		}
		a, b := Column{slices.Clone(x.Coeffs), p}, Column{slices.Clone(y.Coeffs), q}
		for op, f := range []func(Column, []int64, Column) (Column, error){Column.Add, Column.Sub, Column.Mul} {
			got, err := f(x, dst, y)
			want, werr := f(a, make([]int64, n), b)
			if err != werr || !slices.Equal(got.Coeffs, want.Coeffs) {
				t.Fatalf("operation %d on %v and %v: %v, %v; want %v, %v", op, a, b, got, err, want, werr)
			}
		}
		got, err := x.Dot(y)
		want, werr := a.Dot(b)
		sum, _ := x.Sum()
		if total, _ := a.Sum(); got != want || err != werr || sum != total {
			t.Fatalf("Dot and Sum of %v and %v: %v, %v, %v; want %v, %v, %v", a, b, got, err, sum, want, werr, total)
		}

		d := decimal(r.Uint64()>>r.IntN(64), r.Uint64()>>r.IntN(64)>>(i%2*63), uint32(p)|uint32(i>>1)<<31)
		s := d.String()
		in := edge[byte](mx, len(s), i&2 == 0)
		copy(in, s)
		if e, err := ParseBytes(in); err != nil || !e.Equal(d) {
			t.Fatalf("ParseBytes(%s): %v, %v", s, e, err)
		}
		if out := d.Append(in[:0]); string(out) != s || &out[0] != &in[0] {
			t.Fatalf("Append: %s, want %s", out, s)
		}

		values := edge[Decimal](mx, n, i&2 == 0)
		for j := range values {
			values[j] = Decimal{lo: r.Uint64() >> (shift | 4), flags: uint32(p&15) | uint32(j*i%3)&uint32(i>>3)}
		}
		total, err := Sum(d, values...)
		copied := slices.Clone(values)
		if want, werr := Sum(d, copied...); total != want || err != werr || Min(d, values...) != Min(d, copied...) || Max(d, values...) != Max(d, copied...) {
			t.Fatalf("Sum, Min or Max of %v and %v: %v, %v; want %v, %v", d, copied, total, err, want, werr)
		}
	}
}
