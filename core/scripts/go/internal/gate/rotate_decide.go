package gate

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/record"
)

// rotatePreSeries is the archive of the verdicts that carry no series id.
const rotatePreSeries = "pre-series"

// rotateAsk is what a rotation is run with: a sprint, alone or with the exact series id to file under it, or
// the newest stamp of the verdicts with no series id.
type rotateAsk struct {
	Sprint, Series, Through string
	StateDir                string // "" for the project's own
	Apply                   bool
	Unread                  string // why the sprint archives could not be read; "" when they were
}

// archive is the name of the directory the verdicts go under.
func (a rotateAsk) archive() string {
	if a.Through != "" {
		return rotatePreSeries
	}
	return a.Sprint
}

// rotateArgs reads the arguments. why is what is wrong with them, "" for nothing.
func rotateArgs(args []string) (ask rotateAsk, why string) {
	values := map[string]*string{"--sprint": &ask.Sprint, "--series": &ask.Series, "--legacy-through": &ask.Through, "--state-dir": &ask.StateDir}
	for i := 0; i < len(args); i++ {
		if args[i] == "--apply" {
			ask.Apply = true
			continue
		}
		v := values[args[i]]
		switch {
		case v == nil:
			return ask, fmt.Sprintf("unknown argument %q", args[i])
		case i+1 == len(args) || args[i+1] == "":
			return ask, args[i] + " needs a value"
		case *v != "":
			return ask, args[i] + " is given twice"
		}
		i++
		*v = args[i]
	}
	_, sprintOK := rotateNumber(ask.Sprint)
	switch {
	case ask.Through != "" && (ask.Sprint != "" || ask.Series != ""):
		return ask, "--legacy-through takes neither --sprint nor --series"
	case ask.Through != "" && rotateStamp(ask.Through) != ask.Through:
		return ask, fmt.Sprintf("--legacy-through must be a stamp like 20260811T000000Z, not %q", ask.Through)
	case ask.Through == "" && ask.Sprint == "":
		return ask, "one of --sprint and --legacy-through is needed"
	case ask.Through == "" && !sprintOK:
		return ask, fmt.Sprintf("--sprint must be s<N>, not %q", ask.Sprint)
	case ask.Series != "" && rotateIDWrong(ask.Series) != "":
		return ask, "--series " + rotateIDWrong(ask.Series)
	case ask.Series != "" && !rotateUnmovable(ask.Series):
		return ask, fmt.Sprintf("--series '%s' carries a -s<N>- token, so --sprint already selects it: run --sprint with that sprint", ask.Series)
	}
	return ask, ""
}

