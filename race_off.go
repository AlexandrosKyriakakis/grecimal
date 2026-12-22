//go:build !race

package grecimal

const race = false

func raceRead[T any]([]T)  {}
func raceWrite[T any]([]T) {}
