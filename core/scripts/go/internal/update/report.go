package update

import (
	"ai-dlc/internal/base"
)

// The report a project's operator reads before a pull is applied: its mechanical region, what is held against
// that region later, and the record of the region first verified.

// The verbs. Each has an exported function of the same work for the other engine units.
const (
	ReportRenderVerb = "report render"
	ReportVerifyVerb = "report verify"
)

// The outcomes of a verification. Every one but ReportCurrent, ReportBlockersResolved and ReportRerendered
// stops a pull; those two may go on by the re-approval rule.
const (
	ReportCurrent            = "current"             // the region is what the detectors give now
	ReportMissing            = "missing"             // the report holds no region
	ReportHandEdited         = "hand-edited"         // neither the recorded region nor what renders now
	ReportUpstreamMoved      = "upstream-moved"      // rendered for another base or release
	ReportStampMoved         = "stamp-moved"         // the project's stamp changed since
	ReportBlockersResolved   = "blockers-resolved"   // HARD rows went, no HARD row and no refusal came
	ReportRerendered         = "rerendered"          // differs from the record, no HARD row and no refusal came
	ReportUndecided          = "undecided"           // rows differ and none of the causes above holds
	ReportPreclassifyRefused = "preclassify-refused" // the files were not classified on this run
	ReportRecordUnreadable   = "record-unreadable"   // the record is there and cannot be read or parsed
	ReportUnreadable         = "report-unreadable"   // the report is absent or cannot be read
	ReportTextUnreadable     = "text-unreadable"     // the approved text holds a byte that is not UTF-8, and what renders now differs
)

// What happened to the record of the first verified region (ReportVerdict.Record).
const (
	ReportRecordKept        = "kept"          // one for these refs stood already
	ReportRecordWritten     = "written"       //
	ReportRecordNotTopLevel = "not-top-level" // the project is not the top of its repository: none is kept
	ReportRecordWriteFailed = "write-failed"  //
)

// ReportRel is the reconcile report's place in a project.
const ReportRel = "_bmad-output/ai-dlc-update/reconcile-report.md"

// ReportRefs says what a report of the project at World.Root is about: the clone of the distribution, the release
// the project is on, and the release it is going to. Base and Theirs are printed as they are given.
type ReportRefs struct {
	Dist, Base, Theirs string
	rel                *Dist // the reader of Dist that the command has open already, if it has one
	proj               Proj  // and its opening of the project, if projShared may take it
}

// ReportRow is one row of the region. Path is read off the text in a verdict's rows: it is right for HARD rows and
// for file rows, and can be any words of another row. It is "" for a row that names none.
type ReportRow struct {
	Section      string // "" in a verdict's rows
	Status, Path string
	Text         string // the row as printed
}

// ReportRegion is a rendered region.
type ReportRegion struct {
	Text    string // from the opening marker to the closing one, a newline at the end
	Rows    []ReportRow
	Refused []string // the detectors that did not run to the end; Text says so where their rows would stand
}

// ReportVerifyOptions says how a report is verified.
type ReportVerifyOptions struct {
	Report     string        // the report file
	ForApply   bool          // hold the fresh region against the record, never write the record; an error with Fresh
	PullRecord bool          // the driver's first render: a record of these refs the driver did not write is replaced
	Fresh      *ReportRegion // a region this process rendered over the same state; nil renders one
}

// ReportVerdict is what a verification found.
type ReportVerdict struct {
	Outcome       string
	Cause         string // with every outcome but ReportCurrent: why, how the rows differ and the remedy, as printed
	ApprovedFirst string // the digest of the recorded region, with ForApply and a record; else ""
	Record        string // with ReportCurrent and not ForApply: what happened to the record
	Refused       []string

	// With ReportBlockersResolved and ReportRerendered only.
	Digest       string      // of the fresh region, 64 hex
	Unseen       int         // len(UnseenRows)
	UnseenRows   []ReportRow // findings the approved region does not show
	ResolvedRows []ReportRow // HARD rows the approved region shows and the fresh one does not
}

// ReportRecord is the region first verified for one pair of commits.
type ReportRecord struct {
	BaseCommit, TheirsCommit string
	Region                   string
	ByDriver                 bool // the pull's driver wrote it, and it is unchanged since
}

func init() {
	for _, v := range []base.Verb{
		{Name: ReportRenderVerb, Usage: "<base> <theirs> [--dist <repo>]", Run: reportRenderVerb},
		{Name: ReportVerifyVerb, Usage: "<report.md> <base> <theirs> [--dist <repo>]", Run: reportVerifyVerb},
	} {
		base.Register(v)
	}
}
