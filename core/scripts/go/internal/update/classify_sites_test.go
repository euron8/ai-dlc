package update

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	siteDeploy = "core/skills/ai-dlc/steps/deploy-validate.md"
	siteImpl   = "core/skills/ai-dlc/steps/implementation.md"
	siteDev    = "core/team-roles/dev.md"
	siteQA     = "core/team-roles/qa.md"

	siteDeployText = "# Deploy\n{x} is a token above the site\nRun the project's deployment command:\n```\n{deploy_command}\n```\n\nafter\n```\n" +
		"{smoke_command} 2>&1 | tee test-results/smoke-test-output.txt\n```\nlast\n"
	siteImplText = "# Implementation\nrun live smoke tests\n  ({smoke_command}) and log output in the story file. Reports\nalone are not sufficient.\n"
	siteDevText  = "# Dev\nintro\n\n## Ownership\n- {own_paths}\n- more\n\n## Responsibilities\nr1\nr2\n"
)

func siteTree() classifyFiles {
	return classifyFiles{siteDeploy: siteDeployText, siteImpl: siteImplText, siteDev: siteDevText, siteQA: siteDevText}
}

// The table equals the sites of the kept file while that file exists.
func TestClassifySiteTableIsTheKeptList(t *testing.T) {
	text, err := os.ReadFile(classifyReconcile(t) + "/setup-sites.md")
	must(t, err)
	var kept []classifySited
	var shapes []string
	in := false
	for _, line := range strings.Split(string(text), "\n") {
		if line == "sites:" {
			in = true
			continue
		}
		if in && strings.HasPrefix(line, "```") {
			break
		}
		if !in {
			continue
		}
		if id, is := strings.CutPrefix(line, "  - id: "); is {
			kept, shapes = append(kept, classifySited{id: id}), append(shapes, "")
			continue
		}
		key, value, is := strings.Cut(strings.TrimPrefix(line, "    "), ": ")
		if !is || strings.HasPrefix(key, " ") {
			continue
		}
		if value = strings.TrimSpace(value); len(value) > 1 && value[0] == '\'' {
			value = value[1 : len(value)-1]
		}
		s := &kept[len(kept)-1]
		switch key {
		case "file":
			s.file = value
		case "shape":
			shapes[len(shapes)-1] = value
		case "heading":
			s.heading = value
		case "next_heading":
			s.next = value
		case "after_line":
			s.after = value
		case "match":
			s.match = value
		case "anchor_context":
		default:
			t.Errorf("a field nothing here reads: %q", line)
		}
	}
	if len(kept) == 0 || !slices.Equal(kept, classifySiteTable) {
		t.Fatalf("setup-sites.md has\n%q\nthe table\n%q", kept, classifySiteTable)
	}
	for i, s := range classifySiteTable {
		if s.shape() != shapes[i] {
			t.Errorf("%s: %s, setup-sites.md says %s", s.id, s.shape(), shapes[i])
		}
	}
	if got := ClassifySited(); !slices.Equal(got, []string{siteDeploy, siteImpl, siteDev, siteQA}) {
		t.Errorf("sited: %q", got)
	}
}

// siteSaid is rows as the shell's script prints them, without their words.
func siteSaid(rows []ClassifySite) (said []string, failing bool) {
	for _, r := range rows {
		at := ""
		if r.Status == ClassifySiteDrift {
			at = strconv.Itoa(r.Line)
		} else if r.Status != ClassifySiteUnreadable && r.Status != ClassifySiteOK && r.Status != ClassifySiteAbsent {
			at = r.Site
		}
		said, failing = append(said, strings.TrimSuffix(r.Status+" "+at, " ")), failing || r.Failing
	}
	return said, failing
}

var siteShellAt = regexp.MustCompile(`^(\S+)\t[^\t#:]*(?:#([^\t]*)|:~?([0-9]+))?\t`)

func siteShell(t *testing.T, old classifyOld, locale, about string, args ...string) (said []string, exit int) {
	t.Helper()
	out := old.ask(t, locale, about, "setup-site-drift.sh", args...)
	for _, line := range strings.Split(string(out.Stdout), "\n") {
		if m := siteShellAt.FindStringSubmatch(line); m != nil && m[1] != "SETUP-SITE-SCANNED" {
			said = append(said, strings.TrimSuffix(m[1]+" "+m[2]+m[3], " "))
		}
	}
	return said, out.Exit
}

