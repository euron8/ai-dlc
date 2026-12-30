package state

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

func syncPathsTestRules(ids ...string) SyncPathsRules {
	return SyncPathsRules{
		Roots:     []string{syncPathsHome, "docs/retro", "docs/reviews"},
		Areas:     []string{syncPathsHome + "/planning-artifacts", syncPathsArchive, "docs/retro", "docs/reviews"},
		NotSprint: ids,
	}
}

// Every shape of path with no story in it: where it goes, or why it stays.
func TestSyncPathsDecidePath(t *testing.T) {
	const plan = syncPathsHome + "/planning-artifacts"
	for _, c := range []struct{ label, src, want string }{
		{"a token in the basename", "docs/reviews/s283-foo.md", "docs/reviews/s283/foo.md"},
		{"a token at the end", "docs/reviews/foo-sprint-12.md", "docs/reviews/s12/foo.md"},
		{"an upper-case token", "docs/reviews/foo-S12-bar.md", "docs/reviews/s12/foo-bar.md"},
		{"two side by side, one sprint", "docs/reviews/sprint-239-S239-1-code-review.md", "docs/reviews/s239/1-code-review.md"},
		{"two side by side, two sprints", "docs/reviews/log-s291-s292.md", syncPathsAmbiguous},
		{"directory and basename disagree", plan + "/s3/s4-foo.md", syncPathsAmbiguous},
		{"directory and basename agree", plan + "/s3/s3-foo.md", plan + "/s3/foo.md"},
		{"7 and 007 are not taken as one", "docs/reviews/s007/s7-foo.md", syncPathsAmbiguous},
		{"a leading zero makes no second directory", "docs/reviews/sprint-007-foo.md", "docs/reviews/s7/foo.md"},
		{"a sprint directory there already keeps its spelling", "docs/reviews/s007/foo.md", ""},
		{"text that only looks like the token", "docs/reviews/x-s123x-s12", "docs/reviews/s12/x-s123x"},
		{"no token: a suffixed sprint", "docs/reviews/s131b-foo.md", ""},
		{"no token: after a dot", "docs/reviews/foo.s12.md", ""},
		{"no token: another script's digits", "docs/reviews/s\u0661\u0662-foo.md", ""},
		{"no token: another script's s", "docs/reviews/\u017f12-foo.md", ""},
		{"no token: a wide dash", "docs/reviews/foo\u2010s12-bar.md", ""},
		{"non-ASCII text beside a token stays", "docs/reviews/s12-caf\u00e9.md", "docs/reviews/s12/caf\u00e9.md"},
		{"a byte that is no text stays", "docs/reviews/s12-\xff.md", "docs/reviews/s12/\xff.md"},
		{"the directory was the sprint", plan + "/sprint-287/smoke/foo.md", plan + "/s287/smoke/foo.md"},
		{"a directory keeps the rest of its name", plan + "/archive/s300-cycle-1/bar.md", plan + "/s300/archive/cycle-1/bar.md"},
		{"a nameless file takes the area's name", "docs/retro/sprint-299.md", "docs/retro/s299/retro.md"},
		{"a nameless file takes its directory's name", plan + "/sprint-status/sprint-187.yaml", plan + "/s187/sprint-status.yaml"},
		{"a nameless file keeps all its extensions", "docs/reviews/s312.tar.gz", "docs/reviews/s312/reviews.tar.gz"},
		{"and in a directory of its own", "docs/reviews/builds/s312.tar.gz", "docs/reviews/s312/builds.tar.gz"},
		{"near miss: a name before two extensions", "docs/reviews/x-s312.tar.gz", "docs/reviews/s312/x.tar.gz"},
		{"a dot file with an extension keeps its name", "docs/reviews/.x-s312.md", "docs/reviews/s312/.x.md"},
		{"a dot file keeps its name", "docs/reviews/.x-s312", "docs/reviews/s312/.x"},
		{"a dot directory of one word goes with its token", "docs/reviews/.x-s312/foo.md", "docs/reviews/s312/foo.md"},
		{"a dot directory of two words stays", "docs/reviews/.x-s312.d/foo.md", "docs/reviews/s312/.x.d/foo.md"},
		{"a tokenless dot file keeps its name", plan + "/s3-x/.manifest", plan + "/s3/x/.manifest"},
		{"a tokenless name is not tidied", plan + "/s3-x/a--b-.md", plan + "/s3/x/a--b-.md"},
		{"conforming", plan + "/s3/stories/story-1-foo.md", ""},
		{"nothing to say", plan + "/notes.md", ""},
		{"a log beside the areas", syncPathsHome + "/gate-log-archive-s291.md", syncPathsArchive + "/s291/gate-log-archive.md"},
		{"an undeclared area", syncPathsHome + "/research/s9-foo.md", syncPathsHome + "/research/s9/foo.md"},
		{"an undeclared area holding the token", syncPathsHome + "/party-s274-retro/foo.md", syncPathsHome + "/party-retro/s274/foo.md"},
		{"a sprint directory where an area should be", syncPathsHome + "/s177/foo.md", syncPathsNoArea},
		{"under no scan root", "elsewhere/s177-foo.md", syncPathsNoArea},
		{"a tab in a file that would move", "docs/reviews/s12-a\tb.md", syncPathsUnsafeName},
		{"a newline in a file that would be refused", "docs/reviews/s12-s13-a\nb.md", syncPathsUnsafeName},
		{"a tab in a conforming file", "docs/reviews/s12/a\tb.md", ""},
		{"a new token where one was taken out", "docs/reviews/sprint--7-s8.md", syncPathsRefused},
		{"near miss: no number there", "docs/reviews/sprint--x-s8.md", "docs/reviews/s8/sprint-x.md"},
		{"a story whose slug opens with a digit", syncPathsHome + "/stories/story-1-1-2fa-login.md", syncPathsRefused},
		{"near miss: a slug of letters", syncPathsHome + "/stories/story-1-1-login.md", syncPathsHome + "/stories/s1/story-1-login.md"},
		{"a token before a story's two numbers", syncPathsHome + "/stories/story-s8-8-1.md", syncPathsRefused},
	} {
		a := SyncPathsDecide(syncPathsTestRules(), c.src, SyncPathsHeader{})
		if got := a.Rule + a.Dest; got != c.want {
			t.Errorf("%s: %q -> %q, want %q", c.label, c.src, got, c.want)
		}
		if a.Rule != "" && a.Text == "" {
			t.Errorf("%s: refused with no reason", c.label)
		}
	}
}

