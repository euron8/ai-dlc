package release

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

const (
	goMemLimit = 30 * time.Second // of each command that makes or removes the volume
	// goMemEvery is the time from the end of one reading of its use to the next, and the limit of each, for the loop that reads starts the
	// packages too: a df that does not end is stopped after it, which can take 2 s more.
	goMemEvery = 2 * time.Second
	hdiutil    = "/usr/bin/hdiutil"
	diskutil   = "/usr/sbin/diskutil"
	mdutil     = "/usr/bin/mdutil"
)

// useMemory has the memory that the tests hold read while they run (goTester.holds), and gives them a volume in memory for their files. It is
// called once, when the plan stands. A verb that runs in a test makes no volume and removes none; it reads the memory as any other, and so does a
// run whose volume cannot be made.
func (t *goTester) useMemory() {
	if len(t.queue) == 0 {
		return
	}
	t.hold = t.holds
	if testing.Testing() {
		return
	}
	t.onMemory()
}

// onMemory makes the volume, and hands its place on in goTestPlaceEnv. When it cannot be made, the whole run uses the disk.
func (t *goTester) onMemory() {
	m, from := &goMem{verb: t.Verb}, t.W.Now()
	at, spotlight, err := m.make(t.W)
	if err != nil {
		t.tell("the tests make their files on the disk: %v", err)
		if _, err := m.remove(t.W); err != nil {
			t.tell("%v", err)
		}
		return
	}
	t.env = append(t.env, goTestPlaceEnv+"="+at)
	t.look = func() { m.look(t.W, at) }
	t.tell("the tests make their files on a volume in memory, %s, made in %.1f s; Spotlight: %s", at, t.W.Now().Sub(from).Seconds(), spotlight)
}

// goMem is the volume of one run.
type goMem struct {
	verb string
	next time.Time  // when its use is read again: for look alone
	mu   sync.Mutex // an exit function reads what is below on another goroutine after a signal. It is never held while a command runs
	on   string     // what detach is given: the device in memory, or the mount point once the volume is seen there; "": nothing is to be detached
	at   string     // the directory made for the mount; "": none
	most int        // the highest use read, in KiB
	read int        // how many readings of the use worked
	fail int        // how many failed
	bad  error      // why the first of these did
}

func (m *goMem) is(on, at string) {
	m.mu.Lock()
	m.on, m.at = on, at
	m.mu.Unlock()
}

func (m *goMem) tell(w base.World, format string, a ...any) {
	(&goTestRun{leadDesk: &leadDesk{W: w, Verb: m.verb}}).tell(format, a...)
}

// look reads how much the volume mounted at a place holds, when the last reading is goMemEvery ago. A reading that fails changes nothing but
// what use says.
func (m *goMem) look(w base.World, at string) {
	if w.Now().Before(m.next) {
		return
	}
	kib := 0
	said, err := goMemRunFor(w, goMemEvery, nil, "/bin/df", "-k", at)
	if err == nil {
		kib, err = goMemUsed(said, at)
	}
	m.next = w.Now().Add(goMemEvery)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err == nil {
		m.most, m.read = max(m.most, kib), m.read+1
		return
	}
	if m.fail++; m.bad == nil {
		m.bad = err
	}
}

// use says what the readings gave, or "" when no volume is mounted.
func (m *goMem) use() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.at == "" || m.on != m.at {
		return ""
	}
	return goMemUse(m.most, m.read, m.fail, m.bad)
}

// goMemRun is goMemRunFor with the limit goMemLimit.
func goMemRun(w base.World, stdin []byte, argv ...string) ([]byte, error) {
	return goMemRunFor(w, goMemLimit, stdin, argv...)
}