// Each text of a sited file, beside setup-site-drift.sh. A row that names what the shell says differs from it, and in
// each of those the Go refuses.
func TestClassifySiteTextAgainstTheShell(t *testing.T) {
	filled := strings.NewReplacer("{deploy_command}", "make deploy", "{smoke_command}", "make smoke").Replace(siteDeployText)
	sub := func(text, from, to string) string {
		if !strings.Contains(text, from) {
			t.Fatalf("%q is not in the text", from)
		}
		return strings.Replace(text, from, to, 1)
	}
	const drift, ok, lost, nowhere, unread = ClassifySiteDrift, ClassifySiteOK, ClassifySiteAnchorLost, ClassifySiteUnlocatable, ClassifySiteUnreadable
	rows := []struct {
		name, core, theirs, ours string
		want, shell              string // "; " between rows; shell "" for the same
	}{
		{"the same bytes", siteDeploy, "", siteDeployText, ok, ""},
		{"both filled", siteDeploy, "", filled, ok, ""},
		{"a line added beside a value", siteDeploy, "", sub(filled, "make deploy\n", "make deploy\nmake more\n"), ok, drift + " 5"},
		{"the line after a value gone", siteDeploy, "", sub(filled, "make deploy\n```\n", "make deploy\n"), drift + " 5; " + drift + " 6", ""},
		{"the line beside a value edited", siteDeploy, "", sub(filled, "make deploy\n```\n", "make deploy\n~~~\n"), drift + " 6", ""},
		{"a value line gone", siteDeploy, "", sub(siteDeployText, "{deploy_command}\n", ""), drift + " 5", ""},
		{"a value left empty", siteDeploy, "", sub(siteDeployText, "{deploy_command}\n", "\n"), ok, ""},
		{"an edit far away", siteDeploy, "", sub(filled, "after\n", "AFTER\n"), drift + " 8", ""},
		{"a line added far away", siteDeploy, "", sub(filled, "after\n", "after\nmine\n"), drift + " 8", ""},
		{"a line gone far away", siteDeploy, "", sub(filled, "after\n", ""), drift + " 8", ""},
		{"a line added at the top", siteDeploy, "", "mine\n" + filled, drift + " 0", ""},
		{"a token that is no site filled", siteDeploy, "", sub(filled, "{x}", "x"), ok, drift + " 2"},
		{"no final newline", siteDeploy, "", strings.TrimSuffix(filled, "\n"), drift + " 12", ""},
		{"line ends of the other kind", siteDev, "", strings.ReplaceAll(siteDevText, "\n", "\r\n"),
			drift + " 1; " + drift + " 2; " + drift + " 3; " + drift + " 8; " + drift + " 9; " + drift + " 10", ""},
		{"an empty file", siteDev, "", "", drift + " 1; " + drift + " 2; " + drift + " 3; " + drift + " 8; " + drift + " 9; " + drift + " 10", "*"},
		{"a NUL in a value", siteDeploy, "", sub(filled, "make deploy", "make\x00deploy"), unread, ok},
		{"a NUL far away", siteDeploy, "", sub(filled, "after", "af\x00ter"), unread, ok},
		{"no UTF-8 in a value", siteDeploy, "", sub(filled, "make deploy", "make \xff"), ok, ""},
		{"no UTF-8 far away", siteDeploy, "", sub(filled, "after", "\xff"), drift + " 8", ""},
		{"a no-break space far away", siteDeploy, "", sub(filled, "after", "after\u00a0"), drift + " 8", ""},
		{"a wide space far away", siteDeploy, "", sub(filled, "after", "after\u3000"), drift + " 8", ""},
		{"a tab far away", siteDeploy, "", sub(filled, "after", "after\t"), drift + " 8", ""},
		{"a carriage return far away", siteDeploy, "", sub(filled, "after", "after\r"), drift + " 8", ""},
		{"a control byte far away", siteDeploy, "", sub(filled, "after", "after\x01"), drift + " 8", ""},
		{"a byte-order mark", siteDeploy, "", "\ufeff" + filled, drift + " 1", ""},
		{"an indented site filled", siteImpl, "", sub(siteImplText, "({smoke_command})", "(make smoke)"), ok, ""},
		{"a block grown", siteDev, "", sub(siteDevText, "- {own_paths}\n", "- a\n- b\n- c\n- d\n"), ok, ""},
		{"a block gone but its heading", siteDev, "", sub(siteDevText, "- {own_paths}\n- more\n", ""), ok, ""},
		{"a block and its heading gone", siteDev, "", sub(siteDevText, "## Ownership\n- {own_paths}\n- more\n\n", ""), ok, ""},
		{"a line added before a block", siteDev, "", sub(siteDevText, "## Ownership\n", "mine\n## Ownership\n"), drift + " 3", ""},
		{"a line added after a block", siteDev, "", sub(siteDevText, "## Responsibilities\n", "## Responsibilities\nmine\n"), drift + " 8", ""},
		{"a deletion past a block", siteDev, "", sub(siteDevText, "- more\n\n## Responsibilities\n", ""), drift + " 8", "*"},
		{"an empty line added at a block's end", siteDev, "", sub(siteDevText, "\n## Resp", "\n\n## Resp"), ok, ""},
		{"an empty line added at a block's start", siteDev, "", sub(siteDevText, "\n## Own", "\n\n## Own"), drift + " 3", ""},

		{"no heading", siteDev, sub(siteDevText, "## Ownership", "## Owns"), siteDevText, lost + " dev-ownership-paths; " + drift + " 4", ""},
		{"no closing heading", siteDev, sub(siteDevText, "## Resp", "## Duties and resp"), siteDevText, lost + " dev-ownership-paths; " + drift + " 8", ""},
		{"a closing heading with more words", siteDev, sub(siteDevText, "## Responsibilities", "## Responsibilities here"),
			sub(siteDevText, "## Responsibilities", "## Responsibilities here") + "x\n", drift + " 10", ""},
		{"a heading with a trailing space", siteDev, sub(siteDevText, "## Ownership", "## Ownership "), siteDevText, lost + " dev-ownership-paths; " + drift + " 4", ""},
		{"the line before the command twice", siteDeploy, sub(siteDeployText, "after\n", "Run the project's deployment command:\n"), "",
			nowhere + " deploy-command; " + drift, "*"},
		{"no token after it", siteDeploy, sub(sub(siteDeployText, "{deploy_command}", "x"), "{smoke_command}", "y"), "x",
			nowhere + " deploy-command; " + nowhere + " deploy-validate-smoke-command; " + drift, "*"},
		{"two sites on one line", siteDeploy, sub(siteDeployText, "{deploy_command}", "x"), filled, ClassifySiteCollision + " deploy-validate-smoke-command; " + drift + " 5", ""},
		{"a NUL in the release's", siteDev, sub(siteDevText, "r1", "r\x001"), siteDevText, unread, "*"},
		{"no UTF-8 on a site's line", siteImpl, sub(siteImplText, "Reports", "\xff"), siteImplText, nowhere + " implementation-smoke-command; " + drift + " 3", "*"},
		{"a wide space before a site", siteImpl, sub(siteImplText, "  (", "\u3000("), siteImplText, nowhere + " implementation-smoke-command; " + drift + " 3", "*"},
		{"a site twice", siteImpl, siteImplText + "({smoke_command}) and log output in the story file.\n", siteImplText,
			nowhere + " implementation-smoke-command; " + drift + " 5", ""},
	}
	w, _, r := classifyPairToChange(t, basetest.OnlyThisTest, siteTree(), nil, classifyFiles{"x": "1"})
	dw := w
	dw.Root = r.Dist.Dir()
	dir := t.TempDir()
	refs := make([]string, len(rows))
	for i, c := range rows {
		refs[i] = r.Theirs
		if c.theirs != "" {
			put(t, dw.Root, c.core, c.theirs)
			classifyCommit(t, dw, dw.Root, "-qam", "theirs", "--allow-empty")
			refs[i] = git(t, dw, dw.Root, "rev-parse", "HEAD")
		}
		put(t, dir, strconv.Itoa(i), c.ours)
	}
	mine := make([][]string, len(rows))
	fails := make([]bool, len(rows))
	for i, c := range rows {
		a := ClassifySiteText(w, r, c.core, refs[i], []byte(c.ours))
		mine[i], fails[i] = siteSaid(a.Rows)
		must(t, a.Err())
		got := strings.Join(mine[i], "; ")
		if got != c.want && !(strings.HasSuffix(c.want, drift) && strings.HasPrefix(got, c.want+" ")) {
			t.Errorf("%s: %s\nwant %s", c.name, got, c.want)
		}
		if fails[i] == (c.want == ok) {
			t.Errorf("%s: failing %v", c.name, fails[i])
		}
	}
	answers := classifyRecorded(t, 2*len(rows))
	classifyBoth(t, func(t *testing.T, env []string) {
		old := answers.of(t, dw.Root, r.Proj.Root())
		old.token("{OURS}", dir)
		for i, c := range rows {
			said, exit := siteShell(t, old, env[0], dir, "--file", c.core, "--ours", dir+"/"+strconv.Itoa(i), dw.Root, r.Proj.Root(), refs[i])
			got := strings.Join(said, "; ")
			switch {
			case exit > 1:
				t.Errorf("%s: the shell ended with %d", c.name, exit)
			case c.shell == "" && (got != strings.Join(mine[i], "; ") || fails[i] != (exit == 1)):
				t.Errorf("%s: the shell says %s (exit %d), the Go %s", c.name, got, exit, mine[i])
			case c.shell == "*":
				t.Logf("%s: the shell says %s (exit %d), the Go %s", c.name, got, exit, mine[i])
				if !fails[i] {
					t.Errorf("%s: only the shell may let a difference through", c.name)
				}
			case c.shell != "" && got != c.shell:
				t.Errorf("%s: the shell says %s, not %s", c.name, got, c.shell)
			}
		}
	})
}

// What stands in a file's place, over the whole project, with the caller's own repository in the environment.
func TestClassifySites(t *testing.T) {
	basetest.Beside(t)
	filled := strings.Replace(siteDevText, "{own_paths}", "src", 1)
	w, _, r := classifyPair(t, siteTree(), classifyFiles{siteQA: "-"}, classifyFiles{".claude/team-roles/dev.md": filled})
	root := r.Proj.Root()
	run := w.Run
	hostile := func(c base.Cmd) base.Out {
		if !slices.Contains(c.Unset, "GIT_DIR") {
			c.Env = append([]string{"GIT_DIR=" + root + "/.git"}, c.Env...)
		}
		return run(c)
	}
	w.Run = hostile
	r, err := ClassifyOpen(w, r.Dist.Dir(), r.Base, r.Theirs, root)
	must(t, err)

	a := ClassifySites(w, r)
	said, failing := siteSaid(a.Rows)
	if want := []string{ClassifySiteAbsent, ClassifySiteAbsent, ClassifySiteOK, ClassifySiteUnreadable}; !slices.Equal(said, want) || !failing || a.Err() != nil {
		t.Errorf("%q, %v", said, a.Err())
	}
	var sites []string
	for _, s := range a.Rows {
		sites = append(sites, s.Site)
	}
	if want := []string{"deploy-command,deploy-validate-smoke-command", "implementation-smoke-command", "dev-ownership-paths", "qa-ownership-paths"}; !slices.Equal(sites, want) {
		t.Errorf("the rows name the sites %q", sites)
	}
	if want := "5 declared site(s) across 1 file(s), 10 line(s) of the release compared"; !slices.Equal(a.Notes, []string{want}) {
		t.Errorf("notes %q", a.Notes)
	}
	if a = ClassifySiteFile(w, r, siteDev, r.Base); len(a.Rows) != 1 || a.Rows[0].Status != ClassifySiteOK || a.Rows[0].Project != ".claude/team-roles/dev.md" || a.Err() != nil {
		t.Errorf("one file: %+v", a)
	}

	impl := root + "/.claude/skills/ai-dlc/steps/implementation.md"
	must(t, os.MkdirAll(impl, 0o755))
	must(t, os.Symlink("nowhere", root+"/.claude/skills/ai-dlc/steps/deploy-validate.md"))
	a = ClassifySites(w, r)
	said, _ = siteSaid(a.Rows)
	if want := []string{ClassifySiteUnreadable, ClassifySiteUnreadable, ClassifySiteOK, ClassifySiteUnreadable}; !slices.Equal(said, want) || a.Err() != nil {
		t.Errorf("a link to nothing and a directory: %q, %v", said, a.Err())
	}

	// Nothing compared, a path with no site, a ref that is none and a file that cannot be read: each is a refusal.
	for _, c := range []struct {
		name, core, ref, cause string
	}{
		{"absent", siteQA, r.Base, "none-compared"},
		{"no site", "core/team-roles/tea.md", r.Base, "not-sited"},
		{"no ref", siteDev, "none", "release-unreadable"},
		{"not in the release", siteQA, r.Theirs, "none-compared"},
	} {
		if a := ClassifySiteFile(w, r, c.core, c.ref); a.Err() == nil || a.Refusals[0].Cause != c.cause || a.State == ClassifyRan {
			t.Errorf("%s: %+v", c.name, a)
		}
	}
	dev := root + "/.claude/team-roles/dev.md"
	must(t, os.Chmod(dev, 0))
	if a := ClassifySites(w, r); a.Err() == nil || a.Refusals[0].Cause != "project-unreadable" || len(a.Rows) != 3 {
		t.Errorf("a file nobody may read: %+v", a)
	}
	must(t, os.Chmod(dev, 0o644))
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "diff") {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	if a := ClassifySites(w, r); a.Err() == nil || a.Refusals[0].Cause != "not-compared" {
		t.Errorf("a comparison that did not run: %+v", a)
	}
}

