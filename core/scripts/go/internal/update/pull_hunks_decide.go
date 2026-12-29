package update

import (
	"bytes"
	"fmt"

	"ai-dlc/internal/base"
)

// pullHunk is the two sides of one conflict, without the marks.
type pullHunk struct{ Ours, Theirs []byte }

func pullHunksOf(both []byte) (out []pullHunk) {
	var h pullHunk
	side := 0
	for _, l := range sectLines(both) {
		switch {
		case bytes.HasPrefix(l, []byte("<<<<<<< ")):
			h, side = pullHunk{}, 1
		case side > 0 && bytes.HasPrefix(l, []byte(">>>>>>> ")):
			out, side = append(out, h), 0
		case side == 1 && bytes.HasPrefix(l, []byte("||||||| ")): // git's diff3 style: the text both came from follows
			side = 3
		case (side == 1 || side == 3) && bytes.Equal(bytes.TrimRight(l, "\r\n"), []byte("=======")):
			side = 2
		case side == 1:
			h.Ours = append(h.Ours, l...)
		case side == 2:
			h.Theirs = append(h.Theirs, l...)
		}
	}
	return out
}

// pullHunkSide says which side of each conflict the text now holds: "ours", "theirs", or "blend" for a text of its own or for a
// file that took the one here and the other there. "" is not known: every text holds an empty side.
func pullHunkSide(both, now []byte) string {
	side := ""
	for _, h := range pullHunksOf(both) {
		ours, theirs := pullHolds(now, h.Ours), pullHolds(now, h.Theirs)
		if ours && theirs && len(h.Ours) > 0 && len(h.Theirs) > 0 { // one of them may only be a part of the other
			ours, theirs = !pullHolds(h.Theirs, h.Ours), !pullHolds(h.Ours, h.Theirs)
		}
		took := "blend"
		switch {
		case len(h.Ours) == 0 && !theirs, len(h.Theirs) == 0 && !ours: // left out, or written anew: it cannot be told
			return ""
		case ours && (!theirs || len(h.Theirs) == 0) && len(h.Ours) > 0:
			took = "ours"
		case theirs && (!ours || len(h.Ours) == 0) && len(h.Theirs) > 0:
			took = "theirs"
		}
		if side == "" {
			side = took
		}
		if took != side {
			return "blend"
		}
	}
	return side
}

// pullHolds says whether the lines of part, whole and in their order, stand in text.
func pullHolds(text, part []byte) bool {
	whole := func(b []byte) []byte {
		if len(b) > 0 && b[len(b)-1] != '\n' {
			b = append(bytes.Clone(b), '\n')
		}
		return append([]byte("\n"), b...)
	}
	return bytes.Contains(whole(text), whole(part))
}

// pullHunkDecision is the row of an override's conflict that is settled. retired: the update took the file away, on the session's word.
func pullHunkDecision(row KeyLedgerRow, both, now []byte, there, retired bool, was string) ApplyDecision {
	d := ApplyDecision{Kind: row.Family, Path: base.ShownName(row.Path), Digest: row.Digest, Decider: "model", Verdict: "settled",
		Evidence: "the release and this override changed the same lines"}
	switch side := pullHunkSide(both, now); {
	case !there && !retired:
		d.Verdict, d.Evidence = "gone", d.Evidence+", and no override has this name now. One that was only renamed is not followed here"
	case !there:
		d.Verdict, d.Evidence = "retired", d.Evidence+", and the override is gone"
	case side == "ours":
		d.Verdict, d.Evidence = side, d.Evidence+"; the project's stand"
	case side == "theirs":
		d.Verdict, d.Evidence = side, d.Evidence+"; the release's stand"
	case side == "blend":
		d.Verdict, d.Evidence = side, d.Evidence+"; it holds a text joined from the two"
	}
	if len(both) > 0 {
		d.Evidence += ". Both sides: `git show " + row.State + "`" + pullBlobKept
	}
	if was != "" {
		d.Evidence += ". The override before this update: `git show " + was + "`" + pullBlobKept
	}
	return d
}

// pullEarlierTaken is the row of a conflict that an earlier engine asked about and that nothing in the report answers for.
func pullEarlierTaken(row KeyLedgerRow, was string) ApplyDecision {
	say := "an earlier engine asked about this file, and the update went on with it as it stands"
	if was != "" {
		say += ". The file before this update: `git show " + was + "`" + pullBlobKept
	}
	return ApplyDecision{Kind: row.Family, Path: base.ShownName(row.Path), Digest: row.Digest, Decider: "model", Verdict: "as it stands", Evidence: say}
}

// pullConflictWords says where a merge left a conflict, line being the first of its marks, and what is done about it.
func pullConflictWords(rel string, line int) string {
	return fmt.Sprintf("the release and the override changed the same lines, from %s:%d on. Settle each conflict now by what you recommend, take the marks out, and stamp the override as its HARD row says. The finish records which side stands",
		base.ShownName(rel), line)
}
