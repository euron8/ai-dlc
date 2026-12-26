package round

import (
	"errors"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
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

// convKMap is the map record a pass is set against. ok is false when there is none to use: the arm has then
// recorded its finding, or that it could not judge, or fault is its answer, a record that is there and cannot be
// read. who names the pass in what is said; file, at and sha are the
// pass's path, invoked_at and artifact_sha; path is the file a finding is about; fix is what clears a finding about
// the record.
func (r *convRun) convKMap(arm, path, who, file, at, sha, artifact, kind, fix string) (rec record.PartMapRecord, ok bool, fault *base.Result) {
	o := convKOpeningRead(r.w, file, artifact)
	switch o.Found {
	case convKAbsent:
		stamp, state := r.convKStamp(convKCutoverRelease)
		if state == convKStampUnread {
			return rec, false, r.k.fault
		}
		if convKOwesRecord(at, stamp) {
			r.fail(arm, path, who+": pass opened without the pass-directory call: "+o.At+" is not there, and the pass was invoked ("+at+") after "+convKCutoverRelease+" was installed ("+stamp+"). Fix: "+fix)
		} else {
			r.unjudge(arm, convWhyNoRecord, who+": "+o.At+" is not there, and the pass was not invoked after a release that owes it.")
		}
		return rec, false, nil
	case convKUnreadable:
		return rec, false, r.convHFault("arm %s: %s: the map record %s cannot be read: %s", arm, who, o.At, o.Why)
	case convKMalformed:
		r.fail(arm, path, who+": the map record "+o.At+" is malformed: "+o.Why+". Fix: "+fix)
		return rec, false, nil
	}
	if word, why := convKRecordSkip(o.Record, kind, sha); word != "" {
		r.unjudge(arm, word, who+": "+why+".")
		return rec, false, nil
	}
	return o.Record, true, nil
}
