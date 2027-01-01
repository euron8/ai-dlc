package release

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// goMemLab stands in for the commands that make a volume, and writes down in order what the program does: the commands, and what it makes,
// writes and removes. What it does as an exit function has "exit: " before it. The paths below /private/tmp lie in a directory of the test.
type goMemLab struct {
	*testing.T
	w          base.World
	c          *basetest.Control
	run        func(base.Cmd) base.Out // the World's own
	files      base.FS                 // the World's own
	tmp        string
	above, at  string
	did        []string
	times      map[string]int      // how often a command came
	swap       map[string]base.Out // by command and " #" with its number
	mounts     string
	images     string
	containers string // further entries of diskutil apfs list
	contained  bool   // createContainer has run
	filled     bool   // addVolume has run
	unwritable bool
	stopAt     string // a signal comes while this command runs, or with " #" and a number while it runs for that time
	hangs      bool   // each df is stopped at its limit
	atDetach   string // what had been said when the last detach began
	exits      []func(base.World)
}

// A disk image in a file, as hdiutil info lists one, before the device in memory.
const goMemImages = "framework       : 671.140.2\n================================================\nimage-path      : /Users/x/a ram: b.dmg\nimage-type      : UDZO\n" +
	"/dev/disk2\tGUID_partition_scheme\t\n/dev/disk2s1\tApple_HFS\t/Volumes/ram: x\n"

func goMemImage(disk string) string {
	return "================================================\nimage-path      : ram://8388608\nblockcount      : 8388608\n/dev/" + disk + "\t\t\n"
}

// goMemMounted is the line of mount for a volume.
func goMemMounted(volume, at string) string {
	return "/dev/" + volume + " on " + at + " (apfs, local, nodev, nosuid, journaled, noowners, nobrowse, mounted by x)\n"
}

func newGoMemLab(t *testing.T) *goMemLab {
	l := &goMemLab{T: t, tmp: t.TempDir(), times: map[string]int{}, swap: map[string]base.Out{}, images: goMemImages, mounts: "/dev/disk3s1s1 on / (apfs, sealed, local, read-only, journaled)\n"}
	l.w, l.c = basetest.World(t)
	l.run, l.files = l.w.Run, l.w.FS
	l.above = fmt.Sprintf("/private/tmp/ai-dlc-go-mem-%d", os.Getuid())
	l.at = l.above + "/" + itoa(l.w.Pid)
	l.w = l.world("")
	l.w.AtExit = func(f func(base.World)) { l.did, l.exits = append(l.did, "at exit"), append(l.exits, f) }
	return l
}

func (l *goMemLab) world(who string) base.World {
	w := l.w
	w.FS = goMemFS{l.files, l, who}
	w.Run = func(c base.Cmd) base.Out { return l.command(who, c) }
	return w
}

func (l *goMemLab) real(at string) string {
	return strings.Replace(at, "/private/tmp/ai-dlc-go-mem-", l.tmp+"/ai-dlc-go-mem-", 1)
}

