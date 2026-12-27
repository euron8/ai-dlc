package update

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// The statuses that say an entry was compared and stands. No clause of the layer contract has them as its code.
const (
	classifyLayerOverrideOK  = "OVERRIDE-OK"
	classifyLayerExtensionOK = "EXTENSION-OK"
)

const (
	classifyLayerBaseUnresolved = "HARD-OVERRIDE-BASE-UNRESOLVABLE"
	classifyLayerBaseProject    = "HARD-OVERRIDE-BASE-CONSUMER-SHA"
	classifyLayerSectionDrift   = "HARD-OVERRIDE-DRIFT-SECTION"
	classifyLayerFileDrift      = "OVERRIDE-DRIFT-FILE"
	classifyLayerUnresolved     = "OVERRIDE-ANCHOR-UNRESOLVED"
	classifyLayerDelegates      = "OVERRIDE-DELEGATES-INTO-SHADOW"
	classifyLayerSurvives       = "OVERRIDE-ASSERTS-SHADOW-SURVIVES"
	classifyLayerBodyUnclaimed  = "OVERRIDE-BODY-UNCLAIMED"
	classifyLayerStub           = "OVERRIDE-SHADOWS-POINTER-STUB"
	classifyLayerLoose          = "OVERRIDE-LOOSE-ANCHOR"
	classifyLayerSuperseded     = "OVERRIDE-SUPERSEDED"
	classifyLayerDouble         = "OVERRIDE-DOUBLE-SHADOW"
	classifyLayerHookMissing    = "EXTENSION-HOOK-MISSING"
	classifyLayerHookDrift      = "EXTENSION-HOOK-DRIFT"
	classifyLayerAnchorDrift    = "EXTENSION-ANCHOR-DRIFT"
	classifyLayerAnchorMissing  = "EXTENSION-ANCHOR-MISSING"
	classifyLayerRestates       = "EXTENSION-RESTATES-CORE"
	classifyLayerRetire         = "EXTENSION-RETIRE-CANDIDATE"
	classifyLayerTitleMatch     = "EXTENSION-TITLE-MATCHES-CORE"
	classifyLayerNoHeadings     = "EXTENSION-NO-HEADINGS"
	classifyLayerFixture        = "EXTENSION-FIXTURE-UNBOUND"
	classifyLayerCollision      = "EXTENSION-CHECK-NUMBER-COLLISION"
	classifyLayerContradiction  = "HARD-REGISTER-CONTRADICTION"
)

// ClassifyLayerCodes is the clause codes ClassifyLayers can emit, sorted.
func ClassifyLayerCodes() []string {
	out := []string{ClassifyVerdictMissing, classifyLayerBaseUnresolved, classifyLayerBaseProject, classifyLayerSectionDrift,
		classifyLayerFileDrift, classifyLayerUnresolved, classifyLayerDelegates, classifyLayerSurvives, classifyLayerBodyUnclaimed,
		classifyLayerStub, classifyLayerLoose, classifyLayerSuperseded, classifyLayerDouble, classifyLayerHookMissing,
		classifyLayerHookDrift, classifyLayerAnchorDrift, classifyLayerAnchorMissing, classifyLayerRestates, classifyLayerRetire,
		classifyLayerTitleMatch, classifyLayerNoHeadings, classifyLayerFixture, classifyLayerCollision, classifyLayerContradiction}
	slices.Sort(out)
	return out
}

// classifyLayerWeight is the one order of what an override's parts can come to. The entry has the heaviest,
// whatever order its parts stand in.
var classifyLayerWeight = []string{classifyLayerOverrideOK, classifyLayerUnresolved, classifyLayerFileDrift, classifyLayerSectionDrift}

func classifyLayerWorst(a, b string) string {
	if slices.Index(classifyLayerWeight, b) > slices.Index(classifyLayerWeight, a) {
		return b
	}
	return a
}

