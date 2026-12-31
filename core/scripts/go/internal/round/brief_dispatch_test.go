package round

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func tBriefDispatchArgs(out string) []string {
	return []string{"--role", "reviewer", "--step", "review-1", "--deliverable", "out/r.md", "--mark-step", "review",
		"--field", "task=Do it: now", "--out", out}
}

func TestBriefDispatchWritesTheLinesItsReadersRead(t *testing.T) {
	basetest.Beside(t)
	tBriefWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		out := tBriefRounds("d")
		if r := BriefDispatch(w, tBriefDispatchArgs(out)); r.Exit != 0 || r.Values[BriefValueBriefs] != "1" {
			t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
		}
		path := out + "/reviewer-review-1.md"
		if got := c.Stdout(); got != path+"\n" {
			t.Fatalf("printed %q, want %q", got, path+"\n")
		}
		want := "# Brief: reviewer, review-1\n\nDeliverable: out/r.md\n<lead engine>: " + tBriefEngine(w) + "\ntask: Do it: now\n\nWhen the deliverable is written, run `" +
			tBriefEngine(w) + "/go/ai-dlc round mark out/r.md review reviewer none findings=<n>` with <n> the number of findings in it (0 when none).\n"
		if got := tWaitRead(t, filepath.Join(w.Root, path)); got != want {
			t.Errorf("brief:\n%s\nwant:\n%s", got, want)
		}
		text, ok, _ := record.BriefExpand(w, "role: reviewer\nBrief: "+path+"\n")
		if d, found := record.BriefDeliverable(text); !ok || !found || d != "out/r.md" {
			t.Errorf("the brief reads as %q (read %v, found %v)", d, ok, found)
		}
	})
}

func TestBriefDispatchClosesEachKindOfDeliverableItsOwnWay(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	out := tBriefRounds("d")
	run := func(args ...string) string {
		t.Helper()
		before := len(c.Stdout())
		if r := BriefDispatch(w, append(args, "--out", out)); r.Exit != 0 {
			t.Fatalf("%v: exit %d: %s", args, r.Exit, c.Stderr())
		}
		return tWaitRead(t, filepath.Join(w.Root, strings.TrimSuffix(c.Stdout()[before:], "\n")))
	}
	// A JSON deliverable is closed by no mark.
	if got := run("--role", "planner", "--step", "plan", "--deliverable", "out/p.json", "--mark-step", "plan"); got != "# Brief: planner, plan\n\nDeliverable: out/p.json\n<lead engine>: "+tBriefEngine(w)+"\n" {
		t.Errorf("a JSON deliverable's brief: %q", got)
	}
	// A remediator's serial repair record is closed by the repair mark, with its pass.
	rec := "stories/stories-repair-p3.md"
	if got := run("--role", "remediator", "--step", "stories-p3", "--deliverable", rec, "--mark-step", "repair"); !strings.HasSuffix(got, "\nWhen the deliverable is written, run `"+tBriefEngine(w)+"/go/ai-dlc round mark --repair "+rec+" 3` as your last act.\n") {
		t.Errorf("a repair record's brief: %q", got)
	}
	// Another role with the same deliverable gets the plain mark.
	if got := run("--role", "writer", "--step", "stories-p3", "--deliverable", rec, "--mark-step", "repair"); !strings.Contains(got, "`"+tBriefEngine(w)+"/go/ai-dlc round mark "+rec+" repair writer none findings=<n>`") {
		t.Errorf("another role's brief: %q", got)
	}
	// A shard and a plan each get their line, in that order, before the fields.
	got := run("--role", "adversary", "--step", "prd-p1", "--shard", "2/5 intro", "--deliverable", "out/a.md", "--mark-step", "convergence", "--plan", "out/plan.md", "--field", "k=v")
	if want := "# Brief: adversary, prd-p1, shard 2/5 intro\n\nDeliverable: out/a.md\nshard: 2/5 intro\ngate-plan: out/plan.md\n<lead engine>: " + tBriefEngine(w) + "\nk: v\n\n"; !strings.HasPrefix(got, want) {
		t.Errorf("a sharded brief: %q, want it to open with %q", got, want)
	}
	// Two shards of one role and step are two files.
	run("--role", "adversary", "--step", "prd-p1", "--shard", "1/2 One", "--deliverable", "out/a.md", "--mark-step", "x")
	run("--role", "adversary", "--step", "prd-p1", "--shard", "2/2 One: more", "--deliverable", "out/a.md", "--mark-step", "x")
	run("--role", "adversary", "--step", "prd-p1", "--shard", "2/2 One; more", "--deliverable", tBriefShards("3-code-review-0123456789ab")+"/2.md", "--mark-step", "x")
	paths := strings.Split(strings.TrimSuffix(c.Stdout(), "\n"), "\n")
	seen := map[string]bool{}
	for _, p := range paths[len(paths)-3:] {
		if seen[p] || strings.Contains(p[len(out)+1:], "/") {
			t.Errorf("the shards' briefs are %v: one file twice, or a name with a slash", paths[len(paths)-3:])
		}
		seen[p] = true
	}
}

