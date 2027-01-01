package update

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// The region's sections, from answers already gathered. Nothing here depends on the hour, the process or where a
// program was built: two renders of one state are the same bytes.

// reportFacts is all a region is made of.
type reportFacts struct {
	Refs    ReportRefs
	Project string // the project's directory
	Stamp   string // the stamp's commit, when it is another commit than the base or resolves to none; else ""
	Core    string // the id of theirs' core/ tree, and its version; "" when there is none to read
	Version string
	Unread  []string // what of the four above could not be read

	Files       ClassifyAnswer[ClassifyFile]
	Oriented    []reportOriented
	Templates   ClassifyAnswer[ClassifyTemplate]
	Hooks       string // what the release's own check said
	HooksUnread string
	Blockers    ClassifyAnswer[ClassifyBlocker]
	Drift       ClassifyAnswer[ClassifyDrift]
	Layers      ClassifyAnswer[ClassifyLayer]
	LayerKeys   []string // of Layers.Rows, one for one
	Hits        ClassifyAnswer[ClassifyHit]
	Ledger      []LedgerRow
	LedgerErr   string
	Predicates  ClassifyAnswer[ClassifyPredicate]
	Tests       ClassifyAnswer[ClassifyFinding]
	Contract    ClassifyAnswer[ClassifyFinding]
	Passages    ClassifyAnswer[ClassifyFinding]
	Names       ClassifyAnswer[ClassifyFinding]
}

// reportOriented is one file to be merged, both sides read.
type reportOriented struct {
	Core, Project      string
	Theirs, Ours       []byte
	HasTheirs, HasOurs bool
	TheirsErr, OursErr string
	Blocks             []ClassifyBlock
	BlocksErr          string
	Names              ClassifyAnswer[ClassifyFinding]
	// Unheld is set for a kept copy that no commit is known to hold as it is, and for one the report on disk left so: the
	// report is committed, so no line of it is printed, and no id of its bytes.
	Unheld bool
}

// reportUnheldWords follows the count of a copy's lines that the report leaves unprinted, and is what a later render of
// the same pull finds under that copy.
const reportUnheldWords = "not shown: no commit held this copy as it is when this report was written, and the report is committed"

// The names of the detectors that are not ClassifyRefusal.Detector's to give.
const (
	reportRelease     = "release"
	reportOrientation = "orientation"
	reportHooks       = "hook-registration"
	reportLedger      = "ledger reverify"
)

const reportSample = 12 // lines a side
const reportWide = 100  // characters a line

type reportPage struct {
	b       strings.Builder
	section string
	refs    ReportRefs
	out     ReportRegion
}

func (p *reportPage) line(l string) { p.b.WriteString(l + "\n") }

func (p *reportPage) head(short, title string) {
	p.section = short
	p.line("")
	p.line("**" + title + "**")
}

// row prints a finding. A name or a text that holds a line's end can never open a row of its own.
func (p *reportPage) row(status, path, more string) {
	text := status
	if path != "" {
		path = base.ShownName(path)
		if status != "" {
			text += reportGap
		}
		text += path
	}
	text = reportOneLine(text + more)
	p.line(text)
	p.out.Rows = append(p.out.Rows, ReportRow{Section: p.section, Status: status, Path: path, Text: text})
}

func (p *reportPage) refused(detector string) {
	if !slices.Contains(p.out.Refused, detector) {
		p.out.Refused = append(p.out.Refused, detector)
	}
}

func (p *reportPage) refuse(detector, why, remedy string) {
	p.refused(detector)
	p.line(reportOneLine(reportRefusal + reportGap + detector + ": " + strings.TrimRight(why, "\n. ") +
		". This is NOT a finding of 'none'. " + remedy))
}

type reportCell struct{ status, path, more string }

