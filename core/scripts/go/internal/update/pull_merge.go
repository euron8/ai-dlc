package update

import (
	"bytes"
	"fmt"

	"ai-dlc/internal/base"
)

// pullMerge takes the pull's change out of each selected file that the operator had edited before the pull. It writes
// nothing but objects.
func pullMerge(p Proj, in pullMergeIn) (pullMerged, error) {
	out := pullMerged{Same: map[string]bool{}}
	for h := range in.Overrides.Hold {
		out.Same[h] = true
	}
	head, err := pullTree(p, "HEAD")
	if err != nil {
		return pullMerged{}, err
	}
	whole := pullSet(in.Whole)
	for _, c := range pullMergeCases(in, head) {
		e, why, err := pullMergeOne(p, c, head[c.Path], in.Overrides.Take[c.Path])
		switch {
		case err != nil:
			return pullMerged{}, fmt.Errorf("%s: %w", base.ShownName(c.Path), err)
		case why != "" && whole[c.Path]:
			out.Notes = append(out.Notes, pullWholeNote(c.Path))
		case why != "":
			out.Refused = append(out.Refused, pullApartNot{c.Path, why})
		case e.Mode != "":
			out.Entries = append(out.Entries, e)
			if e == head[c.Path] {
				out.Same[c.Path] = true
			}
		}
	}
	return out, nil
}

// pullMergeOne is what the commit holds of one file. No entry and no why: the file is the pull's, whole.
func pullMergeOne(p Proj, c pullMergeCase, head pullEntry, retired bool) (e pullEntry, why string, err error) {
	info, there, err := p.Lstat(c.Path)
	if err != nil {
		return e, "", err
	}
	var data []byte
	known := false
	if there && info.IsRegular && !c.Paired {
		if data, there, err = p.Read(c.Path); err != nil {
			return e, "", err
		}
		if known, err = pullBlobsThere(p, c.Before); err != nil {
			return e, "", err
		}
	}
	act, why := pullMergeFirst(c, there, info.IsRegular, retired, known, projBlobID(data) != c.Before)
	switch act {
	case pullActNothing:
		return head, "", nil
	case pullActWhole, pullActRefuse:
		return e, why, nil
	}
	was, err := ovrBlob(p, c.Before)
	if err != nil {
		return e, "", err
	}
	mine, err := pullFormBlob(p, c.Path, was, true)
	if err != nil {
		return e, "", err
	}
	theirs, err := pullFormBlob(p, c.Path, data, true)
	if err != nil {
		return e, "", err
	}
	blob, how, err := pullMerge3(p, head.Blob, mine, theirs)
	if err != nil {
		return e, "", err
	}
	// The mode is HEAD's: nothing recorded what it was before the pull. HEAD's link takes no text.
	if how != pullMergeClean || (blob != head.Blob && !head.plain()) {
		return e, "overlap", nil
	}
	return pullEntry{Path: c.Path, Mode: head.Mode, Blob: blob}, "", nil
}

// pullMerge3 puts the change from base3 to theirs on ours, and stores the result. All three must be there.
func pullMerge3(p Proj, ours, base3, theirs string) (blob string, how pullMergeHow, err error) {
	for _, id := range []string{ours, base3, theirs} {
		data, err := ovrBlob(p, id)
		if err != nil {
			return "", pullMergeNone, err
		}
		if bytes.IndexByte(data, 0) >= 0 {
			return "", pullMergeBinary, nil
		}
	}
	blob, conflict, err := OvrMerge3(p, ours, base3, theirs)
	switch {
	case err != nil:
		return "", pullMergeNone, err
	case conflict:
		return "", pullMergeConflict, nil
	}
	return blob, pullMergeClean, nil
}

// pullTree is every file of a commit.
func pullTree(p Proj, ref string) (map[string]pullEntry, error) {
	out := p.Git(nil, "ls-tree", "-r", "-z", "--full-tree", ref)
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("the project's files at %s could not be listed%s", ref, distSaid(out))
	}
	at, _, err := pullEntries(out.Stdout, true)
	if err != nil {
		return nil, fmt.Errorf("the list of the project's files at %s: %w", ref, err)
	}
	return at, nil
}
