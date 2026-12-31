package update

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Incoming is one release of the clone, its Go tree laid down whole and its ai-dlc-update built.
type Incoming struct{ Commit, Tree, Dir, Launch string }

// IncomingNoTree is the error of IncomingBuild when the ref resolves and holds no Go tree.
var IncomingNoTree = errors.New("the release has no Go tree")

// IncomingBuildError is the error of IncomingBuild when the tree is there and its ai-dlc-update does not compile. A
// build that could not be run at all is another error.
type IncomingBuildError struct{ Output string }

func (e *IncomingBuildError) Error() string {
	return "the release does not build, " + e.Output
}

// The outcomes of IncomingSafe.
const (
	IncomingOK          = "ok"
	IncomingEdited      = "edited"
	IncomingAbsent      = "no-go-tree"
	IncomingBuildFailed = "build-failed"
	IncomingRunFailed   = "run-failed"
)

// IncomingVerdict says whether the project's Go tree may be replaced. Paths, with "edited", are the
// project's paths that differ, are missing or are extra. Detail holds the remedy.
type IncomingVerdict struct {
	Outcome string
	Paths   []string
	Detail  string
}

const (
	incomingDir   = "ai-dlc-incoming" // in the git directory of the repository of releases
	incomingUse   = "use."            // a tree's id and a process id: that process may start the tree's programs
	incomingPart  = "part."           // a process id: a tree being laid down
	incomingRun   = "run."            // a process id: where a built program is tried
	incomingWait  = 10 * time.Minute
	incomingFirst = "ai-dlc-update"
)

// incomingHome is where scratch trees of the repository go.
func incomingHome(d *Dist) (string, error) {
	out := d.Git(nil, "rev-parse", "--git-common-dir")
	at := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || at == "" {
		return "", fmt.Errorf("%s has no git directory%s", base.ShownName(d.dir), distSaid(out))
	}
	at, err := base.PhysicalPath(d.w.FS, d.real, at)
	return at + "/" + incomingDir, err
}

// incomingHave is every file below rel in p, a link by the text it holds.
func incomingHave(p Proj, rel string) (map[string]incomingFile, error) {
	have := map[string]incomingFile{}
	var walk func(at, name string) error
	walk = func(at, name string) error {
		info, err := p.w.FS.Lstat(at)
		if err != nil {
			return err
		}
		switch {
		case info.IsLink:
			to, err := p.w.FS.Readlink(at)
			if err != nil {
				return err
			}
			have[name] = incomingFile{"link", projBlobID([]byte(to))}
		case info.IsRegular:
			data, err := p.w.FS.ReadFile(at)
			if err != nil {
				return err
			}
			kind := "file"
			if info.Mode&0o111 != 0 {
				kind = "program"
			}
			have[name] = incomingFile{kind, projBlobID(data)}
		case info.IsDir:
			names, err := p.w.FS.ReadDir(at)
			if err != nil {
				return err
			}
			for _, n := range names {
				if err := walk(at+"/"+n, strings.TrimPrefix(name+"/"+n, "/")); err != nil {
					return err
				}
			}
		default:
			have[name] = incomingFile{kind: "other"}
		}
		return nil
	}
	info, present, err := p.Lstat(rel)
	if err != nil || !present {
		return have, err
	}
	if !info.IsDir {
		return nil, fmt.Errorf("%s is not a directory", base.ShownName(rel))
	}
	return have, walk(p.root+"/"+rel, "")
}

// IncomingBuild lays the Go tree of any ref of the clone down at a place of its own and builds its ai-dlc-update there; the
// release's other programs are built when they are first called, or by IncomingSafe. The place
// is kept while a process that asked for it lives; a later call removes the ones nobody uses.
func IncomingBuild(w base.World, d *Dist, ref string) (Incoming, error) {
	commit, err := d.Commit(ref)
	if err != nil {
		return Incoming{}, err
	}
	tree, present, err := d.Blob(commit, incomingGo)
	if err != nil {
		return Incoming{}, err
	}
	files, err := d.Files(commit)
	if err != nil {
		return Incoming{}, err
	}
	if !present || len(incomingWant(files)) == 0 {
		return Incoming{}, IncomingNoTree
	}
	home, err := incomingHome(d)
	if err != nil {
		return Incoming{}, err
	}
	in := Incoming{Commit: commit, Tree: tree, Dir: home + "/" + tree, Launch: home + "/" + tree + "/launch"}
	if err := incomingLay(w, d, home, in, files); err != nil {
		return Incoming{}, fmt.Errorf("the Go tree of %s could not be laid down: %w", base.ShownName(ref), err)
	}
	if err := in.build(w, incomingFirst); err != nil {
		return Incoming{}, err
	}
	return in, nil
}