// rows prints cells in byte order, one of each, then why there may be more. "none" needs an answer that is whole.
func (p *reportPage) rows(cells []reportCell, detector, why, remedy string) {
	key := func(c reportCell) string { return c.status + reportGap + c.path + c.more }
	slices.SortFunc(cells, func(a, b reportCell) int { return strings.Compare(key(a), key(b)) })
	cells = slices.CompactFunc(cells, func(a, b reportCell) bool { return key(a) == key(b) })
	for _, c := range cells {
		p.row(c.status, c.path, c.more)
	}
	if why != "" {
		p.refuse(detector, why, remedy)
	} else if len(cells) == 0 {
		p.line("none")
	}
}

func (p *reportPage) only(detector string) string {
	return "Run " + reportRun(p.refs, ClassifyVerb, "--only", detector) + " to see why."
}

// reportCells makes the cells of one detector's answer; cell answers false for a row that is not shown.
func reportCells[R any](a ClassifyAnswer[R], cell func(int, R) (reportCell, bool)) (out []reportCell) {
	for i, r := range a.Rows {
		if c, ok := cell(i, r); ok {
			out = append(out, c)
		}
	}
	return out
}

// reportWhyNot says why an answer is not whole; "" when it is.
func reportWhyNot[R any](a ClassifyAnswer[R], name string) (detector, why string) {
	if err := a.Err(); err != nil {
		if len(a.Refusals) > 0 && a.Refusals[0].Detector != "" {
			name = a.Refusals[0].Detector
		}
		return name, strings.TrimPrefix(err.Error(), name+": ")
	}
	return name, ""
}

func reportBucket(f ClassifyFile) string {
	if f.Now == "" {
		return f.Bucket
	}
	return f.Bucket + " -> now at " + base.ShownName(f.Now)
}

func reportToMerge(f ClassifyFile) bool {
	return f.Core != "" && strings.Contains(f.Bucket, "CLASSIFY")
}

// reportBlocking is the blocking list in the classifier's words, with every text in it on one line. The classifier
// quotes the paths itself.
func reportBlocking(a ClassifyAnswer[ClassifyBlocker]) string {
	a.Rows, a.Refusals, a.Notes = slices.Clone(a.Rows), slices.Clone(a.Refusals), slices.Clone(a.Notes)
	for i, r := range a.Rows {
		r.Key = reportOneLine(r.Key)
		a.Rows[i] = r
	}
	for i, r := range a.Refusals {
		r.Cause, r.Text, r.Next = reportOneLine(r.Cause), reportOneLine(r.Text), reportOneLine(r.Next)
		a.Refusals[i] = r
	}
	for i, n := range a.Notes {
		a.Notes[i] = reportOneLine(n)
	}
	return ClassifyBlockersText(a)
}

