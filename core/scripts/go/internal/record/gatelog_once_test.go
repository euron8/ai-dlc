package record_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const gatelogOnceNonce = "story-20300102T030405Z"

func TestGatelogAppendOnce(t *testing.T) {
	w, _ := basetest.World(t)
	if _, err := record.GatelogAppendOnce(w, "", []byte(gatelogEntry)); err == nil {
		t.Error("recorded once with no nonce to tell by")
	}
	if added, err := record.GatelogAppendOnce(w, "story-20300102T990405Z", []byte(gatelogEntry)); err == nil || added {
		t.Errorf("an entry that does not carry the nonce it is recorded by: %v %v", added, err)
	}
	if _, ok, _ := record.GatelogRead(w); ok {
		t.Error("a refused entry made the log")
	}
	if added, err := record.GatelogAppendOnce(w, gatelogOnceNonce, []byte(gatelogEntry)); err != nil || !added {
		t.Fatalf("first: %v %v", added, err)
	}
	if added, err := record.GatelogAppendOnce(w, gatelogOnceNonce, []byte(gatelogEntry)); err != nil || added {
		t.Errorf("second with the same nonce: %v %v", added, err)
	}
	other := strings.ReplaceAll(gatelogEntry, "T030405Z", "T040405Z")
	if added, err := record.GatelogAppendOnce(w, "story-20300102T040405Z", []byte(other)); err != nil || !added {
		t.Errorf("another gate: %v %v", added, err)
	}
	data, _, _ := record.GatelogRead(w)
	if string(data) != "# Gate Log\n\n"+gatelogEntry+"\n"+other {
		t.Errorf("the log:\n%s", data)
	}
	if _, err := os.Stat(record.GatelogLock(w).Dir); err == nil {
		t.Error("the lock was left behind")
	}
}

// Twenty processes close one gate at once, and twenty more each close their own: the shared gate is in the
// log once, every other gate once, and the title once.
func TestGatelogManyClosers(t *testing.T) {
	if dir := os.Getenv("AI_DLC_GATELOG_CONTENDER"); dir != "" {
		w := checkpointPatient(base.World{Root: dir, Cwd: dir, Pid: os.Getpid(), FS: base.OSFS(dir), Lock: base.OSLock(os.Getpid(), base.OSAlive)})
		nonce := os.Getenv("AI_DLC_GATELOG_CONTENDER_NONCE")
		entry := strings.ReplaceAll(gatelogEntry, gatelogOnceNonce, nonce)
		if _, err := record.GatelogAppendOnce(w, nonce, []byte(entry)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		return
	}
	w, _ := basetest.World(t)
	var cmds []*exec.Cmd
	var nonces []string
	for i := 0; i < 40; i++ {
		nonce := gatelogOnceNonce
		if i%2 == 1 {
			nonce = fmt.Sprintf("story-203001%02dT030405Z", i)
			nonces = append(nonces, nonce)
		}
		c := exec.Command(os.Args[0], "-test.run=^TestGatelogManyClosers$")
		c.Dir = w.Root
		c.Env = append(basetest.CleanEnv(), "AI_DLC_GATELOG_CONTENDER="+w.Root, "AI_DLC_GATELOG_CONTENDER_NONCE="+nonce)
		c.Stderr = os.Stderr
		cmds = append(cmds, c)
	}
	for _, c := range cmds {
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatalf("closer %d: %v", i, err)
		}
	}
	data, _, err := record.GatelogRead(w)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if n := strings.Count(s, "# Gate Log\n"); n != 1 || !strings.HasPrefix(s, "# Gate Log\n") {
		t.Errorf("the title is there %d times", n)
	}
	for _, nonce := range append(nonces, gatelogOnceNonce) {
		if n := strings.Count(s, "nonce: "+nonce+"\n"); n != 1 {
			t.Errorf("gate %s is in the log %d times", nonce, n)
		}
	}
	if len(nonces) != 20 {
		t.Fatalf("%d other gates", len(nonces))
	}
}
