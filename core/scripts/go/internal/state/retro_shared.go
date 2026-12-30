package state

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What the retro, architecture and deploy verbs share: the World they work in, how they ask git, how they
// call a verb of a lower package, and how they read and write a file.

// retroGitUnset is every variable that points git at another repository than the project's, and those that change
// where it looks for one, which objects it reads and how it prints a diff. The variables that say who commits and
// how git connects are left alone.
var retroGitUnset = append(base.GitVars(), "GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM",
	"GIT_EXTERNAL_DIFF", "GIT_DIFF_OPTS", "GIT_NO_REPLACE_OBJECTS")

// retroWorld is the World these verbs work in: every command they or a lower package start runs at the project
// root unless it names another directory, and with no inherited variable that points git elsewhere.
func retroWorld(w base.World) base.World {
	run, root, atExit := w.Run, w.Root, w.AtExit
	w.Run = func(c base.Cmd) base.Out {
		if c.Dir == "" {
			c.Dir = root
		}
		c.Unset = append(append([]string(nil), c.Unset...), retroGitUnset...)
		return run(c)
	}
	if atExit != nil {
		w.AtExit = func(f func(x base.World)) {
			atExit(func(x base.World) { f(retroWorld(x)) })
		}
	}
	return w
}

// retroOwn is retroWorld for a verb that asks git or writes to the repository, or whose rules do. A caller whose
// GIT_DIR names no repository, or another one than the project's, is refused before anything else is done.
func retroOwn(w base.World, verb string) (own base.World, refused *base.Result) {
	if _, err := base.OwnGitDir(w, w.Root); err != nil {
		r := retroCannot(w, verb, err)
		return w, &r
	}
	return retroWorld(w), nil
}

// retroGitError is a git command that gave no answer.
func retroGitError(args []string, out base.Out) error {
	name := args[0]
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			name = a
			break
		}
	}
	if out.Err != nil {
		return fmt.Errorf("git %s: %w", name, out.Err)
	}
	why := base.TrimSpaceC(string(out.Stderr))
	if first, _, cut := strings.Cut(why, "\n"); cut {
		why = first
	}
	return fmt.Errorf("git %s: exit %d: %s", name, out.Exit, why)
}

// retroGit runs git at the root and gives what it printed; any exit but 0 is an error.
func retroGit(w base.World, args ...string) (string, error) {
	out := base.Git(w, w.Root, args...)
	if out.Err != nil || out.Exit != 0 {
		return "", retroGitError(args, out)
	}
	return string(out.Stdout), nil
}

// retroGitLine is retroGit without the closing line end.
func retroGitLine(w base.World, args ...string) (string, error) {
	s, err := retroGit(w, args...)
	return strings.TrimSuffix(s, "\n"), err
}

// retroGitAsk is for a git command that answers with its exit: 0 yes, 1 no. Any other exit is no answer.
func retroGitAsk(w base.World, args ...string) (bool, error) {
	out := base.Git(w, w.Root, args...)
	if out.Err == nil && (out.Exit == 0 || out.Exit == 1) {
		return out.Exit == 0, nil
	}
	return false, retroGitError(args, out)
}

// retroGitNames runs a git command that prints names, each closed by a NUL.
func retroGitNames(w base.World, args ...string) ([]string, error) {
	s, err := retroGit(w, args...)
	if err != nil || s == "" {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(s, "\x00"), "\x00"), nil
}

// retroObjectType is the type of the object a name leads to, "" when the repository holds none. The name is
// one line.
func retroObjectType(w base.World, name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\n\x00") {
		return "", errors.New("not a name git can look up")
	}
	args := []string{"cat-file", "--batch-check=%(objecttype)"}
	out := w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git"}, args...), Stdin: []byte(name + "\n")})
	if out.Err != nil || out.Exit != 0 {
		return "", retroGitError(args, out)
	}
	got := strings.TrimSuffix(string(out.Stdout), "\n")
	switch got {
	case "commit", "tree", "blob", "tag":
		return got, nil
	}
	if strings.HasSuffix(got, " missing") {
		return "", nil
	}
	return "", fmt.Errorf("git cat-file: %q does not say what %q is", got, name)
}

// retroIsCommit says whether the repository holds the commit a full object name names.
func retroIsCommit(w base.World, sha string) (bool, error) {
	kind, err := retroObjectType(w, sha)
	return kind == "commit", err
}

// retroBlobAt is the blob a commit holds at a path from the top of the tree; "" when it holds none there.
func retroBlobAt(w base.World, commit, path string) (string, error) {
	kind, id, err := retroEntryAt(w, commit, path)
	if kind != "blob" {
		id = ""
	}
	return id, err
}

// retroEntryAt is what a commit holds at a path from the top of the tree: blob, tree, or commit for a submodule,
// and its object name; both are "" when it holds nothing there.
func retroEntryAt(w base.World, commit, path string) (kind, id string, err error) {
	rows, err := retroGitNames(w, "ls-tree", "--full-tree", "-z", commit, "--", path)
	if err != nil {
		return "", "", err
	}
	for _, row := range rows {
		head, name, ok := strings.Cut(row, "\t")
		f := strings.Split(head, " ")
		if ok && name == path && len(f) == 3 {
			return f[1], f[2], nil
		}
	}
	return "", "", nil
}

