package update

// The project's ledger of candidate fixes: re-verify its open entries against a release, rotate its closed
// entries into the archive, and drain the blocks its extensions offer upstream.

// The verbs. Each has an exported function of the same work for the other engine units.
const (
	LedgerReverifyVerb    = "ledger reverify"
	LedgerRotateVerb      = "ledger rotate"
	LedgerRotateApplyVerb = "ledger rotate-apply"
	LedgerDrainVerb       = "ledger drain"
	LedgerDigestVerb      = "ledger digest"
	LedgerIdsVerb         = "ledger ids"
)

const ledgerDir = "_bmad" + "-output/ai-dlc-update/"

// The ledger and its archive, from the project's root.
const (
	LedgerFile        = ledgerDir + "push-candidate-ledger" + ".md"
	LedgerArchiveFile = ledgerDir + "push-candidate-ledger" + ".archive.md"
)

// The statuses of a re-verify row.
const (
	LedgerCloseCandidate         = "CLOSE-CANDIDATE"
	LedgerStillLive              = "STILL-LIVE"
	LedgerNeedsReview            = "NEEDS-REVIEW"
	LedgerHandReview             = "HAND-REVIEW"
	LedgerEntrySwallowed         = "ENTRY-SWALLOWED"
	LedgerInputUnresolved        = "INPUT-UNRESOLVED"
	LedgerReceiptsUndecided      = "RECEIPTS-UNDECIDED"
	LedgerNamedUpstream          = "NAMED-UPSTREAM"
	LedgerNamedAmbiguous         = "NAMED-UPSTREAM-AMBIGUOUS"
	LedgerNamedCitedOnly         = "NAMED-UPSTREAM-CITED-ONLY"
	LedgerNamedDocsOnly          = "NAMED-UPSTREAM-DOCS-ONLY"
	LedgerNamedOffSubject        = "NAMED-UPSTREAM-OFF-SUBJECT"
	LedgerNamedSiblingAttributed = "NAMED-UPSTREAM-SIBLING-ATTRIBUTED"
)

// LedgerRow is one row of a re-verification. Detail holds no path of a temporary directory and no time, so
// two runs over the same input give the same rows.
type LedgerRow struct{ Status, Entry, Detail string }

// LedgerRefs says what the ledger is held against: the clone of the distribution, the release the project is
// on and the release it is going to.
type LedgerRefs struct {
	Dist, Base, Theirs string
	rel                *Dist // as in ReportRefs
	proj               Proj  // as in ReportRefs
}

// LedgerMove is what a rotation moved, or would move.
type LedgerMove struct {
	Outcome   string   // LedgerWouldMove, LedgerMoved, LedgerCompleted, or "" with nothing to move
	Moved     []string // the closed entries, by label
	Stuck     []string // entries re-verification skips as closed and rotation cannot archive
	Kept      int      // entries that stay
	KeptLines int
	MoveLines int
}

// The outcomes of a rotation. LedgerCompleted finishes a move that an earlier run left half done.
const (
	LedgerWouldMove = "would-move"
	LedgerMoved     = "moved"
	LedgerCompleted = "completed"
)
