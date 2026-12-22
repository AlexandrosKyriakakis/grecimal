package grecimal

import "testing"

//go:noinline
func sumOnStack(values *[16]Decimal) (Decimal, error) {
	v := *values
	return Sum(v[0], v[1:]...)
}

//go:noinline
func descend(depth int, values *[16]Decimal) (Decimal, error) {
	var pad [48]byte
	pad[depth%48] = 1
	if depth == 0 {
		return sumOnStack(values)
	}
	d, err := descend(depth-1, values)
	pad[depth%48]++
	return d, err
}

// TestStackGrowth sums values that live on a goroutine's own stack while that stack is about to move.
// Run it with GODEBUG=efence=1 as well: it unmaps old stacks, so a stale pointer faults.
func TestStackGrowth(t *testing.T) {
	var values [16]Decimal
	for i := range values {
		values[i] = MustNew(1<<40+int64(i), -2)
	}
	want := MustNew(16<<40+120, -2)
	for depth := range 1500 {
		done := make(chan struct{})
		go func() {
			defer close(done)
			if got, err := descend(depth, &values); err != nil || got != want {
				t.Errorf("depth %d: got %v, %v", depth, got, err)
			}
		}()
		<-done
	}
}
