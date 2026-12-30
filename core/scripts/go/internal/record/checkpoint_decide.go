package record

import (
	"fmt"
	"strings"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
)

// The five words a check's verdict can be. PASS, SKIP and WAIVED settle a check: a resumed gate does not
// judge it again. FAIL and PENDING do not: the gate still has to act on them.
const (
	CheckpointPass    = "PASS"
	CheckpointFail    = "FAIL"
	CheckpointSkip    = "SKIP"
	CheckpointPending = "PENDING"
	CheckpointWaived  = "WAIVED"
)

// CheckpointRow is one check's verdict at one nonce, as a ledger holds it:
// id<TAB>verdict<TAB>UTC time<TAB>note. A row on disk with fewer fields has the rest empty.
type CheckpointRow struct {
	ID, Verdict, At, Note string
}

// CheckpointSettles says whether a verdict narrows a resume.
func CheckpointSettles(verdict string) bool {
	return verdict == CheckpointPass || verdict == CheckpointSkip || verdict == CheckpointWaived
}

func checkpointIsVerdict(v string) bool {
	return CheckpointSettles(v) || v == CheckpointFail || v == CheckpointPending
}

var (
	checkpointTokenRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	// The gate types and the stamp an open accepts: the adjudication schema's own nonce pattern.
	checkpointCanonicalRE = regexp.MustCompile(`^(planning|story|implementation|sprint-review|retro)-[0-9]{8}T[0-9]{6}Z$`)
)

// checkpointNonceRefusal is why a nonce cannot name a ledger, "" when it can. It becomes a file name, so it
// is refused and never rewritten: a rewritten nonce reads back as a ledger with no rows.
func checkpointNonceRefusal(nonce string) string {
	if nonce == "" {
		return "--nonce is required: a verdict is valid only for the dispatch that produced it"
	}
	if !checkpointTokenRE.MatchString(nonce) || nonce[0] == '.' {
		return fmt.Sprintf("nonce %q is not a bare [A-Za-z0-9._-] token", nonce)
	}
	return ""
}

// checkpointOpenRefusal is why a nonce cannot be opened, "" when it can. Only an open asks for the full
// form; the other verbs must still reach a ledger that was opened earlier.
func checkpointOpenRefusal(nonce string) string {
	if r := checkpointNonceRefusal(nonce); r != "" {
		return r
	}
	if !checkpointCanonicalRE.MatchString(nonce) {
		return fmt.Sprintf("refusing to open nonce %q: the form is <gate_type>-YYYYMMDDTHHMMSSZ, gate_type one of planning, story, implementation, sprint-review, retro; nothing was written", nonce)
	}
	return ""
}

// checkpointRowRefusal is why a row cannot be recorded, "" when it can.
func checkpointRowRefusal(id, verdict string) string {
	switch {
	case id == "":
		return "put needs a check id"
	case !checkpointTokenRE.MatchString(id):
		return fmt.Sprintf("check id %q is not a bare [A-Za-z0-9._-] token", id)
	case verdict == "":
		return fmt.Sprintf("put needs a verdict for check %s: a row with none would record that the check was entered, not judged", id)
	case !checkpointIsVerdict(verdict):
		return fmt.Sprintf("unknown verdict %q for check %s: one of PASS FAIL SKIP PENDING WAIVED", verdict, id)
	}
	return ""
}

// checkpointNewRow builds the row a put writes. A tab or a line end in the note becomes a space.
func checkpointNewRow(id, verdict, note string, now time.Time) CheckpointRow {
	note = strings.NewReplacer("\t", " ", "\n", " ").Replace(strings.TrimRight(note, "\n"))
	return CheckpointRow{ID: id, Verdict: verdict, At: now.UTC().Format("2006-01-02T15:04:05Z"), Note: note}
}

// checkpointLastLines gives a ledger's lines with one line per id, the last one, in file order. Ids are
// compared as text: 1, 1.0 and 01 are three checks.
func checkpointLastLines(ledger []byte) []string {
	lines := strings.Split(string(ledger), "\n")
	last := map[string]int{}
	for i, l := range lines {
		last[checkpointLineID(l)] = i
	}
	var out []string
	for i, l := range lines {
		if l != "" && last[checkpointLineID(l)] == i {
			out = append(out, l)
		}
	}
	return out
}

func checkpointLineID(line string) string {
	id, _, _ := strings.Cut(line, "\t")
	return id
}

// checkpointLedgerWith is the ledger's new bytes once a row is recorded: every other id's last line as it
// was, then the row.
func checkpointLedgerWith(ledger []byte, row CheckpointRow) []byte {
	var b strings.Builder
	for _, l := range checkpointLastLines(ledger) {
		if checkpointLineID(l) != row.ID {
			b.WriteString(l + "\n")
		}
	}
	b.WriteString(strings.Join([]string{row.ID, row.Verdict, row.At, row.Note}, "\t") + "\n")
	return []byte(b.String())
}

