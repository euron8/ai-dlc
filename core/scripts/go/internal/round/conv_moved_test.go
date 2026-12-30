package round

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// convOtherCase skips the test on a disk where a name opens by its stored name alone.
func convOtherCase(t *testing.T, stored, asked string) {
	t.Helper()
	a, err := os.Stat(stored)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.Stat(asked); err != nil || !os.SameFile(a, b) {
		t.Skip("on this disk a name opens by its stored name alone, so no other name can be asked for")
	}
}

// A file asked for in another letter case is the one its directory holds.
func TestConvOtherCase(t *testing.T) {
	basetest.Beside(t)
	up := func(p string) string { return strings.Replace(p, "/s7/", "/S7/", 1) }
	s := convKTestSubjectScene(t, "0.952.0", convKDay1, "9999.0.0", convKDay3)
	manifest, old := convKTestSprint+"/"+convKManifestName, convSceneSha("a")
	loud := convKTestSprint + "/" + base.UpperASCII(convKManifestName[:1]) + convKManifestName[1:]
	convOtherCase(t, s.w.Root+"/"+manifest, s.w.Root+"/"+up(loud))
	for name, artifact := range map[string]string{"stored": manifest, "the directory": up(manifest), "the file": loud} {
		p := s.pass("prd-adversarial-p1.md", convKDay4, "artifact: "+artifact, "artifact_sha: SPEC="+old+" prd="+old)
		for _, pass := range []string{p, up(p)} {
			r := convTestOpen(t, s.w, convModeFull, pass)
			if res := r.convArmK3(); res != nil || convSceneArms(r.findings) != "k3" || !strings.Contains(r.failText, "pass-directory call") {
				t.Errorf("K3, %s, %s: %+v %+v", name, pass, res, r.findings)
			}
			r = convTestOpen(t, s.w, convModeFull, pass)
			r.j2.stamp = convHTestReader(convKDay1, "ok", new([]string))
			if res := r.convArmJ2(); res != nil || strings.Contains(strings.Join(r.unjudged, " "), "J2\t") {
				t.Errorf("J2, the subject, %s, %s: %+v %q", name, pass, res, r.unjudged)
			}
		}
	}
	// A file the subject lists, and one in a sprint's directory.
	one := s.pass("spec-adversarial-p1.md", convKDay4, "artifact: Papers/Spec.md", "artifact_sha: "+old)
	r := convTestOpen(t, s.w, convModeFull, one)
	if res := r.convArmK3(); res != nil || convSceneArms(r.findings)+strings.Join(r.unjudged, "") == "" {
		t.Errorf("K3, a listed file: %+v %+v %q", res, r.findings, r.unjudged)
	}
	loose := s.put("x/planning-artifacts/s7/other.md", "two\n")
	s.put("y/Planning-Artifacts/S7/other.md", "two\n")
	if err := os.Symlink("y/planning-artifacts/s7", s.w.Root+"/lk"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{loose, strings.Replace(loose, "/planning-artifacts/s7/", "/Planning-Artifacts/S7/", 1), s.w.Root + "/lk/other.md"} {
		if is, err := convJ2Judged(s.w, p); !is || err != nil {
			t.Errorf("J2, %s: %v %v", p, is, err)
		}
	}
	for dirs, want := range map[[2]string]string{{"/a/S7", "/a/s7"}: "/a/s7", {"/a/s7", "/a/S7"}: "/a/s7", {"/A/s7", "/a/s7"}: "/a/s7", {"/a/S7", "/a/S7"}: ""} {
		if got := convEither(dirs, convKSprint.MatchString); got != want {
			t.Errorf("%q: %q, want %q", dirs, got, want)
		}
	}
	// The subject's own file stored in the other case.
	if err := os.Rename(s.w.Root+"/"+manifest, s.w.Root+"/"+loud); err != nil {
		t.Fatal(err)
	}
	p := s.pass("prd-adversarial-p1.md", convKDay4, "artifact: "+manifest, "artifact_sha: SPEC="+old+" prd="+old)
	r = convTestOpen(t, s.w, convModeFull, p)
	if res := r.convArmK3(); res != nil || convSceneArms(r.findings) != "k3" || !strings.Contains(r.failText, "pass-directory call") {
		t.Errorf("K3, the subject stored in the other case: %+v %+v", res, r.findings)
	}

	l := convElicTestNew(t, 3)
	l.status("full")
	want, _ := l.run(nil)
	open := convTestOpen(t, l.w, convModeFull, l.w.Root+"/"+strings.Replace(l.base, "/s9/", "/S9/", 1)+"stories-adversarial-p1.md")
	open.unjudged, open.elic.stamp = nil, func(string) (string, string) { return convElicTestAfter, "ok" }
	if res := open.convArmL(); res != nil || len(want.findings) == 0 || convSceneArms(open.findings) != convSceneArms(want.findings) {
		t.Errorf("L: %+v %+v, want %+v", res, open.findings, want.findings)
	}
}

// A rulebook below a directory that may be entered and not listed is read all the same: every answer stands.
func TestConvClosedDirectory(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("root lists every directory")
	}
	s := convSceneNew(t)
	for n := 1; n <= 3; n++ {
		s.pass(n, convVerdictNotMet, 1, 0, "a")
	}
	s.rulebook("2026-05-01T00:30:00Z")
	asks := map[string]func(base.World, []string) base.Result{"state": ConvergeState, "hooks": ConvHookState, "gate": Converge}
	open := map[string]string{}
	for name, ask := range asks {
		open[name] = convJoinedAnswer(ask(s.w, s.args()), "")
	}
	s.want("open", "CAPPED")
	at := s.w.Root + "/" + strings.SplitN(convEraRulebook, "/", 2)[0]
	if err := os.Chmod(at, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(at, 0o755) })
	if _, err := os.ReadFile(s.w.Root + "/" + convEraRulebook); err != nil {
		t.Fatal(err)
	}
	for name, ask := range asks {
		r := ask(s.w, s.args())
		if got := convJoinedAnswer(r, ""); got != open[name] {
			t.Errorf("%s: %s, want %s", name, got, open[name])
		}
	}
}

