package round

import (
	"strings"

	"ai-dlc/internal/base"
)

// The names of a repair round: what a record's or a directory's own name says about the round it belongs to.

const (
	joinNameRepair = "-repair-p"
	joinNameLane   = "-serial-repair-p"
)

// joinNameDigits: one or more bytes, every one 0-9.
func joinNameDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return false
		}
	}
	return s != ""
}

// JoinPartyName says whether a record's base name, a shard directory's name or an artifact is a party round's:
// less a `.md` and a `-repair` or `-repair-p<M>` at its end, it ends in `-party` or `-party-serial`.
func JoinPartyName(name string) bool {
	n := strings.TrimSuffix(name, ".md")
	if i := strings.LastIndex(n, joinNameRepair); i >= 0 && joinNamePassed(n) {
		n = n[:i]
	} else {
		n = strings.TrimSuffix(n, "-repair")
	}
	return strings.HasSuffix(n, "-party") || strings.HasSuffix(n, "-party-serial")
}

// joinNamePassed: a digit follows some `-repair-p` of the name.
func joinNamePassed(n string) bool {
	for {
		i := strings.Index(n, joinNameRepair)
		if i < 0 {
			return false
		}
		n = n[i+len(joinNameRepair):]
		if n != "" && base.IsDigitC(n[0]) {
			return true
		}
	}
}

// JoinLaneName is the lane round a round-one record is followed by: `<x>-repair-p<M>.md` gives `<x>-serial` and
// `<M>`, `<x>-repair.md` gives `<x>-serial` and `1`. A lane round's own record, a pass that is not a number and
// a name of neither shape give none.
func JoinLaneName(recordBase string) (artifact, pass string, ok bool) {
	n, md := strings.CutSuffix(recordBase, ".md")
	if !md || strings.Contains(n, joinNameLane) {
		return "", "", false
	}
	x, pass := "", "1"
	if i := strings.LastIndex(n, joinNameRepair); i >= 0 {
		x, pass = n[:i], n[i+len(joinNameRepair):]
	} else if x, ok = strings.CutSuffix(n, "-repair"); !ok {
		return "", "", false
	}
	if x == "" || !joinNameDigits(pass) {
		return "", "", false
	}
	return x + "-serial", pass, true
}

// joinNameLaneOf reads the name of a lane round's directory, `<x>-serial-repair-p<M>`: what stands before the last mark
// and the pass. ok is false for a name without the mark, with nothing before it, or with a pass that is not a number.
func joinNameLaneOf(name string) (x, pass string, ok bool) {
	i := strings.LastIndex(name, joinNameLane)
	if i < 1 || !joinNameDigits(name[i+len(joinNameLane):]) {
		return "", "", false
	}
	return name[:i], name[i+len(joinNameLane):], true
}

// joinNameCopies is where round one's section copies stand for a lane round's directory
// (`<x>-serial-repair-p<M>` beside `<x>-repair-p<M>`). A directory with no parent in its spelling, or of
// another name, has none.
func joinNameCopies(dir string) (sections string, ok bool) {
	at := strings.LastIndex(dir, "/")
	if at < 0 {
		return "", false
	}
	x, pass, ok := joinNameLaneOf(dir[at+1:])
	if !ok {
		return "", false
	}
	return dir[:at+1] + x + joinNameRepair + pass + "/sections", true
}

// JoinLaneUntold says whether the name of a shard directory carries a lane round's mark and joinNameCopies has no place
// for it: nothing stands before the mark, the pass is not a number, or the directory has no parent in its spelling. A
// caller does not take such a name for "no lane".
func JoinLaneUntold(dir string) bool {
	_, ok := joinNameCopies(dir)
	return !ok && strings.Contains(dir[strings.LastIndex(dir, "/")+1:], joinNameLane)
}

// joinNameSection: a numbered section copy, `<digits>.md`.
func joinNameSection(name string) bool {
	n, ok := strings.CutSuffix(name, ".md")
	return ok && joinNameDigits(n)
}
