package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// convElicRead lists a directory's entries, hidden names left out, with the bytes of its plain .md files when data
// is asked for. A link that leads nowhere is left out, unless data is asked for and it is named like a shard. there
// is false when no directory stands at dir.
func (r *convRun) convElicRead(dir string, data bool) (files []convElicFile, there bool, err error) {
	st, err := r.w.FS.Stat(dir)
	if mergePathGone(err) || (err == nil && !st.IsDir) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	names, err := r.w.FS.ReadDir(dir)
	if err != nil {
		return nil, true, err
	}
	for _, n := range names {
		if strings.HasPrefix(n, ".") {
			continue
		}
		st, err := r.w.FS.Stat(dir + "/" + n)
		if mergePathGone(err) {
			if data && strings.HasSuffix(n, ".md") {
				files = append(files, convElicFile{Name: n})
			}
			continue
		}
		if err != nil {
			return nil, true, err
		}
		f := convElicFile{Name: n, File: st.IsRegular}
		if data && f.shard() {
			if f.Data, err = r.w.FS.ReadFile(dir + "/" + n); err != nil {
				return nil, true, err
			}
		}
		files = append(files, f)
	}
	return files, true, nil
}

// convElicPlan is the intensity a sprint is judged at.
type convElicPlan struct {
	Intensity string // "" when nothing records one for the sprint
	From      string // the file it was read from
	Current   bool   // the snapshot stands in this sprint
	Variant   string // the snapshot's pipeline variant
	Unread    string // with no intensity: a sprint status whose sprint is no plain number
	Odd       string // the first line of the snapshot that names one of the three outside printable ASCII
}

// convElicPlanRead reads the intensity of a sprint, dir being its physical directory: the snapshot's when the
// snapshot stands in that sprint and names one of the four, else the sprint status's.
func (r *convRun) convElicPlanRead(dir, sprint string) (p convElicPlan, err error) {
	snapshot := convDir(convDir(dir)) + "/" + record.SnapshotName
	snap, err := r.convFile(snapshot)
	if err != nil {
		return p, err
	}
	if snap.There {
		n, intensity, variant := convElicSnapshot(record.SnapshotParse(snap.Data).Lines)
		if p.Odd = convElicOdd(record.SnapshotParse(snap.Data).Lines, sprint); p.Odd != "" {
			p.From = snapshot
			return p, nil
		}
		p.Current, p.Variant = n == sprint, variant
		if p.Current && convElicKnown(intensity) {
			p.Intensity, p.From = intensity, snapshot
			return p, nil
		}
	}
	p.Intensity, p.From, p.Unread, err = r.convElicStatus(dir, sprint)
	return p, err
}

// convElicStatus is the intensity in the first sprint status of a sprint, dir being its physical directory: the
// one in dir, the one beside dir, the implementation one beside that one's directory. unread is the last of them
// whose sprint is no plain number, when none of them answers. A status that is there and cannot be read is an
// error.
func (r *convRun) convElicStatus(dir, sprint string) (value, from, unread string, err error) {
	building := strings.TrimPrefix(record.SprintViewPath("", record.SprintImplementation), "/"+record.OutputName)
	name := "/" + convBase(building)
	for _, p := range []string{dir + name, convDir(dir) + name, convDir(convDir(dir)) + building} {
		f, err := r.convFile(p)
		if err != nil {
			return "", "", "", err
		}
		value, state := convElicStatusOf(mergeAdvLines(f.Data), sprint)
		switch state {
		case convElicStatusMine:
			return value, p, "", nil
		case convElicStatusOdd:
			unread = p
		}
	}
	return "", "", unread, nil
}

// convElicProject is the root of the project a series belongs to, dir being its sprint's directory: this project, or
// the installed one above the series, whichever has the state directory the series stands in for its own. above
// finds that installed one.
func convElicProject(w base.World, dir string, above func() (string, error)) (string, error) {
	state := convDir(convDir(dir))
	owns := func(root string) (bool, error) {
		same, err := w.FS.SameFile(state, root+"/"+record.OutputName)
		if mergePathGone(err) {
			return false, nil
		}
		return same, err
	}
	if own, err := owns(w.Root); own || err != nil {
		return w.Root, err
	}
	root, err := above()
	if err != nil {
		return "", fmt.Errorf("the project above the series cannot be looked for: %w", err)
	}
	if own, err := owns(root); own || err != nil {
		return root, err
	}
	return "", fmt.Errorf("no project is known to hold %s, so its stories cannot be looked for", state)
}

