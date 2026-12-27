package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The record of the region first verified, under the project's own git directory, and the driver's mark beside it.

const (
	reportRecordName = "ai-dlc-approved-region"
	reportMarkName   = reportRecordName + ".pull"
)

// ReportRecordRead reads the record of the project at w.Root. found is false when there is none. A record that
// cannot be read or parsed is an error that names the file, never "none". The caller compares the commits with
// its own.
func ReportRecordRead(w base.World) (rec ReportRecord, found bool, err error) {
	p, err := ProjOpen(w, w.Root)
	if err != nil {
		return ReportRecord{}, false, err
	}
	dir, top, err := reportRecordDir(w, p)
	if err != nil || !top {
		return ReportRecord{}, false, err
	}
	return reportRecordAt(w, p, dir)
}

// reportRecordDir is the git directory of the project's own worktree. top is false when the project is not the
// top of a repository: a record there would be some other project's. A caller whose GIT_DIR is not the project's is refused.
func reportRecordDir(w base.World, p Proj) (dir string, top bool, err error) {
	if dir, err = p.OwnGit(); err != nil {
		return "", false, err
	}
	out := p.Git(nil, "rev-parse", "--show-toplevel")
	if out.Err != nil || out.Exit != 0 {
		return "", false, fmt.Errorf("git does not say where the repository of %s begins%s", base.ShownName(p.Root()), distSaid(out))
	}
	same, err := w.FS.SameFile(strings.TrimSuffix(string(out.Stdout), "\n"), p.Root())
	if err != nil || !same {
		return "", false, err
	}
	return dir, true, nil
}

func reportRecordAt(w base.World, p Proj, dir string) (rec ReportRecord, found bool, err error) {
	at := dir + "/" + reportRecordName
	data, there, err := reportOwnFile(w, at)
	if err != nil || !there {
		return ReportRecord{}, false, err
	}
	if rec, err = reportRecordParse(string(data)); err != nil {
		return ReportRecord{}, false, fmt.Errorf("%s: %w", base.ShownName(at), err)
	}
	mark, there, err := reportOwnFile(w, dir+"/"+reportMarkName)
	if err != nil {
		return ReportRecord{}, false, err
	}
	if there {
		want, err := reportMark(p, rec, data)
		if err != nil {
			return ReportRecord{}, false, err
		}
		rec.ByDriver = string(mark) == want
	}
	return rec, true, nil
}

func reportOwnFile(w base.World, at string) (data []byte, there bool, err error) {
	data, err = w.FS.ReadFile(at)
	if err == nil {
		return data, true, nil
	}
	if _, is := w.FS.Lstat(at); base.NothingThere(is) {
		return nil, false, nil
	}
	return nil, false, fmt.Errorf("%s cannot be read: %w", base.ShownName(at), err)
}

// reportMark is what the driver leaves beside a record it wrote: the refs, and the record's own blob id.
func reportMark(p Proj, r ReportRecord, text []byte) (string, error) {
	out := p.Git(text, "hash-object", "--stdin")
	id := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || !reportCommit(id) {
		return "", fmt.Errorf("git gave no id for the record of the approved region (exit %d)", out.Exit)
	}
	return "apply " + r.BaseCommit + " " + r.TheirsCommit + " " + id + "\n", nil
}

// reportRecordKeep writes the record of a region that was just found current, unless one for the same commits
// stands; the driver's first render also replaces one the driver did not write. It asks again what stands: another run
// may have recorded its region while this one rendered. An empty answer with an error: that record cannot be read.
func reportRecordKeep(w base.World, p Proj, dir string, now ReportRecord, driver bool) (string, error) {
	old, had, err := reportRecordAt(w, p, dir)
	if err != nil {
		return "", err
	}
	if had && old.BaseCommit == now.BaseCommit && old.TheirsCommit == now.TheirsCommit && (old.ByDriver || !driver) {
		return ReportRecordKept, nil
	}
	text := []byte(reportRecordText(now))
	if err := w.FS.WriteFile(dir+"/"+reportRecordName, text, 0o600); err != nil {
		return ReportRecordWriteFailed, err
	}
	if !driver {
		return ReportRecordWritten, nil
	}
	mark, err := reportMark(p, now, text)
	if err == nil {
		err = w.FS.WriteFile(dir+"/"+reportMarkName, []byte(mark), 0o600)
	}
	if err != nil {
		return ReportRecordWriteFailed, err
	}
	return ReportRecordWritten, nil
}
