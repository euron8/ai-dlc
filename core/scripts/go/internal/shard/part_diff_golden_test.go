package shard

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// partDiffCase is one question asked of the seeded repository. The answer the shell gave to the same words is in
// testdata/part_diff/<name>.txt, recorded once by hand; nothing here starts a shell. In an argument @x@ is the
// sha of branch x and @WT@ the worktree. In a recorded answer @WT@ stands for the worktree and @SH@ for the
// ending of a shell file's name.
type partDiffCase struct {
	name string
	args []string // the mode first, as the shell takes it
	exit int      // of `part diff map`; the four routing questions have no exit
	env  string   // AI_DLC_REVIEW_SHARD_MIN_FILES
	dir  string   // GIT_DIR of the caller
}

// partDiffRuled is the cases whose expected answer is NOT the shell's: it was changed by hand, by ruling, after
// the recording. Each says what the shell answers. The answers that differ under a git setting, in a directory
// below the worktree's top, for a name in decomposed form or through a link are asked for in
// part_diff_paths_test.go; no recorded case has such an input.
var partDiffRuled = map[string]string{
	"map-inherited-git-dir": "the shell does not ask what GIT_DIR names and answers that the frozen sha names no commit",
	"gate1-rerun-quoted":    "the shell reads no line of a path git quotes and answers GATE1-SKIP (rd:357-368)",
	"route-twoclass":        "the shell answers FULL too, saying the class is `?`, not one of the routed ones (rd:271)",
	"narrow-twoclass":       "the shell answers FULL too, saying the class is `?`, not one it can place (rd:303)",
	"narrow-twofiles":       "the shell answers FULL too, saying the finding has more than one Files: line (rd:297)",
}

// partDiffByValues is the cases that ask the two functions a map is decided by, not the whole verb: what tells them
// apart is values alone. Among the other cases a whole run of the verb stays for a map, for a SERIAL and for a refusal.
// Two SERIAL reasons have none, sharding switched off and at most one counted file: they leave PartDiffMap by the same
// return as the threshold, and TestPartDiffThreshold holds their text.
var partDiffByValues = []string{
	"map-default", "map-2", "map-3", "map-9", "map-64", "map-even", "map-numbers", "map-numbers-9",
	"map-serial-one-counted", "map-serial-none-counted", "map-serial-off", "map-serial-nothing", "map-serial-leading",
	"map-environment", "map-environment-off", "map-environment-high", "map-environment-loses",
}

func partDiffMapCase(name string, exit int, from, to string, more ...string) partDiffCase {
	return partDiffCase{name: name, exit: exit, args: append([]string{"--map", "@WT@", "@" + from + "@", "@" + to + "@"}, more...)}
}

func partDiffAskCase(mode, name string, args ...string) partDiffCase {
	return partDiffCase{name: strings.TrimPrefix(mode, "--") + "-" + name, args: append([]string{mode, "@WT@"}, args...)}
}

