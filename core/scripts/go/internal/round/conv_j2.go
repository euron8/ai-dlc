package round

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
)

// convJ2Resolve is the file an `artifact:` value names, as spelled: an absolute value is that file; a relative
// one is looked for in the directory of the file that names it and in each directory above, the nearest first. ""
// when it names no plain file.
func convJ2Resolve(w base.World, from, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	if strings.HasPrefix(token, "/") {
		if is, err := mergeAdvPlaceIsFile(w, token); err != nil || !is {
			return "", err
		}
		return token, nil
	}
	for dir := convDir(convAbs(w, from)); strings.HasPrefix(dir, "/") && dir != "/"; {
		is, err := mergeAdvPlaceIsFile(w, dir+"/"+token)
		if err != nil {
			return "", err
		}
		if is {
			return dir + "/" + token, nil
		}
		dir = dir[:strings.LastIndexByte(dir, '/')]
	}
	return "", nil
}

// convJ2Judged says whether a file belongs to one sprint, by the path as spelled or by where it leads, whichever
// way the names there are written.
func convJ2Judged(w base.World, file string) (bool, error) {
	if convJ2InSubject(file) {
		return true, nil
	}
	at, err := mergePathBoth(w, file)
	return err == nil && (convJ2InSubject(at[0]) || convJ2InSubject(at[1])), err
}

// convArmJ2 holds what a met series notarized against the bytes on disk. The last pass names one file with one
// sha256, its sprint's requirements subject with one sha per file, or the sprint's stories as a `<stem>@<sha>`
// list, whatever `artifact:` names.
func (r *convRun) convArmJ2() *base.Result {
	if len(r.passes) == 0 {
		return nil
	}
	last := r.passes[len(r.passes)-1]
	if last.Verdict != convVerdictMet {
		return nil
	}
	art := base.TrimRightSpaceC(ConvBlockField(last.Data, "artifact"))
	list := ConvBlockField(last.Data, "artifact_sha")
	sha := base.LowerASCII(base.TrimRightSpaceC(list))
	file, err := convJ2Resolve(r.w, last.File, art)
	if err != nil {
		return r.convHFault("the artifact %s of %s cannot be looked at: %v", art, last.File, err)
	}
	name := convBase(last.File)
	var judged bool
	at := [2]string{}
	if file != "" {
		judged, err = convJ2Judged(r.w, file)
		if err == nil {
			at, err = convFileBoth(r.w, file)
		}
		if err != nil {
			return r.convHFault("the artifact %s of %s cannot be resolved: %v", file, last.File, err)
		}
	}
	subject := file != "" && (convBase(at[0]) == convJ2Manifest || convBase(at[1]) == convJ2Manifest) &&
		!(judged && convJ2IsSha(base.LowerASCII(base.TrimSpaceC(convElicSpaced(list)))))
	// A list of stems with their shas is the stories of the pass's sprint.
	// The strategy's and the specification's own series keep their one file.
	own := judged && (convBase(file) == convJ2Strategy || convBase(file) == convJ2Spec)
	if !subject && !own && convBase(art) != convJ2Manifest {
		if noted := convJ2StoryList(list); noted != nil {
			return r.convJ2Listing(last, noted)
		}
	}
	if file == "" {
		if convJ2IsSha(sha) && strings.HasSuffix(art, ".md") && convJ2InSubject("/"+art) {
			r.unjudge("J2", convWhySubjectMoved, name+" notarized "+art+", and no such file is found from the pass upward")
		}
		return nil
	}
	switch {
	case judged && convJ2IsSha(sha):
		return r.convJ2One(last, file, sha, convJ2Release, false)
	case subject:
		return r.convJ2Subject(last, file, list)
	case judged && convElicPlain(list):
		r.unjudge("J2", convWhyUnreadable, name+" notarized "+file+" with an artifact_sha that is not one sha256, so the bytes on disk cannot be held against it")
	case judged:
		return r.convJ2Answer(convJ2Release, file,
			fmt.Sprintf("%s notarized %s with the artifact_sha %+q, which holds a byte outside printable ASCII, so the bytes on disk cannot be held against it", name, file, list),
			"run one more pass of this series, whose artifact_sha is the one sha256 of the file and nothing else")
	}
	return nil
}

