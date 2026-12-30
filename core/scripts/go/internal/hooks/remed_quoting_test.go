package hooks

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// remedUnlooked fails every look for one project's output directory.
type remedUnlooked struct {
	base.FS
	at string
}

func (u remedUnlooked) Stat(path string) (base.Info, error) {
	if path == u.at {
		return base.Info{}, &fs.PathError{Op: "stat", Path: path, Err: errors.New("refused")}
	}
	return u.FS.Stat(path)
}

// Words that stand only in an entry recorded by the project that a claim's file stands in, and pasted into a message,
// lift nothing; a project that cannot be looked for lifts nothing either.
func TestRemedQuotedByTheFilesProject(t *testing.T) {
	recorded := record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-01T00:00:00Z -- (typed)", Before: []string{"- Session: s-0"}, Body: remedSaid})
	paste := strings.TrimSuffix(recorded, "\n\n")
	quote := remedQuoted(remedAt, remedSaid)
	for _, file := range []struct{ name, at, in, text string }{
		{"the escalation file", remedPending, "docs/escalations/pending.md", remedEntryText("one", "SUPPRESSED", "[core] 3a", quote)},
		{"the authorization record", remedState + remedGateDir + remedPass1 + ".authorization.md", record.OutputName + "/auth.md",
			"operator_authorization: " + quote + "\n"},
	} {
		for _, c := range []struct {
			name, message  string
			unlooked, lift bool
		}{
			{"a paste the other project recorded", paste, false, false},
			{"the words typed outside that paste", remedSaid + "\n" + paste, false, true},
			{"a project that cannot be looked for", remedSaid + "\n" + paste, true, false},
		} {
			name := file.name + ", " + c.name
			b := remedNew(t)
			b.verdict(remedPass1, remedFail("core", "3a"), true)
			b.put(b.transcript, remedUser(remedAt, c.message))
			other, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			b.put(filepath.Join(other, record.OutputName, record.HistoryRequestsName), recorded)
			b.put(filepath.Join(other, file.in), file.text)
			if err := os.MkdirAll(filepath.Dir(b.path(file.at)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(other, file.in), b.path(file.at)); err != nil {
				t.Fatal(err)
			}
			if c.unlooked {
				b.w.FS = base.FSOver(remedUnlooked{b.w.FS, filepath.Join(other, record.OutputName)}, b.w.FS)
			}
			if c.lift {
				b.allow(name, remedArch)
			} else {
				b.deny(name, remedArch, nil)
			}
		}
	}
}
