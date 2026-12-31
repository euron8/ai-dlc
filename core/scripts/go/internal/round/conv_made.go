package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// convMade says why the change that a counted record claims was not made; "" when it was, when it is still to come, or when another
// answer stops the series for that record. fix is set where nothing was compared. It is never an error: what cannot be read shows no change.
func (r *convRun) convMade(one convRelease) (why, fix string) {
	file, err := r.convRecordRead(one.Rec)
	if err != nil {
		return "the record cannot be read: " + err.Error(), "make the record readable"
	}
	c, f, pass := &r.core, convRecordFactsOf(file.Data), r.passes[one.At]
	if one.At == r.convLast() {
		switch {
		case one.A.After && c.AfterTerminal != "" && !c.Resolved && !c.Sound:
			return "", ""
		case one.A.Odd:
			return convMadeRefused(one.Rec, one.A.Why)
		case f.Kind == "REVERT_REPAIR" || convMadePending(f):
			return "", ""
		case one.A.After:
			return strings.TrimPrefix(strings.TrimSuffix(one.A.Short, "."), convBase(one.Rec)+": "), ""
		}
		return r.convMadeDisk(f, pass)
	}
	if one.A.After {
		return "", ""
	}
	if one.A.Odd {
		return convMadeRefused(one.Rec, one.A.Why)
	}
	next := r.passes[one.At+1]
	why = convMadeEarlier(f, pass, next)
	if why != "" || next.Sha == "" || !convMadeCounts(f) {
		return why, ""
	}
	was, err := r.convMadeBytes(pass, f.BytesBefore)
	if err != nil {
		return err.Error(), convMadeHistory
	}
	now, err := r.convMadeBytes(next, f.BytesAfter)
	if err != nil {
		return err.Error(), convMadeHistory
	}
	return convMadeFell(was, now), ""
}

const convMadeHistory = "mend what is named, so that the bytes the pass reviewed can be read back, and ask again"

// convMadeCounts says whether a record is a cut shown by its two byte counts, not by a quoted span.
func convMadeCounts(f convRecordFacts) bool { return f.Kind == "CUT_SCOPE" && !convSpanOwed(f) }

// convMadeDisk holds a record for the last pass against the files on disk.
func (r *convRun) convMadeDisk(f convRecordFacts, pass convPass) (why, fix string) {
	in := convMadeIn{Pass: convBase(pass.File), Reviewed: convCutPairs(ConvBlockField(pass.Data, "artifact_sha")), After: convCutPairs(f.RawAfter),
		Disk: map[string]convMadeFile{}, Cut: convMadeCounts(f)}
	if len(in.Reviewed) == 0 {
		in.Reviewed = convCutPairs(f.RawBefore)
	}
	for _, list := range [][]mergeAdvDerivePair{in.After, in.Reviewed} {
		for _, p := range list {
			if _, known := in.Disk[p.Stem]; !known {
				in.Disk[p.Stem] = r.convMadeRead(pass, f, p.Stem)
			}
		}
	}
	if in.Cut {
		var err error
		if in.Was, err = r.convMadeBytes(pass, f.BytesBefore); err != nil {
			// What is wrong with the files on disk is said first.
			in.Cut = false
			if why, fix = convMadeLast(in); why == "" {
				why, fix = err.Error(), convMadeHistory
			}
			return why, fix
		}
	}
	return convMadeLast(in)
}

func (r *convRun) convMadeRead(pass convPass, f convRecordFacts, stem string) convMadeFile {
	at, fix, err := r.convMadePlace(pass, f, stem)
	if err != nil {
		return convMadeFile{Bad: err.Error(), Fix: fix}
	}
	if at == "" {
		return r.convMadeListed(pass, f, stem)
	}
	file, err := r.convFile(at)
	if err != nil {
		return convMadeFile{Bad: err.Error()}
	}
	return convMadeFile{There: file.There, Sha: convSha(file.Data), Size: len(file.Data)}
}

// convMadeListed says of a file that is nowhere whether it could be looked for: a stem of a requirements subject is only where the
// subject's manifest lists it, so one it does not list is not known to be gone.
func (r *convRun) convMadeListed(pass convPass, f convRecordFacts, stem string) convMadeFile {
	if stem == "-" || convBase(convOr(convFirstWord(ConvBlockField(pass.Data, "artifact")), f.Artifact)) != convJ2Manifest {
		return convMadeFile{}
	}
	at := convDir(pass.File) + "/" + convJ2Manifest
	list, err := r.convFile(at)
	if err != nil {
		return convMadeFile{Bad: err.Error(), Fix: "make the subject manifest readable"}
	}
	if convManifestFile(list.Data, stem) != "" {
		return convMadeFile{}
	}
	return convMadeFile{Bad: convJ2Manifest + " lists no file for it",
		Fix: "put its line `file: " + base.ShownName(stem) + " <path>` back into " + base.ShownName(at)}
}

const convMadeStoriesFix = "make the stories directory named by `sprint-status.json` resolvable and readable, restoring that schema if it is missing"

// convMadePlace is where the file a stem names is, "" when it is nowhere: a listed story in its sprint's stories directory, whatever
// `artifact:` says; else by the `artifact:` of the pass, and then of the record. fix is set where the stories directory is what could not
// be looked in.
func (r *convRun) convMadePlace(pass convPass, f convRecordFacts, stem string) (at, fix string, err error) {
	if strings.Contains(stem, "/") {
		return "", "", nil
	}
	tokens := []string{convFirstWord(ConvBlockField(pass.Data, "artifact")), f.Artifact}
	var bad error
	if stem != "-" && convBase(convOr(tokens[0], tokens[1])) != convJ2Manifest {
		stories, _, err := r.convStoriesOf(pass.File)
		if err == nil {
			at, is := stories+"/"+strings.TrimSuffix(stem, ".md")+".md", false
			if is, err = mergeAdvPlaceIsFile(r.w, at); is {
				return at, "", nil
			}
		}
		if err != nil {
			bad, fix = err, convMadeStoriesFix
		}
	}
	for _, token := range tokens {
		if token == "" {
			continue
		}
		at, err := r.convCutPlaceBy(pass, token, stem)
		if err == nil && at != "" {
			return at, "", nil
		}
		if bad == nil {
			bad = err
		}
	}
	return "", fix, bad
}

// convMadeBytes is how many bytes a pass reviewed: counted where this checkout still holds every file of it, else what the record says.
func (r *convRun) convMadeBytes(pass convPass, said string) (string, error) {
	pairs, total := convCutPairs(ConvBlockField(pass.Data, "artifact_sha")), 0
	for _, p := range pairs {
		data, ok, err := r.convCutBytes(pass, p.Stem, p.Sha)
		if err != nil {
			return "", fmt.Errorf("the bytes %s reviewed cannot be read: %w", base.ShownName(convBase(pass.File)), err)
		}
		if !ok {
			return said, nil
		}
		total += len(data)
	}
	if len(pairs) == 0 {
		return said, nil
	}
	return convItoa(total), nil
}