// convArmL judges the stories elicitation of the sprint a stories series stands in, and the intensity the
// current sprint is at. The answer is non-nil only when the arm could not run.
func (r *convRun) convArmL() *base.Result {
	last := r.passes[len(r.passes)-1].File
	term := convBase(last)
	if !convElicSeries(term) {
		return nil
	}
	stop := func(format string, a ...any) *base.Result {
		res := convCouldNotRun(r.w, r.mode, "%s: arm L cannot judge the stories elicitation: %s", ConvergeVerb, fmt.Sprintf(format, a...))
		return &res
	}
	dirs, err := convDirBoth(r.w, last)
	if err != nil {
		return stop("%v", err)
	}
	dir := convEither(dirs, func(name string) bool { _, ok := convElicSprint(name); return ok })
	if dir == "" {
		return nil
	}
	sprint, _ := convElicSprint(convBase(dir))
	place, err := record.StoriesDeclared(r.w)
	if err != nil {
		return stop("the declared stories directory: %v", err)
	}
	stories := convElicStoriesAt(dir, place.Dir(sprint))
	if stories == "" {
		root, err := convElicProject(r.w, dir, func() (string, error) {
			at := r.convKProject()
			return at, r.k.unread
		})
		if err != nil {
			return stop("%v", err)
		}
		stories = root + "/" + place.Dir(sprint)
	}
	entries, _, err := r.convElicRead(stories, false)
	if err != nil {
		return stop("%v", err)
	}
	in := convElicIn{Sprint: sprint, Place: place.Tail(sprint)}
	for _, f := range entries {
		if s, ok := strings.CutSuffix(f.Name, ".md"); ok {
			in.Stories = append(in.Stories, s)
		}
	}
	k := len(in.Stories)
	if k == 0 {
		return nil
	}
	plan, err := r.convElicPlanRead(dir, sprint)
	if err != nil {
		return stop("%v", err)
	}
	if plan.Odd != "" {
		r.fail("L", plan.From, convElicOddFinding(sprint, plan.Odd))
		return nil
	}
	in.Intensity = plan.Intensity
	if plan.Current && plan.Intensity == convElicSingle {
		for _, text := range convElicRevision(sprint, k, stories, plan.Variant) {
			r.fail("L-INTENSITY", plan.From, text)
		}
	}
	if plan.Intensity == "" && plan.Unread != "" {
		r.unjudge("L", convWhyUnreadable, fmt.Sprintf("%s: the sprint of the sprint status %s is no plain number, and nothing else records a validation_intensity for sprint %s", term, plan.Unread, sprint))
		return nil
	}
	if plan.Intensity == "" {
		r.unjudge("L", convWhyNoRecord, fmt.Sprintf("%s: neither the snapshot nor a sprint status records a validation_intensity for sprint %s", term, sprint))
		return nil
	}

	shards := dir + "/shards/stories-elicitation"
	if in.Dir, in.HasDir, err = r.convElicRead(shards, true); err != nil {
		return stop("%v", err)
	}
	if in.Delta, in.HasDelta, err = r.convElicRead(shards+"-delta-k"+convItoa(k), true); err != nil {
		return stop("%v", err)
	}
	beside, _, err := r.convElicRead(dir, false)
	if err != nil {
		return stop("%v", err)
	}
	var dates []string
	for _, f := range beside {
		if !f.shard() || !strings.HasPrefix(f.Name, "stories-elicitation") || strings.Contains(f.Name[len("stories-elicitation"):], "-repair") {
			continue
		}
		data, err := r.w.FS.ReadFile(dir + "/" + f.Name)
		if err != nil {
			return stop("%v", err)
		}
		in.Record = true
		dates = append(dates, ConvBlockField(data, "invoked_at"))
	}
	for _, f := range in.Dir {
		if f.shard() {
			dates = append(dates, ConvBlockField(f.Data, "invoked_at"))
		}
	}
	if in.Intensity == convElicFull && k >= 2 && in.HasDir {
		units, refusal, err := mergeAdvSubjFilesMap(r.w, stories)
		if err != nil {
			return stop("%v", err)
		}
		if refusal != "" || len(units) != k {
			r.unjudge("L", convWhyRefused, fmt.Sprintf("%s: the ordinals of sprint %s's %d stories cannot be derived: %s", term, sprint, k, convOr(refusal, "the map holds "+convItoa(len(units)))))
			return nil
		}
		for i, u := range units {
			in.Stories[i] = strings.TrimSuffix(u.Name, ".md")
		}
	}

	out := convElicJudge(in)
	switch out.Verdict {
	case convElicPass, convElicNotOwed:
		r.say("OK (L): %s: s%s %s: %s (%d stories, intensity %s from %s)", term, sprint, out.Verdict, out.Why, k, plan.Intensity, plan.From)
		return nil
	case convElicUnknown:
		r.unjudge("L", convWhyUnreadable, fmt.Sprintf("%s: s%s: %s (%s)", term, sprint, out.Why, plan.From))
		return nil
	case convElicMoved:
		r.unjudge("L", convWhySubjectMoved, fmt.Sprintf("%s: s%s: %s", term, sprint, out.Why))
		return nil
	}
	from := "the elicitation's earliest invoked_at"
	if len(dates) == 0 {
		dates, from = []string{r.passes[0].At}, "the series' first pass "+convBase(r.passes[0].File)
	}
	if r.elic.stamp == nil {
		return stop("no reader of the install history")
	}
	at := convElicEarliest(dates)
	stamp, state := r.elic.stamp(convElicRelease)
	word, why, ok := convElicEra(at, from, stamp, state)
	switch {
	case !ok:
		return stop("the install history reads %q %q", state, stamp)
	case word != "":
		r.unjudge("L", word, fmt.Sprintf("%s: s%s: %s; %s, so the shape is not held to it", term, sprint, out.Why, why))
	default:
		r.fail("L", shards, convElicFinding(in, out, at, from, stamp))
	}
	return nil
}
