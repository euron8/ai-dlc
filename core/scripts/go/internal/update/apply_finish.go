package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	applyMarkerRel = KeyApplyingRel
	applyMaskRel   = ".claude/skills/ai-dlc-update/mask-reinject" + ".md"
)

// finish is ApplyFinish once both commits are known.
func (a *applyPull) finish() (ApplyReport, error) {
	if ok, err := a.ledger(); err != nil {
		return a.fail(err)
	} else if !ok {
		return a.stop(ApplyAskOpen)
	}
	d, p := a.refs.Dist, a.refs.Proj
	stamp, present, err := StampRead(p)
	if err == nil && !present {
		err = fmt.Errorf("the project has no %s, so there is nothing to move", StampRel)
	}
	if err != nil {
		return a.fail(err)
	}
	marker, flying, err := applyMarkerRead(a.w)
	if err != nil {
		return a.fail(err)
	}
	theirs, err := a.coreTree(a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	if flying {
		wrote, err := a.trees(marker.Theirs)
		if err != nil {
			return a.fail(fmt.Errorf("the marker of the pull in flight names a release that cannot be read: %w", err))
		}
		named, err := a.trees(a.refs.Theirs)
		if err != nil {
			return a.fail(err)
		}
		if wrote != named {
			a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyDecide, "restamp-identity-mismatch", StampRel,
				"the project was written from %s, and this command names %s, whose files are others. Nothing was written. Finish that pull with %s, then run %s to bring the project to %s",
				base.ShownName(marker.Theirs), base.ShownName(a.req.Theirs), applyForms{marker.Base, marker.Theirs}.next(applyNextFinish), a.shown().next(applyNextApply), base.ShownName(a.req.Theirs)))
			return a.stop(ApplyMismatch)
		}
		at, err := a.stamped(stamp)
		if err != nil {
			return a.fail(err)
		}
		held, err := a.trees(at)
		if err != nil {
			return a.fail(err)
		}
		// A marker from another base than the stamp's recorded other merges. One that cannot be read is told by the apply.
		if from, err := a.trees(marker.Base); held != wrote && (err != nil || from != held) {
			a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyDecide, "restamp-base-mismatch", StampRel,
				"the project was written by a pull from %s, and it is stamped with %s, so the merges between the two were not told. Nothing was written. Run %s first",
				base.ShownName(marker.Base), base.ShownName(stamp.Commit.Value), applyForms{stamp.Commit.Value, a.req.Theirs}.next(applyNextApply)))
			return a.stop(ApplyMismatch)
		}
	}
	files, err := applyRelease(d, a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	if err := a.strays(files); err != nil {
		return a.fail(err)
	}
	if err := a.finishRows(stamp, marker, flying, files, theirs); err != nil {
		return a.fail(err)
	}
	if applyOutstanding(a.rep.Rows, ApplyWorklist) {
		return a.stop(ApplyWithheld)
	}
	return a.stampNow(flying)
}

// shown is the pull as its caller named it, for the commands of rows.
func (a *applyPull) shown() applyForms { return applyForms{a.req.Base, a.req.Theirs} }

func (a *applyPull) coreTree(ref string) (string, error) {
	id, there, err := a.refs.Dist.Blob(ref, "core")
	if err == nil && !there {
		err = fmt.Errorf("%s has no core directory", base.ShownName(ref))
	}
	return id, err
}

