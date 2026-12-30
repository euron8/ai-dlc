package base

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The commands that a process's Worlds start are counted in the file that its environment names, git apart from the others. With no
// name, and with a file that is not there, nothing is written and the commands run all the same.
func TestStartsAreCounted(t *testing.T) {
	const child = "AI_DLC_STARTS_CHILD"
	if os.Getenv(child) != "" {
		run := OSRun(t.TempDir())
		for _, argv := range [][]string{{"true"}, {"git", "--version"}, {"/no/such/program"}, {"sh", "-c", "true; true"}} {
			if out := run(Cmd{Argv: argv}); (out.Err != nil) != (argv[0] == "/no/such/program") || out.Exit > 0 {
				t.Errorf("%v: %+v", argv, out)
			}
		}
		if _, there := OSAlive(os.Getpid()); !there {
			t.Error("this process is said to be gone")
		}
		return
	}
	t.Parallel()
	dir := t.TempDir()
	file, none := filepath.Join(dir, "starts"), filepath.Join(dir, "none")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	env := commandEnv(os.Environ(), []string{StartsFileEnv}, nil)
	for _, c := range []struct{ name, want string }{{file, ".g.."}, {none, ".g.."}, {"", ".g.."}} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestStartsAreCounted$")
		cmd.Env = append(env, child+"=1")
		if c.name != "" {
			cmd.Env = append(cmd.Env, StartsFileEnv+"="+c.name)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("with %q: %v %s", c.name, err, out)
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != c.want {
			t.Errorf("with %q: counted %q, %v, want %q", c.name, got, err, c.want)
		}
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
		t.Errorf("files that were made: %v %v", left, err)
	}
}
