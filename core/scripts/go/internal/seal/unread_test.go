package seal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A read, a look or a git call that failed is an error, exit 2. It is never "the bytes changed", "no row",
// "nothing there" or "not admitted", which each say something about the file.

// uMarked is a shard's text with its marker line, the hash of the text above it in the marker.
func uMarked(body string) string {
	return body + seatMarker + "step-3 adversary sha=" + Sha([]byte(body)) + "\n"
}

// uReview puts a review shard in a fresh World whose own checkout holds it, with a row for the bytes sealed.
func uReview(t *testing.T, text, sealed string) (base.World, string) {
	t.Helper()
	w, _ := basetest.World(t)
	if err := os.MkdirAll(filepath.Join(tState(w), tPlan), 0o755); err != nil {
		t.Fatal(err)
	}
	f := tPut(t, tReviewShard(w.Root, "f.md"), text)
	tRow(t, w, record.ArtifactSeal{Path: tReviewRel("f.md"), Root: w.Root, Actor: ActorAgent, AgentID: tAgent, Tool: "Write",
		SHA256: Sha([]byte(sealed)), BodySHA: reviewBodyHash([]byte(sealed))})
	return w, f
}

func uReviewSay(w base.World, file string) string {
	a, err := ReviewShard(w, file, false)
	if err != nil {
		return "fault " + CauseOf(err)
	}
	return a.Status
}

