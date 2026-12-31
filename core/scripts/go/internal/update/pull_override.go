package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// pullOverridesRead is the sidecar's rows, none when there is no sidecar or it belongs to another snapshot.
func pullOverridesRead(w base.World, gitDir string, snap pullSnapshot) ([]pullOverride, error) {
	path := pullRunsFile(gitDir, "dirty-snapshot.overrides")
	text, there, err := pullReadThere(w, path)
	if err != nil || !there {
		return nil, err
	}
	r, err := pullOverridesParse(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	if r.Theirs != snap.Theirs || r.Run != snap.Run {
		return nil, nil
	}
	return r.Rows, nil
}

// pullOverridden is what becomes of the overrides resolved for this pull. Take and Hold go into pullSelectIn, Take
// joining Keep.
type pullOverridden struct {
	Take map[string]bool
	Hold map[string]bool   // never committed, whatever else names it
	Base map[string]string // for a left one taken after all: the operator's side, a blob, which is the merge base
	Late []pullOverride    // those the sidecar does not judge and a note names
	Live []OvrRow
	Side []pullOverride // as given
}

// pullOverrides judges them. side is pullOverridesRead's answer.
func pullOverrides(p Proj, snap pullSnapshot, side []pullOverride, now []pullStatusRow) (pullOverridden, error) {
	out := pullOverridden{Take: map[string]bool{}, Hold: map[string]bool{}, Base: map[string]string{}, Side: side}
	var err error
	if out.Live, err = OvrLive(p); err != nil {
		return pullOverridden{}, err
	}
	for _, c := range pullOverrideCases(snap.Rows, side, now, out.Live) {
		f, without, err := pullOverrideLook(p, c)
		if err != nil {
			return pullOverridden{}, fmt.Errorf("%s: %w", base.ShownName(c.Path), err)
		}
		take, based := pullOverrideTakes(c, f)
		if take {
			out.Take[c.Path] = true
		} else {
			out.Hold[c.Path] = true
		}
		if based {
			out.Base[c.Path] = without
		}
		// One that could not be judged is named too: nothing says its change is not in the file.
		if c.Side == "-" && (take || c.State == OvrUnsure || f.How == pullMergeNone) {
			out.Late = append(out.Late, pullOverride{Path: c.Path, State: pullLate, Head: c.Head})
		}
	}
	return out, nil
}

// pullOverrideLook reads a case's facts, and gives the blob of the file with the recorded change taken out.
func pullOverrideLook(p Proj, c pullOverrideCase) (f pullOverrideFacts, without string, err error) {
	info, there, err := p.Lstat(c.Path)
	if err != nil {
		return f, "", err
	}
	f.Gone = !there
	if c.State != OvrStamped || c.Head == "-" || c.Ours == "?" || !there || !info.IsRegular {
		return f, "", nil
	}
	data, there, err := p.Read(c.Path)
	if err != nil || !there {
		return f, "", err
	}
	now, err := ovrStore(p, data)
	if err != nil {
		return f, "", err
	}
	have, err := pullBlobsThere(p, c.Resolved, c.Ours)
	if err != nil || !have {
		return f, "", err
	}
	if without, f.How, err = pullMerge3(p, now, c.Resolved, c.Ours); err != nil {
		return f, "", err
	}
	f.InFile = f.How == pullMergeClean && without != now
	if f.How == pullMergeConflict && c.Side != pullLeft {
		f.Unstamped, err = OvrUnstamped(p, now, c.Ours, c.Resolved)
	}
	return f, without, err
}

// pullOverrideNotes makes the notes on overrides. It is called ahead of the commit, after pullMerge.
func pullOverrideNotes(p Proj, in pullOverrideNotesIn) (pullOverrideNoted, error) {
	lines := pullOverrideLines(in)
	for i := range lines {
		l := &lines[i]
		var err error
		switch l.From {
		case "worktree":
			l.Blob, err = pullWorkBlob(p, l.Path)
		case "head":
			l.Blob, err = ovrHead(p, l.Path)
		}
		if err != nil {
			return pullOverrideNoted{}, err
		}
	}
	return pullOverrideSay(lines, in), nil
}

// pullWorkBlob is the blob a commit of what is at rel would hold, "-" when nothing is there.
func pullWorkBlob(p Proj, rel string) (string, error) {
	info, there, err := p.Lstat(rel)
	if err != nil {
		return "", err
	}
	if !there {
		return "-", nil
	}
	if info.IsLink {
		to, err := p.w.FS.Readlink(p.root + "/" + rel)
		return projBlobID([]byte(to)), err
	}
	data, there, err := p.Read(rel)
	if err != nil || !there {
		return "-", err
	}
	return pullFormBlob(p, rel, data, false)
}

// pullFormBlob is the blob of these bytes in the repository's form, the attributes of rel applied; store keeps it.
func pullFormBlob(p Proj, rel string, data []byte, store bool) (string, error) {
	args := []string{"hash-object", "--stdin", "--path=" + rel}
	if store {
		args = append(args, "-w")
	}
	return ovrID(p.Git(data, args...), "put "+base.ShownName(rel)+" in the repository's form")
}

// pullBlobsThere says whether the project still holds every one of these as a file's content.
func pullBlobsThere(p Proj, ids ...string) (bool, error) {
	for _, id := range ids {
		if !pullIsID(id) {
			return false, nil
		}
	}
	out := p.Git([]byte(strings.Join(ids, "\n")+"\n"), "cat-file", "--batch-check=%(objecttype)")
	lines := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
	if out.Err != nil || out.Exit != 0 || len(lines) != len(ids) {
		return false, fmt.Errorf("the project's objects could not be asked for%s", distSaid(out))
	}
	for _, l := range lines {
		if l != "blob" {
			return false, nil
		}
	}
	return true, nil
}
