package jointest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// TestOwnPushHook: this repository's own push hook, with stand-ins for go and the two programs. A push typed outside
// the checkout, whose git directory and working tree are named from there, runs every stage in the checkout; the
// programs are given both names whole, and the Go stages are given none of the names that point git at a repository.
func TestOwnPushHook(t *testing.T) {
	basetest.Beside(t)
	p := newPushProject(t)
	text, err := os.ReadFile(filepath.Join(repoRoot(t), ".githooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	p.write(filepath.Join(p.hooks, "pre-push"), string(text))
	given, bin := filepath.Join(p.dir, ".git", "given"), filepath.Join(filepath.Dir(p.dir), "bin")
	said := "{ echo \"${0##*/} $1 $(pwd -P)\"; env | grep '^GIT_[DW]' | sort; } >> '" + given + "'\n"
	p.write(filepath.Join(bin, "go"), "#!/bin/sh\n"+said)
	p.write(filepath.Join(p.dir, "core", "scripts", "go", "go.mod"), "module x\n")
	for _, name := range []string{"push", "release"} {
		p.write(filepath.Join(p.dir, "core", "scripts", "go", "ai-"+"dlc-"+name), "#!/bin/sh\n"+said)
	}
	p.env = append(p.env, "PATH="+bin+":"+os.Getenv("PATH"))
	p.commit(p.dir)

	at := filepath.Base(p.dir)
	out, exit := p.git(filepath.Dir(p.dir), "--git-dir="+at+"/.git", "--work-tree="+at, "-c", "core.hooksPath="+p.hooks, "push", p.remote, "HEAD:refs/heads/outside")
	names := "GIT_DIR=" + p.dir + "/.git\nGIT_WORK_TREE=" + p.dir + "\n"
	check := "ai-" + "dlc-release check " + p.dir + "\n" + names // of the check, and of its look at the pushed tree
	want := "ai-" + "dlc-push " + p.remote + " " + p.dir + "\n" + names + check + "go -C " + p.dir + "\nai-" + "dlc-release release " + p.dir + "\n" + check
	if b, _ := os.ReadFile(given); exit != 0 || !p.arrived("outside") || string(b) != want {
		t.Errorf("exit %d: %s\nthe stages were given\n%s\nwant\n%s", exit, out, b, want)
	}
	for _, name := range base.GitVars() {
		if !strings.Contains(string(text), " -u "+name+" ") {
			t.Errorf("the Go tests are started with %s as the push has it", name)
		}
	}
}
