package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// pullSettled is what the session decided in the report's blocks and in the conflicts of the overrides, each a row of the pull's
// decisions. Open is a line for each block that does not say which side its file takes.
type pullSettled struct {
	Made []ApplyDecision
	Open []string
}

// pullClassifyTaken reads the blocks, and what became of each conflict in the pull's ledger. It keeps the files of the blocks in
// the ledger too, by which the delivery knows them for the pull's.
func pullClassifyTaken(r *pullRun, d *Dist, theirs string) (out pullSettled, err error) {
	p := r.Proj
	text, _, err := p.Read(ReportRel)
	if err != nil {
		return out, err
	}
	blocks, err := pullBlocks(text)
	if err != nil {
		return out, fmt.Errorf("%s: %w", ReportRel, err)
	}
	snap, _, err := pullRunsSnapshot(r.W, r.GitDir)
	if err != nil {
		return out, err
	}
	stays, err := pullStaying(r, snap)
	if err != nil {
		return out, err
	}
	type kept struct {
		ask ApplyAsk
		at  string
	}
	var keep []kept
	told, spoken := map[string]bool{}, map[string]bool{}
	for _, b := range blocks { // before anything is kept: a decision that cannot be a line is found while nothing is written
		spoken[b.at()] = true
		from := theirs
		if _, there, err := d.Blob(theirs, b.core()); err != nil {
			return out, err
		} else if !there {
			if stays[b.core()] { // nothing of it is the update's, and the kept file has its own row
				continue
			}
			from = ""
		}
		at, digest := b.at(), "-"
		if b.Kind != pullJudgment {
			if digest, err = KeyDigest(d, theirs, p, at, b.row()); err != nil {
				return out, err
			}
			keep = append(keep, kept{ApplyAsk{Family: b.Kind, Path: at, Digest: digest}, at})
			told[digest] = true
		}
		if b.unnamed() {
			out.Open = append(out.Open, fmt.Sprintf("the block %s of %s", base.ShownName(b.ID), base.ShownName(b.File)))
			continue
		}
		was, err := pullWas(p, snap, theirs, at)
		if err != nil {
			return out, err
		}
		made := b.decided(digest, was, from)
		if _, err := ApplyDecisionLine(made); err != nil {
			return out, fmt.Errorf("%s: the block %s of %s: %w", ReportRel, base.ShownName(b.ID), base.ShownName(b.File), err)
		}
		out.Made = append(out.Made, made)
	}
	for _, k := range keep {
		if err := pullAskKeep(p, k.ask, k.at, theirs); err != nil {
			return out, err
		}
	}
	rows, err := KeyLedgerRead(p)
	if err != nil {
		return out, err
	}
	merges := pullMergesOf(p, theirs)
	for _, row := range rows {
		// The apply that went through has dropped each conflict that is no concern of this pull.
		if told[row.Digest] || row.Theirs != theirs && row.Family != keyConflictHunk {
			continue
		}
		switch row.Family {
		case keyConflictHunk:
			_, row.Path = merges.carries(row.Path, row.Digest) // a renamed override is not a retired one
			made, settled, err := pullHunkTaken(p, row)
			if err != nil {
				return out, err
			}
			if settled {
				out.Made = append(out.Made, made)
			}
		case keyClassifyConflict, keyBlend: // an earlier engine asked, and the report it asked from is gone
			if spoken[row.Path] { // a block that has since been written anew
				continue
			}
			was, err := pullWas(p, snap, theirs, row.Path)
			if err != nil {
				return out, err
			}
			out.Made = append(out.Made, pullEarlierTaken(row, was))
		}
	}
	return out, nil
}

// pullStaying is the files, by their names in the release, that an apply of this pull left as the project has them: the release gives
// them up.
func pullStaying(r *pullRun, snap pullSnapshot) (map[string]bool, error) {
	lines, err := pullRunLines(r.W, r.GitDir, snap.Run)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, row := range pullRowsOf(lines) {
		if row.Kind == ApplyWorklist && row.Code == applyKeptCode {
			out[applyUnshown(row.Subject)] = true
		}
	}
	return out, nil
}

// pullWas is the blob of a file as it was before the pull: what the project had not committed then, else what its last commit before the
// update holds. "" is none, or none that can be read.
func pullWas(p Proj, snap pullSnapshot, theirs, at string) (string, error) {
	if snap.Theirs == theirs {
		if i := slices.IndexFunc(snap.Rows, func(s pullStatusRow) bool { return s.Path == at }); i >= 0 && distIsID(snap.Rows[i].Work) {
			return snap.Rows[i].Work, nil
		}
	}
	commit, _, err := pullBaseStamp(p, theirs)
	if err != nil {
		return "", nil // no row is worth stopping the update for: it then names the release's side alone
	}
	if commit == "" {
		if head, err := pullHeadStamp(p); err != nil || head.names(theirs) {
			return "", nil // the update came in the first commit
		}
		commit = "HEAD"
	}
	blob, _, err := p.in(commit, at)
	return blob, err
}

// pullHunkTaken is the decision on a conflict that a merge left in an override, once the file holds its marks no more.
func pullHunkTaken(p Proj, row KeyLedgerRow) (made ApplyDecision, settled bool, err error) {
	now, there, err := p.Read(row.Path)
	if err != nil {
		return made, false, err
	}
	if there && len(applyMarkLines(now, nil)) > 0 {
		return made, false, nil
	}
	var both []byte
	if distIsID(row.State) { // an earlier engine kept a word there
		look := p.Git(nil, "cat-file", "-e", row.State)
		if look.Err != nil || look.Exit > 1 {
			return made, false, fmt.Errorf("the conflict in %s could not be looked up%s", base.ShownName(row.Path), distSaid(look))
		}
		if look.Exit == 1 { // git tidied it away
			row.State = ""
		} else if both, err = ovrBlob(p, row.State); err != nil {
			return made, false, err
		}
	}
	_, prior, err := ovrRows(p)
	if err != nil {
		return made, false, err
	}
	was, retired := "", false
	for _, o := range prior {
		if o.Path == row.Path {
			if retired = o.Resolved == "-"; distIsID(o.Ours) {
				was = o.Ours
			}
		}
	}
	return pullHunkDecision(row, both, now, there, retired, was), true, nil
}

// pullAskKeep puts a row into the ledger, with the committed content of the file it is about.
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

// pullUnnamed is the refusal of blocks that leave their side open.
func pullUnnamed(open []string, again string) error {
	return errors.New("no side is named in " + strings.Join(open, ", ") + " of " + ReportRel +
		". Decide each now by what you recommend, and write it as the block's `action:`, `take-theirs`, `keep-ours` or `blend`, with the reason in its `note:`. Make the file so. Then run " + again)
}