func TestSyncPathsDeclaredIDIsNoToken(t *testing.T) {
	for _, c := range []struct{ label, src, want string }{
		{"the id alone", "docs/reviews/adr-s162-foo.md", ""},
		{"the id beside a sprint", "docs/reviews/adr-s162-s9-foo.md", "docs/reviews/s9/adr-s162-foo.md"},
		{"the id in its sprint directory", "docs/reviews/s9/adr-s162-foo.md", ""},
		{"near miss: another number", "docs/reviews/adr-s163-foo.md", "docs/reviews/s163/adr-foo.md"},
	} {
		a := SyncPathsDecide(syncPathsTestRules("adr-s162"), c.src, SyncPathsHeader{})
		if got := a.Rule + a.Dest; got != c.want {
			t.Errorf("%s: %q, want %q", c.label, got, c.want)
		}
	}
}

func TestSyncPathsReadHeader(t *testing.T) {
	const s = "**Sprint:**"
	for _, c := range []struct {
		label, text string
		want        SyncPathsHeader
	}{
		{"none", "# Title\n", SyncPathsHeader{}},
		{"empty file", "", SyncPathsHeader{}},
		{"a number", "x\n" + s + " 53\n", SyncPathsHeader{Spoke: true, Sprint: "53"}},
		{"no final newline", s + " 53", SyncPathsHeader{Spoke: true, Sprint: "53"}},
		{"an S, and words after", s + " S270 (carry-over)\n", SyncPathsHeader{Spoke: true, Sprint: "270"}},
		{"the colon outside", "**Sprint** 8\n", SyncPathsHeader{Spoke: true, Sprint: "8"}},
		{"leading zeros", s + " 007\n", SyncPathsHeader{Spoke: true, Sprint: "7"}},
		{"zero", s + " 0\n", SyncPathsHeader{Spoke: true}},
		{"seven digits", s + " 2024010\n", SyncPathsHeader{Spoke: true}},
		{"a suffix", s + " 131b\n", SyncPathsHeader{Spoke: true}},
		{"a range", s + " 53-54\n", SyncPathsHeader{Spoke: true}},
		{"a word", s + " TBD\n", SyncPathsHeader{Spoke: true}},
		{"a no-break space", s + "\u00a053\n", SyncPathsHeader{Spoke: true}},
		{"a carriage return", s + " 53\r\n", SyncPathsHeader{Spoke: true, Sprint: "53"}},
		{"two carriage returns", s + " 53\r\r\n", SyncPathsHeader{Spoke: true}},
		{"a NUL inside the number", s + " 4\x009\n", SyncPathsHeader{Spoke: true, Sprint: "49"}},
		{"a byte that is no text after it", s + " 53 \xff\n", SyncPathsHeader{Spoke: true}},
		{"a line that is no text, then one that is", s + " 53 \xff\n" + s + " 54\n", SyncPathsHeader{Spoke: true, Sprint: "54"}},
		{"a later line reads", s + " TBD\n" + s + " 5\n", SyncPathsHeader{Spoke: true, Sprint: "5"}},
		{"another field", "**Epic:** Sprint 131\n", SyncPathsHeader{}},
		{"not at the line's start", " " + s + " 53\n", SyncPathsHeader{}},
		{"line 40", strings.Repeat("\n", 39) + s + " 53\n", SyncPathsHeader{Spoke: true, Sprint: "53"}},
		{"line 41", strings.Repeat("\n", 40) + s + " 53\n", SyncPathsHeader{}},
	} {
		if got := SyncPathsReadHeader([]byte(c.text)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.label, got, c.want)
		}
	}
}

