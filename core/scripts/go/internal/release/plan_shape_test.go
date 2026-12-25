package release

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

var planTestFacts = map[string]planFact{
	"core/x.md":    {Top: true, File: true, Lines: 3},
	"core/gone.md": {Top: true},
	"2-core/x.md":  {Top: true, File: true, Lines: 3}, // a file named like the end of one cite joined to the next
	".kit/r.md":    {Top: true, File: true, Lines: 3},
	"VERSION":      {Top: true, File: true, Lines: 1},
}

// planVerdict is every rule that fires on one document, and every one that warns.
func planVerdict(doc string) (fired, warned string) {
	s := planSubject{Arg: planDir + "/p.md", Rel: planDir + "/p.md", Doc: []byte(doc)}
	found, warns := planJudge(s, planTestFacts, planDefaultCeiling)
	found = append(append(found, planJudgeCloud(s)...), planJudgeRoll(s, "45")...)
	for _, w := range warns {
		warned += strings.Split(w, ": ")[1] + " "
	}
	return planRulesOf(found), strings.Trim(warned, " ")
}

func TestPlanRules(t *testing.T) {
	const wide = "\u00a0" // a no-break space
	cloud := "remo" + "te"
	pad := func(s string, n int) string { return strings.Repeat(s, n) }
	owner := planBlockHead + ":**"
	bullet := planBlockMark + " " + planDir + "/p.md " + planBlockHead + " with the Read tool before its first edit. "
	withBullet := func(b string) string { return strings.ReplaceAll(planAnd(owner), "1. Build.", "   "+b+"\n1. Build.") }
	rep := func(old, new string) string { return planWith(t, old, new) }
	for _, c := range []struct {
		label, doc, want string
	}{
		{"the good plan", planText(planGood...), ""},

		{"P0: a NUL byte", planAnd("a\x00b"), "P0"},
		{"P0: not UTF-8", planAnd("a\xffb"), "P0"},

		{"P1: no start heading", rep("## Start here", "## Begin"), "P1"},
		{"P1: more words", rep("## Start here", "## Start here now"), "P1"},
		{"P1: another case", rep("## Start here", "## START HERE"), "P1"},
		{"P1: a no-break space", rep("## Start here", "##"+wide+"Start here"), "P1"},
		{"P1 quiet: level 3, a tab, a carriage return", rep("## Start here", "###\tStart here \r"), ""},

		{"P2: no first action", strings.ReplaceAll(rep("1. Read", "5. Read"), "1. Build", "6. Build"), "P2"},
		{"P2: a no-break space after the number", strings.ReplaceAll(rep("1. Read", "1."+wide+"Read"), "1. Build", "6. Build"), "P2"},
		{"P2 quiet: indented", strings.ReplaceAll(rep("1. Read", "  1.\tRead"), "1. Build", "6. Build"), ""},

		{"P3b: nobody is told", rep("Report to the operator", "Say so"), "P3b"},
		{"P3b: a sentence between", rep("Report to the operator", "Ping. The operator"), "P3b"},
		{"P3b quiet: 40 characters between", rep("Report to the operator", "Ping"+pad("x", 40)+"operator"), ""},
		{"P3b: 41 characters between", rep("Report to the operator", "Ping"+pad("x", 41)+"operator"), "P3b"},
		{"P3b: 40 characters of two bytes between", rep("Report to the operator", "Ping"+pad("é", 40)+"operator"), "P3b"},
		{"P3b quiet: the other order", rep("Report to the operator", "The OPERATOR is NOTIFIED"), ""},

		{"P4: the file is gone", planAnd("core/gone.md:1"), "P4"},
		{"P4: a line past the end", planAnd("core/x.md:4"), "P4"},
		{"P4 quiet: the last line", planAnd("core/x.md:3"), ""},
		{"P4: line 0", planAnd("core/x.md:0"), "P4"},
		{"P4: a line number too long to count", planAnd("core/x.md:" + pad("9", 30)), "P4"},
		{"P4: a dot-directory", planAnd("see .kit/r.md:4"), "P4"},
		{"P4 quiet: a dot-directory", planAnd("see .kit/r.md:3"), ""},
		{"P4: a root file", planAnd("see VERSION:2"), "P4"},
		{"P4 quiet: a root file", planAnd("see VERSION:1"), ""},
		{"P4 quiet: a directory that is not there", planAnd("see later/x.md:9"), ""},
		{"P4 quiet: a name that is no root file, and a time", planAnd("lib.x:46 at 10:30"), ""},
		{"P4: beside a letter outside ASCII", planAnd("écore/gone.md:1é"), "P4"},
		{"P4: right after another cite", planAnd("core/x.md:1-core/gone.md:2"), "P4"},
		{"P4 quiet: closed", strings.Replace(planAnd("core/gone.md:1"), "# Plan", "# Plan SPENT", 1), ""},

		{"P5: both", planAnd("R2 merged", "R2 not started"), "P5"},
		{"P5 quiet: two names", planAnd("R2 merged", "R22 not started"), ""},
		{"P5: 80 characters of two bytes between", planAnd("R2"+" "+pad("é", 79)+"merged", "R2 TODO"), "P5"},
		{"P5 quiet: 81 characters between", planAnd("R2"+" "+pad("x", 80)+"merged", "R2 TODO"), ""},
		{"P5: the second name of a line", planAnd("R1 and R2 are SHIPPED", "R2 not yet started"), "P5"},
		{"P5 quiet: a small r", planAnd("r2 merged", "R2 TODO"), ""},
		{"P5: right after the word that ends another", planAnd("R9 "+pad("x", 70)+" mergedR2 merged", "R2 TODO"), "P5"},
		{"P5 quiet: inside a word", planAnd("XR2 merged", "R2 TODO"), ""},

		{"P6: two current records", planAnd("## Status", "x", "## Current state", "y"), "P6"},
		{"P6: a no-break space", planAnd("##"+wide+"Status", "x", "## Current state"+wide, "y"), "P6"},
		{"P6 quiet: one says it is old", planAnd("## Status", "out of date", "## Current state", "y"), ""},
		{"P6: the next section says it", planAnd("## Status", "x", "### More", "superseded", "## Current state", "y"), "P6"},

		{"P7 is no finding", planAnd("# ok -> stop"), ""},

		{"P9: no cite", rep("core/x.md:2", "none"), "P9"},
		{"P9: only a dot-directory", rep("core/x.md:2", ".kit/r.md:2"), "P9"},
		{"P9: only a root file", rep("core/x.md:2", "VERSION:1"), "P9"},
		{"P9: the only cite is joined to the end of another", rep("core/x.md:2", ".kit/r.md:2-core/x.md:2"), "P9"},
		{"P9: the only cite opens a line after a dash", rep("core/x.md:2", "\n-core/x.md:2"), "P9"},
		{"P9 quiet: closed", strings.Replace(rep("core/x.md:2", "none"), "# Plan", "# Plan DISCHARGED", 1), ""},

		{"P10: another plan", rep("READ and FOLLOW "+planDir+"/p.md\n\n", "READ and FOLLOW "+planDir+"/q.md\n\n"), "P10"},
		{"P10: a longer name", rep("READ and FOLLOW "+planDir+"/p.md\n\n", "READ and FOLLOW "+planDir+"/old-p.md\n\n"), "P10"},
		{"P10: below the window", rep("# Plan\n", "# Plan\n"+pad("\n", 10)), "P10"},
		{"P10 quiet: the last line of the window", rep("# Plan\n", "# Plan\n"+pad("\n", 9)), ""},
		{"P10 quiet: other case, the bare name", rep("READ and FOLLOW "+planDir+"/p.md\n\n", "read AND follow P.md.\n\n"), ""},

		{"P11: not told", rep("re-derive the resume text of this file", "rest"), "P11"},
		{"P11 quiet: 120 characters between", rep("After the merge, re-derive the resume text of this file", "update"+pad("x", 120)+"resume"), ""},
		{"P11: 121 characters between", rep("After the merge, re-derive the resume text of this file", "update"+pad("x", 121)+"resume"), "P11"},

		{"P12: not told", rep("from a fresh checkout of origin/main as a stranger", "again"), "P12"},
		{"P12: a sentence between", rep("a fresh checkout of origin/main as a stranger", "origin/main. Be a stranger"), "P12"},
		{"P12 quiet: the other order", rep("from a fresh checkout of origin/main as a stranger", "as a stranger in a fresh clone"), ""},

		{"P13: no send", rep("SendMessage it", "tell it"), "P13"},
		{"P13: ListAgents in another action", rep("2. ListAgents, then", "2. Then"), "P13"},
		{"P13 quiet: wrapped", rep("SendMessage it READ and FOLLOW", "SendMessage it READ\n   and  FOLLOW"), ""},
		{"P13: text after a blank line in the first column", rep("2. ListAgents, then SendMessage it READ and FOLLOW "+planDir+"/p.md and stop.", "2. SendMessage it READ and FOLLOW.\n\nListAgents"), "P13"},
		{"P13 quiet: the same, indented", rep("2. ListAgents, then SendMessage it READ and FOLLOW "+planDir+"/p.md and stop.", "2. SendMessage it READ and FOLLOW.\n\n   ListAgents"), ""},

		{"P13: the words only in a fenced example that opens like an action", rep("2. ListAgents, then SendMessage it READ and FOLLOW "+planDir+"/p.md and stop.", "2. Then stop.\n\nAn example, in no action:\n\n```\n2. ListAgents, then SendMessage it READ and FOLLOW "+planDir+"/p.md and stop.\n```"), "P13"},
		{"P14: nobody is designated", rep("DESIGNATE THE LEAD", "Lead"), "P14"},
		{"P14: small letters", rep("DESIGNATE THE LEAD", "Designate the lead"), "P14"},
		{"P14: not the first action", rep("0. DESIGNATE", "0. Wait.\n1. DESIGNATE"), "P14"},
		{"P14 quiet: numbered 0a, bold", rep("0. DESIGNATE", "**0a. DESIGNATE"), ""},
		{"P14: one rule missing", rep(" NO TIMING RUNS.", ""), "P14"},
		{"P14: the reading hand missing", rep(" and ai-dlc-hand-reader", ""), "P14"},
		{"P14 quiet: words over a line's end", rep("the lead never builds", "the lead never\n   BUILDS"), ""},
		{"P14: a no-break space inside the words", rep("never builds", "never"+wide+"builds"), "P14"},
		{"P14: an earlier section named outside ASCII", rep("### NEXT ACTIONS", "### NEXT ACT\u0130ONS\n\n1. x\n\n### NEXT ACTIONS"), "P14"},
		{"P13, P14: the section is a level 4", rep("### NEXT ACTIONS", "#### NEXT ACTIONS"), "P13 P14"},

		{"P16: a block nobody is told of", planAnd(owner), "P16"},
		{"P16: the block after a no-break space", planAnd(wide + owner), "P16"},
		{"P16 quiet: the bullet", withBullet(bullet), ""},
		{"P16: the bullet names no plan", withBullet(strings.Replace(bullet, planDir+"/p.md ", "", 1)), "P16"},
		{"P16: the words only inside the fence", withBullet(planBlockMark + "\n   ```\n   " + bullet[len(planBlockMark):] + "\n   ```"), "P16"},
		{"P16 quiet: the words in a sentence", planAnd("the " + owner), ""},

		{"P15: the keyed form", planAnd("isolation: \"" + cloud + "\""), "P15"},
		{"P15: the bare value, capitals", planAnd("`REMO" + "TE`"), "P15"},
		{"P15: four characters of two bytes between", planAnd("isolation" + pad("é", 4) + cloud), "P15"},
		{"P15 quiet: git's word", planAnd("git " + cloud + " -v"), ""},
		{"P15 quiet: a word between", planAnd("isolation of the " + cloud), ""},
		{"P15: closed", strings.Replace(planAnd("isolation: "+cloud), "# Plan", "# Plan SPENT", 1), "P15"},

		{"P14b: how often", planAnd("The roll call is made every 9 days."), "P14b"},
		{"P14b: how often, wrapped, a no-break space", planAnd("The roll", "call is made every"+wide+"9 days."), "P14b"},
		{"P14b: how", planAnd("At the Roll-Call re-read the rules."), "P14b"},
		{"P14b: how, with a Kelvin sign", planAnd("The roll call reads in chun\u212as."), "P14b"},
		{"P14b: its interval alone", planAnd("Look again in 45 min."), "P14b"},
		{"P14b quiet: another number that ends the same", planAnd("Look again in 145 min."), ""},
		{"P14b quiet: a cite", planAnd("See the roll call's document."), ""},
		{"P14b quiet: the next sentence", planAnd("Join the roll call. Look every 9 days."), ""},
		{"P14b quiet: the next list item", planAnd("- the roll call", "- every 9 days"), ""},
	} {
		if got, _ := planVerdict(c.doc); got != c.want {
			t.Errorf("%s: fired %q, want %q", c.label, got, c.want)
		}
	}
}

