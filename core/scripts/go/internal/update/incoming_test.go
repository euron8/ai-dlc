package update

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// fakeLaunch stands for the release's own: it builds when the tree holds no file `broken`, and its version is what
// the root it is given says, unless the tree says otherwise.
const fakeLaunch = `#!/bin/bash
src="$(cd "$(dirname "$0")" && pwd -P)"
if [ "$1" = --build ]; then
  [ ! -e "$src/broken" ] || exit 1 # the real one says nothing either
  [ "$2" = ai-dlc-update ] || [ ! -e "$src/cmd/$2/broken" ] || exit 1
  [ ! -e "$src/nogo" ] || exit "$(cat "$src/nogo")"
  exit 0
fi
[ "$1 $2" = "ai-dlc-update version" ] || exit 7
[ -z "${GIT_DIR+x}${AI_DLC_ENTRY_DIR+x}${CLAUDE_PROJECT_DIR+x}" ] || exit 8
case "$HOME" in "$(dirname "$src")"/run.*) ;; *) exit 9 ;; esac
[ ! -e "$src/exits" ] || { cat "$AI_DLC_PROJECT_ROOT/VERSION"; exit "$(cat "$src/exits")"; }
[ ! -e "$src/says" ] || { cat "$src/says"; exit 0; }
cat "$AI_DLC_PROJECT_ROOT/VERSION"
`

// releases makes a commit for each set of files, the Go tree of each whole, and returns their ids.
func releases(t *testing.T, w base.World, dir string, trees ...map[string]string) []string {
	t.Helper()
	must(t, os.MkdirAll(dir, 0o755))
	git(t, w, dir, "init", "-q", "-b", "main")
	var ids []string
	for i, tree := range trees {
		must(t, os.RemoveAll(filepath.Join(dir, "core")))
		put(t, dir, "VERSION", "1.0."+string(rune('0'+i))+"\n")
		put(t, dir, "core/other", "not Go")
		for name, text := range tree {
			put(t, dir, incomingGo+"/"+name, text)
			if name == "launch" {
				must(t, os.Chmod(filepath.Join(dir, incomingGo, name), 0o755))
			}
		}
		git(t, w, dir, "add", "-A")
		git(t, w, dir, "commit", "-qm", "r")
		ids = append(ids, git(t, w, dir, "rev-parse", "HEAD"))
	}
	return ids
}

func goTree(more ...string) map[string]string {
	tree := map[string]string{"launch": fakeLaunch, "go.mod": "module m\n", "a/f.go": "package a\n", "a/empty": "", "é/no end": "x"}
	for i := 0; i < len(more); i += 2 {
		tree[more[i]] = more[i+1]
	}
	return tree
}

func safeStamp(commit, skill string) Stamp {
	s := Stamp{Commit: StampField{commit, true}}
	if skill != "" {
		s.SkillCommit = StampField{skill, true}
	}
	return s
}