// reportRendered is the region.
func reportRendered(f reportFacts) ReportRegion {
	p := &reportPage{section: "head", refs: f.Refs}
	p.line("<!-- " + reportBegin + " — rendered by ai-dlc-update " + ReportRenderVerb + "; do not hand-edit -->")
	p.line("")
	p.line("_base_ `" + f.Refs.Base + "` → _theirs_ `" + f.Refs.Theirs + "`.")
	if f.Stamp != "" {
		p.line(reportOneLine("_stamp_ records `commit: " + f.Stamp + "`, which is NOT the base above — re-derive the base before trusting this range."))
	}
	known := func(s string) string {
		if s == "" {
			return "unresolvable:" + f.Refs.Theirs
		}
		return reportOneLine(s)
	}
	p.line("_theirs_ `core/` tree `" + known(f.Core) + "`.")
	p.line("_theirs_ `VERSION` `" + known(f.Version) + "`.")
	for _, why := range f.Unread {
		p.refuse(reportRelease, why, "Repair what is named, then render again.")
	}

	_, unread := reportWhyNot(f.Files, reportBuckets)
	said := func(notes ...string) (out []reportCell) {
		for _, n := range notes {
			out = append(out, reportCell{status: "NOTE", more: reportGap + strings.ReplaceAll(n, f.Refs.Dist, "<dist>")})
		}
		return out
	}
	notes := said(append(slices.Clone(f.Files.Notes), f.Files.Unjudged...)...)
	files := func(show func(ClassifyFile) bool, status bool, notes ...reportCell) {
		p.rows(append(reportCells(f.Files, func(_ int, r ClassifyFile) (reportCell, bool) {
			if !status {
				return reportCell{path: r.Core}, show(r)
			}
			return reportCell{status: reportBucket(r), path: r.Core}, show(r)
		}), notes...), reportBuckets, unread, p.only(reportBuckets))
	}
	p.head("buckets", "Per-file buckets (STATUS  path):")
	files(func(r ClassifyFile) bool { return r.Core != "" }, true, notes...)
	p.head("worklist", "Semantic worklist — files needing a 3-way merge (the LLM fills their result in the slot below, one per file):")
	files(reportToMerge, false)
	if len(f.Oriented) > 0 || unread != "" {
		p.head("orientation", "Semantic worklist orientation — OURS = consumer, THEIRS = upstream at theirs. Every ours/theirs claim in the "+
			"resolution prose MUST be derived from this block, never from recall:")
		files := slices.Clone(f.Oriented)
		slices.SortFunc(files, func(a, b reportOriented) int {
			return strings.Compare(a.Core+"\x00"+a.Project, b.Core+"\x00"+b.Project)
		})
		for _, o := range files {
			p.orient(f, o)
		}
		if unread != "" {
			p.refuse(reportBuckets, unread, p.only(reportBuckets))
		}
	}
	p.head("deletions", "Deletions (apply would git rm a consumer file — UPSTREAM-DELETED rows are approved as one listed batch, "+
		"ORPHANED-RELOCATED rows per path):")
	files(func(r ClassifyFile) bool {
		return r.Bucket == ClassifyUpstreamDeleted || strings.HasPrefix(r.Bucket, ClassifyOrphanedRelocated)
	}, true, notes...)

	p.head("templates", "Template pre-classification (generated files outside core/ — step 3b; BUCKET  consumer-path  <- template):")
	name, why := reportWhyNot(f.Templates, "templates")
	p.rows(append(reportCells(f.Templates, func(_ int, r ClassifyTemplate) (reportCell, bool) {
		return reportCell{r.Bucket, r.Project, "  <- " + base.ShownName(r.Template)}, true
	}), said(f.Templates.Unjudged...)...), name, why, p.only(name))

	p.head("relocation", "Scripts relocation (scripts/ → scripts/ai-dlc/; +consumer-edited = the file at the old place is neither release's copy. "+
		"Apply leaves the old file, and the pipeline runs the release's script instead. An adaptation belongs in the push-candidate ledger):")
	files(func(r ClassifyFile) bool { return strings.HasPrefix(r.Bucket, ClassifyRelocateMove) }, true)

	p.head("hooks", "Hook registration (every shipped ai-dlc hook is wired in .claude/settings.json — a present-but-unregistered hook never fires):")
	for _, l := range reportLines(f.Hooks) {
		p.line("  " + reportOneLine(l))
	}
	if f.HooksUnread != "" {
		p.refuse(reportHooks, f.HooksUnread, "NOT CHECKED: read .claude/settings.json by hand before the apply.")
	}

	p.head("blocking", "Blocking-layer (HARD-* — blocks apply):")
	for _, l := range reportLines(strings.Trim(reportBlocking(f.Blockers), "\n")) {
		p.line(l)
		if strings.HasPrefix(l, reportHard) {
			r := reportRowOf(l)
			r.Section = p.section
			p.out.Rows = append(p.out.Rows, r)
		}
	}
	name, why = reportWhyNot(f.Blockers, classifyBlockersName)
	if why != "" {
		// The list says it itself, with the command to run.
		p.refused(name)
		for _, r := range f.Blockers.Refusals {
			p.refused(r.Detector)
		}
	}

	p.head("core-drift", "Unregistered core drift (consumer in-place edits vs base):")
	name, why = reportWhyNot(f.Drift, "core-drift")
	p.rows(append(reportCells(f.Drift, func(_ int, r ClassifyDrift) (reportCell, bool) {
		c := reportCell{status: r.Status, path: strings.TrimPrefix(r.Core, "core/")}
		if r.Status == ClassifyCoreSubstituted {
			// It blocks nothing, and this is the last place that says what an update writes over.
			c.more = reportGap + r.Detail
		}
		return c, r.Status != "CORE-OK"
	}), said(append(slices.Clone(f.Drift.Notes), f.Drift.Unjudged...)...)...), name, why, p.only(name))

	p.head("layer-drift", "Layer drift (overrides/extensions vs new core):")
	name, why = reportWhyNot(f.Layers, "layers")
	p.rows(append(reportCells(f.Layers, func(i int, r ClassifyLayer) (reportCell, bool) {
		c := reportCell{status: r.Status, path: r.Entry}
		if i < len(f.LayerKeys) && f.LayerKeys[i] != "" {
			c.more = " " + f.LayerKeys[i]
		}
		return c, r.Status != "EXTENSION-OK"
	}), said(append(slices.Clone(f.Layers.Notes), f.Layers.Unjudged...)...)...), name, why, p.only(name))

	p.head("relabel", "Catalog relabel (extension check-number collisions, incl. NEW-THIS-PULL from theirs):")
	name, why = reportWhyNot(f.Hits, "collisions")
	p.rows(append(reportCells(f.Hits, func(_ int, r ClassifyHit) (reportCell, bool) {
		if r.Relabelled == "" {
			return reportCell{status: "NOTE", path: r.Entry, more: fmt.Sprintf(":%d%s%s%suses a number core uses, and no label can be written for it: "+
				"the entry has no id a label can hold, or is of a kind that takes none", r.Line, reportGap, r.Heading, reportGap)}, !r.Labelled
		}
		return reportCell{status: "  " + r.Relabelled}, !r.Labelled
	}), said(append(slices.Clone(f.Hits.Notes), f.Hits.Unjudged...)...)...), name, why, p.only(name))

	p.head("ledger", "Push-candidate ledger — "+strings.Join([]string{LedgerCloseCandidate, LedgerNamedUpstream, LedgerNamedDocsOnly,
		LedgerNamedOffSubject, LedgerNamedSiblingAttributed, LedgerNamedCitedOnly, LedgerNamedAmbiguous, LedgerNeedsReview,
		LedgerReceiptsUndecided, LedgerInputUnresolved}, " / ")+" (upstream absorbed the entry; the operator confirms and annotates, never auto-closed):")
	var led []reportCell
	for _, r := range f.Ledger {
		c := reportCell{status: r.Status, path: r.Entry}
		if r.Status != LedgerHandReview && r.Detail != "" {
			c.more = reportGap + r.Detail
		}
		if r.Status != LedgerStillLive {
			led = append(led, c)
		}
	}
	p.rows(led, reportLedger, f.LedgerErr, "Run "+reportRun(f.Refs, LedgerReverifyVerb)+" to see why.")

	p.head("predicates", "Predicate reclassification (the incoming release moves an adjudication predicate over artifacts already stored):")
	name, why = reportWhyNot(f.Predicates, "predicates")
	p.rows(append(reportCells(f.Predicates, func(_ int, r ClassifyPredicate) (reportCell, bool) {
		c := reportCell{status: r.Status, path: r.Subject}
		said := []string{r.Population}
		// What is counted over records that still grow would fail a later verification: a stable row has no number.
		if r.Status != "PREDICATE-STABLE" {
			said = append(said, r.Counts, r.Detail)
		} else if r.Counts != "" && f.Predicates.Unjudged == nil { // without a sprint none is set aside, and Unjudged says it
			said = append(said, "records of closed sprints are set aside as historical")
		}
		for _, s := range said {
			if s != "" {
				c.more += reportGap + s
			}
		}
		return c, true
	}), said(f.Predicates.Unjudged...)...), name, why, p.only(name))

	for _, s := range []struct {
		short, title, detector string
		a                      ClassifyAnswer[ClassifyFinding]
	}{
		{"retired-tests", "Retired core fixtures the consumer still carries (core stopped shipping them; the operator retires the orphan):", "retired-tests", f.Tests},
		{"retired-contract", "Retired contract shapes in consumer layer files:", "retired-contract", f.Contract},
		{"retired-passages", "Retired core passages still carried by a consumer layer file:", "retired-passage", f.Passages},
		{"retired-names", "Retired names still used in the project's own files:", "retired-names", f.Names},
	} {
		p.head(s.short, s.title)
		name, why := reportWhyNot(s.a, s.detector)
		notes := said(s.a.Unjudged...)
		if s.short == "retired-tests" { // a row of it points at the note
			notes = append(notes, said(s.a.Notes...)...)
		}
		if s.short == "retired-names" { // the words let go are named to whoever reads the report, with rows or without
			for _, n := range s.a.Notes {
				if strings.Contains(n, classifyRetiredLetGo) {
					notes = append(notes, said(n)...)
				}
			}
		}
		p.rows(append(reportCells(s.a, func(_ int, r ClassifyFinding) (reportCell, bool) {
			c := reportCell{status: r.Status, path: r.Path}
			if r.Line > 0 {
				c.more = fmt.Sprintf(":%d", r.Line)
			}
			if r.Detail != "" {
				c.more += reportGap + r.Detail
			}
			return c, true
		}), notes...), name, why, p.only(name))
	}
	p.line("")
	p.line("<!-- " + reportEnd + " -->")
	p.out.Text = p.b.String()
	return p.out
}