const convJ2TextFix = "write that line of the record again as plain text"

// convJ2Answer settles what the arm found against the release it binds from.
func (r *convRun) convJ2Answer(release, path, found, fix string) *base.Result {
	d := r.convHBinds(r.j2.stamp, release)
	switch {
	case d.Fault != "":
		return r.convHFault("%s", d.Fault)
	case d.Word != "":
		r.unjudge("J2", d.Word, found+"; "+d.Why)
	default:
		r.fail("J2", path, found+". Fix: "+fix+".")
	}
	return nil
}

// convJ2Story is the path of a sprint's story.
var convJ2Story = regexp.MustCompile(`/s[0-9]+/stories/[^/]*\.md$`)

// convJ2Stamped is the sha a stamp wrote into data, for a sprint's story that stands exactly as a stamp leaves it.
func (r *convRun) convJ2Stamped(file string, data []byte) (sha string, ok bool, bad *base.Result) {
	if !convJ2Story.MatchString(file) || !strings.Contains(string(data), prov.Marker) {
		return "", false, nil
	}
	s, err := prov.LoadSchema(r.w)
	if err != nil {
		return "", false, r.convHFault("%s cannot be held against its provenance block: %v", file, err)
	}
	sha, ok = prov.StampedBodySha(s, data)
	return sha, ok, nil
}

// convJ2Looked says a listed word is a story and its one sha256, so a file is looked for it.
func convJ2Looked(n convJ2Noted) bool {
	return n.Stem != "" && !strings.Contains(n.Stem, "/") && convJ2IsSha(n.Sha)
}

// convStoriesOf is the stories directory of the sprint a pass stands in, where the schema declares it. placed says the pass stands in a
// sprint directory.
func (r *convRun) convStoriesOf(file string) (stories string, placed bool, err error) {
	// The sprint is taken from the directory's last name. The path is read as spelled, so that a link on the way keeps
	// the names above it; where that names no sprint directory, the path with its links resolved is read.
	dir, err := convSpelledDir(r.w, file)
	if err != nil {
		return "", false, err
	}
	if !convKSprint.MatchString(convBase(dir)) {
		dirs, err := convDirBoth(r.w, file)
		if err != nil {
			return "", false, fmt.Errorf("the directory of %s cannot be resolved: %w", file, err)
		}
		if dir = convEither(dirs, convKSprint.MatchString); dir == "" {
			dir = dirs[1]
		}
	}
	if stories, err = mergeAdvStoriesDir(r.w, dir, mergeAdvStories); err != nil {
		return "", false, fmt.Errorf("the stories %s lists cannot be read: %w", convBase(file), err)
	}
	return stories, convKSprint.MatchString(convBase(dir)), nil
}

// convJ2Listing judges each story of a list against its file under the stories directory of the pass's sprint.
func (r *convRun) convJ2Listing(last convPass, noted []convJ2Noted) *base.Result {
	name := convBase(last.File)
	// The stories lie where the schema declares them; it is asked once, and only for a list that names a story.
	stories := ""
	placed := false
	if slices.ContainsFunc(noted, convJ2Looked) {
		var err error
		if stories, placed, err = r.convStoriesOf(last.File); err != nil {
			return r.convHFault("%v", err)
		}
	}
	for _, n := range noted {
		if !convJ2Looked(n) {
			found := fmt.Sprintf("%s lists %+q, which is not a story and its one sha256, so no file can be held against it", name, n.Word)
			if convElicPlain(n.Word) {
				r.unjudge("J2", convWhyUnreadable, found)
			} else if res := r.convJ2Answer(convJ2ListRelease, last.File, found, "run one more pass of this series, whose artifact_sha is one `<stem>@<sha256>` per story and nothing else"); res != nil {
				return res
			}
			continue
		}
		file := stories + "/" + n.Stem + ".md"
		is, err := mergeAdvPlaceIsFile(r.w, file)
		if err != nil {
			return r.convHFault("%s cannot be looked at: %v", file, err)
		}
		if !is {
			if !placed || convJ2InSubject(file) {
				r.unjudge("J2", convWhySubjectMoved, name+" notarized "+n.Stem+", and its file "+file+" is not there")
			}
			continue
		}
		judged, err := convJ2Judged(r.w, file)
		if err != nil {
			return r.convHFault("%s cannot be resolved: %v", file, err)
		}
		if !judged {
			if !placed {
				r.unjudge("J2", convWhyAmbiguous, name+" notarized "+n.Stem+", and the pass stands in no sprint directory, so its file cannot be placed")
			}
			continue
		}
		if res := r.convJ2One(last, file, n.Sha, convJ2ListRelease, true); res != nil {
			return res
		}
	}
	return nil
}

