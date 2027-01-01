package round

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// Arms K, K2 and K3 ask how the terminal pass was dispatched. They run for the gate's verdict alone, and judge the
// terminal pass alone: a pass written after it the right way clears them.

func (r *convRun) convKLast() convPass { return r.passes[len(r.passes)-1] }

// convArmTwice: the last pass gives no key two values, neither in one provenance block nor in two that differ. An
// earlier pass that does is named and refuses nothing: to correct it can move a count that the pass after it was
// judged by.
func (r *convRun) convArmTwice() *base.Result {
	for i, p := range r.passes {
		twice, err := convTwice(r.w, p.Data)
		if err != nil && i < len(r.passes)-1 {
			r.say("NOTE (A): %s gives a key twice, and which keys count cannot be told: %v. A later pass stands after it, so it refuses nothing.", convBase(p.File), err)
			continue
		}
		if err != nil {
			return r.convHFault("%s gives a key twice, and which keys count cannot be told: %v", convBase(p.File), err)
		}
		for _, c := range twice {
			if i < len(r.passes)-1 {
				r.say("NOTE (A): %s: %s. The series reads the first. A later pass stands after it, so it refuses nothing.", convBase(p.File), c)
				continue
			}
			r.fail("A", p.File, "in the last pass "+c.String()+". Fix: write the next pass, and give the key once in it.")
		}
		keys, err := convDiffering(r.w, p.Data, twice)
		switch {
		case err != nil && i < len(r.passes)-1:
			r.say("NOTE (A): %s holds provenance blocks that differ, and which keys count cannot be told: %v. A later pass stands after it, so it refuses nothing.", convBase(p.File), err)
		case err != nil:
			return r.convHFault("%s holds provenance blocks that differ, and which keys count cannot be told: %v", convBase(p.File), err)
		case len(keys) == 0:
		case i < len(r.passes)-1:
			r.say("NOTE (A): %s: %s. The series reads the first value of each key. A later pass stands after it, so it refuses nothing.", convBase(p.File), prov.DifferingText(keys))
		default:
			r.fail("A", p.File, "in the last pass "+prov.DifferingText(keys)+". A line that only quotes the opening of a block opens one too. Fix: write the next pass, with one provenance block.")
		}
	}
	return nil
}

// convDiffering is the keys in which the provenance blocks of a file differ, without those that one block gives twice:
// they are told already.
func convDiffering(w base.World, data []byte, twice []prov.Clash) ([]string, error) {
	keys, err := prov.DifferingIn(mergeAdvLines(data), func() (prov.Schema, error) { return prov.LoadSchema(w) })
	return slices.DeleteFunc(keys, func(key string) bool {
		return slices.ContainsFunc(twice, func(c prov.Clash) bool { return c.Key == key })
	}), err
}

// convTwice is the keys that a block of a file gives with two different values.
func convTwice(w base.World, data []byte) ([]prov.Clash, error) {
	return prov.ClashesIn(mergeAdvLines(data), func() (prov.Schema, error) { return prov.LoadSchema(w) })
}

