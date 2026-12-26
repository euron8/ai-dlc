package jointest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
)

// The escalation status rule is tested in its own package on a rules file written in the test code, because
// a test is not re-run for a file outside the module. This join runs the three status verbs on the rules
// file that ships: every status it publishes is taken, the closed ones read as closed and the others as
// open, and a word it does not publish is refused. It reads the file where this tree keeps it, in either
// layout.

const escVocabFile = "escalations" + ".md"

// escRealRules finds the shipped rules file above the module, with the directory it sits in from the root.
func escRealRules(t *testing.T) (data []byte, sub string) {
	t.Helper()
	dist, inst := filepath.Join("core", "skills", "ai-dlc"), filepath.Join(".claude", "skills", "ai-dlc")
	for d := moduleRoot(t); d != filepath.Dir(d); d = filepath.Dir(d) {
		for _, s := range []string{dist, inst} {
			if b, err := os.ReadFile(filepath.Join(d, s, escVocabFile)); err == nil {
				return b, s
			}
		}
	}
	t.Skipf("SKIP rules-absent: no %s under %s or %s above the module", escVocabFile, dist, inst)
	return nil, ""
}

var escVocabToken = regexp.MustCompile("[A-Z][A-Z_]{2,}")

// escPublished is the tokens of the two lines that publish the set: all of them, and the closed ones.
func escPublished(t *testing.T, data []byte) (all, closed []string) {
	t.Helper()
	open, terminal := "**S"+"tatus:**", "**Terminal statuses**"
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, open):
			for _, m := range escVocabToken.FindAllStringSubmatch(line, -1) {
				all = append(all, m[0])
			}
		case strings.HasPrefix(line, terminal):
			for _, m := range escVocabToken.FindAllStringSubmatch(line, -1) {
				all, closed = append(all, m[0]), append(closed, m[0])
			}
		}
	}
	if len(closed) == 0 || len(all) == len(closed) {
		t.Fatalf("the shipped rules file publishes %d status(es), %d of them closed: both lines must give some", len(all), len(closed))
	}
	return all, closed
}

func TestEscVocabJoin(t *testing.T) {
	data, sub := escRealRules(t)
	all, closed := escPublished(t, data)
	isClosed := map[string]bool{}
	for _, c := range closed {
		isClosed[c] = true
	}
	for _, layout := range []string{"distribution", "installed"} {
		var opts []basetest.Option
		dir := filepath.Join("core", "skills", "ai-dlc")
		if layout == "installed" {
			opts, dir = []basetest.Option{basetest.Installed()}, filepath.Join(".claude", "skills", "ai-dlc")
		}
		w, c := basetest.World(t, opts...)
		put := func(rel, text string) string {
			p := filepath.Join(w.Root, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			return p
		}
		put(filepath.Join(dir, escVocabFile), string(data))
		var text strings.Builder
		for i, s := range all {
			fmt.Fprintf(&text, "## 2030-01-%02d entry %d\n**S"+"tatus:** %s\nbody\n\n", i+1, i, s)
		}
		pending := put(filepath.Join("docs", "escalations", "pending"+".md"), text.String())

		for name, verb := range map[string]func(base.World, []string) base.Result{
			checks.EscStatusVerb: checks.EscStatus, checks.EscOpenVerb: checks.EscOpen, checks.EscEntriesVerb: checks.EscEntries} {
			if res := verb(w, []string{pending}); res.Exit != 0 || len(res.Findings) != 0 {
				t.Errorf("%s (%s, rules from %s): every published status, exit %d findings %v\n%s", name, layout, sub, res.Exit, res.Findings, c.Stderr())
			}
		}
		rows, counts, res := checks.EscRows(w, pending)
		if res.Exit != 0 || len(rows) != len(all) || counts.Total != len(all) || counts.Open != len(all)-len(closed) {
			t.Fatalf("%s: rows %d of %d, counts %+v, exit %d", layout, len(rows), len(all), counts, res.Exit)
		}
		for i, r := range rows {
			want := checks.EscClassOpen
			if isClosed[all[i]] {
				want = checks.EscClassClosed
			}
			if r.Status != all[i] || r.Class != want {
				t.Errorf("%s: row %d is %s %s, want %s %s", layout, i, r.Status, r.Class, all[i], want)
			}
		}

		// A word the file does not publish, beside the published ones.
		put(filepath.Join("docs", "escalations", "pending"+".md"), text.String()+"## 2030-02-01 odd\n**S"+"tatus:** NOT_A_PUBLISHED_WORD\n")
		res = checks.EscStatus(w, []string{pending})
		if res.Exit != 1 || len(res.Findings) != 1 || res.Findings[0].Line != 4*len(all)+2 {
			t.Errorf("%s: a word outside the set: exit %d findings %+v", layout, res.Exit, res.Findings)
		}
		findings, exit := checks.EscScan(w, w.Root, pending)
		if exit != 1 || len(findings) != 1 || findings[0].Kind != checks.EscKindOutOfVocab || findings[0].Token != "NOT_A_PUBLISHED_WORD" {
			t.Errorf("%s: the scan: exit %d findings %+v", layout, exit, findings)
		}
	}
}