func checkpointParseRows(ledger []byte) []CheckpointRow {
	var out []CheckpointRow
	for _, l := range checkpointLastLines(ledger) {
		f := append(strings.SplitN(l, "\t", 4), "", "", "")
		out = append(out, CheckpointRow{ID: f[0], Verdict: f[1], At: f[2], Note: f[3]})
	}
	return out
}

func checkpointRowLine(r CheckpointRow) string {
	return strings.Join([]string{r.ID, r.Verdict, r.At, r.Note}, "\t")
}

// CheckpointSettledIDs is the ids of the rows that settle their check, in row order.
func CheckpointSettledIDs(rows []CheckpointRow) []string {
	var out []string
	for _, r := range rows {
		if CheckpointSettles(r.Verdict) {
			out = append(out, r.ID)
		}
	}
	return out
}

// CheckpointOpenMark is the marker OPEN: the gate that is live. A marker that is there and names nothing
// has Present true and Nonce "".
type CheckpointOpenMark struct {
	Present bool
	Nonce   string
}

// checkpointLeftNote is LEFT's fourth field once the lead was told.
const checkpointLeftNote = "noted"

// CheckpointLeftMark is the marker LEFT: a gate that was closed because the lead moved to another step file.
type CheckpointLeftMark struct {
	Present  bool
	Nonce    string
	LeftTo   string // the step the lead moved to
	GateStep string // the gate's own step; "" or "-" when not known
	Noted    bool   // a recovery already told the lead
}

// CheckpointStepMark is the marker STEP: the step file the lead is in, and the session that entered it.
type CheckpointStepMark struct {
	Present       bool
	Step, Session string
}

func checkpointFirstLine(b []byte) string {
	l, _, _ := strings.Cut(string(b), "\n")
	return l
}

func checkpointParseOpen(b []byte) CheckpointOpenMark {
	nonce := strings.Map(func(r rune) rune {
		if strings.ContainsRune(" \t\r\v\f", r) {
			return -1
		}
		return r
	}, checkpointFirstLine(b))
	return CheckpointOpenMark{Present: true, Nonce: nonce}
}

func checkpointParseLeft(b []byte) CheckpointLeftMark {
	f := append(strings.Split(checkpointFirstLine(b), "\t"), "", "", "")
	return CheckpointLeftMark{Present: true, Nonce: f[0], LeftTo: f[1], GateStep: f[2], Noted: f[3] == checkpointLeftNote}
}

func checkpointParseStep(b []byte) CheckpointStepMark {
	step, session, _ := strings.Cut(strings.Trim(checkpointFirstLine(b), "\t"), "\t")
	return CheckpointStepMark{Present: true, Step: step, Session: strings.TrimLeft(session, "\t")}
}

// checkpointReopens says whether a put or a done at a nonce re-opens its gate: LEFT names the nonce and no
// gate is open. Any OPEN marker, an empty one too, is another gate's and is never overwritten.
func checkpointReopens(open CheckpointOpenMark, left CheckpointLeftMark, nonce string) bool {
	return !open.Present && left.Present && nonce != "" && left.Nonce == nonce
}

// checkpointReopenStep is what a re-open writes to STEP: the gate's own step with the session STEP carries.
// Without it the lead's next Read of the gate's own step reads as leaving again. write is false when LEFT
// does not know the gate's step, or STEP is not there or names no session: nothing is made up.
func checkpointReopenStep(left CheckpointLeftMark, step CheckpointStepMark) (text string, write bool) {
	switch left.GateStep {
	case "", "-", checkpointLeftNote:
		return "", false
	}
	if !step.Present || step.Session == "" {
		return "", false
	}
	return left.GateStep + "\t" + step.Session + "\n", true
}

type checkpointCloseMove struct {
	RemoveOpen, RemoveLeft bool
	Refusal                string
}

// checkpointCloseDecide decides a close. Only the open gate's own nonce may close it; a close with no gate
// open is done already. LEFT goes when it names the nonce.
func checkpointCloseDecide(open CheckpointOpenMark, left CheckpointLeftMark, nonce string) checkpointCloseMove {
	if open.Present && open.Nonce != nonce {
		is := open.Nonce
		if is == "" {
			is = "unknown: the marker names none"
		}
		return checkpointCloseMove{Refusal: fmt.Sprintf("%s is not the open gate (open: %s); nothing was closed", nonce, is)}
	}
	return checkpointCloseMove{RemoveOpen: open.Present, RemoveLeft: left.Present && left.Nonce == nonce}
}

// CheckpointFlight is the state of the gate that is under way.
type CheckpointFlight string

const (
	CheckpointIdle    CheckpointFlight = ""     // no gate is under way
	CheckpointIsOpen  CheckpointFlight = "OPEN" // a gate is open
	CheckpointWasLeft CheckpointFlight = "LEFT" // a gate was left and re-opens on its next put or done
)