// Whose sprint a story under no sprint directory is: its header's, then its name's, and never a guess.
func TestSyncPathsLegacyStory(t *testing.T) {
	const dir, to = syncPathsHome + "/planning-artifacts/stories/", syncPathsHome + "/planning-artifacts/"
	says := func(n string) SyncPathsHeader { return SyncPathsHeader{Spoke: true, Sprint: n} }
	spoke, unread, silent := SyncPathsHeader{Spoke: true}, SyncPathsHeader{Unread: true}, SyncPathsHeader{}
	for _, c := range []struct {
		label, name   string
		h             SyncPathsHeader
		want, channel string
	}{
		{"two numbers, no header", "story-297-1-slug.md", silent, "s297/stories/story-1-slug.md", ""},
		{"two numbers, the header agrees", "story-297-1-slug.md", says("297"), "s297/stories/story-1-slug.md", ""},
		{"two numbers, the header wins", "story-102-1-slug.md", says("53"), "s53/stories/story-1-slug.md", "header>name"},
		{"two numbers, the header does not parse", "story-102-1-slug.md", spoke, syncPathsNoSprint, ""},
		{"two numbers, the file is unreadable", "story-102-1-slug.md", unread, syncPathsNoSprint, ""},
		{"two numbers, the first too long", "story-20240101-1-slug.md", silent, syncPathsNoSprint, ""},
		{"two numbers, the first too long, a header", "story-20240101-1-slug.md", says("53"), "s53/stories/story-1-slug.md", "header>name"},
		{"two numbers, zeros", "story-007-1-slug.md", silent, "s7/stories/story-1-slug.md", ""},
		{"one number, the header wins", "bug-124-range.md", says("72"), "s72/stories/bug-124-range.md", "header"},
		{"one number, no header", "bug-124-range.md", silent, "s124/stories/bug-124-range.md", "basename"},
		{"one number, the header does not parse", "bug-124-range.md", spoke, syncPathsNoSprint, ""},
		{"one number, the file is unreadable", "bug-124-range.md", unread, syncPathsNoSprint, ""},
		{"a bare number", "168-process.md", silent, "s168/stories/168-process.md", "basename"},
		{"a suffixed sprint", "story-131b-1-slug.md", silent, syncPathsNoSprint, ""},
		{"a suffixed sprint and a header", "story-131b-1-slug.md", says("131"), "s131/stories/story-131b-1-slug.md", "header"},
		{"no number at all", "notes.md", silent, syncPathsNoSprint, ""},
		{"an unsafe name", "bug-124-a\tb.md", silent, syncPathsUnsafeName, ""},
	} {
		a := SyncPathsDecide(syncPathsTestRules(), dir+c.name, c.h)
		if got := a.Rule + strings.TrimPrefix(a.Dest, to); got != c.want || (a.Rule == "" && a.Channel != c.channel) {
			t.Errorf("%s: %q by %q, want %q by %q", c.label, got, a.Channel, c.want, c.channel)
		}
	}
	// Under a sprint directory the header decides nothing.
	if a := SyncPathsDecide(syncPathsTestRules(), to+"s9/stories/story-297-1-slug.md", says("53")); a != (SyncPathsAnswer{}) {
		t.Errorf("a story in its sprint directory: %+v", a)
	}
}