func TestIncomingBuild(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	dir := filepath.Join(filepath.Dir(w.Root), "dist")
	id := releases(t, w, dir, goTree(), goTree("a/f.go", "package a // moved\n"), map[string]string{}, goTree("broken", "x"))
	d := DistOpen(w, dir)
	one, err := IncomingBuild(w, d, id[0])
	must(t, err)
	home := filepath.Join(dir, ".git", incomingDir)
	if one.Dir != filepath.Join(home, one.Tree) || one.Launch != one.Dir+"/launch" || one.Commit != id[0] || one.Tree != git(t, w, dir, "rev-parse", id[0]+":"+incomingGo) {
		t.Errorf("%+v", one)
	}
	p, err := ProjOpen(w, home)
	must(t, err)
	files, _ := d.Files(id[0])
	whole := func(tree string) bool {
		have, err := incomingHave(p, tree)
		must(t, err)
		names, _ := incomingDiff(have, incomingWant(files))
		return len(names) == 0
	}
	if !whole(one.Tree) {
		t.Error("the tree laid down is not the release's")
	}
	// Both releases stand while this process lives, and a second call for one leaves it as it is.
	before, _ := os.Stat(one.Launch)
	two, err := IncomingBuild(w, d, id[1])
	must(t, err)
	again, err := IncomingBuild(w, d, id[0][:12])
	after, _ := os.Stat(one.Launch)
	if err != nil || again != one || !os.SameFile(before, after) || !whole(one.Tree) || two.Dir == one.Dir {
		t.Errorf("a second call: %+v %v", again, err)
	}
	out := w.Run(one.Command(w.Root, "ai-dlc-update", "nothing"))
	if out.Exit != 7 {
		t.Errorf("the first tree's program does not run: %d %s", out.Exit, out.Stderr)
	}
	// A damaged tree is made again.
	put(t, one.Dir, "a/f.go", "changed")
	put(t, one.Dir, "extra", "x")
	if _, err := IncomingBuild(w, d, id[0]); err != nil || !whole(one.Tree) {
		t.Errorf("a damaged tree: %v, whole %v", err, whole(one.Tree))
	}

	if _, err := IncomingBuild(w, d, id[2]); !errors.Is(err, IncomingNoTree) {
		t.Errorf("a release with no Go tree: %v", err)
	}
	var broken *IncomingBuildError
	if _, err := IncomingBuild(w, d, id[3]); !errors.As(err, &broken) || !strings.Contains(broken.Output, "ai-dlc-update: the compiler's words were not kept") {
		t.Errorf("a release that does not build: %v", err)
	}
	if _, err := IncomingBuild(w, d, "nope"); err == nil || errors.Is(err, IncomingNoTree) || errors.As(err, &broken) {
		t.Errorf("a ref that is not there: %v", err)
	}
	must(t, os.RemoveAll(two.Dir))                      // a tree that stands whole needs no object
	must(t, os.MkdirAll(two.Dir+"/empty/below", 0o755)) // what an interrupted removal can leave
	if _, err := IncomingBuild(w, d, id[1]); err != nil {
		t.Errorf("over empty directories: %v", err)
	}
	must(t, os.RemoveAll(two.Dir))
	put(t, home, two.Tree, "a file in its place")
	if _, err := IncomingBuild(w, d, id[1]); err != nil {
		t.Errorf("over a file: %v", err)
	}
	must(t, os.RemoveAll(two.Dir))
	aside(t, object(dir, git(t, w, dir, "rev-parse", id[1]+":"+incomingGo+"/a/f.go")), func() {
		if _, err := IncomingBuild(w, DistOpen(w, dir), id[1]); err == nil || errors.Is(err, IncomingNoTree) {
			t.Errorf("a release with an object gone: %v", err)
		}
	})

	if _, err := IncomingBuild(w, d, id[1]); err != nil {
		t.Errorf("with the object back: %v", err)
	}

	// Another process: it clears what the dead left and keeps what the living use.
	started := time.Unix(1000, 0)
	for pid, alive := range map[int]bool{501: true, 502: false, 503: true} {
		if alive {
			c.SetAlive(pid, started)
		}
	}
	tree := func(ch string) string { return strings.Repeat(ch, 40) }
	for name, text := range map[string]string{"use." + tree("a") + ".501": "1000\n", "use." + tree("b") + ".502": "1000\n", "use." + tree("c") + ".503": "998\n"} {
		put(t, home, name, text)
	}
	c.SetAlive(504, time.Time{}) // it lives, and the system does not say since when
	c.SetAlive(505, started)
	for name, text := range map[string]string{"use." + tree("5") + ".504": "1000\n", "use." + tree("6") + ".505": "unknown\n", "use." + tree("7") + ".505": "", "use." + tree("8") + ".x": "1000\n",
		"use." + tree("9") + ".+502": "1000\n", "use." + tree("4"): ""} {
		must(t, os.MkdirAll(filepath.Join(home, name[4:44], "in"), 0o755))
		put(t, home, name, text)
	}
	for _, name := range []string{tree("a"), tree("b"), tree("c"), tree("d"), "part.501", "part.502", "run.502", "not ours", "part.x"} {
		must(t, os.MkdirAll(filepath.Join(home, name, "in"), 0o755))
	}
	must(t, os.MkdirAll(filepath.Join(home, "..", "beside", tree("e")), 0o755))
	if _, err := IncomingBuild(w, d, id[0]); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{tree("a"): true, tree("b"): false, tree("c"): false, tree("d"): false, "part.501": true, "part.502": false, "run.502": false,
		tree("5"): true, tree("6"): true, tree("7"): true, tree("8"): true, tree("9"): true, tree("4"): true, "use." + tree("5") + ".504": true,
		"not ours": true, "part.x": true, one.Tree: true, two.Tree: true, "use." + tree("a") + ".501": true, "use." + tree("b") + ".502": false, "../beside/" + tree("e"): true} {
		if _, err := os.Stat(filepath.Join(home, name)); (err == nil) != want {
			t.Errorf("%s is there: %v, want %v", name, err == nil, want)
		}
	}
	put(t, home, "use."+one.Tree+".501", "1000\n")
	put(t, one.Dir, "extra", "x")
	if _, err := IncomingBuild(w, d, id[0]); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("a damaged tree that another process uses: %v", err)
	}
	shut := filepath.Join(one.Dir, "日") // it is listed last, when every file of the release was found
	must(t, os.Remove(filepath.Join(one.Dir, "extra")))
	must(t, os.Mkdir(shut, 0))
	defer func() { must(t, os.Chmod(shut, 0o755)) }()
	if _, err := IncomingBuild(w, d, id[0]); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("a tree with more in it that cannot be read: %v", err)
	}
}