// goMemRunFor is what a command of the system printed. Any other end than exit 0 is an error, and one that wraps another where the command did
// not end by itself.
func goMemRunFor(w base.World, limit time.Duration, stdin []byte, argv ...string) ([]byte, error) {
	out := w.Run(base.Cmd{Argv: argv, Stdin: stdin, Env: []string{"LC_ALL=C"}, Timeout: limit, OwnGroup: true})
	if out.Err != nil {
		return nil, fmt.Errorf("%s: %w", strings.Join(argv, " "), out.Err)
	}
	if out.Exit != 0 {
		return nil, fmt.Errorf("%s: exit %d: %s", strings.Join(argv, " "), out.Exit, base.TrimSpaceC(string(out.Stderr)))
	}
	return out.Stdout, nil
}

// goMemList is the APFS containers there are.
func goMemList(w base.World) ([]goMemContainer, error) {
	list, err := goMemRun(w, nil, diskutil, "apfs", "list", "-plist")
	if err != nil {
		return nil, err
	}
	if list, err = goMemRun(w, list, "/usr/bin/plutil", "-convert", "json", "-o", "-", "-"); err != nil {
		return nil, err
	}
	return goMemContainers(list)
}

// make makes the volume and mounts it. On an error the caller calls remove, for what was made by then.
func (m *goMem) make(w base.World) (at, spotlight string, err error) {
	if w.AtExit == nil {
		return "", "", errors.New("nothing would remove a volume in memory at the end")
	}
	said, err := goMemRun(w, nil, "/usr/bin/id", "-u")
	if err != nil {
		return "", "", err
	}
	uid, is := goMemNumber(base.TrimSpaceC(string(said)))
	if !is {
		return "", "", fmt.Errorf("id -u says %q", said)
	}
	m.clear(w, uid)

	w.AtExit(func(w base.World) { // the World it is handed: the verb's own stops at a signal
		if use := m.use(); use != "" {
			m.tell(w, "%s", use)
		}
		from := w.Now()
		removed, err := m.remove(w)
		if err != nil {
			m.tell(w, "%v", err)
		} else if removed {
			m.tell(w, "the volume in memory is removed, in %.1f s", w.Now().Sub(from).Seconds())
		}
	})
	disk := ""
	if said, err = goMemRun(w, nil, hdiutil, "attach", "-nomount", fmt.Sprintf("ram://%d", goMemBlocks)); err == nil {
		disk, err = goMemDevice(said)
	}
	if err != nil {
		return "", "", fmt.Errorf("%v; a device in memory may be left until the restart: hdiutil info lists it", err)
	}
	m.is("/dev/"+disk, "")
	if said, err = goMemRun(w, nil, hdiutil, "info"); err != nil {
		return "", "", err
	}
	if !goMemRAM(said, disk) {
		return "", "", fmt.Errorf("hdiutil info does not list %s as a device in memory", disk)
	}

	if _, err = goMemRun(w, nil, diskutil, "apfs", "createContainer", "/dev/"+disk); err != nil {
		return "", "", err
	}
	all, err := goMemList(w)
	if err != nil {
		return "", "", err
	}
	container, err := goMemContainerOn(all, disk)
	if err != nil {
		return "", "", err
	}
	if _, err = goMemRun(w, nil, diskutil, "apfs", "addVolume", container, "APFS", fmt.Sprintf("ai-dlc-go-mem-%d", w.Pid), "-nomount"); err != nil {
		return "", "", err
	}
	if all, err = goMemList(w); err != nil {
		return "", "", err
	}
	volume, err := goMemVolume(all, container)
	if err != nil {
		return "", "", err
	}

	above, at := goMemAt(uid, w.Pid)
	if err = w.FS.Mkdir(above, 0o700); err != nil {
		return "", "", err
	}
	if said, err = goMemRun(w, nil, "/usr/bin/stat", "-f", "%u %Lp %HT", above); err != nil {
		return "", "", err
	}
	if string(said) != fmt.Sprintf("%d 700 Directory\n", uid) {
		return "", "", fmt.Errorf("%s is not a directory of this user's alone: %s", above, base.TrimSpaceC(string(said)))
	}
	if _, err = w.FS.Lstat(at); !errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("%s is there already (%v)", at, err)
	}
	m.is("/dev/"+disk, at)
	if err = w.FS.Mkdir(at, 0o700); err != nil {
		return "", "", err
	}
	if _, err = goMemRun(w, nil, diskutil, "mount", "nobrowse", "-mountPoint", at, volume); err != nil {
		return "", "", err
	}
	// Without the volume the two steps that follow would write and switch the index off on the system's own disk.
	if said, err = goMemRun(w, nil, "/sbin/mount"); err != nil {
		return "", "", err
	}
	if !slices.Contains(goMemMounts(said, uid), goMemMount{w.Pid, at, container}) {
		return "", "", fmt.Errorf("mount lists no volume of %s at %s", container, at)
	}
	m.is(at, at)
	if err = w.FS.WriteFile(at+"/.metadata_never_index", nil, 0o600); err != nil {
		return "", "", err
	}
	return at, goMemSpotlight(w, at), nil
}

