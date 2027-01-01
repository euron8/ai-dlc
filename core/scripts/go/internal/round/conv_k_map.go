package round

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// convKFind is the file (or, with dir, the directory) a pass's artifact names: an absolute path as it stands, a
// relative one from the pass file's directory and each directory above it, the nearest first. "" when none is
// there. An error is one that may be there and could not be looked at.
func convKFind(w base.World, pass, token string, dir bool) (string, error) {
	is := mergeAdvPlaceIsFile
	if dir {
		is, token = mergeAdvPlaceIsDir, strings.TrimSuffix(token, "/")
	}
	if token == "" {
		return "", nil
	}
	if strings.HasPrefix(token, "/") {
		if ok, err := is(w, token); !ok || err != nil {
			return "", err
		}
		return token, nil
	}
	for d := convAbs(w, convDir(pass)); d != ""; d = d[:strings.LastIndexByte(d, '/')] {
		if ok, err := is(w, d+"/"+token); ok || err != nil {
			return d + "/" + token, err
		}
	}
	return "", nil
}

type convKFound int

const (
	convKAbsent     convKFound = iota // the pass was opened without a map record
	convKUnreadable                   // something is there and its bytes cannot be read
	convKMalformed                    // it was read and is no map record
	convKSound
)

// convKOpening is what a pass's directory says of the map at its opening.
type convKOpening struct {
	Found  convKFound
	Record record.PartMapRecord // with convKSound
	Why    string               // with convKUnreadable and convKMalformed
	At     string               // the record's path
}

// convKOpeningRead reads the map record of a pass: pass is its file, artifact the file it reviewed.
func convKOpeningRead(w base.World, pass, artifact string) convKOpening {
	dir, err := base.PhysicalPath(w.FS, w.Cwd, convDir(pass)+"/.")
	if err != nil {
		return convKOpening{Found: convKUnreadable, Why: err.Error(), At: convDir(pass)}
	}
	at := strings.TrimSuffix(dir, "/") + "/shards/" + convKMapName(convBase(artifact), convBase(pass))
	o := convKOpening{At: at + "/" + record.PartMapName}
	if _, err := w.FS.Lstat(o.At); errors.Is(err, fs.ErrNotExist) {
		return o
	}
	if st, err := w.FS.Stat(o.At); err != nil || !st.IsRegular {
		o.Found, o.Why = convKUnreadable, "it is no file that can be read"
		return o
	}
	rec, err := record.PartMapRead(w, at)
	if err != nil {
		o.Found, o.Why = convKMalformed, err.Error()
		if _, unread := w.FS.ReadFile(o.At); unread != nil {
			o.Found, o.Why = convKUnreadable, unread.Error()
		}
		return o
	}
	if o.Why = convKRecordFault(rec); o.Why != "" {
		o.Found = convKMalformed
		return o
	}
	o.Found, o.Record = convKSound, rec
	return o
}

// convKReopen is what clears a last pass that no sound map record speaks for: the command that opens the next pass,
// its words filled in and quoted for a shell, and how that pass is reviewed. The number goes by the series' last pass,
// whichever pass the finding read, and is the first one the command does not refuse as spent. fault is a record of the
// later passes that could not be read. The command goes by the artifact's path as text, so it is given the resolved one.
func (r *convRun) convKReopen(artifact, review string) (fix string, fault *base.Result) {
	p := r.convKLast()
	dir, err := base.PhysicalPath(r.w.FS, r.w.Cwd, convDir(p.File)+"/.")
	if err != nil {
		return "", r.convHFault("the directory of %s cannot be resolved: %v", p.File, err)
	}
	at, err := r.convKResolved(artifact)
	if err != nil {
		return "", r.convHFault("the directory of %s cannot be resolved: %v", artifact, err)
	}
	last, _ := strconv.Atoi(p.Num)
	next, err := shard.PartDirNext(r.w, at, dir, last)
	if err != nil {
		return "", r.convHFault("which pass is free after %s cannot be told: %v", convBase(p.File), err)
	}
	return "open the next pass with `" + shard.PartDirCall(at, dir, next) + "`, which writes the record, " + review + " and write it as pass " + convItoa(next) + ".", nil
}