// convJ2One judges one notarized file, binding from the release given. A repair record names it as the pass does, or,
// where anySpelling, by any path that is the same file.
func (r *convRun) convJ2One(last convPass, file, sha, release string, anySpelling bool) *base.Result {
	data, err := r.w.FS.ReadFile(file)
	if err != nil {
		return r.convHFault("the notarized file %s cannot be read: %v", file, err)
	}
	disk := convSha(data)
	if disk == sha {
		return nil
	}
	dir := convDir(last.File)
	records, lost, err := r.convTextRecords(dir, convJ2RepairName)
	if err != nil {
		return r.convHFault("the repair records in %s cannot be read: %v", dir, err)
	}
	unread := func(why string) *base.Result {
		return r.convJ2Answer(release, file,
			fmt.Sprintf("%s notarized %s at %s, the file on disk is %s, and the repair records cannot all be read: %s", convBase(last.File), file, sha, disk, why), convJ2TextFix)
	}
	if lost != "" {
		return unread(lost)
	}
	// The first entry of each record is its link; the later entries are read only when those do not reach the
	// bytes on disk.
	var links []convJ2Link
	add := func(rec convHRecord, artifact, before, after string) error {
		l, ok := convJ2Pair(before, after, rec.Name)
		if !ok {
			return nil
		}
		at, err := convJ2Resolve(r.w, convHJoin(dir, rec.Name), artifact)
		if err != nil || at == "" {
			return err
		}
		// A record may spell a listed story another way than the arm did, as through a link: it is the same file.
		same := at == file
		if !same && anySpelling {
			same, err = r.w.FS.SameFile(at, file)
		}
		if same {
			links = append(links, l)
		}
		return err
	}
	for _, rec := range records {
		if len(convHMissing(rec.Data)) > 0 {
			continue
		}
		before, after := base.LowerASCII(ConvRepairValue("artifact_sha_before", rec.Data)), base.LowerASCII(ConvRepairValue("artifact_sha_after", rec.Data))
		if err := add(rec, ConvRepairValue("artifact", rec.Data), before, after); err != nil {
			return r.convHFault("the artifact of %s cannot be looked at: %v", rec.Name, err)
		}
	}
	addLater := func(entries func(text []byte) []convJ2Entry) *base.Result {
		for _, rec := range records {
			for _, e := range entries(rec.Data) {
				if err := add(rec, e.Artifact, convJ2Head(e.Before), convJ2Head(e.After)); err != nil {
					return r.convHFault("the artifact of %s cannot be looked at: %v", rec.Name, err)
				}
			}
		}
		return nil
	}
	end, forks := convJ2Walk(sha, disk, links)
	if end != convJ2Complete {
		// Such a mark opens and closes no fence, so which later entries the record only quotes cannot be told.
		for _, rec := range records {
			if nr := convJ2OddFence(rec.Data); nr > 0 {
				return unread(convHJoin(dir, rec.Name) + ": line " + convItoa(nr) + " holds a code fence behind a blank that is no plain space")
			}
		}
		if res := addLater(func(text []byte) []convJ2Entry { return convJ2Entries(text, true) }); res != nil {
			return res
		}
		end, forks = convJ2Walk(sha, disk, convJ2Once(links))
		if end == convJ2Complete {
			// An entry below a fence left open completes no chain, and a fork it makes still counts.
			if res := addLater(convJ2OpenEntries); res != nil {
				return res
			}
			if again, at := convJ2Walk(sha, disk, convJ2Once(links)); again == convJ2Fork {
				end, forks = again, at
			}
		}
	}
	// A stamp appends its block to a story after the last pass read it: the story is held without the block.
	if end != convJ2Complete {
		body, ok, bad := r.convJ2Stamped(file, data)
		if bad != nil {
			return bad
		}
		if ok {
			if to, _ := convJ2Walk(sha, body, convJ2Once(links)); to == convJ2Complete {
				// An entry below a fence left open completes no chain here either, and its fork counts.
				if res := addLater(convJ2OpenEntries); res != nil {
					return res
				}
				if again, _ := convJ2Walk(sha, body, convJ2Once(links)); again != convJ2Fork {
					return nil
				}
			}
		}
	}
	name := convBase(last.File)
	if end != convJ2Complete {
		return r.convJ2Answer(release, file,
			fmt.Sprintf("%s notarized %s at %s, the file on disk is %s, and %s", name, file, sha, disk, convJ2What(end, forks)),
			fmt.Sprintf("record a repair on unchanged scope as structured repair records in %s that name this file in `artifact:` and run by `artifact_sha_before:` and `artifact_sha_after:` from %s to %s, or record a scope change as one %s resolution from the first to the second, with the operator's authorization, and run one verify pass of this series that cites it", dir, sha, disk, convJ2Reopen))
	}
	if convBase(file) == convJ2Strategy {
		return r.convJ2Stories(name, file, sha, disk, data)
	}
	return nil
}

