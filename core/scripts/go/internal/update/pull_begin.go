package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// pullRun is one step of a pull at work: the project, and the directory its outputs go to. A step that writes holds
// the pull's lock from before the directory is made until the program ends.
type pullRun struct {
	W      base.World
	Proj   Proj
	GitDir string
	Name   string // "run-<utc>-<pid>[.<n>]"
	Dir    string
}

// pullRefused is a step that stopped before it wrote anything in the project. Exit 1 when the session or the operator can clear
// it, 2 when something could not be judged. Told goes to the error stream.
type pullRefused struct {
	What string // what follows REFUSED
	Exit int
	Told string
	Rows []string // printed ahead of the REFUSED line
}

func (r *pullRefused) Error() string { return r.Told }

// pullLock takes the pull's lock, without waiting, and holds it to the end of the program. The shell's
// lock is another one, so a step of an earlier engine is not seen.
func pullLock(w base.World, gitDir string) error {
	dir := pullRunsFile(gitDir, "driver.go.lock")
	if err := w.FS.Mkdir(pullRunsFile(gitDir, ""), 0o755); err != nil {
		return &pullRefused{What: "driver-lock", Exit: 2, Told: fmt.Sprintf("the pull's directory could not be made: %v", err)}
	}
	_, err := w.Lock(base.LockSpec{Dir: dir})
	if err == nil {
		return nil
	}
	// Who holds it is read from the lock, never from the error.
	text, _, readErr := pullReadThere(w, dir+"/pid")
	pid, isPid := pullPidParse(text)
	if readErr == nil && isPid {
		if _, alive := w.Alive(pid); alive {
			return &pullRefused{What: fmt.Sprintf("apply-running pid=%d lock=%s", pid, dir), Exit: 1,
				Told: fmt.Sprintf("another step of a pull (pid %d) holds the lock %s and is still running. Wait for it to exit, then run this command again; do not start a second one. Nothing was written.", pid, dir)}
		}
	}
	return &pullRefused{What: "driver-lock", Exit: 2, Told: fmt.Sprintf("the pull's lock could not be taken: %v", err)}
}

// pullProject opens the project and finds its git directory. A caller whose GIT_DIR names
// another repository is refused (OwnGit), and so is a project below its repository's top (pullAtTop).
func pullProject(w base.World) (Proj, string, error) {
	p, err := ProjOpen(w, w.Root)
	if err != nil {
		return Proj{}, "", err
	}
	gitDir, err := p.OwnGit()
	if err != nil {
		return Proj{}, "", err
	}
	if err := pullAtTop(p); err != nil {
		return Proj{}, "", err
	}
	return p, gitDir, nil
}

// pullAtTop refuses a project that is a directory of a larger repository. git names the files of its status and of a
// commit from the repository's top, and a pull names them from the project's root: a deliver there committed the loss
// of the stamp and nothing of the update. Git's own prefix is asked, as selfupOpen asks it, and no two paths are
// compared: it is empty at the top of a linked worktree and of a submodule, and through a symlink.
func pullAtTop(p Proj) error {
	out := p.Git(nil, "rev-parse", "--show-prefix")
	if out.Err != nil || out.Exit != 0 {
		return pullGitFailed("rev-parse --show-prefix", out)
	}
	at := strings.TrimSuffix(string(out.Stdout), "\n")
	if at == "" {
		return nil
	}
	return fmt.Errorf("the project is the directory %s of a larger repository, and an update works only in a project at its repository's top. Make the project a repository of its own, or install AI/DLC at the top of this one, and then start the update there from its first step. This step wrote nothing; what an earlier apply wrote is still in the working tree, not committed, usually on an `ai-dlc-update/` branch", base.ShownName(at))
}

// pullBegin opens the project and makes the step's directory. lock: the step writes, and holds the pull's lock.
func pullBegin(w base.World, lock bool) (*pullRun, error) {
	p, gitDir, err := pullProject(w)
	if err != nil {
		return nil, &pullRefused{What: "consumer-git-dir", Exit: 2, Told: err.Error()}
	}
	if lock {
		if err := pullLock(w, gitDir); err != nil {
			return nil, err
		}
	}
	first := fmt.Sprintf("run-%s-%d", w.Now().UTC().Format("20060102T150405Z"), w.Pid)
	// Two steps of one process id in one second: the later takes ".<n>", with no "-" in it, because the
	// text up to the last "-" orders the runs.
	name := first
	for n := 2; ; n++ {
		_, err := w.FS.Lstat(pullRunsFile(gitDir, name))
		if base.NothingThere(err) {
			break
		}
		if err != nil || n > 99 {
			return nil, &pullRefused{What: "run-dir", Exit: 2, Told: fmt.Sprintf("no name is free for the step's directory after %s (%v)", name, err)}
		}
		name = fmt.Sprintf("%s.%d", first, n)
	}
	r := &pullRun{W: w, Proj: p, GitDir: gitDir, Name: name, Dir: pullRunsFile(gitDir, name)}
	if err := w.FS.Mkdir(r.Dir, 0o755); err != nil {
		return nil, &pullRefused{What: "run-dir", Exit: 2, Told: fmt.Sprintf("the step's directory could not be made: %v", err)}
	}
	return r, nil
}
