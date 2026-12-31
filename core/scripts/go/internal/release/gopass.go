package release

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// What makes and judges a pass is an input of every pass: this file, its decisions and package base's Within. The text is the one this
// program was built from, not the one that lies in the repository now.
var (
	//go:embed gopass.go
	goPassText string
	//go:embed gopass_decide.go
	goPassDecideText string
)

// goPasses keeps the passes of packages, and finds the one that still holds: a package whose tests passed, and of which no input has
// changed since, need not run again. The records lie in the common git directory, so every worktree of a clone shares them, whatever HOME a session
// has. A package's inputs are the sources it is built from, what its tests read in the repository, the versions of
// go, git and the system, the user (some tests leave root out), and the variables a run gets. A changed program of another kind, and anything in HOME, voids no pass.
type goPasses struct {
	w      base.World
	env    []string // of every go this run starts
	store  string   // the directory of the records
	commit string
	tools  []goPassInput
	listed map[string]*goPassListed
	since  time.Time // before the first look at the repository
	top    string    // kind and mode of the top of the repository then
}

// newGoPasses looks at the tools and at the sources of the packages. An error is why no pass can be read or kept in this run.
func newGoPasses(w base.World, common string, env, packages []string, commit string) (*goPasses, error) {
	p := &goPasses{w: w, env: env, store: common + "/ai-dlc-go-passes", commit: commit, since: w.Now()}
	var err error
	if p.top, err = p.look().ask("stat ."); err != nil {
		return nil, err
	}
	if p.tools, err = p.asked(); err != nil {
		return nil, err
	}
	for again := true; again; { // a share needs update, which the patterns may leave out
		again = false
		out := goTestWith(w, env, append([]string{"go", "list", "-deps", "-test", "-json=" + goPassFields}, packages...)...)
		if out.Err != nil || out.Exit != 0 {
			return nil, fmt.Errorf("go list -deps: exit %d %v: %s", out.Exit, out.Err, base.TrimSpaceC(string(out.Stderr)))
		}
		if p.listed, err = goPassList(out.Stdout); err != nil {
			return nil, fmt.Errorf("go list -deps: %v", err)
		}
		for _, pkg := range packages {
			if runs := goPassRuns(p.listed, pkg); len(runs) > 1 && !slices.Contains(packages, goPassUpdate) {
				packages, again = append(slices.Clone(packages), goPassUpdate), true
				break
			}
		}
	}
	return p, nil
}

// asked is what the tools say of themselves now.
func (p *goPasses) asked() (tools []goPassInput, err error) {
	for _, argv := range [][]string{{"go", "version"}, {"git", "version"}, {"sw_vers", "-buildVersion"}, {"uname", "-m"}, {"id", "-u"}} {
		out := goTestWith(p.w, p.env, argv...)
		said := base.TrimSpaceC(string(out.Stdout))
		if out.Err != nil || out.Exit != 0 || said == "" {
			return nil, fmt.Errorf("%s: exit %d %v", strings.Join(argv, " "), out.Exit, out.Err)
		}
		tools = append(tools, goPassInput{"the answer of " + strings.Join(argv, " "), said})
	}
	zone, err := p.w.FS.Readlink("/etc/localtime")
	return append(tools, goPassInput{"link /etc/localtime", zone}), err
}

// goPassRepo is one look at the repository. What it found it keeps, so it is made anew for each look.
type goPassRepo struct {
	*goPasses
	in *base.Within
	is map[string]string // by what
}

func (p *goPasses) look() *goPassRepo {
	return &goPassRepo{p, base.NewWithin(p.w.FS, p.w.Root), map[string]string{}}
}

// input is what a thing in the repository is now.
func (r *goPassRepo) input(what string) (goPassInput, error) {
	is, known := r.is[what]
	if !known {
		var err error
		if is, err = r.ask(what); err != nil {
			return goPassInput{}, err
		}
		r.is[what] = is
	}
	return goPassInput{what, is}, nil
}

func (r *goPassRepo) ask(what string) (string, error) {
	op, rel, _ := strings.Cut(what, " ")
	at := r.w.Root + "/" + rel
	p, err := r.in.Find(at)
	switch {
	case err != nil:
		return "", err
	case goPassPath(p.Rel) != rel || len(p.Links) > 0:
		return "at another place", nil
	case !p.There:
		return "absent", nil
	case rel == ".git":
		return "there", nil
	}
	st, err := r.w.FS.Lstat(at)
	if err != nil || op == "stat" {
		return goPassEntry(st), err
	}
	if st.IsRegular {
		text, err := r.w.FS.ReadFile(at)
		return goPassEntry(st) + " " + goPassSum(text), err
	}
	if !st.IsDir {
		return "", fmt.Errorf("%s: neither a file nor a directory", base.ShownName(at))
	}
	names, err := r.w.FS.ReadDir(at)
	if err != nil {
		return "", err
	}
	var holds strings.Builder
	for _, name := range names {
		if rel == "." && name == ".git" {
			fmt.Fprintf(&holds, "%q\n", name) // a directory in one checkout, a file in the next
			continue
		}
		st, err := r.w.FS.Lstat(at + "/" + name)
		if err != nil {
			return "", err
		}
		kind, _, _ := strings.Cut(goPassEntry(st), ",") // without the size
		fmt.Fprintf(&holds, "%q %s\n", name, kind)
	}
	return goPassEntry(st) + " " + goPassSum([]byte(holds.String())), nil
}