func (l *goMemLab) command(who string, c base.Cmd) base.Out {
	words := strings.Join(c.Argv, " ")
	l.did = append(l.did, who+words)
	limit := 30 * time.Second
	if c.Argv[0] == "/bin/df" || c.Argv[0] == "/bin/ps" {
		limit = 2 * time.Second // each holds up the start of packages
	}
	if c.Timeout != limit || !c.OwnGroup || !slices.Equal(c.Env, []string{"LC_ALL=C"}) {
		l.Errorf("%s: started with %+v", words, c)
	}
	l.times[words]++
	nth := fmt.Sprintf("%s #%d", words, l.times[words])
	if (words == l.stopAt || nth == l.stopAt) && who == "" {
		runtime.Goexit() // after a signal the Run of the verb's World never returns
	}
	if c.Argv[0] == "/usr/bin/hdiutil" && c.Argv[1] == "detach" {
		l.atDetach = l.c.Stderr()
	}
	if out, is := l.swap[nth]; is {
		return out
	}
	say := func(s string) base.Out { return base.Out{Stdout: []byte(s)} }
	switch name := strings.Join(c.Argv[:min(len(c.Argv), 3)], " "); {
	case words == "/sbin/mount":
		return say(l.mounts)
	case words == "/usr/bin/hdiutil attach -nomount ram://8388608":
		l.c.Advance(3 * time.Second)
		l.images += goMemImage("disk4")
		return base.Out{Stdout: []byte("/dev/disk4          \t         \t\n"), Stderr: []byte("hdiutil: WARNING: deprecated\n")}
	case words == "/usr/bin/hdiutil info":
		return say(l.images)
	case words == "/usr/sbin/diskutil apfs createContainer /dev/disk4":
		l.contained = true
		return say("Created new APFS Container disk5\n")
	case words == "/usr/sbin/diskutil apfs list -plist":
		return say(fmt.Sprintf("<plist %v %v>", l.contained, l.filled))
	case name == "/usr/bin/plutil -convert json" && string(c.Stdin) == fmt.Sprintf("<plist %v %v>", l.contained, l.filled):
		return say(l.list())
	case strings.HasPrefix(words, "/usr/sbin/diskutil apfs addVolume disk5 "):
		l.filled = true
		return say("Created new APFS Volume disk5s1\n")
	case c.Argv[0] == "/usr/bin/stat":
		c.Argv = append(slices.Clone(c.Argv[:len(c.Argv)-1]), l.real(c.Argv[len(c.Argv)-1]))
		return l.run(c)
	case words == "/bin/df -k "+l.at:
		if l.hangs {
			l.c.Advance(c.Timeout)
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		return say(goMemDf("1024", l.at))
	case words == "/bin/ps -axo pid=,ppid=,pgid=,rss=,lstart=":
		return say(psLine(l.w.Pid, 1, l.w.Pid, 1))
	case words == "/usr/bin/id -u":
		return say(itoa(os.Getuid()) + "\n")
	case words == "/usr/sbin/diskutil mount nobrowse -mountPoint "+l.at+" disk5s1":
		l.mounts += goMemMounted("disk5s1", l.at)
		return say("Volume mounted\n")
	case words == "/usr/bin/mdutil -s "+l.at:
		return say("/System/Volumes/Data" + l.at + ":\n\tError: unknown indexing state.\n") // the real answer for such a volume, with exit 0
	case name == "/usr/bin/mdutil -i off":
		return say(l.at + ":\n\tIndexing off now.\n")
	case strings.HasPrefix(words, "/usr/bin/hdiutil detach "):
		l.c.Advance(2 * time.Second)
		return say("ejected\n")
	}
	l.Errorf("no answer to %s, with %q", words, c.Stdin)
	return base.Out{Exit: 1}
}

func (l *goMemLab) list() string {
	text := `{"Containers":[{"ContainerReference":"disk3","PhysicalStores":[{"DeviceIdentifier":"disk0s2","Size":9}],"Volumes":[{"DeviceIdentifier":"disk3s1","Name":"x"}]}` + l.containers
	if l.contained {
		text += `,{"ContainerReference":"disk5","PhysicalStores":[{"DeviceIdentifier":"disk4","Size":9}],"Volumes":[`
		if l.filled {
			text += `{"DeviceIdentifier":"disk5s1","Name":"ai-dlc-go-mem-1"}`
		}
		text += "]}"
	}
	return text + "]}"
}

type goMemFS struct {
	base.FS
	l   *goMemLab
	who string
}

func (f goMemFS) note(what, at string) { f.l.did = append(f.l.did, f.who+what+" "+at) }

func (f goMemFS) Lstat(at string) (base.Info, error) { return f.FS.Lstat(f.l.real(at)) }

func (f goMemFS) Mkdir(at string, mode uint32) error {
	f.note(fmt.Sprintf("mkdir %o", mode), at)
	return f.FS.Mkdir(f.l.real(at), mode)
}

func (f goMemFS) WriteFile(at string, text []byte, mode uint32) error {
	f.note("write", at)
	if f.l.unwritable {
		return errors.New("no space")
	}
	return nil // the volume would hold it, and its directory is empty without it
}

func (f goMemFS) Remove(at string) error {
	f.note("remove", at)
	return f.FS.Remove(f.l.real(at))
}

// goMemDf is what df -k prints for a volume that holds so many KiB.
func goMemDf(used, at string) string {
	return "Filesystem   1024-blocks   Used Available Capacity iused    ifree %iused  Mounted on\n/dev/disk5s1     4194264 " + used + "   3659000    13%    40 36590000    0%   " + at + "\n"
}

// onMemory runs the making as a verb does, and gives the variables that a go test gets.
func (l *goMemLab) onMemory() string {
	t := &goTester{goTestRun: newGoTestRun(&leadDesk{W: l.w, Verb: "v"}, []string{"a"}, 1, nil), env: []string{"A=1"}}
	t.onMemory()
	return strings.Join(t.env, " ")
}

// stopped is onMemory with a signal at stopAt: that command never returns, and what follows runs on another goroutine.
func (l *goMemLab) stopped(command string) {
	l.Helper()
	l.stopAt = command
	ended := make(chan bool, 1)
	go func() {
		defer close(ended)
		l.onMemory()
		ended <- true
	}()
	if <-ended {
		l.Fatal("the making ended")
	}
}

// end runs the exit functions as the process does at its end.
func (l *goMemLab) end() {
	for _, f := range slices.Backward(l.exits) {
		f(l.world("exit: "))
	}
	l.exits = nil
}

func (l *goMemLab) making() []string {
	list := []string{"/usr/sbin/diskutil apfs list -plist", "/usr/bin/plutil -convert json -o - -"}
	return slices.Concat([]string{"/usr/bin/id -u", "/sbin/mount", "at exit", "/usr/bin/hdiutil attach -nomount ram://8388608", "/usr/bin/hdiutil info",
		"/usr/sbin/diskutil apfs createContainer /dev/disk4"}, list,
		[]string{"/usr/sbin/diskutil apfs addVolume disk5 APFS ai-dlc-go-mem-" + itoa(l.w.Pid) + " -nomount"}, list,
		[]string{"mkdir 700 " + l.above, "/usr/bin/stat -f %u %Lp %HT " + l.above, "mkdir 700 " + l.at,
			"/usr/sbin/diskutil mount nobrowse -mountPoint " + l.at + " disk5s1", "/sbin/mount", "write " + l.at + "/.metadata_never_index", "/usr/bin/mdutil -s " + l.at})
}

func (l *goMemLab) didExactly(want ...string) {
	l.Helper()
	if !slices.Equal(l.did, want) {
		l.Errorf("it did\n%s\nwant\n%s", strings.Join(l.did, "\n"), strings.Join(want, "\n"))
	}
}

func (l *goMemLab) saysOnce(says ...string) {
	l.Helper()
	for _, s := range says {
		if strings.Count(l.c.Stderr(), s) != 1 {
			l.Errorf("it does not say %q once: %s", s, l.c.Stderr())
		}
	}
}

// The whole of it: made step by step, handed on in one variable, and removed at the end by the World that the exit function is handed.
func TestGoMem(t *testing.T) {
	t.Parallel()
	l := newGoMemLab(t)
	if env := l.onMemory(); env != "A=1 AI_DLC_GO_TEST_PLACE="+l.at {
		t.Errorf("a go test gets %s", env)
	}
	made := l.making()
	l.didExactly(made...)
	if st, err := os.Stat(l.real(l.at)); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("the mount point: %v %v", st, err)
	}
	l.end()
	l.didExactly(append(made, "exit: /usr/bin/hdiutil detach "+l.at, "exit: remove "+l.at)...) // by the mount point: a device's number can become another's
	left, err := os.ReadDir(l.real(l.above))                                                   // it stays, empty
	if err != nil || len(left) != 0 {
		t.Errorf("%v %v", left, err)
	}
	l.saysOnce("v: the tests make their files on a volume in memory, "+l.at+", made in 3.0 s; Spotlight: /System/Volumes/Data"+l.at+": Error: unknown indexing state.\n", "v: the volume in memory is removed, in 2.0 s\n")

	// The kit and the program know one variable and one form of the place. The directory above a mount point is read for each path that is
	// resolved on the volume: it is one of ours, with nothing but mount points in it, and not /private/tmp.
	above, at := goMemAt(501, 77)
	if goTestPlaceEnv != basetest.PlaceEnv || basetest.MemoryPlace("/private/tmp", 501, at+"/ai-dlc-go-test-501/9/T") != at {
		t.Errorf("%s, %s: package basetest knows another place", goTestPlaceEnv, at)
	}
	if above != "/private/tmp/ai-dlc-go-mem-501" || at != above+"/77" {
		t.Errorf("a volume lies at %s, below %s", at, above)
	}
}

