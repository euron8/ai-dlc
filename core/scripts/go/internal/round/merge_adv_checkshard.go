package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
	"ai-dlc/internal/shard"
)

// MergeAdvCheckShard checks one adversary shard by the merge's own per-shard rules, and against the sealed
// shards beside it, while its adversary can still mend it. data is the bytes to judge, in place of the
// file's own; path is the shard's real path, which places it and is the name every message carries.
// findings is the count its marker will declare, used when the bytes end in no marker yet.
//
// Exit 0 with `SHARD-OK`; 1 with one `REFUSED: <reason>` line a refusal, all of them in Values["refused"], a
// line each; 0 with Status SKIP, Reason "empty" and the reason in Values["skip"] when the directory holds no
// adversary shard or nothing says what was reviewed; 2 when the question cannot be asked: no readable file
// at path, data nil, a count below 0, or a file or directory the check reads that could not be read.
func MergeAdvCheckShard(w base.World, path string, data []byte, findings int) base.Result {
	if findings < 0 {
		return mergeNo(w, "usage: the findings count is a number from 0 (got %d)", findings)
	}
	if _, ok, err := mergeAdvPlaceRead(w, path); !ok || err != nil || data == nil {
		return mergeNo(w, "usage: %s is not a readable file; pass an existing shard file", path)
	}
	refusals, skip, err := mergeAdvCSJudge(w, path, data, findings)
	switch {
	case err != nil:
		return mergeNo(w, "%v", err)
	case len(refusals) > 0:
		for _, r := range refusals {
			mergeSay(w.Stdout, "REFUSED: %s", r)
		}
		return base.Result{Exit: 1, Values: map[string]string{"refused": strings.Join(mergeAdvShownAll(refusals), "\n")}}
	case skip != "":
		mergeSay(w.Stdout, "SKIP: %s", skip)
		return base.Result{Status: "SKIP", Reason: "empty", Values: map[string]string{"skip": skip}}
	}
	mergeSay(w.Stdout, "%s", "SHARD-OK")
	return base.Result{Values: map[string]string{"findings": fmt.Sprint(findings)}}
}

// mergeAdvCSJudge is the check itself: the refusals, or why there is nothing to check, or neither. err is set
// when something it reads could not be read.
func mergeAdvCSJudge(w base.World, path string, data []byte, findings int) (refusals []string, skip string, err error) {
	dir, name := mergeAdvPlaceSplit(path)
	key, cross, skip := mergeAdvCSName(name)
	if skip != "" {
		return nil, skip, nil
	}
	at, skip, err := mergeAdvPlaceLocate(w, dir)
	if skip != "" || err != nil {
		return nil, skip, err
	}
	series, skip := mergeAdvCSSeriesOf(at.Base)
	if skip != "" {
		return nil, skip, nil
	}
	if refusal := mergeAdvHdrZero(data, path); refusal != "" {
		return []string{refusal}, "", nil
	}
	clashes, err := convTwice(w, mergeAdvHdrText(data))
	if err != nil {
		return nil, "", fmt.Errorf("%s gives a key twice, and which keys count cannot be told: %w", path, err)
	}
	twice := mergeAdvHdrTwice(path, clashes)
	if series.Alone {
		if twice != "" {
			return []string{twice}, "", nil
		}
		if refusal := mergeAdvHdrCheck(mergeAdvHdrParse(data, "stories", ""), data, path, series.Axis); refusal != "" {
			return []string{refusal}, "", nil
		}
		return nil, mergeAdvCSAloneText(at.Base) + mergeAdvCSRan("check_header (elicitation axis)"), nil
	}
	sibs, refusal, err := mergeAdvCSBeside(w, at.ShardDir, name)
	if err != nil {
		return nil, "", err
	}
	if refusal != "" {
		return []string{refusal}, "", nil
	}
	stories, err := mergeAdvStoriesDir(w, at.SprintDir, series.Artifact)
	if err != nil {
		return nil, "", err
	}
	in, last := mergeAdvPlaceSplit(stories)
	several, err := mergeAdvCSHasStories(w, in, last)
	if err != nil {
		return nil, "", err
	}

	// Which kind of merge the shard is for says which label its findings cite by.
	cite, files, document := "", false, false
	switch {
	case series.Subject:
		cite = "sections"
	case several:
		cite, files = "stories", true
	default:
		p := mergeAdvHdrParse(data, "sections", "stories")
		artifact, _ := p.Field("artifact")
		if artifact == "" {
			var split bool
			if artifact, _, split = mergeAdvCSAgreed(sibs, "artifact"); split {
				mergeSay(w.Stderr, "WARN: %s", mergeAdvCSNoDocumentText(at.ShardDir, name))
				artifact = ""
			}
		}
		doc, err := mergeAdvSubjArtifact(w, at.SprintDir, artifact)
		if err != nil {
			return nil, "", mergeAdvSubjArtifactUnread(artifact, path, err)
		}
		if document, err = mergeAdvCSSplits(w, doc); err != nil {
			return nil, "", err
		}
		if document {
			cite = "sections"
		} else if p.Starts == 0 && p.Ends == 0 {
			return nil, mergeAdvCSNoBlockText(path, at.Base), nil
		}
	}

	// The checks that need no subject come first: a subject that does not resolve never hides a refusal.
	p := mergeAdvHdrParse(data, mergeAdvHdrOr(cite, "stories"), mergeAdvCSOther(cite))
	refusals, stop := mergeAdvCSSelf(p, data, path, series.Axis, cite, findings)
	if twice != "" {
		refusals = append(refusals, twice)
	}
	if stop {
		return refusals, "", nil
	}
	more, warnings := mergeAdvCSAgreement(p, path, sibs)
	for _, text := range warnings {
		mergeSay(w.Stderr, "WARN: %s", text)
	}
	if refusals = append(refusals, more...); len(refusals) > 0 {
		return refusals, "", nil
	}

	ran := mergeAdvCSRan(mergeAdvCSChecks(cite))
	on := mergeAdvSubjWhere{SprintDir: at.SprintDir, StoriesDir: stories}
	switch {
	case series.Subject:
		manifest, ok, err := mergeAdvSubjManifest(w, at.SprintDir)
		if err != nil {
			return nil, "", fmt.Errorf("the subject manifest of %s cannot be read: %v", at.SprintDir, err)
		}
		if !ok {
			return nil, "no subject manifest at " + at.SprintDir + "/requirements-subject.md" + ran, nil
		}
		on.Manifest = manifest
		if _, on.Stems, skip, err = mergeAdvSubjStems(w, manifest); err != nil {
			return nil, "", err
		}
		if skip != "" {
			return nil, skip + ran, nil
		}
	case files:
		if on.Map, skip, err = mergeAdvSubjFilesMap(w, stories); err != nil {
			return nil, "", err
		}
		if skip != "" {
			return nil, skip + ran, nil
		}
		if key, skip, err = mergeAdvCSKey(name, key, cross, len(on.Map)); err != nil {
			return nil, "", err
		}
		if skip != "" {
			return nil, skip + ran, nil
		}
	case !document:
		return nil, mergeAdvCSNoSubjectText(in, last) + ran, nil
	default:
		return nil, "", nil // which document it is, is the merge's to say
	}
	_, refusal, err = mergeAdvSubjCheck(w, p, path, key, cross, on)
	if err != nil {
		return nil, "", err
	}
	if refusal != "" {
		return []string{refusal}, "", nil
	}
	return nil, "", nil
}