func TestBriefDispatchRefusesBeforeItWrites(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	out := tBriefRounds("d")
	args := tBriefDispatchArgs(out)
	rows := []struct {
		name string
		args []string
		exit int
		word string
	}{
		{"an empty deliverable", tBriefSet(args, "--deliverable", ""), 1, BriefRefusedDeliverable},
		{"a deliverable of two words", tBriefSet(args, "--deliverable", "out/a b.md"), 1, BriefRefusedDeliverable},
		{"a deliverable with a no-break space", tBriefSet(args, "--deliverable", "out/a\u00a0b.md"), 1, BriefRefusedDeliverable},
		{"a deliverable with a line separator", tBriefSet(args, "--deliverable", "out/a\u2028b.md"), 1, BriefRefusedDeliverable},
		{"a deliverable with a lone no-break byte", tBriefSet(args, "--deliverable", "out/a\xa0b.md"), 1, BriefRefusedDeliverable},
		{"a deliverable that is not UTF-8 text", tBriefSet(args, "--deliverable", "out/\xc3\xa0\xff.md"), 1, BriefRefusedDeliverable},
		{"a plan that is not UTF-8 text", append(args, "--plan", "out/a\xa0b.md"), 2, ""},
		{"a deliverable with a backtick", tBriefSet(args, "--deliverable", "out/`a`.md"), 1, BriefRefusedDeliverable},
		{"a deliverable that is no path", tBriefSet(args, "--deliverable", "report"), 1, BriefRefusedDeliverable},
		{"a deliverable its reader cuts short", tBriefSet(args, "--deliverable", "out/a.md)"), 1, BriefRefusedDeliverable},
		{"a field with no key", tBriefSet(args, "--field", "=v"), 1, BriefRefusedField},
		{"a field with no value sign", tBriefSet(args, "--field", "task"), 1, BriefRefusedField},
		{"a field of two lines", tBriefSet(args, "--field", "task=a\nDeliverable: other/x.md"), 1, BriefRefusedField},
		{"a field with a carriage return", tBriefSet(args, "--field", "task=a\rb"), 1, BriefRefusedField},
		{"a field key with a colon", tBriefSet(args, "--field", "a:b=v"), 1, BriefRefusedField},
		{"a field that writes the shard line", tBriefSet(args, "--field", "shard=1/2 x"), 1, BriefRefusedField},
		{"a field that writes the engine line", tBriefSet(args, "--field", "_<lead engine>_=/w/scripts/ai-dlc"), 1, BriefRefusedField},
		{"the same in capitals", tBriefSet(args, "--field", "Deliverable=x/y.md"), 1, BriefRefusedField},
		{"the same with marks around it", tBriefSet(args, "--field", "_gate-plan*=x"), 1, BriefRefusedField},
		{"the same with a no-break space after it", tBriefSet(args, "--field", "shard\u00a0=x"), 1, BriefRefusedField},
		{"a shard with a tab", append(args, "--shard", "1/2 a\tb"), 1, BriefRefusedShard},
		{"a shard whose number is none", append(args, "--shard", "x/2 a:b"), 1, BriefRefusedShard},
		{"a shard key with shell syntax", append(args, "--shard", "1/2 a;b"), 1, BriefRefusedShard},
		{"an out directory outside the area", tBriefSet(args, "--out", "elsewhere/d"), 1, BriefRefusedArea},
		{"an out directory that leaves by dots", tBriefSet(args, "--out", out+"/../../../../x"), 1, BriefRefusedArea},
		{"a brief over the limit", tBriefSet(args, "--field", "task="+strings.Repeat("x", record.BriefLimit)), 1, BriefRefusedSize},
		{"no role", tBriefSet(args, "--role", ""), 2, ""},
		{"a role with shell syntax", tBriefSet(args, "--role", "a;b"), 2, ""},
		{"a role with a slash", tBriefSet(args, "--role", "a/b"), 2, ""},
		{"no mark step", tBriefSet(args, "--mark-step", ""), 2, ""},
		{"a plan of two words", append(args, "--plan", "a b"), 2, ""},
		{"no out directory", tBriefSet(args, "--out", ""), 2, ""},
		{"a flag it does not take", append(args, "--round", "x"), 2, ""},
	}
	before := tWaitTree(t, w)
	for _, row := range rows {
		tBriefRefused(t, row.name, BriefDispatch(w, row.args), row.exit, row.word)
		tWaitSameTree(t, row.name, before, tWaitTree(t, w))
	}
	if c.Stdout() != "" {
		t.Errorf("a refused run printed:\n%s", c.Stdout())
	}
}