// Each step that fails, or does not answer as it should, ends the making. What was made by then goes at once, and the tests use the disk.
func TestGoMemStepsThatFail(t *testing.T) {
	t.Parallel()
	const attach, list, plutil = "/usr/bin/hdiutil attach -nomount ram://8388608", "/usr/sbin/diskutil apfs list -plist", "/usr/bin/plutil -convert json -o - -"
	bad := func(command string, out base.Out) func(l *goMemLab) {
		return func(l *goMemLab) { l.swap[command] = out }
	}
	says := func(command, s string) func(l *goMemLab) { return bad(command, base.Out{Stdout: []byte(s)}) }
	no := base.Out{Exit: 1, Stderr: []byte("it says no")}
	sample := newGoMemLab(t)
	making := sample.making()
	add, stat, mount := making[8], making[12], making[14]
	mkdir := func(at string, mode os.FileMode) func(l *goMemLab) {
		return func(l *goMemLab) {
			if err := os.MkdirAll(l.real(at), mode); err != nil {
				l.Error(err)
			}
		}
	}
	for name, c := range map[string]struct {
		set    func(l *goMemLab)
		steps  int // of making, that it does
		undone int // 0: there is nothing to remove, 1: a device, 2: and a directory, 3: the volume at its mount point, and the directory
		says   string
	}{
		"id fails":                          {bad("/usr/bin/id -u #1", no), 1, 0, "/usr/bin/id -u: exit 1: it says no"},
		"id says no number":                 {says("/usr/bin/id -u #1", "0501\n"), 1, 0, "id -u says"},
		"attach fails":                      {bad(attach+" #1", no), 4, 0, "it says no"},
		"attach does not end":               {bad(attach+" #1", base.Out{Exit: -1, Err: base.ErrTimeout}), 4, 0, "command timed out"},
		"attach names nothing":              {says(attach+" #1", ""), 4, 0, "names no device"},
		"attach names two":                  {says(attach+" #1", "/dev/disk4\n/dev/disk6\n"), 4, 0, "names no device"},
		"attach names a part":               {says(attach+" #1", "/dev/disk4s1\n"), 4, 0, "names no device"},
		"info fails":                        {bad("/usr/bin/hdiutil info #1", no), 5, 1, "it says no"},
		"info does not list it":             {says("/usr/bin/hdiutil info #1", goMemImages+goMemImage("disk44")), 5, 1, "does not list disk4 as a device in memory"},
		"it is no device in memory":         {says("/usr/bin/hdiutil info #1", goMemImage("disk9")+strings.ReplaceAll(goMemImages, "disk2", "disk4")), 5, 1, "does not list disk4 as a device in memory"},
		"no container is made":              {bad(making[5]+" #1", no), 6, 1, "it says no"},
		"the list fails":                    {bad(list+" #1", no), 7, 1, "it says no"},
		"the list is no plist":              {bad(plutil+" #1", no), 8, 1, "it says no"},
		"the list is not JSON":              {says(plutil+" #1", "<"), 8, 1, "is not understood"},
		"the container is not listed":       {says(plutil+" #1", `{"Containers":[]}`), 8, 1, "no one container on disk4"},
		"no volume is made":                 {bad(add+" #1", no), 9, 1, "it says no"},
		"the second list fails":             {bad(list+" #2", no), 10, 1, "it says no"},
		"the volume is not listed":          {says(plutil+" #2", `{"Containers":[{"ContainerReference":"disk5"}]}`), 11, 1, "no one volume in disk5"},
		"the parent is not looked at":       {bad(stat+" #1", no), 13, 1, "it says no"},
		"the parent is open to others":      {mkdir(sample.above, 0o755), 13, 1, "is not a directory of this user's alone: " + itoa(os.Getuid()) + " 755 Directory"},
		"the parent is another user's":      {says(stat+" #1", itoa(os.Getuid()+1)+" 700 Directory\n"), 13, 1, "is not a directory of this user's alone"},
		"the parent is a link":              {func(l *goMemLab) { os.Symlink(l.TempDir(), l.real(l.above)) }, 13, 1, "Symbolic Link"},
		"the mount point is there already":  {func(l *goMemLab) { mkdir(l.at, 0o700)(l) }, 13, 1, "is there already"},
		"it is not mounted":                 {bad(mount+" #1", no), 15, 2, "it says no"},
		"it is mounted, and it is not":      {says(mount+" #1", "Volume mounted\n"), 16, 2, "mount lists no volume of disk5 at "},
		"another's volume is mounted there": {says("/sbin/mount #2", goMemMounted("disk9s1", sample.at)), 16, 2, "mount lists no volume of disk5 at "},
		"what is mounted is not told":       {bad("/sbin/mount #2", no), 16, 2, "/sbin/mount: exit 1: it says no"},
		"it cannot be written":              {func(l *goMemLab) { l.unwritable = true }, 17, 3, "no space"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newGoMemLab(t)
			c.set(l)
			if env := l.onMemory(); env != "A=1" {
				t.Errorf("a go test gets %s", env)
			}
			undo := []string{"/usr/bin/hdiutil detach /dev/disk4", "remove " + l.at}[:min(c.undone, 2)]
			if c.undone == 3 {
				undo[0] = "/usr/bin/hdiutil detach " + l.at
			}
			want := append(slices.Clone(l.making()[:c.steps]), undo...)
			l.didExactly(want...)
			l.saysOnce("v: the tests make their files on the disk: ", c.says)
			if attached := c.steps == 4; strings.Contains(l.c.Stderr(), "; a device in memory may be left until the restart: hdiutil info lists it\n") != attached {
				t.Errorf("a device that attach may have left: %v, and it says %s", attached, l.c.Stderr())
			}
			l.end() // nothing is left to do
			l.didExactly(want...)
			if n := strings.Count(l.c.Stderr(), "\n"); n != 1 {
				t.Errorf("%d lines: %s", n, l.c.Stderr())
			}
		})
	}
}

