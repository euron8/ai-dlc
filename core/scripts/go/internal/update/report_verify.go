package update

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
)

// reportBuckets is the name the classifying detector has in ReportRegion.Refused.
const reportBuckets = "buckets"

// ReportVerify renders the region again, holds the report's against it, and says why they differ. With an error
// nothing was decided, and a pull stops. ReportPreclassifyRefused, ReportRecordUnreadable, ReportUnreadable and
// ReportTextUnreadable always come with one; any other outcome comes with none.
func ReportVerify(w base.World, r ReportRefs, o ReportVerifyOptions) (ReportVerdict, error) {
	if o.ForApply && (o.Fresh != nil || o.PullRecord) {
		return ReportVerdict{}, errors.New("a verification for the apply renders for itself and writes no record")
	}
	report, err := w.FS.ReadFile(o.Report)
	if err != nil {
		return reportStopped(r, ReportUnreadable, fmt.Errorf("the report %s cannot be read: %w", base.ShownName(o.Report), err))
	}
	p, err := projShared(w, r.proj, w.Root)
	if err != nil {
		return ReportVerdict{}, err
	}
	d := distShared(w, r.rel, r.Dist)
	r.rel, r.proj = d, p
	var now ReportRecord
	if now.BaseCommit, err = d.Commit(r.Base); err != nil {
		return ReportVerdict{}, err
	}
	if now.TheirsCommit, err = d.Commit(r.Theirs); err != nil {
		return ReportVerdict{}, err
	}
	full := ReportRefs{Dist: r.Dist, Base: now.BaseCommit, Theirs: now.TheirsCommit}
	dir, top, err := reportRecordDir(w, p)
	if err != nil {
		return ReportVerdict{}, err
	}
	var old ReportRecord
	had := false
	if top {
		if old, had, err = reportRecordAt(w, p, dir); err != nil {
			return reportStopped(full, ReportRecordUnreadable, err)
		}
	}
	fresh := o.Fresh
	if fresh == nil {
		got, err := ReportRender(w, r)
		if err != nil {
			return ReportVerdict{}, err
		}
		fresh = &got
	}
	region, _ := ReportRegionOf(report)
	ask := reportAsk{Refs: full, Report: reportNormal(region, r.Theirs), Fresh: reportNormal(fresh.Text, r.Theirs)}
	for _, n := range fresh.Refused {
		ask.PreclassifyRefused = ask.PreclassifyRefused || n == reportBuckets
	}
	if o.ForApply && had && old.BaseCommit == now.BaseCommit && old.TheirsCommit == now.TheirsCommit {
		ask.Recorded = old.Region
	}
	v := reportDecide(ask)
	v.Refused = fresh.Refused
	v.Cause = reportCause(ask, v)
	switch v.Outcome {
	case ReportPreclassifyRefused:
		return v, errors.New("the files were not classified on this run, so the report cannot be verified")
	case ReportTextUnreadable:
		return v, fmt.Errorf("%s holds a byte that is not UTF-8, and what renders now differs", base.ShownName(dir+"/"+reportRecordName))
	case ReportCurrent:
		if o.ForApply {
			return v, nil
		}
		if v.Record = ReportRecordNotTopLevel; top {
			now.Region = ask.Fresh
			var failed error
			if v.Record, failed = reportRecordKeep(w, p, dir, now, o.PullRecord); failed != nil {
				if v.Record == "" {
					return reportStopped(full, ReportRecordUnreadable, failed)
				}
				v.Cause = fmt.Sprintf("  the record of this approval, or the driver's mark beside it, was not written: %v\n", failed)
			}
		}
	}
	return v, nil
}

func reportStopped(r ReportRefs, outcome string, err error) (ReportVerdict, error) {
	return ReportVerdict{Outcome: outcome, Cause: reportStopCause(r, outcome, err.Error())}, err
}
