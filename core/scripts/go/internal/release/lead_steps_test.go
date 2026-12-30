package release

import (
	"crypto/md5"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLeadExit(t *testing.T) {
	for text, want := range map[string]string{"0\n": "0", "0": "0", "141\n": "141", "": "malformed", "\n": "malformed", " 0\n": "malformed", "0\n\n": "malformed", "0\n1\n": "malformed", "0\x00\n": "malformed", "-1\n": "malformed"} {
		if got := leadExit(leadFile{[]byte(text), true}); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	if got := leadExit(leadFile{}); got != "absent" {
		t.Errorf("no file: %q", got)
	}
}

func TestLeadRemoteRefs(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	main := a + "\trefs/heads/main\n"
	r, err := leadRemoteRefs([]byte(main+b+"\trefs/heads/x\n"+b+"\trefs/heads/y/x\n"), "x")
	if err != nil || r != (leadRemote{a, b}) {
		t.Errorf("%+v %v", r, err)
	}
	if r, err := leadRemoteRefs([]byte(main), "x"); err != nil || r.Branch != "" {
		t.Errorf("no branch: %+v %v", r, err)
	}
	for _, bad := range []string{"", b + "\trefs/heads/x\n", main + b + "\trefs/heads/" + leadAbsentBranch + "\n", main + "warning\n", main + "abc\trefs/heads/x\n"} {
		if _, err := leadRemoteRefs([]byte(bad), "x"); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestLeadPulls(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for _, c := range []struct {
		out, number string
		merged      bool
		others      int
	}{
		{"", "", false, 0},
		{"7 OPEN " + a + "\n", "7", false, 0},
		{"7 CLOSED " + a + "\n", "", false, 0},
		{"7 MERGED " + b + "\n8 OPEN " + a + "\n", "8", false, 1},
		{"7 MERGED " + a + "\n8 OPEN " + a + "\n", "7", true, 0},
		{"8 OPEN " + a + "\n7 MERGED " + a + "\n", "7", true, 0},
	} {
		p, others, err := leadPulls([]byte(c.out), a)
		if err != nil || p != (leadPull{c.number, c.merged}) || len(others) != c.others {
			t.Errorf("%q: %+v %v %v", c.out, p, others, err)
		}
	}
	for _, bad := range []string{"no pull requests\n", "7 OPEN\n", "x OPEN " + a + "\n"} {
		if _, _, err := leadPulls([]byte(bad), a); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestLeadPushLine(t *testing.T) {
	got := leadPushLine("/a b/it's", "s", "i", "r", "/l $x", "/r")
	want := `rm -f '/r' '/l $x'; : > '/l $x'; ln '/l $x' '/l $x'."$(date -u +%Y%m%dT%H%M%SZ).$$"; ` +
		`[ "$(h=$(git -C '/a b/it'\''s' rev-parse --path-format=absolute --git-path hooks/pre-push 2>> '/l $x') && [ -x "$h" ] && git -C '/a b/it'\''s' hash-object --no-filters -- "$h" 2>> '/l $x')" = 'i' ] ` +
		`|| { printf '%s\n' 'The push did not start: the hook it would have run is not the hook of the stamp, as an executable file.' >> '/l $x'; printf '%s\n' 3 > '/r'; exit 3; }; ` +
		`git -C '/a b/it'\''s' push origin 's:refs/heads/r' >> '/l $x' 2>&1; printf '%s\n' "$?" > '/r'`
	if got != want {
		t.Errorf("%s", got)
	}
}

func TestLeadBranchWrong(t *testing.T) {
	for b, ok := range map[string]bool{"rel-1": true, "main2": true, "": false, "main": false, "a/b": false, ".a": false, "-a": false, "a.void-b": false} {
		if (leadBranchWrong(b) == "") != ok {
			t.Errorf("%q can name a release: %v", b, !ok)
		}
	}
}

func TestLeadWindowOf(t *testing.T) {
	a := strings.Repeat("a", 40)
	w := leadWindow{"r", a, a, "2030-01-02 03:04:05 UTC", "one two"}
	if got, err := leadWindowOf([]byte(w.text())); err != nil || got != w {
		t.Errorf("%+v %v", got, err)
	}
	for _, bad := range []string{"", "branch r\nstamp " + a + "\n", "stamp " + a + "\nrestore " + a + "\n", "branch r\nstamp x\nrestore " + a + "\n"} {
		if _, err := leadWindowOf([]byte(bad)); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestLeadGateLive(t *testing.T) {
	utc := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	zone := time.FixedZone("east", -5*3600)
	alive := map[int]time.Time{10: utc, 11: {}}
	for _, c := range []struct {
		text string
		want bool
	}{
		{"10 Wed Jan  2 03:04:05 2030\n", true},   // written in UTC
		{"10 Tue Jan  1 22:04:05 2030\n", true},   // written in the writer's own zone
		{"10 Wed Jan  2 03:04:06 2030\n", false},  // the pid was given to another process
		{"10 Wed Jan  2 03:04:05 2030  \n", true}, // ps pads its column
		{"10\n", true},
		{"10 \n", true},
		{"10 some day\n", true}, // a start nobody can read frees nothing
		{"11 Wed Jan  2 03:04:06 2030\n", true},
		{"12 Wed Jan  2 03:04:05 2030\n", false},
		{"", false},
		{"x 1\n", false},
		{"0\n", false},
		{"99999999999999999999\n", false},
	} {
		if got := leadGateLive([]byte(c.text), zone, func(p int) (time.Time, bool) { s, ok := alive[p]; return s, ok }); got != c.want {
			t.Errorf("%q live: %v", c.text, got)
		}
	}
}

func TestLeadPick(t *testing.T) {
	h := func(name, branch string, void, object, tree bool) leadHeld {
		return leadHeld{Name: name, Branch: branch, Void: void, Object: object, Tree: tree}
	}
	all := []leadHeld{h("a", "a", false, true, true), h("b", "moved", false, true, false), h("c.void-1", "c", true, true, true), h("d", "d", false, false, true)}
	for want, name := range map[string]string{"": "a", "a": "a", "b": "b", "moved": "b", "c": "", "c.void-1": "", "d": "d", "e": ""} {
		got, err := leadPick(all, want)
		if got.Name != name || (err == nil) != (name != "") {
			t.Errorf("%q: %+v, %v", want, got, err)
		}
	}
	if _, err := leadPick(append(all, h("e", "e", false, true, true)), ""); err == nil || !strings.Contains(err.Error(), "2 releases") {
		t.Errorf("two with a worktree: %v", err)
	}
}

func TestLeadWords(t *testing.T) {
	want, rest, err := leadWords([]string{"--abandon", "--release", "r", "x"})
	if err != nil || want != "r" || strings.Join(rest, " ") != "--abandon x" {
		t.Errorf("%q %v %v", want, rest, err)
	}
	for _, bad := range []string{"--release", "--release --x", "--release a --release b"} {
		if _, _, err := leadWords(strings.Split(bad, " ")); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
	for _, bad := range []string{"", "--handoff-dir", "--handoff-dir d --next-id BL-", "--handoff-dir d --next-id BL-1x", "--handoff-dir d --next-id +4", "--handoff-dir d e", "--handoff-dir d --handoff-dir e"} {
		if _, err := leadLandedWords(strings.Fields(bad)); err == nil {
			t.Errorf("landed %q was read", bad)
		}
	}
	if a, err := leadLandedWords([]string{"--next-id", "12", "--no-detach", "--handoff-dir", "d"}); err != nil || a != (leadLandedAsk{false, 12, "", "d"}) {
		t.Errorf("%+v %v", a, err)
	}
}

func TestLeadRecordOf(t *testing.T) {
	c := strings.Repeat("c", 40)
	section := "## [1.6.0] - d\n\n- x\n\n"
	land := leadLanding{Commit: c, Parent: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40), Stamp: strings.Repeat("d", 40), Pull: "7", File: "1.6.0", Subject: "s",
		Moved: []string{"core/git-hooks/pre-push", "x.githooks/pre-push", "a/pre-push"},
		Ledgers: leadLedgers{Changelog: leadFile{[]byte("# C\n\n" + section + "## [1.5.0]\n## Notes\n## [1.4.0]\n\n## [1.3.0]\n"), true},
			Backlog: leadFile{[]byte("## BL-7 a\nverify: x\n verify: y\n## BL-9\n"), true}, Archive: leadFile{[]byte("## BL-10 a\n"), true}}}
	r, err := leadRecordOf(land)
	if err != nil {
		t.Fatal(err)
	}
	want := "origin/main: " + c + " (PR #7, tree " + land.Tree + ", pushed commit " + land.Stamp + ", version none, VERSION reads 1.6.0)\nsubject: s\npush hooks changed: core/git-hooks/pre-push\n" +
		fmt.Sprintf("section [1.6.0]: 4 lines md5 %x\n", md5.Sum([]byte(section))) + fmt.Sprintf("section [1.5.0]: 2 lines md5 %x\n", md5.Sum([]byte("## [1.5.0]\n## Notes\n"))) +
		fmt.Sprintf("section [1.4.0]: 2 lines md5 %x\n", md5.Sum([]byte("## [1.4.0]\n\n"))) +
		leadBacklogPath + ": 2 entries, 1 verify lines\n" + leadArchivePath + ": 1 entries, 0 verify lines\nmoved files: 3\nnext version: 1.7.0\nnext free id: BL-11\n"
	if r.Values != want || r.Name != "ccccccccc" {
		t.Errorf("%s: %s\nwant %s", r.Name, r.Values, want)
	}
	line := leadLandedLine(r, land, "now", land.Commit, "")
	if lacks := leadLineLacks(leadLandedLineIn([]byte("- "+line+"\n"+line+"\n"), c), r); len(lacks) != 0 {
		t.Errorf("the line lacks %q: %s", lacks, line)
	}
	if leadLandedLineIn([]byte(line+"\n"), land.Parent) != "" {
		t.Error("a line of another landing was taken")
	}
	land.NextID = 40
	if r, err = leadRecordOf(land); err != nil || r.Next != "Next free id BL-40" {
		t.Errorf("%q %v", r.Next, err)
	}
	for name, spoil := range map[string]func(l *leadLanding){
		"no subject": func(l *leadLanding) { l.Subject = "" }, "no moved file": func(l *leadLanding) { l.Moved = nil }, "two lines": func(l *leadLanding) { l.Subject = "a\nb" },
		"no version": func(l *leadLanding) { l.File = "x" }, "no section": func(l *leadLanding) { l.Ledgers.Changelog.Data = nil }, "an id past counting": func(l *leadLanding) { l.Ledgers.Backlog.Data = []byte("## BL-99999999999999999999\n") },
	} {
		bad := land
		spoil(&bad)
		if _, err := leadRecordOf(bad); err == nil {
			t.Errorf("%s: a record was made", name)
		}
	}
}