// orient prints one file's two sides. '<' is THEIRS and '>' is OURS, here and in the command.
func (p *reportPage) orient(f reportFacts, o reportOriented) {
	core, project := base.ShownName(o.Core), base.ShownName(o.Project)
	p.line("")
	p.line("  " + core)
	bad := func(why string) {
		p.refuse(reportOrientation, why, "The other files' samples stand.")
	}
	switch {
	case o.TheirsErr != "":
		bad("THEIRS of " + core + " could not be read, so it is not known to be absent: " + o.TheirsErr)
		return
	case o.OursErr != "":
		bad("OURS at " + project + " could not be read, so it is not known to be absent: " + o.OursErr)
		return
	case o.Project == "":
		p.line("    OURS has no place: the install map does not know this directory — nothing consumer-side to compare")
		return
	case !o.HasTheirs:
		p.line("    THEIRS absent at " + f.Refs.Theirs + " — nothing upstream to compare")
		return
	case !o.HasOurs:
		p.line("    OURS absent at " + project + " — nothing consumer-side to compare")
		return
	}
	p.line(fmt.Sprintf("    OURS   %s (%d lines)", project, len(reportLines(string(o.Ours)))))
	p.line(fmt.Sprintf("    THEIRS %s:%s (%d lines)", f.Refs.Theirs, core, len(reportLines(string(o.Theirs)))))
	if o.BlocksErr != "" {
		bad("the two sides of " + core + " could not be compared: " + o.BlocksErr)
	} else {
		var theirs, ours []string
		for _, b := range o.Blocks {
			theirs, ours = append(theirs, b.A...), append(ours, b.B...)
		}
		p.sample("THEIRS", theirs)
		if o.Unheld {
			ours = slices.DeleteFunc(ours, func(l string) bool { return base.TrimSpaceC(l) == "" })
			p.line(fmt.Sprintf("    ONLY IN OURS: %d line(s), %s. Read them with the command below", len(ours), reportUnheldWords))
		} else {
			p.sample("OURS", ours)
		}
	}
	p.line("      full: diff <(git -C " + reportWord(f.Refs.Dist) + " show " + reportWord(f.Refs.Theirs) + ":" + reportWord(o.Core) + ") " +
		reportWord(f.Project+"/"+o.Project) + "   # '<' THEIRS, '>' OURS")
	var used []string
	for _, r := range o.Names.Rows {
		used = append(used, r.Detail)
	}
	if len(used) > 0 {
		p.line("    RETIRED-CONTRACT-TOKEN — OURS still references what THEIRS eliminated (uncapped; resolve EVERY one):")
		for _, u := range used {
			p.line("      " + reportOneLine(u))
		}
		p.line("      Each is a live reference in the consumer's own code to a contract upstream retired. The merge")
		p.line("      will carry it and stay syntactically valid. Find what THEIRS replaced it with and re-point")
		p.line("      OURS at that, or state why it is safe.")
	}
	if name, why := reportWhyNot(o.Names, "retired-names"); why != "" {
		p.refuse(name, "retired names in "+core+": "+why, p.only(name))
	} else if len(used) == 0 {
		p.line("    RETIRED-CONTRACT-TOKEN: none")
	}
}