// goMemSpotlight switches Spotlight's index of the volume off where it is on, and gives the last answer. An index that stays on is no error.
func goMemSpotlight(w base.World, at string) string {
	said, err := goMemRun(w, nil, mdutil, "-s", at)
	if err == nil && goMemIndexed(said) {
		said, err = goMemRun(w, nil, mdutil, "-i", "off", at)
	}
	if err != nil {
		return err.Error()
	}
	return strings.Join(base.FieldsAwk(string(said)), " ")
}

// remove detaches the volume, if there is one, and removes the directory. The detach is tried once: whatever it answered, the device's number
// can be another's by a next try. Only a signal within it, after which the exit function begins anew, leaves the device known.
func (m *goMem) remove(w base.World) (removed bool, err error) {
	m.mu.Lock()
	on, at := m.on, m.at
	m.mu.Unlock()
	if on == "" {
		return false, nil
	}
	_, err = goMemRun(w, nil, hdiutil, "detach", on)
	m.is("", "")
	if err != nil {
		stays := "stays"
		if errors.Unwrap(err) != nil {
			stays = "may stay"
		}
		return false, fmt.Errorf("the volume in memory %s: %v; by hand: %s detach %s; hdiutil info lists it", stays, err, hdiutil, on)
	}
	if at != "" {
		if err := w.FS.Remove(at); err != nil {
			return true, fmt.Errorf("the volume in memory is removed, its empty directory stays: %v", err)
		}
	}
	return true, nil
}

// clear removes the volumes that runs of this user left when they were killed: mounted where a run puts its own, the run's process gone, and
// on a device in memory. Nothing it meets keeps this run from going on.
func (m *goMem) clear(w base.World, uid int) {
	text, err := goMemRun(w, nil, "/sbin/mount")
	left := slices.DeleteFunc(goMemMounts(text, uid), func(l goMemMount) bool { _, runs := w.Alive(l.pid); return runs })
	if err == nil && len(left) == 0 {
		return
	}
	var info []byte
	var all []goMemContainer
	if err == nil {
		info, err = goMemRun(w, nil, hdiutil, "info")
	}
	if err == nil {
		all, err = goMemList(w)
	}
	if err != nil {
		m.tell(w, "volumes in memory that killed runs have left are not looked for: %v", err)
		return
	}
	for _, l := range left {
		if !goMemRAM(info, goMemStore(all, l.container)) {
			continue
		}
		_, err := goMemRun(w, nil, hdiutil, "detach", l.at)
		if err == nil {
			err = w.FS.Remove(l.at)
		} else if now, e := goMemRun(w, nil, "/sbin/mount"); e == nil && !slices.Contains(goMemMounts(now, uid), l) {
			continue // another run was quicker
		}
		if err != nil {
			m.tell(w, "what a killed run left at %s stays: %v", l.at, err)
			continue
		}
		m.tell(w, "removed the volume in memory that a killed run left at %s", l.at)
	}
}
