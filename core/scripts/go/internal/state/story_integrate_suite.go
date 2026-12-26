package state

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// storyIntegrateLog writes a running suite's output to its log as it comes. One log takes both streams, so
// their order is kept.
type storyIntegrateLog struct {
	fsys base.FS
	path string
	err  error // the first write that failed
}

func (l *storyIntegrateLog) Write(p []byte) (int, error) {
	if l.err == nil {
		l.err = l.fsys.Append(l.path, p, 0o644)
	}
	return len(p), nil // the suite runs to its own end; the failed log is reported after it
}

// unfinished has an earlier run's summary say that the suite has not finished, when this run ends before it comes
// to the suite. Nothing is written while the run goes on: the file can be one a merge changes, or adds. It is
// called before the merges give their own undoing to AtExit, so that it writes after that has put the tree back.
func (r *storyIntegrateRun) unfinished() error {
	if r.a.Suite == "" {
		return nil
	}
	r.w.AtExit(func(w base.World) {
		if r.opened.Load() {
			return
		}
		st, there, err := storyIntegrateThere(w.FS.Stat, r.at(r.a.Summary))
		if err == nil && (!there || !st.IsRegular) {
			return // no earlier run's
		}
		if err == nil {
			err = r.writeSummary(w.FS, storyIntegrateSuiteOpen)
		}
		if err != nil {
			fmt.Fprintf(w.Stderr, "%s: --suite-summary %s holds an earlier run's answer: %v\n", StoryIntegrateVerb, base.ShownName(r.a.Summary), base.ShownName(err.Error()))
		}
	})
	return nil
}

// suite runs the suite once, with no time limit, and writes its summary. The full log is kept, outside the
// tree, only where the summary cannot say what happened.
func (r *storyIntegrateRun) suite() error {
	if r.a.Suite == "" {
		return nil
	}
	// An earlier run's summary must not be read as this run's when the suite does not come to its end.
	if err := r.writeSummary(r.w.FS, storyIntegrateSuiteOpen); err != nil {
		return fmt.Errorf("the suite's summary cannot be written: %w", err)
	}
	r.opened.Store(true)
	path, err := r.logPath()
	if err != nil {
		return err
	}
	var keep atomic.Bool
	remove := func(w base.World) {
		if keep.Load() {
			return
		}
		if err := w.FS.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(w.Stderr, "%s: the suite's log was not taken away: %v\n", StoryIntegrateVerb, base.ShownName(err.Error()))
		}
	}
	defer remove(r.w)
	r.w.AtExit(func(w base.World) { remove(w) }) // a signal ends the run without the line above
	log := &storyIntegrateLog{fsys: r.w.FS, path: path}
	if log.Write(nil); log.err != nil { // the file is there before the suite starts
		return fmt.Errorf("the suite's log cannot be written: %w", log.err)
	}
	out := r.w.Run(base.Cmd{Dir: r.top, Argv: []string{"bash", "-c", r.a.Suite}, Stdout: log, Stderr: log})
	if out.Err != nil {
		return fmt.Errorf("the suite did not run: %w", out.Err)
	}
	if log.err != nil {
		return fmt.Errorf("the suite's log cannot be written: %w", log.err)
	}
	text, err := r.w.FS.ReadFile(path)
	if err != nil {
		return err
	}
	s := storyIntegrateReadSuite(out.Exit, string(text))
	keep.Store(s.keepLog())
	if err := r.writeSummary(r.w.FS, s.summary(base.ShownName(path))); err != nil {
		return fmt.Errorf("the suite's summary cannot be written: %w", err)
	}
	r.note(StoryIntegrateSuiteSummary + " " + base.ShownName(r.a.Summary))
	if line := s.finding(); line != "" {
		r.finding(line)
	}
	return nil
}

// logPath is a log's path no earlier log has, in the git directory; its directory is made.
func (r *storyIntegrateRun) logPath() (string, error) {
	gitDir, err := r.must("rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return "", err
	}
	dir := strings.TrimSuffix(gitDir, "\n") + "/ai-dlc"
	if err := r.w.FS.Mkdir(dir, 0o755); err != nil {
		return "", err
	}
	now := r.w.Now()
	for try := 1; ; try++ {
		path := dir + "/" + storyIntegrateLogName(now, try)
		if _, err := r.w.FS.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			return path, nil
		} else if err != nil {
			return "", err
		}
	}
}

// writeSummary writes the summary file whole, through a link to the file it leads to.
func (r *storyIntegrateRun) writeSummary(fsys base.FS, text string) error {
	given := r.at(r.a.Summary)
	if err := fsys.Mkdir(given[:strings.LastIndexByte(given, '/')+1], 0o755); err != nil {
		return err
	}
	path, err := base.PhysicalPath(fsys, r.top, given)
	if err != nil {
		return err
	}
	mode := uint32(0o644)
	st, there, err := storyIntegrateThere(fsys.Stat, path)
	if err != nil {
		return err
	}
	if there {
		if !st.IsRegular {
			return fmt.Errorf("%s is not a plain file", base.ShownName(r.a.Summary))
		}
		mode = st.Mode & 0o777
	}
	return fsys.WriteFile(path, []byte(text), mode)
}
