package gate

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"sort"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// rotateArtifacts is the directory of the state directory that holds the sprints' archives.
const rotateArtifacts = "implementation-artifacts"

// rotateDirs is where a rotation reads and writes, each path as the system resolves it.
type rotateDirs struct {
	State, Live, Dest string
}

// Rotate moves the verdicts of a closed sprint, and the records beside them, out of the live directory into
// that sprint's archive, so that none of them is taken for the live pass of a later sprint. Without --apply it
// says what it would move and changes nothing.
func Rotate(w base.World, args []string) base.Result {
	ask, why := rotateArgs(args)
	if why != "" {
		rotateSay(w.Stderr, why)
		return base.Usage(w, RotateVerb)
	}
	dirs, there, err := rotateResolve(w, &ask)
	if err != nil {
		return base.Refuse(w, "%s: %v", RotateVerb, err)
	}
	if !there {
		rotateSay(w.Stdout, "no '"+base.ShownName(dirs.Live)+"' -- nothing to rotate.")
		return base.Result{}
	}
	names, live, exit := rotateLive(w, dirs.Live)
	if exit != 0 {
		return base.Result{Exit: exit}
	}

	move, stay := rotateSelect(ask, live)
	var failing, passing []rotateSeries
	if ask.Series == "" && ask.Through == "" {
		for _, g := range rotateGroups(stay) {
			if g.Fails && len(move) == 0 {
				failing = append(failing, g)
			} else {
				passing = append(passing, g)
			}
		}
	} else if ask.Series != "" && len(move) > 0 {
		passing = rotateGroups(stay)
	}
	var ranges []rotateRange
	if len(failing)+len(passing) > 0 {
		if ranges, err = rotateRanges(w, dirs.State+"/"+rotateArtifacts); err != nil {
			ask.Unread = oneLine(err.Error())
		}
	}
	if len(failing) > 0 {
		rotateSay(w.Stderr, rotateFailText(ask, dirs.Live, failing, ranges)...)
	} else if left, ok := rotateSurvivor(stay); ok && len(move) > 0 {
		if how := rotateJudge(ask, move, left); how != rotateFree {
			rotateSay(w.Stderr, rotateStrandText(ask, dirs.Live, left, how)...)
			return base.Result{Exit: 1}
		}
	}
	if len(passing) > 0 {
		rotateSay(w.Stderr, rotateWarnText(ask, dirs.Live, passing, ranges)...)
	}
	if len(failing) > 0 {
		return base.Result{Exit: 1}
	}
	if len(move) == 0 {
		what := "names " + ask.archive()
		if ask.Series != "" {
			what = "carries the series id '" + ask.Series + "'"
		} else if ask.Through != "" {
			what = "without a series id is stamped " + ask.Through + " or before"
		}
		rotateSay(w.Stdout, "no verdict under '"+base.ShownName(dirs.Live)+"' "+what+" -- nothing to move.")
		return base.Result{}
	}

	files, exit := rotateFiles(w, dirs.Live, move, rotateSidecars(names, move, stay))
	if exit != 0 {
		return base.Result{Exit: exit}
	}
	if ask.Apply {
		if exit := rotateApply(w, dirs, files); exit != 0 {
			return base.Result{Exit: exit}
		}
	}
	said := []string{fmt.Sprintf("moved %d verdict(s), %d sidecar(s) -- %d file(s) total -- to %s.", len(move), len(files)-len(move), len(files), base.ShownName(dirs.Dest))}
	if !ask.Apply {
		said[0] = fmt.Sprintf("%d verdict(s) and %d sidecar(s) would move to %s:", len(move), len(files)-len(move), base.ShownName(dirs.Dest))
	}
	for _, f := range files {
		said = append(said, "  "+base.ShownName(f))
	}
	if !ask.Apply {
		said = append(said, "  re-run with --apply to write.")
	}
	rotateSay(w.Stdout, said...)
	return base.Result{}
}

// rotateSay prints lines, the first under the verb's name.
func rotateSay(to io.Writer, lines ...string) {
	for i, l := range lines {
		if i == 0 {
			l = RotateVerb + ": " + l
		}
		fmt.Fprintln(to, l)
	}
}

// rotateResolve finds the directories; there is false when there is no live one. A state directory that was
// given is resolved from where the caller stands, and ask names it from then on as the system resolves it.
func rotateResolve(w base.World, ask *rotateAsk) (d rotateDirs, there bool, err error) {
	own := record.AdjudDir(w)
	state, name := filepath.Dir(own), filepath.Base(own)
	if ask.StateDir != "" {
		state = ask.StateDir
	}
	d.State, err = base.PhysicalPath(w.FS, w.Cwd, state)
	if errors.Is(err, fs.ErrNotExist) {
		return rotateDirs{Live: state + "/" + name}, false, nil
	}
	if err != nil {
		return d, false, err
	}
	if ask.StateDir != "" {
		ask.StateDir = d.State
	}
	d.Live = d.State + "/" + name
	st, err := w.FS.Stat(d.Live)
	if errors.Is(err, fs.ErrNotExist) {
		if link, lerr := record.AdjudThere(w, d.Live); lerr != nil || link {
			return d, false, fmt.Errorf("%s: a link that leads nowhere", base.ShownName(d.Live))
		}
		return d, false, nil
	}
	if err != nil {
		return d, false, err
	}
	if !st.IsDir {
		return d, false, fmt.Errorf("%s is not a directory", base.ShownName(d.Live))
	}
	if d.Live, err = base.PhysicalPath(w.FS, w.Cwd, d.Live); err != nil {
		return d, false, err
	}
	d.Dest, err = base.PhysicalNew(w.FS, w.Cwd, d.State+"/"+rotateArtifacts+"/"+ask.archive()+"/"+name)
	return d, true, err
}

