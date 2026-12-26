package release

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// testDirEnv names the directory that holds the home and the temporary directory of these tests.
const testDirEnv = "AI_DLC_RELEASE_TEST_DIR"

// testSh starts every stand-in program of these tests: it refuses a home that is not under that directory.
const testSh = "#!/bin/sh\ncase \"${" + testDirEnv + ":-none}:$HOME\" in \"${" + testDirEnv + ":-}:${" + testDirEnv + ":-}\"/*) ;; *) echo \"stand-in: HOME is $HOME\" >&2; exit 97 ;; esac\n"

func TestStandInsRefuseAnotherHome(t *testing.T) {
	for _, c := range []struct {
		home string
		exit int
	}{{os.Getenv("HOME"), 0}, {t.TempDir(), 0}, {"/nowhere", 97}, {"", 97}} {
		cmd := exec.Command("/bin/sh", "-c", testSh)
		cmd.Dir, cmd.Env = t.TempDir(), append(basetest.CleanEnv(), "HOME="+c.home)
		out, _ := cmd.CombinedOutput()
		if got := cmd.ProcessState.ExitCode(); got != c.exit {
			t.Errorf("home %q: exit %d, want %d: %s", c.home, got, c.exit, out)
		}
	}
}

// TestMain gives every program these tests start a home and a temporary directory of the tests' own, so
// that none reads or writes the user's. A test's own copy of this program keeps those of the test.
func TestMain(m *testing.M) {
	if dir := os.Getenv(testDirEnv); dir != "" {
		if !strings.HasPrefix(os.Getenv("HOME"), dir+"/") {
			fmt.Fprintln(os.Stderr, "a copy of the test program was started with another home")
			os.Exit(2)
		}
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "release-tests")
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, d := range []string{"/home", "/tmp"} {
		if err := os.Mkdir(dir+d, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	for name, value := range map[string]string{"HOME": dir + "/home", "TMPDIR": dir + "/tmp", testDirEnv: dir} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