func TestUnreadIsAnError(t *testing.T) {
	basetest.Beside(t)
	const bare = "text\n" + seatMarker + "step-3 adversary\n"
	shard := func(text, sealed string) func(t *testing.T) (base.World, string) {
		return func(t *testing.T) (base.World, string) {
			w, _ := basetest.World(t)
			f := tPut(t, tShard(w, "a.md"), text)
			tRow(t, w, tAgentRow(w, f, sealed))
			tRow(t, w, programSeal(tPath(w, f), w.Root, "merge", Sha([]byte(sealed)), ""))
			return w, f
		}
	}
	good := shard(uMarked("text\n"), uMarked("text\n"))
	review := func(t *testing.T) (base.World, string) { return uReview(t, uMarked("text\n"), uMarked("text\n")) }
	bareAt := func(role string) func(t *testing.T) (base.World, string) {
		return func(t *testing.T) (base.World, string) {
			w, _ := basetest.World(t)
			tPut(t, filepath.Join(w.Root, ".claude", "team-roles", "adversary.md"), role)
			tPut(t, filepath.Join(w.Root, "core", "team-roles", "adversary.md"), "Write the shard.\n")
			return w, tPut(t, tShard(w, "a.md"), bare)
		}
	}
	check := func(w base.World, f string) string { return rStatus(w, tState(w), f) }
	tool := func(w base.World, f string) string { return rTool(w, tState(w), f) }
	attest := func(w base.World, f string) string {
		got, err := ProgramRow(w, tState(w), "merge", []string{f})
		if err != nil {
			return "fault " + CauseOf(err)
		}
		return got[0].Status
	}
	at := func(op string) func(f string) func(string) bool {
		return func(f string) func(string) bool { return func(q string) bool { return q == op+" "+f } }
	}
	both := func(f string) func(string) bool {
		return func(q string) bool { return q == "read "+f || q == "stat "+f }
	}
	above := func(op string, up int) func(f string) func(string) bool {
		return func(f string) func(string) bool {
			for i := 0; i < up; i++ {
				f = filepath.Dir(f)
			}
			return at(op)(f)
		}
	}
	git := func(words string) func(string) func(string) bool {
		return func(string) func(string) bool {
			return func(q string) bool { return strings.HasPrefix(q, "run git") && strings.Contains(q, words) }
		}
	}
	role := func(op string) func(f string) func(string) bool {
		return func(string) func(string) bool {
			return func(q string) bool {
				return strings.HasPrefix(q, op+" ") && strings.HasSuffix(q, "/.claude/team-roles/adversary.md")
			}
		}
	}
	for _, c := range []struct {
		name  string
		set   func(t *testing.T) (base.World, string)
		ask   func(w base.World, file string) string
		fails func(file string) func(string) bool
		clean string
	}{
		{"check, the shard's read", good, check, at("read"), StatusMatch},
		{"check verb, the shard's read", good, rCheck, at("read"), "exit 0 match"},
		{"attestation, the read and the stat", good, attest, both, AttestAttested},
		{"record, the read", good, func(w base.World, f string) string { return rRecord(w, uMarked("text\n"), f) }, at("read"), "exit 0"},
		{"tool write, the read", good, tool, at("read"), "recorded"},
		{"admit, the shard's second read", good, rAdmit, at("read"), "admitted"},
		{"admit, the shard's directory", good, rAdmit, above("stat", 1), "admitted"},
		{"admit, the state directory", good, rAdmit, above("stat", 5), "admitted"},
		{"admit under a state directory of another name, its ledger", func(t *testing.T) (base.World, string) {
			w, _ := basetest.World(t)
			inner := strings.TrimPrefix(tShard(w, "a.md"), tState(w))
			return w, tPut(t, filepath.Join(w.Root, "other-output")+inner, uMarked("text\n"))
		}, rAdmit, func(string) func(string) bool {
			return func(q string) bool { return strings.HasPrefix(q, "lstat ") && strings.HasSuffix(q, ".jsonl") }
		}, "admitted"},
		{"check, the tree of another row", func(t *testing.T) (base.World, string) {
			w, f := good(t)
			other := tAgentRow(w, f, rEdited)
			other.Root = filepath.Join(w.Root, "tree")
			tPut(t, filepath.Join(other.Root, "keep"), "")
			tRow(t, w, other)
			return w, f
		}, check, func(string) func(string) bool {
			return func(q string) bool { return strings.HasPrefix(q, "stat ") && strings.HasSuffix(q, "/tree") }
		}, StatusMatch},
		{"record, the planning directory", good, func(w base.World, f string) string {
			rec, err := Record(w, tState(w), "merge", Sha([]byte(uMarked("text\n"))), f)
			if err != nil {
				return "fault " + CauseOf(err)
			}
			return rec.Status // "not recorded" is an answer, and no error
		}, func(string) func(string) bool {
			return func(q string) bool { return strings.HasPrefix(q, "stat ") && strings.HasSuffix(q, "/"+planningName) }
		}, RecordAppended},
		{"tool write, the ledger", good, tool, func(string) func(string) bool {
			return func(q string) bool { return strings.HasPrefix(q, "read ") && strings.HasSuffix(q, ".jsonl") }
		}, "recorded"},
		{"admit a bare marker, the role file's read", bareAt("Write the shard.\n"), rAdmit, role("read"), "admitted"},
		{"admit a bare marker, the role file's stat", bareAt("Write the shard.\n"), rAdmit, role("stat"), "admitted"},
		{"review shard, the read", review, uReviewSay, at("read"), ReviewSound},
		{"review shard, the stat", review, uReviewSay, at("stat"), ReviewSound},
		{"review shard, its directory", review, uReviewSay, above("stat", 1), ReviewSound},

		{"record of a review shard, the read", review, func(w base.World, f string) string { return rRecord(w, uMarked("text\n"), f) }, at("read"), "exit 0"},
		{"tool write of a review shard, the read", review, tool, at("read"), "recorded"},
		{"tool write of a review shard, git", review, tool, git("rev-parse"), "recorded"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, f := c.set(t)
			if got := c.ask(w, f); got != c.clean {
				t.Errorf("with every answer given: %q, want %q", got, c.clean)
			}
			w, f = c.set(t)
			asked, _ := failAt(w, func(string) bool { return false }, 1, false)
			c.ask(asked, f)
			n := 0
			for _, q := range asked.FS.(*failing).order {
				if c.fails(f)(q) {
					n++
				}
			}
			if n == 0 {
				t.Fatal("the question is never asked, so nothing here fails")
			}
			for k := 1; k <= n; k++ { // from the first asking on, from the second, and so on
				w, f := c.set(t)
				w, _ = failAt(w, c.fails(f), k, false)
				if got := c.ask(w, f); !strings.HasPrefix(got, "fault") && !strings.HasPrefix(got, "exit 2") {
					t.Errorf("failing from asking %d of %d on: %q", k, n, got)
				}
			}
		})
	}
}