// convArmK: a pass over a directory of two or more files is the merge of a sharded review, and a pass that one
// adversary wrote names what it reviewed: without that name nothing can tell whether it was a directory.
func (r *convRun) convArmK() *base.Result {
	p := r.convKLast()
	if convKHasIDs(ConvBlockField(p.Data, "shard_tool_use_ids")) {
		return nil
	}
	name := convBase(p.File)
	token := convKFirstArtifact(p.Data)
	if token == "" || token[0] == '#' || prov.Unfilled(token) {
		saw := name + " carries no shard_tool_use_ids and does not say in `artifact` what it reviewed"
		if stamp, ok := r.convKBinds("K", convKRelease, saw); ok {
			r.fail("K", p.File, saw+". The series opened ("+r.passes[0].At+") after "+convKRelease+" was installed ("+stamp+"), so a pass over a directory of stories is owed in shards, and this one cannot be told from it. Fix: review the artifact again and write the next pass number, with its path in `artifact`.")
		}
		return nil
	}
	dir, err := convKFind(r.w, p.File, token, true)
	if err != nil {
		return r.convHFault("arm K: the artifact of %s cannot be looked at: %v", name, err)
	}
	if dir == "" {
		return nil
	}
	names, err := r.w.FS.ReadDir(dir)
	if err != nil {
		return r.convHFault("arm K: %s reviews %s, which cannot be listed: %v", name, dir, err)
	}
	n := 0
	for _, f := range names {
		if strings.HasPrefix(f, ".") || !strings.HasSuffix(f, ".md") {
			continue
		}
		_, there, err := mergeStat(r.w, dir+"/"+f)
		if err != nil {
			return r.convHFault("arm K: %s reviews %s, and %s in it cannot be looked at: %v", name, dir, f, err)
		}
		if there {
			n++
		}
	}
	if n < 2 {
		return nil
	}
	saw := name + " reviews " + dir + ", a directory of " + convItoa(n) + " story files, and carries no shard_tool_use_ids"
	if stamp, ok := r.convKBinds("K", convKRelease, saw); ok {
		r.fail("K", p.File, saw+". The series opened ("+r.passes[0].At+") after "+convKRelease+" was installed ("+stamp+"), so one adversary reviews each file and one more looks across them. Fix: review the files that way, join the shards with `"+base.Command(MergeAdversarialVerb, "<shard-dir>")+"` and write the next pass number.")
	}
	return nil
}

// convArmK2: a pass over one document that has parts is the merge of a sectioned review.
func (r *convRun) convArmK2() *base.Result {
	p := r.convKLast()
	if convKHasIDs(ConvBlockField(p.Data, "shard_tool_use_ids")) {
		return nil
	}
	name := convBase(p.File)
	if convKCarryOverLater(name) {
		return r.convKFirstOfCarryOver(p, name)
	}
	token := convKFirstArtifact(p.Data)
	doc, err := convKFind(r.w, p.File, token, false)
	folder := ""
	if err == nil && doc == "" {
		folder, err = convKFind(r.w, p.File, token, true)
	}
	switch {
	case err != nil:
		return r.convHFault("arm K2: the artifact of %s cannot be looked at: %v", name, err)
	case convBase(doc) == convKManifestName:
		return nil // the subject is the next arm's
	case doc == "" && folder == "":
		r.unjudge("K2", convWhyUnreadable, name+": its artifact '"+token+"' resolves to no file, so whether it has parts cannot be told.")
		return nil
	case doc == "":
		return nil
	}
	rec, ok, fault := r.convKMap("K2", p.File, name, p.File, p.Data, doc, record.PartMapDocument, convKReview)
	if !ok || rec.Answer != record.PartMapMapped {
		return fault
	}
	saw := name + " reviews " + doc + ", which had " + convItoa(len(rec.Rows)) + " parts when the pass was opened, and carries no shard_tool_use_ids"
	if stamp, ok := r.convKBinds("K2", convKSectionsRelease, saw); ok {
		r.fail("K2", p.File, saw+". The series opened ("+r.passes[0].At+") after "+convKSectionsRelease+" was installed ("+stamp+"), so one adversary reviews each part and one more looks across them. Fix: review the document that way, join the shards with `"+base.Command(MergeAdversarialVerb, "--document", base.ShellWord(doc), "<shard-dir>")+"` and write the next pass number.")
	}
	return nil
}