// What does not end the making, and a volume that cannot be removed.
func TestGoMemGoesOn(t *testing.T) {
	t.Parallel()
	const byHand = "; by hand: /usr/bin/hdiutil detach /dev/disk4; hdiutil info lists it\n"
	no := base.Out{Exit: 1, Stderr: []byte("busy")}
	t.Run("indexing is on", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		l.swap["/usr/bin/mdutil -s "+l.at+" #1"] = base.Out{Stdout: []byte(l.at + ":\n\tIndexing enabled. \n")}
		l.onMemory()
		l.didExactly(append(l.making(), "/usr/bin/mdutil -i off "+l.at)...)
		l.saysOnce("Spotlight: " + l.at + ": Indexing off now.\n")
	})
	t.Run("indexing stays on", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		l.swap["/usr/bin/mdutil -s "+l.at+" #1"] = base.Out{Stdout: []byte(l.at + ":\n\tIndexing enabled. \n")}
		l.swap["/usr/bin/mdutil -i off "+l.at+" #1"] = no
		if env := l.onMemory(); env == "A=1" {
			t.Error("the volume is not used")
		}
		l.saysOnce("Spotlight: /usr/bin/mdutil -i off " + l.at + ": exit 1: busy\n")
	})
	t.Run("the end cannot remove it", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		l.swap["/usr/bin/hdiutil detach "+l.at+" #1"] = no
		l.onMemory()
		l.end()
		l.didExactly(append(l.making(), "exit: /usr/bin/hdiutil detach "+l.at)...)
		l.saysOnce("the volume in memory stays: ", "; by hand: /usr/bin/hdiutil detach "+l.at+"; hdiutil info lists it\n")
	})
	t.Run("detach does not end, and may have worked", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		l.swap["/usr/bin/hdiutil info #1"], l.swap["/usr/bin/hdiutil detach /dev/disk4 #1"] = no, base.Out{Exit: -1, Err: base.ErrTimeout}
		l.onMemory()
		l.end()
		l.didExactly(append(l.making()[:5], "/usr/bin/hdiutil detach /dev/disk4")...)
		l.saysOnce("the volume in memory may stay: ", "command timed out"+byHand)
	})
	t.Run("a signal ends the detach of a failed making", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		l.swap["/usr/bin/hdiutil info #1"] = no
		l.stopped("/usr/bin/hdiutil detach /dev/disk4")
		l.end()
		l.didExactly(append(l.making()[:5], "/usr/bin/hdiutil detach /dev/disk4", "exit: /usr/bin/hdiutil detach /dev/disk4")...)
	})
	t.Run("a failed making cannot remove it", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		l.swap["/usr/bin/hdiutil info #1"], l.swap["/usr/bin/hdiutil detach /dev/disk4 #1"] = no, no
		if env := l.onMemory(); env != "A=1" {
			t.Errorf("a go test gets %s", env)
		}
		l.end() // it detaches nothing: disk4 can be another's by now
		l.didExactly(append(l.making()[:5], "/usr/bin/hdiutil detach /dev/disk4")...)
		l.saysOnce("make their files on the disk: ", "the volume in memory stays: ", byHand)
	})
	t.Run("nothing would remove it", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		l.w.AtExit = nil
		if env := l.onMemory(); env != "A=1" {
			t.Errorf("a go test gets %s", env)
		}
		l.didExactly()
		l.saysOnce("make their files on the disk: nothing would remove a volume in memory at the end\n")
	})
}