// convJ2Stories judges a test strategy that repairs carry from the notarized bytes to the ones on disk: the
// stories it maps tests to must be the same.
func (r *convRun) convJ2Stories(name, file, sha, disk string, data []byte) *base.Result {
	carried := fmt.Sprintf("%s: repair records carry %s from %s to %s", name, file, sha, disk)
	was, ok, err := convRecover(r.w, file, sha)
	if err != nil {
		return r.convHFault("%s, and %v", carried, err)
	}
	if !ok {
		r.unjudge("J2", convWhyNoHistory, carried+", and no committed version of the file has the notarized sha, so the stories it mapped cannot be read")
		return nil
	}
	before, oddBefore := convJ2StoryIDs(was)
	after, oddAfter := convJ2StoryIDs(data)
	if len(before) == 0 || len(after) == 0 {
		r.unjudge("J2", convWhyUnreadable, carried+", and the notarized file or the one on disk maps no test row to a story, so the stories cannot be compared")
		return nil
	}
	if diff := convJ2StoryDiff(before, after); diff != "" {
		return r.convJ2Answer(convJ2StoryRelease, file,
			carried+", and the stories it maps tests to changed ("+diff+"): a story split or merged is a scope change and no repair",
			fmt.Sprintf("record one %s resolution from %s to %s, with the operator's authorization, and run one verify pass of this series that cites it", convJ2Reopen, sha, disk))
	}
	if diff := convJ2StoryDiff(oddBefore, oddAfter); diff != "" {
		r.unjudge("J2", convWhyAmbiguous, carried+", and story cells that hold no single id changed ("+diff+"), so the stories cannot be compared")
	}
	return nil
}

