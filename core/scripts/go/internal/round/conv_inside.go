package round

import (
	"bytes"
	"strings"
)

// convInside is the one question asked before a record is judged by the file: is everything that the judgement compares known? It is when the
// resolved pass is the last one or the last one has not met its exit, both after fields are filled in, and each value has whole sha256s alone
// and names one file for each, which is there and could be looked for (convKnownOf). The values are the record's after value, what the resolved
// pass reviewed, what the pass that declares the record reviewed, and for a revert every earlier pass that holds a sha of the after value.
func (r *convRun) convInside(rec string, f convRecordFacts, idx int) (in convInsideOf, ok bool) {
	pass, last := r.passes[idx], r.convLast()
	if idx != last && r.passes[last].Verdict == convVerdictMet || !convCounted(f) {
		return in, false
	}
	if in.After, ok = r.convKnownOf(pass, f.Artifact, f.RawAfter); !ok {
		return in, false
	}
	if in.Was, ok = r.convKnownBy(pass); !ok {
		return in, false
	}
	if idx != last {
		if next := r.passes[idx+1]; next.Resolves != "" && convBase(next.Resolves) == convBase(rec) {
			if in.Next, ok = r.convKnownBy(next); !ok {
				return in, false
			}
		}
	}
	if f.Kind != "REVERT_REPAIR" {
		return in, true
	}
	in.Earlier = map[int]convKnown{}
	for i, p := range r.passes[:idx] {
		if !convSharesSha(f.RawAfter, ConvBlockField(p.Data, "artifact_sha")) {
			continue
		}
		if in.Earlier[i], ok = r.convKnownBy(p); !ok {
			return in, false
		}
	}
	return in, true
}

// convKnownBy is what a pass reviewed, by its own `artifact:`.
func (r *convRun) convKnownBy(p convPass) (convKnown, bool) {
	return r.convKnownOf(p, convFirstWord(ConvBlockField(p.Data, "artifact")), ConvBlockField(p.Data, "artifact_sha"))
}

// convKnownOf is a value written beside an `artifact:`, in the sprint of a pass. ok is false where a word holds no whole sha256, or where the
// file of one is not known.
func (r *convRun) convKnownOf(p convPass, artifact, value string) (v convKnown, ok bool) {
	words := convWhole(value)
	if len(words) == 0 {
		return nil, false
	}
	v = convKnown{}
	for _, w := range words {
		at, ok := r.convFileOf(p, artifact, w.Stem)
		if !ok {
			return nil, false
		}
		if v[at] == nil {
			v[at] = map[string]bool{}
		}
		v[at][w.Sha] = true
	}
	return v, true
}

// convFileOf is the one file that a word names: a bare sha the artifact, a stem a story of the sprint or a file of the artifact's directory or
// of the subject's manifest. ok is false for none, for two, and where that could not be looked for. It is looked for once in a run.
func (r *convRun) convFileOf(p convPass, artifact, stem string) (at string, ok bool) {
	key := convFileKey{convDir(p.File), artifact, stem}
	at, known := r.core.placed[key]
	if !known {
		at = r.convFileLook(p, artifact, stem)
		if r.core.placed == nil {
			r.core.placed = map[convFileKey]string{}
		}
		r.core.placed[key] = at
	}
	return at, at != ""
}

// convFileKey is all that the file of a word depends on: the directory of the pass, the artifact and the stem.
type convFileKey struct{ Dir, Artifact, Stem string }

func (r *convRun) convFileLook(p convPass, artifact, stem string) (at string) {
	if stem == "-" && artifact == "" {
		return ""
	}
	places := []string{}
	if stem == "-" || convBase(artifact) == convJ2Manifest {
		place, err := r.convCutPlaceBy(p, artifact, stem)
		if err != nil {
			return ""
		}
		places = append(places, place)
	} else {
		stem = strings.TrimSuffix(stem, ".md")
		beside := ""
		if artifact != "" {
			var err error
			if beside, err = r.convCutPlaceBy(p, artifact, stem); err != nil {
				return ""
			}
		}
		stories, _, err := r.convStoriesOf(p.File)
		if err != nil {
			return ""
		}
		story := stories + "/" + stem + ".md"
		is, err := mergeAdvPlaceIsFile(r.w, story)
		if err != nil {
			return ""
		}
		if !is {
			story = ""
		}
		places = append(places, beside, story)
	}
	for _, place := range places {
		if place == "" {
			continue
		}
		real := r.convMadeReal(place)
		if real == "" || at != "" && at != real {
			return ""
		}
		at = real
	}
	return at
}

