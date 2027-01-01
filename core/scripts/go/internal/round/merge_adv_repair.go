package round

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: MergeRepairIntroducedVerb, Usage: "<pass-file>", Run: MergeRepairIntroduced})
}

// mergeAdvRepairAsk is one pass to derive the repair-introduced class of.
type mergeAdvRepairAsk struct {
	Body      []byte // the merged pass, or the body being merged
	Name      string // the pass file's own name
	Pairs     []mergeAdvDerivePair
	SprintDir string // physical
	Artifact  string
	Pass      int64
	Measure   string // mergeAdvRepairWords or mergeAdvRepairLines
	// Snapshot gives the bytes this pass notarized under a sha. The pass before's come from the sprint
	// directory's snapshots alone.
	Snapshot mergeAdvRepairGet
}

// mergeAdvRepairDerive derives the repair-introduced class of a pass from its own bytes, the pass before it
// and the bytes both reviewed. A record that is absent makes the answer pending, never empty. The error is a
// sprint directory that cannot be listed, or a record that is there and cannot be read.
func mergeAdvRepairDerive(w base.World, a mergeAdvRepairAsk) (mergeAdvRepairOut, error) {
	in := mergeAdvRepairIn{Pass: MergeAdvFindings(a.Body, "stories", ""), Name: a.Name, Measure: a.Measure}
	pred, err := mergeAdvDerivePred(w, a.SprintDir, a.Artifact, a.Pass)
	if err != nil {
		return mergeAdvRepairOut{}, err
	}
	if pred == "" {
		in.First = true
		return mergeAdvRepairDecide(in), nil
	}
	predName := pred[strings.LastIndex(pred, "/")+1:]
	lack := func(format string, v ...any) { in.Missing = append(in.Missing, fmt.Sprintf(format, v...)) }
	data, err := w.FS.ReadFile(pred)
	if err != nil && !mergePathGone(err) {
		return mergeAdvRepairOut{}, fmt.Errorf("%s cannot be read: %w", pred, err)
	}
	if err != nil {
		lack("%s did not parse;", predName)
	}
	prev := MergeAdvFindings(data, "stories", "")
	sha, _ := prev.Field("artifact_sha")
	before := mergeAdvRepairPairs(sha)
	if len(a.Pairs) == 0 {
		lack("%s names no artifact_sha;", a.Name)
	}
	if len(before) == 0 {
		lack("%s names no artifact_sha;", predName)
	}
	recordsRead := len(in.Missing) == 0
	texts := func(name string, pairs []mergeAdvDerivePair, get mergeAdvRepairGet) (out []mergeAdvRepairText, err error) {
		for _, p := range pairs {
			b, ok, err := get(p.Sha)
			if err != nil {
				return nil, err
			}
			if !ok {
				lack("%s %s snapshot %s absent;", name, p.Stem, p.Sha)
				continue
			}
			out = append(out, mergeAdvRepairText{p.Stem, mergeAdvLines(b)})
		}
		return out, nil
	}
	if in.Now, err = texts(a.Name, a.Pairs, a.Snapshot); err != nil {
		return mergeAdvRepairOut{}, err
	}
	if in.Before, err = texts(predName, before, mergeAdvRepairStored(w, a.SprintDir)); err != nil {
		return mergeAdvRepairOut{}, err
	}
	if len(before) == 1 && before[0].Stem == "-" && len(in.Missing) == 0 && !slices.ContainsFunc(a.Pairs, func(p mergeAdvDerivePair) bool { return p.Stem == "-" }) {
		in.Bare.Artifact, _ = prev.Field("artifact")
		if in.Bare.Named, err = mergeAdvRepairNamed(w, a, before[0].Sha); err != nil {
			return mergeAdvRepairOut{}, err
		}
	}
	out := mergeAdvRepairDecide(in)
	out.SnapsOnly = out.State == mergeAdvRepairPending && recordsRead
	return out, nil
}

