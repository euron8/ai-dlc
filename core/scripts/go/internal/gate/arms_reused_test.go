package gate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const armsReusedFile, armsReusedOther = "extensions/ours.md", "extensions/theirs.md"

// armsPlanning is an extension of the gate file whose checks are the planning gate's.
func armsPlanning(checks ...string) string {
	return strings.ReplaceAll(armsEntry(checks...), "GATE_TYPES: story", "GATE_TYPES: planning")
}

// TestArmsACoreNumberReused: a project's check with no GATE_ARM line and the number of a core row leaves that row
// core's, from the first half of a gate to its log and metrics, and the gate names the check. 24 is a script row, 20
// one the adjudicator judges; 924 is the project's own number and keeps its row.
func TestArmsACoreNumberReused(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		t.Run(name, func(t *testing.T) {
			f := closeWorld(t, "planning", opts...)
			f.w = atRoot(f.w, f.w.Root)
			schemas, err := filepath.Glob("../../../../schemas/*.json")
			if err != nil || len(schemas) == 0 {
				t.Fatalf("no schema: %v", err)
			}
			for _, s := range append(schemas, "../../../../skills/ai-dlc/steps/gate-validation.md") {
				data, err := os.ReadFile(s)
				if err != nil {
					t.Fatal(err)
				}
				f.core(strings.TrimPrefix(s, "../../../../"), string(data))
			}
			f.core("skills/ai-dlc/"+armsReusedFile, armsPlanning("924|", "24|"))
			f.core("skills/ai-dlc/"+armsReusedOther, armsPlanning("20|"))
			put(t, f.w, "talk/t.jsonl", "")

			known := map[string]ruleFunc{}
			for rule := range ruleFuncs {
				known[rule] = armsPass("PASS")
			}
			g, _ := Table("planning")
			o := armsWith(f.w, armsAsk{Gate: "planning", Sprint: "4", Step: closeStep, Transcript: "talk/t.jsonl", TranscriptDir: "talk",
				Series: []string{planDir + "/s4/x"}}, g, known)
			if o.Exit != 0 {
				t.Fatalf("%+v", o)
			}
			if slices.Contains(o.LeadRows, "20") || slices.Contains(o.LeadRows, "24") || !slices.Contains(o.LeadRows, "924") {
				t.Errorf("owed: %v", o.LeadRows)
			}
			list, _, err := record.LookWorklistRead(f.w, o.Nonce)
			judged := slices.IndexFunc(list, func(r record.LookWorklistRow) bool { return r.Check == "20" })
			if err != nil || judged < 0 || list[judged].Entry != "" {
				t.Errorf("worklist: %+v %v", list, err)
			}
			said := strings.Join(armsLines("planning", o, "again"), "\n")
			for _, want := range []string{"check 24 of " + armsReusedFile + " ", "call it 924 ", "check 20 of " + armsReusedOther + " ", "call it 920 "} {
				if !strings.Contains(said, want) {
					t.Errorf("not said: %q\n%s", want, said)
				}
			}
			if strings.Contains(said, "check 924 of") {
				t.Errorf("a number of the project's own is named:\n%s", said)
			}

			if f.run, err = record.GateRunRead(f.w, o.Nonce); err != nil {
				t.Fatal(err)
			}
			f.nonce = o.Nonce
			for _, id := range o.LeadRows {
				f.lead(id, resPass, "seen")
			}
			f.verdict(nil)
			f.want(0, "close PASS", "--transcript", "talk/t.jsonl", "--transcript-dir", "talk")
			data, err := os.ReadFile("../../../../skills/ai-dlc/steps/gate-validation.md")
			if err != nil {
				t.Fatal(err)
			}
			sizes := closeSpanSizes(string(data))
			for _, id := range []string{"20", "24"} {
				if r, m := f.logRow(id), f.metric(id); r.Catalog != "core" || m.Catalog != "core" || m.TokSlice != closeSlice(sizes[id]) {
					t.Errorf("%s: %+v %+v", id, r, m)
				}
			}
			if r, m := f.logRow("924"), f.metric("924"); r.Catalog != "ext:ours" || m.Catalog != "extension:ours" {
				t.Errorf("924: %+v %+v", r, m)
			}
		})
	}
}