// A signal stops the verb within a step: its command never returns, and the exit function runs on another goroutine. It removes what is known by then.
func TestGoMemSignal(t *testing.T) {
	t.Parallel()
	for step, undo := range map[int][]string{
		3:  nil, // attach itself: the device's name is not known
		5:  {"exit: /usr/bin/hdiutil detach /dev/disk4"},
		14: {"exit: /usr/bin/hdiutil detach /dev/disk4", "exit: remove "}, // the mount
		17: {"exit: /usr/bin/hdiutil detach ", "exit: remove "},           // mdutil, on the mounted volume
	} {
		t.Run(fmt.Sprint(step), func(t *testing.T) {
			t.Parallel()
			l := newGoMemLab(t)
			l.stopped(l.making()[step])
			l.end()
			want := slices.Clone(l.making()[:step+1])
			for _, u := range undo {
				if strings.HasSuffix(u, " ") {
					u += l.at
				}
				want = append(want, u)
			}
			l.didExactly(want...)
			says := ""
			if step == 17 { // before the first reading
				says = "v: how much the volume in memory held is not known: it was not read\n"
			}
			if l.atDetach != says {
				t.Errorf("of the use it says %q, not %q", l.atDetach, says)
			}
		})
	}
}

// twoPackages is a run of two packages over the lab, of which b fails. They end in the look numbered looks of the loop, a quarter of a second
// of the test's clock after the one before.
func (l *goMemLab) twoPackages(looks int) *goTester {
	over, look := make(chan bool), 0
	free := sync.OnceFunc(func() { close(over) })
	l.Cleanup(free)
	t := &goTester{}
	sleep := l.w.Sleep
	l.w.Sleep = func(d time.Duration) {
		if look++; look == looks {
			free()
			for len(t.ends) < 2 {
				time.Sleep(time.Millisecond)
			}
		}
		sleep(d)
	}
	t.goTestRun = newGoTestRun(&leadDesk{W: l.w, Verb: "v"}, []string{"a", "b"}, 2, func(pkg string) base.Out {
		<-over
		return base.Out{Exit: map[string]int{"b": 1}[pkg]}
	})
	return t
}

