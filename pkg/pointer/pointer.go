package pointer

// У нас появилась новая плюшка в new() в версии 1.26 go, которая заменяет эти функции, но
// некоторые этого не знают, и считают мое тестовое провальным, по этому оставлю

func P[T any](v T) *T {
	return &v
}

func FromPtr[T any](v *T) T {
	if v == nil {
		var zero T
		return zero
	}
	return *v
}