// rotateNumber is N of the word s<N>. Digits alone are a number, and at most nine of them.
func rotateNumber(word string) (n int, ok bool) {
	digits, ok := strings.CutPrefix(word, "s")
	if !ok || !isDigits(digits) || len(digits) > 9 {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	return n, err == nil
}

// rotateStamp is the stamp a verdict's stem ends with, by which the live pass is picked; "" for a stem that
// ends with none.
func rotateStamp(stem string) string {
	s := stem[strings.LastIndexByte(stem, '-')+1:]
	if len(s) == 16 && isDigits(s[:8]) && s[8] == 'T' && isDigits(s[9:15]) && s[15] == 'Z' {
		return s
	}
	return ""
}

// rotateIDWrong is why a series id cannot be printed in a command and given back as it is, "" when it can.
func rotateIDWrong(id string) string {
	if !utf8.ValidString(id) {
		return "is not valid UTF-8"
	}
	if strings.ContainsFunc(id, func(r rune) bool { return r < ' ' && r != '\t' || r == 0x7f }) {
		return "holds a control character"
	}
	return ""
}

// rotateSprints is the sprints whose --sprint selects a series id: its s<N> fields with a dash on both sides.
func rotateSprints(id string) (out []string) {
	fields := strings.Split(id, "-")
	for i, f := range fields {
		if _, ok := rotateNumber(f); ok && i > 0 && i < len(fields)-1 {
			out = append(out, f)
		}
	}
	return out
}

// rotateUnmovable says that no --sprint selects a verdict with this series id; "" is a verdict with none.
func rotateUnmovable(id string) bool { return len(rotateSprints(id)) == 0 }

// rotateVerdict is a live verdict as a rotation needs it.
type rotateVerdict struct {
	Stem, Stamp, Series string
	Fails               []string // the checks that do not pass, a waived one too
}

func (v rotateVerdict) file() string { return v.Stem + record.AdjudVerdictSuffix }

// stranded says that no --sprint moves the verdict and that it fails.
func (v rotateVerdict) stranded() bool { return len(v.Fails) > 0 && rotateUnmovable(v.Series) }

// rotateRead takes a verdict over. why is what keeps the file from being one, "" for nothing.
func rotateRead(stem string, v record.AdjudVerdict) (out rotateVerdict, why string) {
	out = rotateVerdict{Stem: stem, Stamp: rotateStamp(stem)}
	switch v.GateSeriesID.Kind {
	case record.AdjudAbsent, record.AdjudNull:
	case record.AdjudText:
		out.Series = v.GateSeriesID.Text
		if wrong := rotateIDWrong(out.Series); wrong != "" {
			return out, "its gate_series_id " + wrong
		}
	default:
		return out, "its gate_series_id is " + v.GateSeriesID.Kind.String() + ", not text"
	}
	if v.VerdictsKind != record.AdjudList {
		return out, "its list of verdicts is " + v.VerdictsKind.String()
	}
	for _, r := range v.Verdicts {
		if r.Verdict.Is(record.AdjudPass) {
			continue
		}
		name := r.CheckID.Text
		if name == "" {
			name = "(a row with check id " + strconv.Quote(string(r.CheckID.Raw)) + ")"
		}
		if !r.Verdict.Is(record.AdjudFail) && !r.Verdict.Is(record.AdjudWaived) {
			name += " (its verdict is no known word)"
		}
		out.Fails = append(out.Fails, clip(oneLine(name), 120))
	}
	return out, ""
}

// rotateSelect parts the live verdicts into those the rotation moves and those that stay.
func rotateSelect(ask rotateAsk, live []rotateVerdict) (move, stay []rotateVerdict) {
	for _, v := range live {
		var take bool
		switch {
		case ask.Through != "":
			take = v.Series == "" && v.Stamp != "" && v.Stamp <= ask.Through
		case ask.Series != "":
			take = v.Series == ask.Series
		default:
			take = contains(rotateSprints(v.Series), ask.Sprint)
		}
		if take {
			move = append(move, v)
		} else {
			stay = append(stay, v)
		}
	}
	return move, stay
}

// rotateIsVerdict says whether a name in the live directory is a verdict's. A name that opens with a dot is
// not: no reader of the live pass sees it.
func rotateIsVerdict(name string) bool {
	return strings.HasSuffix(name, record.AdjudVerdictSuffix) && name[0] != '.'
}

// rotateSidecars is the names in the live directory that go with the moved verdicts. A sidecar is named
// <stem>.<anything>, and belongs to the verdict with the longest such stem.
func rotateSidecars(names []string, move, stay []rotateVerdict) (out []string) {
	moves := map[string]bool{}
	for _, v := range stay {
		moves[v.Stem] = false
	}
	for _, v := range move {
		moves[v.Stem] = true
	}
	for _, n := range names {
		if rotateIsVerdict(n) {
			continue
		}
		for i := len(n) - 1; i > 0; i-- {
			if n[i] != '.' {
				continue
			}
			if goes, known := moves[n[:i]]; known {
				if goes {
					out = append(out, n)
				}
				break
			}
		}
	}
	return out
}

// rotateSurvivor is the verdict that would be the live pass among those that stay. Of several with one stamp
// it is one that is stranded, if there is one: which of them a reader takes is not known here.
func rotateSurvivor(stay []rotateVerdict) (out rotateVerdict, ok bool) {
	for _, v := range stay {
		if v.Stamp != "" && (v.Stamp > out.Stamp || v.Stamp == out.Stamp && v.stranded() && !out.stranded()) {
			out, ok = v, true
		}
	}
	return out, ok
}

// What a rotation would do to the live pass.
type rotateStrand int

const (
	rotateFree    rotateStrand = iota // nothing a later step could not undo
	rotateStrands                     // a stranded verdict is or becomes the live pass
	rotateTied                        // the same, and moving the other one first is refused for the same reason
)

// rotateJudge judges what a rotation leaves as the live pass. The close of a sprint leaves no stranded
// verdict there; a step that moves one series, or the verdicts with none, is refused only when it makes the
// stranded one the live pass. A verdict of the same stamp may have been the live pass, so a tie counts.
func rotateJudge(ask rotateAsk, move []rotateVerdict, left rotateVerdict) rotateStrand {
	if !left.stranded() {
		return rotateFree
	}
	if ask.Series == "" && ask.Through == "" {
		return rotateStrands
	}
	out, top := rotateFree, ""
	for _, v := range move {
		if v.Stamp >= left.Stamp {
			out = rotateStrands
		}
		top = max(top, v.Stamp)
	}
	for _, v := range move {
		if out == rotateStrands && top == left.Stamp && v.Stamp == top && v.stranded() {
			return rotateTied
		}
	}
	return out
}

// rotateSeries is the live verdicts of one series that no --sprint selects.
type rotateSeries struct {
	ID             string
	Newest, Oldest string // stamps; Oldest is "" when a member has none
	Fails          bool   // the newest member fails; with no stamp at all, any member
	Files          []string
}

// rotateGroups is the series no --sprint selects, the one whose newest member is oldest first. Moved in that
// order, the newest verdict stays the live pass until its own series goes.
func rotateGroups(live []rotateVerdict) (out []rotateSeries) {
	at := map[string]int{}
	for _, v := range live {
		if v.Series == "" || !rotateUnmovable(v.Series) {
			continue
		}
		i, known := at[v.Series]
		if !known {
			i, at[v.Series] = len(out), len(out)
			out = append(out, rotateSeries{ID: v.Series, Newest: v.Stamp, Oldest: v.Stamp})
		}
		g := &out[i]
		if v.Stamp > g.Newest {
			g.Newest, g.Fails = v.Stamp, false
		}
		if v.Stamp == g.Newest && len(v.Fails) > 0 {
			g.Fails = true
		}
		g.Oldest = min(g.Oldest, v.Stamp)
		g.Files = append(g.Files, v.file())
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Newest != b.Newest {
			return a.Newest < b.Newest
		}
		if a.Oldest != b.Oldest {
			return a.Oldest < b.Oldest
		}
		return a.ID < b.ID
	})
	return out
}
