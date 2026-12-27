package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// pullClassifyLedger puts the questions of the report's blocks into the pull's ledger, each once, and gives the decisions
// the session made alone.
func pullClassifyLedger(p Proj, d *Dist, theirs string) ([]ApplyDecision, error) {
	text, there, err := p.Read(ReportRel)
	if err != nil || !there {
		return nil, err
	}
	blocks, err := pullBlocks(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ReportRel, err)
	}
	var made []ApplyDecision
	for _, b := range blocks { // before any question is kept: a decision that cannot be a line is found while nothing is written
		if b.Kind == pullJudgment {
			if _, err := ApplyDecisionLine(b.decided()); err != nil {
				return nil, fmt.Errorf("%s: the block %s of %s: %w", ReportRel, base.ShownName(b.ID), base.ShownName(b.File), err)
			}
		}
	}
	for _, b := range blocks {
		if b.Kind == pullJudgment {
			made = append(made, b.decided())
			continue
		}
		at := b.at()
		digest, err := KeyDigest(d, theirs, p, at, b.row())
		if err != nil {
			return nil, err
		}
		if err := pullAskKeep(p, ApplyAsk{Family: b.Kind, Path: at, Digest: digest}, at, theirs); err != nil {
			return nil, err
		}
	}
	return made, nil
}

// pullAskKeep puts a question into the ledger, with the committed content of the file it is about.
func pullAskKeep(p Proj, a ApplyAsk, at, theirs string) error {
	blob, there, err := p.Head(at)
	if err != nil {
		return err
	}
	if !there {
		blob = "MISSING"
	}
	_, err = KeyLedgerAdd(p, KeyLedgerRow{Family: a.Family, Path: a.Path, Digest: a.Digest, State: blob, Theirs: theirs})
	return err
}
