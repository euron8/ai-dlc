package round

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// MergeAdvDerived is the set a stored pass owed, recomputed from its own record and the pass before it.
type MergeAdvDerived struct {
	From     string   // the path of the pass before it; "" for a first pass, which owes no derived set
	Full     string   // why the full map was owed; "" when the set was narrowed
	Ordinals []string // the owed ordinals, bare, in map order: every one of the map when Full is set
	Refused  string   // the `REFUSED: ` line of a file that is no merged pass (Exit 1), or what could not be read (Exit 2)
	Open     int      // the line of the fence that keeps the file's own map from being read (Exit 1), else 0
}

// mergeAdvDeriveNone is Values["from"] of a pass that has no pass before it.
const mergeAdvDeriveNone = "none"

// mergeAdvDeriveOpenPass is the file a pass path names: its physical directory, its name as given, and its
// bytes. refused is set for a path that is no pass file.
type mergeAdvDeriveOpenPass struct {
	Dir, Name, Artifact string
	Named               string // the directory as the caller names it
	Pass                int64
	Data                []byte
}

// mergeAdvDeriveLoad opens a pass file. refused: the path names no file, or no pass. err: it could not be read.
func mergeAdvDeriveLoad(w base.World, passFile string) (p mergeAdvDeriveOpenPass, refused string, err error) {
	notFile := "REFUSED: " + passFile + " is not a pass file"
	i := strings.LastIndex(passFile, "/")
	dir := "."
	if i >= 0 {
		dir = passFile[:i+1]
	}
	p.Name = passFile[i+1:]
	if p.Name == "" {
		return p, notFile, nil
	}
	p.Named = dir
	if p.Dir, err = mergePhysical(w, dir); mergePathGone(err) {
		return p, notFile, nil
	}
	if err != nil {
		return p, "", err
	}
	path := p.Dir + "/" + p.Name
	is, err := mergeAdvPlaceIsFile(w, path)
	if err != nil {
		return p, "", err
	}
	if !is {
		return p, notFile, nil
	}
	ok := false
	if p.Artifact, p.Pass, ok = mergeAdvDeriveNameParts(p.Name); !ok {
		return p, "REFUSED: " + p.Name + " is not <artifact>-adversarial-p<M>.md", nil
	}
	p.Data, err = w.FS.ReadFile(path)
	return p, "", err
}

// mergeAdvDeriveSeriesOf lists the pass files of an artifact in a sprint directory.
func mergeAdvDeriveSeriesOf(w base.World, sprintDir, artifact string) ([]mergeAdvDerivePass, error) {
	names, err := w.FS.ReadDir(sprintDir)
	if err != nil {
		return nil, err
	}
	var files []mergeAdvDerivePass
	for _, p := range mergeAdvDeriveSeries(names, artifact) {
		is, err := mergeAdvPlaceIsFile(w, sprintDir+"/"+p.Name)
		if err != nil {
			return nil, err
		}
		if is {
			files = append(files, p)
		}
	}
	return files, nil
}

// mergeAdvDerivePred is the path of the pass before pass m of a series; "" when m is the first.
func mergeAdvDerivePred(w base.World, sprintDir, artifact string, m int64) (string, error) {
	series, err := mergeAdvDeriveSeriesOf(w, sprintDir, artifact)
	if err != nil {
		return "", err
	}
	name := mergeAdvDerivePredecessor(series, m)
	if name == "" {
		return "", nil
	}
	return sprintDir + "/" + name, nil
}

// mergeAdvDeriveEra asks one era of a series, by its first pass. A series with no pass on disk opens now and
// has nothing to be bound by: legacy. named is the sprint directory as the caller names it: the era is found
// for the series under that name, and a name with a step to a parent directory is errMergeAdvDeriveParent.
// repo hands on what git said of the rulebook's repository.
func mergeAdvDeriveEra(w base.World, sprintDir, named, artifact, token string, repo *convEraRepo) (ConvEraState, error) {
	series, err := mergeAdvDeriveSeriesOf(w, sprintDir, artifact)
	if err != nil {
		return "", err
	}
	first := mergeAdvDeriveFirst(series)
	if first == "" {
		return ConvEraLegacy, nil
	}
	if mergeAdvDeriveParentStep(named) {
		return "", errMergeAdvDeriveParent
	}
	data, err := w.FS.ReadFile(sprintDir + "/" + first)
	if err != nil {
		return "", err
	}
	era, err := convEraResolveIn(w, token, strings.TrimRight(named, "/")+"/"+first, mergeAdvDeriveInvokedAt(data), repo)
	if err != nil {
		return "", fmt.Errorf("the era of the series could not be read: %v", err)
	}
	return era.State, nil
}

// mergeAdvDeriveBound says whether the derived set binds a series at all: the era of the cap, asked of its
// first pass. A series with no pass on disk is not bound.
func mergeAdvDeriveBound(w base.World, sprintDir, named, artifact string, repo *convEraRepo) (bool, error) {
	state, err := mergeAdvDeriveEra(w, sprintDir, named, artifact, ConvEraToken, repo)
	return state == ConvEraBound, err
}