// convKReview is how a pass whose kind of review the record does not change is done again.
const convKReview = "review the artifact again"

// convKResolved is an artifact's path with no link and no dots in its directory. Its last name stays as the pass gives
// it: `part dir` goes by that one.
func (r *convRun) convKResolved(artifact string) (string, error) {
	above, err := base.PhysicalPath(r.w.FS, r.w.Cwd, convDir(artifact)+"/.")
	return strings.TrimSuffix(above, "/") + "/" + convBase(artifact), err
}

// convKNoneThere says why `part dir` can leave no sound map record where the one of a pass is read, "" when it can: it
// refuses the artifact's name, or opens the pass somewhere else. Then no command clears a finding, and there is none.
func (r *convRun) convKNoneThere(o convKOpening, artifact string) (why string, err error) {
	if _, _, bad := shard.PartDirName(artifact); bad != nil {
		return bad.Reason, nil
	}
	at, err := r.convKResolved(artifact)
	if err != nil {
		return "", err
	}
	own, dir, pass := convKPlace(o.At)
	switch opens := shard.PartDirAt(at, dir, pass); opens {
	case own:
		return "", nil
	case "":
		return "the pass lies in no sprint's directory", nil
	default:
		return "it opens a pass over " + artifact + " in " + opens, nil
	}
}

// convKPlace is the directory a map record lies in, the directory of the pass files above it, and the pass.
func convKPlace(at string) (own, dir string, pass int) {
	own = strings.TrimSuffix(at, "/"+record.PartMapName)
	shards, _ := mergeAdvPlaceSplit(own)
	pass, _ = strconv.Atoi(own[strings.LastIndexByte(own, 'p')+1:])
	return own, strings.TrimSuffix(strings.TrimSuffix(shards, "/"), "/shards"), pass
}

// convKNotOwed says why a pass over a document without a record, invoked after the cutover, owed none all the same: a
// reason word and the sentence, "" when it owed one. o is what its directory says and data the pass file. An error is
// what is there and cannot be looked at.
func (r *convRun) convKNotOwed(o convKOpening, file, artifact string, data []byte) (word, why string, err error) {
	var files []string
	for _, name := range convKOtherArtifacts(convKArtifactWords(data)) {
		other, err := convKFind(r.w, file, name, false)
		if err != nil {
			return "", "", err
		}
		if other == "" {
			continue
		}
		if same, err := r.w.FS.SameFile(other, artifact); err != nil {
			return "", "", err
		} else if !same {
			files = append(files, other)
		}
	}
	if len(files) > 0 {
		return convWhyAmbiguous, "its artifact names more than one file (" + artifact + ", " + strings.Join(files, ", ") + "), and a map record is of one", nil
	}
	at, err := r.convKResolved(artifact)
	if err != nil {
		return "", "", err
	}
	own, dir, pass := convKPlace(o.At)
	series, ok := convKForDirectory(convDir(at), file)
	if !ok {
		return "", "", nil
	}
	// A directory of the artifact's own that holds no record is a record that was lost.
	if _, err := r.w.FS.Stat(own); err == nil || !base.NothingThere(err) {
		return "", "", err
	}
	opened := dir + "/shards/" + convKMapName(series, convBase(file))
	if there, err := mergeAdvPlaceIsDir(r.w, opened); !there || err != nil {
		return "", "", err
	}
	// An opening for a directory leaves no record: one that is there is of a file.
	if _, err := r.w.FS.Lstat(opened + "/" + record.PartMapName); err == nil {
		_, err = r.w.FS.Stat(opened + "/" + record.PartMapName) // a link to nothing is there and cannot be read
		return "", "", err
	} else if !base.NothingThere(err) {
		return "", "", err
	}
	return convWhyNoRecord, "no map record at " + o.At + ": the pass was opened for a directory that holds " + artifact + " (" + opened + " is there), and only `" + shard.PartDirCall(at, dir, pass) + "` would have recorded the file", nil
}