func TestBriefSingleWritesOneDispatchBrief(t *testing.T) {
	tBriefWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		tBriefCurrent(t, false)
		_, out := tBriefFiles(t, w)
		tWaitPut(t, w, "in/single.txt", "x/1.md#F-1\n\nx/cross.md#F-2\n")
		tWaitPut(t, w, "spec/SPEC.md", "# S\n")
		tWaitPut(t, w, "spec/"+record.JoinMemlogName, "- (decision) x\n")
		tWaitPut(t, w, "spec/prd.md", "# P\n")
		rec := "stories/stories-repair-p2.md"
		args := []string{"--sprint", tBriefSprint, "--artifact", "stories", "--pass", "2", "--deliverable", rec, "--findings", "in/single.txt",
			"--subject", "spec/SPEC.md", "--subject", "spec/prd.md", "--out-dir", out}
		if r := BriefSingle(w, args); r.Exit != 0 || r.Values[BriefValueBriefs] != "1" {
			t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
		}
		printed := c.Stdout()
		head := tBriefContract("remediator") + "role: remediator\nBrief: "
		tail := "\nRead that brief file whole and follow it.\n\n"
		if !strings.HasPrefix(printed, head) || !strings.HasSuffix(printed, tail) {
			t.Fatalf("printed:\n%s", printed)
		}
		path := printed[len(head) : len(printed)-len(tail)]
		if !strings.HasPrefix(path, out+"/") || strings.Contains(path[len(out)+1:], "/") {
			t.Fatalf("the brief %q is not a file of %s", path, out)
		}
		brief := tWaitRead(t, filepath.Join(w.Root, path))
		role := tBriefRoleFile("remediator")
		for _, want := range []string{
			"\n\nDeliverable: " + rec + "\nshard: none (serial-document)\n<lead engine>: " + tBriefEngine(w) + "\nrole: remediator\ntask: You are the single remediator of the AI/DLC stories repair (sprint 7, pass 2). FIRST action: Read " + role + " (whole file, " + tBriefChunks + "; when a chunk is refused for size, halve its limit) and follow it exactly.\nsubject: spec/SPEC.md, spec/prd.md\nfindings: x/1.md#F-1; x/cross.md#F-2 (apply ALL; ",
			"\nrender: Render before you mark: a finding whose fix lies in `spec/SPEC.md` is repaired by appending a `(decision)` entry to `spec/" + record.JoinMemlogName + "`, never by an Edit to SPEC.md.",
			", both BEFORE your " + WaitMarkRepairVerb + "; the lead dispatches no render agent;",
			"\ncap: A change you make to a `prd.md` FR that cites `(CAP-<m>)` and alters what that CAP states, and that was not itself made to match a CAP change, is owed to the SPEC too: `SPEC.md` is a subject of this repair,",
			"\nedit: Edit the subject with Write or Edit, never Bash. Write your repair record to the deliverable path.\n\nWhen the deliverable is written, run `" + tBriefEngine(w) + "/go/ai-dlc round mark --repair " + rec + " 2` as your last act.\n",
		} {
			if !strings.Contains(brief, want) {
				t.Errorf("the brief does not hold %q:\n%s", want, brief)
			}
		}
		text, ok, _ := record.BriefExpand(w, printed)
		if d, found := record.BriefDeliverable(text); !ok || !found || d != rec {
			t.Errorf("the brief reads as %q (read %v, found %v)", d, ok, found)
		}
	})
}