// mergeAdvDeriveSet derives the set a pass owes. Every reading it cannot make widens the set to the full map
// or is an error; none narrows it.
func mergeAdvDeriveSet(w base.World, in mergeAdvDeriveIn, repo *convEraRepo) (mergeAdvDeriveOut, error) {
	pred, err := mergeAdvDerivePred(w, in.SprintDir, in.Artifact, in.Pass)
	if err != nil || pred == "" {
		return mergeAdvDeriveOut{}, err
	}
	out := mergeAdvDeriveOut{Pred: pred}
	name := pred[strings.LastIndex(pred, "/")+1:]
	data, err := w.FS.ReadFile(pred)
	if err != nil {
		return out, err
	}
	if in.Mode != mergeAdvDeriveFiles {
		state, err := mergeAdvDeriveEra(w, in.SprintDir, in.Named, in.Artifact, ConvNarrowEraToken, repo)
		if err != nil {
			return out, err
		}
		if out.Full = mergeAdvDeriveNarrowWhy(in.Mode, state); out.Full != "" {
			return out, nil
		}
		provisional, ok := mergeAdvDerivePredProvisional(data)
		if !ok {
			return out, errMergeAdvDeriveCounts
		}
		if provisional {
			out.Full = name + " is inside the exit ceiling only through repair-introduced MAJORs, so the pass after it is the confirming pass and reviews the full map"
			return out, nil
		}
	}
	out.Ordinals, out.Full, err = mergeAdvDeriveJoin(in, name, data)
	return out, err
}

// MergeAdvDerivedSet recomputes the set a stored pass owed from that pass's own map and lists. Values: `from`
// is the pass before it, or `none`; `full` is why the full map was owed, "" for a narrowed set; `ordinals`
// are the owed ones, one a line. Exit 1 for a file that is no merged pass, 2 when a file could not be read;
// both with Refused set. It prints nothing.
func MergeAdvDerivedSet(w base.World, passFile string) (MergeAdvDerived, base.Result) {
	refuse := func(exit int, why string) (MergeAdvDerived, base.Result) {
		return MergeAdvDerived{Refused: why}, base.Result{Exit: exit, Values: map[string]string{"why": why}}
	}
	p, refused, err := mergeAdvDeriveLoad(w, passFile)
	if refused != "" {
		return refuse(1, refused)
	}
	if err != nil {
		return refuse(2, fmt.Sprintf("%s could not be read: %v", passFile, err))
	}
	rows, open := mergeAdvDeriveMap(p.Data)
	if open > 0 {
		d, res := refuse(1, fmt.Sprintf("REFUSED: the shard ordinal map of %s cannot be read: the fence that its line %d opens is not closed, or another fence line stands in it", p.Name, open))
		d.Open = open
		return d, res
	}
	if len(rows) == 0 {
		return refuse(1, "REFUSED: "+p.Name+" embeds no shard ordinal map; it is not a merged pass")
	}
	own := MergeAdvFindings(p.Data, "stories", "")
	field := func(k string) string { v, _ := own.Field(k); return v }
	in := mergeAdvDeriveIn{
		Mode:      mergeAdvDeriveOwnMode(p.Artifact, field("artifact_sha")),
		SprintDir: p.Dir, Named: p.Named, Artifact: p.Artifact, Pass: p.Pass, Map: rows, Label: p.Name,
	}
	if in.Mode == mergeAdvDeriveFiles {
		in.Stories = mergeAdvDeriveOwnStories(rows, field("artifact_sha"))
	} else {
		in.PartSha, in.PartRun = field("part_sha"), field("part_run")
	}
	got, err := mergeAdvDeriveSet(w, in, new(convEraRepo))
	if errors.Is(err, errMergeAdvDeriveParent) {
		return refuse(1, fmt.Sprintf("%s: %v", passFile, err))
	}
	if err != nil {
		return refuse(2, fmt.Sprintf("the set %s owed could not be derived: %v", p.Name, err))
	}
	if got.Pred == "" {
		return MergeAdvDerived{}, base.Result{Values: map[string]string{"from": mergeAdvDeriveNone, "full": "", "ordinals": ""}}
	}
	if in.Mode == mergeAdvDeriveFiles && got.Full == "" && mergeAdvDeriveDispatchedAll(field("shard_tool_use_ids"), rows) {
		got.Full = mergeAdvDeriveFilesFull
	}
	if got.Full != "" {
		got.Ordinals = mergeAdvDeriveAllOrdinals(rows)
	}
	return MergeAdvDerived{From: got.Pred, Full: got.Full, Ordinals: got.Ordinals}, base.Result{Values: map[string]string{
		"from": got.Pred, "full": got.Full, "ordinals": strings.Join(got.Ordinals, "\n"),
	}}
}
