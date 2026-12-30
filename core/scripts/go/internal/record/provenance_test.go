package record_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestProvenanceStore(t *testing.T) {
	w, _ := basetest.World(t)
	file := filepath.Join(w.Root, "_bmad-output", ".ai-dlc-context-nonce")
	first, err := record.ProvenanceNonce(w)
	if err != nil || len(first) != 16 {
		t.Fatalf("%q %v", first, err)
	}
	if b, _ := os.ReadFile(file); string(b) != "2030-01-02T03:04:05Z "+first+"\n" {
		t.Errorf("the store holds %q", b)
	}
	if again, err := record.ProvenanceNonce(w); again != first || err != nil {
		t.Errorf("the nonce changed with no session start: %q to %q, %v", first, again, err)
	}
	body := "\nline one\n  line two\n\n"
	for _, event := range []string{"PreToolUse", "SessionStart"} {
		text, err := record.ProvenanceWrap(w, "guard", event, body)
		if err != nil || text != record.ProvenanceMarker("guard", event, first)+"\n"+body {
			t.Errorf("%s: %q %v", event, text, err)
		}
	}
	second, err := record.ProvenanceMint(w)
	if err != nil || second == first {
		t.Fatalf("%q %v", second, err)
	}
	if got, _ := record.ProvenanceNonce(w); got != second {
		t.Errorf("current is %q, want %q", got, second)
	}
	if b, _ := os.ReadFile(file); strings.Count(string(b), "\n") != 2 || !strings.Contains(string(b), " "+first+"\n") {
		t.Errorf("a mint must keep the earlier nonces: %q", b)
	}

	// The shell library read the same nonce from this store and wrote the same marker.
	store, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	calls := basetest.Kept(t, 1).Calls(t, "{FIRST}", first, "{SECOND}", second, "{OUT}", record.OutputName)
	shell := calls.Answer("ai_dlc_provenance_wrap guard Stop", body, string(store)).Out
	if text, _ := record.ProvenanceWrap(w, "guard", "Stop", body); shell != text {
		t.Errorf("the shell writes %q, Go %q", shell, text)
	}
}

func TestProvenanceWithoutItsSources(t *testing.T) {
	w, _ := basetest.World(t)
	w.Random = func(b []byte) error { copy(b, "12345678"); return errors.New("none") }
	n, err := record.ProvenanceMint(w)
	if err != nil || len(n) != 16 || !strings.HasPrefix(n, fmt.Sprintf("%08x", w.Pid)) {
		t.Errorf("no random bytes: %q %v", n, err)
	}
	file := record.ProvenancePath(w)
	os.Remove(file)
	os.Mkdir(file, 0o755) // a store that is there and cannot be read
	text, err := record.ProvenanceWrap(w, "h", "Stop", "body")
	if err == nil || !strings.HasSuffix(text, "]\nbody") {
		t.Errorf("the body must go out marked, with the error: %q %v", text, err)
	}
}

func TestProvenanceManyMints(t *testing.T) {
	if os.Getenv("AI_DLC_PROVENANCE_CONTENDER") != "" {
		if _, err := record.ProvenanceMint(prepushContenderWorld()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	w, _ := basetest.World(t)
	file := record.ProvenancePath(w)
	protectedPut(t, file, strings.Repeat("2020-01-01T00:00:00Z 0f\n", 30))
	const n = 20
	prepushContend(t, w, "TestProvenanceManyMints", "AI_DLC_PROVENANCE_CONTENDER", n)
	data, _ := os.ReadFile(file)
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	seen := map[string]bool{}
	for _, l := range lines {
		if at, nonce, _ := strings.Cut(l, " "); len(at) == 20 && len(nonce) == 16 {
			seen[nonce] = true
		}
	}
	if len(lines) != 40 || len(seen) != n {
		t.Errorf("%d lines, %d new nonces, want 40 and %d:\n%s", len(lines), len(seen), n, data)
	}
	if _, err := os.Stat(record.ProvenanceLock(w).Dir); err == nil {
		t.Error("the lock directory was left behind")
	}
}

// Two hooks that both find an empty store agree on one nonce.
func TestProvenanceManyFirstReads(t *testing.T) {
	if os.Getenv("AI_DLC_PROVENANCE_READER") != "" {
		if _, err := record.ProvenanceNonce(prepushContenderWorld()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	w, _ := basetest.World(t)
	prepushContend(t, w, "TestProvenanceManyFirstReads", "AI_DLC_PROVENANCE_READER", 20)
	if data, _ := os.ReadFile(record.ProvenancePath(w)); strings.Count(string(data), "\n") != 1 {
		t.Errorf("the store holds %q", data)
	}
}

// Only a text that opens with a marker has a nonce to hold, and only a line's last field holds it.
func TestProvenanceUnstored(t *testing.T) {
	w, _ := basetest.World(t)
	file := record.ProvenancePath(w)
	marked := record.ProvenanceMarker("h", "Stop", "0a0b") + "\nbody"
	if !record.ProvenanceUnstored(w, marked) {
		t.Error("no store holds no nonce")
	}
	protectedPut(t, file, "2030-01-02T03:04:05Z 0a0b\n2030-01-02T03:04:06Z ffff\n")
	for text, want := range map[string]bool{
		marked: false,
		record.ProvenanceMarker("h", "Stop", "0a0c") + "\nbody": true,
		record.ProvenanceMarker("h", "Stop", "0a"):              true,
		"body nonce=0a0c": false,
		"body\n" + record.ProvenanceMarker("h", "Stop", "0a0c"): false,
	} {
		if got := record.ProvenanceUnstored(w, text); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
	protectedPut(t, file, "0a0b and more\n")
	if !record.ProvenanceUnstored(w, marked) {
		t.Error("a nonce that is not a line's last field is not held")
	}
	os.Remove(file)
	os.Mkdir(file, 0o755)
	if !record.ProvenanceUnstored(w, marked) || record.ProvenanceUnstored(w, "body nonce=0a0b") {
		t.Error("a store that cannot be read holds nothing, and a text with no marker needs nothing")
	}
	os.Remove(file)
	basetest.Pipe(t, file)
	watched, opened := basetest.PlainOnly(w)
	if !record.ProvenanceUnstored(watched, marked) || len(opened()) != 0 {
		t.Errorf("a pipe as the store holds nothing and is not opened: opened %q", opened())
	}
}
