package update

import (
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// selfupAsk is what the self-update asks of the engine's other units.
type selfupAsk struct {
	clone     func(w base.World, project string) (dir string, present bool, err error)
	machinery func(d *Dist, from, theirs string) ([]string, error)
	buckets   func(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyFile]
	safe      func(w base.World, d *Dist, p Proj, stamp Stamp, theirs string) (IncomingVerdict, error)
}

var selfupReal = selfupAsk{CloneFind, ClassifyMachinery, ClassifyBuckets, IncomingSafe}

const (
	selfupGateFile = "core/skills/ai-dlc/steps/gate-validation.md"
	selfupMapFile  = "core/skills/ai-dlc/enforcement-map.yaml"
	selfupHookFile = "core/git-hooks/pre-push"
	selfupReports  = "_bmad-" + "output/ai-dlc-update"
	selfupStamp    = "20060102T150405Z"
)

// selfupDesk is one self-update at work: the project, the clone and the range, all resolved.
type selfupDesk struct {
	w     base.World
	ask   selfupAsk
	refs  ClassifyRefs
	stamp Stamp
	skill string // the stamp's machinery commit, whole
}

// selfupJudged is what the arms found for one range.
type selfupJudged struct {
	rows   []SelfupRow
	inputs []selfupInput
	plan   selfupPlan
	carry  string // "clean", "carried" or "" for not known
}

func (j *selfupJudged) say(word, subject, format string, a ...any) {
	j.rows = append(j.rows, SelfupRow{word, subject, fmt.Sprintf(format, a...)})
}

// selfupPlace is a distribution path's place in a project.
func selfupPlace(core string) (string, error) {
	p, ok := base.MapToInstalled(core)
	if !ok {
		return "", fmt.Errorf("%s has no place in a project", base.ShownName(core))
	}
	return p, nil
}

// input records what the project holds at a distribution path's place.
func (d *selfupDesk) input(j *selfupJudged, core string) error {
	place, err := selfupPlace(core)
	if err != nil {
		return err
	}
	return d.inputAt(j, place, core)
}

func (d *selfupDesk) inputAt(j *selfupJudged, place, core string) error {
	id, present, err := d.refs.Proj.Hash(place)
	if err != nil {
		return err
	}
	if !present {
		id = selfupAbsent
	}
	j.inputs = append(j.inputs, selfupInput{place, id, core})
	return nil
}

// selfupNoCore stands in a record for an input the release has no file for.
const selfupNoCore = "-"

// selfupFixed are the inputs every verdict rests on, whatever the range changes.
var selfupFixed = []string{selfupHookFile, selfupMapFile, selfupGateFile}

// planned classifies the machinery files of the range and records them.
func (d *selfupDesk) planned(j *selfupJudged) error {
	r := d.refs
	machinery, err := d.ask.machinery(r.Dist, r.Base, r.Theirs)
	if err != nil {
		return fmt.Errorf("the machinery files could not be listed: %w", err)
	}
	if len(machinery) == 0 {
		return fmt.Errorf("the list of machinery files is empty, so no edit of the project's would be seen")
	}
	files := d.ask.buckets(d.w, r)
	if err := files.Err(); err != nil {
		return fmt.Errorf("the project's files could not be classified: %w", err)
	}
	changed, err := r.Dist.Changes(r.Base, r.Theirs, "core")
	if err != nil {
		return err
	}
	if len(files.Rows) == 0 && len(changed) > 0 {
		return fmt.Errorf("the classifier named no file while the range changes %d", len(changed))
	}
	if j.plan, err = selfupPlanMake(files.Rows, machinery); err != nil {
		return err
	}
	for _, f := range append(append([]ClassifyFile(nil), j.plan.Write...), j.plan.Carried...) {
		if err := d.input(j, f.Core); err != nil {
			return err
		}
	}
	if j.plan.Texts, err = d.taught(j.plan); err != nil {
		return fmt.Errorf("the examples in the project's texts could not be rendered: %w", err)
	}
	for _, t := range j.plan.Texts {
		if err := d.inputAt(j, t.Place, t.Core); err != nil {
			return err
		}
	}
	j.carry = "clean"
	for _, f := range j.plan.Carried {
		j.carry = "carried"
		j.say(selfupRowCarry, f.Core, "the project's copy at %s is not simply the older release's (bucket %s). The self-update does not write this file; the apply takes it up. The rest of the self-update goes on.", f.Project, f.Bucket)
	}
	return nil
}

// anchored holds the incoming map against the anchors the project has.
func (d *selfupDesk) anchored(j *selfupJudged) error {
	text, present, err := d.refs.Dist.Show(d.refs.Theirs, selfupGateFile)
	if err != nil {
		return err
	}
	if !present {
		return fmt.Errorf("the incoming release has no %s", selfupGateFile)
	}
	theirs, err := selfupAnchors(text)
	if err != nil {
		return fmt.Errorf("%s of the incoming release: %w", selfupGateFile, err)
	}
	place, err := selfupPlace(selfupGateFile)
	if err != nil {
		return err
	}
	if text, present, err = d.refs.Proj.Read(place); err != nil {
		return err
	} else if !present {
		return fmt.Errorf("the project has no %s", place)
	}
	ours, err := selfupAnchors(text)
	if err != nil {
		return fmt.Errorf("%s: %w", place, err)
	}
	if lacking := selfupAnchorsLacking(theirs, ours); len(lacking) > 0 {
		j.say(selfupRowDefer, selfupMapFile, "the incoming release has check(s) [%s] whose CHECK_LOADED anchor is in %s, which the self-update does not write. The map without its anchors fails the project's own checks, so the two must arrive together: leave the machinery to the apply, with --carried-machinery-slice.", strings.Join(lacking, " "), place)
	}
	return nil
}

// goTree asks whether the project's Go tree may be replaced by the incoming one.
func (d *selfupDesk) goTree(j *selfupJudged) error {
	v, err := d.ask.safe(d.w, d.refs.Dist, d.refs.Proj, d.stamp, d.refs.Theirs)
	if err != nil {
		return err
	}
	switch v.Outcome {
	case IncomingOK:
	case IncomingEdited, IncomingBuildFailed, IncomingRunFailed, IncomingAbsent:
		var shown []string
		for i, p := range v.Paths {
			if i == 10 {
				shown = append(shown, fmt.Sprintf("and %d more", len(v.Paths)-i))
				break
			}
			shown = append(shown, base.ShownName(p))
		}
		j.say(selfupRowDefer, strings.TrimSuffix(selfupGoDir, "/"), "%s: %s %s", v.Outcome, strings.Join(shown, ", "), v.Detail)
	default:
		return fmt.Errorf("the incoming Go tree: %s %s", v.Outcome, v.Detail)
	}
	return nil
}

// judge runs the arms, the costly one last. cheap stops before it once an arm has already refused.
func (d *selfupDesk) judge(cheap bool) selfupJudged {
	var j selfupJudged
	arms := []struct {
		subject string
		run     func(*selfupJudged) error
	}{
		{"-", func(j *selfupJudged) error {
			for _, core := range selfupFixed {
				if err := d.input(j, core); err != nil {
					return err
				}
			}
			// Its absence is what matters: an apply that starts between gate and push has touched the tree.
			return d.inputAt(j, KeyApplyingRel, selfupNoCore)
		}},
		{"machinery", d.planned},
		{selfupGateFile, d.anchored},
		{strings.TrimSuffix(selfupGoDir, "/"), d.goTree},
	}
	for i, a := range arms {
		if cheap && i == len(arms)-1 && (selfupSaid(j.rows, selfupRowDefer) || selfupSaid(j.rows, selfupRowUndecided)) {
			return j
		}
		if err := a.run(&j); err != nil {
			j.say(selfupRowUndecided, a.subject, "%v. What could not be read is not known to be clean: treat as DEFER, put it right, and run the gate again.", err)
		}
	}
	if !selfupSaid(j.rows, selfupRowDefer) && !selfupSaid(j.rows, selfupRowUndecided) {
		j.say(selfupRowOK, "-", "the project edited no file the self-update writes, the incoming programs build, and the incoming map finds its anchors. The push still runs the project's own pre-push file.")
	}
	return j
}

func selfupSaid(rows []SelfupRow, word string) bool {
	for _, r := range rows {
		if r.Word == word {
			return true
		}
	}
	return false
}

// selfupOpen resolves everything a self-update stands on. rows is nil when it could.
//
// first runs once the project is known to be one, before its stamp is read: a push that was killed may have left the
// stamp itself missing or cut off. Its rows end the opening.
func selfupOpen(w base.World, ask selfupAsk, r SelfupRange, first func(*selfupDesk) []SelfupRow) (d *selfupDesk, rows []SelfupRow) {
	d = &selfupDesk{w: w, ask: ask}
	// The push opens with this too, so the gate is named whole.
	words := []string{r.Base, r.Theirs, r.Consumer}
	if r.Dist != "" {
		words = append([]string{"--dist", r.Dist}, words...)
	}
	gate := NextStep(SelfupGateVerb, words...)
	stop := func(subject, format string, a ...any) {
		rows = append(rows, SelfupRow{selfupRowUndecided, subject, fmt.Sprintf(format, a...) + " Treat as DEFER, put it right, and run `" + gate + "`."})
	}
	var err error
	if d.refs.Proj, err = ProjOpen(w, r.Consumer); err != nil {
		stop(r.Consumer, "the project cannot be read: %v.", err)
		return d, rows
	}
	if _, err = d.refs.Proj.OwnGit(); err != nil {
		d.refs.Proj = Proj{} // the caller meant something else than this project: nothing is written into it either
		stop("GIT_DIR", "%v.", err)
		return d, rows
	}
	prefix := d.refs.Proj.Git(nil, "rev-parse", "--show-prefix")
	if prefix.Err != nil || prefix.Exit != 0 {
		stop(r.Consumer, "the project is not the work tree of a git repository.")
		return d, rows
	}
	if p := strings.TrimSuffix(string(prefix.Stdout), "\n"); p != "" {
		stop("pre-push", "UNSUPPORTED LAYOUT: the project is the directory %s of a larger repository, whose own pre-push file a push would run. AI/DLC is installed at a repository's top.", base.ShownName(p))
		return d, rows
	}
	if rows = first(d); rows != nil {
		return d, rows
	}
	dir := r.Dist
	if dir == "" {
		present := false
		if dir, present, err = ask.clone(w, d.refs.Proj.Root()); err != nil {
			stop("-", "the clone of the releases cannot be read: %v.", err)
			return d, rows
		} else if !present {
			stop("-", "the project has no clone of the releases yet: run %s first.", applyRun(PullResolveVerb))
			return d, rows
		}
	} else if dir, err = base.PhysicalPath(w.FS, w.Cwd, dir); err != nil { // a printed command names it, and runs from the project
		stop("-", "the repository of the releases cannot be read: %v.", err)
		return d, rows
	}
	d.refs.Dist = DistOpen(w, dir)
	// Both ends are looked at, so that both faults are said at once.
	if d.refs.Base, err = d.refs.Dist.Commit(r.Base); err != nil {
		stop(r.Base, "the base does not resolve in the clone: %v.", err)
	}
	if d.refs.Theirs, err = d.refs.Dist.Commit(r.Theirs); err != nil {
		stop(r.Theirs, "the incoming release does not resolve in the clone: %v.", err)
	}
	present := false
	if d.stamp, present, err = StampRead(d.refs.Proj); err != nil {
		stop(StampRel, "the project's stamp cannot be read: %v.", err)
	} else if !present {
		stop(StampRel, "the project has no stamp.")
	} else if at, err := d.stamp.Machinery(); err != nil {
		stop(StampRel, "%v.", err)
	} else if d.skill, err = d.refs.Dist.Commit(at); err != nil {
		stop(StampRel, "the commit the update tool is at does not resolve in the clone: %v.", err)
	}
	return d, rows
}

// SelfupGate judges the range, writes the gate record and adds it to the pull's artifacts. It changes nothing
// else. Whatever it could not read, a commit that does not resolve included, is SelfupUndecided with a row that
// says so, and a record where one can be written. The error is left for a caller's mistake, a field of r other
// than Dist that is empty, and there is no answer with it; the caller then answers exit 2.
func SelfupGate(w base.World, r SelfupRange) (SelfupAnswer, error) {
	return selfupGate(w, selfupReal, r)
}

func selfupGate(w base.World, ask selfupAsk, r SelfupRange) (SelfupAnswer, error) {
	if r.Base == "" || r.Theirs == "" || r.Consumer == "" {
		return SelfupAnswer{}, fmt.Errorf("the self-update gate needs a base, an incoming release and a project")
	}
	var cut []SelfupRow
	d, stopped := selfupOpen(w, ask, r, func(d *selfupDesk) []SelfupRow { cut = d.cutShort(); return cut })
	if cut != nil {
		// Not recorded: a newer record would stand in the way of the push that puts it right.
		return SelfupAnswer{Outcome: SelfupUndecided, Rows: cut}, nil
	}
	j := selfupJudged{rows: stopped}
	if stopped == nil {
		j = d.judge(false)
	}
	a := SelfupAnswer{}
	if selfupSaid(j.rows, selfupRowDefer) {
		stop, rows := d.advise(j.carry)
		a.SafeStop = stop
		j.rows = append(j.rows, rows...)
	}
	for _, f := range j.plan.Carried {
		a.Carried = append(a.Carried, f.Core)
	}
	if d.refs.Proj.Root() != "" {
		record, err := d.record(r, j)
		if err != nil {
			j.say(selfupRowUndecided, selfupReports, "the verdict could not be recorded: %v. A self-update nobody can trace to a verdict is not allowed.", err)
		}
		a.Record = record
	}
	a.Rows, a.Outcome = j.rows, selfupVerdict(j.rows)
	return a, nil
}

// record writes the gate record under a name nothing has yet, and lists it with the pull's artifacts.
func (d *selfupDesk) record(r SelfupRange, j selfupJudged) (string, error) {
	rec := selfupRecord{Base: r.Base, Theirs: r.Theirs, Consumer: d.refs.Proj.Root(), Rows: j.rows, Inputs: j.inputs,
		BaseSha: d.refs.Base, TheirsSha: d.refs.Theirs, SkillCommit: d.skill}
	if d.refs.Dist != nil {
		rec.Dist = d.refs.Dist.Dir()
	}
	for _, id := range []*string{&rec.BaseSha, &rec.TheirsSha} {
		if *id == "" {
			*id = selfupUnresolved
		}
	}
	if rec.SkillCommit == "" {
		rec.SkillCommit = selfupNoCommit
	}
	rec.Generated = d.w.Now().UTC().Format("2006-01-02T15:04:05Z")
	text, err := selfupRecordText(rec)
	if err != nil {
		return "", err
	}
	rel, err := d.report("self-update-gate-", text)
	if err != nil {
		return "", err
	}
	return rel, d.listed(rel)
}

// listed adds a report to the pull's artifacts. With no release resolved there is no list to add it to.
func (d *selfupDesk) listed(rel string) error {
	if d.refs.Theirs == "" {
		return nil
	}
	gitDir, err := d.refs.Proj.gitPath("--absolute-git-dir") // anew: see GitDir
	if err != nil {
		return err
	}
	return SelfupArtifactAdd(d.w, gitDir, d.refs.Theirs, rel)
}

// report writes text as head, the time and .md, waiting for a second whose name is free.
func (d *selfupDesk) report(head string, text []byte) (rel string, err error) {
	dir, err := d.refs.Proj.Path(selfupReports)
	if err != nil {
		return "", err
	}
	if err := d.w.FS.Mkdir(dir, 0o755); err != nil {
		return "", err
	}
	for try := 0; try < 6; try++ {
		rel = selfupReports + "/" + head + d.w.Now().UTC().Format(selfupStamp) + ".md"
		_, present, err := d.refs.Proj.Lstat(rel)
		if err != nil {
			return "", err
		}
		if !present {
			file, err := d.refs.Proj.Path(rel)
			if err != nil {
				return "", err
			}
			return rel, d.w.FS.WriteFile(file, text, 0o644)
		}
		d.w.Sleep(time.Second)
	}
	return "", fmt.Errorf("%s: no free name in six seconds", base.ShownName(rel))
}