// convKMap is the map record a pass is set against. ok is false when there is none to use: the arm has then
// recorded its finding, or that it could not judge, or fault is its answer, a record that is there and cannot be
// read. who names the pass in what is said; file and data are the pass's path and bytes; path is the file a finding is
// about; review is how convKReopen has the next pass reviewed.
func (r *convRun) convKMap(arm, path, who, file string, data []byte, artifact, kind, review string) (rec record.PartMapRecord, ok bool, fault *base.Result) {
	o := convKOpeningRead(r.w, file, artifact)
	// The fix reads the later passes, so it is made for a finding alone.
	refuse := func(word, saw string) *base.Result {
		why, err := r.convKNoneThere(o, artifact)
		if err != nil {
			return r.convHFault("arm %s: %s: the directory of %s cannot be looked at: %v", arm, who, artifact, err)
		}
		if why != "" {
			r.unjudge(arm, word, who+": "+saw+" `"+shard.PartDirVerb+"` can write none there: "+why+".")
			return nil
		}
		if o.Found == convKAbsent && kind == record.PartMapDocument {
			word, why, err := r.convKNotOwed(o, file, artifact, data)
			if err != nil {
				return r.convHFault("arm %s: %s: whether the pass owes a map record cannot be told: %v", arm, who, err)
			}
			if word != "" {
				r.unjudge(arm, word, who+": "+why+".")
				return nil
			}
		}
		fix, fault := r.convKReopen(artifact, review)
		if fault == nil {
			r.fail(arm, path, who+": "+saw+" Fix: "+fix)
		}
		return fault
	}
	at := ConvBlockField(data, "invoked_at")
	switch o.Found {
	case convKAbsent:
		stamp, state := r.convKStamp(convKCutoverRelease)
		switch {
		case state == convKStampUnread:
			return rec, false, r.k.fault
		case stamp != "" && convKOpened(at, stamp) == convWhyUndated:
			r.unjudge(arm, convWhyUndated, who+": no map record at "+o.At+", and its invoked_at ('"+at+"') is no ISO 8601 UTC time to the second, so it cannot be told whether the pass owes one.")
			return rec, false, nil
		case !convKOwesRecord(at, stamp):
			r.unjudge(arm, convWhyNoRecord, who+": no map record at "+o.At+", and the pass was not invoked after a release that owes it.")
			return rec, false, nil
		}
		return rec, false, refuse(convWhyNoRecord, "no map record at "+o.At+", which `"+shard.PartDirVerb+"` writes when it opens a pass, and the pass was invoked ("+at+") after "+convKCutoverRelease+" was installed ("+stamp+").")
	case convKUnreadable:
		return rec, false, r.convHFault("arm %s: %s: the map record %s cannot be read: %s", arm, who, o.At, o.Why)
	case convKMalformed:
		return rec, false, refuse(convWhyUnreadable, "the map record "+o.At+" is malformed: "+o.Why+".")
	}
	if word, why := convKRecordSkip(o.Record, kind, ConvBlockField(data, "artifact_sha")); word != "" {
		r.unjudge(arm, word, who+": "+why+".")
		return rec, false, nil
	}
	return o.Record, true, nil
}

// convKAsRecorded says whether a pass over a document has a map record and was reviewed as the record answers: a
// serial document by one adversary, a mapped one in shards. fault is what is there and could not be read.
func (r *convRun) convKAsRecorded(file string, data []byte) (is bool, fault *base.Result) {
	doc, err := convKFind(r.w, file, convKFirstArtifact(data), false)
	if err != nil {
		return false, r.convHFault("arm K2: the artifact of %s cannot be looked at: %v", convBase(file), err)
	}
	if doc == "" {
		return false, nil
	}
	o := convKOpeningRead(r.w, file, doc)
	if o.Found == convKUnreadable {
		return false, r.convHFault("arm K2: %s: the map record %s cannot be read: %s", convBase(file), o.At, o.Why)
	}
	if o.Found != convKSound {
		return false, nil
	}
	if word, _ := convKRecordSkip(o.Record, record.PartMapDocument, ConvBlockField(data, "artifact_sha")); word != "" {
		return false, nil
	}
	return convKReviewedAs(o.Record.Answer, ConvBlockField(data, "shard_tool_use_ids")), nil
}