func TestPlanWarnings(t *testing.T) {
	for _, c := range []struct{ label, doc, want string }{
		{"the good plan", planText(planGood...), ""},
		{"P3: no boundary", planWith(t, "never write it", "x"), "P3"},
		{"P3 quiet: capitals", planWith(t, "never write it", "DO NOT EDIT"), ""},
		{"P7: a comment that says stop", planAnd("  # ok -> no target, stop"), "P7"},
		{"P7 quiet: no comment", planAnd("ok -> stop"), ""},
	} {
		if fired, got := planVerdict(c.doc); got != c.want || fired != "" {
			t.Errorf("%s: warned %q, want %q; fired %q", c.label, got, c.want, fired)
		}
	}
}

func TestPlanClosed(t *testing.T) {
	for _, c := range []struct {
		doc  string
		want bool
	}{
		{"# x\nDISCHARGED\n", true},
		{"**Spent.**\n", true},
		{"undischarged\n", true},
		{"misspent\n", true},
		{"do not Execute\n", true},
		{"superseded", true},
		{"do  not execute\n", false},
		{"do not\nexecute\n", false},
		{"\u017fpent\n", false},
		{"spen t\n", false},
		{strings.Repeat("\n", 11) + "SPENT\n", true},
		{strings.Repeat("\n", 12) + "SPENT\n", false},
		{"", false},
	} {
		if got := PlanClosed([]byte(c.doc)); got != c.want {
			t.Errorf("PlanClosed(%q) = %v", c.doc, got)
		}
	}
}

