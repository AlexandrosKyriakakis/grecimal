//go:build !race

package grecimal

func raceRead[T any]([]T)  {}
func raceWrite[T any]([]T) {}
