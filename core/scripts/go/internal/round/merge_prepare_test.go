package round

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// mergeMadeTest is a project whose HEAD is one commit and, in the place "dev", a linked worktree that may be further on. What names a
// worktree by its path, a plan or a manifest, is written by the copy's fixture: no copy may hold the place it was made in.
type mergeMadeTest struct {
	state     *basetest.Prepared
	base, sha string // the project's commit, and the worktree's; there once a copy is
}

// mergeMade prepares the project of two sets of files: files is what it commits and dev, unless it is nil, what the worktree then commits. dev is told the
// project's commit. more goes on from there.
func mergeMade(files map[string]string, dev func(base string) map[string]string, more func(m *basetest.Making) error, opts ...basetest.Option) *mergeMadeTest {
	made := &mergeMadeTest{}
	made.state = basetest.Prepare(func(m *basetest.Making) (err error) {
		w, tree := m.World, m.Place("dev")
		if made.base, err = mergeMadeCommit(w, w.Root, "one", files); err != nil {
			return err
		}
		if _, err = mergeMadeGit(w, w.Root, "worktree", "add", "-q", "--detach", tree); err != nil {
			return err
		}
		if made.sha = made.base; dev != nil {
			if made.sha, err = mergeMadeCommit(w, tree, "two", dev(made.base)); err != nil {
				return err
			}
		}
		if more != nil {
			return more(m)
		}
		return nil
	}, opts...)
	return made
}

// copy gives the test its own, with the worktree at tree: degree 3, or degree 4 with the word of a test that changes it with git.
func (m *mergeMadeTest) copy(t *testing.T, tree string, why []basetest.WhyChange, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	opts = append(opts, basetest.At("dev", tree))
	if len(why) > 0 {
		w, c, _ := m.state.CopyToChange(t, why[0], opts...)
		return w, c
	}
	w, c, _ := m.state.Copy(t, opts...)
	return w, c
}

// mergeMadeByFiles keeps the preparations of the fixtures whose files a test chooses, by those files.
var mergeMadeByFiles sync.Map

func mergeMadeOf(files, dev map[string]string, installed bool) *mergeMadeTest {
	var opts []basetest.Option
	if installed {
		opts = append(opts, basetest.Installed())
	}
	var change func(string) map[string]string
	if len(dev) > 0 {
		change = func(string) map[string]string { return dev }
	}
	made, _ := mergeMadeByFiles.LoadOrStore(fmt.Sprintf("%q %q %v", files, dev, installed), mergeMade(files, change, nil, opts...))
	return made.(*mergeMadeTest)
}

// mergeMadeCommit writes files below dir, commits all that is there and says which commit that is.
func mergeMadeCommit(w base.World, dir, message string, files map[string]string) (string, error) {
	for path, text := range files {
		if text == mergeReviewMainDir { // a directory in the place of the file
			if err := os.Remove(filepath.Join(dir, path)); err != nil {
				return "", err
			}
			path += "/x"
		}
		if err := mergeMadePut(filepath.Join(dir, path), text); err != nil {
			return "", err
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", message}} {
		if _, err := mergeMadeGit(w, dir, args...); err != nil {
			return "", err
		}
	}
	return mergeMadeGit(w, dir, "rev-parse", "HEAD")
}

func mergeMadeGit(w base.World, dir string, args ...string) (string, error) {
	return mergeMadeGitAt(w, dir, "", args...)
}

// mergeMadeGitAt runs git in dir, at a committer time when one is given.
func mergeMadeGitAt(w base.World, dir, at string, args ...string) (string, error) {
	c := base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@t"}, args...)}
	if at != "" {
		c.Env = []string{"GIT_COMMITTER_DATE=" + at, "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z"}
	}
	out := w.Run(c)
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("git %v in %s: exit %d, %v %s", args, dir, out.Exit, out.Err, out.Stderr)
	}
	return strings.TrimRight(string(out.Stdout), "\n"), nil
}

func mergeMadePut(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o755)
}