// sample prints the first lines one side alone holds, blank ones left out, and says how many it left.
func (p *reportPage) sample(side string, lines []string) {
	lines = slices.DeleteFunc(lines, func(l string) bool { return base.TrimSpaceC(l) == "" })
	n := len(lines)
	switch {
	case n == 0:
		p.line("    ONLY IN " + side + ": none")
	case n > reportSample:
		p.line(fmt.Sprintf("    ONLY IN %s (%d of %d shown, %d suppressed — read the rest with the command below):", side, reportSample, n, n-reportSample))
	default:
		p.line(fmt.Sprintf("    ONLY IN %s (%d, complete):", side, n))
	}
	for _, l := range lines[:min(n, reportSample)] {
		p.line("      " + reportOneLine(reportCut(l)))
	}
}

func reportCut(l string) string {
	at := 0
	for i := 0; i < reportWide && at < len(l); i++ {
		_, n := utf8.DecodeRuneInString(l[at:])
		at += n
	}
	return l[:at]
}

// reportOneLine writes what would end a line, or hide what stands before it, as an escape; and a byte that is not
// UTF-8, which no later verification could decide on.
func reportOneLine(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r < 0x20 && r != '\t' || r >= 0x7F && r < 0xA0 || r == 0x2028 || r == 0x2029:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteString(s[i : i+n])
		}
		i += n
	}
	return b.String()
}

// reportWord is s as one word of a shell command.
func reportWord(s string) string { return reportOneLine(nextQuote(s)) }

// reportHookSaid judges what the hook check answered: only exits 0 and 1 with words on Stdout are an answer. An
// "EXAMINED NOTHING" is printed as the check says it.
func reportHookSaid(out base.Out, project, build string) (said, unread string) {
	said = reportSteady(string(out.Stdout), project, build)
	switch {
	case out.Err != nil:
		return said, "the check could not be run"
	case out.Exit != 0 && out.Exit != 1:
		return said, fmt.Sprintf("the check could not judge (exit %d): %s", out.Exit, base.ShownName(base.TrimSpaceC(reportSteady(string(out.Stderr), project, build))))
	case base.TrimSpaceC(said) == "":
		return "", fmt.Sprintf("the check said nothing (exit %d)", out.Exit)
	}
	return said, ""
}

// reportSteady takes the two places a program can name that are not the same in every run out of its text.
func reportSteady(s, project, build string) string {
	if build != "" {
		s = strings.ReplaceAll(s, build, "<release>")
	}
	return strings.ReplaceAll(s, project, "<project>")
}