// mergeAdvRepairNamed is the stems that the other passes of a series, the later ones too, pair with a sha. The pass asked
// about is left out: it is not on disk yet when it is merged, and is when it is derived again. A pass that is gone by now
// names nothing; one that cannot be read is an error.
func mergeAdvRepairNamed(w base.World, a mergeAdvRepairAsk, sha string) (stems []string, err error) {
	series, err := mergeAdvDeriveSeriesOf(w, a.SprintDir, a.Artifact)
	if err != nil {
		return nil, err
	}
	for _, p := range series {
		if p.K == a.Pass {
			continue
		}
		data, err := w.FS.ReadFile(a.SprintDir + "/" + p.Name)
		if mergePathGone(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", p.Name, err)
		}
		list, _ := MergeAdvFindings(data, "stories", "").Field("artifact_sha")
		for _, pair := range mergeAdvRepairPairs(list) {
			if pair.Sha == sha && pair.Stem != "-" {
				stems = append(stems, pair.Stem)
			}
		}
	}
	return stems, nil
}

// mergeAdvRepairGet gives the bytes kept under a sha; ok is false when there are none.
type mergeAdvRepairGet func(sha string) (data []byte, ok bool, err error)

// mergeAdvRepairStored reads the snapshots of a sprint directory.
func mergeAdvRepairStored(w base.World, sprintDir string) mergeAdvRepairGet {
	return func(sha string) ([]byte, bool, error) { return record.MergeSnapshotRead(w, sprintDir, sha) }
}

// MergeRepairIntroduced is the verb that derives a stored pass's repair-introduced class again, from its own
// bytes and the snapshots on disk, and writes nothing. It prints the status row, then one row per stem, per
// stem over the ceiling and per CRITICAL and MAJOR. Values: `state` is first, derived or pending; `why` goes
// with pending; `r`, `u` and `keys` are the introduced count, the unjoined count and the introduced keys.
func MergeRepairIntroduced(w base.World, args []string) base.Result {
	if len(args) != 1 {
		return base.Usage(w, MergeRepairIntroducedVerb)
	}
	p, refused, err := mergeAdvDeriveLoad(w, args[0])
	if refused != "" {
		mergeSay(w.Stdout, "%s", refused)
		return base.Result{Exit: 1}
	}
	if err != nil {
		return mergeNo(w, "%s could not be read: %v", args[0], err)
	}
	// The keys open with the name, and every row is one line whose columns a tab parts.
	if shown := base.ShownName(p.Name); shown != p.Name {
		mergeSay(w.Stdout, "REFUSED: the pass file's name %s holds a control character, U+2028 or U+2029, or is not UTF-8, so its findings' keys cannot be printed one to a line; rename the file", shown)
		return base.Result{Exit: 1}
	}
	sha, _ := MergeAdvFindings(p.Data, "stories", "").Field("artifact_sha")
	out, err := mergeAdvRepairDerive(w, mergeAdvRepairAsk{
		Body: p.Data, Name: p.Name, Pairs: mergeAdvRepairPairs(sha),
		SprintDir: p.Dir, Artifact: p.Artifact, Pass: p.Pass,
		Measure: mergeAdvRepairMeasure(p.Data), Snapshot: mergeAdvRepairStored(w, p.Dir),
	})
	if err != nil {
		return mergeNo(w, "the passes %s is judged by could not be read: %v", args[0], err)
	}
	keys := strings.Join(out.Keys, " ")
	res := base.Result{Values: map[string]string{
		"state": out.State, "r": strconv.Itoa(out.Introduced), "u": strconv.Itoa(out.Unjoined), "keys": keys,
	}}
	if out.State == mergeAdvRepairPending {
		res.Values["why"] = out.Why
		fmt.Fprintf(w.Stdout, "PENDING\t%s\n", base.ShownName(out.Why))
	} else {
		fmt.Fprintf(w.Stdout, "REPAIR-INTRODUCED\t%d\t%d\t%s\n", out.Introduced, out.Unjoined, keys)
	}
	for _, r := range out.Rows {
		fmt.Fprintln(w.Stdout, r)
	}
	return res
}