func checkpointFlightOf(open CheckpointOpenMark, left CheckpointLeftMark) (CheckpointFlight, string) {
	switch {
	case open.Present:
		return CheckpointIsOpen, open.Nonce
	case left.Present:
		return CheckpointWasLeft, left.Nonce
	}
	return CheckpointIdle, ""
}

// CheckpointLeaving is what a hook knows when it finds that the lead moved on from an open gate.
type CheckpointLeaving struct {
	Nonce    string // the gate that was left
	LeftTo   string // the step the lead moved to
	GateStep string // the gate's own step; "" when not known, written as "-"
	Session  string // the session, for STEP; "" leaves STEP as it is
	Noted    bool   // the caller tells the lead itself, so no later recovery does
}

type checkpointLeaveMove struct {
	Leave     bool
	Left      string // LEFT's new bytes
	Step      string // STEP's new bytes, "" to leave it
	Malformed string
}

// checkpointLeaveDecide decides a leave: only when the gate that is open is the one the caller saw. A gate
// closed or replaced since then was not left.
func checkpointLeaveDecide(open CheckpointOpenMark, l CheckpointLeaving) checkpointLeaveMove {
	if r := checkpointNonceRefusal(l.Nonce); r != "" {
		return checkpointLeaveMove{Malformed: r}
	}
	if l.LeftTo == "" || strings.ContainsAny(l.LeftTo+l.GateStep+l.Session, "\t\n") {
		return checkpointLeaveMove{Malformed: fmt.Sprintf("cannot record leaving gate %s: step %q, gate step %q, session %q", l.Nonce, l.LeftTo, l.GateStep, l.Session)}
	}
	if !open.Present || open.Nonce != l.Nonce {
		return checkpointLeaveMove{}
	}
	gateStep := l.GateStep
	if gateStep == "" {
		gateStep = "-"
	}
	m := checkpointLeaveMove{Leave: true, Left: l.Nonce + "\t" + l.LeftTo + "\t" + gateStep}
	if l.Noted {
		m.Left += "\t" + checkpointLeftNote
	}
	m.Left += "\n"
	if l.Session != "" {
		m.Step = l.LeftTo + "\t" + l.Session + "\n"
	}
	return m
}

// checkpointStepText is STEP's bytes for a step the lead entered. text is "" when there is nothing to write:
// a step or a session that is not known writes no STEP.
func checkpointStepText(step, session string) (text, malformed string) {
	if strings.ContainsAny(step+session, "\t\n") {
		return "", fmt.Sprintf("cannot record step %q of session %q", step, session)
	}
	if step == "" || session == "" {
		return "", ""
	}
	return step + "\t" + session + "\n", ""
}

// checkpointStepWrites says whether an entry of a step may be written to STEP. With no gate open it is the
// lead's position. While a gate is open STEP stays on the gate's own step and only its session may change:
// moving it would make the lead's next Read of the gate's own step read as leaving the gate.
func checkpointStepWrites(open CheckpointOpenMark, now CheckpointStepMark, step string) bool {
	return open.Nonce == "" || now.Step == step
}

// checkpointLeftNoted is LEFT's new bytes once the lead was told of the gate at nonce. write is false when a
// gate is open, when LEFT is not there or names another gate (one the lead was not told of) or no step, and
// when it is noted already.
func checkpointLeftNoted(open CheckpointOpenMark, left CheckpointLeftMark, nonce string) (text string, write bool) {
	if open.Present || nonce == "" || left.Nonce != nonce || left.LeftTo == "" || left.Noted {
		return "", false
	}
	gateStep := left.GateStep
	if gateStep == "" {
		gateStep = "-"
	}
	return strings.Join([]string{left.Nonce, left.LeftTo, gateStep, checkpointLeftNote}, "\t") + "\n", true
}

type checkpointArgs struct {
	Nonce, Root string
	Words       []string
}

// checkpointForm is what a verb's command line may hold.
type checkpointForm struct {
	Nonce bool // --nonce is required; without it, not accepted
	Row   bool // the words are a check id, a verdict and a note of any length; without it, no word is accepted
}

// checkpointParseArgs reads a command line, options before or after the words. An option is given once. A
// note's words may start with "--" as long as they are not one of the two options.
func checkpointParseArgs(args []string, form checkpointForm) (got checkpointArgs, refusal string) {
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		inNote := form.Row && len(got.Words) >= 2
		switch {
		case a == "--root" || a == "--nonce" && form.Nonce:
			if seen[a] {
				return got, a + " is given twice"
			}
			seen[a] = true
			if i+1 == len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "--") {
				return got, a + " needs a value"
			}
			i++
			if a == "--root" {
				got.Root = args[i]
			} else {
				got.Nonce = args[i]
			}
		case strings.HasPrefix(a, "--") && !inNote:
			return got, "unknown option " + a
		case !form.Row:
			return got, fmt.Sprintf("unknown argument %q", a)
		default:
			got.Words = append(got.Words, a)
		}
	}
	if form.Nonce {
		if r := checkpointNonceRefusal(got.Nonce); r != "" {
			return got, r
		}
	}
	return got, ""
}