func TestBriefSingleRefusesBeforeItWrites(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	tWaitPut(t, w, "in/single.txt", "x/1.md#F-1\n")
	tWaitPut(t, w, "in/empty.txt", "")
	args := []string{"--sprint", tBriefSprint, "--artifact", "stories", "--pass", "2", "--deliverable", "stories/stories-repair-p2.md",
		"--findings", "in/single.txt", "--subject", "stories/a.md", "--out-dir", out}
	rows := []struct {
		name string
		args []string
		exit int
		word string
	}{
		{"a shard part", tBriefSet(args, "--deliverable", tBriefShards("stories-repair-p2")+"/stories-repair-p2.md"), 1, BriefRefusedDeliverable},
		{"a record of another pass", tBriefSet(args, "--deliverable", "stories/stories-repair-p3.md"), 1, BriefRefusedDeliverable},
		{"a record with a blank in it", tBriefSet(args, "--deliverable", "my stories/stories-repair-p2.md"), 1, BriefRefusedDeliverable},
		{"an out directory outside the area", tBriefSet(args, "--out-dir", "elsewhere"), 1, BriefRefusedArea},
		{"no finding", tBriefSet(args, "--findings", "in/empty.txt"), 2, ""},
		{"no findings file", tBriefSet(args, "--findings", "in/absent.txt"), 2, ""},
		{"a pass that is no number", tBriefSet(args, "--pass", "two"), 2, ""},
		{"no subject", args[:len(args)-4], 2, ""},
	}
	before := tWaitTree(t, w)
	for _, row := range rows {
		tBriefRefused(t, row.name, BriefSingle(w, row.args), row.exit, row.word)
		tWaitSameTree(t, row.name, before, tWaitTree(t, w))
	}
	if c.Stdout() != "" {
		t.Errorf("a refused run printed:\n%s", c.Stdout())
	}
}

func tBriefPartyArgs(out string) []string {
	return []string{"--axis", "files", "--sprint", tBriefSprint, "--step", "stories-party", "--seats", "pm qa", "--map", "in/map.tsv",
		"--out-dir", out, "--cited-paths", "in/cited.txt", "--since", "E1", "--subject-dir", "stories"}
}

func TestBriefPartyWritesACrossAndAPartMemberForEachSeat(t *testing.T) {
	tBriefWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		asked := tBriefCurrent(t, false)
		_, out := tBriefFiles(t, w)
		tWaitPut(t, w, "in/cited.txt", "SUFFIX a b\n")
		if r := BriefParty(w, tBriefPartyArgs(out)); r.Exit != 0 || r.Values[BriefValueBriefs] != "6" {
			t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
		}
		if strings.Join(*asked, "|") != "--check --role pm|--check --role qa" {
			t.Errorf("the definitions were asked for as %q, want once a seat", *asked)
		}
		seats := record.OutputName + "/" + "party-" + "mode" + "/s" + tBriefSprint + "/stories-party-"
		edit := "\n\nYou edit nothing: not the subject and not any other file; your one write is your deliverable, with Write or Edit, never Bash. Every finding in it opens a `##` heading whose first token is the finding's id (`## F-1 (major) sections: 2`), carrying one `sections:` line citing the map ordinals it rests on"
		rest := ". Ids collide across seats, so a finding is named by your file and its id together. That `##` form is the seat grammar; never write a finding as a `### ` heading." +
			"\n\nThe subject's cited paths, resolved. A path the subject cites that has no line below resolves as cited; a `SUFFIX <cited> <path>` line names the path to read in its place; an `AMBIGUOUS` path is listed with `git ls-files` before it is read; an `ABSENT` path does not exist and is not read.\nSUFFIX a b" +
			"\n\nWrite your deliverable EARLY: Write its header first (a title line naming the step, your seat and your part), then append each finding as soon as it is verified. When you have finished, and only then, close it with ONE Bash call, `"
		closing := "`, where <n> is the number of `##` findings in the file (0 when it carries none). Never write its closing line yourself and never edit the file after that call.\n"
		first := func(seat string) string {
			return "You are the " + seat + " seat of the AI/DLC party round of step stories-party (sprint 7, files axis). FIRST read your full role contract: " + tBriefRoleFile(seat) + " (whole file, in " + tBriefRead + ") and follow it.\n\n"
		}
		wantX := first("pm") + "Deliverable: " + seats + "pm-cross.md\nshard: cross/2 g1/1 1,2\nrole: pm\n<lead engine>: " + tBriefEngine(w) + "\n\nYou are this seat's ONE cross agent: you read the WHOLE subject.\n" +
			"Subject: EVERY story file under stories (the whole map below). Read them all (in " + tBriefRead + "). Raise cross-part defects only: every finding cites two or more of the map ordinals (1,2) on its `sections:` line.\nThe map (2 parts):\n1\ta.md\n2\tb.md" +
			edit + rest + tByEngine(tBriefEngine(w), WaitMarkVerb, seats+"pm-cross.md", "stories-party", "pm", "cross", "findings=<n>") + closing
		if got := tWaitRead(t, filepath.Join(w.Root, out, "pm-cross.brief")); got != wantX {
			t.Errorf("pm-cross.brief:\n%s\nwant:\n%s", got, wantX)
		}
		want2 := first("qa") + "Deliverable: " + seats + "qa-2.md\nshard: 2/2 b.md\nrole: qa\n<lead engine>: " + tBriefEngine(w) + "\n\nSubject: ONE story file, stories/b.md. Read it fully (in " + tBriefRead + ")." +
			edit + ", your own ordinal (2) among them" + rest + tByEngine(tBriefEngine(w), WaitMarkVerb, seats+"qa-2.md", "stories-party", "qa", "2", "findings=<n>") + closing
		if got := tWaitRead(t, filepath.Join(w.Root, out, "qa-2.brief")); got != want2 {
			t.Errorf("qa-2.brief:\n%s\nwant:\n%s", got, want2)
		}
		order := []string{"pm-cross", "qa-cross", "pm-1", "pm-2", "qa-1", "qa-2"}
		members, prompts := "", ""
		words := []string{"--complete", "--since", "E1"}
		for _, m := range order {
			seat, _, _ := strings.Cut(m, "-")
			members += seat + "\t" + out + "/" + m + ".brief\t" + seats + m + ".md\n"
			prompts += tBriefContract(seat) + "role: " + seat + "\nBrief: " + out + "/" + m + ".brief\n\n"
			words = append(words, seats+m+".md")
		}
		join := WaitCommand(WaitVerb, words...)
		if got := tWaitRead(t, filepath.Join(w.Root, out, "members.tsv")); got != members {
			t.Errorf("members.tsv:\n%s\nwant:\n%s", got, members)
		}
		if got := tWaitRead(t, filepath.Join(w.Root, out, "join.cmd")); got != join+"\n" {
			t.Errorf("join.cmd %q, want %q", got, join+"\n")
		}
		wantOut := BriefPartyVerb + ": wrote 6 party brief(s), members.tsv and join.cmd under " + out + "\njoin: " + join + "\ndispatch prompts, one per member in members.tsv order:\n" + prompts
		if got := c.Stdout(); got != wantOut {
			t.Errorf("printed:\n%s\nwant:\n%s", got, wantOut)
		}
	})
}