func TestPlanCeiling(t *testing.T) {
	for in, want := range map[string]int64{"0": 0, "10": 10, "0150": 150, "": -1, "10k": -1, "-1": -1, " 1": -1, "\uff11": -1, "99999999999999999999999": -1} {
		got, ok := planCeiling(in)
		if !ok {
			got = -1
		}
		if got != want {
			t.Errorf("planCeiling(%q) = %d, want %d", in, got, want)
		}
	}
	doc := planText(planGood...)
	s := planSubject{Arg: planDir + "/p.md", Doc: []byte(doc)}
	for _, c := range []struct {
		ceiling int
		want    string
	}{{len(doc), ""}, {len(doc) - 1, "P8"}} {
		if found, _ := planJudge(s, planTestFacts, int64(c.ceiling)); planRulesOf(found) != c.want {
			t.Errorf("%d bytes, ceiling %d: %v", len(doc), c.ceiling, found)
		}
	}
}

// planWorld is a distribution in which `plan shape` finds nothing to say.
func planWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	planPut(t, w, planDir+"/p.md", planText(planGood...))
	planPut(t, w, "core/x.md", "a\nb\nc\n")
	planPut(t, w, ".claude/rules/r.md", "A rule.\n")
	planPut(t, w, planRulebk, "Rules.\n")
	planPut(t, w, planRollDoc, "Every 45 minutes.\n")
	return w, c
}

