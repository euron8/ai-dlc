package release

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// How the release steps and the release claim ask git: always in a directory named outright, never in a
// repository the caller's environment names.

// leadUnset is what no command of this unit inherits: a caller's repository, index or configuration, and
// the caller's place inside a work tree.
var leadUnset = backlogGitUnset

// leadRepo is one work tree, by its absolute path.
type leadRepo struct {
	W   base.World
	Dir string
}

func (r leadRepo) git(args ...string) base.Out { return r.gitIn(nil, args...) }

// gitIn is git with standard input. Messages are read in the C locale: what a pattern matches in a file
// does not hang on the caller's. An object is read as it is (backlogGitEnv): a push sends it.
func (r leadRepo) gitIn(stdin []byte, args ...string) base.Out {
	return r.W.Run(base.Cmd{Dir: r.Dir, Argv: append([]string{"git"}, args...), Stdin: stdin, Unset: leadUnset, Env: append([]string{"LC_ALL=C"}, backlogGitEnv...)})
}

// leadWhy is why a command failed, in one line.
func leadWhy(out base.Out) string {
	if out.Err != nil {
		return out.Err.Error()
	}
	s := base.TrimSpaceC(string(out.Stderr))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return fmt.Sprintf("exit %d", out.Exit)
	}
	return fmt.Sprintf("exit %d: %s", out.Exit, s)
}

// want runs git and takes only exit 0 for an answer.
func (r leadRepo) want(args ...string) ([]byte, error) { return r.wantIn(nil, args...) }

func (r leadRepo) wantIn(stdin []byte, args ...string) ([]byte, error) {
	out := r.gitIn(stdin, args...)
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("git %s in %s: %s", args[0], r.Dir, leadWhy(out))
	}
	return out.Stdout, nil
}

// line is want for a command that answers one line; an empty answer is an error.
func (r leadRepo) line(args ...string) (string, error) {
	b, err := r.want(args...)
	if err != nil {
		return "", err
	}
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" || strings.Contains(s, "\n") {
		return "", fmt.Errorf("git %s in %s did not answer one line", args[0], r.Dir)
	}
	return s, nil
}

// lines is want for a command that answers a list, one name a line.
func (r leadRepo) lines(args ...string) ([]string, error) {
	b, err := r.want(args...)
	if err != nil || len(b) == 0 {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n"), nil
}

// names is want for a command that ends each name with a NUL.
func (r leadRepo) names(args ...string) ([]string, error) {
	b, err := r.want(args...)
	if err != nil {
		return nil, err
	}
	return claimListed(b), nil
}

// ref is the object a ref names, by its full name; "" when there is no such ref.
func (r leadRepo) ref(full string) (string, error) {
	b, err := r.want("for-each-ref", "--format=%(refname) %(objectname)", full)
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(string(b), "\n") {
		if name, sha, ok := strings.Cut(l, " "); ok && name == full {
			return sha, nil
		}
	}
	return "", nil
}

// commit is the full name of the commit a revision names; ok is false when it names none here. git says that
// with exit 1, and with no word unless the name is another kind of object; any other failure is an error.
func (r leadRepo) commit(rev string) (sha string, ok bool, err error) {
	if rev == "" || rev[0] == '-' {
		return "", false, nil
	}
	out := r.git("rev-parse", "--verify", "--quiet", rev+"^{commit}")
	s := strings.TrimSuffix(string(out.Stdout), "\n")
	switch {
	case out.Err == nil && out.Exit == 0 && claimObjectNameRe.MatchString(s):
		return s, true, nil
	case out.Err == nil && out.Exit == 1 && (len(out.Stderr) == 0 || strings.Contains(string(out.Stderr), "expected commit type")):
		return "", false, nil
	}
	return "", false, fmt.Errorf("git rev-parse of %s in %s: %s", rev, r.Dir, leadWhy(out))
}

// parents is a commit's parents, first parent first.
func (r leadRepo) parents(sha string) ([]string, error) {
	l, err := r.line("rev-list", "--no-walk", "--parents", sha)
	if err != nil {
		return nil, err
	}
	return strings.Split(l, " ")[1:], nil
}

// at reads a file of a commit; ok is false when the commit holds no such file.
func (r leadRepo) at(rev, path string) (data []byte, ok bool, err error) {
	return backlogTextAt(&backlogRun{W: r.W, L: backlogLedger{Top: r.Dir}}, rev, path)
}

// text is at for a file that is judged line by line.
func (r leadRepo) text(rev, path string) (data []byte, ok bool, err error) {
	if data, ok, err = r.at(rev, path); err == nil {
		err = leadTextJudge(data, rev, path)
	}
	if err != nil {
		return nil, false, err
	}
	return data, ok, nil
}

// leadTextJudge is the error of a file that holds a NUL byte or is not UTF-8: no line of it can be judged.
func leadTextJudge(data []byte, rev, path string) error {
	if !backlogText(data) {
		return fmt.Errorf("%s of commit %s holds a NUL byte or is not UTF-8, so it cannot be judged", path, rev)
	}
	return nil
}

// mergeBase is the merge base of two commits, "" when they share no history.
func (r leadRepo) mergeBase(a, b string) (string, error) {
	out := r.git("merge-base", a, b)
	if out.Err == nil && out.Exit == 1 && len(out.Stdout) == 0 {
		return "", nil
	}
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("git merge-base in %s: %s", r.Dir, leadWhy(out))
	}
	return strings.SplitN(string(out.Stdout), "\n", 2)[0], nil
}

// top checks that Dir is the top of its own work tree.
func (r leadRepo) top() error {
	t, err := r.line("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	same, err := r.W.FS.SameFile(t, r.Dir)
	if err != nil {
		return fmt.Errorf("%s and %s cannot be compared: %v", t, r.Dir, err)
	}
	if !same {
		return fmt.Errorf("%s is not the top of a git work tree; that is %s", r.Dir, t)
	}
	return nil
}

// The files a release step builds from its members' texts and never takes from a member whole.
var (
	leadVersionPath   = "VERSION"
	leadChangelogPath = "CHANGELOG" + backlogMD
	leadBacklogPath   = backlogDocs + "/backlog" + backlogMD
	leadArchivePath   = backlogDocs + "/backlog.archive" + backlogMD
)