// While packages run, the loop reads every two seconds how much the volume holds, and the end says the highest reading before it removes the
// volume. Whatever df answers, the packages' results and the verdict stay the same.
func TestGoMemUse(t *testing.T) {
	t.Parallel()
	no := func(why string) base.Out { return base.Out{Exit: 1, Stderr: []byte(why)} }
	const unknown = "v: how much the volume in memory held is not known: "
	for name, c := range map[string]struct {
		looks int        // of the loop: the ninth and the seventeenth come 2 and 4 s after the first
		df    []base.Out // the readings, in order; those past the last hold 1 MiB
		hangs bool
		dfs   int    // how often df is started
		says  string // AT is the mount point
	}{
		"the highest is in the middle": {17, []base.Out{{Stdout: []byte("300000")}, {Stdout: []byte("534145")}, {Stdout: []byte("200")}}, false, 3,
			"v: the volume in memory held 522 MiB of 4096 at the highest of 3 reading(s), one every 2 s\n"},
		"the last is not due yet": {16, []base.Out{{Stdout: []byte("300000")}, {Stdout: []byte("534144")}}, false, 2,
			"v: the volume in memory held 522 MiB of 4096 at the highest of 2 reading(s), one every 2 s\n"},
		"one reading": {8, []base.Out{{Stdout: []byte("1024")}}, false, 1,
			"v: the volume in memory held 1 MiB of 4096 at the highest of 1 reading(s), one every 2 s\n"},
		"df fails once": {17, []base.Out{no("busy"), {Stdout: []byte("4096")}, {Stdout: []byte("2048")}}, false, 3,
			"v: the volume in memory held 4 MiB of 4096 at the highest of 2 reading(s); 1 more failed: /bin/df -k AT: exit 1: busy\n"},
		"df fails twice": {17, []base.Out{{Stdout: []byte("4096")}, no("the first"), no("the second")}, false, 3,
			"v: the volume in memory held 4 MiB of 4096 at the highest of 1 reading(s); 2 more failed: /bin/df -k AT: exit 1: the first\n"},
		"df always fails": {17, []base.Out{no("the first"), no("the second"), no("the third")}, false, 3,
			unknown + "/bin/df -k AT: exit 1: the first\n"},
		"df always hangs": {17, nil, true, 3, // each stopped after 2 s, and the next begins 2 s after that
			unknown + "/bin/df -k AT: command timed out\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newGoMemLab(t)
			df := "/bin/df -k " + l.at
			for i, out := range c.df {
				if out.Exit == 0 {
					out.Stdout = []byte(goMemDf(string(out.Stdout), l.at))
				}
				l.swap[fmt.Sprintf("%s #%d", df, i+1)] = out
			}
			l.hangs = c.hangs
			r := l.twoPackages(c.looks)
			r.onMemory()
			if err := r.all(); err != nil {
				t.Errorf("it could not run: %v", err)
			}
			values, err := r.verdict()
			if r.passed != 1 || !slices.Equal(r.failed, []string{"b"}) || values["passed"] != "1" || err == nil || !strings.Contains(err.Error(), "1 package(s) failed") {
				t.Errorf("the verdict is another: passed %d, failed %v, %v, %v", r.passed, r.failed, values, err)
			}
			l.end()
			l.didExactly(slices.Concat(l.making(), slices.Repeat([]string{df}, c.dfs), []string{"exit: /usr/bin/hdiutil detach " + l.at, "exit: remove " + l.at})...)
			says := strings.ReplaceAll(c.says, "AT", l.at)
			if !strings.HasSuffix(l.atDetach, "\n"+says) || strings.Count(l.c.Stderr(), "the volume in memory held") != 1 {
				t.Errorf("before the detach it does not end with %q, or says it again: %s", says, l.c.Stderr())
			}
		})
	}
	t.Run("a signal within the third reading", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		df := "/bin/df -k " + l.at
		l.swap[df+" #1"] = base.Out{Stdout: []byte(goMemDf("9000", l.at))}
		l.stopAt = df + " #3"
		r := l.twoPackages(40)
		ended := make(chan bool, 1)
		go func() {
			defer close(ended)
			r.onMemory()
			r.all()
			ended <- true
		}()
		if <-ended {
			t.Fatal("the loop ended")
		}
		l.end()
		l.didExactly(slices.Concat(l.making(), []string{df, df, df}, []string{"exit: /usr/bin/hdiutil detach " + l.at, "exit: remove " + l.at})...)
		if !strings.HasSuffix(l.atDetach, "\nv: the volume in memory held 9 MiB of 4096 at the highest of 2 reading(s), one every 2 s\n") {
			t.Errorf("before the detach it said %s", l.atDetach)
		}
	})
	t.Run("no volume", func(t *testing.T) {
		t.Parallel()
		l := newGoMemLab(t)
		l.swap["/usr/bin/hdiutil attach -nomount ram://8388608 #1"] = no("it says no")
		r := l.twoPackages(17)
		r.onMemory()
		if err := r.all(); err != nil || r.passed != 1 {
			t.Errorf("passed %d, %v", r.passed, err)
		}
		l.end()
		l.didExactly(l.making()[:4]...)
		if says := l.c.Stderr(); !strings.HasPrefix(says, "v: the tests make their files on the disk: ") || strings.Count(says, "\n") != 1 {
			t.Errorf("it says %s", says)
		}
	})
}