func partDiffCases() []partDiffCase {
	const zero = "0123456789012345678901234567890123456789"
	cs := []partDiffCase{
		partDiffMapCase("map-default", 0, "c0", "big"),
		partDiffMapCase("map-2", 0, "c0", "big", "--max-parts", "2"),
		partDiffMapCase("map-3", 0, "c0", "big", "--max-parts", "3"),
		partDiffMapCase("map-9", 0, "c0", "big", "--max-parts", "09"),
		partDiffMapCase("map-64", 0, "c0", "big", "--max-parts", "64"),
		partDiffMapCase("map-even", 0, "c0", "even", "--min-files", "1", "--max-parts", "3"),
		partDiffMapCase("map-numbers", 0, "c0", "numbers", "--min-files", "1", "--max-parts", "2"),
		partDiffMapCase("map-numbers-9", 0, "c0", "numbers", "--max-parts", "9"),
		{name: "map-commit-ish", args: []string{"--map", "run/link", "c0", "@big@", "--min-files", "012", "--shard-dir", "run/link/run/sd/link"}},
		partDiffMapCase("map-manifest", 0, "c0", "big", "--shard-dir", "run/sd/one"),
		partDiffMapCase("map-manifest-again", 0, "c0", "big", "--shard-dir", "run/sd/one"),
		partDiffMapCase("map-manifest-other", 1, "c0", "big", "--shard-dir", "run/sd/one", "--max-parts", "3"),
		partDiffMapCase("map-captures", 0, "c0", "big", "--exclude-captures", "run/cap2", "--shard-dir", "run/sd/cap"),
		partDiffMapCase("map-captures-empty", 0, "c0", "big", "--exclude-captures", "run/empty"),
		partDiffMapCase("map-serial", 0, "c0", "big", "--min-files", "50", "--shard-dir", "run/sd/serial"),
		partDiffMapCase("map-serial-captures", 0, "c0", "big", "--min-files", "23", "--exclude-captures", "run/cap2"),
		partDiffMapCase("map-serial-one-counted", 0, "c0", "small", "--min-files", "1", "--exclude-captures", "run/capone"),
		partDiffMapCase("map-serial-none-counted", 0, "c0", "small", "--min-files", "1", "--exclude-captures", "run/capall"),
		partDiffMapCase("map-serial-off", 0, "c0", "big", "--min-files", "0"),
		partDiffMapCase("map-serial-one-group", 0, "c0", "side", "--min-files", "1"),
		partDiffMapCase("map-serial-nothing", 0, "big", "big"),
		partDiffMapCase("map-serial-two-blanks", 0, "c0", "wide", "--min-files", "1", "--max-parts", "9", "--shard-dir", "run/sd/wide"),
		partDiffMapCase("map-serial-trailing", 0, "c0", "trail", "--min-files", "1"),
		partDiffMapCase("map-serial-leading", 0, "c0", "lead", "--min-files", "1"),
		partDiffMapCase("map-refused-quoted", 1, "c0", "quoted", "--shard-dir", "run/sd/quoted"),
		partDiffMapCase("map-refused-diverged", 1, "side", "big", "--shard-dir", "run/sd/side"),
		partDiffMapCase("map-refused-captures", 2, "c0", "big", "--exclude-captures", "run/absent"),
		partDiffMapCase("map-refused-threshold", 2, "c0", "big", "--min-files", "8x"),
		partDiffMapCase("map-refused-threshold-empty", 2, "c0", "big", "--min-files", ""),
		partDiffMapCase("map-refused-threshold-long", 2, "c0", "big", "--min-files", "0000000008"),
		partDiffMapCase("map-refused-parts", 2, "c0", "big", "--max-parts", "-2"),
		partDiffMapCase("map-refused-parts-one", 2, "c0", "big", "--max-parts", "1"),
		partDiffMapCase("map-refused-parts-65", 2, "c0", "big", "--max-parts", "65"),
		partDiffMapCase("map-refused-parts-long", 2, "c0", "big", "--max-parts", "1234567890"),
		partDiffMapCase("map-refused-flag", 2, "c0", "big", "--wide"),
		partDiffMapCase("map-refused-value", 2, "c0", "big", "--shard-dir"),
		partDiffMapCase("map-refused-extra", 2, "c0", "big", "more"),
		{name: "map-refused-branch", exit: 2, args: []string{"--map", "@WT@", "@c0@", "big"}},
		{name: "map-refused-short", exit: 2, args: []string{"--map", "@WT@", "@c0@", "@big:12@"}},
		{name: "map-refused-no-commit", exit: 2, args: []string{"--map", "@WT@", "@c0@", zero}},
		{name: "map-refused-no-base", exit: 2, args: []string{"--map", "@WT@", "nobranch", "@big@"}},
		{name: "map-refused-no-dir", exit: 2, args: []string{"--map", "run/absent", "@c0@", "@big@"}},
		{name: "map-refused-no-repo", exit: 2, args: []string{"--map", "/", "@c0@", "@big@"}},
		{name: "map-inherited-git-dir", exit: 2, dir: "@WT@/other.git", args: []string{"--map", "@WT@", "@c0@", "@big@"}},
		{name: "map-environment", exit: 0, env: "3", args: []string{"--map", "@WT@", "@c0@", "@small@"}},
		{name: "map-environment-off", exit: 0, env: "0", args: []string{"--map", "@WT@", "@c0@", "@big@"}},
		{name: "map-environment-high", exit: 0, env: "99", args: []string{"--map", "@WT@", "@c0@", "@big@"}},
		{name: "map-environment-loses", exit: 0, env: "99", args: []string{"--map", "@WT@", "@c0@", "@big@", "--min-files", "2"}},
		{name: "map-environment-word", exit: 2, env: "many", args: []string{"--map", "@WT@", "@c0@", "@big@"}},

		partDiffMapCase("map-narrow", 0, "big", "rework", "--min-files", "1", "--narrow-from", "run/code.md", "--shard-dir", "run/sd/narrow"),
		partDiffMapCase("map-narrow-captures", 0, "big", "rework", "--min-files", "1", "--narrow-from", "run/code.md", "--exclude-captures", "run/capgold"),
		partDiffMapCase("map-narrow-link", 0, "big", "rework", "--min-files", "1", "--narrow-from", "run/link/run/code.md", "--shard-dir", "run/sd/nlink"),
		partDiffMapCase("map-narrow-serial", 0, "big", "rework", "--min-files", "9", "--narrow-from", "run/code.md"),
		partDiffMapCase("map-narrow-one", 0, "big", "rework", "--min-files", "1", "--narrow-from", "run/onecode.md"),
		partDiffMapCase("map-narrow-too-wide", 1, "big", "rework", "--min-files", "1", "--max-parts", "2", "--narrow-from", "run/code.md", "--shard-dir", "run/sd/wider"),
		partDiffMapCase("map-narrow-not", 1, "big", "rework", "--min-files", "1", "--narrow-from", "run/evidence.md", "--shard-dir", "run/sd/not"),
		partDiffMapCase("map-narrow-base", 1, "c0", "rework", "--narrow-from", "run/code.md"),
		partDiffMapCase("map-narrow-absent", 2, "big", "rework", "--min-files", "1", "--narrow-from", "run/absent"),
	}
	for _, prior := range []string{"evidence", "code", "noclass", "twoclass", "unknown", "none", "replay", "red", "nosha", "twosha", "blanksha", "wordsha", "shortsha", "lostsha", "sidesha", "absent"} {
		cs = append(cs, partDiffAskCase("--route", prior, "run/"+prior+".md", "@records@"))
	}
	cs = append(cs,
		partDiffAskCase("--route", "changed-code", "run/evidence.md", "@rework@"),
		partDiffAskCase("--route", "changed-golden", "run/evidence.md", "@golden@"),
		partDiffAskCase("--route", "cited-golden", "run/evidence.md", "@golden@", "--exclude-captures", "run/capgold"),
		partDiffAskCase("--route", "nothing", "run/evidence.md", "@big@"),
		partDiffAskCase("--route", "bad-sha", "run/evidence.md", "big"),
		partDiffAskCase("--route", "no-commit", "run/evidence.md", zero),
		partDiffAskCase("--route", "no-captures", "run/evidence.md", "@records@", "--exclude-captures", "run/absent"),
		partDiffCase{name: "route-no-dir", args: []string{"--route", "run/absent", "run/evidence.md", "@records@"}},
	)
	for _, prior := range []string{"evidence", "code", "allcode", "onecode", "other", "nofiles", "twofiles", "noclass", "twoclass", "unknown"} {
		cs = append(cs, partDiffAskCase("--narrow", prior, "run/"+prior+".md", "@rework@"))
	}
	cs = append(cs, partDiffAskCase("--narrow", "captures", "run/code.md", "@rework@", "--exclude-captures", "run/capgold"))
	for _, to := range []string{"big", "comments", "value", "argument", "jscode", "plain", "binary", "addtest", "deleted", "records", "golden", "rework", "side"} {
		cs = append(cs, partDiffAskCase("--gate1-rerun", to, "@big@", "@"+to+"@"))
	}
	cs = append(cs,
		partDiffAskCase("--gate1-rerun", "cited", "@big@", "@golden@", "--exclude-captures", "run/capgold"),
		partDiffAskCase("--gate1-rerun", "quoted", "@quoted@", "@quoted2@"),
		partDiffAskCase("--gate1-rerun", "no-base", "nobranch", "@big@"),
		partDiffAskCase("--gate1-rerun", "bad-sha", "@big@", "big"),
	)
	g3 := func(name, goSha, g3Sha, sha string, more ...string) {
		cs = append(cs, partDiffAskCase("--route-g3", name, append([]string{goSha, g3Sha, sha, "plan/story.md"}, more...)...))
	}
	g3("record", "@big@", "@big@", "@record@")
	g3("through", "@big@", "@record@", "@record2@")
	g3("subhead", "@big@", "@big@", "@subhead@")
	g3("accept", "@big@", "@big@", "@accept@")
	g3("tasks", "@big@", "@big@", "@tasks@")
	g3("nostory", "@big@", "@big@", "@nostory@")
	g3("code", "@big@", "@big@", "@comments@")
	g3("cited", "@big@", "@big@", "@golden@", "--exclude-captures", "run/capgold")
	g3("same", "@big@", "@record@", "@record@")
	g3("not-after", "@record@", "@big@", "@record2@")
	g3("not-before", "@big@", "@accept@", "@record@")
	g3("no-go", "nobranch", "@big@", "@record@")
	g3("no-g3", "@big@", "nobranch", "@record@")
	g3("no-sha", "@big@", "@big@", zero)
	g3("bad-sha", "@big@", "@big@", "record")
	g3("no-captures", "@big@", "@big@", "@record@", "--exclude-captures", "run/absent")
	return cs
}

