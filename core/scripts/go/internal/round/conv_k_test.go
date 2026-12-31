package round

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// The days the test projects install releases on, and passes opened around them.
const (
	convKDay1 = "2026-01-10T00:00:00Z"
	convKDay2 = "2026-02-10T00:00:00Z"
	convKDay3 = "2026-03-10T00:00:00Z"
	convKDay4 = "2026-04-10T00:00:00Z"
	convKDay5 = "2026-05-10T00:00:00Z"
)

const convKTestSprint = "_bmad-output/" + "planning-artifacts" + "/s7"

type convKScene struct {
	t *testing.T
	w base.World
}

// convKTestShared is each install history that more than one caller of convKTestScene asks for, prepared.
var convKTestShared = func() map[string]*basetest.Prepared {
	made := map[string]*basetest.Prepared{}
	for _, installs := range [][]string{
		{"0.600.0", convKDay1, "0.663.0", convKDay3},
		{"0.665.0", convKDay1, "9999.0.0", convKDay2},
		{"0.700.0", convKDay1},
		{"0.700.0", convKDay1, "9999.0.0", convKDay2},
		{"0.700.0", convKDay1, "9999.0.0", convKDay3},
		{"0.735.0", convKDay1, "0.744.0", convKDay2, "0.952.0", convKDay3, "9999.0.0", convKDay4},
		{"0.948.0", convKDay1, "0.949.0", convKDay3},
		{"0.952.0", convKDay1, "9999.0.0", convKDay3},
	} {
		made[strings.Join(installs, " ")] = basetest.Prepare(func(m *basetest.Making) error {
			for i := 0; i < len(installs); i += 2 {
				if err := convPreparedCommit(m.World, installs[i+1], convKVersionFile, "version: "+installs[i]+"\n", "install"); err != nil {
					return err
				}
			}
			return nil
		}, basetest.Installed())
	}
	return made
}()

// convKTestScene is a project whose history installs each version at its time: version, time, version, time.
func convKTestScene(t *testing.T, installs ...string) *convKScene {
	t.Helper()
	if made := convKTestShared[strings.Join(installs, " ")]; made != nil {
		w, _, _ := made.Copy(t)
		return &convKScene{t, w}
	}
	var w base.World
	if len(installs) > 0 {
		w, _ = basetest.WorldToChange(t, basetest.OtherChange("the scene commits the versions its caller names as the install history"), basetest.Installed())
	} else {
		w, _ = basetest.World(t, basetest.Installed())
	}
	s := &convKScene{t, w}
	s.install(installs...)
	return s
}

// convKTestSceneToChange is convKTestScene, over a history in convKTestShared, for a test that then commits to the project.
func convKTestSceneToChange(t *testing.T, why basetest.WhyChange, installs ...string) *convKScene {
	t.Helper()
	made := convKTestShared[strings.Join(installs, " ")]
	if made == nil {
		t.Fatalf("no prepared history %q", installs)
	}
	w, _, _ := made.CopyToChange(t, why)
	return &convKScene{t, w}
}

func (s *convKScene) install(installs ...string) {
	for i := 0; i < len(installs); i += 2 {
		s.put(convKVersionFile, "version: "+installs[i]+"\n")
		convTestGit(s.t, s.w, s.w.Root, installs[i+1], "add", "-f", convKVersionFile)
		convTestGit(s.t, s.w, s.w.Root, installs[i+1], "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "install")
	}
}

func (s *convKScene) put(rel, text string) string { return convTestPut(s.t, s.w, rel, text) }

// pass writes a pass file into the sprint and gives its path.
func (s *convKScene) pass(name, at string, lines ...string) string {
	return s.put(convKTestSprint+"/"+name, convTestPass(append(lines, "invoked_at: "+at, "verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 0")...))
}

func (s *convKScene) mapOf(dir string, rec record.PartMapRecord) {
	s.t.Helper()
	rec.Sprint, rec.Pass = "7", 1
	at := s.w.Root + "/" + convKTestSprint + "/shards/" + dir
	if err := s.w.FS.Mkdir(at, 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := record.PartMapWrite(s.w, at, rec); err != nil {
		s.t.Fatal(err)
	}
}

func (s *convKScene) run(files ...string) *convRun {
	s.t.Helper()
	r := convTestOpen(s.t, s.w, convModeFull, files...)
	for _, arm := range []func() *base.Result{r.convArmK, r.convArmK2, r.convArmK3} {
		res := arm()
		if res == nil {
			res, r.k.fault = r.k.fault, nil // as convGateRun asks after each arm
		}
		if res != nil {
			if res.Exit != 2 || res.Findings != nil {
				s.t.Errorf("could not run: %+v", *res)
			}
			r.unjudged = append(r.unjudged, "stop")
		}
	}
	return r
}

// want runs the three arms and compares what they answered: a finding as its rule word and `!`, an arm that
// could not judge as its name and reason, one that could not run as `stop`, in order, joined by `; `.
func (s *convKScene) want(name, want string, files ...string) *convRun {
	s.t.Helper()
	r := s.run(files...)
	var got []string
	for _, f := range r.findings {
		got = append(got, strings.TrimPrefix(f.Rule, "converge-")+"!")
		if strings.Count(f.Text, "Fix: ") != 1 || f.Path != files[len(files)-1] {
			s.t.Errorf("%s: finding %+v", name, f)
		}
	}
	for _, u := range r.unjudged {
		if !strings.HasPrefix(u, "ATTESTATION") {
			got = append(got, strings.ReplaceAll(u, "\t", " "))
		}
	}
	if have := strings.Join(got, "; "); have != want {
		s.t.Errorf("%s: %q, want %q\n%s", name, have, want, r.failText)
	}
	return r
}

func convKTestDoc(answer, sha string) record.PartMapRecord {
	rec := record.PartMapRecord{Kind: record.PartMapDocument, Answer: answer, Files: []record.PartMapFile{{Path: "/doc", SHA256: sha}}}
	switch answer {
	case record.PartMapMapped:
		rec.Rows, rec.Cross = []string{"01\t1\t2\t## a", "02\t3\t4\t## b"}, []string{"1\t1,2"}
	default:
		rec.Reason = "one part"
	}
	return rec
}

func TestConvKStories(t *testing.T) {
	basetest.Beside(t)
	stories := convKTestSprint + "/stories"
	s := convKTestScene(t, "0.600.0", convKDay1, "0.663.0", convKDay3)
	p1 := s.pass("stories-adversarial-p1.md", convKDay4, "artifact: "+stories+"/")
	s.put(stories+"/a.md", "a\n")
	s.put(stories+"/.b.md", "b\n")
	s.put(stories+"/b.txt", "b\n")
	s.want("one story", "", p1)
	s.put(stories+"/b.md", "b\n")
	s.want("two stories", "k!", p1)
	s.pass("stories-adversarial-p1.md", convKDay4, "artifact:", "artifact: "+s.w.Root+"/"+stories+"\r")
	s.want("an absolute path on the second line", "k!", p1)
	s.pass("stories-adversarial-p1.md", convKDay4, "artifact: "+stories, "shard_tool_use_ids: 1="+convKTestID)
	s.want("sharded", "", p1)
	s.pass("stories-adversarial-p1.md", convKDay4, "artifact: "+stories, "shard_tool_use_ids: 1=none")
	s.want("ids that are none", "k!", p1)
	for at, want := range map[string]string{convKDay3: "k!", convKDay2: "K legacy", "yesterday": "K undated", "": "K undated"} {
		s.pass("stories-adversarial-p1.md", at, "artifact: "+stories)
		s.want("opened "+at, want, p1)
	}
	// The series is dated on its first pass and judged on its last.
	s.pass("stories-adversarial-p1.md", convKDay2, "artifact: "+stories)
	p2 := s.pass("stories-adversarial-p2.md", convKDay4, "artifact: "+stories)
	s.want("a series opened before", "K legacy", p1, p2)
	s.pass("stories-adversarial-p1.md", convKDay4, "artifact: "+stories)
	s.pass("stories-adversarial-p2.md", convKDay4, "artifact: "+stories, "shard_tool_use_ids: 1="+convKTestID+" cross="+convKTestID)
	s.want("a sharded pass after", "", p1, p2)
	convKTestUnnamed(s)
	if os.Getuid() != 0 {
		s.pass("stories-adversarial-p2.md", convKDay4, "artifact: "+stories)
		dir := filepath.Join(s.w.Root, stories)
		if err := os.Chmod(dir, 0o311); err != nil {
			t.Fatal(err)
		}
		s.want("a directory that cannot be listed", "stop", p1, p2)
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConvKHistoryStates(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	s := &convKScene{t, w}
	s.put(convKTestSprint+"/stories/a.md", "a\n")
	s.put(convKTestSprint+"/stories/b.md", "b\n")
	p := s.pass("stories-adversarial-p1.md", convKDay5, "artifact: "+convKTestSprint+"/stories")
	s.want("no project above", "K no-stamp", p)
	s.put(convKVersionFile, "version: 0.700.0\n")
	s.want("no commit yet", "K no-history", p)
	s.put("x", "x\n")
	convTestGit(t, w, w.Root, convKDay1, "add", "-f", "x")
	convTestGit(t, w, w.Root, convKDay1, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "x")
	s.want("an untracked version", "K no-stamp", p)
	s.install("0.662.9", convKDay2)
	s.want("no such release", "K no-stamp", p)
	s.install("0.700.0", "2026-03-10T05:00:00+05:00")
	r := s.want("installed", "k!", p)
	if stamp, state := r.convKStamp(convKRelease); stamp != convKDay3 || state != "" {
		t.Errorf("stamp %q %q", stamp, state)
	}
	// Taken back and installed again: the first time counts.
	s.install("0.600.0", convKDay4, "0.700.0", convKDay5)
	if stamp, _ := s.run(p).convKStamp(convKRelease); stamp != convKDay3 {
		t.Errorf("stamp %q", stamp)
	}

	cut, _, _ := convKTestShallow(t, convShallowNewer)
	for _, f := range []string{"a.md", "b.md"} {
		cut.put("shallow/st/"+f, "x\n")
	}
	in := cut.put("shallow/stories-adversarial-p1.md", convTestPass("artifact: st", "invoked_at: 2030-01-01T00:00:00Z"))
	cut.want("a shallow clone, opened after the install it shows", "k!", in)

	calls := 0
	run := s.w.Run
	s.w.Run = func(c base.Cmd) base.Out {
		for _, a := range c.Argv {
			if a == "log" {
				calls++
			}
		}
		return run(c)
	}
	r = s.run(p)
	r.convKStamp("0.1.0")
	r.convKStamp(convKLoneRelease)
	if calls != 1 {
		t.Errorf("the history was read %d times", calls)
	}
	s.w.Run = func(base.Cmd) base.Out { return base.Out{Err: errors.New("no git")} }
	s.want("no git", "stop", p)
}

// A pass spelled from below the project, or through a link into it, finds the project.
func TestConvKRoot(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed(), basetest.In("sub/dir"))
	s := &convKScene{t, w}
	s.put(convKVersionFile, "version: 0.700.0\n")
	s.put("a/p1.md", "x\n")
	s.put("sub/"+convKVersionFile, "version: 0.700.0\n")
	if err := os.Symlink(w.Root+"/a", w.Root+"/sub/link"); err != nil {
		t.Fatal(err)
	}
	for pass, want := range map[string]string{
		"../../a/p1.md": w.Root, w.Root + "/a/p1.md": w.Root, "p1.md": w.Root + "/sub", w.Root + "/sub/link/p1.md": w.Root + "/sub",
		"/p1.md": "",
	} {
		if got := convTestTold(convKRoot(w, pass)); got != want {
			t.Errorf("%s: %q, want %q", pass, got, want)
		}
	}
}

func TestConvKDocument(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.665.0", convKDay1, "9999.0.0", convKDay3)
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	s.put("papers/prd.md", "x\n")
	pass := func(at string, lines ...string) string {
		return s.pass("prd-adversarial-p1.md", at, append([]string{"artifact: papers/prd.md", "artifact_sha: " + a}, lines...)...)
	}
	p := pass(convKDay4)
	r := s.want("no record", "k2!", p)
	if !strings.Contains(r.failText, "pass opened without the pass-directory call") {
		t.Errorf("text %q", r.failText)
	}
	pass(convKDay3)
	s.want("no record, opened at the stamp", "k2!", p)
	pass(convKDay2)
	s.want("no record, opened before", "K2 no-record", p)
	pass("soon")
	s.want("no record, no time", "K2 no-record", p)
	pass(convKDay4, "shard_tool_use_ids: 1="+convKTestID)
	s.want("no record, sectioned", "", p)

	pass(convKDay4)
	s.mapOf("prd-p1", convKTestDoc(record.PartMapMapped, a))
	s.want("parts", "k2!", p)
	pass(convKDay2)
	s.want("parts, opened before the cutover", "k2!", p)
	pass("2026-01-09T00:00:00Z")
	s.want("parts, a series opened before", "K2 legacy", p)
	pass(convKDay4, "shard_tool_use_ids: 9="+convKTestID)
	s.want("ids are not set against the map", "", p)
	pass(convKDay4)
	s.mapOf("prd-p1", convKTestDoc(record.PartMapSerial, a))
	s.want("one part", "", p)
	s.mapOf("prd-p1", convKTestDoc(record.PartMapSerial, b))
	s.want("other bytes, one part", "K2 bytes-moved", p)
	s.mapOf("prd-p1", convKTestDoc(record.PartMapMapped, b))
	s.want("other bytes, parts", "K2 bytes-moved", p)
	s.mapOf("prd-p1", convKTestDoc(record.PartMapUnread, ""))
	s.want("unread", "K2 unreadable", p)
	s.mapOf("prd-p1", convKTestSubject(2, 1))
	s.want("a subject's record", "K2 ambiguous", p)

	rec := convKTestSprint + "/shards/prd-p1/" + record.PartMapName
	s.put(rec, "map\tv2\n")
	s.want("malformed", "k2!", p)
	bare := convKTestDoc(record.PartMapSerial, a)
	bare.Files = nil
	s.mapOf("prd-p1", bare)
	s.want("a record that names no file", "k2!", p)
	full := filepath.Join(s.w.Root, rec)
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(full, 0o755); err != nil {
		t.Fatal(err)
	}
	s.want("a directory in its place", "stop", p)
	os.Remove(full)
	if err := os.Symlink("nowhere", full); err != nil {
		t.Fatal(err)
	}
	s.want("a link to nothing", "stop", p)
	os.Remove(full)
	if os.Getuid() != 0 {
		s.mapOf("prd-p1", convKTestDoc(record.PartMapMapped, a))
		if err := os.Chmod(full, 0); err != nil {
			t.Fatal(err)
		}
		s.want("bytes that cannot be read", "stop", p)
		os.Remove(full)
		s.want("gone", "k2!", p)
	}

	s.mapOf("prd-p1", convKTestDoc(record.PartMapMapped, a))
	for artifact, want := range map[string]string{"papers": "", "papers/gone.md": "K2 unreadable", "papers/prd.md/": "K2 unreadable",
		"papers/prd.md,papers/x.md": "K2 unreadable", "papers/prd.md\v(whole)": "k2!", "papers/prd.md\u00a0": "K2 unreadable", s.w.Root + "/papers/prd.md": "k2!"} {
		s.pass("prd-adversarial-p1.md", convKDay4, "artifact: "+artifact, "artifact_sha: "+a)
		s.want("artifact "+artifact, want, p)
	}
	s.pass("prd-adversarial-p1.md", convKDay4, "artifact: papers/prd.md", "artifact_sha: x="+a)
	s.want("no sha", "K2 unreadable", p)
}

// The missing record is dated on the pass that was opened without one, whenever its series began.
func TestConvKMixedSeries(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.700.0", convKDay1, "9999.0.0", convKDay3)
	s.put("papers/prd.md", "x\n")
	lines := []string{"artifact: papers/prd.md", "artifact_sha: " + strings.Repeat("a", 64)}
	p1 := s.pass("prd-adversarial-p1.md", "2026-01-01T00:00:00Z", lines...)
	p2 := s.pass("prd-adversarial-p2.md", convKDay4, lines...)
	s.want("the last pass after the cutover", "k2!", p1, p2)
	s.pass("prd-adversarial-p2.md", convKDay2, lines...)
	s.want("the last pass before it", "K2 no-record", p1, p2)

	u := convKTestScene(t, "0.1436.0", convKDay1)
	u.put("papers/prd.md", "x\n")
	u.want("no cutover installed", "K2 no-record", u.pass("prd-adversarial-p1.md", convKDay5, lines...))
}

func TestConvKCarryOver(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.700.0", convKDay1, "9999.0.0", convKDay3)
	a := strings.Repeat("a", 64)
	s.put(convKTestSprint+"/carry-over-evaluation.md", "x\n")
	doc := "artifact: " + convKTestSprint + "/carry-over-evaluation.md"
	first := func(at string, lines ...string) string {
		return s.pass("coe-adversarial-p1.md", at, append([]string{doc, "artifact_sha: " + a}, lines...)...)
	}
	p2 := s.pass("coe-adversarial-p2.md", convKDay5, doc, "artifact_sha: "+strings.Repeat("c", 64))
	s.want("no pass 1", "K2 no-record", p2)
	p1 := first(convKDay2)
	s.want("no record, pass 1 before the cutover", "K2 no-record", p1, p2)
	first(convKDay3)
	s.want("no record, pass 1 at the cutover", "k2!", p1, p2)
	s.want("pass 1 is read beside the series", "k2!", p2)
	first(convKDay4, "shard_tool_use_ids: 1="+convKTestID)
	s.want("pass 1 sectioned", "", p1, p2)
	first(convKDay4)
	s.mapOf("coe-p1", convKTestDoc(record.PartMapSerial, a))
	s.want("pass 1 over one part", "", p1, p2)
	s.mapOf("coe-p1", convKTestDoc(record.PartMapMapped, a))
	s.want("pass 1 over parts", "k2!", p1, p2)
	first("2026-01-01T00:00:00Z")
	s.want("pass 1 over parts, whatever its date", "k2!", p1, p2)
	s.mapOf("coe-p1", convKTestDoc(record.PartMapMapped, strings.Repeat("b", 64)))
	s.want("pass 1 over other bytes", "K2 bytes-moved", p1, p2)
	s.mapOf("coe-p1", convKTestDoc(record.PartMapUnread, ""))
	s.want("pass 1 unread", "K2 unreadable", p1, p2)
	s.put(convKTestSprint+"/shards/coe-p1/"+record.PartMapName, "")
	s.want("pass 1's record malformed", "k2!", p1, p2)
	s.pass("coe-adversarial-p2.md", convKDay5, doc, "shard_tool_use_ids: 1="+convKTestID)
	s.want("pass 2 sectioned", "", p1, p2)
	s.pass("coe-adversarial-p2.md", convKDay5, doc)
	s.pass("coe-adversarial-p1.md", convKDay4, "artifact: gone.md")
	s.want("pass 1 names no file", "K2 unreadable", p2)
	if os.Getuid() != 0 {
		first(convKDay4)
		s.closed(p1, "pass 1 cannot be read", "stop", "k2!", p2)
		s.mapOf("coe-p1", convKTestDoc(record.PartMapSerial, a))
		s.closed(convKTestSprint+"/shards/coe-p1/"+record.PartMapName, "pass 1's record cannot be read", "stop", "", p2)
	}
	os.Remove(p1)
	if err := os.Mkdir(p1, 0o755); err != nil {
		t.Fatal(err)
	}
	s.want("pass 1 is a directory", "K2 unreadable", p2)
}

// closed asks with a file nothing may read, and again once it can be read.
func (s *convKScene) closed(path, name, shut, open string, files ...string) {
	s.t.Helper()
	if !strings.HasPrefix(path, "/") {
		path = filepath.Join(s.w.Root, path)
	}
	for _, x := range []struct {
		mode os.FileMode
		want string
	}{{0, shut}, {0o644, open}} {
		if err := os.Chmod(path, x.mode); err != nil {
			s.t.Fatal(err)
		}
		s.want(name+" "+x.mode.String(), x.want, files...)
	}
}

// convKTestSubjectScene is a sprint with a subject manifest over two files.
func convKTestSubjectScene(t *testing.T, installs ...string) *convKScene {
	s := convKTestScene(t, installs...)
	s.put("papers/prd.md", "prd\n")
	s.put("papers/spec.md", "spec\n")
	s.put("papers/other.md", "other\n")
	s.put(convKTestSprint+"/"+convKManifestName, string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "7", Trunk: "main", Base: "b",
		Files: []record.PartSubjectFile{{Stem: "SPEC", Path: "papers/spec.md"}, {Stem: "prd", Path: "papers/prd.md"}}})))
	return s
}