// A pass number no 64 bits hold is a fault of its file; the state is still the one of the passes in their order.
func TestConvPassNumberHuge(t *testing.T) {
	basetest.Beside(t)
	for _, n := range []string{"999999999999999999", "1000000000000000000", "9223372036854775807", "9223372036854775808", "99999999999999999999999"} {
		s := convSceneNew(t)
		s.pass(1, convVerdictNotMet, 1, 0, "a")
		file := strings.Replace(s.passAt(1), "p1.md", "p"+n+".md", 1)
		s.put(file, string(convCoreBlock("verdict: "+convVerdictDivergent, "findings_critical: 2", "findings_major: 9", "invoked_at: 2026-05-01T02:00:00Z",
			"shard_tool_use_ids: 01=toolu_x", "findings_major_underived: 9")))
		huge := len(n) > 18
		said := len(s.c.Stderr())
		r := s.state()
		if told := s.c.Stderr()[said:]; huge != strings.Contains(told, "are not believed") || huge != strings.Contains(told, "merge the pass again from its shards with `scripts/ai-dlc/go/ai-dlc round merge adversarial <the arguments of this round's merge>`") || huge == strings.Contains(r.Values[ConvValueUnjudged], "ATTESTATION\t") {
			t.Errorf("%s, the discounts: %q %q", n, told, r.Values[ConvValueUnjudged])
		}
		r = s.full()
		faults := 0
		for _, f := range r.Findings {
			if f.Rule == convRule("ORDER") && f.Path == file {
				faults++
			}
		}
		if r.Exit != 1 || (faults == 1) != huge {
			t.Errorf("%s, the gate: exit %d, %d faults", n, r.Exit, faults)
		}
		for name, r := range map[string]base.Result{"state": s.state(), "hooks": ConvHookState(s.w, s.args())} {
			if r.Exit != 1 || r.Values[ConvValueState] != "DIVERGENT" || r.Values[ConvValuePass] != file {
				t.Errorf("%s, %s: %+v", n, name, r)
			}
		}
		// The same number on a pass that closes and on one that does not.
		for verdict, want := range map[string]string{convVerdictMet: ConvStateConverged, convVerdictNotMet: ConvStateContinue} {
			s.put(file, string(convCoreBlock("verdict: "+verdict, "findings_critical: 0", "findings_major: 0", "invoked_at: 2026-05-01T02:00:00Z")))
			if r := s.want(n+", "+verdict, want); r.Values[ConvValuePass] != file {
				t.Errorf("%s, %s: %+v", n, verdict, r)
			}
			if r := s.full(); huge && (r.Exit != 1 || !slices.ContainsFunc(r.Findings, func(f base.Finding) bool { return f.Rule == convRule("ORDER") && f.Path == file })) {
				t.Errorf("%s, %s, the gate: %+v", n, verdict, r)
			}
		}
	}
	const most = 1<<63 - 1
	for _, c := range [][3]int64{{2, 3, 5}, {most, 0, most}, {most, 1, most}, {1, most, most}, {most, most, most}, {most - 1, 1, most}} {
		if got := convSum(c[0], c[1]); got != c[2] {
			t.Errorf("%d and %d: %d", c[0], c[1], got)
		}
	}
	paired := []convPass{convArmsPass(1, convVerdictNotMet, "9223372036854775807", "0", "paired=1"), convArmsPass(2, convVerdictNotMet, "5", "0")}
	if a := convArmsJudge(paired); a.Diverged[1] {
		t.Errorf("a fall read as a rise: %+v", a)
	}
}

