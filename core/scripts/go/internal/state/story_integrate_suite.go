package state

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync/atomic"
	"time"

	"ai-dlc/internal/base"
)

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

// suite runs the suite once and writes its summary. The suite writes both its streams into
// the log itself, in their order, and the log is judged as it stands when the suite has ended: what a child it
// left running prints later is no part of the answer. It has a group of its own on a terminal too, so that a signal
// to this process leaves nothing of that group running; a question it asks there fails at once. Its one limit is on how long it writes
// nothing: one whose output goes on reaching the log is never ended, and one that is leaves nothing of its group either. The full log is
// kept, outside the tree, only where the summary cannot say what happened.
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
	r.w.AtExit(func(w base.World) { remove(w) })               // a signal ends the run without the line above
	if err := r.w.FS.WriteFile(path, nil, 0o644); err != nil { // the file is there before the suite starts
		return fmt.Errorf("the suite's log cannot be written: %w", err)
	}
	fmt.Fprintf(r.w.Stderr, "%s: the suite is running and writes to %s; it is ended when nothing reaches that log for at least %d seconds (%s)\n", StoryIntegrateVerb, base.ShownName(path), r.silence, StoryIntegrateSilenceEnv)
	out := r.w.Run(base.Cmd{Dir: r.top, Argv: []string{"bash", "-c", r.a.Suite}, OutputFile: path, Group: base.GroupShared, OwnGroup: true, Idle: time.Duration(r.silence) * time.Second})
	silent := errors.Is(out.Err, base.ErrIdle)
	if out.Err != nil && !silent {
		return fmt.Errorf("the suite did not run: %w", out.Err)
	}
	text, err := r.w.FS.ReadFile(path)
	if err != nil {
		return fmt.Errorf("the suite's log cannot be read: %w", err)
	}
	s := storyIntegrateReadSuite(out.Exit, string(text))
	if silent {
		s.Silent = r.silence
	}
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
