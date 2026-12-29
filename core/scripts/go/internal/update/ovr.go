package update

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

const ovrRecord = "override-resolutions"

// ovrStore puts bytes in the project's object store as they are, and returns their blob.
func ovrStore(p Proj, data []byte) (string, error) {
	return ovrID(p.Git(data, "hash-object", "-w", "--no-filters", "--stdin"), "store a version of an override")
}

// ovrID is the one object id a git call printed.
func ovrID(out base.Out, what string) (string, error) {
	id := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || !distIsID(id) {
		return "", fmt.Errorf("git could not %s%s", what, distSaid(out))
	}
	return id, nil
}

// ovrBlob is a blob's bytes.
func ovrBlob(p Proj, id string) ([]byte, error) {
	if !distIsID(id) {
		return nil, fmt.Errorf("%q names no version of an override", id)
	}
	return p.blobs.blob(id, func() ([]byte, error) {
		out := p.Git(nil, "cat-file", "blob", id)
		if out.Err != nil || out.Exit != 0 {
			return nil, fmt.Errorf("a version of an override could not be read%s", distSaid(out))
		}
		return out.Stdout, nil
	})
}

// OvrBefore stores the override's content ahead of a write and returns its blob.
func OvrBefore(p Proj, override string) (blob string, err error) {
	rel, err := projFile(p, override)
	if err != nil {
		return "", err
	}
	return ovrNow(p, rel)
}

func ovrNow(p Proj, rel string) (string, error) {
	data, present, err := p.Read(rel)
	if err != nil {
		return "", err
	}
	if !present {
		return "", fmt.Errorf("%s is not there", base.ShownName(rel))
	}
	return ovrStore(p, data)
}

// ovrCommitted is the blob a file of these bytes gets when it is committed at rel, the project's filters applied.
func ovrCommitted(p Proj, rel, blob string) (string, error) {
	data, err := ovrBlob(p, blob)
	if err != nil {
		return "", err
	}
	return ovrID(p.Git(data, "hash-object", "--stdin", "--path="+rel), "compare an override with HEAD")
}

func ovrIndex(p Proj, rel string) (blob, stamp string, err error) {
	out := p.Git(nil, "--literal-pathspecs", "ls-files", "-s", "--debug", "--", rel)
	if out.Err != nil || out.Exit != 0 {
		return "", "", fmt.Errorf("the index could not be asked for %s%s", base.ShownName(rel), distSaid(out))
	}
	blob, stamp, ok := ovrIndexEntry(string(out.Stdout))
	if !ok {
		return "", "", fmt.Errorf("the index entry of %s could not be read", base.ShownName(rel))
	}
	return blob, stamp, nil
}

// ovrRows is every row of the record, live or not.
func ovrRows(p Proj) (at string, rows []OvrRow, err error) {
	at, text, err := keyRead(p, ovrRecord)
	if err != nil {
		return "", nil, err
	}
	lines, err := keyFields(at, text, 6, 6)
	if err != nil {
		return "", nil, err
	}
	for i, f := range lines {
		switch f[4] {
		case OvrMerged, OvrStamped, OvrRetired, OvrUnsure:
		default:
			return "", nil, fmt.Errorf("line %d of %s holds the state %q", i+1, base.ShownName(at), f[4])
		}
		rows = append(rows, OvrRow{Path: f[0], Ours: f[1], Resolved: f[2], Head: f[3], State: f[4], Index: f[5]})
	}
	return at, rows, nil
}

func ovrHead(p Proj, rel string) (string, error) {
	blob, present, err := p.Head(rel)
	if err == nil && !present {
		blob = "-"
	}
	return blob, err
}

// OvrLive is the rows whose HEAD blob has not moved.
func OvrLive(p Proj) ([]OvrRow, error) {
	_, rows, err := ovrRows(p)
	if err != nil {
		return nil, err
	}
	var live []OvrRow
	for _, r := range rows {
		head, err := ovrHead(p, r.Path)
		if err != nil {
			return nil, err
		}
		if head == r.Head {
			live = append(live, r)
		}
	}
	return live, nil
}

// OvrMerge3 merges three blobs and stores the result; with a conflict nothing is stored. With ours a file, base what a
// pull made of it and theirs what it was before, that is the file with the pull's change taken out.
func OvrMerge3(p Proj, ours, base3, theirs string) (blob string, conflict bool, err error) {
	var sides [3][]byte
	for i, id := range []string{ours, base3, theirs} {
		if sides[i], err = ovrBlob(p, id); err != nil {
			return "", false, err
		}
	}
	text, conflict, err := OvrMergeText(p, sides[0], sides[1], sides[2], [3]string{})
	if err != nil || conflict {
		return "", conflict, err
	}
	blob, err = ovrStore(p, text)
	return blob, false, err
}