func TestIncomingBuildTogether(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	dir := filepath.Join(filepath.Dir(w.Root), "dist")
	id := releases(t, w, dir, goTree(), goTree("a/f.go", "package a // moved\n"))
	var wait sync.WaitGroup
	for i := 0; i < 6; i++ {
		c.SetAlive(600+i, time.Unix(1000, 0))
		wait.Add(1)
		go func() {
			defer wait.Done()
			q := w
			q.Pid = 600 + i
			q.Lock = base.OSLock(os.Getpid(), base.OSAlive)
			d := DistOpen(q, dir)
			in, err := IncomingBuild(q, d, id[i%2])
			if err != nil {
				t.Errorf("%d: %v", i, err)
				return
			}
			p, _ := ProjOpen(q, filepath.Dir(in.Dir))
			have, err := incomingHave(p, in.Tree)
			files, _ := d.Files(id[i%2])
			if names, _ := incomingDiff(have, incomingWant(files)); err != nil || len(names) != 0 {
				t.Errorf("%d: the tree is not whole: %v %v", i, names, err)
			}
		}()
	}
	wait.Wait()
}

func TestIncomingSafe(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	w = inheriting(w, "CLAUDE_PROJECT_DIR=/not/this")
	dir := filepath.Join(filepath.Dir(w.Root), "dist")
	dropped := goTree("a/f.go", "package a // new\n")
	delete(dropped, "a/empty")
	id := releases(t, w, dir, goTree(), goTree("a/f.go", "package a // tool\n"), dropped, map[string]string{},
		goTree("broken", "x"), goTree("exits", "2"), goTree("says", "9.9.9\n"), goTree("a/f.go", "package a // far\n"), goTree("cmd/ai-dlc-hook/broken", "x"), goTree("nogo", "2"), goTree("nogo", "3"))
	base0, tool, theirs, none, broken, exits, says, hook, noGo, noCache := id[0], id[1], id[2], id[3], id[4], id[5], id[6], id[8], id[9], id[10]
	d := DistOpen(w, dir)
	place := "scripts/ai-dlc/go/"
	for _, row := range []struct {
		name                 string
		from                 map[string]string // the project's Go tree
		change               func(root string)
		commit, skill, wants string
		outcome              string // "" for an error
		paths                string
	}{
		{"at the rulebook's release", goTree(), nil, base0, "", theirs, IncomingOK, ""},
		{"at the tool's release", goTree("a/f.go", "package a // tool\n"), nil, base0, tool, theirs, IncomingOK, ""},
		{"at theirs already", dropped, nil, base0, tool, theirs, IncomingOK, ""},
		{"no tree, and none at its release", map[string]string{}, nil, none, "", theirs, IncomingOK, ""},
		{"at a release the stamp does not name", goTree("a/f.go", "package a // far\n"), nil, base0, tool, theirs, IncomingEdited, "a/f.go"},
		{"edited", goTree("a/f.go", "mine"), nil, base0, "", theirs, IncomingEdited, "a/f.go"},
		{"edited, and theirs drops the file", goTree("a/empty", "mine"), nil, base0, "", theirs, IncomingEdited, "a/empty"},
		{"missing", goTree(), func(r string) { must(t, os.Remove(r+"go.mod")) }, base0, "", theirs, IncomingEdited, "go.mod"},
		{"extra", goTree(".DS_Store", "x"), nil, base0, "", theirs, IncomingEdited, ".DS_Store"},
		{"a mix of two releases", goTree("a/f.go", "package a // new\n"), nil, base0, "", theirs, IncomingEdited, "a/f.go"},
		{"no tree, and its release has one", map[string]string{}, nil, base0, "", theirs, IncomingEdited, "a/f.go go.mod launch é/no end"},
		{"the run bit is gone", goTree(), func(r string) { must(t, os.Chmod(r+"launch", 0o644)) }, base0, "", theirs, IncomingEdited, "launch"},
		{"a link in a file's place", goTree(), func(r string) { must(t, os.Remove(r+"a/f.go")); must(t, os.Symlink("empty", r+"a/f.go")) }, base0, "", theirs, IncomingEdited, "a/f.go"},
		{"a file that cannot be read", goTree(), func(r string) { must(t, os.Chmod(r+"a/f.go", 0)) }, base0, "", theirs, "", ""},
		{"theirs has no Go tree", goTree(), nil, base0, "", none, IncomingAbsent, ""},
		{"theirs does not build", goTree(), nil, base0, "", broken, IncomingBuildFailed, ""},
		{"a hook program of theirs that does not build", goTree(), nil, base0, "", hook, IncomingBuildFailed, ""},
		{"no Go to build theirs with", goTree(), nil, base0, "", noGo, "", ""},
		{"no cache to build theirs in", goTree(), nil, base0, "", noCache, "", ""},
		{"theirs ends with 2", goTree(), nil, base0, "", exits, IncomingRunFailed, ""},
		{"theirs says another version", goTree(), nil, base0, "", says, IncomingRunFailed, ""},
		{"theirs does not resolve", goTree(), nil, base0, "", "nope", "", ""},
		{"the rulebook's release does not resolve", goTree(), nil, "nope", tool, theirs, "", ""},
		{"the tool's release does not resolve", goTree(), nil, base0, "nope", theirs, "", ""},
	} {
		root := filepath.Join(filepath.Dir(w.Root), "project")
		must(t, os.RemoveAll(root))
		must(t, os.MkdirAll(root, 0o755))
		for name, text := range row.from {
			put(t, root, place+name, text)
			if name == "launch" {
				must(t, os.Chmod(filepath.Join(root, place, name), 0o755))
			}
		}
		if row.change != nil {
			row.change(filepath.Join(root, place) + "/")
		}
		p, err := ProjOpen(w, root)
		must(t, err)
		v, err := IncomingSafe(w, d, p, safeStamp(row.commit, row.skill), row.wants)
		if left, _ := filepath.Glob(filepath.Join(dir, ".git", incomingDir, incomingRun+"*")); len(left) != 0 {
			t.Errorf("%s: it left %v", row.name, left)
		}
		if v.Outcome != row.outcome || (err != nil) != (row.outcome == "") {
			t.Errorf("%s: %+v, %v", row.name, v, err)
		}
		if got := strings.ReplaceAll(strings.Join(v.Paths, " "), place, ""); got != row.paths {
			t.Errorf("%s: names %q, want %q", row.name, got, row.paths)
		}
		if (v.Detail == "") != (row.outcome == IncomingOK || row.outcome == "") {
			t.Errorf("%s: says %q", row.name, v.Detail)
		}
		if row.name == "extra" && !strings.Contains(v.Detail, place+".DS_Store is no file of that release") {
			t.Errorf("the extra file is not named with what to do: %s", v.Detail)
		}
	}
	unknown := safeStamp(base0, "")
	unknown.SkillCommit.Present = true
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	if v, err := IncomingSafe(w, d, p, unknown, theirs); err == nil {
		t.Errorf("a tool line that names nothing: %+v", v)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".git", incomingDir, "run.*")); len(left) != 0 {
		t.Errorf("trying a program left %v", left)
	}
}

