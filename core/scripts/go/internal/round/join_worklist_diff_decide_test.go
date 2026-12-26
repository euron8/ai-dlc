package round

import (
	"slices"
	"strings"
	"testing"
)

// Must-not 43: the longest shared run is kept first, the first in the old text and then in the new among equals.
func TestJoinWlDiff(t *testing.T) {
	const eq, rep, del, ins = joinWlEqual, joinWlReplace, joinWlDelete, joinWlInsert
	for _, c := range []struct {
		name, old, now string
		want           []joinWlOp
	}{
		{"identical", "a b c", "a b c", []joinWlOp{{eq, 0, 3, 0, 3}}},
		{"both empty", "", "", nil},
		{"old empty", "", "a b", []joinWlOp{{ins, 0, 0, 0, 2}}},
		{"new empty", "a b", "", []joinWlOp{{del, 0, 2, 0, 0}}},
		{"nothing shared", "a b", "c", []joinWlOp{{rep, 0, 2, 0, 1}}},
		{"one line replaced", "a b c", "a z c", []joinWlOp{{eq, 0, 1, 0, 1}, {rep, 1, 2, 1, 2}, {eq, 2, 3, 2, 3}}},
		{"one line made two", "a b c", "a y z c", []joinWlOp{{eq, 0, 1, 0, 1}, {rep, 1, 2, 1, 3}, {eq, 2, 3, 3, 4}}},
		{"inserted at both ends", "a b", "p a b q", []joinWlOp{{ins, 0, 0, 0, 1}, {eq, 0, 2, 1, 3}, {ins, 2, 2, 3, 4}}},
		{"deleted at both ends", "p a b q", "a b", []joinWlOp{{del, 0, 1, 0, 0}, {eq, 1, 3, 0, 2}, {del, 3, 4, 2, 2}}},
		{"a repeated line, one gone", "x y x", "x x", []joinWlOp{{eq, 0, 1, 0, 1}, {del, 1, 2, 1, 1}, {eq, 2, 3, 1, 2}}},
		{"a run broken by other lines is two runs", "a z z b", "a b", []joinWlOp{{eq, 0, 1, 0, 1}, {del, 1, 3, 1, 1}, {eq, 3, 4, 1, 2}}},
		{"a repeated old line, the first is kept", "x x", "x", []joinWlOp{{eq, 0, 1, 0, 1}, {del, 1, 2, 1, 1}}},
		{"a repeated new line, the first is kept", "x", "a x x", []joinWlOp{{ins, 0, 0, 0, 1}, {eq, 0, 1, 1, 2}, {ins, 1, 1, 2, 3}}},
		{"two lines swapped, the first old one is kept", "a b", "b a", []joinWlOp{{ins, 0, 0, 0, 1}, {eq, 0, 1, 1, 2}, {del, 1, 2, 2, 2}}},
		{"a block moved down", "m n p q r", "q r m n p", []joinWlOp{{ins, 0, 0, 0, 2}, {eq, 0, 3, 2, 5}, {del, 3, 5, 5, 5}}},
		{"a longer run beats an earlier one", "x a b x c", "x c x a b", []joinWlOp{{ins, 0, 0, 0, 2}, {eq, 0, 3, 2, 5}, {del, 3, 5, 5, 5}}},
		{"both sides of a kept run", "a k l m b c", "a z k l m c", []joinWlOp{{eq, 0, 1, 0, 1}, {ins, 1, 1, 1, 2}, {eq, 1, 4, 2, 5}, {del, 4, 5, 5, 5}, {eq, 5, 6, 5, 6}}},
	} {
		if got := joinWlDiff(joinWlTestWords(c.old), joinWlTestWords(c.now)); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", c.name, got, c.want)
		}
	}
}

// Must-not 43: a line that is most of a long text is matched like any other, below 200 lines and above.
func TestJoinWlDiffCommonLine(t *testing.T) {
	for _, n := range []int{199, 200, 250} { // lines in the new text
		now := []string{"y"}
		for len(now) < n {
			now = append(now, "x")
		}
		want := []joinWlOp{{joinWlInsert, 0, 0, 0, 1}, {joinWlEqual, 0, 1, 1, 2}, {joinWlInsert, 1, 1, 2, n}}
		if got := joinWlDiff([]string{"x"}, now); !slices.Equal(got, want) {
			t.Errorf("%d lines: %v", n, got)
		}
	}
}

func joinWlTestWords(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, " ")
}
