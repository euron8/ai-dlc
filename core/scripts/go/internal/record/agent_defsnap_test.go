package record_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const agentSession = "3f0c9a11-22bb-4c_D"

func agentPut(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func agentDef(w base.World, name string) string {
	return filepath.Join(w.Root, ".claude", "agents", name)
}

func agentSnapDir(t *testing.T, w base.World, session string) string {
	t.Helper()
	dir, ok := record.AgentDefSnapDir(w.Root, session)
	if !ok {
		t.Fatalf("no directory for session %q", session)
	}
	return dir
}

func TestAgentDefSnapDir(t *testing.T) {
	dir, ok := record.AgentDefSnapDir("/made-up", agentSession)
	if want := filepath.Join("/made-up", record.OutputName, ".agent-definitions", agentSession); !ok || dir != want {
		t.Fatalf("got %q %v, want %q", dir, ok, want)
	}
	for _, id := range []string{"", ".", "..", "a/b", "../a", "a b", "a\tb", "a\n", "a\x00", "a.b", "é", "a\u00a0", "\xff"} {
		if dir, ok := record.AgentDefSnapDir("/made-up", id); ok || dir != "" {
			t.Errorf("session %q: got %q %v, want none", id, dir, ok)
		}
	}
}

func TestAgentDefSnapWriteThenRead(t *testing.T) {
	w, c := basetest.World(t)
	c.SetNow(time.Now()) // the second copy finds a directory made a moment ago, not one years old
	body := "---\nname: dev\n---\nraw \xff\x00 bytes, no last line end"
	agentPut(t, agentDef(w, "dev.md"), body, 0o600)
	agentPut(t, agentDef(w, "qa.md"), "qa\n", 0o644)
	agentPut(t, agentDef(w, ".hidden.md"), "h", 0o644)
	agentPut(t, agentDef(w, "notes.txt"), "n", 0o644)
	copied, err := record.AgentDefSnapWrite(w, agentSession)
	if err != nil || copied != 2 {
		t.Fatalf("copied %d, %v; want 2", copied, err)
	}
	got, found, err := record.AgentDefSnapRead(w, agentSession, "dev")
	if err != nil || !found || !bytes.Equal(got, []byte(body)) {
		t.Fatalf("read %q %v %v", got, found, err)
	}
	st, err := os.Stat(filepath.Join(agentSnapDir(t, w, agentSession), "dev.md"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode of the copy: %v %v", st, err)
	}
	names, err := w.FS.ReadDir(agentSnapDir(t, w, agentSession))
	if err != nil || strings.Join(names, " ") != "dev.md qa.md" {
		t.Fatalf("copy holds %q, %v", names, err)
	}

	// The definition on disk moves on; what the session loaded does not.
	agentPut(t, agentDef(w, "dev.md"), "rendered again\n", 0o644)
	if got, _, _ := record.AgentDefSnapRead(w, agentSession, "dev"); !bytes.Equal(got, []byte(body)) {
		t.Errorf("the copy followed the file on disk: %q", got)
	}
	// A resume replaces, and keeps a definition that is gone from .claude/agents.
	if err := os.Remove(agentDef(w, "qa.md")); err != nil {
		t.Fatal(err)
	}
	if copied, err := record.AgentDefSnapWrite(w, agentSession); err != nil || copied != 1 {
		t.Fatalf("second copy: %d, %v; want 1", copied, err)
	}
	if got, _, _ := record.AgentDefSnapRead(w, agentSession, "dev"); string(got) != "rendered again\n" {
		t.Errorf("the resume did not replace the copy: %q", got)
	}
	if got, found, err := record.AgentDefSnapRead(w, agentSession, "qa"); !found || err != nil || string(got) != "qa\n" {
		t.Errorf("the resume removed a definition: %q %v %v", got, found, err)
	}
}

func TestAgentDefSnapReadFindsNothing(t *testing.T) {
	w, _ := basetest.World(t)
	read := func(why, session, role string) {
		t.Helper()
		if got, found, err := record.AgentDefSnapRead(w, session, role); found || err != nil || got != nil {
			t.Errorf("%s: got %q %v %v, want nothing", why, got, found, err)
		}
	}
	read("no state directory", agentSession, "dev")
	dir := agentSnapDir(t, w, agentSession)
	agentPut(t, filepath.Join(dir, "dev.md"), "dev\n", 0o644)
	agentPut(t, filepath.Join(filepath.Dir(dir), "loose.md"), "loose\n", 0o644)
	if _, found, err := record.AgentDefSnapRead(w, agentSession, "dev"); !found || err != nil {
		t.Fatalf("control: the copy that is there was not found: %v", err)
	}
	read("another session", "other", "dev")
	read("a role with no file", agentSession, "qa")
	read("no role", agentSession, "")
	read("a role that leads out", agentSession, "../loose")
	read("a role with its suffix", agentSession, "dev.md")
	read("a role with a line end", agentSession, "dev\n")
	read("a role with a NUL", agentSession, "dev\x00")
	read("a role that is not ASCII", agentSession, "d\u00e9v")
	read("a role that is not UTF-8", agentSession, "dev\xff")
	read("a role in other letters", agentSession, "Dev")
	read("a session in other letters", strings.ToUpper(agentSession), "dev")
	read("a bad session id", "../"+agentSession, "dev")
	if err := os.Symlink("gone.md", filepath.Join(dir, "pm.md")); err != nil {
		t.Fatal(err)
	}
	read("a link that leads nowhere", agentSession, "pm")
	agentPut(t, agentSnapDir(t, w, "a-file"), "x", 0o644)
	read("a file where the session's directory was expected", "a-file", "dev")
}

func TestAgentDefSnapReadErrors(t *testing.T) {
	w, _ := basetest.World(t)
	dir := agentSnapDir(t, w, agentSession)
	agentPut(t, filepath.Join(dir, "dev.md"), "dev\n", 0o644)
	agentPut(t, filepath.Join(dir, "shut.md"), "x", 0o000)
	if err := os.Mkdir(filepath.Join(dir, "folder.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop.md", filepath.Join(dir, "loop.md")); err != nil {
		t.Fatal(err)
	}
	roles := []string{"folder", "pipe", "loop"}
	if os.Geteuid() != 0 {
		roles = append(roles, "shut")
	}
	for _, role := range roles {
		if got, found, err := record.AgentDefSnapRead(w, agentSession, role); err == nil || found || got != nil {
			t.Errorf("%s: got %q %v %v, want an error", role, got, found, err)
		}
	}
	if os.Geteuid() == 0 {
		return
	}
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	if _, found, err := record.AgentDefSnapRead(w, agentSession, "dev"); err == nil || found {
		t.Errorf("a copy that may not be listed: found %v, %v; want an error", found, err)
	}
}

func TestAgentDefSnapWriteNothingToDo(t *testing.T) {
	w, _ := basetest.World(t)
	state := filepath.Join(w.Root, record.OutputName)
	if n, err := record.AgentDefSnapWrite(w, agentSession); n != 0 || err != nil {
		t.Errorf("no .claude/agents: %d, %v", n, err)
	}
	agentPut(t, agentDef(w, "dev.md"), "dev\n", 0o644)
	if n, err := record.AgentDefSnapWrite(w, "../x"); n != 0 || err != nil {
		t.Errorf("bad session id: %d, %v", n, err)
	}
	if _, err := os.Lstat(state); !os.IsNotExist(err) {
		t.Errorf("a copy that was not taken left the state directory: %v", err)
	}
	if n, err := record.AgentDefSnapWrite(w, agentSession); n != 1 || err != nil {
		t.Errorf("control: %d, %v; want 1", n, err)
	}
}

func TestAgentDefSnapWriteNamesWhatItCouldNotCopy(t *testing.T) {
	w, _ := basetest.World(t)
	agentPut(t, agentDef(w, "aa.md"), "aa\n", 0o644)
	agentPut(t, agentDef(w, "zz.md"), "zz\n", 0o644)
	if err := os.Mkdir(agentDef(w, "folder.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(agentDef(w, "pipe.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := record.AgentDefSnapWrite(w, agentSession)
	if n != 2 || err == nil || !strings.Contains(err.Error(), "folder.md") || !strings.Contains(err.Error(), "pipe.md") {
		t.Fatalf("copied %d, %v; want 2 and both names", n, err)
	}
	if strings.Contains(err.Error(), "aa.md") || strings.Contains(err.Error(), "zz.md") {
		t.Errorf("a definition that was copied is named: %v", err)
	}
	if os.Geteuid() == 0 {
		return
	}
	agents := filepath.Dir(agentDef(w, "x"))
	if err := os.Chmod(agents, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(agents, 0o755)
	if n, err := record.AgentDefSnapWrite(w, agentSession); n != 0 || err == nil {
		t.Errorf("a directory that may not be listed: %d, %v; want an error", n, err)
	}
}

func TestAgentDefSnapPrune(t *testing.T) {
	w, _ := basetest.World(t)
	agentPut(t, agentDef(w, "dev.md"), "dev\n", 0o644)
	root := filepath.Dir(agentSnapDir(t, w, agentSession))
	outside := filepath.Join(w.Root, "outside")
	agentPut(t, filepath.Join(outside, "kept.md"), "kept", 0o644)
	at := func(name string, age time.Duration) {
		t.Helper()
		when := basetest.Start.Add(-age)
		if err := os.Chtimes(filepath.Join(root, name), when, when); err != nil {
			t.Fatal(err)
		}
	}
	agentPut(t, filepath.Join(root, "past", "sub", "dev.md"), "x", 0o644)
	if err := os.Symlink(outside, filepath.Join(root, "past", "link")); err != nil {
		t.Fatal(err)
	}
	agentPut(t, filepath.Join(root, "edge", "dev.md"), "x", 0o644)
	agentPut(t, filepath.Join(root, "file"), "x", 0o644)
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	at("past", record.AgentDefSnapMaxAge+time.Second)
	at("edge", record.AgentDefSnapMaxAge)
	at("file", 10*record.AgentDefSnapMaxAge)
	at("link", 10*record.AgentDefSnapMaxAge) // sets the time of what the link leads to
	if n, err := record.AgentDefSnapWrite(w, agentSession); n != 1 || err != nil {
		t.Fatalf("copied %d, %v", n, err)
	}
	names, err := w.FS.ReadDir(root)
	if want := strings.Join([]string{agentSession, "edge", "file", "link"}, " "); err != nil || strings.Join(names, " ") != want {
		t.Errorf("left %q, %v; want %q", names, err, want)
	}
	if _, err := os.Stat(filepath.Join(outside, "kept.md")); err != nil {
		t.Errorf("the prune followed a link: %v", err)
	}
}

func TestAgentDefSnapPruneLeavesALinkedRoot(t *testing.T) {
	w, _ := basetest.World(t)
	agentPut(t, agentDef(w, "dev.md"), "dev\n", 0o644)
	outside := filepath.Join(w.Root, "outside")
	agentPut(t, filepath.Join(outside, "old", "f"), "x", 0o644)
	when := basetest.Start.Add(-2 * record.AgentDefSnapMaxAge)
	if err := os.Chtimes(filepath.Join(outside, "old"), when, when); err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(agentSnapDir(t, w, agentSession))
	if err := os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, root); err != nil {
		t.Fatal(err)
	}
	if _, err := record.AgentDefSnapWrite(w, agentSession); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outside, "old", "f")); err != nil {
		t.Errorf("the prune went through a linked root: %v", err)
	}
}

func TestAgentDefSnapPruneThatFailsIsNoError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes anything")
	}
	w, _ := basetest.World(t)
	agentPut(t, agentDef(w, "dev.md"), "dev\n", 0o644)
	old := filepath.Join(filepath.Dir(agentSnapDir(t, w, agentSession)), "old")
	agentPut(t, filepath.Join(old, "f"), "x", 0o644)
	when := basetest.Start.Add(-2 * record.AgentDefSnapMaxAge)
	if err := os.Chtimes(old, when, when); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(old, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(old, 0o755)
	if n, err := record.AgentDefSnapWrite(w, agentSession); n != 1 || err != nil {
		t.Errorf("copied %d, %v; want 1 and no error", n, err)
	}
}