// build builds one program of the tree. Only a build that failed where another works is an IncomingBuildError; one that could
// not be run says nothing about the release.
func (i Incoming) build(w base.World, program string) error {
	cache := incomingCache(w)
	out := w.Run(base.Cmd{Dir: i.Dir, Argv: []string{i.Launch, "--build", program}, Unset: append(DistGitVars(), "AI_DLC_ENTRY_DIR"), Env: cache, Timeout: incomingWait})
	said := base.TrimSpaceC(string(out.Stderr))
	switch {
	case out.Err != nil:
		return fmt.Errorf("the build of %s of the release %s could not be run: %w", program, i.Commit, shownErr(out.Err))
	case out.Exit == 0:
		return nil
	case out.Exit != 1:
		if said == "" { // the exits of launch's build
			said = map[int]string{2: "no Go of the version it asks for is on the path", 3: "the build cache cannot be written"}[out.Exit]
		}
		return fmt.Errorf("%s of the release %s could not be built here (exit %d): %s", program, i.Commit, out.Exit, base.ShownName(said))
	}
	// The launcher prints nothing for a build that failed; it keeps the compiler's words beside the program.
	if len(cache) == 1 {
		_, at, _ := strings.Cut(cache[0], "=")
		if text, err := w.FS.ReadFile(at + "/" + keyHash([]byte(i.Dir)) + "/" + program + ".failed"); err == nil {
			said = base.TrimSpaceC(string(text))
		}
	}
	if said == "" {
		said = "the compiler's words were not kept; to see them, run `" + nextQuote(i.Launch) + " " + program + "`"
	}
	said = base.ShownName(said) // the compiler's words are lines of their own
	if err := i.buildsHere(w, cache); err != nil {
		return fmt.Errorf("%s of the release %s could not be built, and neither can the smallest program be built here (%w): %s", program, i.Commit, err, said)
	}
	return &IncomingBuildError{program + ": " + said}
}

// buildsHere has the release's launcher build a program that has nothing in it. Go ends alike for a fault of the source and
// for a cache or a disk it cannot write, or a Go older than the release asks for; only the first builds here.
func (i Incoming) buildsHere(w base.World, cache []string) (err error) {
	room := path.Dir(i.Dir) + "/" + incomingRun + strconv.Itoa(w.Pid)
	at := room + "/small"
	w.AtExit(func(w base.World) { _ = distRemoveTree(w, room) })
	defer func() { err = errors.Join(err, distRemoveTree(w, room)) }()
	launch, err := w.FS.ReadFile(i.Launch)
	if err != nil {
		return err
	}
	mod, err := w.FS.ReadFile(i.Dir + "/go.mod")
	if err != nil && !base.NothingThere(err) {
		return err
	}
	if err := w.FS.Mkdir(at+"/cmd/"+incomingFirst, 0o755); err != nil {
		return err
	}
	for _, f := range []struct {
		name, text string
		mode       uint32
	}{{"launch", string(launch), 0o755}, {"go.mod", "module small\n" + incomingGoLine(string(mod)), 0o644}, {"cmd/" + incomingFirst + "/main.go", "package main\n\nfunc main() {}\n", 0o644}} {
		if err := w.FS.WriteFile(at+"/"+f.name, []byte(f.text), f.mode); err != nil {
			return err
		}
	}
	out := w.Run(base.Cmd{Dir: at, Argv: []string{at + "/launch", "--build", incomingFirst}, Unset: append(DistGitVars(), "AI_DLC_ENTRY_DIR"), Env: cache, Timeout: incomingWait})
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("its build ended with %d%s", out.Exit, distSaid(out))
	}
	return nil
}

// incomingLay puts the tree at its place unless it stands there whole, under one lock for all of them.
func incomingLay(w base.World, d *Dist, home string, in Incoming, files []DistFile) error {
	if err := w.FS.Mkdir(home, 0o755); err != nil {
		return err
	}
	unlock, err := w.Lock(base.LockSpec{Dir: home + "/lock", Wait: incomingWait})
	if err != nil {
		return err
	}
	defer unlock()
	use := home + "/" + incomingMarkName(in.Tree, w.Pid)
	started, _ := w.Alive(w.Pid)
	if err := w.FS.WriteFile(use, []byte(incomingStart(started)), 0o644); err != nil {
		return err
	}
	w.AtExit(func(w base.World) { _ = w.FS.Remove(use) })
	others, err := incomingSweep(w, home)
	if err != nil {
		return err
	}
	want := incomingWant(files)
	p, err := ProjOpen(w, home)
	if err != nil {
		return err
	}
	if _, there, err := p.Lstat(in.Tree); err != nil {
		return err
	} else if there {
		have, err := incomingHave(p, in.Tree)
		if names, _ := incomingDiff(have, want); err == nil && len(names) == 0 {
			return nil
		}
		if others[in.Tree] {
			return fmt.Errorf("%s is damaged, and another process that is running may be using it: run this again when that has ended", base.ShownName(in.Dir))
		}
		if err := distRemoveTree(w, in.Dir); err != nil {
			return err
		}
	}
	part := home + "/" + incomingPart + strconv.Itoa(w.Pid)
	w.AtExit(func(w base.World) { _ = distRemoveTree(w, part) })
	if err := incomingWrite(w, d, part, files); err != nil {
		return errors.Join(err, distRemoveTree(w, part))
	}
	return w.FS.Rename(part, in.Dir)
}

