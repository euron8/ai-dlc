package basetest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// processTemp is the temporary directory this process began with. A test may set TMPDIR to one that goes with the test.
var processTemp string

// The path resolver of package base reads a whole directory to learn the name an entry is stored by when it is asked
// for the entry in other letters. The system's temporary directory holds what every program has left there, thousands
// of names, and a test that spells its own directory in other letters would cost what stands beside it. So each test
// process makes its test directories in a directory of its own. A copy of the program that a test starts keeps the
// temporary directory the test gave it, while that test's process runs.
func init() {
	defer func() { processTemp = os.TempDir() }()
	running := func(pid int) bool { return syscall.Kill(pid, 0) != syscall.ESRCH }
	dir, err := quietDir("/private/tmp")
	if err == nil && ownedBelow(dir, os.Getenv("TMPDIR"), running) {
		return
	}
	if err == nil {
		dir, err = processDir(dir, os.Getpid(), running)
	}
	if err == nil {
		os.Setenv("TMPDIR", dir)
	}
}

// ownedBelow says whether tmp is in dir, in the directory of a process that runs. The directory of one that has ended
// is removed by the next test process, and nothing may be made in it. A path
// spelled another way is not taken for one below dir: the process then has a directory of its own.
func ownedBelow(dir, tmp string, running func(pid int) bool) bool {
	rest, in := strings.CutPrefix(tmp, dir+"/")
	owner, _, _ := strings.Cut(rest, "/")
	pid, err := strconv.Atoi(owner)
	return in && err == nil && pid > 0 && running(pid)
}

// quietDir makes, or finds, this user's directory under parent that holds one directory for each test process. Any
// error leaves the tests in the system's temporary directory, where they answer the same and may cost more.
func quietDir(parent string) (string, error) {
	dir := filepath.Join(parent, fmt.Sprintf("ai-dlc-go-test-%d", os.Getuid()))
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		return "", err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); !ok || !st.IsDir() || st.Mode().Perm() != 0o700 || int(sys.Uid) != os.Getuid() {
		return "", fmt.Errorf("%s is not a directory of this user's alone", dir)
	}
	return dir, nil
}

// processDir makes the directory of process pid in dir, named by its number. A process has no last moment to remove
// its own, and one that is killed leaves what its tests had made: each new process removes those whose process is
// gone. Nothing else in dir is touched.
func processDir(dir string, pid int, running func(pid int) bool) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		n, err := strconv.Atoi(e.Name())
		if err != nil || n <= 0 || strconv.Itoa(n) != e.Name() || !e.IsDir() {
			continue
		}
		if n == pid || !running(n) {
			os.RemoveAll(filepath.Join(dir, e.Name())) // one that stays costs a name in a listing
		}
	}
	own := filepath.Join(dir, strconv.Itoa(pid))
	if err := os.Mkdir(own, 0o700); err != nil {
		return "", err
	}
	return own, nil
}