func TestBriefPartyRefusesBeforeItWrites(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	tWaitPut(t, w, "in/cited.txt", "SUFFIX a b\n")
	tWaitPut(t, w, "in/empty.txt", "")
	tWaitPut(t, w, "in/big.txt", strings.Repeat("x", record.BriefLimit)+"\n")
	tWaitPut(t, w, "in/gap.tsv", "1\ta.md\n3\tb.md\n")
	tWaitPut(t, w, "in/blank.tsv", "1\t \t\n")
	tWaitPut(t, w, "in/twice.tsv", "1\ta.md\n01\tb.md\n")
	args := tBriefPartyArgs(out)
	rows := []struct {
		name string
		args []string
		exit int
		word string
	}{
		{"a map with a gap", tBriefSet(args, "--map", "in/gap.tsv"), 1, BriefRefusedMap},
		{"a map with one number twice", tBriefSet(args, "--map", "in/twice.tsv"), 1, BriefRefusedMap},
		{"a map row with an empty field", tBriefSet(args, "--map", "in/blank.tsv"), 1, BriefRefusedMapRow},
		{"an out directory outside the area", tBriefSet(args, "--out-dir", "elsewhere"), 1, BriefRefusedArea},
		{"a brief over the limit", tBriefSet(args, "--cited-paths", "in/big.txt"), 1, BriefRefusedSize},
		{"a seat twice", tBriefSet(args, "--seats", "pm pm"), 2, ""},
		{"a seat with a capital", tBriefSet(args, "--seats", "Pm"), 2, ""},
		{"a seat that opens with a hyphen", tBriefSet(args, "--seats", "pm -qa"), 2, ""},
		{"seats cut by a tab", tBriefSet(args, "--seats", "pm\tqa"), 2, ""},
		{"no seat", tBriefSet(args, "--seats", "  "), 2, ""},
		{"a step with a capital", tBriefSet(args, "--step", "Stories"), 2, ""},
		{"a since that reads as a flag", tBriefSet(args, "--since", "-1"), 2, ""},
		{"a since of two words", tBriefSet(args, "--since", "a b"), 2, ""},
		{"no cited paths", tBriefSet(args, "--cited-paths", "in/empty.txt"), 2, ""},
		{"a focus that is no file", append(args, "--focus", "in/absent.txt"), 2, ""},
	}
	before := tWaitTree(t, w)
	for _, row := range rows {
		tBriefRefused(t, row.name, BriefParty(w, row.args), row.exit, row.word)
		tWaitSameTree(t, row.name, before, tWaitTree(t, w))
	}
	if c.Stdout() != "" {
		t.Errorf("a refused run printed:\n%s", c.Stdout())
	}
}