// Nothing there is no failure: the answers for a file, a role file or a tree that is not there stay as they are.
func TestAbsentIsNoError(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), rSealed)
	tRow(t, w, tAgentRow(w, f, rSealed))
	gone := tAgentRow(w, f, rEdited)
	gone.Root = w.Root + "/gone"
	tRow(t, w, gone)
	if got := rStatus(w, tState(w), f); got != StatusMatch {
		t.Errorf("a row of a tree that is gone beside the file's own: %s", got)
	}
	// With no row of its own, a row of a tree that is gone keeps the marker from being admitted, whatever tree a later row names.
	w2, _ := basetest.World(t)
	f2 := tPut(t, tShard(w2, "a.md"), uMarked("text\n"))
	gone = tAgentRow(w2, f2, rEdited)
	gone.Root = w2.Root + "/gone"
	tRow(t, w2, gone)
	alone := rAdmit(w2, f2)
	there := gone
	there.Root = filepath.Join(w2.Root, "tree")
	tPut(t, filepath.Join(there.Root, "keep"), "")
	tRow(t, w2, there)
	if got := rAdmit(w2, f2); got != alone || got == "admitted" {
		t.Errorf("a row of a tree that is gone: %s; with a row of another tree after it: %s", alone, got)
	}
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{
		"exit 1":  rRecord(w, rSealed, f),
		"no row":  rTool(w, tState(w), f),
		"refused": rAdmit(w, tPut(t, tShard(w, "b.md"), "text\n"+seatMarker+"step-3 adversary\n")), // no role file
	} {
		if got != name {
			t.Errorf("a file that is not there: %q, want %q", got, name)
		}
	}
	got, err := ProgramRow(w, tState(w), "merge", []string{f, filepath.Dir(f)})
	if err != nil || got[0].Status != AttestNone || got[1].Status != AttestNone {
		t.Errorf("attestation of a missing file and of a directory: %v %v", got, err)
	}
}

// A path that holds a control character, U+FFFD or bytes that are no UTF-8 is no path a row can be matched by. A
// ledger with such a row judges no file, and no such row is written.
func TestOddRowPath(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ name, before, after string }{
		{"as it is", "", ""}, {"a NUL before", "\x00", ""}, {"a NUL after", "", "\x00"}, {"a line end before", "\n", ""}, {"a line end after", "", "\n"},
		{"a tab after", "", "\t"}, {"a unit separator after", "", "\x1f"}, {"a delete after", "", "\x7f"}, {"a next-line control after", "", "\u0085"},
		{"U+FFFD after", "", "\ufffd"}, {"bytes that are no UTF-8 after", "", "\xff"},
	} {
		want, admit := "exit 2 ledger", "fault ledger"
		if c.name == "as it is" {
			want, admit = "exit 1", "refused"
		}
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, "a.md"), uMarked("text\n"))
		row := tAgentRow(w, f, rSealed) // the row is of other bytes
		row.Path = c.before + row.Path + c.after
		tRow(t, w, row)
		if got := rCheck(w, f); got != want {
			t.Errorf("%s: check %s, want %s", c.name, got, want)
		}
		if got := rAdmit(w, f); got != admit {
			t.Errorf("%s: admit %s, want %s", c.name, got, admit)
		}
	}
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a\x1fb.md"), rSealed)
	if got := rRecord(w, rSealed, f); got != "exit 2 usage" {
		t.Errorf("a row for a name with a control character: %s", got)
	}
	if got := rTool(w, tState(w), f); got != "fault usage" {
		t.Errorf("a tool's row for a name with a control character: %s", got)
	}
	if n := len(tLedgerLines(t, w)); n != 0 {
		t.Errorf("%d rows written", n)
	}
	if _, err := ProgramRow(w, tState(w), "merge", []string{f}); CauseOf(err) != CauseUsage {
		t.Errorf("the attestation of such a name: %v", err)
	}
	w, f = uReview(t, uMarked("text\n"), uMarked("text\n"))
	if got := uReviewSay(w, tPut(t, filepath.Dir(f)+"/a\x1fb.md", "text\n")); got != "fault usage" {
		t.Errorf("a review shard with such a name: %s", got)
	}
}

