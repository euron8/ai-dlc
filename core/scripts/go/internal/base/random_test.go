package base_test

import (
	"bytes"
	"errors"
	"testing"

	"ai-dlc/internal/base"
)

// Without a source of its own a World asks the system: two answers of the length asked for, which differ. A source that fails gives
// no bytes, not those it had written.
func TestRandomBytes(t *testing.T) {
	var w base.World
	a, errA := w.RandomBytes(16)
	b, errB := w.RandomBytes(16)
	if errA != nil || errB != nil || len(a) != 16 || len(b) != 16 || bytes.Equal(a, b) {
		t.Errorf("%x %v, %x %v", a, errA, b, errB)
	}
	for _, fail := range []error{nil, errors.New("none")} {
		w.Random = func(b []byte) error { copy(b, "abcd"); return fail }
		got, err := w.RandomBytes(4)
		if want := map[bool]string{true: "abcd"}[fail == nil]; string(got) != want || err != fail {
			t.Errorf("a source ending with %v: %q %v", fail, got, err)
		}
	}
}