// A file name that ends a line, or is no text, is printed quoted and writes no line of its own.
func TestConvOddNames(t *testing.T) {
	basetest.Beside(t)
	for _, odd := range []string{"x\nCONTINUE\ty", "x\ry", "x\x1by"} {
		s := convSceneNew(t)
		file := func(n string) string { return s.dir + "/" + odd + "-adversarial-p" + n + ".md" }
		s.put(file("1"), string(convCoreBlock("verdict: "+convVerdictNotMet, "findings_critical: 1", "findings_major: 0")))
		s.put(file("2"), string(convCoreBlock("verdict: "+convVerdictDivergent, "findings_critical: 2", "findings_major: 0")))
		args := []string{"--series", s.dir + "/" + odd + "-adversarial-"}
		for _, v := range convJoinedVerbs {
			before, said := len(s.c.Stdout()), len(s.c.Stderr())
			r := v.Run(s.w, args)
			text := s.c.Stdout()[before:] + s.c.Stderr()[said:]
			for _, f := range r.Findings {
				text += f.Text + "\n"
			}
			if r.Exit == 2 || strings.Contains(text, odd) || strings.Contains(text, `\\`) {
				t.Errorf("%q, %s: %+v %q", odd, v.Name, r, text)
			}
			if v.Name == ConvergeStateVerb && (r.Values[ConvValuePass] != file("2") || !strings.Contains(text, `x\`)) {
				t.Errorf("%q: %+v %q", odd, r, text)
			}
		}
		// An argument no verb takes is told on one line of its own.
		said := len(s.c.Stderr())
		if r := Converge(s.w, []string{"--" + odd}); r.Exit != 2 || s.c.Stderr()[said:] == "" || strings.Contains(s.c.Stderr()[said:], odd) {
			t.Errorf("%q as an argument: %+v %q", odd, r, s.c.Stderr()[said:])
		}
		// An error's text holds the name quoted, once.
		w := s.w
		w.FS = convUnreadFS{s.w.FS, "stat " + file("2"), map[string]bool{}}
		_, err := convSeriesFiles(w, args[1])
		if err == nil || strings.Contains(err.Error(), odd+"-adversarial-p2.md cannot") || !strings.HasPrefix(err.Error(), `"`) {
			t.Errorf("%q: %v", odd, err)
		}
	}
}

// A commit that took the file away holds no bytes of it; bytes git cannot give are an error.
func TestConvRecover(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.commits(convKDay1, "a b.md", "one\n")
	s.commits(convKDay2, "a b.md", "two\n")
	convTestGit(t, s.w, s.w.Root, convKDay3, "rm", "-q", "a b.md")
	convTestGit(t, s.w, s.w.Root, convKDay3, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "gone")
	s.commits(convKDay4, "a b.md", "three\n")
	file := s.w.Root + "/a b.md"
	for text, want := range map[string]bool{"one\n": true, "two\n": true, "three\n": true, "four\n": false} {
		if data, ok, err := convRecover(s.w, file, convSha([]byte(text))); ok != want || err != nil || ok && string(data) != text {
			t.Errorf("%q: %q %v %v", text, data, ok, err)
		}
	}
	if _, ok, err := convRecover(s.w, t.TempDir()+"/a b.md", convSceneSha("a")); ok || err != nil {
		t.Errorf("no repository: %v %v", ok, err)
	}
	for _, word := range []string{"log", "show", "ls-tree"} {
		for _, out := range []base.Out{{Exit: 128}, {Err: errors.New("no git")}} {
			w := s.w
			w.Run = func(c base.Cmd) base.Out {
				for _, a := range c.Argv {
					if a == word {
						return out
					}
				}
				return s.w.Run(c)
			}
			if _, ok, err := convRecover(w, file, convSceneSha("a")); ok || err == nil {
				t.Errorf("git %s refused with %+v: %v %v", word, out, ok, err)
			}
		}
	}
}

// A named file and a record's project that cannot be looked at are errors, never "not there"; a record whose archive
// cannot be looked at releases nothing.
func TestConvNamedUnread(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1)
	s.pass(1, convVerdictDivergent, 2, 0, "b")
	s.put(s.dir+"/old/x", "")
	s.rec("RESTART_CYCLE", 1, "b", "c", "archive: "+s.dir+"/old")
	s.want("open", "RESOLVED")
	shut := func(look string) base.World {
		w := s.w
		w.FS = convUnreadFS{s.w.FS, look, map[string]bool{}}
		return w
	}
	if r := ConvergeState(shut("stat "+s.dir+"/old"), s.args()); r.Values[ConvValueState] != ConvStateDivergent || !strings.Contains(r.Values[ConvValueUnjudged], "READ") {
		t.Errorf("the archive: %+v", r)
	}
	r := convTestOpen(t, s.w, convModeState, s.passAt(1))
	r.w = shut("stat " + s.w.Root + "/" + record.OutputName)
	if got, err := r.convRecordProject(s.recAt(1)); got != "" || err == nil {
		t.Errorf("the project: %q %v", got, err)
	}
	at := s.dir + "/old/x"
	for _, token := range []string{at, "old/x"} {
		if got, err := convKFind(s.w, s.passAt(1), token, false); got != at || err != nil {
			t.Errorf("%s: %q %v", token, got, err)
		}
		if _, err := convKFind(shut("stat "+at), s.passAt(1), token, false); err == nil {
			t.Errorf("%s, not to be looked at: no error", token)
		}
	}
	// The directory a file is named through, spelled plainly and through a step to its parent.
	step := s.dir + "/old/../x-adversarial-p1.md"
	if err := convParentStep(s.w, step); err != nil {
		t.Error(err)
	}
	if err := convParentStep(shut("stat "+s.dir), step); err == nil {
		t.Error("a directory with a step to a parent, not to be looked at: no error")
	}
	if got, err := convSpelledDir(s.w, s.passAt(1)); got != s.dir || err != nil {
		t.Errorf("the directory as spelled: %q %v", got, err)
	}
	if _, err := convSpelledDir(shut("stat "+s.dir), s.passAt(1)); err == nil {
		t.Error("the directory as spelled, not to be looked at: no error")
	}
	// The install history the elicitation arm asks for from the directory the system opens.
	r = convTestOpen(t, s.w, convModeFull, s.passAt(1))
	r.convWire()
	if _, word := r.elic.stamp("0.782.0"); word == convKStampUnread {
		t.Errorf("a history that can be asked for: %s", word)
	}
	r.w = shut("stat " + s.w.Root + "/" + convKVersionFile)
	if _, word := r.elic.stamp("0.782.0"); word != convKStampUnread {
		t.Errorf("a project that cannot be looked at: %s", word)
	}
}

// A file the gate's arms look at on their way and cannot read stops the arm.
func TestConvArmUnread(t *testing.T) {
	basetest.Beside(t)
	shut := func(w base.World, look string) base.World {
		w.FS = convUnreadFS{w.FS, look, map[string]bool{}}
		return w
	}
	k := convKTestScene(t, "0.735.0", convKDay1)
	k.put("papers/st/a.md", "a\n")
	b := k.put("papers/st/b.md", "b\n")
	p := k.pass("st-adversarial-p1.md", convKDay5, "artifact: papers/st")
	for look, stops := range map[string]bool{"": false, "stat " + b: true} {
		r := convTestOpen(t, k.w, convModeFull, p)
		r.w = shut(k.w, look)
		if res := r.convArmK(); (res != nil) != stops || !stops && convSceneArms(r.findings)+strings.Join(r.unjudged, "") == "" {
			t.Errorf("K, %q: %+v %+v %q", look, res, r.findings, r.unjudged)
		}
	}

	l := convElicTestNew(t, 3)
	l.status("full")
	l.shards("stories-elicitation", convElicTestAfter, convElicTestShards("3", "a", "b", "c")...)
	for look, stops := range map[string]bool{"": false, "read " + l.w.Root + "/" + l.base + "stories/b.md": true} {
		if _, res := l.run(func(r *convRun) { r.w = shut(l.w, look) }); (res != nil) != stops {
			t.Errorf("L, %q: %+v", look, res)
		}
	}

	s := convSceneNew(t)
	text := "one\n"
	sha := convSha([]byte(text))
	snap, _ := record.MergeSnapshotPath(s.dir, sha)
	s.put(snap, text)
	s.pass(1, convVerdictNotMet, 1, 0, "", "artifact: x.md", "artifact_sha: "+sha)
	s.pass(2, convVerdictNotMet, 1, 0, "", "artifact: x.md", "artifact_sha: "+sha)
	r := convTestOpen(t, s.w, convModeFull, s.args()...)
	at := mergeAdvDeriveOpenPass{Dir: s.dir, Artifact: "x", Pass: 2}
	for _, look := range []string{"", "read " + s.passAt(1), "read " + snap} {
		r.w = shut(s.w, look)
		if got, err := r.convRForged(at, sha); len(got) != 0 || (err != nil) != (look != "") {
			t.Errorf("R, %q: %q %v", look, got, err)
		}
	}
}

// What decides the live series and cannot be read is named, and no series is picked.
func TestConvLiveUnread(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	art := w.Root + "/" + record.OutputName + "/planning-artifacts"
	convLivePut(t, art, "s7/x-adversarial-p1.md", 1)
	convLivePut(t, art, "s8/x-adversarial-p1.md", 1)
	for sprint, looks := range map[string][]string{
		"7": {"stat " + art + "/s7", "readdir " + art + "/s7", "stat " + art + "/s7/x-adversarial-p1.md"},
		"9": {"stat " + art + "/s9", "readdir " + art, "stat " + art + "/s8"},
	} {
		if got := convLiveRead(w, art, sprint); got.Unread != "" || got.Scope == ConvLiveScopeUnresolved {
			t.Errorf("%s: %+v", sprint, got)
		}
		for _, look := range looks {
			shut := w
			shut.FS = convUnreadFS{w.FS, look, map[string]bool{}}
			if got := convLiveRead(shut, art, sprint); got.Unread == "" || got != (ConvLive{Scope: ConvLiveScopeUnresolved, Unread: got.Unread}) {
				t.Errorf("%s, %s: %+v", sprint, look, got)
			}
		}
	}
	if got := convLiveUnread(&fs.PathError{Op: "stat", Path: "a\nb", Err: fs.ErrPermission}); strings.Contains(got.Unread, "\n") {
		t.Errorf("an odd name: %q", got.Unread)
	}
}