// mergeAdvCSHasStories: the directory above the one under review lists it by exactly its name, letter case
// included, with two or more stories in it. Asking for the path alone would answer for another case's name
// on a file system that ignores case.
func mergeAdvCSHasStories(w base.World, in, name string) (bool, error) {
	names, err := mergeAdvPlaceNames(w, in)
	if err != nil {
		return false, err
	}
	for _, n := range names {
		if n != name {
			continue
		}
		is, err := mergeAdvPlaceIsDir(w, in+"/"+n)
		if err != nil || !is {
			return false, err
		}
		files, err := mergeAdvPlaceNames(w, in+"/"+n)
		if err != nil {
			return false, err
		}
		stories := 0
		for _, f := range files {
			if !strings.HasSuffix(f, ".md") {
				continue
			}
			is, err := mergeAdvPlaceIsFile(w, in+"/"+n+"/"+f)
			if err != nil {
				return false, err
			}
			if is {
				stories++
			}
		}
		return stories >= 2, nil
	}
	return false, nil
}

// mergeAdvCSSplits: the file is there and is one a document's review is split over. err is set when it could not
// be read; a file the map refuses for what it holds is not one.
func mergeAdvCSSplits(w base.World, doc string) (bool, error) {
	if doc == "" {
		return false, nil
	}
	m, err := shard.PartSections(w, doc, "")
	if err != nil {
		if mergeAdvMapShard("", err).Exit == 1 {
			return false, nil
		}
		return false, err
	}
	return m.Serial == "" && len(m.Rows) > 0, nil
}

// mergeAdvCSBeside is the shards beside own whose marker the merge would admit, by name, or the refusal for the
// first of them that carries a marker and holds a zero byte. err is set when one could not be read or its
// admission could not be answered; one that has gone meanwhile is not among them.
func mergeAdvCSBeside(w base.World, dir, own string) (out []mergeAdvCSSealed, refusal string, err error) {
	names, err := mergeAdvPlaceNames(w, dir)
	if err != nil {
		return nil, "", err
	}
	for _, n := range names {
		if !mergeAdvCSSibling(n, own) {
			continue
		}
		at := dir + "/" + n
		is, err := mergeAdvPlaceIsFile(w, at)
		if err != nil {
			return nil, "", err
		}
		if !is {
			continue
		}
		data, err := w.FS.ReadFile(at)
		if mergePathGone(err) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		if !mergeAdvCSClaimsSeal(data) {
			continue
		}
		if refusal := mergeAdvHdrZero(data, at); refusal != "" {
			return nil, refusal, nil
		}
		a, err := seal.AdmitMarker(w, []string{at})
		if err != nil {
			return nil, "", err
		}
		if a[0].Admitted {
			out = append(out, mergeAdvCSSealed{Name: n, Parsed: mergeAdvHdrParse(data, "stories", "")})
		}
	}
	return out, "", nil
}

// mergeAdvShownAll is each refusal on one line, quoted before the list is joined for a caller that prints it.
func mergeAdvShownAll(refusals []string) []string {
	out := make([]string, len(refusals))
	for i, r := range refusals {
		out[i] = base.ShownName(r)
	}
	return out
}
