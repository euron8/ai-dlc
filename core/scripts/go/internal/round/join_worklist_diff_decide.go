package round

import "slices"

// The kinds of a joinWlOp.
const (
	joinWlEqual   = "equal"
	joinWlReplace = "replace"
	joinWlDelete  = "delete"
	joinWlInsert  = "insert"
)

// joinWlOp says what became of the old lines Old0 up to Old1: the new lines New0 up to New1. Counting starts
// at 0 and the second number of a pair is not included.
type joinWlOp struct {
	Kind                   string
	Old0, Old1, New0, New1 int
}

// joinWlBlock is a run of Size lines that stands at Old and at New alike.
type joinWlBlock struct{ Old, New, Size int }

// joinWlDiff compares two texts line by line. The longest run the two share is kept (of runs of one length the
// first in the old text, then the first in the new), then the longest on each side of it, and so on; what
// lies between two kept runs was replaced, deleted or inserted.
func joinWlDiff(old, now []string) []joinWlOp {
	at := map[string][]int{} // where each new line stands
	for j, l := range now {
		at[l] = append(at[l], j)
	}
	where := make([][]int, len(old)) // where each old line stands among the new
	for i, l := range old {
		where[i] = at[l]
	}
	var ops []joinWlOp
	i, j := 0, 0
	for _, b := range joinWlBlocks(where, len(now)) {
		kind := ""
		switch {
		case i < b.Old && j < b.New:
			kind = joinWlReplace
		case i < b.Old:
			kind = joinWlDelete
		case j < b.New:
			kind = joinWlInsert
		}
		if kind != "" {
			ops = append(ops, joinWlOp{kind, i, b.Old, j, b.New})
		}
		i, j = b.Old+b.Size, b.New+b.Size
		if b.Size > 0 {
			ops = append(ops, joinWlOp{joinWlEqual, b.Old, i, b.New, j})
		}
	}
	return ops
}

// joinWlBlocks is every kept run in order, and an empty run at the two ends.
func joinWlBlocks(where [][]int, lenNew int) []joinWlBlock {
	type span struct{ old0, old1, new0, new1 int }
	prev, row := make([]int, lenNew+1), make([]int, lenNew+1)
	var found []joinWlBlock
	todo := []span{{0, len(where), 0, lenNew}}
	for len(todo) > 0 {
		s := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		b := joinWlLongest(where, s.old0, s.old1, s.new0, s.new1, prev, row)
		if b.Size == 0 {
			continue
		}
		found = append(found, b)
		if s.old0 < b.Old && s.new0 < b.New {
			todo = append(todo, span{s.old0, b.Old, s.new0, b.New})
		}
		if b.Old+b.Size < s.old1 && b.New+b.Size < s.new1 {
			todo = append(todo, span{b.Old + b.Size, s.old1, b.New + b.Size, s.new1})
		}
	}
	slices.SortFunc(found, func(x, y joinWlBlock) int { return x.Old - y.Old })
	return append(found, joinWlBlock{len(where), lenNew, 0})
}

// joinWlLongest is the longest run shared by the old lines old0 up to old1 and the new lines new0 up to new1.
// prev and row are work space, one longer than the new text, all zero before and after.
func joinWlLongest(where [][]int, old0, old1, new0, new1 int, prev, row []int) joinWlBlock {
	best := joinWlBlock{old0, new0, 0}
	for i := old0; i < old1; i++ {
		// prev[j+1] is the length of the shared run that ends at old line i-1 and new line j.
		for _, j := range where[i] {
			if j < new0 {
				continue
			}
			if j >= new1 {
				break
			}
			n := prev[j] + 1
			row[j+1] = n
			if n > best.Size {
				best = joinWlBlock{i - n + 1, j - n + 1, n}
			}
		}
		if i > old0 {
			joinWlClear(prev, where[i-1])
		}
		prev, row = row, prev
	}
	if old1 > old0 {
		joinWlClear(prev, where[old1-1])
	}
	return best
}

func joinWlClear(row []int, at []int) {
	for _, j := range at {
		row[j+1] = 0
	}
}