// convRecordByFile judges a record: by the file where everything is known, and by the text (convRecordAsk) where it is not. By the file a record
// that the text takes is refused when it shows no change, when the pass that declares it read another file, and when it is a cut that leaves
// out a file which still holds the quoted span; a revert refused only for the form of its after value is taken.
func (r *convRun) convRecordByFile(rec string, idx int) (convRecordAnswer, error) {
	a, err := r.convRecordAsk(rec, idx)
	file := r.core.files[rec]
	if err != nil || !file.There {
		return a, err
	}
	f := convRecordFactsOf(file.Data)
	if f.Resolves == "" || convResolvesName(f.Resolves) != convBase(r.passes[idx].File) || !convKindKnown(f.Kind) {
		return a, nil
	}
	in, ok := r.convInside(rec, f, idx)
	if !ok {
		return a, nil
	}
	if f.Kind != "REVERT_REPAIR" && !a.OK {
		return a, nil
	}
	if f.Kind == "REVERT_REPAIR" {
		// For an earlier pass the next one shows that the restore was made, be the record declared or not: it is known, and reviewed the files that
		// the record names as it says they are. A file that the revert leaves where it was is held against the disk for the last pass alone (convMade).
		shown, as := idx == r.convLast(), ""
		if !shown && !in.leaves() {
			next, _ := r.convKnownBy(r.passes[idx+1]) // one that is not known has no file, so it is not the same
			shown = convSame(next, in.After)
		}
		if shown {
			as = r.convAfterForm(f, in)
		}
		if as == "" && !a.OK {
			return a, nil
		}
		if as != "" {
			if a, ok = r.convAskAs(rec, file, as, idx, a); !ok {
				return a, nil
			}
		}
	}
	next, dir := "", ""
	if idx < r.convLast() {
		next, dir = convBase(r.passes[idx+1].File), convDir(r.passes[idx+1].File)
	}
	why := convInsideRefused(f, in, convBase(r.passes[idx].File), next, dir, convBase(r.passes[r.convLast()].File), idx == r.convLast())
	if why == "" && convSpanOwed(f) {
		why = r.convLeftOut(file.Data, f, in, idx)
	}
	// For an earlier pass a file may have been changed and brought back since, so what is on disk tells of the last one alone.
	if left := in.untouched(f.Kind); why == "" && len(left) > 0 && idx == r.convLast() && f.Kind != "REVERT_REPAIR" && r.convAsReviewed(in, left) {
		why = convUntouched(f, left, convBase(r.passes[idx].File))
	}
	if why != "" {
		a.OK, a.Odd, a.Why = false, true, rec+": "+why
	}
	return a, nil
}

// convAskAs asks the text about a revert with its after value in the form that the text knows; was is its answer about the record as it is
// written. Only a record that stands so and whose restore was made (convMade) is taken, and keeps that form for every
// later question. In any other case the answer is the text's own, about the record as it is written, and nothing that the
// attempt noted or printed is left. ok says that the record stands.
func (r *convRun) convAskAs(rec string, file convRecordFile, as string, idx int, was convRecordAnswer) (a convRecordAnswer, ok bool) {
	core, two, out, said := r.core, r.two, r.w.Stdout, r.w.Stderr
	var told, warned bytes.Buffer
	r.w.Stdout, r.w.Stderr = &told, &warned
	r.core.files[rec] = convRecordFile{There: true, Data: convAfterAs(file.Data, as)}
	a, err := r.convRecordAsk(rec, idx)
	stands := err == nil && a.OK
	if stands {
		why, _ := r.convMade(convRelease{Rec: rec, At: idx, A: a})
		stands = why == ""
	}
	r.w.Stdout, r.w.Stderr = out, said
	if !stands {
		// The copy holds every field but what is in a map. Of convCore's maps the attempt reaches files, cites, placed and real, and never
		// records or noted: cites and placed are keyed by all that the question is asked with, real holds where a path leads, and files what is on
		// disk but for rec, which is put back.
		// two is a guard: no series is known in which the attempt is the first to set it, for the verb checks the same path before.
		r.core, r.two = core, two
		r.core.files[rec] = file
		return was, was.OK
	}
	if !was.OK { // else what it has to say of the record was said
		_, _ = out.Write(told.Bytes())
		_, _ = said.Write(warned.Bytes())
	}
	return a, true
}

