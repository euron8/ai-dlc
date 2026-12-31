package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// One run of the convergence rule over one series. Everything a part of the rule learns about the series is
// kept here, so a later part reads what an earlier one decided.

type convMode int

const (
	convModeFull  convMode = iota // the gate's verdict
	convModeState                 // whether another pass is permitted
	convModeKinds                 // which resolution kinds a record could use
)

// convPass is one pass of the series as the rule reads it.
type convPass struct {
	File                      string
	Data                      []byte
	Key                       string // the pass number as ConvOrderKey gives it
	Num                       string // the pass number without leading zeros; "" for zero
	RawVerdict                string // the block's verdict line, as written
	Verdict                   string // the same, normalized; "" when the block has none
	Sha                       string // the key of the block's artifact_sha
	Resolves                  string // the block's resolves_divergence
	At                        string // the block's invoked_at
	Crit                      string // CRITICAL findings counted; "" when the block gives no number
	Major                     string // MAJOR findings counted; "" when the block gives no number
	Underived                 string // MAJORs not blocking as underived, after the attestation; digits
	Repair                    string // MAJORs not blocking as repair-introduced, after the attestation; digits
	Blocking                  string // the blocking MAJOR count; "" when Major is ""
	RepairLine                string // the block's own repair-introduced digits; "-" when it has no such line or no digits
	HasRepair                 bool   // a merged pass whose block carries the repair-introduced line
	Merged                    bool
	Measure                   string // "-" when the block names none
	Paired                    string
	BadLine                   string // what in its block, or above it, cannot be read one way, and why; "" for nothing
	BadBody                   string // for the gate: the first line below the block that is not; "" for none
	Att                       string // seal.AttestAttested, AttestDiffers or AttestNone
	Declared                  bool   // the merge's pass but for a declaration added since
	Unsure                    bool   // the write ledger is there and is not one JSON object a line
	SaidUnderived, SaidRepair string // the two discounts as the pass declares them, before the ledger is asked
	Prov                      bool   // the pass is provisional
	ProvShape                 bool   // it has a provisional pass's shape, attested or not
}

// convRun is the run.
type convRun struct {
	w    base.World
	mode convMode
	args convArgs
	ord  convOrdered

	reading convReading // how a directory named through `..` after a link is read
	two     bool        // a path was refused because its two readings name two directories

	stateDir string // the state directory above the first pass; "" when the pass is under none
	passes   []convPass

	findings      []base.Finding
	failText      string // every finding's text, joined: what has been said already
	unadjudicable bool   // the order or the vocabulary is broken: nothing can be said about the series
	held          string // as convArms.Held
	unjudged      []string
	values        map[string]string

	// What each part of the rule keeps. Each type is declared in its own conv_part_*.go file.
	core convCore
	k    convK
	n    convN
	rr   convR
	elic convElic
	h    convH
	j2   convJ2
	j3   convJ3
}

func (r *convRun) full() bool { return r.mode == convModeFull }

// say prints one line of the run's account: on standard output for the gate's verdict, on standard error for
// the two other verbs, whose standard output carries only their answer. A line that holds an odd file name is quoted.
func (r *convRun) say(format string, a ...any) {
	out := r.w.Stdout
	if !r.full() {
		out = r.w.Stderr
	}
	fmt.Fprintln(out, base.ShownName(fmt.Sprintf(format, a...)))
}

// convRule is the rule word of an arm's findings: `converge-` and the arm in lower case.
func convRule(arm string) string { return "converge-" + base.LowerASCII(arm) }

// fail records one finding of an arm about a file.
func (r *convRun) fail(arm, path, text string) {
	r.findings = append(r.findings, base.Finding{Rule: convRule(arm), Path: path, Text: base.ShownName(text)})
	r.failText += text
}

// unjudge records that an arm could not judge, with one of the closed reason words, and says the sentence.
func (r *convRun) unjudge(arm, word, sentence string) {
	line := arm + "\t" + word
	for _, u := range r.unjudged {
		if u == line {
			line = ""
			break
		}
	}
	if line != "" {
		r.unjudged = append(r.unjudged, line)
	}
	r.say("NOT JUDGED (%s): %s", arm, sentence)
}

// The closed reason words of an arm that could not judge.
const (
	convWhyLegacy       = "legacy"
	convWhyNoStamp      = "no-stamp"
	convWhyUndated      = "undated"
	convWhyNoHistory    = "no-history"
	convWhyNoRecord     = "no-record"
	convWhyBytesMoved   = "bytes-moved"
	convWhyUnreadable   = "unreadable"
	convWhyRefused      = "refused"
	convWhyUnattested   = "unattested"
	convWhyAmbiguous    = "ambiguous"
	convWhySubjectMoved = "subject-moved"
	convWhyPreEra       = "pre-era"
)

// set records one value of the answer.
func (r *convRun) set(name, value string) {
	if r.values == nil {
		r.values = map[string]string{}
	}
	r.values[name] = value
}

// result closes the run's answer: the findings, the values, and the arms that could not judge.
func (r *convRun) result(exit int) base.Result {
	if len(r.unjudged) > 0 {
		r.set(ConvValueUnjudged, strings.Join(r.unjudged, "\n"))
	}
	return base.Result{Findings: r.findings, Values: r.values, Exit: exit}
}

// convAbs is a path as given when it opens at the root, and below where the caller stands otherwise.
func convAbs(w base.World, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return w.Cwd + "/" + p
}

// convDir is the directory part of a path, "." when it has none.
func convDir(p string) string {
	i := strings.LastIndexByte(p, '/')
	switch {
	case i < 0:
		return "."
	case i == 0:
		return "/"
	}
	return p[:i]
}

// convBase is the name part of a path.
func convBase(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }
