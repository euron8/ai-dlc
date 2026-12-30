package state

import (
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

func anchorEntry(n, sha string) string {
	return "- sprint: " + n + "\n  sha: " + sha + "\n  closed_at: 2026-01-01T00:00:00Z\n"
}

func anchorNew(t *testing.T, entries ...string) (k *retroKit, rel, archive, header string) {
	t.Helper()
	return anchorOn(t, retroNew(t, basetest.In("deep")), entries...)
}

func anchorOn(t *testing.T, kit *retroKit, entries ...string) (k *retroKit, rel, archive, header string) {
	t.Helper()
	k = kit
	k.schema("audit-anchors.json")
	schema, err := record.CloseAnchorsLoadSchema(k.w)
	if err != nil {
		t.Fatal(err)
	}
	header = record.CloseAnchorsRender(schema.Label)
	rel = retroAnchorsRel()
	if len(entries) > 0 {
		k.put(rel, header+"\n## Entries\n\n```yaml\n"+strings.Join(entries, "")+"```\n")
	}
	return k, rel, record.CloseAnchorsArchiveName(rel), header
}

const anchorSha = "0123456789abcdef0123456789abcdef01234567"

func TestRetroAnchor(t *testing.T) {
	basetest.Beside(t)
	k, rel, archive, header := anchorNew(t)
	pending := "- sprint: 9\n  sha: PENDING\n  closed_at: PENDING\n"
	k.want("no file", 0, "done", RetroAnchor, []string{"9"}, "ANCHOR: sprint 9 entry appended\n", "PASS: 1 entry checked")
	first := k.get(rel)
	if first != header+"\n## Entries\n\n```yaml\n"+pending+"```\n" {
		t.Errorf("%s", first)
	}
	was, err := os.Stat(k.w.Root + "/" + rel)
	if err != nil {
		t.Fatal(err)
	}
	k.want("again", 0, "done", RetroAnchor, []string{"9"}, "ANCHOR: sprint 9 already has an entry\n")
	is, err := os.Stat(k.w.Root + "/" + rel)
	if err != nil || !os.SameFile(was, is) || k.get(rel) != first || k.there(archive) {
		t.Error("the second run wrote")
	}
	k.put(rel, "# Mine\n\n```yaml\n"+anchorEntry("6", anchorSha)+anchorEntry("7", anchorSha)+"```\nwords\n```yaml\n"+anchorEntry("8", anchorSha)+"```\nend\n")
	k.want("a file with no header, and one entry too many", 0, "done", RetroAnchor, []string{"9"}, "appended", "ANCHOR: pruned 1 of 4 entr(ies) to "+archive)
	if got := k.get(rel); got != header+"\n# Mine\n\n```yaml\n"+anchorEntry("7", anchorSha)+"```\nwords\n```yaml\n"+anchorEntry("8", anchorSha)+pending+"```\nend\n" {
		t.Errorf("%s", got)
	}
	if got := k.get(archive); got != "# Audit Anchors — Archive\n"+anchorEntry("6", anchorSha) {
		t.Errorf("%s", got)
	}
	k.want("a sprint of the archive", 0, "done", RetroAnchor, []string{"6"}, "ANCHOR: sprint 6 already has an entry\n")
	k.want("two digits and one", 0, "done", RetroAnchor, []string{"99"}, "ANCHOR: sprint 99 entry appended\n", "pruned 1 of 4")
	if got := k.get(archive); !strings.HasSuffix(got, anchorEntry("6", anchorSha)+anchorEntry("7", anchorSha)+"```\nwords\n```yaml\n") {
		t.Errorf("%s", got)
	}
	for _, args := range [][]string{nil, {"03"}, {"x"}, {"3", "4"}} {
		k.want("arguments", 2, "", RetroAnchor, args)
	}
}

// The header's place is the only thing that is written again.
func TestRetroAnchorHeader(t *testing.T) {
	basetest.Beside(t)
	k, rel, _, header := anchorNew(t, anchorEntry("2", anchorSha))
	whole := k.get(rel)
	schema, err := record.CloseAnchorsLoadSchema(k.w)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"a line of it changed":  strings.Replace(whole, "\n", "\nmore\n", 1),
		"as rendered unphased":  record.CloseAnchorsRenderUnphased(schema.Label) + strings.TrimPrefix(whole, header),
		"as rendered before it": record.CloseAnchorsRenderBefore(schema) + strings.TrimPrefix(whole, header),
	} {
		k.put(rel, "before\n"+text)
		k.want(name, 0, "done", RetroAnchor, []string{"2"})
		if got := k.get(rel); got != "before\n"+whole {
			t.Errorf("%s: %s", name, got)
		}
	}
	// An entry below the last fence is still older than a new one; a file with no fence gets one.
	for name, text := range map[string]string{"an entry below the fence": header + "```yaml\n```\n" + anchorEntry("2", anchorSha), "no fence": header + strings.TrimSuffix(anchorEntry("2", anchorSha), "\n")} {
		k.put(rel, text)
		k.want(name, 0, "done", RetroAnchor, []string{"3"}, "PASS: 2 entries")
		if got := k.get(rel); got != strings.TrimSuffix(text, "\n")+"\n```yaml\n- sprint: 3\n  sha: PENDING\n  closed_at: PENDING\n```\n" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestRetroAnchorRefused(t *testing.T) {
	basetest.Beside(t)
	k, rel, archive, header := anchorNew(t, anchorEntry("1", anchorSha), anchorEntry("2", anchorSha), anchorEntry("3", anchorSha))
	whole := k.get(rel)
	schema, err := record.CloseAnchorsLoadSchema(k.w)
	if err != nil {
		t.Fatal(err)
	}
	open := strings.Index(header, "\n")
	for name, text := range map[string]string{
		"a carriage return after the marker line": strings.Replace(whole, "\n", "\r\n", 1),
		"a header that is not closed":             header[:open+1] + "```yaml\n```\n",
		"a changed marker line":                   strings.Replace(whole, " -->", " mine -->", 1),
		"two headers":                             header + whole,
		"two headers, one of them older":          record.CloseAnchorsRenderBefore(schema) + whole,
		"a line end inside a line":                strings.Replace(whole, "- sprint: 2", "x\u2028- sprint: 2", 1),
	} {
		k.put(rel, text)
		k.want(name, 1, "refused", RetroAnchor, []string{"4"}, "ANCHOR: HARD_BLOCK "+rel, "nothing was written")
		if k.get(rel) != text || k.there(archive) {
			t.Errorf("%s: a refused call wrote", name)
		}
	}
	k.put(rel, whole+"\xff")
	k.want("no text", 2, "", RetroAnchor, []string{"4"})
	k.put(rel, whole)
	k.put(archive, "# Old\n"+anchorEntry("1", "other"))
	k.want("another entry of that sprint in the archive", 1, "refused", RetroAnchor, []string{"4"}, "ANCHOR: HARD_BLOCK "+archive+": the entry of sprint 1 stands there with other text")
	if k.get(rel) != whole {
		t.Error("a refused call wrote")
	}
	// A call that ended after its first write left the entry in both files.
	k.put(archive, "# Old\n"+anchorEntry("1", anchorSha))
	k.want("run again after half of it", 0, "done", RetroAnchor, []string{"4"}, "pruned 1 of 4")
	if k.get(archive) != "# Old\n"+anchorEntry("1", anchorSha) || strings.Contains(k.get(rel), "- sprint: 1\n") {
		t.Errorf("%s\n%s", k.get(archive), k.get(rel))
	}
	k.put(rel, strings.Replace(whole, "- sprint: 3\n  sha: ", "- sprint: 3\n  shape: ", 1))
	k.want("an entry the rule refuses", 1, "refused", RetroAnchor, []string{"4"}, "refused "+rel)
}

// finishPart runs one part of finish alone, with the trunk commit that finish hands it, and does not push. It ends as finish
// does for that part's error.
func finishPart(part func(f *retroFinishing, trunk string) error) func(base.World, []string) base.Result {
	return func(w base.World, args []string) base.Result {
		f := &retroFinishing{w: retroWorld(w), n: args[0], pr: args[1]}
		trunk, err := retroGitLine(f.w, "rev-parse", retroTrunk)
		if err == nil {
			err = part(f, trunk)
		}
		if said := (errRetroFinish{}); errors.As(err, &said) {
			return retroAnswer(1, said.outcome)
		}
		if err != nil {
			return retroCannot(w, RetroFinishVerb, err)
		}
		return retroAnswer(0, "done")
	}
}

// The rows ask finish for its backfill alone; the refusal that must not push, and the finish after it, are whole.
func TestRetroBackfill(t *testing.T) {
	basetest.Beside(t)
	k, at := finishNew(t)
	three, backfill := []string{"3", "7"}, finishPart((*retroFinishing).backfill)
	merged := k.git("rev-parse", "HEAD")
	whole := k.get(at["anchors"])
	text := strings.Replace(whole, "```\n", "```\nmine\n", 1)
	k.put(at["anchors"], text)
	k.want("another change of the file", 2, "", backfill, three, "holds a change that is not this sprint's backfill: commit it or put it back, then run `scripts/ai-dlc/go/ai-dlc retro finish 3 7` again")
	if k.get(at["anchors"]) != text {
		t.Error("a refused backfill wrote")
	}
	// A call that ended before its commit left the entry filled.
	k.put(at["anchors"], strings.NewReplacer("\n  sha: PENDING", "\n  sha: "+anchorSha, "at: PENDING", "at: 2026-01-01T00:00:00Z").Replace(whole))
	k.want("filled and not committed", 0, "done", backfill, three, "audit-anchor backfilled with "+anchorSha)
	if k.git("show", "HEAD:"+at["anchors"]) != strings.TrimSpace(k.get(at["anchors"])) || strings.Contains(k.get(at["anchors"]), merged) {
		t.Errorf("%s", k.get(at["anchors"]))
	}
	k, at = finishNew(t)
	k.want("no entry of the sprint", 0, "done", backfill, []string{"33", "7"}, "FINISH: no audit-anchors entry for sprint 33 — the anchor step did not run")
	if k.get(at["anchors"]) != whole {
		t.Error("another sprint's entry was filled")
	}
	k, at = finishNew(t, basetest.OnlyThisTest)
	k.put(at["anchors"], strings.Replace(whole, "\n  sha: PENDING", "\n  sha: <PENDING-S3>", 1))
	k.commitStaged("no change")
	k.git("commit", "-q", "-m", "a placeholder of another form", "--", at["anchors"])
	k.want("a sha of another form", 0, "done", backfill, three, `holds sha "<PENDING-S3>", which is neither PENDING nor a commit name: left as it is`, "audit-anchor closing time written")
	k, at = finishNew(t, basetest.OnlyThisTest)
	k.git("rm", "-q", "--cached", "--", at["anchors"])
	k.commitStaged("the anchors out of git")
	k.want("a file git does not hold", 2, "", backfill, three, "is not in HEAD, so its backfill cannot be a commit of its own")
	k.put(".gitignore", at["anchors"]+"\n")
	k.want("a file git ignores", 0, "done", backfill, three, "is ignored by git: left out of the commit")
	if !strings.Contains(k.get(at["anchors"]), "\n  sha: "+merged+"\n") {
		t.Errorf("the ignored file was not filled: %s", k.get(at["anchors"]))
	}
	k, at = finishNew(t, basetest.BetweenRuns)
	text = strings.Replace(whole, "\n  sha: PENDING", "\n  note: a\r  sha: PENDING", 1)
	k.put(at["anchors"], text)
	k.git("commit", "-q", "-m", "a line end the fill does not cut at", "--", at["anchors"])
	k.want("a sha its reader sees and the fill does not", 2, "", backfill, three, "gives no commit after the backfill", "commit the file, then run `scripts/ai-dlc/go/ai-dlc retro finish 3 7` again")
	if k.get(at["anchors"]) != text {
		t.Error("a refused backfill wrote")
	}
	text = strings.Replace(whole, "\n  sha: PENDING", "\n  # words\n  sha: PENDING", 1)
	k.put(at["anchors"], text)
	k.git("commit", "-q", "-m", "a line that is no field", "--", at["anchors"])
	pushed := k.gitIn(k.bare, "rev-parse", "main")
	if out := k.want("an entry that its reader ends early", 2, "", RetroFinish, three, "gives no commit after the backfill"); strings.Contains(out, "closed and pushed") {
		t.Error(out)
	}
	if k.get(at["anchors"]) != text || k.gitIn(k.bare, "rev-parse", "main") != pushed {
		t.Error("a refused backfill wrote or pushed")
	}
	k.put(at["anchors"], strings.Replace(k.get(at["anchors"]), "\n  # words", "", 1))
	k.git("commit", "-q", "-m", "the line taken out", "--", at["anchors"])
	k.want("what the refusal asks for", 0, "closed", RetroFinish, three, "audit-anchor backfilled with "+pushed)
	if strings.Contains(k.get(at["anchors"]), "\n  sha: PENDING") {
		t.Error(k.get(at["anchors"]))
	}
}

func TestRetroAnchorsFill(t *testing.T) {
	basetest.Beside(t)
	const label = "x"
	for _, c := range []struct{ name, text, want string }{
		{"this sprint's alone", "- sprint: 2\n  sha: PENDING\n- sprint: 3\n  sha: PENDING-S3\n  closed_at: PENDING # later\n- sprint: 30\n  sha: PENDING\n", "- sprint: 2\n  sha: PENDING\n- sprint: 3\n  sha: S\n  closed_at: T\n- sprint: 30\n  sha: PENDING\n"},
		{"what is filled stays", "- sprint: 3\n  sha: abc\n  closed_at: PENDING", "- sprint: 3\n  sha: abc\n  closed_at: T"},
		{"text below the entry", "- sprint: 3\n  sha: PENDING\n```\nwords\n  sha: PENDING\n", "- sprint: 3\n  sha: S\n```\nwords\n  sha: PENDING\n"},
		{"a line that is no field", "- sprint: 3\n  # x\n  sha: PENDING\n- x\n  closed_at: PENDING\n", "- sprint: 3\n  # x\n  sha: S\n- x\n  closed_at: T\n"},
		{"the commit first", "- sha: PENDING\n  sprint: 3\n", "- sha: S\n  sprint: 3\n"},
	} {
		got, held, err := record.RetroAnchorsFill(c.text, label, "3", "S", "T")
		if err != nil || got != c.want || !held.Found {
			t.Errorf("%s: %q %v %v", c.name, got, held, err)
		}
	}
}

// A file that another writer changed since it was read is left as that writer left it.
func TestRetroAnchorWrite(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	k.put("a", "theirs\n")
	if err := retroAnchorWrite(retroWorld(k.w), "a", []byte("mine\n"), true, "new\n"); err == nil || k.get("a") != "theirs\n" {
		t.Errorf("%v %q", err, k.get("a"))
	}
}

// A path that could write a line of its own is quoted in every error of these verbs.
func TestRetroShownPaths(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	w := retroWorld(k.w)
	name := "x\u2028y"
	k.put(name, "\x00")
	_, _, err := retroReadText(w, retroAt(w, name))
	if err == nil || strings.Contains(err.Error(), "\u2028") || !strings.Contains(err.Error(), `x\u2028y`) {
		t.Errorf("%v", err)
	}
	for _, c := range []struct {
		run  func(base.World, []string) base.Result
		args []string
	}{
		{DeploySmoke, []string{"3", "no\u2028report"}}, {RetroArchiveBacklog, []string{"no\u2028ids"}}, {ArchIndex, []string{"--doc", "no\u2028doc"}},
		{ArchPrenonce, []string{"--sprint", "3", "--root", "no\u2028root"}}, {ArchPrenonce, []string{"--sprint", "3", "--pending", "no\u2028file"}},
	} {
		if _, out := k.run(c.run, c.args...); strings.Contains(out, "\u2028") || !strings.Contains(out, `no\u2028`) {
			t.Errorf("%q prints %q", c.args, out)
		}
	}
}

// So is one that an error of the file system holds.
func TestRetroShownError(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	name := "no\u2028read"
	k.put(name, "x")
	syncTestChmod(t, k.w, name, 0)
	_, out := k.run(ArchPrenonce, "--sprint", "3", "--pending", name)
	syncTestChmod(t, k.w, name, 0o644)
	if strings.Contains(out, "\u2028") || !strings.Contains(out, "E1 PENDING") || !strings.Contains(out, `no\u2028read`) {
		t.Errorf("%q", out)
	}
	if said := retroSaid(errors.New("a\nb")); said != `"a\nb"` {
		t.Errorf("%s", said)
	}
}

// A sprint that shipped as one phase of a plan gets its anchor without a retro, also in a file whose header was
// rendered before that reason was added: every check that reads the file passes, in the order the steps run them,
// and the next retro renders the header again. The one commit is what the record has to name.
func TestPhasedAnchor(t *testing.T) {
	basetest.Beside(t)
	k, rel, _, header := anchorOn(t, retroNewToChange(t, basetest.OnlyThisTest), anchorEntry("3", anchorSha))
	schema, err := record.CloseAnchorsLoadSchema(k.w)
	if err != nil {
		t.Fatal(err)
	}
	old := record.CloseAnchorsRenderUnphased(schema.Label)
	if old == header || strings.Contains(old, "phased") || !strings.Contains(old, "`close_reason: reset|abandoned` ") {
		t.Fatalf("the header before the reason was added: %s", old)
	}
	was := old + strings.TrimPrefix(k.get(rel), header)
	k.put(rel, was)
	squash := k.commitStaged("the squash of sprint 4")
	k.want("the file as an earlier release left it", 0, "", checks.CloseAuditAnchors, []string{rel}, "PASS: 1 entry")
	k.want("the next sprint before the record", 1, "", checks.ClosePriorAnchor, []string{rel, "5"}, "no entry for sprint 4")
	k.want("a reason of no set", 1, "", checks.CloseAuditClose, []string{rel, "4", "shipped", squash}, "not one of reset, abandoned, phased")
	if k.get(rel) != was {
		t.Error("a refused record wrote")
	}
	k.want("the record", 0, "", checks.CloseAuditClose, []string{rel, "4", "phased", squash}, squash)
	if got := k.get(rel); got != was+"- sprint: 4\n  sha: "+squash+"\n  close_reason: phased\n" {
		t.Errorf("%s", got)
	}
	k.want("Check 18, the entries", 0, "", checks.CloseAuditEntries, []string{rel})
	k.want("Check 18, the anchor", 0, "", checks.ClosePriorAnchor, []string{rel, "5"}, "close_reason: phased", squash)
	k.want("the whole file under the old header", 0, "", checks.CloseAuditAnchors, []string{rel}, "PASS: 2 entries")
	k.want("the next retro", 0, "done", RetroAnchor, []string{"5"}, "ANCHOR: sprint 5 entry appended\n", "PASS: 3 entries")
	if got := k.get(rel); !strings.HasPrefix(got, header) || strings.Count(got, "BEGIN GENERATED") != 1 {
		t.Errorf("the header was not rendered again: %s", got)
	}
}

// What the size check prints for an audit anchors file over budget is typed as printed: the closed sprint's close
// record, then its anchor. The file is within budget after them, the next sprint's prior anchor resolves and the
// older records stand in the archive as they were.
func TestPrunedAnchorsRemedy(t *testing.T) {
	basetest.Beside(t)
	// Degree 3: the test writes the anchors, and a close record needs a commit that resolves.
	kit := retroFrom(t, retroOne, nil)
	sha := kit.git("rev-parse", "HEAD")
	const closed = 251
	var records []string
	for n := 1; n <= closed; n++ {
		records = append(records, record.CloseAnchorsCloseRecord(strconv.Itoa(n), sha, "phased"))
	}
	k, rel, archive, _ := anchorOn(t, kit, records[:closed-1]...)
	k.w.Cwd = k.w.Root
	r, out := k.run(checks.ArtifactBudget)
	if r.Exit != 1 || !strings.Contains(out, "-> prune") {
		t.Fatalf("exit %d\n%s", r.Exit, out)
	}
	var printed []string
	for _, line := range strings.Split(out, "\n") {
		if at := strings.TrimSpace(line); strings.HasPrefix(at, "scripts/ai-dlc/go/ai-dlc"+" ") {
			printed = append(printed, at)
		}
	}
	steps := []struct{ verb, outcome string }{{checks.CloseAuditCloseVerb, ""}, {RetroAnchorVerb, "done"}}
	if len(printed) != len(steps) {
		t.Fatalf("%d commands printed, want %d\n%s", len(printed), len(steps), out)
	}
	filled := strings.NewReplacer("<N>", strconv.Itoa(closed), "<reset|abandoned|phased>", "phased", "<sha>", sha)
	for i, line := range printed {
		words := strings.Fields(filled.Replace(line))
		at := slices.IndexFunc(base.Verbs(), func(v base.Verb) bool { return v.Name == steps[i].verb })
		if at < 0 || len(words) < 3 || words[1]+" "+words[2] != steps[i].verb {
			t.Fatalf("%q is not %q", line, steps[i].verb)
		}
		k.want(line, 0, steps[i].outcome, base.Verbs()[at].Run, words[3:])
	}
	k.want("the size check after them", 0, "", checks.ArtifactBudget, nil)
	live := k.get(rel)
	if n := strings.Count(live, "\n  close_reason: phased\n"); n != 3 {
		t.Errorf("the live file keeps %d records, want 3:\n%s", n, live)
	}
	// The close record stands below the fence, so the three are asked for one by one.
	for _, kept := range records[closed-3:] {
		if !strings.Contains(live, kept) {
			t.Errorf("the live file does not keep %q:\n%s", kept, live)
		}
	}
	if got := k.get(archive); got != "# Audit Anchors — Archive\n"+strings.Join(records[:closed-3], "") {
		t.Errorf("the archive:\n%s", got)
	}
	k.want("the next sprint's prior anchor", 0, "", checks.ClosePriorAnchor, []string{rel, strconv.Itoa(closed + 1)}, sha)
}
