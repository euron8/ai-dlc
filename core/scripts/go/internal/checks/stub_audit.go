package checks

import (
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// StubAuditVerb is the rule on deferred work: a stub marker in a changed source file must cite an open
// carry-over item, a file and line, and a reason.
const StubAuditVerb = "check stub-audit"

// stubBacklogDir and stubBacklogName are where the backlog is when --backlog does not say.
const (
	stubBacklogDir  = "_bmad-output" + "/planning-artifacts"
	stubBacklogName = "carry-over-backlog.md"
)

func init() {
	base.Register(base.Verb{
		Name:  StubAuditVerb,
		Usage: "[--root d] [--backlog f] [--manifest f] (<path>... | --changed-from <base> [head])",
		Run:   StubAudit,
	})
}

// StubAudit is the verb. Paths, --backlog and a relative --manifest are taken from the root: the project's,
// or --root. Exit 0 no finding; 0 with SKIP empty when no file was audited; 1 a finding; 2 it could not be
// decided. An upstream-owned file is dropped and named; one whose owner cannot be told is named and audited;
// one that is not there is named. Of a --changed-from range, a file whose name git prints in quotes is audited and
// its findings stand, but it does not count as audited: alone and with no finding it is SKIP empty.
func StubAudit(w base.World, args []string) base.Result {
	refuse := func(format string, a ...any) base.Result {
		return checksRefuse(w, "%s: %s", StubAuditVerb, checksLine(format, a...))
	}
	if len(args) == 0 {
		return base.Usage(w, StubAuditVerb)
	}
	a, why := stubParse(args)
	if why != "" {
		return refuse("%s", why)
	}
	if a.Root != "" {
		root, err := base.PhysicalPath(w.FS, w.Cwd, a.Root)
		if err != nil {
			return refuse("--root %s does not resolve: %v", a.Root, err)
		}
		w.Root = root
	}
	if st, err := w.FS.Stat(w.Root); err != nil || !st.IsDir {
		return refuse("the root %s is not a directory", w.Root)
	}
	paths := a.Paths
	if a.Base != "" {
		var err error
		if paths, err = stubChanged(w, a.Base, a.Head); err != nil {
			return refuse("--changed-from: %v", err)
		}
	}
	if len(paths) == 0 {
		return refuse("no paths given: name the changed files, or a --changed-from range that changes one")
	}

	backlog := stubReadBacklog(w, a.Backlog)
	globs, coreErr := stubCoreGlobs(w, a.Manifest)
	var n stubCounts
	var findings []base.Finding
	for _, p := range paths {
		n.Given++
		if !stubHot(p) {
			continue
		}
		n.Hot++
		name := base.ShownName(p)
		if coreErr != nil {
			n.Unresolved = append(n.Unresolved, name)
			checksSay(w.Stdout, "UNRESOLVED %s: whether it is upstream-owned cannot be told; it stays in scope\n", name)
		} else if _, core := base.IsCore(globs, p); core {
			n.Exempt = append(n.Exempt, name)
			checksSay(w.Stdout, "EXEMPT %s: upstream-owned, dropped before the elements ran\n", name)
			continue
		}
		at := w.Root + "/" + p
		there, err := stubThere(w, at)
		if err != nil {
			return refuse("%s cannot be read: %v", name, err)
		}
		if !there {
			n.Missing = append(n.Missing, name)
			checksSay(w.Stdout, "UNREADABLE %s: no such file under the root; not audited\n", name)
			continue
		}
		text, err := w.FS.ReadFile(at)
		if err != nil {
			return refuse("%s cannot be read: %v", name, err)
		}
		rep := StubAuditFile(p, string(text), backlog)
		if a.Base == "" || tablesPlainName(p) {
			n.Audited++
		} else {
			checksSay(w.Stdout, "UNCOUNTED %s: git prints this name in quotes; its findings stand, and it does not count as audited\n", name)
		}
		n.Markers += rep.Markers
		n.Findings += len(rep.Findings)
		findings = append(findings, rep.Findings...)
		if rep.Blocked != "" {
			res := refuse("%s", rep.Blocked)
			res.Findings, res.Values = findings, n.values()
			return res
		}
	}
	if coreErr != nil && len(n.Unresolved) > 0 {
		checksSay(w.Stderr, "WARN %s: the list of upstream-owned files: %v\n", StubAuditVerb, coreErr)
	}
	fmt.Fprintf(w.Stdout, "%s: %s\n", StubAuditVerb, n.line())
	res := base.Result{Findings: findings, Values: n.values()}
	switch {
	case len(findings) > 0:
		res.Exit = 1
	case n.Audited == 0:
		fmt.Fprintf(w.Stderr, "%s: EXAMINED NOTHING: no path given counts as audited; this is not a pass\n", StubAuditVerb)
		res.Status, res.Reason = "SKIP", "empty"
	}
	return res
}

// stubThere says whether a plain file is at a path. A name that leads nowhere, or through something that is
// no directory, is no file; any other failure is an error.
func stubThere(w base.World, at string) (bool, error) {
	st, err := w.FS.Stat(at)
	if err == nil {
		return st.IsRegular, nil
	}
	if checksAbsent(w, at, err) {
		return false, nil
	}
	return false, err
}

func stubReadBacklog(w base.World, rel string) StubBacklog {
	if rel == "" {
		rel = stubBacklogDir + "/" + stubBacklogName
	}
	at := w.Root + "/" + rel
	there, err := stubThere(w, at)
	if err == nil && !there {
		return StubBacklog{Why: "is not there: " + at}
	}
	var text []byte
	if err == nil {
		text, err = w.FS.ReadFile(at)
	}
	if err != nil {
		return StubBacklog{Why: "cannot be read: " + err.Error()}
	}
	return StubBacklog{Lines: stubLines(string(text))}
}

// stubManifestFS answers for one manifest a caller named: whichever manifest is asked for, that file is read,
// and a manifest of another kind is not there.
type stubManifestFS struct {
	base.FS
	at string
}

const (
	stubSetupSites   = "/reconcile/setup-sites.md"
	stubFixtureSites = "/fixture-manifest.md"
)

func (m stubManifestFS) ReadFile(p string) ([]byte, error) {
	skill, setup := strings.CutSuffix(m.at, stubSetupSites)
	switch {
	case setup && strings.HasSuffix(p, stubFixtureSites):
		return m.FS.ReadFile(skill + stubFixtureSites) // the second half of the same list
	case !strings.HasSuffix(p, stubFixtureSites) && setup == strings.HasSuffix(p, stubSetupSites):
		return m.FS.ReadFile(m.at)
	}
	return nil, fs.ErrNotExist
}

// stubCoreGlobs is the core set, from the project's own manifest or the one named. An error means the owner
// of no file can be told.
func stubCoreGlobs(w base.World, manifest string) ([]string, error) {
	if manifest == "" {
		globs, _, err := base.CoreGlobs(w)
		return globs, err
	}
	at := manifest
	if !strings.HasPrefix(at, "/") {
		at = w.Root + "/" + at
	}
	if there, err := stubThere(w, at); err != nil || !there {
		return nil, checksErrorf("--manifest %s is no file that can be read", manifest)
	}
	w.FS = stubManifestFS{FS: w.FS, at: at}
	globs, _, err := base.CoreGlobs(w)
	if err != nil {
		return nil, checksErrorf("--manifest %s gives no core_manifest: list", manifest)
	}
	return globs, nil
}

// stubGit runs git in the root, whatever repository the caller's environment points at.
func stubGit(w base.World, args ...string) (string, error) {
	out := w.Run(base.Cmd{
		Dir:   w.Root,
		Argv:  append([]string{"git"}, args...),
		Unset: base.GitVars(),
	})
	if out.Err != nil {
		return "", checksErrorf("git %s: %v", args[0], out.Err)
	}
	if out.Exit != 0 {
		return "", checksErrorf("git %s: exit %d: %s", args[0], out.Exit, strings.TrimRight(string(out.Stderr), "\n"))
	}
	return string(out.Stdout), nil
}

// stubChanged is every path that differs between two commits. The root must be the top of its repository:
// git names paths from there.
func stubChanged(w base.World, from, to string) ([]string, error) {
	if _, err := base.OwnGitDir(w, w.Root); err != nil {
		return nil, err
	}
	prefix, err := stubGit(w, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, checksErrorf("%s is not in a git repository: %v", w.Root, err)
	}
	if prefix = strings.TrimSuffix(prefix, "\n"); prefix != "" {
		return nil, checksErrorf("%s is not the top of its git repository but %s in it", w.Root, prefix)
	}
	var trees []string
	for _, ref := range []string{from, to} {
		// One commit or tree, never a range, an option or a path.
		id, err := stubGit(w, "rev-parse", "--verify", ref+"^{tree}")
		if err != nil {
			return nil, checksErrorf("%q names no commit: %v", ref, err)
		}
		trees = append(trees, strings.TrimSuffix(id, "\n"))
	}
	// Both names of a renamed file are listed, whatever the configuration says.
	out, err := stubGit(w, "-c", "diff.relative=false", "diff", "--name-only", "--no-renames", "--ignore-submodules=none", "-z", trees[0], trees[1], "--")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}
