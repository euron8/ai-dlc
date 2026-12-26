package round

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// testdata/wait-state is the counter directory and the lease as running waits left them, copied while the last
// one slept. Three joins are in it, from the project's root:
//
//	d/work.md  bound 2, both beats had, extended once
//	d/bare.md  a seat's record under an unsealed marker, its content first seen at waitBeatDiskSeen
//	d/gone.md  bound 6, two beats had
//
// A marker of a shell is there for each call; the last one's holds a second and no start. A registration and the
// lease name the wait that was asleep.
const (
	waitBeatDiskNow   = 1798224728 // when the copy was made
	waitBeatDiskMark  = 1798224710 // when the mark of d/work.md was last written
	waitBeatDiskSeen  = 1798224717
	waitBeatDiskShell = 66010
	waitBeatDiskPid   = 66055
	waitBeatDiskBare  = "one\nseat-complete: rev seat 1 findings=0\n"
)

// waitBeatDisk puts the directory under a project, with the clock at now and this wait's shell the one whose
// marker has no start.
func waitBeatDisk(t *testing.T, now int64) *waitBeatTest {
	t.Helper()
	b := waitBeatNew(t, basetest.Ppid(waitBeatDiskShell))
	b.c.SetNow(time.Unix(now, 0))
	b.c.SetAlive(waitBeatDiskShell, time.Unix(waitBeatDiskNow-10, 0))
	from := filepath.Join("testdata", "wait-state")
	names, err := os.ReadDir(from)
	if err != nil || len(names) != 21 {
		t.Fatalf("%d records: %v", len(names), err)
	}
	have := map[string]bool{}
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(from, n.Name()))
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(waitCounterDir(b.w), n.Name())
		if n.Name() == waitBaseName(record.LeasePath(b.w)) {
			to = record.LeasePath(b.w)
		}
		b.put(to, string(data), now-waitBeatDiskMark)
		have[n.Name()] = true
	}
	// the names the directory holds are the keys of these paths
	for path, key := range map[string]string{"d/work.md": "11622377639", "d/bare.md": "42690886299", "d/gone.md": "4063352329"} {
		if got := waitKey("", path); got != key || !have[key] {
			t.Fatalf("the key of %s is %s, and its records are under %s", path, got, key)
		}
	}
	return b
}

func TestWaitBeatReadsAStateDirectoryLeftOnDisk(t *testing.T) {
	basetest.Beside(t)
	t.Run("the count and the instant go on", func(t *testing.T) {
		b := waitBeatDisk(t, waitBeatDiskNow)
		since := b.at("d/gone.md", waitJoinedSinceExt)
		b.during = func(n int) {
			if n == 1 && b.at("d/gone.md", "") != "3" {
				t.Errorf("count %s", b.at("d/gone.md", ""))
			}
			// the wait the lease names is gone
			if got := waitLeaseTestGet(record.LeasePath(b.w)); n == 1 && got != waitLeaseTestText(b.now()+30, b.w.Pid) {
				t.Errorf("lease %q", got)
			}
		}
		// it sleeps and is charged: a marker with no start chains nothing
		r := b.run("d/gone.md")
		b.want("the third beat", r, 0, 59, "waiting=d/gone.md")
		b.says("the third beat", r, "WAITING   d/gone.md -- beat 3/6, ")
		b.not("the third beat", r, "NOTE")
		if got := b.at("d/gone.md", waitJoinedSinceExt); got != since || since != strconv.Itoa(waitBeatDiskNow-7) {
			t.Errorf("the join's instant is %s, and it was %s", got, since)
		}
		if got := waitLeaseTestGet(record.LeasePath(b.w)); got != "<none>" {
			t.Errorf("left the lease %q", got)
		}
	})

	t.Run("a lease held by another wait stays", func(t *testing.T) {
		for _, pidless := range []bool{false, true} {
			b := waitBeatDisk(t, waitBeatDiskNow)
			left := waitLeaseTestGet(record.LeasePath(b.w))
			if want := waitLeaseTestText(waitBeatDiskNow+3, waitBeatDiskPid); left != want {
				t.Fatalf("the lease on disk is %q, want %q", left, want)
			}
			if pidless {
				left, _, _ = strings.Cut(left, " ")
				b.put(record.LeasePath(b.w), left, 0)
			} else {
				b.put(waitLeaseTestReg(b.w, waitBeatDiskPid), strconv.Itoa(waitBeatDiskNow+3), 1)
				b.c.SetAlive(waitBeatDiskPid, time.Unix(waitBeatDiskNow-5, 0))
			}
			b.during = func(n int) {
				got := waitLeaseTestGet(record.LeasePath(b.w))
				if n == 1 && got != left {
					t.Errorf("pidless %v: the lease became %q", pidless, got)
				}
				if n == 2 && got != waitLeaseTestText(b.now()+30, b.w.Pid) { // it has run out
					t.Errorf("pidless %v: the lease is still %q", pidless, got)
				}
			}
			b.want("beside another wait", b.run("d/gone.md"), 0, 59, "waiting=d/gone.md")
		}
	})

	t.Run("the extensions are kept", func(t *testing.T) {
		for _, after := range []bool{true, false} {
			b := waitBeatDisk(t, waitBeatDiskNow)
			b.c.SetEnv(steer.MaxBeatsEnv, "2")
			args := []string{"d/work.md", WaitProgressPathFlag, "wt"}
			if !after {
				b.put("wt/f", "x", waitBeatDiskNow-waitBeatDiskMark+1)
				b.want("nothing since the mark", b.run(args...), 1, 0, "spent=d/work.md")
				if got := b.at("d/work.md", waitBeatGrantsExt); got != "1" {
					t.Errorf("%s extensions", got)
				}
				continue
			}
			b.put("wt/f", "x", waitBeatDiskNow-waitBeatDiskMark-1)
			r := b.run(args...)
			b.want("work since the mark", r, 0, 59, "waiting=d/work.md")
			b.says("work since the mark", r, "PROGRESS  d/work.md -- ", "WAITING   d/work.md -- beat 2/2, ")
			if !strings.Contains(string(r.Printed), "(grant 2/2)") || b.at("d/work.md", waitBeatGrantsExt) != "2" || b.at("d/work.md", waitJoinedSinceExt) != "1798224699" {
				t.Errorf("grants %s since %s: %s", b.at("d/work.md", waitBeatGrantsExt), b.at("d/work.md", waitJoinedSinceExt), r.Printed)
			}
		}
	})

	t.Run("the settle window goes on", func(t *testing.T) {
		for _, tc := range []struct {
			name, text string
			ago        int64 // since the content was first seen
			sleeps     int
		}{
			{"over", waitBeatDiskBare, 181, 0},
			{"one second short", waitBeatDiskBare, 180, 1},
			{"other content", "two" + waitBeatDiskBare[3:], 181, 19},
		} {
			b := waitBeatDisk(t, waitBeatDiskSeen+tc.ago)
			b.put("d/bare.md", tc.text, tc.ago)
			r := b.run("d/bare.md", WaitCompleteFlag)
			b.want(tc.name, r, 0, tc.sleeps, "delivered=d/bare.md")
		}
	})
}
