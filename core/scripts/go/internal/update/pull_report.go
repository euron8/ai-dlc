package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// pullStampGate stops a pull whose stamp is not at its base, before any write.
func pullStampGate(w base.World, p Proj, gitDir string, d *Dist, pair pullPair, form string, flags ...string) error {
	stamp, there, err := StampRead(p)
	if err != nil || !there {
		return err
	}
	at, err := d.Commit(stamp.Commit.Value)
	if err != nil {
		return fmt.Errorf("the release %s names: %w", StampRel, err)
	}
	if at == pair.theirs {
		kept, err := pullKeptRead(w, gitDir)
		if err != nil {
			return err
		}
		deliver := "run " + applyRun(PullDeliverVerb) + " with this pull's base and this theirs after it" + pullBaseShown(p, pair.theirs)
		if rec, found, err := ReportRecordRead(w); err == nil && found && rec.TheirsCommit == pair.theirs && pullIsID(rec.BaseCommit) {
			deliver = "run " + applyRun(PullDeliverVerb, rec.BaseCommit, pair.theirs)
		}
		told := deliver
		flying, err := record.StatefileApplying(w)
		if err != nil {
			return err
		}
		if kept.Delivered == pair.theirs {
			// The record is made at the commit, before the push.
			told = "the update is committed. If its pull request is neither open nor merged, " + deliver + ": it goes on from the commit. If it is, there is nothing to do here; a new pull needs a newer theirs"
		} else if flying {
			from := at
			if m, there, err := applyMarkerRead(w); err == nil && there {
				from = m.began(d, at, at)
			}
			told = applyMarkerRel + " still stands, so " + applyRun(PullFinishVerb, from, pair.theirs) + applyCarriedHint + " comes before the delivery"
		}
		return &pullRefused{What: form + "-already-applied", Exit: 1, Told: fmt.Sprintf("the stamp names %s, which is this theirs: the project carries the pull; %s. Nothing was written.", at, told)}
	}
	way, err := pullNewerRead(d, at, pair.theirs)
	if err != nil {
		return err
	}
	if told := pullNotNewer(way, flags...); told != "" {
		// A pull begun by an engine that did not ask this goes on to its end.
		if begun, err := pullBegunSame(w, d, pair); err != nil {
			return err
		} else if !begun {
			return &pullRefused{What: form + "-theirs-not-newer", Exit: 1, Told: told + " Nothing was written."}
		}
	}
	if at != pair.from {
		return &pullRefused{What: form + "-base-stale", Exit: 1, Told: fmt.Sprintf(
			"the stamp names %s and this command names %s as <base>. <base> is the stamp's commit: run %s. Nothing was written.", at, pair.from, applyRun("pull "+form, append(flags, at, pair.theirs)...))}
	}
	return nil
}

// pullBegunSame: the mark of an apply that stands is of this pair.
func pullBegunSame(w base.World, d *Dist, pair pullPair) (bool, error) {
	m, there, err := applyMarkerRead(w)
	if err != nil || !there {
		return false, err
	}
	from, err := d.Commit(m.Base)
	if err != nil {
		return false, err
	}
	to, err := d.Commit(m.Theirs)
	return err == nil && from == pair.from && to == pair.theirs, err
}

// pullPhase times a phase of a run. A row that cannot be written changes nothing.
func pullPhase(r *pullRun, name, program string) (done func()) {
	from := r.W.Now()
	return func() {
		_ = r.W.FS.Append(r.Dir+"/timing.tsv", []byte(fmt.Sprintf("%s\t%s\t%d\tran\n", name, program, int(r.W.Now().Sub(from).Seconds()))), 0o644)
	}
}