// What df says of the volume at one mount point.
func TestGoMemUsed(t *testing.T) {
	t.Parallel()
	const at = "/private/tmp/ai-dlc-go-mem-501/77"
	for name, c := range map[string]struct {
		text string
		used int
		says string // "": it is read
	}{
		"as df prints it":              {goMemDf("534144", at), 534144, ""},
		"behind another volume":        {goMemDf("7", at+"8") + goMemDf("0", at), 0, ""},
		"the volume around it":         {goMemDf("1204095444", "/System/Volumes/Data"), 0, "df names no volume at " + at},
		"a volume below it":            {goMemDf("7", at+"/x"), 0, "df names no volume at " + at},
		"nothing":                      {"", 0, "df names no volume at " + at},
		"a column more":                {goMemDf("7 7", at), 0, "the line of df is not understood"},
		"a column less":                {goMemDf("", at), 0, "the line of df is not understood"},
		"what is used is no number":    {goMemDf("-", at), 0, "the line of df is not understood"},
		"what is used is below nought": {goMemDf("-7", at), 0, "the line of df is not understood"},
	} {
		used, err := goMemUsed([]byte(c.text), at)
		if used != c.used || (err == nil) != (c.says == "") || err != nil && !strings.HasPrefix(err.Error(), c.says) {
			t.Errorf("%s: %d, %v", name, used, err)
		}
	}
}