// What a missing-verdict row says of the record it did or did not find.
const (
	classifyLayerUnrecorded = "unrecorded"
	classifyLayerNoRead     = "no-read-evidence"
	classifyLayerNoEntry    = "entry-line-absent"
	classifyLayerCoreUnread = "core-text-unread"
	classifyLayerNoCore     = "core-line-absent"
	classifyLayerUnkeyable  = "unkeyable"
)

// classifyLayerEntry is one file of a layer directory.
type classifyLayerEntry struct {
	Path, Text, Blob string
	Edited           bool // it differs from what the project has committed or staged
}

// classifyLayerAt is one path at one commit.
type classifyLayerAt struct{ Ref, Path string }

// classifyLayerCore is what stands there; a directory has an id and no text.
type classifyLayerCore struct {
	There      bool
	Text, Blob string
}

// classifyLayerBase is what an override's base_sha names: a commit of the release, or one of the project.
type classifyLayerBase struct {
	Release, Subject string
	Project          bool
	Unasked          string // why the project's own history could not be asked
}

// classifyLayerInput is everything the judgement rests on, already read.
type classifyLayerInput struct {
	Base, Theirs          string
	Known                 classifyLayerKnown
	Verdicts              []string
	Asked                 bool // contract, vocabulary and register were read; without them no verdict is looked up or asked for
	Register              []classifyLayerRecord
	Shared                map[string]bool // titles that head a section in two or more rulebook files
	Core                  map[classifyLayerAt]classifyLayerCore
	Changed               map[classifyLayerAt]bool     // the path differs between Ref and theirs
	Moved                 map[string]*string           // the lines base..theirs took away or put in; nil: they could not be read
	Bases                 map[string]classifyLayerBase // by base_sha as written
	Fixtures              map[string]bool              // the directories that are there
	Overrides, Extensions []classifyLayerEntry
	Next                  func(verb string, words ...string) string // the command to run next, whole
}

func (in *classifyLayerInput) at(ref, target string) classifyLayerCore {
	return in.Core[classifyLayerAt{ref, classifyLayerCorePath(target)}]
}

func (in *classifyLayerInput) moved(ref, target string) bool {
	return in.Changed[classifyLayerAt{ref, classifyLayerCorePath(target)}]
}

// classifyLayerReading is what the register says about one subject under one status.
type classifyLayerReading struct {
	Entry, Target, Status string
	Digest                string // or classifyLayerUnkeyable
	Verdict               string // the first that clears, or ""
	Clearing              string // every one that does, each with a newline after it
	Token                 string // why none does
	Recorded              string // the verdict that is there and does not clear
}

// classifyLayerJudge collects the rows, and every subject that was looked up on the way.
type classifyLayerJudge struct {
	in   *classifyLayerInput
	rows []ClassifyLayer
	read []classifyLayerReading
}

// lookup finds the verdict on an entry and its target. Every subject a verdict can be recorded on passes here.
func (j *classifyLayerJudge) lookup(status string, e classifyLayerEntry, target string) classifyLayerReading {
	in := j.in
	r := classifyLayerReading{Entry: e.Path, Target: target, Status: status, Digest: classifyLayerUnkeyable, Token: classifyLayerUnrecorded}
	core := in.at(in.Theirs, target)
	if core.There {
		r.Digest = classifyLayerDigest(e.Blob, core.Blob)
		for _, rec := range in.Register {
			if !in.Asked || rec.Digest != r.Digest || !slices.Contains(in.Verdicts, rec.Verdict) {
				continue
			}
			token := j.evidence(status, e, target, rec)
			if token == "" {
				r.Verdict, r.Token, r.Recorded = cmp.Or(r.Verdict, rec.Verdict), "", ""
				r.Clearing += rec.Verdict + "\n"
			} else if r.Recorded == "" && r.Verdict == "" {
				r.Recorded, r.Token = rec.Verdict, token
			}
		}
	}
	if !slices.Contains(j.read, r) {
		j.read = append(j.read, r)
	}
	return r
}