// The digest is the text of the sites and nothing else, and there is none when a site is not there.
func TestClassifySiteSpans(t *testing.T) {
	basetest.Beside(t)
	moved := "new line\n" + strings.Replace(siteDevText, "r1", "R1", 1)
	w, _, r := classifyPair(t, siteTree(), classifyFiles{siteDev: moved, siteQA: strings.Replace(siteDevText, "more", "MORE", 1),
		siteDeploy: strings.Replace(siteDeployText, "{deploy_command}", "x", 1), siteImpl: "-"}, nil)
	for _, c := range []struct {
		core        string
		found, same bool
	}{{siteDev, true, true}, {siteQA, true, false}, {siteDeploy, false, false}, {siteImpl, false, false}} {
		from, there, err := ClassifySiteSpans(w, r, c.core, r.Base)
		if err != nil || !there || from == "" {
			t.Errorf("%s at base: %q %v %v", c.core, from, there, err)
		}
		to, found, err := ClassifySiteSpans(w, r, c.core, r.Theirs)
		if err != nil || found != c.found || (from == to) != c.same {
			t.Errorf("%s: %q against %q, %v, %v", c.core, to, from, found, err)
		}
	}
	for _, c := range [][2]string{{"core/team-roles/tea.md", r.Base}, {siteDev, "none"}} {
		if got, _, err := ClassifySiteSpans(w, r, c[0], c[1]); err == nil {
			t.Errorf("%v: %q and no error", c, got)
		}
	}
}

