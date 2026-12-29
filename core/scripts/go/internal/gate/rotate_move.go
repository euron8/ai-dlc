package gate

import (
	"fmt"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Every file is moved by a command, never by a direct write: a command begun before a signal has ended when
// the exit functions run, and none begins after it. So the restore finds every file at rest.

// rotateStep is one file's move.
type rotateStep struct {
	Name, From, To string
	InGit          bool // the directory is in a git work tree
	Tracked        bool // git's index names it: git moves it. Asked directly before the move
}

// rotateJournal is the moves a run set out to make, kept so that they can be undone. The verb writes it and
// the exit function reads it; the lock is held for that alone, never across a move.
type rotateJournal struct {
	mu            sync.Mutex
	steps         []rotateStep
	stopped, over bool // the exit function has begun; nothing is left to undo
}

// intend notes a move before it is made; false when the exit function has begun, and then it is not made.
func (j *rotateJournal) intend(s rotateStep) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.stopped {
		j.steps = append(j.steps, s)
	}
	return !j.stopped
}

// end says that nothing is left to undo; false when the exit function has begun.
func (j *rotateJournal) end() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.over = !j.stopped
	return j.over
}

// stop begins the exit function and gives it the moves to undo.
func (j *rotateJournal) stop() []rotateStep {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.stopped = true
	if j.over {
		return nil
	}
	return j.steps
}

// rotateGit runs git in dir. An exit that is not among ok is an error.
func rotateGit(w base.World, dir string, stdin []byte, ok []int, args ...string) (base.Out, error) {
	out := w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Stdin: stdin, Env: []string{"LC_ALL=C"}, Unset: base.GitVars()})
	if out.Err != nil {
		return out, fmt.Errorf("git %s: %w", args[0], out.Err)
	}
	for _, code := range ok {
		if out.Exit == code {
			return out, nil
		}
	}
	return out, fmt.Errorf("git %s: exit %d: %s", args[0], out.Exit, trimBlanks(oneLine(string(out.Stderr))))
}

// inOwnRepo says whether dir is in a git work tree. A repository git cannot use is an error, and so is a caller
// whose GIT_DIR names another one.
func inOwnRepo(w base.World, dir string) (bool, error) {
	out, err := rotateGit(w, dir, nil, []int{0}, "rev-parse", "--is-inside-work-tree")
	if err != nil && record.NoRepository(w, dir, out) {
		return false, nil
	}
	if err == nil && string(out.Stdout) != "true\n" {
		err = fmt.Errorf("%s is inside a repository and in no work tree", base.ShownName(dir))
	}
	if err == nil {
		_, err = base.OwnGitDir(w, dir)
	}
	return err == nil, err
}

// rotateTracked says whether the index names the file.
func rotateTracked(w base.World, dir, path string) (bool, error) {
	out, err := rotateGit(w, dir, nil, []int{0}, "ls-files", "-z", "--", ":(literal)"+path)
	return len(out.Stdout) > 0, err
}

// rotateIgnored is those of the paths that git ignores.
func rotateIgnored(w base.World, dir string, paths []string) ([]string, error) {
	out, err := rotateGit(w, dir, []byte(strings.Join(paths, "\x00")+"\x00"), []int{0, 1}, "check-ignore", "-z", "--stdin")
	if err != nil || len(out.Stdout) == 0 {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(out.Stdout), "\x00"), "\x00"), nil
}

// rotatePlan is the steps of a rotation, with everything that refuses it looked at first; why says what does.
func rotatePlan(w base.World, d rotateDirs, files []string) (steps []rotateStep, why []string, err error) {
	inGit, err := inOwnRepo(w, d.Live)
	if err != nil {
		return nil, nil, err
	}
	asked := []string{d.Dest}
	var taken []string
	for _, f := range files {
		s := rotateStep{Name: f, From: d.Live + "/" + f, To: d.Dest + "/" + f, InGit: inGit}
		there, err := record.AdjudThere(w, s.To)
		if err != nil {
			return nil, nil, err
		}
		if there {
			taken = append(taken, "    "+base.ShownName(s.To))
		}
		steps, asked = append(steps, s), append(asked, s.To)
	}
	if inGit {
		ignored, err := rotateIgnored(w, d.Live, asked)
		if err != nil {
			return nil, nil, err
		}
		if len(ignored) > 0 {
			why = append(why, "REFUSED -- the destination is git-ignored:")
			for _, p := range ignored {
				why = append(why, "    "+base.ShownName(p))
			}
			return nil, append(why, "  Un-ignore it, or pass --state-dir with a directory git tracks. Nothing written."), nil
		}
	}
	if len(taken) > 0 {
		why = append([]string{fmt.Sprintf("REFUSED -- %d destination file(s) already exist and would be overwritten:", len(taken))}, taken...)
		return nil, append(why, "  Compare each with its namesake under '"+base.ShownName(d.Live)+"', remove the one that is not the record to",
			"  keep, then re-run. Nothing written."), nil
	}
	return steps, nil, nil
}

