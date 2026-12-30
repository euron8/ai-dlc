package basetest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// PlaceEnv names the directory in which test processes make theirs. `release go-gate` and `release go-test` set it to a volume in memory;
// without it that directory is /private/tmp.
const PlaceEnv = "AI_DLC_GO_TEST_PLACE"

// processTemp is the temporary directory this process began with. A test may set TMPDIR to one that goes with the test.
var processTemp string

// The path resolver of package base reads a whole directory to learn the name an entry is stored by when it is asked
// for the entry in other letters. The system's temporary directory holds what every program has left there, thousands
// of names, and a test that spells its own directory in other letters would cost what stands beside it. So each test
// process makes its test directories in a directory of its own. A copy of the program that a test starts keeps the
// temporary directory the test gave it, while that test's process runs.
//
// On the disk any error leaves the tests in the system's temporary directory, where they answer the same and may cost more. A place that is
// given and cannot be used ends the process: no run is split between two places.
func init() {
	given := os.Getenv(PlaceEnv)
	running := func(pid int) bool { return syscall.Kill(pid, 0) != syscall.ESRCH }
	dir, err := testDir("/private/tmp", given, os.Getenv("TMPDIR"), os.Getpid(), running)
	if err == nil {
		os.Setenv("TMPDIR", dir)
	} else if given != "" {
		fmt.Fprintf(os.Stderr, "the tests cannot make their files in %s, the place that %s names: %v\n", given, PlaceEnv, err)
		os.Exit(2)
	}
	processTemp = os.TempDir()
}

// testDir is the temporary directory of process pid: tmp where a running process owns it, on the disk or on a volume in memory; else one of
// its own in the given place, or without one on the disk. What dead processes left on the disk goes in both cases.
func testDir(disk, given, tmp string, pid int, running func(pid int) bool) (string, error) {
	on := disk
	if mem := MemoryPlace(disk, os.Getuid(), tmp); mem != "" {
		on = mem
	}
	if dir, err := quietDir(on); err == nil && ownedBelow(dir, tmp, running) {
		return tmp, nil
	}
	dir, err := quietDir(disk)
	if given != "" {
		if err == nil {
			sweep(dir, pid, running)
		}
		dir, err = quietDir(given)
	}
	if err != nil {
		return "", err
	}
	return processDir(dir, pid, running)
}

// MemoryPlace is the mount point of the volume in memory, made by a run of this user, in which path lies, or "". goMemAt of package release
// gives the same form.
func MemoryPlace(disk string, uid int, path string) string {
	above := fmt.Sprintf("%s/ai-dlc-go-mem-%d/", disk, uid)
	rest, in := strings.CutPrefix(path, above)
	run, _, _ := strings.Cut(rest, "/")
	if !in || !isPid(run) {
		return ""
	}
	return above + run
}

// isPid says whether a name is the number of a process, written in the one usual way.
func isPid(name string) bool {
	n, err := strconv.Atoi(name)
	return err == nil && n > 0 && strconv.Itoa(n) == name
}

// ownedBelow says whether tmp is in dir, in the directory of a process that runs. The directory of one that has ended
// is removed by the next test process, and nothing may be made in it. A path
// spelled another way is not taken for one below dir: the process then has a directory of its own.
func ownedBelow(dir, tmp string, running func(pid int) bool) bool {
	rest, in := strings.CutPrefix(tmp, dir+"/")
	owner, _, _ := strings.Cut(rest, "/")
	pid, _ := strconv.Atoi(owner)
	return in && isPid(owner) && running(pid)
}

// quietDir makes, or finds, this user's directory under parent that holds one directory for each test process.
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

// sweep removes from dir the directories of processes that are gone, and one that has the number of this process. A process has no last
// moment to remove its own, and one that is killed leaves what its tests had made. Nothing else in dir is touched.
func sweep(dir string, pid int, running func(pid int) bool) error {
	entries, err := os.ReadDir(dir)
	for _, e := range entries {
		if n, _ := strconv.Atoi(e.Name()); isPid(e.Name()) && e.IsDir() && (n == pid || !running(n)) {
			removeLocked(filepath.Join(dir, e.Name())) // one that stays costs a name in a listing
		}
	}
	return err
}

// processDir makes the directory of process pid in dir, named by its number, and sweeps dir first.
func processDir(dir string, pid int, running func(pid int) bool) (string, error) {
	if err := sweep(dir, pid, running); err != nil {
		return "", err
	}
	own := filepath.Join(dir, strconv.Itoa(pid))
	if err := os.Mkdir(own, 0o700); err != nil {
		return "", err
	}
	return own, nil
}