func convKTestIDs(keys string) string {
	line := "shard_tool_use_ids:"
	for _, k := range base.FieldsAwk(keys) {
		line += " " + k + "=" + convKTestID
	}
	return line
}

func TestConvKSubject(t *testing.T) {
	basetest.Beside(t)
	s := convKTestSubjectScene(t, "0.735.0", convKDay1, "0.744.0", convKDay2, "0.952.0", convKDay3, "9999.0.0", convKDay4)
	manifest := "artifact: " + convKTestSprint + "/" + convKManifestName
	shas := "artifact_sha: SPEC=" + strings.Repeat("A", 64) + " prd@" + strings.Repeat("b", 64)
	pass := func(at string, lines ...string) string {
		return s.pass("requirements-adversarial-p1.md", at, append([]string{manifest, shas}, lines...)...)
	}
	p := pass(convKDay5)
	s.want("no record", "k3!", p)
	pass(convKDay3)
	s.want("no record, opened before the cutover", "K3 no-record", p)

	s.mapOf("requirements-p1", convKTestSubject(3, 3))
	pass(convKDay5, convKTestIDs("01 2 3 cross-1 cross-2 cross-3"))
	s.want("the map's set", "", p)
	pass(convKDay5, convKTestIDs("1 2 cross-1 cross-2 cross-3"))
	s.want("a part less", "k3!", p)
	pass(convKDay1, convKTestIDs("1 2 cross"))
	s.want("a part less, opened at the subject's release", "k3!", p)
	pass("2026-01-09T00:00:00Z", convKTestIDs("1 2 cross"))
	s.want("a part less, opened before it", "K3 legacy", p)
	pass("then", convKTestIDs("1 2 cross"))
	s.want("a part less, no time", "K3 undated", p)
	pass(convKDay5)
	s.want("no ids", "k3!", p)

	lone := convKTestIDs("1 2 3 cross")
	pass(convKDay3, lone)
	s.want("one cross, opened at its release", "", p)
	pass("2026-03-09T23:59:59Z", lone)
	s.want("one cross, opened before it", "k3!", p)
	pass(convKDay2, lone)
	s.want("one cross, opened at the groups' release", "k3!", p)
	pass("2026-02-09T23:59:59Z", lone)
	s.want("one cross, opened before the groups", "K3 legacy", p)

	pass(convKDay5, convKTestIDs("1 2 cross"))
	s.mapOf("requirements-p1", convKTestSubject(2, 1))
	s.want("two parts", "", p)
	moved := convKTestSubject(3, 3)
	moved.Files[1].SHA256 = strings.Repeat("c", 64)
	s.mapOf("requirements-p1", moved)
	s.want("one file's bytes moved", "K3 bytes-moved", p)
	serial := convKTestSubject(0, 0)
	serial.Answer, serial.Reason = record.PartMapSerial, "one part"
	s.mapOf("requirements-p1", serial)
	s.want("one part, with ids", "k3!", p)
	pass(convKDay5)
	s.want("one part", "", p)
	s.mapOf("requirements-p1", record.PartMapRecord{Kind: record.PartMapSubject, Answer: record.PartMapUnmapped})
	s.want("unmapped", "K3 unreadable", p)
	s.put(convKTestSprint+"/shards/requirements-p1/"+record.PartMapName, "map\tv1\n")
	s.want("malformed", "k3!", p)
}

func TestConvKOffSubject(t *testing.T) {
	basetest.Beside(t)
	s := convKTestSubjectScene(t, "0.735.0", convKDay1, "0.738.0", convKDay3)
	sha := convSha([]byte("prd\n"))
	// The document's own arm has nothing to say beside this one: the document had one part.
	s.mapOf("prd-p1", convKTestDoc(record.PartMapSerial, sha))
	own := func(at, artifact, sha string) string {
		return s.pass("requirements-adversarial-p1.md", at, "artifact: "+artifact, "artifact_sha: "+sha)
	}
	p := own(convKDay2, "papers/prd.md", base.UpperASCII(sha))
	s.want("another file", "k3!", p)
	own("2026-01-09T00:00:00Z", "papers/prd.md", sha)
	s.want("another file, opened before", "K3 legacy", p)
	own(convKDay2, "papers/prd.md", sha+" "+sha)
	s.want("two shas", "K3 bytes-moved", p)
	own(convKDay2, "papers/gone.md", sha)
	s.want("no file", "K2 unreadable; K3 unreadable", p)
	own(convKDay2, "papers/prd.md", sha)
	s.put("papers/prd.md", "changed\n")
	s.want("bytes moved", "K3 bytes-moved", p)
	s.put("papers/prd.md", "prd\n")

	wide := func(name, at, artifact string) string {
		return s.pass(name, at, "artifact: "+artifact, "artifact_sha: "+sha)
	}
	q := wide("prd-adversarial-p1.md", convKDay4, "papers/prd.md")
	s.want("a series of another name over a subject file", "k3!", q)
	if os.Getuid() != 0 {
		s.closed(convKTestSprint+"/"+convKManifestName, "a manifest", "stop", "k3!", q)
		s.closed("papers/prd.md", "a reviewed file", "stop", "k3!", q)
	}
	wide("prd-adversarial-p1.md", convKDay2, "papers/prd.md")
	s.want("the same, opened before the wider release", "K3 legacy", q)
	s.want("a file that is no part of the subject", "K2 no-record", wide("other-adversarial-p1.md", convKDay4, "papers/other.md"))
	s.want("a name of another form", "K2 no-record", wide("x-pass1.md", convKDay4, "papers/other.md"))
	if err := os.Remove(filepath.Join(s.w.Root, convKTestSprint, convKManifestName)); err != nil {
		t.Fatal(err)
	}
	wide("prd-adversarial-p1.md", convKDay4, "papers/prd.md")
	s.want("no manifest", "", q)
	own(convKDay4, "papers/prd.md", sha)
	s.want("the requirements series owes one", "k3!", p)
	out := s.put("papers/requirements-adversarial-p1.md", convTestPass("artifact: papers/prd.md", "artifact_sha: "+sha, "invoked_at: "+convKDay4))
	s.want("outside a sprint", "K2 no-record", out)
}

// A series of another name that names the manifest is judged by the subject's record.
func TestConvKWideManifest(t *testing.T) {
	basetest.Beside(t)
	s := convKTestSubjectScene(t, "0.952.0", convKDay1, "9999.0.0", convKDay2)
	s.mapOf("requirements-p1", convKTestSubject(2, 1))
	lines := []string{"artifact: " + convKTestSprint + "/" + convKManifestName, "artifact_sha: SPEC=" + strings.Repeat("a", 64) + " prd=" + strings.Repeat("b", 64)}
	p := s.pass("prd-adversarial-p1.md", convKDay4, append(lines, convKTestIDs("1 2 cross"))...)
	s.want("the map's set", "", p)
	s.pass("prd-adversarial-p1.md", convKDay4, append(lines, convKTestIDs("1 cross"))...)
	s.want("a part less", "k3!", p)
}

// The record is found where the pass-directory call writes it, for a document and for the subject.
func TestConvKReadsWhatThePassDirectoryWrites(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.665.0", convKDay1, "9999.0.0", convKDay2)
	for name, series := range map[string]string{"prd.md": "prd", "carry-over-evaluation.md": "coe"} {
		text := "## a\nx\n## b\ny\n"
		doc := s.put(convKTestSprint+"/"+name, text)
		if _, err := shard.PartDir(s.w, doc, "1", "", false); err != nil {
			t.Fatal(err)
		}
		p := s.pass(series+"-adversarial-p1.md", convKDay4, "artifact: "+doc, "artifact_sha: "+convSha([]byte(text)))
		if r := s.want(name, "k2!", p); !strings.Contains(r.failText, "had 2 parts") {
			t.Errorf("%s: %s", name, r.failText)
		}
	}
	manifest := s.w.Root + "/" + convKTestSprint + "/" + convKManifestName
	if _, err := shard.PartDir(s.w, manifest, "1", "", false); err != nil {
		t.Fatal(err)
	}
	s.put(convKTestSprint+"/"+convKManifestName, "x\n")
	s.want("a subject not mapped yet", "K3 unreadable", s.pass("requirements-adversarial-p1.md", convKDay4, "artifact: "+manifest))
}

// A pass that names no artifact is refused for that, and not as a review of a directory: neither its own nor the one the
// caller stands in.
func TestConvKNoArtifact(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.700.0", convKDay1)
	s.put("a.md", "a\n")
	s.put("b.md", "b\n")
	s.put(convKTestSprint+"/a.md", "a\n")
	for line, want := range map[string]string{"artifact:": "k!; K2 unreadable", "artifact: \t": "k!; K2 unreadable", "artifact: gone": "K2 unreadable"} {
		r := s.want(line, want, s.pass("x-adversarial-p1.md", convKDay4, line))
		if strings.Contains(r.failText, "a directory of 2") || (want[0] == 'k') != strings.Contains(r.failText, "does not say in `artifact`") {
			t.Errorf("%s: %s", line, r.failText)
		}
	}
}

func TestConvKNamedFile(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	s := &convKScene{t, w}
	s.put("papers/a.md", "a\n")
	s.put("papers/c.md", "c\n")
	s.put("st/s1/x", "x\n")
	dir := w.Root + "/st/s1"
	for list, want := range map[string]bool{
		"file: A papers/a.md": true, "file: A papers/./a.md": true, "file: C papers/c.md\nfile: A papers/a.md\n": true,
		"file: C papers/c.md": false, "file: G papers/gone.md\nfile: A papers/a.md": true, "": false,
	} {
		if got, err := convKNamedFile(w, dir, []byte(list), w.Root+"/papers/a.md"); got != want || err != nil {
			t.Errorf("%q: %v", list, got)
		}
	}
}

func TestConvKStampAnswers(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.700.0", convKDay1)
	r := convTestOpen(t, s.w, convModeFull, s.pass("x-adversarial-p1.md", convKDay4))
	if stamp, state := r.convKStamp("0.700.1"); stamp != "" || state != convWhyNoStamp {
		t.Errorf("a release not installed: %q %q", stamp, state)
	}
	// A git that says less than it was asked was not read.
	r.k = convK{}
	r.w.Run = func(base.Cmd) base.Out { return base.Out{Stdout: []byte("true\n")} }
	if _, state := r.convKStamp("0.700.0"); state != convKStampUnread {
		t.Errorf("half an answer: %q", state)
	}
}

// What stands where the record belongs and is no file of bytes stops the arm: it is never a missing record.
func TestConvKRecordInTheWay(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.700.0", convKDay1, "9999.0.0", convKDay2)
	s.put("papers/prd.md", "x\n")
	p := s.pass("prd-adversarial-p1.md", convKDay4, "artifact: papers/prd.md")
	s.put(convKTestSprint+"/shards/prd-p1", "a file\n")
	s.want("a file for the directory", "stop", p)
	dir := filepath.Join(s.w.Root, convKTestSprint, "shards", "prd-p1")
	if err := errors.Join(os.Remove(dir), os.Mkdir(dir, 0o755), syscall.Mkfifo(filepath.Join(dir, record.PartMapName), 0o644)); err != nil {
		t.Fatal(err)
	}
	s.want("a fifo", "stop", p)
}

// The directory is the one the artifact names. Another artifact's record, under the pass file's own name, stands
// for nothing.
func TestConvKOtherRecord(t *testing.T) {
	basetest.Beside(t)
	s := convKTestSubjectScene(t, "0.952.0", convKDay1, "9999.0.0", convKDay3)
	s.mapOf("prd-p1", convKTestDoc(record.PartMapSerial, strings.Repeat("a", 64)))
	manifest := "artifact: " + convKTestSprint + "/" + convKManifestName
	p := s.pass("prd-adversarial-p1.md", convKDay4, manifest)
	s.want("the subject under a document's name", "k3!", p)
	s.pass("prd-adversarial-p1.md", convKDay2, manifest)
	s.want("the same before the cutover", "K3 no-record", p)
	s.want("a document under another's name", "k2!", s.pass("prd-adversarial-p1.md", convKDay4, "artifact: papers/other.md"))
}

