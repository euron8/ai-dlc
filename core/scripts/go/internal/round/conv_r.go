package round

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// convRForged lists the snapshots of a pass and of the pass before it that are there and do not hold the bytes
// they are named for. One that is there and cannot be read is an error.
func (r *convRun) convRForged(p mergeAdvDeriveOpenPass, sha string) ([]string, error) {
	pairs := mergeAdvRepairPairs(sha)
	pred, err := mergeAdvDerivePred(r.w, p.Dir, p.Artifact, p.Pass)
	if err != nil {
		return nil, err
	}
	if pred != "" {
		data, err := r.w.FS.ReadFile(pred)
		if err != nil && !mergePathGone(err) {
			return nil, err
		}
		before, _ := MergeAdvFindings(data, "stories", "").Field("artifact_sha")
		pairs = append(pairs, mergeAdvRepairPairs(before)...)
	}
	var out []string
	seen := map[string]bool{}
	for _, x := range pairs {
		at, ok := record.MergeSnapshotPath(p.Dir, x.Sha)
		if !ok || seen[at] {
			continue
		}
		seen[at] = true
		snap, err := r.convFile(at)
		if err != nil {
			return nil, err
		}
		if snap.There && !record.MergeSnapshotIs(x.Sha, snap.Data) {
			out = append(out, at)
		}
	}
	return out, nil
}

// convArmR derives again the repair-introduced count of every pass after the first that declares one. A snapshot
// that does not hold the bytes it is named for is a finding. A pass that declares fewer than its bytes give, or what an
// earlier release derived, stands, with a note, and the
// keys derived are kept for arm J3. The answer is non-nil only when the arm could not run.
func (r *convRun) convArmR() *base.Result {
	stop := func(name string, err error) *base.Result {
		res := convCouldNotRun(r.w, r.mode, "%s: arm R cannot derive the repair-introduced count of %s: %v", ConvergeVerb, name, err)
		return &res
	}
	for i := 1; i < len(r.passes); i++ {
		if !r.passes[i].HasRepair {
			continue
		}
		file := r.passes[i].File
		name := convBase(file)
		p, refused, err := mergeAdvDeriveLoad(r.w, file)
		if refused != "" {
			r.unjudge("R", convWhyRefused, name+": its repair-introduced count could not be derived: "+refused)
			continue
		}
		if err != nil {
			return stop(name, err)
		}
		sha, _ := MergeAdvFindings(p.Data, "stories", "").Field("artifact_sha")
		got, err := mergeAdvRepairDerive(r.w, mergeAdvRepairAsk{
			Body: p.Data, Name: p.Name, Pairs: mergeAdvRepairPairs(sha),
			SprintDir: p.Dir, Artifact: p.Artifact, Pass: p.Pass,
			Measure: mergeAdvRepairMeasure(p.Data), Snapshot: mergeAdvRepairStored(r.w, p.Dir),
		})
		if err != nil {
			return stop(name, err)
		}
		if got.State == mergeAdvRepairPending {
			forged, err := r.convRForged(p, sha)
			if err != nil {
				return stop(name, err)
			}
			if len(forged) > 0 {
				r.fail("R", file, name+" declares findings_major_repair_introduced="+r.passes[i].RepairLine+", and it cannot be derived again: the bytes of "+strings.Join(forged, ", ")+" do not hash to the name they stand under. Fix: put back under each name the bytes the pass reviewed.")
				continue
			}
			r.unjudge("R", convWhyNoRecord, name+": its repair-introduced count could not be derived: "+got.Why)
			continue
		}
		if r.rr.derived == nil {
			r.rr.derived = map[string][]string{}
		}
		r.rr.derived[file] = got.Keys
		digits, keys := convRiDeclared(p.Data)
		read := r.passes[i].Repair
		kind := convRiStands(digits, keys, got)
		edited := r.passes[i].Att == seal.AttestDiffers
		if edited {
			kind = convRiEdited(digits, keys, read, got)
		}
		switch kind {
		case convRiFewer, convRiOld:
			r.say("%s", convRiNote(kind, name, digits, keys, read, got))
		case convRiDiffers:
			if !edited {
				read = digits
			}
			r.fail("R", file, convRiFinding(name, digits, keys, read, edited, got))
		}
	}
	return nil
}