// finishRows makes every check of the tree. A WORKLIST row holds the stamp.
func (a *applyPull) finishRows(stamp Stamp, marker applyMarker, flying bool, files map[string]DistFile, theirs string) error {
	say := func(rows ...ApplyRow) { a.rep.Rows = append(a.rep.Rows, rows...) }
	refs := a.shown()
	again := "Then run " + refs.next(applyNextFinish)

	want, err := applyGoWant(a.refs.Dist, a.refs.Theirs)
	if err != nil {
		return err
	}
	have, _, err := applyGoRead(a.refs.Proj, applyGoTreeRel)
	if err != nil {
		return err
	}
	left, err := applyGoLeft(a.refs.Proj)
	if err != nil {
		return err
	}
	if names, why := incomingDiff(have, want); len(names) > 0 || len(left) > 0 {
		detail := applyGoLines(applyGoTreeRel, applyGoFound{names: names, why: why})
		if len(names) == 0 {
			detail = "a run was stopped and left " + strings.Join(left, " and ")
		}
		say(applyRowOf(ApplyWorklist, "finish-go-tree", applyGoTreeRel, "it is not, whole, the release's: %s. Run %s again, which puts it in place. %s", detail, refs.next(applyNextApply), again))
	}

	missing, err := a.missing(files)
	if err != nil {
		return err
	}
	// Which files still wait for the pull is told against the release the stamp names. Any other base would find none.
	at, err := a.stamped(stamp)
	if err != nil {
		return err
	}
	from, err := a.coreTree(at)
	if err != nil {
		return err
	}
	given, err := a.coreTree(a.refs.Base)
	if err != nil {
		return err
	}
	unapplied := map[string]bool{}
	var changed []applyFile
	switch {
	case from == given:
		if changed, err = a.finishFiles(files); err != nil {
			return err
		}
		rows := applyUnapplied(changed, refs, a.restore)
		for _, r := range rows {
			unapplied[r.Subject] = true
		}
		say(rows...)
	case at == a.refs.Theirs && !flying && len(missing) > 0:
		say(applyRowOf(ApplyWorklist, "finish-base-unverified", StampRel, "the stamp names %s already and no pull is in flight, but core files are missing: do what each finish-declared-missing row says before you deliver", base.ShownName(a.req.Theirs)))
	case at == a.refs.Theirs && !flying:
		say(applyRowOf(ApplyWorklist, "finish-base-unverified", StampRel, "the stamp names %s already and no pull is in flight, so an earlier finish did this and nothing is left to do here: deliver", base.ShownName(a.req.Theirs)))
	default:
		say(applyRowOf(ApplyWorklist, "finish-base-unverified", StampRel, "the stamp names %s and this command names %s as the base, whose core files are others, so what the pull has not written cannot be told. Run %s",
			base.ShownName(stamp.Commit.Value), base.ShownName(a.req.Base), applyForms{stamp.Commit.Value, a.req.Theirs}.next(applyNextFinish)))
	}

	for _, f := range missing {
		if !unapplied[base.ShownName(f.Project)] {
			say(applyRowOf(ApplyWorklist, "finish-declared-missing", f.Project, "the release has this core file and the project does not; to delete one is not a way to settle it. %s. %s", a.restore(f), again))
		}
	}
	if flying {
		dropped, err := a.dropped(marker.Open)
		if err != nil {
			return err
		}
		wait := map[string]string{}
		for _, d := range dropped {
			keep, err := a.answers.keeps(d.Ask)
			if err != nil {
				return fmt.Errorf("whether %s is to stay was not told: %w", base.ShownName(d.Path), err)
			}
			if !keep {
				wait[d.Path] = d.Ask.Digest
			}
		}
		say(applyOpenLeft(marker.Open, wait, refs)...)
		for _, s := range []struct {
			word string
			set  applyMarkerSet
		}{{applyMarkerClassify, marker.Classify}, {applyMarkerTemplate, marker.Template}} {
			now := map[string]applyNow{}
			for _, f := range s.set.Files {
				now[f.Path] = applyNowOf(a.refs.Proj, f.Path)
			}
			say(applyMergesLeft(s.word, s.set, now, refs)...)
		}
		if slices.ContainsFunc(marker.Template.Files, func(f applyMarkerFile) bool { return f.Path == settingsPath }) {
			owed, err := applySettingsOwed(a.refs)
			if err != nil {
				return err
			}
			if owed {
				say(applyRowOf(ApplyWorklist, "finish-template-json-unmerged", settingsPath, "the release's settings are still not all in it: run `%s`. %s. To keep the file as it is, take its `template:` line out of %s and lower the number on the `template-hashes:` line by one",
					NextStep(SettingsMergeVerb, "--base", a.refs.Base, "--theirs", a.refs.Theirs), again, applyMarkerRel))
			}
		}
	}
	if from == given {
		if err := a.finishRefile(changed); err != nil {
			return err
		}
	}
	hits := ClassifyCollisions(a.w, a.refs, ClassifySides{Theirs: true})
	if err := hits.Err(); err != nil {
		return fmt.Errorf("whether an extension still owes a label was not told: %w", err)
	}
	own, err := applyRelabelOwn(a.refs.Proj, hits.Rows)
	if err != nil {
		return err
	}
	say(applyLabelsLeft(own, NextStep(ApplyRelabelVerb, "--theirs", a.refs.Theirs, "--write"))...)
	modes, err := a.modes(files)
	if err != nil {
		return err
	}
	for _, f := range modes {
		if !unapplied[base.ShownName(f.Project)] {
			say(applyRowOf(ApplyWorklist, "finish-exec-owed", f.Project, "%s. %s", applyModeStep(f), again))
		}
	}
	return nil
}