func TestPlanShapeVerb(t *testing.T) {
	cloud := "isolation: remo" + "te\n"
	for _, c := range []struct {
		label string
		do    func(w base.World, c *basetest.Control)
		args  []string
		exit  int
		rules string
	}{
		{"all is well", nil, nil, 0, ""},
		{"a second plan", func(w base.World, _ *basetest.Control) { planPut(t, w, planDir+"/q.md", "x\n") }, nil, 1, "P1 P2 P3b P9 P10 P11 P12 P13 P14"},
		{"a hidden plan", func(w base.World, _ *basetest.Control) { planPut(t, w, planDir+"/.q.md", "SPENT\n") }, nil, 1, "P1 P2 P3b"},
		{"no plan", func(w base.World, _ *basetest.Control) { os.RemoveAll(w.Root + "/" + planDir) }, nil, 1, "P0"},
		{"an empty plans directory", func(w base.World, _ *basetest.Control) { os.Remove(w.Root + "/" + planDir + "/p.md") }, nil, 1, "P0"},
		{"no rule file", func(w base.World, _ *basetest.Control) { os.Remove(w.Root + "/.claude/rules/r.md") }, nil, 1, "P15"},
		{"no rulebook", func(w base.World, _ *basetest.Control) { os.Remove(w.Root + "/" + planRulebk) }, nil, 1, "P0"},
		{"no roll-call document", func(w base.World, _ *basetest.Control) { os.Remove(w.Root + "/" + planRollDoc) }, nil, 1, "P14b"},
		{"a roll-call document with no interval", func(w base.World, _ *basetest.Control) { planPut(t, w, planRollDoc, "Often.\n") }, nil, 1, "P14b"},
		{"a rule file that spawns in the cloud", func(w base.World, _ *basetest.Control) { planPut(t, w, ".claude/agents/deep/a.md", cloud) }, nil, 1, "P15"},
		{"the rulebook restates the interval", func(w base.World, _ *basetest.Control) { planPut(t, w, planRulebk, "in 45 min\n") }, nil, 1, "P14b"},
		{"a named plan: the rule files are not read", func(w base.World, _ *basetest.Control) { planPut(t, w, ".claude/rules/r.md", cloud) }, []string{planDir + "/p.md"}, 0, ""},
		{"a named plan that is not there", nil, []string{planDir + "/none.md"}, 1, "P0"},
		{"a directory named as a plan", nil, []string{planDir}, 1, "P0"},
		{"an archived plan may name the cloud", func(w base.World, _ *basetest.Control) {
			planPut(t, w, planArchDir+"p.md", planAnd(cloud))
		}, []string{planArchDir + "p.md"}, 0, ""},
		{"a plan reached through the archive's name may not", func(w base.World, _ *basetest.Control) {
			planPut(t, w, planDir+"/p.md", planAnd(cloud))
			planPut(t, w, planArchDir+"x.md", "x\n")
		}, []string{planArchDir + "../p.md"}, 1, "P15"},
		{"the ceiling at the plan's size", func(w base.World, c *basetest.Control) {
			c.SetEnv(planCeilingEnv, planItoa(len(planText(planGood...))))
		}, nil, 0, ""},
		{"one byte over the ceiling", func(w base.World, c *basetest.Control) {
			c.SetEnv(planCeilingEnv, planItoa(len(planText(planGood...))-1))
		}, nil, 1, "P8"},
		{"a ceiling that is not a number", func(_ base.World, c *basetest.Control) { c.SetEnv(planCeilingEnv, "150k") }, nil, 2, ""},
		{"a ceiling too long to count", func(_ base.World, c *basetest.Control) {
			c.SetEnv(planCeilingEnv, strings.Repeat("9", 30))
		}, nil, 2, ""},
		{"an option", nil, []string{"--all"}, 2, ""},
		{"a cite of a root file past its end", func(w base.World, _ *basetest.Control) {
			planPut(t, w, planDir+"/p.md", planAnd("see "+planRulebk+":9"))
		}, nil, 1, "P4"},
		{"a cite into a dot-directory past its end", func(w base.World, _ *basetest.Control) {
			planPut(t, w, planDir+"/p.md", planAnd("see .claude/rules/r.md:9"))
		}, nil, 1, "P4"},
		{"a cite of a last line with no newline", func(w base.World, _ *basetest.Control) {
			planPut(t, w, "core/x.md", "a\nb")
		}, nil, 1, "P4 P9"},
	} {
		w, ctl := planWorld(t)
		if c.do != nil {
			c.do(w, ctl)
		}
		res := planShape(w, c.args)
		if res.Exit != c.exit || planRulesOf(res.Findings) != c.rules {
			t.Errorf("%s: exit %d %q, want %d %q: %v %s", c.label, res.Exit, planRulesOf(res.Findings), c.exit, c.rules, res.Findings, ctl.Stderr())
		}
		if res.Exit == 2 && ctl.Stderr() == "" {
			t.Errorf("%s: exit 2 with no reason", c.label)
		}
	}
}