// incomingWrite writes the Go tree below part, bytes and run bits as the release holds them.
func incomingWrite(w base.World, d *Dist, part string, files []DistFile) error {
	var mine []DistFile
	var ids []string
	made := map[string]bool{}
	for _, f := range files {
		if strings.HasPrefix(f.Path, incomingGo+"/") {
			mine, ids = append(mine, f), append(ids, f.Blob)
		}
	}
	out := d.Git([]byte(strings.Join(ids, "\n")+"\n"), "cat-file", "--batch")
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("its files could not be read%s", distSaid(out))
	}
	blobs, err := record.GitBatchBlobs(out.Stdout, ids)
	if err != nil {
		return err
	}
	for i, f := range mine {
		mode := uint32(0o644)
		switch incomingKind(f.Mode) {
		case "program":
			mode = 0o755
		case "file":
		default:
			return fmt.Errorf("%s is not a plain file in the release", base.ShownName(f.Path))
		}
		at := part + "/" + strings.TrimPrefix(f.Path, incomingGo+"/")
		if dir := path.Dir(at); !made[dir] {
			if err := w.FS.Mkdir(dir, 0o755); err != nil {
				return err
			}
			made[dir] = true
		}
		if err := w.FS.WriteFile(at, blobs[i], mode); err != nil {
			return err
		}
	}
	return nil
}

// incomingSweep removes what no living process uses: marks of processes that ended, trees without a mark, and
// what a process that ended left half made. Where it cannot tell whether a process lives, what that process marked
// stays. Others is the trees another process may be using. It is called under the lock, and what it removes it names
// itself, from home and from an id or a process number that it has checked.
func incomingSweep(w base.World, home string) (others map[string]bool, err error) {
	names, err := w.FS.ReadDir(home)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	others = map[string]bool{}
	for _, name := range names {
		tree, pid, ok := incomingMark(name)
		if !ok {
			continue
		}
		if pid == 0 { // whose it is cannot be told
			used[tree], others[tree] = true, true
			continue
		}
		at := home + "/" + incomingMarkName(tree, pid)
		text, err := base.ReadPlain(w.FS, at)
		if base.NothingThere(err) {
			continue // its process took it away just now
		}
		if err != nil {
			return nil, err
		}
		started, alive := w.Alive(pid)
		if incomingEnded(string(text), started, alive) {
			if err := w.FS.Remove(at); err != nil {
				return nil, err
			}
			continue
		}
		used[tree] = true
		others[tree] = others[tree] || pid != w.Pid
	}
	for _, name := range names {
		if distIsID(name) && !used[name] {
			if err := distRemoveTree(w, home+"/"+name); err != nil {
				return nil, err
			}
		}
		for _, prefix := range []string{incomingPart, incomingRun} {
			digits, ok := strings.CutPrefix(name, prefix)
			pid := incomingPid(digits)
			if !ok || pid == 0 {
				continue
			}
			if _, alive := w.Alive(pid); alive && pid != w.Pid {
				continue
			}
			if err := distRemoveTree(w, home+"/"+prefix+strconv.Itoa(pid)); err != nil {
				return nil, err
			}
		}
	}
	return others, nil
}

// Command is the call of one of the release's programs on project. The variables of DistGitVars are dropped.
func (i Incoming) Command(project, program string, args ...string) base.Cmd {
	return base.Cmd{
		Dir:   project,
		Argv:  append([]string{i.Launch, program}, args...),
		Unset: append([]string{"AI_DLC_ENTRY_DIR"}, DistGitVars()...),
		Env:   []string{"AI_DLC_PROJECT_ROOT=" + project},
	}
}

