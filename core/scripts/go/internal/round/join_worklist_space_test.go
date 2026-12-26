package round

import "testing"

// The white space of a fragment: the four separators below the space are in it, beside the ordinary ones.
func TestJoinWlSpaceTable(t *testing.T) {
	for r, want := range map[rune]bool{0x1c: true, 0x1d: true, 0x1e: true, 0x1f: true, ' ': true, '\t': true, '\n': true,
		0xa0: true, 0x3000: true, 0x1b: false, 'a': false, '0': false, 0x200b: false, 0x2060: false} {
		if joinWlSpace(r) != want {
			t.Errorf("U+%04X: got %v, want %v", r, !want, want)
		}
	}
}