// evidence is "" when the two lines a record quotes are lines of the entry's body and of the core text its
// status is about, and else the token that says which half is missing.
func (j *classifyLayerJudge) evidence(status string, e classifyLayerEntry, target string, rec classifyLayerRecord) string {
	if !rec.Read {
		return classifyLayerNoRead
	}
	if !classifyLayerQuotes(rec.EntryLine, classifyLayerBody(e.Text)) {
		return classifyLayerNoEntry
	}
	core, ok := j.about(status, e, target)
	switch {
	case !ok:
		return classifyLayerCoreUnread
	case !classifyLayerQuotes(rec.CoreLine, core):
		return classifyLayerNoCore
	}
	return ""
}

// about is the core text a status is about.
func (j *classifyLayerJudge) about(status string, e classifyLayerEntry, target string) (text string, ok bool) {
	in := j.in
	var out []string
	sections := func(value string, refs ...string) {
		for _, p := range checks.LayerShadowParts(value) {
			if p.Anchor == "" || p.File != "" && p.File != target {
				continue
			}
			for _, ref := range refs {
				if s, ok := classifyLayerSection(in.at(ref, target).Text, p.Anchor); ok {
					out = append(out, s)
				}
			}
		}
	}
	theirs := in.at(in.Theirs, target).Text
	switch status {
	case classifyLayerHookDrift, classifyLayerRetire:
		moved := in.Moved[classifyLayerCorePath(target)]
		if moved == nil {
			return "", false
		}
		return *moved, true
	case classifyLayerAnchorDrift:
		sections(checks.LayerUnquote(checks.LayerField(e.Text, "extends")), in.Base, in.Theirs)
	case classifyLayerSuperseded:
		sections(checks.LayerField(e.Text, "shadows"), in.Bases[checks.LayerField(e.Text, "base_sha")].Release, in.Theirs)
	case classifyLayerTitleMatch:
		for _, mine := range classifyLayerProseTitles(e.Text) {
			for _, core := range classifyLayerTitles(theirs) {
				if in.Shared[mine.Title] || !checks.LayerSameTitle(mine.Title, core) {
					continue
				}
				if s, ok := classifyLayerSection(theirs, core); ok {
					out = append(out, s)
				}
			}
		}
	default:
		return theirs, true
	}
	return strings.Join(out, "\n"), true
}

// where says which core text that is, and never a line of it: what a row prints is no evidence of a reading.
func (j *classifyLayerJudge) where(status, target string) string {
	in, path := j.in, base.ShownName(classifyLayerCorePath(target))
	from, to := classifyLayerShort(in.Base), classifyLayerShort(in.Theirs)
	switch status {
	case classifyLayerHookDrift, classifyLayerRetire:
		return fmt.Sprintf("a line that git diff %s %s -- %s takes away or puts in, its mark off", from, to, path)
	case classifyLayerAnchorDrift:
		return fmt.Sprintf("a line of the sections its extends: names in %s, at %s or %s", path, from, to)
	case classifyLayerSuperseded:
		return fmt.Sprintf("a line of the sections its shadows: names in %s, at its base_sha or %s", path, to)
	case classifyLayerTitleMatch:
		return fmt.Sprintf("a line of the core section in %s at %s whose heading matched", path, to)
	}
	return fmt.Sprintf("a line of %s at %s", path, to)
}

func classifyLayerShort(commit string) string { return commit[:min(len(commit), 12)] }

// how says what to record, for a row that asks for a verdict.
func (j *classifyLayerJudge) how(r classifyLayerReading) string {
	clause := cmp.Or(j.in.Known.clause(r.Status), "(no clause of the contract at theirs has this status as its code: find it there first)")
	return fmt.Sprintf("Append one line to %s with entry, clause %s, subject_digest %s, a verdict of %s, recorded_utc, a reason, and read: "+
		"{\"entry_line\": a line of this entry's body, \"core_line\": %s}. Both lines are copied whole from what was read, are at least 20 "+
		"characters with 10 letters or digits, and are no heading. Make every edit to the entry first: the digest covers the entry and the core "+
		"file at theirs, and a verdict is spent when either moves.",
		KeyRegisterRel, clause, r.Digest, strings.Join(j.in.Verdicts, "|"), j.where(r.Status, r.Target))
}

