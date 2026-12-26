package checks

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// handoffIgnore asks git what the .gitignore files a commit tracks ignore: they are written into a repository of
// their own, so neither the checkout nor anyone's own excludes have a say. One repository for each commit.
type handoffIgnore struct {
	dir    string
	made   map[string]bool // a commit whose repository is there
	put    map[string]bool // "<commit>:<file>" written
	broken map[string]bool // a commit one of whose files could not be read; said once
}

var handoffScratches atomic.Int64

// handoffRemove takes a directory made here away, following no link.
func handoffRemove(w base.World, p string) {
	if st, err := w.FS.Lstat(p); err == nil && st.IsDir && !st.IsLink {
		names, _ := w.FS.ReadDir(p)
		for _, n := range names {
			handoffRemove(w, p+"/"+n)
		}
	}
	_ = w.FS.Remove(p)
}

// scratch makes the directory the repositories lie in; it goes when the verb ends.
func (r *handoffRun) scratch() (*handoffIgnore, error) {
	if r.ignores != nil {
		return r.ignores, nil
	}
	tmp := r.w.Env("TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	tmp, err := base.PhysicalPath(r.w.FS, r.w.Cwd, tmp)
	if err != nil {
		return nil, err
	}
	dir := ""
	for dir == "" {
		dir = fmt.Sprintf("%s/handoff-ignore.%d.%d", strings.TrimRight(tmp, "/"), r.w.Pid, handoffScratches.Add(1))
		if _, err := r.w.FS.Lstat(dir); err == nil {
			dir = ""
		}
	}
	if r.w.AtExit != nil {
		r.w.AtExit(func(w base.World) { handoffRemove(w, dir) })
		r.w.Sleep(0) // does not return when a signal came before the function was added
	}
	if err := r.w.FS.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	r.ignores = &handoffIgnore{dir: dir, made: map[string]bool{}, put: map[string]bool{}, broken: map[string]bool{}}
	return r.ignores, nil
}

// tidy takes the scratch directory away.
func (r *handoffRun) tidy() {
	if r.ignores != nil {
		handoffRemove(r.w, r.ignores.dir)
	}
}

func (r *handoffRun) ignoreGit(dir string, args ...string) base.Out {
	return r.w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "core.excludesFile=/dev/null"}, args...),
		Env:   []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
		Unset: []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"}})
}

// ignored says whether a .gitignore tracked at the commit ignores the path. A set that cannot be read is warned of
// once, and read as ignoring nothing.
func (r *handoffRun) ignored(t handoffTree, p string) bool {
	chain := []string{".gitignore"}
	for i, c := range p {
		if c == '/' {
			chain = append(chain, p[:i]+"/.gitignore")
		}
	}
	if !slices.ContainsFunc(chain, t.has) {
		return false
	}
	g, err := r.scratch()
	dir := ""
	if err == nil {
		dir = g.dir + "/" + t.sha
		if !g.made[t.sha] {
			if err = r.w.FS.Mkdir(dir, 0o700); err == nil && !carriedRan(r.ignoreGit(dir, "init", "-q", "--template=")) {
				err = checksErrorf("no repository could be made in %s", dir)
			}
			g.made[t.sha] = err == nil
		}
	}
	for _, f := range chain {
		if err != nil {
			break
		}
		if !t.has(f) || g.put[t.sha+":"+f] {
			continue
		}
		var text string
		if text, err = r.text(t, f); err == nil {
			if err = r.w.FS.Mkdir(handoffDir(dir+"/"+f), 0o700); err == nil {
				err = r.w.FS.WriteFile(dir+"/"+f, []byte(text+"\n"), 0o600)
			}
		}
		g.put[t.sha+":"+f] = err == nil
	}
	if err != nil {
		if g == nil || !g.broken[t.sha] {
			r.warn("gitignore-unreadable %s: what it ignores is unknown: %v", handoffShort(t.sha), err)
		}
		if g != nil {
			g.broken[t.sha] = true
		}
		return false
	}
	out := r.ignoreGit(dir, "check-ignore", "--no-index", "-q", "--", p)
	if out.Err != nil || out.Exit > 1 {
		r.warn("gitignore-unreadable %s: git does not say whether it ignores %s", handoffShort(t.sha), p)
	}
	return carriedRan(out)
}

// ignoredBy says which line of which file ignores a path ignored just said yes to, and whether a directory above
// the path is ignored itself, so that no negation can bring the path back.
func (r *handoffRun) ignoredBy(t handoffTree, p string) (line string, above bool) {
	dir := r.ignores.dir + "/" + t.sha
	line, _, _ = strings.Cut(string(r.ignoreGit(dir, "check-ignore", "--no-index", "-v", "--", p).Stdout), "\t")
	for i, c := range p {
		if c != '/' || i == 0 {
			continue
		}
		// Asked as a directory that is there, and with no slash after it: `docs/*` ignores what is in docs, not docs.
		if err := r.w.FS.Mkdir(dir+"/"+p[:i], 0o700); err == nil && carriedRan(r.ignoreGit(dir, "check-ignore", "--no-index", "-q", "--", p[:i])) {
			return line, true
		}
	}
	return line, false
}