// retroTopIsRoot refuses a project that is not the top directory of its git work tree: the names git prints
// would then not be names from the root.
//
// A verb asks once. What ends the answer is a hook of the project, at a fetch, a checkout, an add or a commit, that takes
// the git directory away or sets core.worktree; none of the verbs guards against that. A hook that commits or switches the
// branch does not move the top.
func retroTopIsRoot(w base.World) error {
	top, err := retroGitLine(w, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	same, err := w.FS.SameFile(top, w.Root)
	if err != nil {
		return err
	}
	if !same {
		return fmt.Errorf("the project root %s is not the top of its git work tree %s", base.ShownName(w.Root), base.ShownName(top))
	}
	return nil
}

// retroCall runs a verb of this or a lower package. What it wrote comes back in Printed and PrintedErr.
func retroCall(w base.World, run func(base.World, []string) base.Result, args ...string) base.Result {
	var out, errOut bytes.Buffer
	w.Stdout, w.Stderr = &out, &errOut
	res := run(w, args)
	res.Printed, res.PrintedErr = out.Bytes(), errOut.Bytes()
	return res
}

// retroShow passes on what a called verb wrote and the findings it returned: the runner prints the findings of
// the verb it ran itself, and of no verb that one called.
func retroShow(w base.World, r base.Result) {
	w.Stdout.Write(r.Printed)
	for _, f := range r.Findings {
		fmt.Fprintln(w.Stdout, base.FindingLine(f))
	}
	w.Stderr.Write(r.PrintedErr)
}

// retroAnswer is a verb's answer with its outcome word.
func retroAnswer(exit int, outcome string) base.Result {
	return base.Result{Exit: exit, Values: map[string]string{"outcome": outcome}}
}

// retroSaid is an error as a printed line holds it. One of the file system or of another package can hold a name with a
// line end in it.
func retroSaid(err error) string { return base.ShownName(err.Error()) }

// retroCannot says on Stderr why a verb could not do its work.
func retroCannot(w base.World, verb string, err error) base.Result {
	return base.Refuse(w, "%s: %s", verb, retroSaid(err))
}

// retroAbs is a path a caller typed: a relative one is under the directory the caller stands in.
func retroAbs(w base.World, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return w.Cwd + "/" + p
}

// retroAt is a path of the project, given from its root.
func retroAt(w base.World, rel string) string { return w.Root + "/" + rel }

// retroStateRel is a path under the state directory as it is printed and handed to git: from the root.
func retroStateRel(parts ...string) string {
	return record.OutputName + "/" + strings.Join(parts, "/")
}

// The two directories of the state directory these verbs work in.
const (
	retroPlanning = "planning-artifacts"
	retroImpl     = "implementation-artifacts"
)

// retroRead reads a plain file. found is false when nothing is at the path; anything else that keeps the file
// from being read is an error.
func retroRead(w base.World, path string) (data []byte, found bool, err error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		if base.NothingThere(err) {
			// A link that leads nowhere is not "nothing there": a write through it would make the file.
			if _, lerr := w.FS.Lstat(path); lerr == nil {
				return nil, false, fmt.Errorf("%s is a link that leads to nothing", base.ShownName(path))
			}
			return nil, false, nil
		}
		return nil, false, err
	}
	if !st.IsRegular {
		return nil, false, fmt.Errorf("%s is not a plain file", base.ShownName(path))
	}
	data, err = w.FS.ReadFile(path)
	return data, err == nil, err
}

// retroIsDir says whether a directory is at the path.
func retroIsDir(w base.World, path string) (bool, error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		if base.NothingThere(err) {
			return false, nil
		}
		return false, err
	}
	return st.IsDir, nil
}

// retroOnDisk says whether anything is at the path, a link that leads nowhere included.
func retroOnDisk(w base.World, path string) (bool, error) {
	_, err := w.FS.Lstat(path)
	if err == nil || base.NothingThere(err) {
		return err == nil, nil
	}
	return false, err
}

// retroWrite writes a file whole, making its directories. A path that is a link is written where it leads, and
// a file that is there keeps its mode.
func retroWrite(w base.World, path string, data []byte) error {
	if i := strings.LastIndexByte(path, '/'); i > 0 {
		if err := w.FS.Mkdir(path[:i], 0o755); err != nil {
			return err
		}
	}
	to, err := base.PhysicalPath(w.FS, w.Root, path)
	if err != nil {
		return err
	}
	mode := uint32(0o644)
	switch st, err := w.FS.Stat(to); {
	case err == nil && !st.IsRegular:
		return fmt.Errorf("%s is not a plain file", base.ShownName(path))
	case err == nil:
		mode = st.Mode & 0o777
	case !base.NothingThere(err):
		return err
	}
	return w.FS.WriteFile(to, data, mode)
}

// retroReadText is retroRead for a file a verdict rests on: bytes that are no UTF-8 text, or a NUL, are an error
// that names the line.
func retroReadText(w base.World, path string) ([]byte, bool, error) {
	data, found, err := retroRead(w, path)
	if err != nil || !found {
		return nil, found, err
	}
	if n := retroNoText(data); n > 0 {
		return nil, true, fmt.Errorf("%s: line %d holds a NUL or bytes that are not UTF-8 text", base.ShownName(path), n)
	}
	return data, true, nil
}

// retroShownAll is the names of a printed line, one space between them.
func retroShownAll(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = base.ShownName(n)
	}
	return strings.Join(out, " ")
}