// partDiffShardDir is the shard directory a case names; "" for none.
func (c partDiffCase) shardDir() string {
	for i, a := range c.args[:len(c.args)-1] {
		if a == "--shard-dir" {
			return c.args[i+1]
		}
	}
	return ""
}

// partDiffRecorded is one recorded answer.
type partDiffRecorded struct {
	exit             int
	out, err, record string // record: the manifest as the run left it; "" for none
}

func partDiffGolden(t *testing.T, r *partDiffRepo, name string) partDiffRecorded {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "part_diff", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ReplaceAll(strings.ReplaceAll(string(data), "@SH@", ".sh"), "@WT@", r.w.Root)
	var f [4]string
	for i, mark := range []string{"exit ", "--- out\n", "--- err\n", "--- manifest\n"} {
		_, rest, ok := strings.Cut(s, mark)
		if !ok {
			t.Fatalf("%s: no %q", name, mark)
		}
		f[i], s = rest, rest
		if i > 0 {
			f[i-1] = strings.TrimSuffix(f[i-1], mark+rest)
		}
	}
	exit, err := strconv.Atoi(strings.TrimSpace(f[0]))
	if err != nil {
		t.Fatal(err)
	}
	return partDiffRecorded{exit, f[1], f[2], f[3]}
}

// partDiffStub answers the findings question with the rows recorded for the prior of that name.
func partDiffStub(t *testing.T) {
	t.Helper()
	basetest.Stub(t, partRouteFindingsVerb, func(w base.World, args []string) base.Result {
		if len(args) != 2 || args[0] != "--classes" || !filepath.IsAbs(args[1]) {
			t.Errorf("asked %q", args)
			return base.Result{Exit: 2}
		}
		data, err := os.ReadFile(filepath.Join("testdata", "part_diff", "classes", strings.TrimSuffix(filepath.Base(args[1]), ".md")+".txt"))
		if err != nil {
			t.Error(err)
			return base.Result{Exit: 2}
		}
		return base.Result{Values: map[string]string{"classes": strings.TrimSuffix(string(data), "\n")}}
	})
}

