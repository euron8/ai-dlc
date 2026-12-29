package update

import "bytes"

// applyMarkLines is the number of each line of text that opens or ends a conflict of git's and that was, the committed
// text, does not hold: a file about conflicts keeps its own. The line between the two sides is left out, for a text can
// hold one like it.
func applyMarkLines(text, was []byte) (at []int) {
	own := map[string]bool{}
	for _, l := range bytes.Split(was, []byte("\n")) {
		own[string(l)] = true
	}
	for i, l := range bytes.Split(text, []byte("\n")) {
		if (bytes.HasPrefix(l, []byte("<<<<<<< ")) || bytes.HasPrefix(l, []byte(">>>>>>> "))) && !own[string(l)] {
			at = append(at, i+1)
		}
	}
	return at
}