// What a finding on a carry-over pass asks for clears it, and another single review does not.
func TestConvKCarryOverCleared(t *testing.T) {
	basetest.Beside(t)
	s := convKTestScene(t, "0.700.0", convKDay1, "9999.0.0", convKDay2)
	doc := "artifact: " + s.put(convKTestSprint+"/carry-over-evaluation.md", "x\n")
	p1, p2 := s.pass("coe-adversarial-p1.md", convKDay3, doc), s.pass("coe-adversarial-p2.md", convKDay4, doc)
	r := s.want("no record", "k2!", p1, p2)
	if !strings.Contains(r.failText, "Fix: review the document sectioned") {
		t.Errorf("text %q", r.failText)
	}
	p3 := s.pass("coe-adversarial-p3.md", convKDay5, doc)
	s.want("one adversary again", "k2!", p1, p2, p3)
	s.pass("coe-adversarial-p3.md", convKDay5, doc, convKTestIDs("1 2 cross"))
	s.want("sectioned", "", p1, p2, p3)
}

// The three arms date by the first install a shallow clone shows.
func TestConvKShallow(t *testing.T) {
	basetest.Beside(t)
	_, c, _ := convKTestShallow(t, convShallowNewer)
	a := strings.Repeat("a", 64)
	c.put(convKTestSprint+"/stories/a.md", "a\n")
	c.put(convKTestSprint+"/stories/b.md", "b\n")
	c.put("papers/prd.md", "x\n")
	c.put(convKTestSprint+"/"+convKManifestName, "x\n")
	c.mapOf("prd-p1", convKTestDoc(record.PartMapMapped, a))
	c.mapOf("requirements-p1", convKTestSubject(3, 3))
	shas := "artifact_sha: SPEC=" + a + " prd=" + strings.Repeat("b", 64)
	for _, x := range []struct{ arm, name, artifact, more, after string }{
		{"K", "stories-adversarial-p1.md", convKTestSprint + "/stories", "x: y", "k!"},
		{"K2", "prd-adversarial-p1.md", "papers/prd.md", "artifact_sha: " + a, "k2!"},
		{"K3", "requirements-adversarial-p1.md", convKTestSprint + "/" + convKManifestName, shas + "\n" + convKTestIDs("1 2 cross"), "k3!"},
		{"K3", "requirements-adversarial-p1.md", convKTestSprint + "/" + convKManifestName, shas + "\n" + convKTestIDs("1 2 3 cross"), ""},
	} {
		c.want(x.arm+" after", x.after, c.pass(x.name, convKDay4, "artifact: "+x.artifact, x.more))
		c.want(x.arm+" at", x.after, c.pass(x.name, convKDay3, "artifact: "+x.artifact, x.more))
		c.want(x.arm+" before", x.arm+" legacy", c.pass(x.name, convKDay2, "artifact: "+x.artifact, x.more))
		c.want(x.arm+" undated", x.arm+" undated", c.pass(x.name, "é", "artifact: "+x.artifact, x.more))
	}

	_, old, _ := convKTestShallow(t, convShallowOlder)
	old.put(convKTestSprint+"/stories/a.md", "a\n")
	old.put(convKTestSprint+"/stories/b.md", "b\n")
	old.want("no such install in sight", "K no-stamp", old.pass("stories-adversarial-p1.md", convKDay4, "artifact: "+convKTestSprint+"/stories"))
}

func TestConvKStampAt(t *testing.T) {
	basetest.Beside(t)
	s, c, places := convKTestShallow(t, convShallowNewer)
	r := convTestOpen(t, s.w, convModeFull, s.pass("x-adversarial-p1.md", convKDay4))
	none, bare := t.TempDir(), places["bare"]
	logs := 0
	run := r.w.Run
	r.w.Run = func(cmd base.Cmd) base.Out {
		for _, a := range cmd.Argv {
			if a == "log" {
				logs++
			}
		}
		return run(cmd)
	}
	for _, x := range []struct{ name, root, release, stamp, state string }{
		{"whole", s.w.Root, "0.960.0", convKDay1, "ok"},
		{"whole, later", s.w.Root, "0.960.1", convKDay3, "ok"},
		{"whole, none", s.w.Root, "0.970.1", "", "no-stamp"},
		{"shallow", c.w.Root, "0.960.0", convKDay3, "shallow"},
		{"shallow, none", c.w.Root, "0.970.1", "", "shallow"},
		{"no root", "", "0.960.0", "", "no-history"},
		{"no repository", none, "0.960.0", "", "no-history"},
		{"no work tree", bare, "0.960.0", "", "no-history"},
	} {
		if stamp, state := r.convKStampAt(x.root, x.release); stamp != x.stamp || state != x.state {
			t.Errorf("%s: %q %q", x.name, stamp, state)
		}
	}
	if logs != 2 {
		t.Errorf("the two histories were read %d times", logs)
	}

	// A log that breaks off was not read, whatever it printed first.
	r.k = convK{}
	r.w.Run = func(cmd base.Cmd) base.Out {
		out := run(cmd)
		for _, a := range cmd.Argv {
			if a == "log" {
				out.Exit = 128
			}
		}
		return out
	}
	for release, want := range map[string]string{"0.960.0": " unread", "0.980.0": " unread"} {
		if stamp, state := r.convKStampAt(s.w.Root, release); stamp+" "+state != want {
			t.Errorf("a broken log, %s: %q %q", release, stamp, state)
		}
	}
	// A git that does not know the question about shallow clones repeats it: the history is taken as whole.
	r.k = convK{}
	r.w.Run = func(cmd base.Cmd) base.Out {
		if cmd.Argv[2] == "rev-parse" {
			return base.Out{Stdout: []byte("true\n--is-shallow-repository\n")}
		}
		return run(cmd)
	}
	if stamp, state := r.convKStampAt(s.w.Root, "0.960.0"); stamp != convKDay1 || state != "ok" {
		t.Errorf("an older git: %q %q", stamp, state)
	}
}