// pullReport renders the region, puts it into the report, and verifies it. The first region a pull verifies is the one the
// operator approves.
func pullReport(r *pullRun, d *Dist, pair pullPair, record bool) (ReportRegion, error) {
	refs := ReportRefs{Dist: d.Dir(), Base: pair.from, Theirs: pair.theirs, rel: d, proj: r.Proj}
	done := pullPhase(r, "render", ReportRenderVerb)
	region, err := ReportRender(r.W, refs)
	done()
	if err != nil {
		return region, &pullRefused{What: "report-render", Exit: 2, Told: err.Error()}
	}
	if err = r.W.FS.WriteFile(r.Dir+"/region", []byte(region.Text), 0o644); err == nil {
		err = pullReportPut(r, d, pair, region.Text)
	}
	if err != nil {
		return region, &pullRefused{What: "report-write", Exit: 2, Told: fmt.Sprintf("the report could not be written: %v", err)}
	}
	fmt.Fprintln(r.W.Stdout, "PULL run="+base.ShownName(r.Dir))
	for _, n := range region.Refused {
		fmt.Fprintf(r.W.Stdout, "NOTE detector-refused %s its rows are not in the report\n", n)
	}
	done = pullPhase(r, "verify", ReportVerifyVerb)
	v, err := ReportVerify(r.W, refs, ReportVerifyOptions{Report: r.Proj.root + "/" + ReportRel, PullRecord: record, Fresh: &region})
	done()
	if err == nil && v.Outcome != ReportCurrent {
		err = fmt.Errorf("the report just written reads as %s", v.Outcome)
	}
	if err != nil {
		return region, &pullRefused{What: "report-verify", Exit: 2, Told: strings.TrimRight(v.Cause, "\n") + "\n" + err.Error()}
	}
	if v.Cause != "" {
		fmt.Fprint(r.W.Stderr, v.Cause)
	}
	return region, nil
}

// pullReportPut puts the region into the report. A report of another pull is set aside whole, and a new one started: its
// prose is about other commits.
func pullReportPut(r *pullRun, d *Dist, pair pullPair, region string) error {
	was, there, err := r.Proj.Read(ReportRel)
	if err != nil {
		return err
	}
	fresh := func(title string) error {
		return pullPut(r.Proj, ReportRel, []byte("# reconcile report"+title+"\n\n"+region))
	}
	if !there {
		return fresh("")
	}
	short := func(a, b string) string { return a[:12] + ".." + b[:12] }
	from := "<unidentified>"
	if old, ok := ReportRegionOf(was); ok {
		if b, t, ok := ReportPairOf(old); ok {
			bc, bErr := d.Commit(b)
			tc, tErr := d.Commit(t)
			if bErr == nil && tErr == nil {
				if bc == pair.from && tc == pair.theirs {
					next, ok := ReportSplice(was, region)
					if !ok {
						return fmt.Errorf("%s does not hold one whole generated region: mend its markers, or move the file away", ReportRel)
					}
					return pullPut(r.Proj, ReportRel, next)
				}
				from = short(bc, tc)
			}
		}
	}
	aside := r.Dir + "/report.previous.md"
	if err := r.W.FS.WriteFile(aside, was, 0o644); err != nil {
		return err
	}
	now := short(pair.from, pair.theirs)
	if err := fresh(" — " + now); err != nil {
		return err
	}
	fmt.Fprintf(r.W.Stdout, "NOTE report-restarted %s -> %s: the report's prose described another pull; it was set aside at %s\n", from, now, base.ShownName(aside))
	if err := pullRestartedAdd(r, pair.theirs, ApplyRow{Kind: ApplyNote, Code: pullRestartedCode, Subject: "ai-dlc-pull/" + r.Name + "/report.previous.md", Detail: from + " -> " + now}); err != nil {
		fmt.Fprintf(r.W.Stderr, "pull: the pull request will not say that the report was restarted: %v\n", err)
	}
	return nil
}

const pullRestartedCode = "report-restarted"

func pullRestartedAdd(r *pullRun, theirs string, row ApplyRow) error {
	at := pullRunsFile(r.GitDir, "report-restarted")
	text, there, err := pullReadThere(r.W, at)
	if err != nil {
		return err
	}
	rec := pullRestarted{Theirs: theirs}
	if there {
		have, err := pullRestartedParse(text)
		if err != nil {
			return fmt.Errorf("%s: %w", base.ShownName(at), err)
		}
		if have.Theirs == theirs && !have.Delivered {
			rec = have
		}
	}
	rec.Rows = append(rec.Rows, row)
	if text, err = pullRestartedFormat(rec); err != nil {
		return err
	}
	return r.W.FS.WriteFile(at, text, 0o644)
}

// pullPut writes a file of the project, and the directories it needs.
func pullPut(p Proj, rel string, text []byte) error {
	at, err := p.Path(rel)
	if err != nil {
		return err
	}
	if err := p.w.FS.Mkdir(at[:strings.LastIndex(at, "/")], 0o755); err != nil {
		return err
	}
	return p.w.FS.WriteFile(at, text, 0o644)
}