// A row whose path differs from a file's in characters outside ASCII alone can refuse the file. It never clears
// it, and it is no row of the file when it is another file's.
func TestNearRowPath(t *testing.T) {
	basetest.Beside(t)
	for _, odd := range []string{"\u00a0", "\u2003", "\u4e2d"} { // two spaces and a letter
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, "a.md"), rSealed)
		path := tPath(w, f)
		for _, near := range []string{path + odd, odd + path, strings.TrimSuffix(path, ".md") + odd + ".md"} {
			row := tAgentRow(w, f, rEdited)
			row.Path = near
			tRow(t, w, row)
			if got := rCheck(w, f); got != "exit 1" {
				t.Errorf("the row path %q, other bytes: %s", near, got)
			}
			rClear(t, w)
			row.SHA256 = Sha([]byte(rSealed))
			tRow(t, w, row)
			if got := rCheck(w, f); got != "exit 0 none" {
				t.Errorf("the row path %q, the same bytes: %s", near, got)
			}
			rClear(t, w)
		}
		other := tPut(t, tShard(w, "a"+odd+".md"), rEdited)
		rClear(t, w)
		tRow(t, w, tAgentRow(w, other, rEdited))
		if got := rCheck(w, f); got != "exit 0 none" {
			t.Errorf("a file beside it, %q in its name, with a row of its own: %s", odd, got)
		}
		if got := rCheck(w, other); got != "exit 0 match" {
			t.Errorf("the file with %q in its name: %s", odd, got)
		}
		// The same row with no plain file at its path: it can be this file's again.
		if err := os.Remove(other); err != nil {
			t.Fatal(err)
		}
		if got := rCheck(w, f); got != "exit 1" {
			t.Errorf("that file gone, its row left, %q: %s", odd, got)
		}
		if err := os.Mkdir(other, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := rCheck(w, f); got != "exit 1" {
			t.Errorf("a directory in that file's place, %q: %s", odd, got)
		}
		shut, _ := failAt(w, func(q string) bool { return q == "stat "+other }, 1, false)
		if got := rCheck(shut, f); got != "exit 2 environment" {
			t.Errorf("that place cannot be looked at, %q: %s", odd, got)
		}
	}
}

// The same row refuses the file when it is asked for by another name than the stored one.
func TestNearRowPathOtherName(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), rSealed)
	for name, path := range map[string]string{"stored": f, "other": rOther(t, f, true)} { // the name the row is near to
		rClear(t, w)
		row := tAgentRow(w, path, rEdited)
		row.Path += "\u00a0"
		away := row
		away.Root = filepath.Join(w.Root, "tree") // the same row of another tree
		tPut(t, filepath.Join(away.Root, "keep"), "")
		tRow(t, w, away)
		if got := rCheck(w, f); got != "exit 0 none" {
			t.Errorf("a row near the %s name in another tree: %s", name, got)
		}
		tRow(t, w, row)
		for _, asked := range []string{f, rOther(t, f, true)} {
			if got := rCheck(w, asked); name == "stored" && got != "exit 1" || asked == path && got != "exit 1" {
				t.Errorf("a row near the %s name, %s asked for: %s", name, filepath.Base(asked), got)
			}
		}
	}
}

// A review shard that had its marker added is judged by the text above the marker, when one last line is the marker:
// a file that holds a NUL has no one last line.
func TestReviewMarkerAdded(t *testing.T) {
	for text, want := range map[string]string{"": ReviewSound, "\x00": ReviewRefused} {
		w, f := uReview(t, "te"+text+"xt\n"+seatMarker+"review code-reviewer\n", "te"+text+"xt\n")
		if a, err := ReviewShard(w, f, true); err != nil || a.Status != want {
			t.Errorf("%q in the text, its marker added: %+v %v, want %s", text, a, err, want)
		}
	}
}

// A row whose path has a character after the file's, where a link of that name leads to this file, is no other
// file's row: it refuses the file, and does not clear it.
func TestNearRowPathLinked(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), rSealed)
	tRow(t, w, tAgentRow(w, f, rSealed))
	if err := os.Symlink(f, f+"\u00a0"); err != nil {
		t.Fatal(err)
	}
	row := tAgentRow(w, f, rEdited)
	row.Path += "\u00a0"
	tRow(t, w, row)
	if got := rCheck(w, f); got != "exit 1" {
		t.Errorf("a link beside the file, its row of other bytes: %s", got)
	}
	rClear(t, w)
	row.SHA256 = Sha([]byte(rSealed))
	tRow(t, w, row)
	if got := rCheck(w, f); got != "exit 0 none" {
		t.Errorf("a link beside the file, its row of the file's bytes: %s", got)
	}
}