// rotateLive reads every verdict of the live directory; names is everything in it. One that does not read as
// a verdict refuses, whatever is selected: it could be the live pass. exit is 1 when its bytes are wrong and 2
// when it could not be read.
func rotateLive(w base.World, dir string) (names []string, live []rotateVerdict, exit int) {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return nil, nil, base.Refuse(w, "%s: %v", RotateVerb, err).Exit
	}
	var bad []string
	for _, n := range names {
		if !rotateIsVerdict(n) {
			continue
		}
		read, err := record.AdjudVerdictRead(w, dir+"/"+n)
		var v rotateVerdict
		why := ""
		switch {
		case errors.Is(err, record.ErrAdjudNotJSON):
			why, exit = record.ErrAdjudNotJSON.Error(), max(exit, 1)
		case errors.Is(err, record.ErrAdjudNotObject):
			why, exit = record.ErrAdjudNotObject.Error(), max(exit, 1)
		case err != nil:
			why, exit = "it cannot be read: "+err.Error(), 2
		default:
			if v, why = rotateRead(read.Stem, read); why != "" {
				exit = max(exit, 1)
			}
		}
		if why != "" {
			bad = append(bad, "  "+base.ShownName(dir+"/"+n)+": "+oneLine(why))
		}
		live = append(live, v)
	}
	if len(bad) > 0 {
		say := append([]string{fmt.Sprintf("REFUSED -- %d file(s) under '%s' do not read as a verdict:", len(bad), base.ShownName(dir))}, bad...)
		rotateSay(w.Stderr, append(say, "  Such a file must not be left as the live pass. Fix or remove it. Nothing written.")...)
	}
	return names, live, exit
}

// rotateFiles is the names to move, every verdict before every sidecar. A directory beside a verdict stays;
// anything else that is not a plain file refuses, for a link could lead nowhere from its new place.
func rotateFiles(w base.World, dir string, move []rotateVerdict, sidecars []string) (files []string, exit int) {
	for _, v := range move {
		files = append(files, v.file())
	}
	sort.Strings(files)
	verdicts := len(files)
	var odd []string
	for i, n := range append(files[:verdicts:verdicts], sidecars...) {
		st, err := w.FS.Lstat(dir + "/" + n)
		switch {
		case err != nil:
			return nil, base.Refuse(w, "%s: %v", RotateVerb, err).Exit
		case st.IsDir:
		case !st.IsRegular:
			odd = append(odd, "    "+base.ShownName(dir+"/"+n))
		case i >= verdicts:
			files = append(files, n)
		}
	}
	if len(odd) > 0 {
		say := append([]string{fmt.Sprintf("REFUSED -- %d file(s) to move are links or no plain files:", len(odd))}, odd...)
		rotateSay(w.Stderr, append(say, "  Put a plain file in place of each, or remove it. Nothing written.")...)
		return nil, 1
	}
	return files, 0
}

// rotateRanges is the archives of the sprints that hold a stamped verdict, by number. They choose a hint and no
// more: an error is for the hint to name, and stops nothing.
func rotateRanges(w base.World, dir string) (out []rotateRange, err error) {
	sprints, err := rotateListed(w, dir)
	if err != nil {
		return nil, err
	}
	for _, s := range sprints {
		n, ok := rotateNumber(s)
		if !ok {
			continue
		}
		if held, err := rotateListed(w, dir+"/"+s); err != nil {
			return nil, err
		} else if !contains(held, filepath.Base(record.AdjudDir(w))) {
			continue
		}
		names, err := rotateListed(w, dir+"/"+s+"/"+filepath.Base(record.AdjudDir(w)))
		if err != nil {
			return nil, err
		}
		r := rotateRange{Name: s, N: n}
		for _, name := range names {
			if !rotateIsVerdict(name) {
				continue
			}
			if at := rotateStamp(record.AdjudVerdictStem(name)); at != "" {
				if r.Min == "" || at < r.Min {
					r.Min = at
				}
				r.Max = max(r.Max, at)
			}
		}
		if r.Min != "" {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].N < out[j].N })
	return out, nil
}

// rotateListed is the names in a directory, none where there is no directory.
func rotateListed(w base.World, dir string) ([]string, error) {
	st, err := w.FS.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsDir {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return w.FS.ReadDir(dir)
}
