package record

import "ai-dlc/internal/base"

// ArtifactLedgerPath is the write ledger of the World's project. For another tree's ledger the caller hands
// these functions a World whose Root is that tree.
func ArtifactLedgerPath(w base.World) string {
	return OutputPath(w, "planning-artifacts/.artifact-writes.jsonl")
}

// ArtifactLedger is what a read of the write ledger found.
type ArtifactLedger struct {
	Answer  ArtifactAnswer
	Rows    []ArtifactRow // both kinds, in file order; also given beside ArtifactUnparseable
	Skipped int           // lines that were not a JSON object
	Err     error         // with ArtifactUnreadable: why
}

// ArtifactWrites reads the write ledger. Absent, unreadable and unparseable are three answers: a reader that
// joins files refuses on the last two and never takes them for "nothing was recorded".
func ArtifactWrites(w base.World) ArtifactLedger {
	data, absent, err := spawnReadFile(w, ArtifactLedgerPath(w))
	if err != nil {
		return ArtifactLedger{Answer: ArtifactUnreadable, Err: err}
	}
	if absent {
		return ArtifactLedger{Answer: ArtifactAbsent}
	}
	rows, skipped, answer := ArtifactParse(data)
	return ArtifactLedger{Answer: answer, Rows: rows, Skipped: skipped}
}

// ArtifactSealAppend adds one seal row with one write call. An empty TS is filled from the clock.
func ArtifactSealAppend(w base.World, s ArtifactSeal) error {
	if s.TS == "" {
		s.TS = spawnNow(w)
	}
	return spawnAppend(w, ArtifactLedgerPath(w), ArtifactSealEncode(s))
}

// ArtifactWriteAppend adds one write row with one write call. An empty TS is filled from the clock.
func ArtifactWriteAppend(w base.World, r ArtifactWrite) error {
	if r.TS == "" {
		r.TS = spawnNow(w)
	}
	return spawnAppend(w, ArtifactLedgerPath(w), ArtifactWriteEncode(r))
}