func TestSyncPathsCollide(t *testing.T) {
	mv := func(pairs ...string) (out []SyncPathsMove) {
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, SyncPathsMove{Src: pairs[i], Dest: pairs[i+1]})
		}
		return out
	}
	for _, c := range []struct {
		label string
		in    []SyncPathsMove
		folds bool
		kept  string
	}{
		{"apart", mv("1", "a/x", "2", "a/y"), true, "1 2"},
		{"one destination", mv("1", "a/x", "2", "a/x", "3", "a/z"), false, "3"},
		{"a file where a directory is needed", mv("1", "a/x", "2", "a/x/y", "3", "a/xy"), false, "3"},
		{"letter case, a volume that ignores it", mv("1", "a/X", "2", "a/x"), true, ""},
		{"letter case, a volume that keeps it", mv("1", "a/X", "2", "a/x"), false, "1 2"},
		{"letters outside ASCII are the disk's to tell", mv("1", "a/\u00e9", "2", "a/\u00c9"), true, "1 2"},
	} {
		kept, refused := syncPathsCollide(c.in, c.folds)
		var got []string
		for _, m := range kept {
			got = append(got, m.Src)
		}
		if strings.Join(got, " ") != c.kept || len(kept)+len(refused) != len(c.in) {
			t.Errorf("%s: kept %v, refused %v", c.label, got, refused)
		}
		for _, f := range refused {
			if f.Rule != syncPathsCollision || f.Path == "" {
				t.Errorf("%s: %+v", c.label, f)
			}
		}
	}
}

// What is declared can leave a file no place the check takes: it is named, whether it would move or stay.
func TestSyncPathsStillRefused(t *testing.T) {
	home := SyncPathsRules{Roots: []string{syncPathsHome}, Areas: []string{syncPathsHome}}
	token := SyncPathsRules{Roots: []string{"docs/s7-root", "docs/root"}, Areas: []string{"docs/retro"}}
	for _, c := range []struct {
		r         SyncPathsRules
		src, want string
	}{
		{home, syncPathsHome + "/s4-x.md", syncPathsRefused},
		{home, syncPathsHome + "/x.md", ""},
		{token, "docs/s7-root/s7/a.md", syncPathsRefused},
		{token, "docs/s7-root/s7-a.md", syncPathsRefused},
		{token, "docs/root/s7/a.md", ""},
		{token, "docs/root/s7-a.md", "docs/root/s7/a.md"},
	} {
		if a := SyncPathsDecide(c.r, c.src, SyncPathsHeader{}); a.Rule+a.Dest != c.want || (a.Rule == "") != (a.Text == "") {
			t.Errorf("%s: %+v, want %q", c.src, a, c.want)
		}
	}
}