// key is every input of a package that is known before it runs.
func (r *goPassRepo) key(pkg string) ([]goPassInput, error) {
	key := []goPassInput{{"what keeps the passes", goPassSum([]byte(goPassText + goPassDecideText + base.WithinSource))}, {"the words of go test", strings.Join(goTestWords, " ")}}
	key = append(key, r.tools...)
	for _, kv := range r.env {
		if name, value, _ := strings.Cut(kv, "="); !slices.Contains(goTestPlaces, name) {
			key = append(key, goPassInput{"the variable " + name, value})
		}
	}
	files, err := goPassSources(r.listed, pkg)
	if err != nil {
		return nil, err
	}
	for _, f := range append(files, goTestModule(r.w)+"/go.mod", goTestModule(r.w)+"/go.sum") {
		at, err := r.in.Find(f)
		if err == nil && !at.Inside {
			err = fmt.Errorf("the source %s is not in the repository", base.ShownName(f))
		}
		if err != nil {
			return nil, err
		}
		in, err := r.input("open " + at.Rel)
		if err != nil {
			return nil, err
		}
		key = append(key, goPassInput{"source " + at.Rel, in.Is})
	}
	return key, nil
}

func (p *goPasses) dir(pkg string) string { return p.store + "/" + strings.ReplaceAll(pkg, "/", "-") }

// kept is the names in a directory of records, the newest first. A pipe or a device is no record.
func (p *goPasses) kept(dir string) (names []string) {
	names, err := p.w.FS.ReadDir(dir)
	if err != nil {
		return nil
	}
	at := map[string]time.Time{}
	names = slices.DeleteFunc(names, func(n string) bool {
		st, err := p.w.FS.Stat(dir + "/" + n)
		if err == nil {
			at[n] = st.ModTime
		}
		return err == nil && !st.IsRegular && !st.IsDir
	})
	slices.SortStableFunc(names, func(a, b string) int { return at[b].Compare(at[a]) })
	return names
}

// valid is the pass of a package that still holds; nil: there is none, for this reason. last is its newest pass, or nil.
// The reason is what the newest pass of the inputs it has now read differently; with none of those inputs, what differs from the inputs of last.
func (r *goPassRepo) valid(pkg string) (pass, last *goPass, why string) {
	dir := r.dir(pkg)
	names := r.kept(dir)
	read := func(name string) *goPass {
		text, err := r.w.FS.ReadFile(dir + "/" + name)
		if err != nil {
			return nil
		}
		return goPassRecord(text, pkg)
	}
	for _, n := range names {
		if last = read(n); last != nil {
			break
		}
	}
	if always := goPassAlways[pkg]; always != "" {
		return nil, last, always
	}
	key, err := r.key(pkg)
	if err != nil {
		return nil, last, fmt.Sprintf("its inputs cannot be read: %v", err)
	}
	if last == nil {
		return nil, nil, "no pass"
	}
	digest := goPassDigest(key)
	for _, n := range names {
		if !strings.HasPrefix(n, digest+"-") {
			continue
		}
		pass := read(n)
		if pass == nil || goPassDigest(pass.Key) != digest {
			continue
		}
		differs, err := r.differs(pass.Reads)
		if err != nil {
			differs = fmt.Sprintf("an input cannot be read: %v", err)
		}
		if differs == "" {
			if text, err := r.w.FS.ReadFile(dir + "/" + n); err == nil {
				r.w.FS.WriteFile(dir+"/"+n, text, 0o644) // it is as good as new; one that cannot be written again goes a little earlier
			}
			return pass, last, ""
		}
		if why == "" {
			why = differs
		}
	}
	if why == "" {
		why = goPassDiffers(last.Key, key)
	}
	if why == "" {
		why = "its pass cannot be read"
	}
	return nil, last, why
}

// differs is the first of these inputs that is another one now, or "".
func (r *goPassRepo) differs(was []goPassInput) (string, error) {
	for _, in := range was {
		now, err := r.input(in.What)
		if err != nil {
			return "", err
		}
		if now != in {
			return in.What + " changed", nil
		}
	}
	return "", nil
}