// A hard link beside the file is the file under a second name, not another file: its row can refuse the file.
func TestNearRowHardLink(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), rSealed)
	name := strings.TrimSuffix(f, ".md") + "\u00a0.md"
	if err := os.Link(f, name); err != nil {
		t.Fatal(err)
	}
	tRow(t, w, tAgentRow(w, name, rEdited))
	if got := rCheck(w, f); got != "exit 1" {
		t.Errorf("a second name of the file, its row of other bytes: %s", got)
	}
	shut, seen := failAt(w, func(q string) bool { return q == "same "+f+" "+name }, 1, false)
	if got := rCheck(shut, f); got != "exit 2 environment" || seen.asked == 0 {
		t.Errorf("the two cannot be told apart, %d asked: %s", seen.asked, got)
	}
	// The file gone, its second name is another file's, and the look at it can fail.
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	if got := rCheck(w, f); got != "exit 0 none" {
		t.Errorf("the file gone: %s", got)
	}
	shut, seen = failAt(w, func(q string) bool { return q == "stat "+name }, 1, false)
	if got := rCheck(shut, f); got != "exit 2 environment" || seen.asked == 0 {
		t.Errorf("the file gone, the other cannot be looked at, %d asked: %s", seen.asked, got)
	}
}

// Each near path has a newest row of its own: a later row under a second one takes neither its refusal nor its
// session's write away.
func TestNearRowsOfTwoPaths(t *testing.T) {
	for _, odd := range [][2]string{{"\u00a0", "\u4e2d"}, {"\u4e2d", "\u00a0"}} {
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, "a.md"), rSealed)
		one, two := tAgentRow(w, f, rEdited), tAgentRow(w, f, rSealed)
		one.Path, two.Path = one.Path+odd[0], two.Path+odd[1]
		one.Actor, one.AgentID = ActorSession, ""
		tRow(t, w, one)
		tRow(t, w, two)
		if got := rCheck(w, f); got != "exit 1" {
			t.Errorf("%q, a row of other bytes, then a second path's of the file's: %s", odd, got)
		}
		if got, err := LastToolRow(w, tState(w), []string{f}); err != nil || !got[0].Has || got[0].Row.Actor != ActorSession {
			t.Errorf("%q, the session's row, then a second path's of an agent: %+v %v", odd, got, err)
		}
	}
}

// The last tool row of a file is the session's where a row near the file's path is: alone, and before or after
// the file's own. An agent's row there is not given, and no row there counts once another file stands at its path.
func TestNearRowLastTool(t *testing.T) {
	for _, odd := range []string{"\u00a0", "\u200b", "\u4e2d"} {
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, "a.md"), rSealed)
		own, near, agent := tAgentRow(w, f, rSealed), tAgentRow(w, f, rSealed), tAgentRow(w, f, rSealed)
		near.Path = strings.TrimSuffix(near.Path, ".md") + odd + ".md"
		agent.Path = near.Path
		near.Actor, near.AgentID = ActorSession, ""
		last := func() string {
			got, err := LastToolRow(w, tState(w), []string{f})
			if err != nil {
				return err.Error()
			}
			if !got[0].Has {
				return "none"
			}
			return got[0].Row.Actor
		}
		for _, c := range []struct {
			name string
			rows []record.ArtifactSeal
			want string
		}{
			{"the session's near row alone", []record.ArtifactSeal{near}, ActorSession},
			{"before the file's own", []record.ArtifactSeal{near, own}, ActorSession},
			{"after the file's own", []record.ArtifactSeal{own, near}, ActorSession},
			{"an agent's near row alone", []record.ArtifactSeal{agent}, "none"},
			{"the session's, then an agent's under the same path", []record.ArtifactSeal{near, agent}, "none"},
		} {
			rClear(t, w)
			for _, r := range c.rows {
				tRow(t, w, r)
			}
			if got := last(); got != c.want {
				t.Errorf("%q, %s: %s, want %s", odd, c.name, got, c.want)
			}
		}
		rClear(t, w)
		tRow(t, w, near)
		tPut(t, strings.TrimSuffix(f, ".md")+odd+".md", rSealed)
		if got := last(); got != "none" {
			t.Errorf("%q, another file at that path: %s", odd, got)
		}
	}
}

