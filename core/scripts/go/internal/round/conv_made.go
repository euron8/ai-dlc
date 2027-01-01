package round

import (
	"fmt"
	"maps"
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
		case f.Kind == "REVERT_REPAIR" && pass.Sha == "" && len(convCutPairs(f.RawBefore)) == 0:
			return convMadeNoBefore(convBase(pass.File))
		case convMadePending(f):
			return "", ""
		case one.A.After:
			return strings.TrimPrefix(strings.TrimSuffix(one.A.Short, "."), convBase(one.Rec)+": "), ""
		case f.Kind == "REVERT_REPAIR" && f.ShaAfter != "" && f.ShaAfter == f.ShaBefore:
			return convMadeSame(r.convSpelledAs(one.At, f), one.At, f.ShaBefore, f.ShaAfter)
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
	if next.Sha == "" {
		if c.next.Word == "" {
			return c.next.Why, c.next.Fix
		}
		return "", "" // it owes none, or that cannot be told: convCeiling says which
	}
	why = convMadeEarlier(f, pass, next, r.convMadeReads(f, one.At))
	if why != "" || !convMadeCounts(f) {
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
	reviewed, revert := convCutPairs(ConvBlockField(pass.Data, "artifact_sha")), f.Kind == "REVERT_REPAIR"
	if len(reviewed) == 0 {
		reviewed = convCutPairs(f.RawBefore)
	}
	in := convMadeIn{Pass: convBase(pass.File), Cut: convMadeCounts(f), Revert: revert}
	for _, p := range reviewed {
		in.Reviewed = append(in.Reviewed, convMadePair{p.Stem, p.Sha, r.convMadeRead(pass, f, p.Stem)})
	}
	for _, p := range convCutPairs(f.RawAfter) {
		file := convMadeFile{}
		if revert && p.Stem == "-" {
			file = r.convMadeBack(pass, f)
		} else {
			file = r.convMadeRead(pass, f, p.Stem)
		}
		in.After = append(in.After, convMadePair{p.Stem, p.Sha, file})
	}
	if revert && convMadeStill(in.Reviewed, in.After) {
		return convMadeSame(r.convSpelledAs(r.convLast(), f), r.convLast(), f.ShaBefore, f.ShaAfter)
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
	return r.convMadeAt(at)
}

// convMadeAt is the file at a path. At is that path with no link in it and each name as its directory holds it, so two names of one file
// give one. A path that cannot be resolved leaves it "", and the stems decide; the file itself is read all the same.
func (r *convRun) convMadeAt(at string) convMadeFile {
	file, err := r.convFile(at)
	if err != nil {
		return convMadeFile{Bad: err.Error()}
	}
	return convMadeFile{At: r.convMadeReal(at), There: file.There, Sha: convSha(file.Data), Size: len(file.Data)}
}

// convMadeBack is the file that a bare artifact_sha_after of a revert stands for: the one the `artifact:` of an earlier pass that reviewed
// that sha names. Two such passes that name two files are refused. Where none names a file that is there it is looked for as any other,
// and Guess is set; it is set too where the path of one of them cannot be resolved.
func (r *convRun) convMadeBack(pass convPass, f convRecordFacts) convMadeFile {
	var found convMadeFile
	guess := false
	for i := r.convLast() - 1; i >= 0; i-- {
		p := r.passes[i]
		if p.Sha == "" || p.Sha != f.ShaAfter {
			continue
		}
		at, err := r.convCutPlace(p, "-")
		if err != nil {
			return convMadeFile{Bad: err.Error()}
		}
		if at == "" {
			continue
		}
		file := r.convMadeAt(at)
		switch {
		case file.Bad != "":
			return file
		case file.At == "":
			guess = true
			continue
		case found.At != "" && found.At != file.At:
			return convMadeFile{Bad: "the earlier passes that reviewed that sha name two files, " + base.ShownName(found.At) + " and " + base.ShownName(file.At), Fix: convMadeTwoFiles}
		}
		found = file
	}
	if found.At == "" {
		found, guess = r.convMadeRead(pass, f, "-"), true
	}
	found.Guess = guess
	return found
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
	pairs := r.convMadeOwn(pass)
	for i, p := range pairs {
		data, ok, err := r.convCutBytes(pass, p.Stem, p.Sha)
		if err != nil {
			return "", fmt.Errorf("the bytes %s reviewed cannot be read: %w", base.ShownName(convBase(pass.File)), err)
		}
		if !ok {
			return said, nil
		}
		pairs[i].File.Size = len(data)
	}
	if len(pairs) == 0 {
		return said, nil
	}
	return convItoa(convMadeSize(pairs)), nil
}

// convMadeReads compares what the pass after the one at idx read with the record, with the resolved pass and with those before it.
func (r *convRun) convMadeReads(f convRecordFacts, idx int) (read convMadeNext) {
	pass, next := r.passes[idx], r.passes[idx+1]
	if next.Sha == "" {
		return read
	}
	read.Before = r.convMadeMatch(pass, next) || next.Sha == f.ShaBefore
	after := func() []convMadePair {
		var out []convMadePair
		for _, p := range convCutPairs(f.RawAfter) {
			file := convMadeFile{}
			if at, _, err := r.convMadePlace(pass, f, p.Stem); err == nil {
				file.At = r.convMadeReal(at)
			}
			out = append(out, convMadePair{p.Stem, p.Sha, file})
		}
		return out
	}
	for i := idx - 1; i >= 0; i-- {
		p := r.passes[i]
		if p.Sha == "" {
			continue
		}
		if read.Back == "" && r.convMadeMatch(p, next) {
			read.Back = p.Sha
		}
		if f.Kind == "REVERT_REPAIR" && p.Sha == f.ShaAfter {
			after = func() []convMadePair { return r.convMadeOwn(p) } // the record repeats that pass's sha, so it means that pass's file
		}
	}
	read.After = r.convMadeSays(f.ShaAfter, next, after)
	return read
}

// convMadeMatch says whether two passes reviewed the same bytes, in whichever form each writes them.
func (r *convRun) convMadeMatch(a, b convPass) bool {
	return r.convMadeSays(a.Sha, b, func() []convMadePair { return r.convMadeOwn(a) })
}

// convMadeSays says whether a pass reviewed what sha says. Two equal texts do. Else the files are asked, where the shas are the same ones,
// for the same bytes may be written as a bare sha and as a list; a file that cannot be found or resolved matches nothing but its own stem.
func (r *convRun) convMadeSays(sha string, next convPass, files func() []convMadePair) bool {
	if sha == next.Sha {
		return true
	}
	shas := func(list []mergeAdvDerivePair) map[string]bool {
		out := map[string]bool{}
		for _, p := range list {
			out[p.Sha] = true
		}
		return out
	}
	// A word that is no whole sha256 says that more was reviewed than can be compared.
	one, other := convCutPairs(sha), convCutPairs(next.Sha)
	if len(one) == 0 || len(one) != len(base.FieldsAwk(sha)) || len(other) != len(base.FieldsAwk(next.Sha)) || !maps.Equal(shas(one), shas(other)) {
		return false
	}
	return convMadeAlike(files(), r.convMadeOwn(next))
}

// convMadeOwn is the list a pass writes, each sha with the file the pass itself names for it.
func (r *convRun) convMadeOwn(p convPass) []convMadePair {
	var out []convMadePair
	for _, one := range convCutPairs(ConvBlockField(p.Data, "artifact_sha")) {
		file := convMadeFile{}
		if at, _, err := r.convMadePlace(p, convRecordFacts{}, one.Stem); err == nil {
			file.At = r.convMadeReal(at)
		}
		out = append(out, convMadePair{one.Stem, one.Sha, file})
	}
	return out
}

// convMadeReal is a place with no link in it and each name as its directory holds it; "" for none, and for one that cannot be resolved.
// It is resolved once in a run.
func (r *convRun) convMadeReal(at string) string {
	if at == "" {
		return ""
	}
	real, known := r.core.real[at]
	if !known {
		var err error
		if real, err = base.PhysicalPath(r.w.FS, r.w.Cwd, at); err != nil {
			real = ""
		}
		if r.core.real == nil {
			r.core.real = map[string]string{}
		}
		r.core.real[at] = real
	}
	return real
}