// keep writes down the pass of a package that ended with exit 0. Its error is why there is no record of it.
// It takes away the older records of the same inputs and reads, which can serve nothing that it cannot. Older is by the name: of two sessions
// that write at once, neither takes the record of the other away.
func (p *goPasses) keep(e goTestEnd, starts *base.Starts, logs func(kind string) ([]byte, error)) error {
	if goPassAlways[e.pkg] != "" {
		return nil
	}
	r := p.look()
	reads, err := r.reads(e.pkg, starts, logs)
	if err != nil {
		return err
	}
	key, err := r.key(e.pkg)
	if err != nil {
		return err
	}
	for _, in := range key {
		if at, source := strings.CutPrefix(in.What, "source "); source {
			err = r.unchanged("open "+at, p.since)
			if err == nil {
				err = r.unchanged("stat "+at[:strings.LastIndex(at, "/")], p.since) // a source may have come or gone
			}
		}
		if err != nil {
			return err
		}
	}
	for _, in := range reads {
		if err := r.unchanged(in.What, e.from); err != nil {
			return err
		}
	}
	tools, err := p.asked()
	if err != nil {
		return err
	}
	if differs := goPassDiffers(p.tools, tools); differs != "" {
		return fmt.Errorf("%s during the run", differs)
	}
	text, err := json.Marshal(goPass{Package: e.pkg, Commit: p.commit, When: p.w.Now().UTC(), Wall: e.wall.Seconds(), Key: key, Reads: reads})
	if err != nil {
		return err
	}
	dir := p.dir(e.pkg)
	if err := p.w.FS.Mkdir(dir, 0o755); err != nil {
		return err
	}
	digest := goPassDigest(key)
	name := fmt.Sprintf("%s-%d.%d", digest, p.w.Now().UnixNano(), p.w.Pid)
	if err := p.w.FS.WriteFile(dir+"/"+name, text, 0o644); err != nil {
		return err
	}
	for _, n := range p.kept(dir) {
		if !strings.HasPrefix(n, digest+"-") || n >= name {
			continue
		}
		was, err := p.w.FS.ReadFile(dir + "/" + n)
		if err != nil {
			continue // it stays until the newer ones push it out
		}
		if old := goPassRecord(was, e.pkg); old != nil && slices.Equal(old.Key, key) && slices.Equal(old.Reads, reads) {
			p.w.FS.Remove(dir + "/" + n)
		}
	}
	for i, n := range p.kept(dir) {
		if i >= goPassKept {
			p.w.FS.Remove(dir + "/" + n)
		}
	}
	return nil
}

// reads is what the tests of a package read in the repository. It errs when that cannot be told whole.
func (r *goPassRepo) reads(pkg string, starts *base.Starts, logs func(kind string) ([]byte, error)) ([]goPassInput, error) {
	if len(goPassRuns(r.listed, pkg)) == 1 && r.listed[pkg+".test"] == nil {
		return nil, nil // it has no test
	}
	if starts == nil {
		return nil, fmt.Errorf("what it started is not known")
	}
	if len(starts.Reaches) > 0 {
		return nil, fmt.Errorf("its tests reach into the repository by what they start: %s", starts.Reaches[0])
	}
	whats := map[string]bool{}
	for i, run := range goPassRuns(r.listed, pkg) {
		text, err := logs(goTestLogs[i])
		if err != nil {
			return nil, err
		}
		looks, err := goPassLog(text, r.listed[run].Dir)
		if err != nil {
			return nil, err
		}
		for _, l := range looks {
			at, err := r.in.Find(l.at)
			if err != nil {
				return nil, err
			}
			if len(at.Links) > 0 {
				return nil, fmt.Errorf("its tests look through the link %s of the repository", base.ShownName(at.Links[0]))
			}
			if what := goPassWants(l.op, at); what != "" {
				whats[what] = true
			}
		}
	}
	var reads []goPassInput
	for _, what := range goPassTrim(whats) {
		in, err := r.input(what)
		if err != nil {
			return nil, err
		}
		reads = append(reads, in)
	}
	return reads, nil
}

// unchanged errs when a thing in the repository may have changed since then: by the time of its last change, which no program sets back, and for
// one that is not there by that of the nearest thing above it.
func (r *goPassRepo) unchanged(what string, since time.Time) error {
	// A stat of the top rests on its kind and mode alone, and programs that touch neither still move its times: a file renamed in it, its mtime set.
	// Limit: a mode of the top changed and changed back within one run is not seen.
	if what == "stat ." {
		in, err := r.input(what)
		if err == nil && in.Is != r.top {
			err = fmt.Errorf("%s changed during the run", base.ShownName(r.w.Root))
		}
		return err
	}
	_, rel, _ := strings.Cut(what, " ")
	at := r.w.Root + "/" + rel
	if rel == ".git" {
		return nil
	}
	if p, err := r.in.Find(at); err != nil {
		return err
	} else if !p.There {
		at = p.Near
	}
	st, err := r.w.FS.Lstat(at)
	if err != nil {
		return err
	}
	if st.ChangeTime.IsZero() || !st.ChangeTime.Before(since) {
		return fmt.Errorf("%s changed during the run", base.ShownName(at))
	}
	return nil
}