// OvrMergeText merges three texts. With a conflict the text holds git's marks, which carry the labels of ours, base and
// theirs.
func OvrMergeText(p Proj, ours, base3, theirs []byte, labels [3]string) (text []byte, conflict bool, err error) {
	dir, err := keyDir(p)
	if err != nil {
		return nil, false, err
	}
	if err := p.w.FS.Mkdir(dir, 0o755); err != nil {
		return nil, false, err
	}
	var names []string
	defer func() {
		for _, n := range names {
			err = errors.Join(err, p.w.FS.Remove(n))
		}
	}()
	args := []string{"merge-file", "-p"}
	for i, data := range [][]byte{ours, base3, theirs} {
		n := dir + "/merge." + strconv.Itoa(p.w.Pid) + "." + strconv.Itoa(i)
		if err := p.w.FS.WriteFile(n, data, 0o600); err != nil {
			return nil, false, err
		}
		names = append(names, n)
		args = append(args, "-L", labels[i])
	}
	out := p.Git(nil, append(args, names...)...)
	if out.Err != nil || out.Exit < 0 || out.Exit > 127 { // up to there it is the number of conflicts
		return nil, false, fmt.Errorf("three versions of an override could not be merged%s", distSaid(out))
	}
	return out.Stdout, out.Exit > 0, nil
}

// OvrRestored says whether git wrote the override again after the write in r, as `git checkout` of it does, with
// HEAD's version still in the index.
func OvrRestored(p Proj, r OvrRow) (bool, error) {
	if r.Index == "-" {
		return false, nil
	}
	blob, stamp, err := ovrIndex(p, r.Path)
	return err == nil && blob == r.Head && stamp != r.Index, err
}

// OvrUnstamped says whether now is the file with the recorded stamp taken out again.
func OvrUnstamped(p Proj, now, ours, resolved string) (bool, error) {
	var sha [3]string
	for i, id := range []string{now, ours, resolved} {
		body, err := ovrBlob(p, id)
		if err != nil {
			return false, err
		}
		sha[i] = ovrBaseSHA(body)
	}
	return sha[0] == sha[1] && sha[0] != sha[2], nil
}

// OvrRecord writes the row of a write that has been made. Before is what OvrBefore returned ahead of it. A version
// of the prior row that is gone makes the new row unsure; anything else that fails, a before that is gone too, is an error, the record
// unchanged.
func OvrRecord(p Proj, kind OvrKind, override, before string) error {
	if kind < OvrMerge || kind > OvrRetire {
		return fmt.Errorf("%d is no kind of write", kind)
	}
	rel, err := projFile(p, override)
	if err != nil {
		return err
	}
	unlock, err := keyHold(p, "override")
	if err != nil {
		return err
	}
	defer unlock()
	at, rows, err := ovrRows(p)
	if err != nil {
		return err
	}
	f := ovrFacts{kind: kind, before: before}
	head, err := ovrHead(p, rel)
	if err != nil {
		return err
	}
	// The row may name it as the operator's side, and this opening may have read it before it went.
	if there, err := pullBlobsThere(p, before); err != nil {
		return err
	} else if !there {
		return errors.New("a version of an override could not be read: the one ahead of the write is gone")
	}
	committed, err := ovrCommitted(p, rel, before)
	if err != nil {
		return err
	}
	f.untouched = committed == head
	var text strings.Builder
	for i, r := range rows {
		if r.Path != rel {
			line, err := keyLine(r.Path, r.Ours, r.Resolved, r.Head, r.State, r.Index)
			if err != nil {
				return err
			}
			text.WriteString(line)
		} else if r.Head == head {
			f.prior = &rows[i]
		}
	}
	entry, stamp, err := ovrIndex(p, rel)
	if err != nil {
		return err
	}
	f.staged = entry != head && entry != committed && entry != "-"
	if q := f.prior; q != nil && !f.untouched {
		// A side that is not known, or a version that is gone, leaves the change in doubt. Git is asked whether they are there: a
		// version that this opening has read may be gone since, and the row would name it.
		if there, err := pullBlobsThere(p, q.Resolved, q.Ours); err == nil && there {
			if without, conflict, err := OvrMerge3(p, before, q.Resolved, q.Ours); err == nil {
				f.without, f.conflict = without, conflict
			}
		}
		if f.without != "" {
			form, err := ovrCommitted(p, rel, f.without)
			if err != nil {
				return err
			}
			f.isHead = form == head
		}
		if f.conflict {
			back, err := OvrUnstamped(p, before, q.Ours, q.Resolved)
			f.unstamped = err == nil && back
			if f.restored, err = OvrRestored(p, *q); err != nil {
				return err
			}
		}
	}
	row := OvrRow{Path: rel, Resolved: "-", Head: head, Index: stamp}
	row.Ours, row.State = ovrNext(f)
	if kind != OvrRetire {
		if row.Resolved, err = ovrNow(p, rel); err != nil {
			return err
		}
	}
	if kind != OvrMerge && f.prior != nil {
		row.Index = f.prior.Index
	}
	line, err := keyLine(row.Path, row.Ours, row.Resolved, row.Head, row.State, row.Index)
	if err != nil {
		return err
	}
	return p.w.FS.WriteFile(at, []byte(text.String()+line), 0o644)
}