// partDiffAsk asks one of the four routing questions with the shell's words.
func partDiffAsk(t *testing.T, w base.World, args []string) (word PartRouteWord, text string) {
	t.Helper()
	captures := ""
	if n := len(args); args[n-2] == "--exclude-captures" {
		captures, args = args[n-1], args[:n-2]
	}
	var a PartRouteAnswer
	switch args[0] {
	case "--route":
		a = PartRoute(w, args[1], args[2], args[3], captures)
	case "--narrow":
		n := PartNarrow(w, args[1], args[2], args[3], captures)
		a = n.PartRouteAnswer
		if n.Word == PartRouteNarrow {
			a.Line += "\n" + n.ResidueLine
		}
	case "--gate1-rerun":
		a = PartGate1Rerun(w, args[1], args[2], args[3], captures)
	case "--route-g3":
		a = PartRouteG3(w, args[1], args[2], args[3], args[4], args[5], captures)
	default:
		t.Fatalf("no question %q", args)
	}
	return a.Word, a.Line + "\n"
}

// partDiffShellExit is the exit the shell gives each word.
var partDiffShellExit = map[PartRouteWord]int{
	PartRouteRoute: 0, PartRouteNarrow: 0, PartRouteRerun: 0, PartRouteSkip: 0, PartRouteFull: 1, PartRouteRefused: 2}