// IncomingSafe is asked before the first write of a Go file into the project. It writes nothing there. The
// project's Go tree must equal, whole, that of the release its rulebook is at, of the release its update tool is
// at, or of theirs; every program of theirs must build, and its ai-dlc-update must run.
func IncomingSafe(w base.World, d *Dist, p Proj, stamp Stamp, theirs string) (IncomingVerdict, error) {
	place, ok := base.MapToInstalled(incomingGo)
	if !ok {
		return IncomingVerdict{}, errors.New("the Go tree has no place in a project")
	}
	tool, err := stamp.Machinery()
	if err != nil {
		return IncomingVerdict{}, err
	}
	if stamp.Commit.Value == "" {
		return IncomingVerdict{}, errors.New("the stamp names no commit")
	}
	have, err := incomingHave(p, place)
	if err != nil {
		return IncomingVerdict{}, err
	}
	// The words are about the nearest release, the one with the fewest differences; the stamped ones win a tie.
	var names []string
	var why map[string]string
	near := ""
	var programs []string // of theirs
	for _, ref := range []string{tool, stamp.Commit.Value, theirs} {
		commit, err := d.Commit(ref)
		if err != nil {
			return IncomingVerdict{}, err
		}
		files, err := d.Files(commit)
		if err != nil {
			return IncomingVerdict{}, err
		}
		want := incomingWant(files)
		programs = incomingPrograms(want) // theirs is the last
		if ref == theirs && len(want) == 0 {
			return IncomingVerdict{Outcome: IncomingAbsent, Detail: IncomingNoTree.Error() + ", so there is no Go file to write"}, nil
		}
		if n, w := incomingDiff(have, want); near == "" || len(n) < len(names) {
			names, why, near = n, w, ref
		}
	}
	if len(names) > 0 {
		v := IncomingVerdict{Outcome: IncomingEdited}
		var lines []string
		for _, n := range names {
			at := place + "/" + n
			v.Paths = append(v.Paths, at)
			lines = append(lines, base.ShownName(at)+" "+why[n])
		}
		v.Detail = "the project's Go files are not, all of them, those of the releases it is stamped with nor of the incoming one. Against the nearest, " + base.ShownName(near) + ": " + strings.Join(lines, "; ") +
			". " + applyGoMend(why, applyGoPut(d.real, near, place), place) + ", and run this again"
		return v, nil
	}
	in, err := IncomingBuild(w, d, theirs)
	if err == nil {
		for _, program := range programs {
			if err = in.build(w, program); err != nil {
				break
			}
		}
	}
	var broken *IncomingBuildError
	switch {
	case errors.As(err, &broken):
		return IncomingVerdict{Outcome: IncomingBuildFailed, Detail: broken.Error()}, nil
	case err != nil:
		return IncomingVerdict{}, err
	}
	why1, err := incomingTry(w, d, in)
	if err != nil {
		return IncomingVerdict{}, err
	}
	if why1 != "" {
		return IncomingVerdict{Outcome: IncomingRunFailed, Detail: why1}, nil
	}
	return IncomingVerdict{Outcome: IncomingOK}, nil
}

// incomingTry runs the built program on a small tree of its own that is at theirs' version, and says what is wrong
// with its answer; "" when it is right. The project has no part in it.
func incomingTry(w base.World, d *Dist, in Incoming) (wrong string, err error) {
	text, present, err := d.Show(in.Commit, "VERSION")
	if err != nil {
		return "", err
	}
	version := base.TrimSpaceC(string(text))
	if !present || !stampVersion(version) {
		return "", errors.New("the release does not say which version it is")
	}
	at := path.Dir(in.Dir) + "/" + incomingRun + strconv.Itoa(w.Pid)
	w.AtExit(func(w base.World) { _ = distRemoveTree(w, at) })
	defer func() { err = errors.Join(err, distRemoveTree(w, at)) }()
	for _, dir := range []string{"root/core/skills/ai-dlc", "home", "tmp"} {
		if err := w.FS.Mkdir(at+"/"+dir, 0o755); err != nil {
			return "", err
		}
	}
	if err := w.FS.WriteFile(at+"/root/VERSION", text, 0o644); err != nil {
		return "", err
	}
	c := in.Command(at+"/root", incomingFirst, "version")
	c.Dir, c.Timeout = at+"/tmp", incomingWait
	c.Unset = append(c.Unset, "CLAUDE_PROJECT_DIR")
	c.Env = append(c.Env, "HOME="+at+"/home", "TMPDIR="+at+"/tmp")
	c.Env = append(c.Env, incomingCache(w)...)
	out := w.Run(c)
	if out.Err != nil {
		return "", fmt.Errorf("the release's program could not be tried: %w", shownErr(out.Err))
	}
	if out.Exit != 0 || string(out.Stdout) != version+"\n" {
		return fmt.Sprintf("the release's program was asked for its version, %s, and answered %q with exit %d%s", version, out.Stdout, out.Exit, distSaid(out)), nil
	}
	return "", nil
}

// incomingCache names the user's own build cache, so the program that is tried on a HOME of its own is the one that
// was built and will run.
func incomingCache(w base.World) []string {
	at := w.Env("AI_DLC_GO_CACHE")
	if home := w.Env("HOME"); at == "" && home != "" {
		at = home + "/.cache/ai-dlc/go-build"
	}
	if at == "" {
		return nil
	}
	return []string{"AI_DLC_GO_CACHE=" + at}
}
