package record

// HeldEdgeCommand is the command that writes the hold of one declared edge, its time the epoch given. It is the
// line `sprint edges --holds` prints for that edge.
func HeldEdgeCommand(e SprintEdge, epoch int64) string { return sprintHoldLine(e, epoch) }

// HeldCloses says whether the snapshot verb's close form, given text, closes the item at one line of this snapshot,
// counted from 0. It asks the operation itself: that verb ends a section at a heading inside a code fence too, and
// may find the text in another line.
func HeldCloses(snapshot []byte, line int, text string) bool {
	lines := snapshotLinesOf(snapshot)
	res, refused := snapshotApply(lines, snapshotOp{Name: "close-item", A: text}, "", nil)
	if refused != nil {
		return false
	}
	at := 0
	for at < len(res.Lines) && res.Lines[at] == lines[at] {
		at++
	}
	return at == line
}