// rotateApply moves the files, in the order given, or none of them.
func rotateApply(w base.World, d rotateDirs, files []string) (exit int) {
	steps, why, err := rotatePlan(w, d, files)
	if err != nil {
		return base.Refuse(w, "%s: %v. Nothing written.", RotateVerb, err).Exit
	}
	if why != nil {
		rotateSay(w.Stderr, why...)
		return 1
	}
	j := &rotateJournal{}
	w.AtExit(func(x base.World) {
		if undo := j.stop(); len(undo) > 0 {
			rotateUndone(x, d, "stopped before its end", rotateRestore(x, d.Live, undo))
		}
	})
	for i, s := range steps {
		// Asked for each file directly before its move: the move before it wrote the index, and another process can.
		var err error
		if s.InGit {
			s.Tracked, err = rotateTracked(w, d.Live, s.From)
		}
		if i == 0 {
			if err == nil {
				err = w.FS.Mkdir(d.Dest, 0o755)
			}
			if err != nil {
				return base.Refuse(w, "%s: %v. Nothing written.", RotateVerb, err).Exit
			}
		}
		if err != nil { // git gave no answer: no verdict on the file
			rotateUndone(w, d, "whether git tracks '"+base.ShownName(s.Name)+"' is not known: "+oneLine(err.Error()), rotateRestore(w, d.Live, j.steps))
			j.end()
			return 2
		}
		there, err := record.AdjudThere(w, s.To)
		if err == nil && there {
			err = fmt.Errorf("%s has come to be there", base.ShownName(s.To))
		}
		if err == nil {
			if !j.intend(s) {
				return 2 // a signal came: its side undoes the moves and ends the process
			}
			err = rotateMove(w, d.Live, s, s.Tracked)
		}
		if err != nil {
			rotateUndone(w, d, "'"+base.ShownName(s.Name)+"' did not move: "+oneLine(err.Error()), rotateRestore(w, d.Live, j.steps))
			j.end()
			return 1
		}
	}
	if !j.end() {
		return 2
	}
	return 0
}

// rotateMove makes one move and looks at what came of it.
func rotateMove(w base.World, dir string, s rotateStep, byGit bool) error {
	before, err := w.FS.Lstat(s.From)
	if err != nil {
		return err
	}
	if byGit {
		_, err = rotateGit(w, dir, nil, []int{0}, "mv", "--", s.From, s.To)
	} else if out := w.Run(base.Cmd{Dir: dir, Argv: []string{"mv", "-n", "--", s.From, s.To}}); out.Err != nil {
		err = out.Err
	} else if out.Exit != 0 {
		err = fmt.Errorf("mv: exit %d: %s", out.Exit, trimBlanks(string(out.Stderr)))
	}
	if err != nil {
		return err
	}
	if there, err := record.AdjudThere(w, s.From); err != nil {
		return err
	} else if there {
		return fmt.Errorf("%s is still there", base.ShownName(s.From))
	}
	after, err := w.FS.Lstat(s.To)
	if err != nil {
		return err
	}
	if !after.IsRegular || after.Size != before.Size {
		return fmt.Errorf("%s is not the file that was moved there: %d bytes, was %d", base.ShownName(s.To), after.Size, before.Size)
	}
	return nil
}

// rotateRestore puts back every file that stands at its destination and no longer at its source, the last
// move first. It goes by where the files are and by what the index names, not by what the run believes it
// did: a stopped `git mv` can have moved the file and not yet the index. left is one line for each file it
// could not put back.
func rotateRestore(w base.World, dir string, steps []rotateStep) (left []string) {
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		from, err := record.AdjudThere(w, s.From)
		to, errTo := record.AdjudThere(w, s.To)
		if err == nil {
			err = errTo
		}
		where := s.To
		switch {
		case err != nil:
			where = "cannot be told"
		case from && !to:
			continue
		case from:
			where = s.From + " and " + s.To
		case !to:
			where = "neither directory"
		default:
			byGit := false
			if s.Tracked {
				byGit, err = rotateTracked(w, dir, s.To)
			}
			if err == nil {
				err = rotateMove(w, dir, rotateStep{From: s.To, To: s.From}, byGit)
			}
			if err == nil {
				continue
			}
		}
		line := "    " + base.ShownName(s.Name) + " stands at: " + base.ShownName(where)
		if err != nil {
			line += " (" + oneLine(err.Error()) + ")"
		}
		left = append(left, line)
	}
	return left
}

// rotateUndone says why a run ended before its end, and where its files are now.
func rotateUndone(w base.World, d rotateDirs, why string, left []string) {
	say := []string{"HARD_BLOCK -- " + why + "."}
	if len(left) == 0 {
		say = append(say, "  Every file this run had moved is back in '"+base.ShownName(d.Live)+"'. Nothing net was written.")
	} else {
		say = append(say, fmt.Sprintf("  %d file(s) could not be put back in '%s'; every other file is there:", len(left), base.ShownName(d.Live)))
		say = append(append(say, left...), "  Put each back by hand before you run this again.")
	}
	rotateSay(w.Stderr, say...)
}