func applyNowOf(p Proj, rel string) applyNow {
	_, there, err := p.Lstat(rel)
	if err != nil {
		return applyNow{Fault: err.Error()}
	}
	if !there {
		return applyNow{Gone: true}
	}
	s, err := applyProjectSide(p, rel)
	if err != nil {
		return applyNow{Fault: err.Error()}
	}
	return applyNow{Side: s}
}

// finishFiles classifies the pull's files again, and says of each with filled values whether it is the release's
// outside them.
func (a *applyPull) finishFiles(now map[string]DistFile) (files []applyFile, err error) {
	buckets := ClassifyBuckets(a.w, a.refs)
	if err := buckets.Err(); err != nil {
		return nil, fmt.Errorf("which files still wait for the pull was not told: %w", err)
	}
	if err := a.classified(buckets.Rows); err != nil {
		return nil, err
	}
	for _, c := range buckets.Rows {
		f := applyFile{Core: c.Core, Project: c.Project, Bucket: c.Bucket, Theirs: applyReleaseSide(now, c.Core)}
		files = append(files, f)
		if applyActOf(c.Core, c.Bucket) != applyActMerge || !slices.Contains(ClassifySited(), c.Core) || f.Theirs.Blob == "" {
			continue
		}
		answer := ClassifySiteFile(a.w, a.refs, c.Core, a.refs.Theirs)
		if applySitesMatch(answer) {
			continue
		}
		var said []string
		for _, s := range answer.Rows {
			if s.Failing {
				said = append(said, s.Status+" "+s.Detail)
			}
		}
		if err := answer.Err(); err != nil {
			said = append(said, err.Error())
		}
		a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyNote, "finish-unverified", c.Project,
			"it carries values filled in at setup, and differs from the release's outside them, so whether it was merged is not told here: look that the release's changes are in it. %s", strings.Join(said, "; ")))
	}
	return files, nil
}

// finishRefile holds the stamp while skills the project added to core's own list are not in the project's list.
func (a *applyPull) finishRefile(changed []applyFile) error {
	rel, _ := base.MapToInstalled(applySkillSchema)
	ours, there, err := a.refs.Proj.Read(rel)
	if err != nil {
		return err
	}
	theirs, shipped, err := a.refs.Dist.Show(a.refs.Theirs, applySkillSchema)
	if err != nil {
		return err
	}
	if !there || !shipped || string(ours) == string(theirs) {
		return nil
	}
	drift := ClassifyCoreDrift(a.w, a.refs, nil)
	if err := drift.Err(); err != nil {
		return fmt.Errorf("whether %s was changed in place was not told: %w", rel, err)
	}
	if !slices.ContainsFunc(drift.Rows, func(d ClassifyDrift) bool { return d.Status == applyDrifted && d.Core == applySkillSchema }) {
		return nil
	}
	was, _, err := a.refs.Dist.Show(a.refs.Base, applySkillSchema)
	if err != nil {
		return err
	}
	list, there, err := a.refs.Proj.Read(applySkillsRel)
	if err != nil {
		return err
	}
	owed, err := applySkillsOwed(applyRefileIn{Base: was, Theirs: theirs, Project: ours, Extension: list, HasExtension: there})
	if err != nil {
		return fmt.Errorf("which skills the project added to %s was not told: %w", rel, err)
	}
	if len(owed) == 0 {
		return nil
	}
	refs := a.shown()
	a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyWorklist, "finish-refile-owed", rel,
		"skills the project added here are not in %s: %s. Run %s again, which moves them when nothing else in the file was changed; or add each to that file and put the release's file back: `git -C %s show %s > %s`. Then run %s",
		applySkillsRel, strings.Join(owed, " "), refs.next(applyNextApply), nextQuote(a.refs.Dist.Dir()), nextQuote(a.refs.Theirs+":"+applySkillSchema), nextQuote(rel), refs.next(applyNextFinish)))
	return nil
}