// TestArmsReusedIsSaid: the line comes also when a row failed, and a gate 3 says it beside its plan or its refusal.
// An id of letters is given one of the project's own letters.
func TestArmsReusedIsSaid(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	armsPutOurs(t, w, armsExtFile, armsEntry("1|", "H1|"))
	failed := armsWith(w, armsToyAsk, armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"}), map[string]ruleFunc{"r": armsFails("FAIL four")})
	one, letters := "NO-ROW check 1 of "+armsReusedFile+" ", "NO-ROW check H1 of "+armsReusedFile+" "
	lines := armsLines("toy", failed, "again")
	n := len(lines)
	if failed.Exit != 1 || n < 5 || !strings.HasPrefix(lines[n-4], one) || !strings.Contains(lines[n-4], "call it 901 ") ||
		!strings.HasPrefix(lines[n-3], letters) || !strings.Contains(lines[n-3], "call it XH1 ") || !strings.HasPrefix(lines[n-1], record.LookGateRun) {
		t.Errorf("%s", strings.Join(lines, "\n"))
	}

	b := newTransitionBed(t)
	b.ready()
	b.arms = armsOutcome{Reused: failed.Reused}
	res, _, stderr := b.run(b.threeArgs("1")...)
	if res.Exit != 0 || !strings.Contains(stderr, one) || !strings.Contains(stderr, letters) {
		t.Errorf("a gate that opened: %+v\n%s", res, stderr)
	}
	b.arms = failed
	res, _, stderr = b.run(b.threeArgs("1")...)
	if res.Exit != 1 || !strings.Contains(stderr, one) || !strings.Contains(stderr, "REFUSED check-x1: ") {
		t.Errorf("a gate that did not: %+v\n%s", res, stderr)
	}
}

// TestArmsReusedBesideTheTable: 22 is no row of gate 3's table, for the transition records it, and it is core's there
// all the same. At the bug-investigation gate the lead runs core's 22 before there is a nonce and nothing records it
// there, so the project's check has its row.
func TestArmsReusedBesideTheTable(t *testing.T) {
	three, _ := Table(GateImplementation3)
	own := []record.GatesliceExtCheck{{ID: "22", Entry: armsReusedFile}, {ID: "922", Entry: armsReusedFile}}
	exts, reused, refused := armsExtensions(three, own)
	if refused != "" || len(reused) != 1 || reused[0].ID != "22" || len(exts) != 1 || exts[0].Row.ID != "922" || exts[0].Row.Kind != KindLead {
		t.Fatalf("%+v %+v %q", exts, reused, refused)
	}
	run := record.GateRun{}
	for _, r := range append(judgment("22r"), exts[0].Row) {
		run.Rows = append(run.Rows, record.GateRunRow{ID: r.ID, Kind: r.Kind, Result: resPending})
	}
	for _, e := range exts {
		run.Ext = append(run.Ext, record.GateRunExt{ID: e.Row.ID, Entry: e.Entry})
	}
	if owed := closeOwedRows(run.Rows, run.Ext); !slices.Equal(owed, []string{"922"}) {
		t.Errorf("owed: %v", owed)
	}
	rows := closeRows(run, nil, []record.CheckpointRow{{ID: checkSpawnLedger, Verdict: resPass}, {ID: "922", Verdict: resPass}})
	if len(rows) != 3 || rows[0].ID != "22" || rows[0].Entry != "" || rows[2].ID != "922" || rows[2].Entry != armsReusedFile {
		t.Errorf("%+v", rows)
	}
	if _, _, refused = armsExtensions(three, []record.GatesliceExtCheck{{ID: "22", Entry: armsReusedFile, Arm: "a.sh"}}); !strings.Contains(refused, "its id is a core row") {
		t.Errorf("an armed 22: %q", refused)
	}
	bug, _ := Table("bug-investigation")
	if exts, reused, refused = armsExtensions(bug, own); len(exts) != 2 || len(reused) != 0 || refused != "" {
		t.Errorf("bug-investigation: %+v %+v %q", exts, reused, refused)
	}
}