// convJ2Subject judges the files of a requirements subject that belong to its sprint: the specification and
// what stands in the sprint's own directory.
func (r *convRun) convJ2Subject(last convPass, file, list string) *base.Result {
	name := convBase(last.File)
	at, err := convFileBoth(r.w, file)
	if err != nil {
		return r.convHFault("the directory of %s cannot be resolved: %v", file, err)
	}
	dirs, err := convDirBoth(r.w, last.File)
	if err != nil {
		return r.convHFault("the directory of %s cannot be resolved: %v", last.File, err)
	}
	manifest, dir := at[1], convEither(dirs, convKSprint.MatchString)
	if dir == "" || at[0] != convHJoin(dirs[0], convJ2Manifest) && at[1] != convHJoin(dirs[1], convJ2Manifest) {
		r.unjudge("J2", convWhyAmbiguous, name+" notarized the requirements subject "+manifest+", which is not the one of the sprint directory the pass stands in")
		return nil
	}
	text, err := r.w.FS.ReadFile(manifest)
	if err != nil {
		return r.convHFault("the requirements subject %s cannot be read: %v", manifest, err)
	}
	root, first := "", mergeAdvSubjFirst(text)
	for d := dir; d != "" && d != "/"; d = d[:strings.LastIndexByte(d, '/')] {
		is, err := mergeAdvPlaceIsFile(r.w, d+"/"+first)
		if err != nil {
			return r.convHFault("%s cannot be looked at: %v", d+"/"+first, err)
		}
		if is {
			root = d
			break
		}
	}
	if root == "" {
		r.unjudge("J2", convWhySubjectMoved, "no directory above "+manifest+" holds the first file it lists ("+convOr(first, "none")+"), so its files cannot be found")
		return nil
	}
	moved, bad := r.convJ2MovedStems(name, root, text, convJ2LowAll(base.FieldsAwk(list)))
	if bad != nil || len(moved) == 0 {
		return bad
	}
	records, lost, err := r.convTextRecords(dir, convJ2SubjectName)
	if err != nil {
		return r.convHFault("the repair records in %s cannot be read: %v", dir, err)
	}
	if lost != "" {
		return r.convJ2Answer(convJ2SubjectRelease, manifest,
			fmt.Sprintf("%s notarized the requirements subject %s, files of it moved after that, and the repair records cannot all be read: %s", name, manifest, lost), convJ2TextFix)
	}
	var rows []convJ2Row
	for _, rec := range records {
		if len(convHMissing(rec.Data)) > 0 {
			continue
		}
		for _, e := range convJ2Entries(rec.Data, false) {
			over, err := convJ2Resolve(r.w, convHJoin(dir, rec.Name), e.Artifact)
			if err == nil && over != "" {
				var at [2]string
				at, err = convFileBoth(r.w, over)
				over = at[1]
			}
			if err != nil {
				return r.convHFault("the artifact %s of %s cannot be looked at: %v", e.Artifact, rec.Name, err)
			}
			rows = append(rows, convJ2Rows(e, over, manifest, root, rec.Name, moved)...)
		}
	}
	var open []string
	for _, m := range moved {
		if why := convJ2Unproved(m, rows); why != "" {
			open = append(open, fmt.Sprintf("%s (%s): notarized %s, on disk %s; %s", m.Stem, m.Path, m.Was, m.Now, why))
		}
	}
	if len(open) == 0 {
		return nil
	}
	return r.convJ2Answer(convJ2SubjectRelease, manifest,
		fmt.Sprintf("%s notarized the requirements subject %s, and files of it moved after that: %s", name, manifest, strings.Join(open, "; ")),
		fmt.Sprintf("for each file named, record a repair on unchanged scope as structured repair records in %s whose entries name the subject or that file in `artifact:` and run by `artifact_sha_before:` and `artifact_sha_after:` from the notarized sha to the one on disk, or record a scope change as one %s resolution over the subject, with the operator's authorization, and run one verify pass of this series that cites it", dir, convJ2Reopen))
}

// convJ2MovedStems is the sprint's own files of a subject whose bytes on disk are not the ones notarized. A file
// that is gone, or that the pass gives no sha256, is said and not judged.
func (r *convRun) convJ2MovedStems(name, root string, manifest []byte, notarized []string) (moved []convJ2Moved, bad *base.Result) {
	for _, f := range convJ2Listed(manifest) {
		stem, path := f[0], f[1]
		at := root + "/" + path
		is, err := mergeAdvPlaceIsFile(r.w, at)
		if err != nil {
			return nil, r.convHFault("%s cannot be looked at: %v", at, err)
		}
		if !is {
			if convJ2InSubject(at) {
				r.unjudge("J2", convWhySubjectMoved, name+" notarized "+stem+", and its file "+at+" is not there")
			}
			continue
		}
		judged, err := convJ2Judged(r.w, at)
		if err != nil {
			return nil, r.convHFault("%s cannot be resolved: %v", at, err)
		}
		if !judged {
			continue
		}
		was := convJ2Token(stem, notarized)
		if !convJ2IsSha(was) {
			r.unjudge("J2", convWhyUnreadable, name+" gives "+stem+" no sha256, so "+at+" cannot be held against it")
			continue
		}
		data, err := r.w.FS.ReadFile(at)
		if err != nil {
			return nil, r.convHFault("%s cannot be read: %v", at, err)
		}
		if now := convSha(data); now != was {
			moved = append(moved, convJ2Moved{Stem: stem, Path: path, Was: was, Now: now})
		}
	}
	return moved, nil
}
