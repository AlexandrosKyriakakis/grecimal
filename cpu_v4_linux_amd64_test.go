//go:build amd64.v4

package grecimal

import "testing"

// TestColumnsWithoutIFMA runs the tests of Dot with the kernels that Skylake and Cascade Lake use.
func TestColumnsWithoutIFMA(t *testing.T) {
	defer func(v bool) { hasIFMA = v }(hasIFMA)
	hasIFMA = false
	t.Run("Columns", TestColumns)
	t.Run("Totals", TestColumnTotals)
	t.Run("DotLarge", TestColumnDotLarge)
}