// A link out of the project, spelled through a "..", still stands below the project.
func TestConvKRootThroughALink(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed(), basetest.In("sub"))
	s := &convKScene{t, w}
	s.put(convKVersionFile, "version: 0.700.0\n")
	if err := os.Symlink(t.TempDir(), w.Root+"/link"); err != nil {
		t.Fatal(err)
	}
	for _, pass := range []string{"../link/p1.md", "./../link/p1.md", w.Root + "/sub/../link/p1.md"} {
		if got := convTestTold(convKRoot(w, pass)); got != w.Root {
			t.Errorf("%s: %q", pass, got)
		}
	}
	in := t.TempDir() + "/in"
	if err := os.Symlink(w.Root+"/sub", in); err != nil {
		t.Fatal(err)
	}
	if got := convTestTold(convKRoot(w, in+"/p1.md")); got != "" {
		t.Errorf("a link into the project, spelled from outside it: %q", got)
	}
	if got := convTestTold(convKRoot(w, "../../p1.md")); got != "" {
		t.Errorf("above the project: %q", got)
	}
}

// The merge commands of arms K, K2 and K3, typed with a value for each word in angle brackets, are taken by the merge's own
// argument parser in the mode that the pass calls for.
func TestConvKMergeCommandsAreTaken(t *testing.T) {
	basetest.Beside(t)
	const merge = "scripts/ai-dlc/go/ai-dlc round merge adversarial "
	taken := func(r *convRun, words string, mode string) mergeAdvMainArgs {
		t.Helper()
		if !strings.Contains(r.failText, "`"+merge+words+"`") {
			t.Fatalf("`%s%s` is not printed: %s", merge, words, r.failText)
		}
		args, usage, refusal := mergeAdvMainParse(strings.Fields(strings.ReplaceAll(words, "<shard-dir>", "shards")), false)
		if usage || refusal != "" || args.Mode != mode || args.Dir != "shards" {
			t.Errorf("%s: mode %q dir %q, usage %v, %q; want mode %q", words, args.Mode, args.Dir, usage, refusal, mode)
		}
		return args
	}

	s := convKTestScene(t, "0.600.0", convKDay1, "0.663.0", convKDay3)
	stories := convKTestSprint + "/stories"
	s.put(stories+"/a.md", "a\n")
	s.put(stories+"/b.md", "b\n")
	p := s.pass("stories-adversarial-p1.md", convKDay4, "artifact: "+stories)
	taken(s.want("stories", "k!", p), "<shard-dir>", mergeAdvDeriveFiles)

	s = convKTestScene(t, "0.665.0", convKDay1, "9999.0.0", convKDay2)
	text := "## a\nx\n## b\ny\n"
	doc := s.put(convKTestSprint+"/prd.md", text)
	if _, err := shard.PartDir(s.w, doc, "1", "", false); err != nil {
		t.Fatal(err)
	}
	p = s.pass("prd-adversarial-p1.md", convKDay4, "artifact: "+doc, "artifact_sha: "+convSha([]byte(text)))
	if args := taken(s.want("a document", "k2!", p), "--document "+doc+" <shard-dir>", mergeAdvDeriveDocument); args.Document != doc {
		t.Errorf("the document is %q", args.Document)
	}

	s = convKTestScene(t, "0.700.0", convKDay1, "9999.0.0", convKDay2)
	doc = s.put(convKTestSprint+"/carry-over-evaluation.md", "x\n")
	p1, p2 := s.pass("coe-adversarial-p1.md", convKDay3, "artifact: "+doc), s.pass("coe-adversarial-p2.md", convKDay4, "artifact: "+doc)
	taken(s.want("a later pass of a carry-over", "k2!", p1, p2), "--document "+doc+" <shard-dir>", mergeAdvDeriveDocument)

	s = convKTestSubjectScene(t, "0.735.0", convKDay1, "0.744.0", convKDay2, "0.952.0", convKDay3, "9999.0.0", convKDay4)
	s.mapOf("requirements-p1", convKTestSubject(3, 3))
	shas := "artifact_sha: SPEC=" + strings.Repeat("a", 64) + " prd@" + strings.Repeat("b", 64)
	r := s.want("the subject", "k3!", s.pass("requirements-adversarial-p1.md", convKDay5, "artifact: "+convKTestSprint+"/"+convKManifestName, shas, convKTestIDs("1 2 cross-1 cross-2 cross-3")))
	if args := taken(r, "--subject 7 <shard-dir>", mergeAdvDeriveSubject); args.Subject != "7" {
		t.Errorf("the sprint is %q", args.Subject)
	}
	if !strings.Contains(r.failText, "`scripts/ai-dlc/go/ai-dlc part subject map 7`") {
		t.Errorf("the map of the subject: %s", r.failText)
	}
}
