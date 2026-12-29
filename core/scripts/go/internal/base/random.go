package base

import "crypto/rand"

// RandomBytes is n bytes nobody can foresee, or an error and none.
func (w World) RandomBytes(n int) ([]byte, error) {
	fill := w.Random
	if fill == nil {
		fill = func(b []byte) error { _, err := rand.Read(b); return err }
	}
	b := make([]byte, n)
	if err := fill(b); err != nil {
		return nil, err
	}
	return b, nil
}