// convKFirstOfCarryOver judges a carry-over evaluation's pass 2 or later without shard ids. One adversary writes
// it, and that stands when pass 1 was sectioned, or when a pass of the series, pass 1 before the others, has a map
// record and was reviewed as it answers. When none does, pass 1 gives the answer.
func (r *convRun) convKFirstOfCarryOver(p convPass, name string) *base.Result {
	const opened = "coe-adversarial-p1" + ".md"
	first := convDir(p.File) + "/" + opened
	who := name + ", written by one adversary, stands on its series' pass 1 (" + opened + ")"
	_, err := r.w.FS.Lstat(first)
	gone := mergePathGone(err)
	var opening convRecordFile
	if err == nil {
		opening, err = r.convFile(first)
	}
	if err != nil && !gone {
		return r.convHFault("arm K2: %s, which cannot be read: %v", who, err)
	}
	stands := "NOTE (K2): " + name + " is a carry-over evaluation's pass 2 or later, which one adversary writes; it owes no shard_tool_use_ids."
	var passes []convPass
	if opening.There {
		if convKHasIDs(ConvBlockField(opening.Data, "shard_tool_use_ids")) {
			r.say("%s", stands)
			return nil
		}
		passes = append(passes, convPass{File: first, Data: opening.Data})
	}
	for _, later := range r.passes {
		if convKCarryOverLater(convBase(later.File)) {
			passes = append(passes, later)
		}
	}
	for _, on := range passes {
		if is, fault := r.convKAsRecorded(on.File, on.Data); fault != nil {
			return fault
		} else if is {
			r.say("%s %s was reviewed as its map record answers.", stands, convBase(on.File))
			return nil
		}
	}
	if gone {
		r.unjudge("K2", convWhyNoRecord, who+", which is not on disk.")
		return nil
	}
	if !opening.There {
		r.unjudge("K2", convWhyUnreadable, who+", which is no plain file.")
		return nil
	}
	token := convKFirstArtifact(opening.Data)
	doc, err := convKFind(r.w, first, token, false)
	if err != nil {
		return r.convHFault("arm K2: the artifact of %s cannot be looked at: %v", opened, err)
	}
	if doc == "" {
		r.unjudge("K2", convWhyUnreadable, who+", whose artifact '"+token+"' resolves to no file.")
		return nil
	}
	join := "`" + base.Command(MergeAdversarialVerb, "--document", base.ShellWord(doc), "<shard-dir>") + "`"
	review := "review the document as that record answers, a serial one by one adversary and a mapped one in sections whose shards " + join + " joins,"
	rec, ok, fault := r.convKMap("K2", p.File, who, first, opening.Data, doc, record.PartMapDocument, review)
	if !ok {
		return fault
	}
	r.fail("K2", p.File, who+", which carries no shard_tool_use_ids although its document had "+convItoa(len(rec.Rows))+" parts when it was opened. Fix: review the document sectioned, join the shards with "+join+" and write the next pass number.")
	return nil
}

// convArmK3: the requirements series reviews the whole subject, one shard for each part of its map.
func (r *convRun) convArmK3() *base.Result {
	p := r.convKLast()
	name := convBase(p.File)
	release, wide := convKSubjectRelease, false
	if !convKOwnSeries.MatchString(name) {
		if !convKWideSeries.MatchString(name) {
			return nil
		}
		release, wide = convKWideRelease, true
	}
	dirs, err := convDirBoth(r.w, p.File)
	if err != nil {
		return r.convHFault("arm K3: the directory of %s cannot be resolved: %v", p.File, err)
	}
	dir := convEither(dirs, convKSprint.MatchString)
	if dir == "" {
		return nil
	}
	manifest := dir + "/" + convKManifestName
	subject, err := r.convFile(manifest)
	if err != nil {
		return r.convHFault("arm K3: %s: the subject manifest: %v", name, err)
	}
	if wide && !subject.There {
		return nil
	}
	token := convKFirstArtifact(p.Data)
	found, err := convKFind(r.w, p.File, token, false)
	file, is := "", false
	if err == nil && found != "" {
		var at [2]string
		at, err = convFileBoth(r.w, found)
		file = at[1]
		is = at[0] == dirs[0]+"/"+convKManifestName || at[1] == dirs[1]+"/"+convKManifestName
	}
	if err != nil {
		return r.convHFault("arm K3: the artifact '%s' of %s cannot be looked at: %v", token, name, err)
	}
	if wide && !is {
		if file == "" {
			return nil
		}
		if named, err := convKNamedFile(r.w, dir, subject.Data, file); err != nil {
			return r.convHFault("arm K3: %s: a file the subject lists cannot be looked at: %v", name, err)
		} else if !named {
			return nil
		}
	}
	if !is {
		return r.convKOffSubject(p, name, token, file, manifest, release)
	}
	rec, ok, fault := r.convKMap("K3", p.File, name, p.File, p.Data, manifest, record.PartMapSubject, convKReview)
	if !ok {
		return fault
	}
	ids := ConvBlockField(p.Data, "shard_tool_use_ids")
	keys := convKIDKeys(ids)
	shape, want := convKShapeOf(rec, keys)
	why := ""
	switch shape {
	case convKShapeRight:
		return nil
	case convKShapeSerial:
		why = "the subject is one part (" + rec.Reason + "), which one adversary reviews, yet the pass carries shard_tool_use_ids '" + ids + "'"
	default:
		if shape == convKShapeLone {
			if _, word, _ := r.convKDate(convKLoneRelease); word == "" {
				return nil
			}
			release = convKGroupsRelease
		}
		why = "its shard_tool_use_ids keys {" + strings.Join(keys, " ") + "} are not the subject map's parts and cross groups {" + strings.Join(want, " ") + "}"
	}
	r.convKSubjectFail(p, name+": "+why, release)
	return nil
}

