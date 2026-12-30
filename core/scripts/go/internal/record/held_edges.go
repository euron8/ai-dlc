package record

import "strings"

// HeldEdgeCommand is the command that writes the hold of one declared edge, its time the epoch given. It is the
// line `sprint edges --holds` prints for that edge.
func HeldEdgeCommand(e SprintEdge, epoch int64) string { return sprintHoldLine(e, epoch) }

// HeldCloseArgs is the arguments of the snapshot verb that remove the item at one line of this snapshot, counted from
// 0, and nothing else; nil when no form does. short names the hold, and whole is its line. Each form is asked of the
// verb's own argument reader and operation: the verb may find a text in another line, and it ends a section at a heading
// inside a code fence too, so the section named is the one the verb takes the line to be in.
func HeldCloseArgs(snapshot []byte, line int, short, whole string) []string {
	lines := snapshotLinesOf(snapshot)
	section := ""
	for i := 0; i < line && i < len(lines); i++ {
		if snapshotIsHeading(lines[i]) {
			section = snapshotHeadText(lines[i])
		}
	}
	for _, args := range [][]string{
		{"--close-item", short},
		{"--close-item", strings.TrimPrefix(whole, "- ")},
		{"--line-delete", section, whole},
		{"--key-delete", section, "held"}, // the section's only line with that key, quoted whole in a note
	} {
		if call, bad := snapshotParseArgs(args); bad == nil && len(call.Ops) == 1 && heldRemoves(lines, line, call.Ops[0]) {
			return args
		}
	}
	return nil
}

// heldRemoves says whether one removing operation is taken and the first line it removes is the one asked about.
func heldRemoves(lines []string, line int, op snapshotOp) bool {
	res, refused := snapshotApply(lines, op, "", nil)
	if refused != nil {
		return false
	}
	at := 0
	for at < len(res.Lines) && res.Lines[at] == lines[at] {
		at++
	}
	return at == line
}