// stampNow moves the stamp and then takes the marker away.
func (a *applyPull) stampNow(flying bool) (ApplyReport, error) {
	d, p := a.refs.Dist, a.refs.Proj
	short, err := applyShortID(d, a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	text, there, err := d.Show(a.refs.Theirs, "VERSION")
	if err == nil && !there {
		err = errors.New("the release has no VERSION file")
	}
	version := base.TrimSpaceC(string(text))
	if err == nil && version == "" {
		err = errors.New("the release's VERSION file is empty")
	}
	if err != nil {
		return a.fail(fmt.Errorf("the stamp is not moved: %w", err))
	}
	// Before the stamp moves: a release that cannot be built must not leave a pull half finished.
	in, err := IncomingBuild(a.w, d, a.refs.Theirs)
	if err != nil {
		return a.fail(fmt.Errorf("the stamp is not moved: %w", err))
	}
	pair := StampPair{Version: version, Commit: short}
	var tool *StampPair
	if a.req.Carried {
		tool = &pair
	}
	a.rep.Wrote = true
	if err := StampWrite(p, &pair, tool); err != nil {
		return a.fail(err)
	}
	moved := base.ShownName(a.req.Base) + " -> " + short
	a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyResolved, "restamp", moved, ""))
	if tool != nil {
		a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyResolved, "restamp-machinery", moved, "the pull brought the update tool too, so the tool's version and commit moved to %s with the rulebook's", version))
	}
	if flying {
		if err := a.w.FS.Remove(record.StatefileApplyingPath(a.w)); err != nil {
			return a.fail(a.markerStays(err))
		}
		if _, still, err := p.Lstat(applyMarkerRel); err != nil || still {
			return a.fail(a.markerStays(err))
		}
	} else {
		a.rep.Rows = append(a.rep.Rows, ApplyRow{Kind: ApplyDecide, Code: "restamp-identity-unchecked", Subject: StampRel, Advisory: true,
			Detail: applyOneLine("the stamp was moved, but there was no " + applyMarkerRel + ", so nothing shows that " + base.ShownName(a.req.Theirs) + " is the release this project was written from: look before the next pull, which starts from this stamp")})
	}
	a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyResolved, "consistent", short, "every check of the project against the release passed"))
	a.rep.Outcome = ApplyFinished
	if err := a.after(in); err != nil {
		return a.fail(fmt.Errorf("the stamp is moved and the pull is finished, but what the release says of the project could not be read: %w", err))
	}
	return a.rep, nil
}

func (a *applyPull) markerStays(err error) error {
	return errors.Join(fmt.Errorf("the stamp is moved, and %s could not be removed, so the project still reads as in the middle of a pull: take it away with `rm -- %s`", applyMarkerRel, applyMarkerRel), err)
}

// applyShortID is the short name of a commit, as stamps and overrides hold it.
func applyShortID(d *Dist, commit string) (string, error) {
	out := d.Git(nil, "rev-parse", "--short", commit)
	short := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || short == "" || !strings.HasPrefix(commit, short) {
		return "", fmt.Errorf("the short name of %s could not be read%s", commit, distSaid(out))
	}
	return short, nil
}
