package jointest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The operator histories are read by two programs during the transition: the kept shell reader, which the
// update engine still runs, and the Go reader. This join runs both on the same files and wants the same
// lines. It runs in the distribution only, where the shell reader is.

func decShellReader(t *testing.T) string {
	t.Helper()
	p := filepath.Join(repoRoot(t), "core", "scripts", "timed-decision"+"."+"sh")
	if _, err := os.Stat(p); err != nil {
		t.Skipf("SKIP shell-reader-absent: %s is not in this tree", filepath.Base(p))
	}
	return p
}

func decShell(t *testing.T, script string, stdin []byte, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Env = basetest.CleanEnv()
	cmd.Stdin = bytes.NewReader(stdin)
	out := newCapture(t)
	cmd.Stdout = out.File
	err := cmd.Run()
	return out.String(), err
}

func decJoinEntry(heading, body string, before, after []string) string {
	return record.DecHistFormat(record.DecHistEntry{Heading: heading, Before: before, After: after, Body: body})
}

// decJoinFiles writes the seeded histories: a requests history and an answers history holding every shape
// the reader tells apart.
func decJoinFiles(t *testing.T) (dir, requests, answers string) {
	t.Helper()
	dir = t.TempDir()
	fence := "```"
	sess := []string{"- Session: s-1"}
	q := []string{"- Session: s-1", "- Tool-use: tu-9", "- Question (lead-authored, NOT covered by the hash): which way for DP-7-1?"}
	first := decJoinEntry("2030-01-02T03:04:05Z -- /go", "the first words", sess, nil)
	ans := decJoinEntry("2030-01-02T03:04:30Z -- AskUserQuestion", "Option A\nsecond line", q, nil)
	quote := func(e string) string { return strings.TrimSuffix(e, "\n") }
	good := decJoinEntry("2030-01-02T03:10:00Z -- (none)", "abc", sess, nil)
	req := "# Operator requests\n\nfree text before any entry\n" + first +
		decJoinEntry("2030-01-02T03:05:00Z -- (none)", "mine\n"+quote(first)+"more of mine\n"+quote(ans)+"end", sess, []string{"- Pending decision: DP-7-1"}) +
		decJoinEntry("2030-01-02T03:06:00Z -- (none)", "altered\n"+strings.Replace(quote(first), "first words", "first word", 1)+"x", sess, nil) +
		decJoinEntry("2030-01-02T03:07:00Z -- (none)", "typed things\n"+fence+"\n## 2031-01-01T00:00:00Z -- /fake\n- Bytes: 3\n"+fence+"text\nabc\n"+fence+"\n\ncarriage\r\nreturn\r", sess, nil) +
		decJoinEntry("2030-01-02T03:08:00Z -- /multi", "", sess, nil) +
		first + // a whole earlier entry standing where an entry would
		strings.Replace(good, "- Bytes: 3", "- Bytes: 2", 1) +
		strings.Replace(decJoinEntry("2030-01-02T03:11:00Z -- (none)", "abc", sess, nil), "- Bytes: 3", "- Bytes: 4", 1) +
		strings.Replace(decJoinEntry("2030-01-02T03:12:00Z -- (none)", "abc", sess, nil), "- Bytes: 3\n", "", 1) +
		strings.Replace(decJoinEntry("2030-01-02T03:13:00Z -- (none)", "one\n"+quote(first)+"two", sess, nil), "- Bytes: ", "- Bites: ", 1) +
		decJoinEntry("2030-01-02T03:14:00Z -- (none)", "sound again", sess, nil) +
		strings.TrimSuffix(decJoinEntry("2030-01-02T03:15:00Z -- (none)", "cut off", sess, nil), fence+"\n\n")
	answers = filepath.Join(dir, record.HistoryAnswersName)
	requests = filepath.Join(dir, record.HistoryRequestsName)
	for p, text := range map[string]string{requests: req, answers: "# Operator answers\n\n" + ans + quote(first) + "\n" + ans} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, requests, answers
}

func decRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDecHistReadersAgree(t *testing.T) {
	script := decShellReader(t)
	dir, requests, answers := decJoinFiles(t)
	kinds := map[byte]int{}
	for _, c := range []struct {
		label         string
		file, other   string
		listedAnswers bool
	}{
		{"the requests history beside the answers", requests, answers, false},
		{"the answers history beside the requests", answers, requests, true},
	} {
		shell, err := decShell(t, script, nil, "entries", c.file)
		if err != nil {
			t.Fatalf("%s: the shell reader: %v", c.label, err)
		}
		got := strings.Join(record.DecHistLines(decRead(t, c.file), decRead(t, c.other), c.listedAnswers), "\n") + "\n"
		if got != shell {
			t.Errorf("%s: the readers differ\n--- shell\n%s--- go\n%s", c.label, shell, got)
		}
		for _, l := range strings.Split(shell, "\n") {
			if l != "" {
				kinds[l[0]]++
			}
		}
	}
	// The seed must make the shell reader print every kind of line, or the agreement says little.
	for _, k := range []byte("HFBQXZ") {
		if kinds[k] == 0 {
			t.Errorf("the seeded files made the shell reader print no %q line", string(k))
		}
	}

	// A history alone, with no second one beside it.
	alone := filepath.Join(dir, "alone.md")
	if err := os.WriteFile(alone, decRead(t, requests), 0o644); err != nil {
		t.Fatal(err)
	}
	shell, err := decShell(t, script, nil, "entries", alone)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(record.DecHistLines(decRead(t, alone), nil, false), "\n") + "\n"; got != shell {
		t.Errorf("a history alone: the readers differ\n--- shell\n%s--- go\n%s", shell, got)
	}

	// A message split into own and quoted lines.
	msg := []byte("my words\n" + string(decRead(t, answers)) + "## 2030-01-02T09:00:00Z -- /made-up\nlast\n")
	shell, err = decShell(t, script, msg, "own-words", requests, answers)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	quoted := 0
	for _, l := range record.DecOwnWords(msg, decRead(t, requests), decRead(t, answers)) {
		if l.Quoted {
			quoted++
			b.WriteString("Q " + l.Text + "\n")
		} else {
			b.WriteString("B " + l.Text + "\n")
		}
	}
	b.WriteString("Z\n")
	if b.String() != shell {
		t.Errorf("own words: the readers differ\n--- shell\n%s--- go\n%s", shell, b.String())
	}
	if quoted == 0 {
		t.Error("the seeded message held no quoted line")
	}
}