// partDiffDecided is the answer to a case of partDiffByValues, given what git printed for its range.
func partDiffDecided(t *testing.T, w base.World, c partDiffCase, o PartDiffOptions, numstat []byte, roots []string) (got partDiffRecorded) {
	t.Helper()
	limits, fault := partDiffLimitsOf(o, c.env)
	if fault != "" {
		t.Fatal(fault)
	}
	var captures map[string]bool
	if o.CapturesSet {
		data, ok := partDiffRead(w, o.Captures)
		if !ok {
			t.Fatalf("no captures list %s", o.Captures)
		}
		captures = partDiffCaptures(data)
	}
	files, a, stopped := partDiffFiles(numstat, roots, limits, captures, o.CapturesSet)
	if !stopped {
		a.Rows, a.Serial = partDiffPartition(files, nil, limits.MaxParts)
	}
	switch {
	case a.Refused != "":
		return partDiffRecorded{exit: 2, err: a.Refused}
	case a.Serial != "":
		return partDiffRecorded{exit: 3, out: "SERIAL: " + a.Serial + "\n"}
	}
	for _, r := range a.Rows {
		got.out += r.Line() + "\n"
	}
	return got
}

func TestPartDiffRecordedAnswers(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	cases := partDiffCases()
	for name := range partDiffRuled {
		if !slices.ContainsFunc(cases, func(c partDiffCase) bool { return c.name == name }) {
			t.Errorf("a ruled difference names no case: %s", name)
		}
	}
	roots, err := base.ArtifactScanRoots(r.w, r.w.Root, "")
	if err != nil {
		t.Fatal(err)
	}
	asked, numstat := map[string]PartDiffOptions{}, map[string][]byte{} // by case, and by range
	for _, name := range partDiffByValues {
		i := slices.IndexFunc(cases, func(c partDiffCase) bool { return c.name == name })
		if i < 0 {
			t.Fatalf("no case is named %s", name)
		}
		var args []string
		for _, a := range cases[i].args[1:] {
			args = append(args, r.fill(a))
		}
		o, fault := partDiffArgs(args)
		if fault != "" {
			t.Fatalf("%s: %s", name, fault)
		}
		if _, have := numstat[o.Base+".."+o.Sha]; !have {
			if numstat[o.Base+".."+o.Sha], fault = partDiffNumstat(r.w, r.w.Root, o.Base, o.Sha); fault != "" {
				t.Fatal(fault)
			}
		}
		asked[name] = o
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.shardDir() != "run/sd/one" { // those three runs follow one another in one directory
				t.Parallel()
			}
			want := partDiffGolden(t, r, c.name)
			if o, ok := asked[c.name]; ok {
				if got := partDiffDecided(t, r.w, c, o, numstat[o.Base+".."+o.Sha], roots); got != want {
					t.Errorf("%s\ngot  %s\nwant %s", strings.Join(c.args, " "), partDiffShow(got), partDiffShow(want))
				}
				return
			}
			var args []string
			for _, a := range c.args {
				args = append(args, r.fill(a))
			}
			w := r.w
			w.Env = func(name string) string { return map[string]string{partDiffMinFilesEnv: c.env}[name] }
			if c.dir != "" {
				w = basetest.Inherit(w, "GIT_DIR", r.fill(c.dir))
			}
			var got partDiffRecorded
			if args[0] == "--map" {
				res := base.Call(w, PartDiffMapVerb, args[1:]...)
				got.out, got.err = string(res.Printed), string(res.PrintedErr)
				if res.Exit != c.exit {
					t.Errorf("exit %d, want %d", res.Exit, c.exit)
				}
				reason, serial := strings.CutPrefix(got.out, "SERIAL: ")
				if res.Values["serial"] != strings.TrimSuffix(reason, "\n") && serial || (res.Values["serial"] != "") != serial {
					t.Errorf("Values[serial] = %q beside %q", res.Values["serial"], got.out)
				}
				got.exit = map[bool]int{true: 3, false: 0}[serial]
				if res.Exit != 0 {
					got.exit = 2
				}
			} else {
				word, text := partDiffAsk(t, w, args)
				if got.exit = partDiffShellExit[word]; word == PartRouteRefused {
					got.err = text
				} else {
					got.out = text
				}
			}
			if d := c.shardDir(); d != "" {
				data, _ := os.ReadFile(filepath.Join(r.w.Root, d, ".manifest"))
				got.record = string(data)
			}
			if got != want {
				t.Errorf("%s\ngot  %s\nwant %s", strings.Join(c.args, " "), partDiffShow(got), partDiffShow(want))
			}
		})
	}
}

func partDiffShow(r partDiffRecorded) string {
	return fmt.Sprintf("exit %d\nout %q\nerr %q\nmanifest %q", r.exit, r.out, r.err, r.record)
}