// why says why a recorded verdict does not clear.
func (j *classifyLayerJudge) why(r classifyLayerReading) string {
	say := map[string]string{
		classifyLayerNoRead:     "the record carries no read: evidence",
		classifyLayerNoEntry:    "its read.entry_line is no whole line of this entry's body",
		classifyLayerNoCore:     "its read.core_line is not " + j.where(r.Status, r.Target),
		classifyLayerCoreUnread: "the core text its read.core_line is held against could not be read in this run",
	}[r.Token]
	return fmt.Sprintf("the verdict %s is recorded under this digest and does not clear it: %s", r.Recorded, say)
}

// spent says that a verdict was recorded and then used up by an edit of the entry that is not committed yet.
func (j *classifyLayerJudge) spent(e classifyLayerEntry, r classifyLayerReading) string {
	clause, last := j.in.Known.clause(r.Status), -1
	for i, rec := range j.in.Register {
		if e.Edited && clause != "" && rec.Entry == e.Path && rec.Clause == clause && rec.Digest != r.Digest {
			last = i
		}
	}
	if last < 0 {
		return ""
	}
	rec := j.in.Register[last]
	return fmt.Sprintf(" The verdict %s was recorded on this entry under %s, and the entry has edits that are not committed: that verdict is spent.",
		rec.Verdict, classifyLayerShort(rec.Digest))
}

// row adds one row; a HARD status blocks.
func (j *classifyLayerJudge) row(l ClassifyLayer) {
	l.Hard = strings.HasPrefix(l.Status, "HARD-") // the level the contract gives a status does not decide this
	l.Detail = classifyLayerLine(l.Detail)
	j.rows = append(j.rows, l)
}

// emit adds a row about an entry, and with it the row that asks for the verdict when theirs wants one and none
// clears it.
func (j *classifyLayerJudge) emit(e classifyLayerEntry, l ClassifyLayer) {
	l.Entry = e.Path
	asked := j.in.Known.level(l.Status, classifyLayerAsked) && l.Target != "" && l.Target != "?"
	keyed := slices.Contains([]string{classifyLayerSuperseded, classifyLayerHookDrift, classifyLayerAnchorDrift}, l.Status)
	if !asked && !keyed {
		j.row(l)
		return
	}
	r := j.lookup(l.Status, e, l.Target)
	if r.Verdict != "" {
		l.Verdict, l.Detail = r.Verdict, ClassifyAdjudicatedToken+"="+r.Verdict+" :: "+l.Detail
	}
	j.row(l)
	if !asked || !j.in.Asked || r.Verdict != "" {
		return
	}
	m := ClassifyLayer{Status: ClassifyVerdictMissing, Entry: e.Path, Target: l.Target, Clause: j.in.Known.clause(l.Status), Digest: r.Digest, Read: r.Token}
	switch {
	case r.Digest == classifyLayerUnkeyable:
		m.Detail = fmt.Sprintf("the row %s needs a recorded verdict, and none can be matched: its core file is not in the release at theirs, so there "+
			"is no digest to record one under. Point the entry at a file the release has, or retire it.", l.Status)
	case r.Recorded != "":
		m.Detail = fmt.Sprintf("the row %s needs a recorded verdict, and %s. %s", l.Status, j.why(r), j.how(r))
	default:
		m.Detail = fmt.Sprintf("the row %s needs a recorded verdict: the finding is the program's, the answer is yours. %s%s", l.Status, j.how(r), j.spent(e, r))
	}
	j.row(m)
}