// A file refused by a near path's row stays refused when it is written again, and the text says so: it names that
// path and the two ways out, and each of them works.
func TestNearRowWayOut(t *testing.T) {
	w, _ := basetest.World(t)
	gone, f := tShard(w, "\u00e9.md"), tShard(w, "\u00e8.md")
	put := func(at, text string) {
		tPut(t, at, text)
		if got := rTool(w, tState(w), at); got != "recorded" {
			t.Fatalf("%s: %s", filepath.Base(at), got)
		}
	}
	put(gone, rEdited)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 2; n++ {
		put(f, rSealed)
		got, err := Check(w, tState(w), []string{f})
		if err != nil || got[0].Status != StatusMismatch || !strings.Contains(got[0].Text, "\u00e9.md") ||
			!strings.Contains(got[0].Text, "does not clear it") || strings.Contains(got[0].Text, "re-dispatch") {
			t.Errorf("written %d time(s): %+v %v", n, got, err)
		}
	}
	other := tShard(w, "e.md")
	put(other, rSealed)
	if got := rCheck(w, other); got != "exit 0 match" {
		t.Errorf("the same text under a name with an ASCII letter more: %s", got)
	}
	put(gone, rEdited)
	if got := rCheck(w, f); got != "exit 0 match" {
		t.Errorf("the other file back: %s", got)
	}
}

// A row near either name of a file refuses it: the name it was asked for, a link, or the one that leads to.
func TestNearRowPathOfALink(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), rSealed)
	name := tShard(w, "z.md")
	if err := os.Symlink(f, name); err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{name, f} {
		rClear(t, w)
		row := tAgentRow(w, f, rEdited)
		row.Path = tPath(w, at) + "\u00a0"
		tRow(t, w, row)
		if got := rCheck(w, name); got != "exit 1" {
			t.Errorf("a row near %s, the link asked for: %s", filepath.Base(at), got)
		}
	}
}

// A review shard asked for by another name is judged by both names, and each judgement reads it: one that cannot be
// made is an error, whatever the other says.
func TestReviewOtherNameUnread(t *testing.T) {
	w, f := uReview(t, uMarked("text\n"), uMarked("text\n"))
	other := rOther(t, f, true)
	tRow(t, w, record.ArtifactSeal{Path: tReviewRel(filepath.Base(other)), Root: w.Root, Actor: ActorAgent, AgentID: tAgent, Tool: "Write",
		SHA256: Sha([]byte(uMarked("text\n"))), BodySHA: reviewBodyHash([]byte(uMarked("text\n")))})
	reads := func(q string) bool { return q == "read "+f }
	for k, want := range map[int]string{1: "fault " + CauseEnvironment, 2: "fault " + CauseEnvironment, 3: ReviewSound} {
		asked, seen := failAt(w, reads, k, false)
		if got := uReviewSay(asked, other); got != want || seen.asked != min(k, 2) {
			t.Errorf("failing from read %d on, %d asked: %s, want %s", k, seen.asked, got, want)
		}
	}
}

// A sealed name with a letter outside ASCII that links to this file, or to its directory, is near the file's: its
// row refuses the file, and is the session's last write, after a newer row under the file's own name too. The same
// holds with the link asked for and the row under the file's name.
func TestNearRowSealedLink(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), rSealed)
	name := strings.TrimSuffix(f, ".md") + "\u4e2d.md"
	if err := os.Symlink(f, name); err != nil {
		t.Fatal(err)
	}
	row := tAgentRow(w, f, rEdited)
	row.Path = strings.TrimSuffix(row.Path, ".md") + "\u4e2d.md"
	tRow(t, w, row)
	if got := rCheck(w, f); got != "exit 1" {
		t.Errorf("a row of other bytes under the link's name: %s", got)
	}
	tRow(t, w, tAgentRow(w, f, rSealed))
	if got := rCheck(w, f); got != "exit 1" {
		t.Errorf("the file's own row after it: %s", got)
	}
	for _, dir := range []bool{false, true} {
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, "a.md"), rSealed)
		link := strings.TrimSuffix(f, ".md") + "\u4e2d.md"
		err := error(nil)
		if dir {
			at := filepath.Dir(f) + "\u4e2d"
			link, err = at+"/a.md", os.Symlink(filepath.Dir(f), at)
		} else {
			err = os.Symlink(f, link)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, asked := range []string{f, link} {
			rTwoNames(t, w, asked, map[string]string{f: link, link: f}[asked])
		}
	}
}