// The real launcher and small programs, built inside a git directory: one that is good, and each way it is not.
func TestIncomingWithTheRealLauncher(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	launch, err := os.ReadFile("../../launch")
	must(t, err)
	dir := filepath.Join(filepath.Dir(w.Root), "dist")
	program := "package main\n\nimport \"os\"\n\nfunc main() {\n\tb, err := os.ReadFile(os.Getenv(\"AI_DLC_PROJECT_ROOT\") + \"/VERSION\")\n\tif err != nil {\n\t\tos.Exit(2)\n\t}\n\tos.Stdout.Write(b)\n}\n"
	tree := func(more ...string) map[string]string {
		m := map[string]string{"launch": string(launch), "go.mod": "module m\n\ngo 1.27\n", "cmd/ai-dlc-update/main.go": program, "cmd/ai-dlc-hook/main.go": program}
		for i := 0; i < len(more); i += 2 {
			m[more[i]] = more[i+1]
		}
		return m
	}
	// a Go of the same first two numbers that nobody has yet: the launcher itself lets it through
	have := strings.Split(strings.TrimPrefix(strings.TrimSpace(string(w.Run(base.Cmd{Argv: []string{"go", "env", "GOVERSION"}}).Stdout)), "go"), ".")
	later := have[0] + "." + have[1] + ".9999"
	id := releases(t, w, dir, tree(), tree("cmd/ai-dlc-update/main.go", program+"nonsense\n"), tree("cmd/ai-dlc-hook/main.go", program+"nonsense\n"), tree("other.go", "package m\n"),
		tree("go.mod", "module m\n\ngo "+later+"\n"), tree("go.mod", "module m\n\ngo 1.27\n\nrequire (\n"))
	cache := filepath.Join(filepath.Dir(w.Root), "cache")
	c.SetEnv("AI_DLC_GO_CACHE", cache)
	root := filepath.Join(filepath.Dir(w.Root), "project")
	for name, text := range tree() {
		put(t, root, "scripts/ai-dlc/go/"+name, text)
	}
	must(t, os.Chmod(filepath.Join(root, "scripts/ai-dlc/go/launch"), 0o755))
	put(t, root, StampRel, "0.9.0 @ "+id[0][:9]+"\n") // the older form: the project's stamp has no part in the trial
	p, err := ProjOpen(w, root)
	must(t, err)
	s, _, err := StampRead(p)
	must(t, err)
	d := DistOpen(w, dir)
	if v, err := IncomingSafe(w, d, p, s, id[0]); err != nil || v.Outcome != IncomingOK {
		t.Errorf("a good release: %+v %v", v, err)
	}
	for i, name := range map[int]string{1: "ai-dlc-update", 2: "ai-dlc-hook"} {
		v, err := IncomingSafe(w, d, p, s, id[i])
		if err != nil || v.Outcome != IncomingBuildFailed || !strings.Contains(v.Detail, name+": ") || !strings.Contains(v.Detail, "main.go:") {
			t.Errorf("%s does not compile: %+v %v", name, v, err)
		}
	}
	if v, err := IncomingSafe(w, d, p, s, id[5]); err != nil || v.Outcome != IncomingBuildFailed {
		t.Errorf("a go.mod that is broken: %+v %v", v, err)
	}
	// What is wrong here, and not with the release, is no verdict on it.
	if v, err := IncomingSafe(w, d, p, s, id[4]); err == nil || v.Outcome != "" || !strings.Contains(err.Error(), later) {
		t.Errorf("a release that asks for a later Go: %+v %v", v, err)
	}
	path, goCache, run := "", "", w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		if goCache != "" {
			cmd.Env = append(cmd.Env, "GOCACHE="+goCache)
		}
		if path != "" {
			cmd.Env = append(cmd.Env, "PATH="+path)
		}
		return run(cmd)
	}
	d = DistOpen(w, dir)
	path = "/usr/bin:/bin"
	if v, err := IncomingSafe(w, d, p, s, id[3]); err == nil || v.Outcome != "" || !strings.Contains(err.Error(), "no Go") {
		t.Errorf("with no Go: %+v %v", v, err)
	}
	path = ""
	shut := filepath.Join(filepath.Dir(w.Root), "shut")
	must(t, os.Mkdir(shut, 0o555))
	goCache = shut // Go's own, where the launcher ends as it does for a fault of the source
	if v, err := IncomingSafe(w, d, p, s, id[3]); err == nil || v.Outcome != "" || !strings.Contains(err.Error(), "neither can the smallest program") {
		t.Errorf("with a cache of Go's that cannot be written: %+v %v", v, err)
	}
	goCache = ""
	c.SetEnv("AI_DLC_GO_CACHE", shut)
	if v, err := IncomingSafe(w, d, p, s, id[3]); err == nil || v.Outcome != "" || !strings.Contains(err.Error(), "cache") {
		t.Errorf("with a cache that cannot be written: %+v %v", v, err)
	}
	c.SetEnv("AI_DLC_GO_CACHE", cache)
	if v, err := IncomingSafe(w, d, p, s, id[3]); err != nil || v.Outcome != IncomingOK {
		t.Errorf("the same release with both: %+v %v", v, err)
	}
}

// The launcher takes every program this tree holds: IncomingSafe asks it to build each of them.
func TestLauncherKnowsEveryProgram(t *testing.T) {
	basetest.Beside(t)
	text, err := os.ReadFile("../../launch")
	must(t, err)
	dirs, err := os.ReadDir("../../cmd")
	must(t, err)
	want := map[string]incomingFile{"cmd/README": {}, "a/cmd/x/y": {}}
	for _, d := range dirs {
		want["cmd/"+d.Name()+"/main.go"], want["cmd/"+d.Name()+"/b/c.go"] = incomingFile{}, incomingFile{}
	}
	names := incomingPrograms(want)
	if len(names) != len(dirs) || len(names) < 5 {
		t.Fatalf("the programs of %d directories are %v", len(dirs), names)
	}
	line := ""
	for _, l := range strings.Split(string(text), "\n") {
		if strings.HasSuffix(l, ") shift ;;") {
			line = "|" + strings.TrimSuffix(strings.TrimSpace(l), ") shift ;;") + "|"
		}
	}
	for _, n := range names {
		if !strings.Contains(line, "|"+n+"|") {
			t.Errorf("launch does not take %s: %q", n, line)
		}
	}
}