func TestClassifySiteRanges(t *testing.T) {
	for _, c := range []struct {
		name, text string
		ranges     [][2]int
		lost       []string
	}{
		{"there", siteDevText, [][2]int{{4, 7}}, nil},
		{"no heading", "## Responsibilities\n", nil, nil},
		{"no closing heading", "## Ownership\nx\n", nil, []string{"dev-ownership-paths"}},
		{"a closing heading with more words", "## Ownership\nx\n## Responsibilities here\n", nil, []string{"dev-ownership-paths"}},
		{"the closing heading before", "## Responsibilities\n## Ownership\n", nil, []string{"dev-ownership-paths"}},
		{"another line end", "## Ownership\r\nx\n## Responsibilities\n", nil, nil},
	} {
		ranges, lost := classifySiteRanges(siteDev, []byte(c.text))
		if !slices.Equal(ranges, c.ranges) || !slices.Equal(lost, c.lost) {
			t.Errorf("%s: %v %q", c.name, ranges, lost)
		}
	}
	if ranges, lost := classifySiteRanges(siteDeploy, []byte(siteDevText)); ranges != nil || lost != nil {
		t.Errorf("a file with no block: %v %q", ranges, lost)
	}
}

// A copy is the release's with its values filled in where every changed place is the release's text around a value.
func TestClassifySiteFilled(t *testing.T) {
	place := func(at int, a, b []string) []ClassifyBlock {
		return []ClassifyBlock{{AFirst: at, BFirst: at, A: a, B: b}}
	}
	prose, command, smokeDeploy := "{x} is a token above the site", "{deploy_command}", "{smoke_command} 2>&1 | tee test-results/smoke-test-output.txt"
	from := "set -e\n```\n\n" // what the base has more than the release
	smoke := "  ({smoke_command}) and log output in the story file. Reports"
	for _, c := range []struct {
		name, core string
		blocks     []ClassifyBlock
		want       bool
	}{
		{"nothing differs", siteDeploy, nil, true},
		{"a value in prose", siteDeploy, place(2, []string{prose}, []string{"make all is a token above the site"}), true},
		{"other text beside it", siteDeploy, place(2, []string{prose}, []string{"make all was a token above the site"}), false},
		{"a command of two lines", siteDeploy, place(5, []string{command}, []string{"make one", "make two"}), true},
		{"one more line of the project's after it", siteDeploy, place(10, []string{smokeDeploy}, []string{"make smoke 2>&1 | tee test-results/smoke-test-output.txt", "mine"}), false},
		{"a line that the release took out, beside the command", siteDeploy, place(5, []string{command}, []string{"set -e", "make all"}), false},
		{"a fence that the release took out", siteDeploy, place(5, []string{command}, []string{"```", "make all"}), false},
		{"a smoke command of two lines", siteDeploy, place(10, []string{smokeDeploy}, []string{"make a", "make b 2>&1 | tee test-results/smoke-test-output.txt"}), true},
		{"one more byte beside a value in prose", siteDeploy, place(2, []string{prose}, []string{"make all is a token above the site."}), false},
		{"a command with a blank line", siteDeploy, place(5, []string{command}, []string{"make one", "", "make two"}), true},
		{"no value", siteDeploy, place(5, []string{command}, []string{""}), false},
		{"the value line gone", siteDeploy, place(5, []string{command}, nil), false},
		{"a blank line gone", siteDeploy, place(7, []string{""}, nil), false},
		{"a line added", siteDeploy, place(12, nil, []string{"mine"}), false},
		{"a line without a value", siteDeploy, place(12, []string{"last"}, []string{"mine"}), false},
		{"all of a site's value", siteImpl, place(3, []string{smoke}, []string{"  (make smoke --all) and log output in the story file. Reports"}), true},
		{"old text beside a site's value", siteImpl, place(3, []string{smoke}, []string{"  (make smoke) and log output in the story file."}), false},
		{"in a block", siteDev, place(5, []string{"- {own_paths}", "- more"}, []string{"- src"}), true},
		{"after a block", siteDev, place(9, []string{"r1"}, []string{"mine"}), false},
	} {
		if got := classifySiteFilled(c.core, []byte(from+siteTree()[c.core]), []byte(siteTree()[c.core]), c.blocks); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	// The release changed what the value writes over: the project's line stays as it is.
	more := strings.NewReplacer("{smoke_command}", "{smoke_command} --all")
	if !classifySiteFilled(siteImpl, nil, []byte(more.Replace(siteImplText)), place(3, []string{more.Replace(smoke)}, []string{strings.Replace(smoke, "{smoke_command}", "make smoke", 1)})) {
		t.Error("a value that takes in more than the token is not taken")
	}
	if classifySiteFilled(siteDeploy, nil, []byte("no site\n"), nil) {
		t.Error("a release's copy without its sites is taken")
	}
}