// rTwoNames puts an older row under one name of a file and a newer agent's row of its bytes under another: the
// file asked for is refused for the older one's other bytes, and its last write is the session's.
func rTwoNames(t *testing.T, w base.World, asked, other string) {
	t.Helper()
	path := func(at string) string { return strings.TrimPrefix(at, w.Root+"/") }
	for _, c := range []struct{ older, newer string }{{other, asked}, {asked, other}} {
		old, own := tAgentRow(w, asked, rEdited), tAgentRow(w, asked, rSealed)
		old.Path, own.Path = path(c.older), path(c.newer)
		rClear(t, w)
		tRow(t, w, old)
		tRow(t, w, own)
		if got := rCheck(w, asked); got != "exit 1" {
			t.Errorf("%s asked for, a row of other bytes under %s, then one under %s: %s", filepath.Base(asked), c.older, c.newer, got)
		}
		rClear(t, w)
		old.SHA256, old.Actor, old.AgentID = own.SHA256, ActorSession, ""
		tRow(t, w, old)
		tRow(t, w, own)
		if got, err := LastToolRow(w, tState(w), []string{asked}); err != nil || !got[0].Has || got[0].Row.Actor != ActorSession {
			t.Errorf("%s asked for, the session's row under %s, then an agent's under %s: %+v %v", filepath.Base(asked), c.older, c.newer, got, err)
		}
	}
}

// A file asked for by a link's name is judged by the newest row under that name too: a later row under the name it
// leads to hides neither its refusal nor the session's write.
func TestAskedNameRow(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), rSealed)
	link := tShard(w, "az.md")
	if err := os.Symlink(f, link); err != nil {
		t.Fatal(err)
	}
	old, own := tAgentRow(w, f, rEdited), tAgentRow(w, f, rSealed)
	old.Path = tPath(w, link)
	tRow(t, w, old)
	tRow(t, w, own)
	if got := rCheck(w, link); got != "exit 1" {
		t.Errorf("a row of other bytes under the link's name, then one under the file's: %s", got)
	}
	if got := rCheck(w, f); got != "exit 0 match" {
		t.Errorf("the file by its own name: %s", got)
	}
	tRow(t, w, func() record.ArtifactSeal { r := old; r.SHA256 = own.SHA256; return r }())
	if got := rCheck(w, link); got != "exit 0 match" {
		t.Errorf("the link's name sealed again: %s", got)
	}
	rClear(t, w)
	old.SHA256, old.Actor, old.AgentID = own.SHA256, ActorSession, ""
	tRow(t, w, old)
	tRow(t, w, own)
	for at, want := range map[string]string{link: ActorSession, f: ActorAgent} {
		if got, err := LastToolRow(w, tState(w), []string{at}); err != nil || !got[0].Has || got[0].Row.Actor != want {
			t.Errorf("%s, the session's row under the link's name, then an agent's under the file's: %+v %v", filepath.Base(at), got, err)
		}
	}
	// A third row, under the link's name again, whose tree is this one by another name: it hides neither.
	again := filepath.Join(filepath.Dir(w.Root), filepath.Base(w.Root)+"-again")
	if err := os.Symlink(w.Root, again); err != nil {
		t.Fatal(err)
	}
	third := own
	third.Path, third.Root = tPath(w, link), again
	tRow(t, w, third)
	if got, err := LastToolRow(w, tState(w), []string{link}); err != nil || !got[0].Has || got[0].Row.Actor != ActorSession {
		t.Errorf("then an agent's under the link's name, the tree named otherwise: %+v %v", got, err)
	}
	rClear(t, w)
	old = tAgentRow(w, link, rEdited)
	for _, r := range []record.ArtifactSeal{old, own, third} {
		tRow(t, w, r)
	}
	if got := rCheck(w, link); got != "exit 1" {
		t.Errorf("other bytes under the link's name, then the file's bytes under its own and under the link's with the tree named otherwise: %s", got)
	}
}