// A named plan is taken from the root, wherever the caller stands.
func TestPlanShapeFromASubdirectory(t *testing.T) {
	w, c := planWorld(t, basetest.In(planDir))
	for _, x := range []struct {
		arg  string
		exit int
	}{{planDir + "/p.md", 0}, {"./" + planDir + "/p.md", 0}, {w.Root + "/" + planDir + "/p.md", 0}, {"p.md", 1}, {"", 1}} {
		if res := planShape(w, []string{x.arg}); res.Exit != x.exit {
			t.Errorf("%q: exit %d %v %s", x.arg, res.Exit, res.Findings, c.Stderr())
		}
	}
	planPut(t, w, planDir+"/"+planDir+"/p.md", planText(planGood...))
	planPut(t, w, planDir+"/p.md", "x\n")
	if res := planShape(w, []string{planDir + "/p.md"}); res.Exit != 1 {
		t.Errorf("the plan under the caller's own directory was judged: %+v", res)
	}
}

func TestPlanVerbsOutsideTheDistribution(t *testing.T) {
	for _, v := range []struct {
		verb string
		args []string
	}{
		{planVerbShape, nil}, {planVerbCoverage, nil},
		{planVerbRotate, []string{planDir + "/p.md"}}, {planVerbApply, []string{planDir + "/p.md"}},
	} {
		w, c := planWorld(t, basetest.Installed())
		if exit := base.RunProgram(w, "ai-dlc-release", append(strings.Split(v.verb, " "), v.args...)); exit != 2 || strings.Count(c.Stderr(), "\n") != 1 {
			t.Errorf("%s: exit %d, %q", v.verb, exit, c.Stderr())
		}
	}
}

func TestPlanVerbGroups(t *testing.T) {
	got := map[string]string{}
	for _, v := range base.Verbs() {
		if strings.HasPrefix(v.Name, "plan ") {
			got[v.Name] = v.Group
		}
	}
	want := map[string]string{planVerbShape: base.GroupReleasePush, planVerbCoverage: base.GroupReleasePush, planVerbRotate: "", planVerbApply: ""}
	if len(got) != len(want) {
		t.Errorf("verbs %v", got)
	}
	for n, g := range want {
		if have, ok := got[n]; !ok || have != g {
			t.Errorf("%s: group %q, registered %v", n, have, ok)
		}
	}
}