// contradictions finds a later verdict that differs from an earlier one on the same subject and does not say that
// it overturns it.
func (j *classifyLayerJudge) contradictions() {
	if !j.in.Asked || !j.in.Known.adjudicates() {
		return
	}
	type key struct{ clause, entry, digest string }
	last := map[key]string{}
	for _, r := range j.in.Register {
		k := key{r.Clause, r.Entry, r.Digest}
		if was, had := last[k]; had && was != r.Verdict && (r.Supersedes == "" || r.Reason == "") {
			j.row(ClassifyLayer{Status: classifyLayerContradiction, Entry: r.Entry, Target: r.Clause, Detail: fmt.Sprintf(
				"%s holds two verdicts on one subject, %s and then %s, and the later one names no supersedes and reason. Add a line that does.",
				KeyRegisterRel, was, r.Verdict)})
		}
		last[k] = r.Verdict
	}
}

// classifyLayersOf judges everything that was read. The rows are in the order of the entries' names, then of
// their statuses.
func classifyLayersOf(in *classifyLayerInput) *classifyLayerJudge {
	j := &classifyLayerJudge{in: in}
	j.contradictions()
	for _, e := range in.Overrides {
		j.override(e)
	}
	j.double()
	for _, e := range in.Extensions {
		j.extension(e)
	}
	slices.SortFunc(j.rows, func(a, b ClassifyLayer) int {
		return cmp.Or(cmp.Compare(a.Entry, b.Entry), cmp.Compare(a.Status, b.Status), cmp.Compare(a.Target, b.Target),
			cmp.Compare(a.RetireAnchor, b.RetireAnchor), cmp.Compare(a.Clause, b.Clause), cmp.Compare(a.Detail, b.Detail))
	})
	j.rows = slices.CompactFunc(j.rows, func(a, b ClassifyLayer) bool {
		return slices.Equal(a.ReplacesWith, b.ReplacesWith) && a.Entry == b.Entry && a.Status == b.Status && a.Target == b.Target &&
			a.RetireAnchor == b.RetireAnchor && a.Clause == b.Clause && a.Detail == b.Detail
	})
	return j
}

// classifyLayerHalf is which half of its evidence a recorded verdict lacks, as a listing says it.
var classifyLayerHalf = map[string]string{
	classifyLayerNoRead:     "no read evidence",
	classifyLayerNoEntry:    "read.entry_line not in the entry",
	classifyLayerCoreUnread: "the %s core text could not be read",
	classifyLayerNoCore:     "read.core_line not in the %s core text",
}

// subjects is what was looked up, one for each entry and target. A verdict is listed only when every status that
// keyed the subject is cleared; NotClearing is about the first status that a recorded verdict does not clear.
func (j *classifyLayerJudge) subjects() (out []ClassifySubject) {
	type key struct{ entry, target, digest string }
	open := map[key]bool{}
	at := map[key]int{}
	for _, r := range j.read {
		k := key{r.Entry, r.Target, r.Digest}
		i, had := at[k]
		if !had {
			i, at[k] = len(out), len(out)
			out = append(out, ClassifySubject{Entry: r.Entry, Target: r.Target, Digest: r.Digest})
		}
		c := j.in.Known.clause(r.Status)
		if c != "" {
			out[i].Clauses = append(out[i].Clauses, c)
		}
		if r.Verdict != "" {
			out[i].Verdicts = append(out[i].Verdicts, strings.Split(strings.TrimSuffix(r.Clearing, "\n"), "\n")...)
			continue
		}
		open[k] = true
		if r.Recorded != "" {
			out[i].NotClearing = cmp.Or(out[i].NotClearing, strings.ReplaceAll(classifyLayerHalf[r.Token], "%s", c)+" for "+c)
		}
	}
	for i, s := range out {
		if open[key{s.Entry, s.Target, s.Digest}] {
			out[i].Verdicts = nil
		}
		if s.Digest == classifyLayerUnkeyable {
			out[i].Digest = ""
		}
		for _, l := range []*[]string{&out[i].Verdicts, &out[i].Clauses} {
			slices.Sort(*l)
			*l = slices.Compact(*l)
		}
	}
	slices.SortFunc(out, func(a, b ClassifySubject) int {
		return cmp.Or(cmp.Compare(a.Entry, b.Entry), cmp.Compare(a.Target, b.Target))
	})
	return out
}