// A run removes what killed runs left before it makes its own: a volume that is mounted where a run puts one, whose process is gone, and that
// lies on a device in memory. Beside it lies the volume of a run that is going on.
func TestGoMemLeftovers(t *testing.T) {
	t.Parallel()
	const running, dead = 776, 777
	container := func(container, disks string) string {
		return `,{"ContainerReference":"` + container + `","PhysicalStores":[` + disks + `],"Volumes":[{"DeviceIdentifier":"` + container + `s1"}]}`
	}
	left := itoa(dead)
	no := base.Out{Exit: 1, Stderr: []byte("busy")}
	const looks = 3 // hdiutil info, the list, plutil
	for name, c := range map[string]struct {
		set   func(l *goMemLab)
		looks int
		gone  int // 0: it stays, 1: its detach is tried and fails, 2: it is gone
		says  string
	}{
		"all is as a killed run leaves it": {func(l *goMemLab) {}, looks, 2, "removed the volume in memory that a killed run left at "},
		"its process runs":                 {func(l *goMemLab) { l.c.SetAlive(dead, basetest.Start) }, 0, 0, ""},
		"it is a file's image": {func(l *goMemLab) {
			l.images = strings.Replace(l.images, goMemImage("disk8"), strings.Replace(goMemImage("disk8"), "ram://8388608", "/x/ram:/y.dmg", 1), 1)
		}, looks, 0, ""},
		"no image has it": {func(l *goMemLab) { l.images = goMemImages + goMemImage("disk6") }, looks, 0, ""},
		"it lies on two disks": {func(l *goMemLab) {
			l.containers = container("disk9", `{"DeviceIdentifier":"disk8"},{"DeviceIdentifier":"disk6"}`)
		}, looks, 0, ""},
		"its container is not listed":      {func(l *goMemLab) { l.containers = "" }, looks, 0, ""},
		"it is mounted elsewhere":          {func(l *goMemLab) { l.mounts = goMemMounted("disk9s1", "/Volumes/ai-dlc-go-mem-"+left) }, 0, 0, ""},
		"it is mounted below such a place": {func(l *goMemLab) { l.mounts = goMemMounted("disk9s1", l.above+"/"+left+"/"+left) }, 0, 0, ""},
		"it is another user's":             {func(l *goMemLab) { l.mounts = goMemMounted("disk9s1", l.above+"1/"+left) }, 0, 0, ""},
		"a zero before its number":         {func(l *goMemLab) { l.mounts = goMemMounted("disk9s1", l.above+"/0"+left) }, 0, 0, ""},
		"more after its number":            {func(l *goMemLab) { l.mounts = goMemMounted("disk9s1", l.above+"/"+left+" (x") }, 0, 0, ""},
		"its detach fails": {func(l *goMemLab) { l.swap["/usr/bin/hdiutil detach "+l.above+"/"+left+" #1"] = no }, looks, 1,
			"/" + left + " stays: /usr/bin/hdiutil detach "},
		"another run was quicker": {func(l *goMemLab) {
			l.swap["/usr/bin/hdiutil detach "+l.above+"/"+left+" #1"], l.swap["/sbin/mount #2"] = no, base.Out{}
		}, looks, 1, ""},
		"mount fails": {func(l *goMemLab) { l.swap["/sbin/mount #1"] = no }, 0, 0, "are not looked for: /sbin/mount: exit 1: busy"},
		"info fails":  {func(l *goMemLab) { l.swap["/usr/bin/hdiutil info #1"] = no }, 1, 0, "are not looked for: /usr/bin/hdiutil info: exit 1: busy"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newGoMemLab(t)
			l.c.SetAlive(running, basetest.Start)
			place := l.above + "/" + left
			l.mounts += goMemMounted("disk7s1", l.above+"/"+itoa(running)) + goMemMounted("disk9s1", place)
			l.images += goMemImage("disk6") + goMemImage("disk8")
			l.containers = container("disk7", `{"DeviceIdentifier":"disk6"}`) + container("disk9", `{"DeviceIdentifier":"disk8"}`)
			if err := os.MkdirAll(l.real(place), 0o700); err != nil {
				t.Fatal(err)
			}
			c.set(l)
			if env := l.onMemory(); env != "A=1 AI_DLC_GO_TEST_PLACE="+l.at {
				t.Errorf("the run does not go on: a go test gets %s: %s", env, l.c.Stderr())
			}
			making := l.making()
			want := slices.Concat(making[:2], []string{"/usr/bin/hdiutil info", "/usr/sbin/diskutil apfs list -plist", "/usr/bin/plutil -convert json -o - -"}[:c.looks],
				[][]string{nil, {"/usr/bin/hdiutil detach " + place, "/sbin/mount"}, {"/usr/bin/hdiutil detach " + place, "remove " + place}}[c.gone], making[2:])
			l.didExactly(want...)
			if _, err := os.Stat(l.real(place)); os.IsNotExist(err) != (c.gone == 2) {
				t.Errorf("its directory: %v", err)
			}
			if n := strings.Count(l.c.Stderr(), "\n"); !strings.Contains(l.c.Stderr(), c.says) || n != 1+min(len(c.says), 1) {
				t.Errorf("%d lines, and it is to say %q: %s", n, c.says, l.c.Stderr())
			}
		})
	}
}

// Which container and which volume are ours, in lists that hold others.
func TestGoMemContainers(t *testing.T) {
	t.Parallel()
	ids := func(names string) (all []goMemID) {
		for _, n := range strings.Fields(names) {
			all = append(all, goMemID{n})
		}
		return all
	}
	for _, c := range []struct{ list, container, volume string }{ // each: container, its disks, its volumes; the disk is disk4
		{"disk3 disk0s2 disk3s1|disk5 disk4 disk5s1", "disk5", "disk5s1"},
		{"disk5 disk4 ", "disk5", ""},
		{"disk5 disk4 disk5s1,disk5s2", "disk5", ""},
		{"disk5 disk4 disk6s1", "disk5", ""},
		{"disk5 disk4 disk5", "disk5", ""},
		{"disk5 disk4,disk6 disk5s1", "", ""},
		{"disk5 disk4s1 disk5s1", "", ""},
		{"disk5 disk44 disk5s1", "", ""},
		{"disk5 disk4 disk5s1|disk6 disk4 disk6s1", "", ""},
		{"/dev/disk5 disk4 disk5s1", "", ""},
	} {
		var all []goMemContainer
		for _, entry := range strings.Split(c.list, "|") {
			f := strings.Split(entry, " ")
			all = append(all, goMemContainer{f[0], ids(strings.ReplaceAll(f[1], ",", " ")), ids(strings.ReplaceAll(f[2], ",", " "))})
		}
		container, err := goMemContainerOn(all, "disk4")
		if container != c.container || (err == nil) != (c.container != "") {
			t.Errorf("%s: the container %q, %v", c.list, container, err)
		}
		if err == nil {
			if volume, err := goMemVolume(all, container); volume != c.volume || (err == nil) != (c.volume != "") {
				t.Errorf("%s: the volume %q, %v", c.list, volume, err)
			}
		}
	}
}