func TestBriefReplacedRowsOfD5(t *testing.T) {
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if strings.HasPrefix(n, "round brief ") {
			mine[n] = true
		}
	}
	if len(mine) != 6 {
		t.Fatalf("this unit registers %d verbs, want six: %v", len(mine), mine)
	}
	// Written here and not taken from the verb constants: a row naming another form's verb fails.
	want := map[string]string{
		"--round review":             "round brief adversary --round review",
		"--round elicitation":        "round brief adversary --round elicitation",
		"--round repair":             "round brief repair",
		"--round repair --plan-file": "round brief cross",
		"--round repair-single":      "round brief single",
		"--round party":              "round brief party",
	}
	rows, named := 0, map[string]bool{}
	for _, old := range []string{briefReplacedRounds(), briefReplacedDispatch()} {
		for _, r := range base.Replaced(old) {
			rows++
			if r.Form == "--help" && old == briefReplacedRounds() {
				if r.Verb != "" || r.Note == "" {
					t.Errorf("the help row names %q with note %q", r.Verb, r.Note)
				}
				continue
			}
			wantVerb := want[r.Form]
			if old == briefReplacedDispatch() {
				wantVerb = "round brief dispatch"
				if r.Form != "" {
					t.Errorf("the dispatch brief's row has the form %q", r.Form)
				}
			}
			verb, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
			if !ok || wantVerb == "" || verb != wantVerb {
				t.Errorf("row %q of %s names %q, want %q", r.Form, old, r.Verb, "ai-dlc "+wantVerb)
			}
			registered := ""
			for n := range mine {
				if verb == n || strings.HasPrefix(verb, n+" ") {
					registered = n
				}
			}
			if registered == "" {
				t.Errorf("row %q names %q, which is no verb this unit registers", r.Form, r.Verb)
			}
			named[registered] = true
		}
	}
	if rows != len(want)+2 {
		t.Errorf("%d rows, want %d", rows, len(want)+2)
	}
	for v := range mine {
		if !named[v] {
			t.Errorf("verb %q is registered and no row names it", v)
		}
	}
}

// The engine line carries the path as a shell reads it back, so it can be pasted before a verb.
func TestBriefEngineLineIsAShellWord(t *testing.T) {
	const engine, line = "/r x/scripts/ai-dlc", "\n<lead engine>: '/r x/scripts/ai-dlc'\n"
	got, no := briefDispatchDecide(briefDispatchAsk{Role: "dev", Step: "build", Deliverable: "out/r.md", MarkStep: "build", Engine: engine})
	if no != nil || !strings.Contains(got.Text, line) {
		t.Errorf("dispatch brief (%v): %q", no, got.Text)
	}
	_, texts, no := briefRepBriefs(briefRepIn{Axis: briefAxisFiles, ShardDir: "rd", Step: "stories", RoleName: "remediator", SubjectDir: "stories", K: 1,
		Engine: engine, Parts: []briefRepPart{{Ordinal: "1", Key: "a.md", Find: "f"}}})
	if no != nil || len(texts) != 1 || !strings.Contains(texts[0], line) {
		t.Errorf("repair brief (%v): %q", no, texts)
	}
	members, no := briefPartyBriefs(briefPartyIn{Axis: briefAxisFiles, Sprint: "7", Step: "stories-party", Seats: []string{"pm"}, Bound: map[string]bool{},
		Rows: []briefMapRow{{F: []string{"1", "a.md"}}}, SubjectDir: "stories", SeatDir: "d", Engine: engine})
	if no != nil || len(members) != 2 || !strings.Contains(members[0].Text, "\nrole: pm"+line) ||
		!strings.Contains(members[0].Text, "`'/r x/scripts/ai-dlc'/go/ai-dlc round mark d/stories-party-pm-cross.md ") {
		t.Errorf("party brief (%v): %+v", no, members)
	}
}