func TestSyncPathsArgs(t *testing.T) {
	for _, c := range []struct {
		args string
		want syncPathsArgs
		ok   bool
	}{
		{"", syncPathsArgs{}, true},
		{"--apply", syncPathsArgs{Apply: true}, true},
		{"--grammar g --apply", syncPathsArgs{Apply: true, Grammar: "g"}, true},
		{"--grammar", syncPathsArgs{}, false},
		{"--root x", syncPathsArgs{}, false},
		{"--aply", syncPathsArgs{}, false},
	} {
		var args []string
		if c.args != "" {
			args = strings.Split(c.args, " ")
		}
		if got, ok := syncPathsParseArgs(args); got != c.want || ok != c.ok {
			t.Errorf("%q: %+v %v", c.args, got, ok)
		}
	}
}

func TestSyncPathsIndex(t *testing.T) {
	got, err := syncPathsEntries([]byte("100644 abcd 0\ta b\x00100755 ef01 0\tc\nd\x00100644 1111 2\tfought\x00"))
	want := map[string]syncPathsEntry{"a b": {"100644", "abcd"}, "c\nd": {"100755", "ef01"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v %v", got, err)
	}
	if _, err := syncPathsEntries([]byte("nonsense\x00")); err == nil {
		t.Error("a line that is no entry was read")
	}
	m := syncPathsMoved{SyncPathsMove: SyncPathsMove{Src: "x", Dest: "y"}, Entry: syncPathsEntry{"100755", "abcd"}}
	if got := string(syncPathsIndexInfo("sub/", []syncPathsMoved{m})); got != "0 0000\tsub/x\x00100755 abcd 0\tsub/y\x00" {
		t.Errorf("%q", got)
	}
	for _, c := range []struct {
		label string
		index map[string]syncPathsEntry
		want  bool
	}{
		{"moved", map[string]syncPathsEntry{"y": m.Entry}, true},
		{"not yet", map[string]syncPathsEntry{"x": m.Entry}, false},
		{"both", map[string]syncPathsEntry{"x": m.Entry, "y": m.Entry}, false},
		{"another blob", map[string]syncPathsEntry{"y": {"100755", "ffff"}}, false},
		{"another mode", map[string]syncPathsEntry{"y": {"100644", "abcd"}}, false},
	} {
		if got := syncPathsStaged(c.index, m); got != c.want {
			t.Errorf("%s: %v", c.label, got)
		}
	}
}

func TestSyncPathsSpelled(t *testing.T) {
	for _, c := range []struct {
		names, component, want string
	}{
		{"S3 s4", "s3", "S3"}, {"S3 s3", "s3", "s3"}, {"S-A S-a", "s-a", ""}, {"s4", "s3", ""}, {"\u017f3", "s3", ""},
	} {
		if got, _ := syncPathsSpelled(strings.Split(c.names, " "), c.component); got != c.want {
			t.Errorf("%s among %s: %q", c.component, c.names, got)
		}
	}
}

func TestSyncPathsRegistered(t *testing.T) {
	for _, n := range base.Names() {
		if n == SyncArtifactPathsVerb {
			return
		}
	}
	t.Errorf("%s is not registered", SyncArtifactPathsVerb)
}

// A name that is empty, `.` or `..` once its sprint is out would lead somewhere else, so the file stays.
func TestSyncPathsNameLeadsElsewhere(t *testing.T) {
	for _, c := range []struct{ label, src, want string }{
		{"a directory that would be the one above", "docs/reviews/s1../foo.md", syncPathsUnsafeName},
		{"an undeclared area that would be the root itself", syncPathsHome + "/s5./x.md", syncPathsUnsafeName},
		{"a file that would be the directory above", "docs/reviews/s1..", syncPathsUnsafeName},
		{"near miss: a directory that was the sprint and an extension", "docs/reviews/s1.x/foo.md", "docs/reviews/s1/foo.md"},
		{"near miss: a name that opens with two dots", "docs/reviews/s1..x/foo.md", "docs/reviews/s1/..x/foo.md"},
	} {
		a := SyncPathsDecide(syncPathsTestRules(), c.src, SyncPathsHeader{})
		if got := a.Rule + a.Dest; got != c.want {
			t.Errorf("%s: %q -> %q, want %q", c.label, c.src, got, c.want)
		}
	}
}

// The first number of `story-<A>-<B>` is counted as it is spelled, beside every other sprint of the path.
func TestSyncPathsStoryNumberAsSpelled(t *testing.T) {
	const plan = syncPathsTestPlan + "/"
	for _, c := range []struct{ label, src, header, want, channel string }{
		{"007 and s7 in the name", "stories/story-007-1-s7-u.md", "", syncPathsAmbiguous, ""},
		{"007 and s7 in the name, a header", "stories/story-007-1-s7-u.md", "7", syncPathsAmbiguous, ""},
		{"007 and s7 above", "s7-x/stories/story-007-1-b.md", "", syncPathsAmbiguous, ""},
		{"007 and sprint-7 above", "sprint-7/stories/story-007-1-c.md", "", syncPathsAmbiguous, ""},
		{"000 and the header's sprint in the name", "stories/story-000-1-s60-a.md", "60", syncPathsAmbiguous, ""},
		{"seven digits and the header's sprint above", "sprint-60/stories/story-1234567-1-b.md", "60", syncPathsAmbiguous, ""},
		{"near miss: 007 twice", "sprint-007/stories/story-007-1-a.md", "", "s7/stories/story-1-a.md", ""},
		{"near miss: 000 alone, a header", "stories/story-000-1-a.md", "60", "s60/stories/story-1-a.md", "header>name"},
		{"near miss: another number alone, a header", "stories/story-102-1-x.md", "53", "s53/stories/story-1-x.md", "header>name"},
	} {
		a := SyncPathsDecide(syncPathsTestRules(), plan+c.src, SyncPathsHeader{Spoke: c.header != "", Sprint: c.header})
		if got := a.Rule + strings.TrimPrefix(a.Dest, plan); got != c.want || (a.Rule == "" && a.Channel != c.channel) {
			t.Errorf("%s: %q by %q, want %q by %q", c.label, got, a.Channel, c.want, c.channel)
		}
	}
}

// Of two declared areas that hold a file the longer one is its area, whichever is declared first.
func TestSyncPathsLongestArea(t *testing.T) {
	for _, areas := range [][]string{{"docs", "docs/reviews"}, {"docs/reviews", "docs"}} {
		r := SyncPathsRules{Roots: []string{"docs"}, Areas: areas}
		if a := SyncPathsDecide(r, "docs/reviews/sprint-3-x.md", SyncPathsHeader{}); a.Dest != "docs/reviews/s3/x.md" || a.Area != "docs/reviews" {
			t.Errorf("%v: %+v", areas, a)
		}
		if a := SyncPathsDecide(r, "docs/other/sprint-3-x.md", SyncPathsHeader{}); a.Dest != "docs/s3/other/x.md" {
			t.Errorf("%v, beside the longer one: %+v", areas, a)
		}
	}
}

func TestSyncPathsPrefix(t *testing.T) {
	for _, c := range []struct {
		out, want string
		ok        bool
	}{
		{"true\n\n", "", true}, {"true\nsub/\n", "sub/", true},
		{"false\n", "", false}, {"false\n\n", "", false}, {"", "", false}, {"true", "", false},
	} {
		if got, ok := syncPathsPrefix([]byte(c.out)); ok != c.ok || (ok && got != c.want) {
			t.Errorf("%q: %q %v, want %q %v", c.out, got, ok, c.want, c.ok)
		}
	}
}
