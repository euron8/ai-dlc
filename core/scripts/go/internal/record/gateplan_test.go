package record_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const gatePlanNonce = "implementation-20300102T030405Z"

func gatePlanSeed() record.GatePlan {
	p := record.GatePlan{Story: "1-1", Gate: "3", Pass: "2", Sha: "abc", Worktree: "/w t", Manifest: "none", Route: "gate3 adjudicator",
		Nonce: gatePlanNonce, LeadRows: "12 13",
		Map: []record.PartDiffRow{{Ordinal: "01", Groups: "a b", Files: []string{"x y.go", "é.go"}}, {Ordinal: "02", Groups: "c", Files: []string{"z: q"}}}}
	for _, l := range [][2]string{{"base", "b"}, {"story-file", "st/a.md"}, {"captures", "/c"}, {"prior", "/p"}, {"shard-dir", "/s"},
		{"gate-log", "one: two"}, {"gate-log", ""}, {record.GatePlanWaiver, "h"}, {record.GatePlanWaiver, "i digest=ab"}} {
		p.Add(l[0], l[1])
	}
	return p
}

func TestGatePlanRoundTrip(t *testing.T) {
	w, _ := basetest.World(t)
	p := gatePlanSeed()
	path := record.GatePlanPath(w, "7", "1-1", "3", "2")
	if err := record.GatePlanWrite(w, path, "7", p); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "story: 1-1\ngate: 3\npass: 2\nsha: abc\nworktree: /w t\nmanifest: none\nroute: gate3 adjudicator\nnonce: " + gatePlanNonce +
		"\nlead-rows: 12 13\n01\ta b\tx y.go\té.go\n02\tc\tz: q\nbase: b\nstory-file: st/a.md\ncaptures: /c\nprior: /p\nshard-dir: /s\n" +
		"gate-log: one: two\ngate-log: \ncheck22-waiver: h\ncheck22-waiver: i digest=ab\n"
	if string(data) != want {
		t.Errorf("written\n%q\nwant\n%q", data, want)
	}
	if got, there, err := record.GatePlanRead(w, path); err != nil || !there || !reflect.DeepEqual(got, p) {
		t.Errorf("read back %+v %v %v", got, there, err)
	}
	if got := p.All(record.GatePlanWaiver); !reflect.DeepEqual(got, []string{"h", "i digest=ab"}) {
		t.Errorf("waivers %q", got)
	}
	// The merges' reader and a read by key see the same plan.
	plans, err := record.MergePlanList(w, "7")
	if err != nil || len(plans) != 1 || plans[0] != (record.MergePlan{Path: path, Index: "1-1", Gate: "3", Pass: 2}) {
		t.Fatalf("listed %v %v", plans, err)
	}
	for _, k := range []string{"story", "gate", "pass", "sha", "base", "route", "worktree", "story-file", "captures", "prior", "shard-dir", "manifest", "lead-rows"} {
		if record.MergePlanGet(data, k) == "" {
			t.Errorf("a read by key finds no %s", k)
		}
	}
	if names, _ := os.ReadDir(filepath.Dir(path)); len(names) != 1 {
		t.Errorf("beside the plan: %v", names)
	}
}

func TestGatePlanEncodeRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		edit func(p *record.GatePlan)
		ok   bool
	}{
		"whole":                      {func(p *record.GatePlan) {}, true},
		"a line end in a head value": {func(p *record.GatePlan) { p.Route = "a\nmanifest: x" }, false},
		"a line end in an input":     {func(p *record.GatePlan) { p.Add("next", "a\nb") }, false},
		"a tab in an input":          {func(p *record.GatePlan) { p.Add("next", "a\tb") }, true},
		"a NUL":                      {func(p *record.GatePlan) { p.Add("next", "a\x00b") }, false},
		"no sha":                     {func(p *record.GatePlan) { p.Sha = "" }, false},
		"a skip with parts":          {func(p *record.GatePlan) { p.Gate = "skip" }, false},
		"a skip without":             {func(p *record.GatePlan) { p.Gate, p.Map = "skip", nil }, true},
		"gate 3 with no nonce":       {func(p *record.GatePlan) { p.Nonce = "" }, false},
		"gate 3 with no lead rows":   {func(p *record.GatePlan) { p.LeadRows = "" }, false},
		"gate 1 with neither":        {func(p *record.GatePlan) { p.Gate, p.Nonce, p.LeadRows = "1", "", "" }, true},
		"close with no nonce":        {func(p *record.GatePlan) { p.Gate, p.Nonce, p.LeadRows = "close", "", "" }, false},
		"close with no lead rows":    {func(p *record.GatePlan) { p.Gate, p.LeadRows = "close", "" }, true},
		"a head key as input":        {func(p *record.GatePlan) { p.Add("sha", "x") }, false},
		"a key that is none":         {func(p *record.GatePlan) { p.Add("a b", "x") }, false},
		"base twice":                 {func(p *record.GatePlan) { p.Add("base", "x") }, false},
		"a part with no file":        {func(p *record.GatePlan) { p.Map[0].Files = nil }, false},
		"a part with a line end":     {func(p *record.GatePlan) { p.Map[0].Files[0] = "a\nb" }, false},
	} {
		p := gatePlanSeed()
		c.edit(&p)
		if _, err := record.GatePlanEncode(p); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestGatePlanParse(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		ok   bool
	}{
		"any order":            {"sha: a\nstory: 1\nbase: b\ngate: 1\n", true},
		"a key of no reader":   {"sha: a\nlater-key: b\n", true},
		"cut short":            {"sha: a\nnonce: b", false},
		"empty":                {"", false},
		"an empty line":        {"sha: a\n\n", false},
		"a line of prose":      {"sha: a\nprose\n", false},
		"a head key twice":     {"sha: a\nsha: a\n", false},
		"a single input twice": {"base: a\nbase: a\n", false},
		"two log lines":        {"gate-log: a\ngate-log: a\n", true},
		"a NUL":                {"sha: a\x00\n", false},
	} {
		if _, err := record.GatePlanParse([]byte(c.text)); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An aside is found by its own reader and is never a plan; no other file beside a plan is an aside.
func TestGatePlanAsides(t *testing.T) {
	w, _ := basetest.World(t)
	if got, err := record.GatePlanAsides(w, "7"); got != nil || err != nil {
		t.Errorf("no directory: %v %v", got, err)
	}
	plan := record.GatePlanPath(w, "7", "1-1", "3", "2")
	dir := filepath.Dir(plan)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	aside := record.GatePlanAsidePath(plan, gatePlanNonce)
	for _, p := range []string{aside, plan + ".work.12.map", plan + ".n", record.GatePlanAsidePath(plan, gatePlanNonce) + ".plan",
		record.GatePlanAsidePath(record.GatePlanPath(w, "7", "1-1", "2", "2"), gatePlanNonce),
		record.GatePlanAsidePath(record.GatePlanPath(w, "7", "1-1", "3", "02"), gatePlanNonce)} {
		if err := os.WriteFile(p, []byte("sha: a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := record.GatePlanAsides(w, "7")
	want := []record.GatePlanAside{{MergePlan: record.MergePlan{Path: aside, Index: "1-1", Gate: "3", Pass: 2}, Nonce: gatePlanNonce}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v %v, want %v", got, err, want)
	}
	os.RemoveAll(dir)
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := record.GatePlanAsides(w, "7"); err == nil {
		t.Error("a directory that cannot be listed reads as empty")
	}
}

func TestGatePlanRead(t *testing.T) {
	w, _ := basetest.World(t)
	path := record.GatePlanPath(w, "7", "1-1", "1", "1")
	if _, there, err := record.GatePlanRead(w, path); there || err != nil {
		t.Errorf("no file: %v %v", there, err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := record.GatePlanRead(w, path); err == nil {
		t.Error("a directory reads as a plan")
	}
	os.Remove(path)
	if err := os.Symlink("gone", path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := record.GatePlanRead(w, path); err == nil {
		t.Error("a link that leads nowhere reads as no plan")
	}
	os.Remove(path)
	if err := os.WriteFile(path, []byte("sha: a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := record.GatePlanRead(w, path); err == nil || !strings.Contains(err.Error(), "cut short") {
		t.Errorf("a cut plan: %v", err)
	}
	w.FS = gatePlanBlind{w.FS}
	if _, _, err := record.GatePlanRead(w, path); err == nil {
		t.Error("an unreadable plan reads as none")
	}
}

type gatePlanBlind struct{ base.FS }

func (gatePlanBlind) Lstat(string) (base.Info, error) { return base.Info{}, os.ErrPermission }
func (gatePlanBlind) Stat(string) (base.Info, error)  { return base.Info{}, os.ErrPermission }
