package grecimal

import (
	"slices"
	"testing"
)

// TestColumnKernels checks how far the kernels get, because one that stops too early changes only the speed. The
// blocks of the int32 kernels start in rows 0, 64, 192, 448 and so on. A miss must not affect the next call.
func TestColumnKernels(t *testing.T) {
	x, dst := make([]int64, 1024), make([]int64, 1024)
	for _, tc := range []struct {
		row, rows int
		value     int64
	}{{57, 0, -1<<31 - 1}, {0, 1024, 1<<31 - 1}, {67, 64, 1 << 31}, {444, 192, 1 << 40}, {958, 704, -1 << 62}, {1023, 1024, -1 << 31}} {
		clear(x)
		x[tc.row] = tc.value
		_, got := dot32(x, x)
		rows := []int{got, mix32(dst, x, x, 1e9, addRows), mix32(dst, x, x, -1e9, subRows), mix32(dst, x, x, 0, mulRows)}
		if slices.Min(rows) != tc.rows || slices.Max(rows) != tc.rows {
			t.Errorf("%d in row %d: the int32 kernels stop after %v rows, want %d", tc.value, tc.row, rows, tc.rows)
		}
	}
	x[1023], x[513], x[514] = 0, -1<<63/1_000_000_000, 1<<63/1_000_000_000
	if got := mix64(dst, x, x, 1e9, (1<<63-1)/1_000_000_000, subRows); got != 1024 {
		t.Errorf("mix64 stops after %d rows", got)
	}
	// dst may even begin before x: the exact kernels read a row before they write it.
	shifted, ones := make([]int64, 1032), slices.Repeat([]int64{1}, 1024)
	shifted[208] = 1 << 40
	want := slices.Clone(shifted[8:])
	if got, err := (Column{shifted[8:], 0}).Mul(shifted, Column{ones, 0}); err != nil || !slices.Equal(got.Coeffs, want) {
		t.Errorf("dst 8 rows before x: %v, %v", got, err)
	}
}

// TestColumnSlowMul runs the column tests with the other choice for slowMul.
func TestColumnSlowMul(t *testing.T) {
	for midr, want := range map[string]bool{"0x00000000413fd0c1\n": true, "0x00000000411fd401\n": false, "0x00000000c00fd0c1\n": false, "": false} {
		if got := isN1([]byte(midr), nil); got != want {
			t.Errorf("isN1(%q) = %v", midr, got)
		}
	}
	defer func(slow bool) { slowMul = slow }(slowMul)
	slowMul = !slowMul
	t.Run("Overflow", TestColumnOverflow)
	t.Run("Totals", TestColumnTotals)
	t.Run("Blocks", TestColumnBlocks)
	t.Run("MulLimit", TestColumnMulLimit)
	t.Run("EveryRow", TestColumnEveryRow)
}