// convAfterForm is the after value of a revert as the pass it goes back to writes it. "" when there is no such pass, and when the text finds
// it as it is.
func (r *convRun) convAfterForm(f convRecordFacts, in convInsideOf) string {
	back := in.back()
	if back < 0 {
		return ""
	}
	for i, p := range in.Earlier {
		if r.passes[i].Sha == f.ShaAfter && convSame(p, in.After) {
			return ""
		}
	}
	return ConvBlockField(r.passes[back].Data, "artifact_sha")
}

// convLeftOut says why a cut shown by a quoted span is none: a file that the resolved pass reviewed, and that the after value does not name, is
// still there with the span in it. "" when there is no such file, and when one of them cannot be read.
func (r *convRun) convLeftOut(data []byte, f convRecordFacts, in convInsideOf, idx int) string {
	pass := r.passes[idx]
	var before, after []string
	for _, side := range []struct {
		value string
		texts *[]string
	}{{ConvBlockField(pass.Data, "artifact_sha"), &before}, {f.RawAfter, &after}} {
		for _, p := range convWhole(side.value) {
			text, ok, err := r.convCutBytes(pass, p.Stem, p.Sha)
			if err != nil {
				return ""
			}
			if ok {
				*side.texts = append(*side.texts, convCollapse(string(text)))
			}
		}
	}
	spans, left := convCutSpans(convDeltaText(data)), after
	for at := range in.Was {
		if in.After[at] != nil {
			continue
		}
		still, err := r.convFile(at)
		if err != nil {
			return ""
		}
		left = append(left, convCollapse(string(still.Data)))
	}
	if convSpanGone(spans, before, left) {
		return ""
	}
	why := convCutRefused(f, "a file that "+convBase(pass.File)+" reviewed and that artifact_sha_after leaves out is still there with the quoted span in it")
	if idx == r.convLast() {
		why += " Then name in artifact_sha_after every reviewed file that is still there, with the sha it has now."
	}
	return why
}

// convAsReviewed says whether each of some files still holds the bytes the resolved pass reviewed.
func (r *convRun) convAsReviewed(in convInsideOf, files []string) bool {
	for _, at := range files {
		if file, err := r.convFile(at); err != nil || !in.Was[at][convSha(file.Data)] {
			return false
		}
	}
	return true
}

// convPastAlike is convPastSame by the file, where both values are known.
func (r *convRun) convPastAlike(idx int) bool {
	if r.convPastSame(idx) {
		return true
	}
	if !convSharesSha(ConvBlockField(r.passes[idx].Data, "artifact_sha"), ConvBlockField(r.passes[idx+1].Data, "artifact_sha")) {
		return false
	}
	a, known := r.convKnownBy(r.passes[idx])
	if !known {
		return false
	}
	b, known := r.convKnownBy(r.passes[idx+1])
	return known && convSame(a, b)
}

// convOtherKnown is convOtherBytes by the file, where there is one reading of the artifact and every value is known.
func (r *convRun) convOtherKnown(readings []string) bool {
	other, last := convOtherBytes(r.passes, readings), r.passes[r.convLast()]
	for _, one := range readings {
		if one != readings[0] {
			return other
		}
	}
	formed := false
	for _, p := range r.passes[:r.convLast()] {
		formed = formed || p.Sha != readings[0] && convSharesSha(readings[0], ConvBlockField(p.Data, "artifact_sha"))
	}
	if !formed {
		return other // no pass writes the reading in another form, so the text tells them apart
	}
	now, known := r.convKnownOf(last, convFirstWord(ConvBlockField(last.Data, "artifact")), readings[0])
	if !known {
		return other
	}
	found := false
	for _, p := range r.passes[:r.convLast()] {
		if p.Sha == "" {
			continue
		}
		was, known := r.convKnownBy(p)
		if !known {
			return other
		}
		found = found || !convSame(was, now)
	}
	return found
}

// convSpelledAs is the passes with the sha of each that is known to have reviewed the bytes a revert starts from written as the revert writes
// it: they are those of the resolved pass or, where it names no sha, those of the record's artifact_sha_before.
func (r *convRun) convSpelledAs(idx int, f convRecordFacts) []convPass {
	pass := r.passes[idx]
	start, known := r.convKnownBy(pass)
	if pass.Sha == "" {
		start, known = r.convKnownOf(pass, f.Artifact, f.RawBefore)
	}
	out := append([]convPass(nil), r.passes...)
	if !known {
		return out
	}
	for i, p := range out[:idx] {
		if was, known := r.convKnownBy(p); known && convSame(was, start) {
			out[i].Sha = f.ShaBefore
		}
	}
	return out
}