// convKOffSubject judges a requirements pass that reviewed something other than the subject, on the bytes it
// reviewed alone.
func (r *convRun) convKOffSubject(p convPass, name, token, file, manifest, release string) *base.Result {
	if file == "" {
		r.unjudge("K3", convWhyUnreadable, name+": its artifact '"+token+"' resolves to no file, so the bytes it reviewed cannot be named.")
		return nil
	}
	data, err := r.w.FS.ReadFile(file)
	if err != nil {
		return r.convHFault("arm K3: %s reviews %s, which cannot be read: %v", name, file, err)
	}
	value := ConvBlockField(p.Data, "artifact_sha")
	if len(base.FieldsAwk(value)) != 1 || convKOneSHA(base.FieldsAwk(value)[0]) != convSha(data) {
		r.unjudge("K3", convWhyBytesMoved, name+": it reviews "+file+", whose bytes are not the one sha256 it notarized ('"+value+"').")
		return nil
	}
	r.convKSubjectFail(p, name+": it reviews "+file+", not the requirements subject "+manifest, release)
	return nil
}

// convKSubjectFail records a finding of arm K3, dated against a release.
func (r *convRun) convKSubjectFail(p convPass, saw, release string) {
	sprint := "<N>"
	_, dir := mergeAdvPlaceSplit(convDir(p.File))
	if n, ok := strings.CutPrefix(dir, "s"); ok && convDigits(n) {
		sprint = n
	}
	if stamp, ok := r.convKBinds("K3", release, saw); ok {
		r.fail("K3", p.File, saw+". The series opened ("+r.passes[0].At+") after "+release+" was installed ("+stamp+"), so the subject is reviewed by one adversary for each part and one across them, or by one alone when it is one part. Fix: map the subject with `"+base.Command(shard.PartSubjectMapVerb, sprint)+"`, review it that way, join the shards with `"+base.Command(MergeAdversarialVerb, "--subject", sprint, "<shard-dir>")+"` and write the next pass number.")
	}
}

// convKNamedFile says whether a file is one a subject manifest names, its paths taken from the manifest's directory
// or any directory above it. Either spelling of the two names it.
func convKNamedFile(w base.World, dir string, manifest []byte, file string) (bool, error) {
	paths := convKListed(manifest)
	want, err := convFileBoth(w, file)
	if err != nil {
		return false, err
	}
	for d := dir; d != ""; d = d[:strings.LastIndexByte(d, '/')] {
		for _, p := range paths {
			at, err := convFileBoth(w, d+"/"+p)
			if mergePathGone(err) {
				continue
			}
			if err != nil {
				return false, err
			}
			if at[0] == want[0] || at[1] == want[1] {
				return true, nil
			}
		}
	}
	return false, nil
}