// A marker line is one text or it is refused: a NUL in the file, or bytes that are no UTF-8 in the line.
func TestGarbledMarker(t *testing.T) {
	mark := uMarked("text\n")
	nulBody, badBody := "te\x00xt\n", "te\xffxt\n"
	for _, c := range []struct{ name, text, want string }{
		{"as it is", mark, "admitted"},
		{"a NUL in the seat", strings.Replace(mark, "adversary", "adver\x00sary", 1), "refused"},
		{"a NUL line after it", mark + "\x00\n", "refused"},
		{"a NUL right after it", strings.TrimSuffix(mark, "\n") + "\x00\n", "refused"},
		{"a NUL in the text above", uMarked(nulBody), "refused"},
		{"bytes that are no UTF-8 in the seat", strings.Replace(mark, "adversary", "adver\xffsary", 1), "refused"},
		{"bytes that are no UTF-8 in the text above", uMarked(badBody), "admitted"},
		{"a NUL and no marker", "te\x00xt\n", "admitted"},
	} {
		w, _ := basetest.World(t)
		f := tPut(t, tShard(w, "a.md"), c.text)
		tRow(t, w, tAgentRow(w, f, c.text))
		if got := rAdmit(w, f); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// A line end that cannot be written keeps the row out: the next append would put it on the unfinished line.
func TestLineEndNotWritten(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), rSealed)
	ledger := record.ArtifactLedgerPath(w)
	tPut(t, ledger, "unfinished")
	once := w
	once.FS = &oneBadAppend{FS: w.FS}
	if got := rTool(once, tState(w), f); got != "fault ledger" {
		t.Errorf("the line end is not written: %s", got)
	}
	if got, err := os.ReadFile(ledger); err != nil || string(got) != "unfinished" {
		t.Errorf("the ledger is %q (%v)", got, err)
	}
}

// oneBadAppend fails the first append and no other.
type oneBadAppend struct {
	base.FS
	done bool
}

func (o *oneBadAppend) Append(p string, data []byte, mode uint32) error {
	if !o.done {
		o.done = true
		return &os.PathError{Op: "append", Path: p, Err: os.ErrPermission}
	}
	return o.FS.Append(p, data, mode)
}

// A ledger whose last line has no line end gets one before a row is added, so both rows are read.
func TestLedgerWithNoLineEnd(t *testing.T) {
	for _, cut := range []bool{false, true} {
		w, _ := basetest.World(t)
		a, b := tPut(t, tShard(w, "a.md"), rSealed), tPut(t, tShard(w, "b.md"), rSealed)
		tRow(t, w, tAgentRow(w, a, rSealed))
		ledger := record.ArtifactLedgerPath(w)
		was, err := os.ReadFile(ledger)
		if err != nil {
			t.Fatal(err)
		}
		if cut {
			if err := os.WriteFile(ledger, []byte(strings.TrimSuffix(string(was), "\n")), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got := rTool(w, tState(w), b); got != "recorded" {
			t.Fatalf("cut %v: %s", cut, got)
		}
		if lines := tLedgerLines(t, w); len(lines) != 2 || lines[0] != string(was) {
			t.Errorf("cut %v: %q", cut, lines)
		}
		for _, f := range []string{a, b} {
			if got := rCheck(w, f); got != "exit 0 match" {
				t.Errorf("cut %v, %s: %s", cut, filepath.Base(f), got)
			}
		}
		// The same with the ledger unreadable: no row, and the ledger as it was.
		shut, _ := failAt(w, func(q string) bool { return q == "read "+ledger }, 1, false)
		if got := rTool(shut, tState(w), b); got != "fault ledger" {
			t.Errorf("cut %v, a ledger that cannot be read: %s", cut, got)
		}
		if n := len(tLedgerLines(t, w)); n != 2 {
			t.Errorf("cut %v: %d lines after a row that was refused", cut, n)
		}
	}
}
