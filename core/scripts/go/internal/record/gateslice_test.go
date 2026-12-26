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

const gatesliceGateFile = "core/skills/ai-dlc/steps/gate-validation.md"

var gatesliceGateTypes = []string{"planning", "story", "implementation", "sprint-review", "retro"}

// gatesliceRepo is this repository's root: the first directory above the test's that holds the gate file.
func gatesliceRepo(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(d, gatesliceGateFile)); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatal("no gate file above the test's directory")
		}
		d = filepath.Dir(d)
	}
}

func gateslicePut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gatesliceLayouts() map[string][]basetest.Option {
	return map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}}
}

func gatesliceSkill(t *testing.T, w base.World) string {
	t.Helper()
	p, ok := record.OursPath(w, "core/skills/ai-dlc/SKILL.md")
	if !ok {
		t.Fatal("the skill is not in this layout")
	}
	return filepath.Dir(p)
}

// gatesliceCells plans one gate type of the world's gate file in both forms, with nothing done, some done and
// all done, each by a call of same.
func gatesliceCells(t *testing.T, w base.World, gateType string, same func(args ...string) base.Result) {
	t.Helper()
	p, err := record.GateslicePlan(w, record.GatesliceRequest{Type: gateType})
	if err != nil || len(p.Required) < 4 || p.Reads[0].Offset != 1 {
		t.Fatalf("plan %+v, %v", p, err)
	}
	some := strings.Join([]string{p.Required[1], "no-such-id", p.Required[3]}, ",")
	for _, done := range [][]string{nil, {"--done", some}, {"--done", ""}, {"--done", strings.Join(p.Required, ",")}} {
		for _, format := range []string{"plan", "json"} {
			args := append([]string{"--type", gateType, "--root", w.Root, "--format", format}, done...)
			if r := same(args...); r.Exit != 0 || len(r.Printed) == 0 {
				t.Errorf("%q: exit %d, %d bytes", args, r.Exit, len(r.Printed))
			}
		}
	}
}

// The gate file the shell's answers were taken on, every gate type, both forms, both layouts.
func TestGatesliceRealFileAsShell(t *testing.T) {
	digest, answers := gatesliceKept(t)
	packed, err := os.ReadFile(gatesliceCopyFile)
	if err != nil {
		t.Fatal(err)
	}
	text, err := gatesliceUnpack(packed, digest)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name, opts := range gatesliceLayouts() {
		w, _ := basetest.World(t, opts...)
		gateslicePut(t, gatesliceSkill(t, w)+"/steps/gate-validation.md", text)
		for _, gateType := range gatesliceGateTypes {
			names = append(names, name+"/"+gateType)
			t.Run(name+"/"+gateType, func(t *testing.T) {
				t.Parallel()
				gatesliceCells(t, w, gateType, gatesliceShell(t, w, answers))
			})
		}
	}
	gatesliceAllKept(t, answers, names)
}

// The gate file as it is now, the same cells: every plan is made and printed. No answer of the shell is kept
// for it, because the file changes.
func TestGatesliceRealFileNow(t *testing.T) {
	real, err := os.ReadFile(filepath.Join(gatesliceRepo(t), gatesliceGateFile))
	if err != nil {
		t.Fatal(err)
	}
	for name, opts := range gatesliceLayouts() {
		w, _ := basetest.World(t, opts...)
		gateslicePut(t, gatesliceSkill(t, w)+"/steps/gate-validation.md", string(real))
		for _, gateType := range gatesliceGateTypes {
			t.Run(name+"/"+gateType, func(t *testing.T) {
				t.Parallel()
				gatesliceCells(t, w, gateType, func(args ...string) base.Result {
					return base.Call(w, record.GatesliceVerb, args...)
				})
			})
		}
	}
}

func gatesliceAnchorLine(id string) string { return "<!-- CHECK_LOADED: " + id + " -->\n" }

func gatesliceSmallGate(rows string, ids ...string) string {
	s := "# Gate \u00e9\U0001f600\r\n\n<!-- GATE_MANIFEST" + " v1 -->\n" + rows + "<!-- GATE_MANIFEST" + "_END -->\n\n"
	for _, id := range ids {
		s += "### " + id + ". Title\n" + gatesliceAnchorLine(id) + "body " + id + "\n\n"
	}
	return s
}

const gatesliceSmallRows = "| universal | 1, 2 |\n| planning | 7 |\n| story | 9 |\n"

// Layers of every shape, and the gate file given by --file away from the root: the layers beside the file
// count and the root's do not.
func TestGatesliceLayersAsShell(t *testing.T) {
	_, answers := gatesliceKept(t)
	gatesliceAllKept(t, answers, []string{"distribution", "installed"})
	for name, opts := range gatesliceLayouts() {
		t.Run(name, func(t *testing.T) {
			w, _ := basetest.World(t, opts...)
			same := gatesliceShell(t, w, answers)
			skill := gatesliceSkill(t, w)
			text := gatesliceSmallGate(gatesliceSmallRows, "1", "2", "7", "9")
			gateslicePut(t, skill+"/steps/gate-validation.md", text)
			away := w.Root + "/away/skill"
			gateslicePut(t, away+"/steps/gate-validation.md", text)
			head := "---\nhooks: steps/gate-validation.md\ngate_types: [planning]\n---\n"
			gateslicePut(t, skill+"/extensions/b/arms.md", head+
				gatesliceAnchorLine("G")+"\n<!-- GATE_ARM: run \u00e9 | native | skip=a,b -->\n\n"+
				gatesliceAnchorLine("P")+"<!-- GATE_ARM: run | native -->\n"+
				gatesliceAnchorLine("B")+"<!-- GATE_ARM: run native -->\n"+
				gatesliceAnchorLine("C")+"<!-- GATE_ARM: run | 2 -->\n"+
				gatesliceAnchorLine("I")+"  <!-- GATE_ARM: run | native -->\n"+
				gatesliceAnchorLine("T")+"\t<!-- GATE_TYPES: planning -->\n<!-- GATE_ARM: run | native -->\n"+
				gatesliceAnchorLine("O")+"<!-- GATE_ARM: run | native -->\n<!-- GATE_TYPES: story -->\n"+
				gatesliceAnchorLine("S")+"<!-- GATE_TYPES: story, retro -->\n<!-- GATE_ARM: run | native -->\n"+
				gatesliceAnchorLine("L")+"prose\n")
			gateslicePut(t, skill+"/extensions/a.md", head+gatesliceAnchorLine("A"))
			gateslicePut(t, skill+"/extensions/README.md", head+gatesliceAnchorLine("R"))
			gateslicePut(t, skill+"/overrides/none.md", "shadows: steps/gate-validation.md#x\nprose\n")
			gateslicePut(t, away+"/extensions/z.md", head+gatesliceAnchorLine("Z"))

			for _, gateType := range []string{"planning", "story"} {
				for _, format := range []string{"plan", "json"} {
					same("--root", w.Root, "--type", gateType, "--format", format, "--done", "G,2")
				}
			}
			p, err := record.GateslicePlan(w, record.GatesliceRequest{Type: "planning", Done: []string{"G"}})
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, c := range p.ExtensionChecks {
				got[c.ID] = c.Arm + "/" + c.ArmError
			}
			want := map[string]string{"A": "/", "G": "run \u00e9/", "P": "run/", "B": "/no-match", "C": "/count", "I": "/indented",
				"T": "/types-indented", "O": "/order", "L": "/"}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("extension checks %v, want %v", got, want)
			}

			r := same("--root", w.Root, "--type", "planning", "--file", away+"/steps/gate-validation.md")
			if s := string(r.PrintedErr); !strings.Contains(s, "extensions/z.md -- checks Z\n") || strings.Contains(s, "a.md") {
				t.Errorf("layers of a file given by --file:\n%s", s)
			}
			// As written: relative, and with a "./" that is kept in the paths printed.
			gateslicePut(t, away+"/overrides/one.md", "shadows: steps/gate-validation.md\n"+gatesliceSmallGate("| universal | 9 |\n| planning | 1 |\n"))
			r = same("--root", w.Root, "--type", "planning", "--file", "./away/skill/steps/gate-validation.md")
			if !strings.Contains(string(r.PrintedErr), "manifest from ./away/skill/overrides/one.md -- 2 required") {
				t.Errorf("one override with a table:\n%s", r.PrintedErr)
			}
			gateslicePut(t, away+"/overrides/two.md", "shadows: steps/gate-validation.md\n"+gatesliceSmallGate("| universal | 9 |\n"))
			if r = same("--root", w.Root, "--type", "planning", "--file", away+"/steps/gate-validation.md"); r.Exit != 2 {
				t.Errorf("two overrides with a table: exit %d", r.Exit)
			}
		})
	}
}

// The layers are the ones beside the file the system opens. Through a linked steps directory, and after a
// ".." in the path, the path cut as text names another directory: its layers are not the gate file's.
func TestGatesliceLayersBesideTheFileOpened(t *testing.T) {
	w, _ := basetest.World(t)
	text := gatesliceSmallGate(gatesliceSmallRows, "1", "2", "7", "9")
	head := "---\nhooks: steps/gate-validation.md\ngate_types: [planning]\n---\n"
	far := w.Root + "/far/skill"
	gateslicePut(t, far+"/steps/gate-validation.md", text)
	gateslicePut(t, far+"/extensions/z.md", head+gatesliceAnchorLine("Z"))
	// Beside the link, where the text points: another skill's layer.
	gateslicePut(t, w.Root+"/lnk/extensions/d.md", head+gatesliceAnchorLine("D"))
	if err := os.Symlink(far+"/steps", w.Root+"/lnk/steps"); err != nil {
		t.Fatal(err)
	}
	// Under the steps directory, where the text of a path with ".." points.
	gateslicePut(t, far+"/steps/extensions/d.md", head+gatesliceAnchorLine("D"))
	if err := os.MkdirAll(far+"/steps/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{
		w.Root + "/lnk/steps/gate-validation.md",
		"lnk/steps/gate-validation.md",
		far + "/steps/sub/../gate-validation.md",
		"far/skill/steps/sub/../gate-validation.md",
	} {
		r := base.Call(w, record.GatesliceVerb, "--root", w.Root, "--type", "planning", "--file", file)
		if s := string(r.PrintedErr); r.Exit != 0 || !strings.Contains(s, "extensions/z.md -- checks Z\n") || strings.Contains(s, "d.md") {
			t.Errorf("--file %s: exit %d\n%s", file, r.Exit, s)
		}
	}
	// The spelling is kept where the text names the directory the system resolves.
	gateslicePut(t, far+"/overrides/one.md", "shadows: steps/gate-validation.md\n"+gatesliceSmallGate("| universal | 9 |\n| planning | 1 |\n"))
	r := base.Call(w, record.GatesliceVerb, "--root", w.Root, "--type", "planning", "--file", "./far/skill/steps/gate-validation.md")
	if s := string(r.PrintedErr); r.Exit != 0 || !strings.Contains(s, "manifest from ./far/skill/overrides/one.md -- ") {
		t.Errorf("a plain relative path: exit %d\n%s", r.Exit, s)
	}
	r = base.Call(w, record.GatesliceVerb, "--root", w.Root, "--type", "planning", "--file", "lnk/steps/gate-validation.md")
	if s := string(r.PrintedErr); r.Exit != 0 || !strings.Contains(s, "manifest from lnk/steps/../overrides/one.md -- ") {
		t.Errorf("through the link: exit %d\n%s", r.Exit, s)
	}
}

func TestGatesliceRefusalsAsShell(t *testing.T) {
	_, answers := gatesliceKept(t)
	gatesliceAllKept(t, answers, []string{"distribution", "installed"})
	for name, opts := range gatesliceLayouts() {
		t.Run(name, func(t *testing.T) {
			w, _ := basetest.World(t, opts...)
			same := gatesliceShell(t, w, answers)
			put := func(f, text string) string {
				gateslicePut(t, w.Root+"/x/steps/"+f, text)
				return w.Root + "/x/steps/" + f
			}
			good := put("good.md", gatesliceSmallGate(gatesliceSmallRows, "1", "2", "7", "9"))
			for _, args := range [][]string{
				{"--type", "planning"}, // no gate file under the root
				{"--type", "planning", "--file", w.Root + "/gone.md"},
				{"--file", good},
				{"--file", good, "--type", ""},
				{"--file", good, "--type", "nope"},
				{"--file", good, "--type", "it's"},
				{"--file", good, "--type", "universal"},
				{"--file", good, "--type", "planning", "--format", "yaml"},
				{"--file", good, "--type", "nope", "--format", ""},
				{"--file", put("anchor.md", gatesliceSmallGate(gatesliceSmallRows, "1", "9")), "--type", "planning"},
				{"--file", put("none.md", gatesliceSmallGate(gatesliceSmallRows)), "--type", "planning"},
				{"--file", put("empty.md", ""), "--type", "planning"},
				{"--file", put("table.md", "### 1\n"+gatesliceAnchorLine("1")), "--type", "planning"},
				{"--file", put("rows.md", gatesliceSmallGate("", "1")), "--type", "planning"},
				{"--file", put("universal.md", gatesliceSmallGate("| planning | 1 |\n", "1")), "--type", "planning"},
			} {
				if r := same(append([]string{"--root", w.Root}, args...)...); r.Exit != 2 || len(r.Printed) != 0 {
					t.Errorf("%q: exit %d, printed %q", args, r.Exit, r.Printed)
				}
			}
			for _, args := range [][]string{{"--type"}, {"--type=planning"}, {"planning"}} {
				if r := same(args...); r.Exit != 2 {
					t.Errorf("%q: exit %d", args, r.Exit)
				}
			}
			if r := same("--root", w.Root, "--file", good, "--type", "planning"); r.Exit != 0 {
				t.Errorf("the good file: exit %d", r.Exit)
			}
			// Not the shell's answers: help is the usage line; a plan with an unreadable layer is a refusal.
			if r := base.Call(w, record.GatesliceVerb, "--help"); r.Exit != 2 || !strings.HasPrefix(string(r.PrintedErr), "usage: record gate-slice --type") {
				t.Errorf("--help: %d %s", r.Exit, r.PrintedErr)
			}
			if r := base.Call(w, record.GatesliceVerb, "--type", "planning", "--file", w.Root+"/x/steps"); r.Exit != 2 {
				t.Errorf("a directory as the gate file: exit %d", r.Exit)
			}
			if err := os.MkdirAll(w.Root+"/x/extensions", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("gone", w.Root+"/x/extensions/dangling.md"); err != nil {
				t.Fatal(err)
			}
			r := base.Call(w, record.GatesliceVerb, "--type", "planning", "--file", good)
			if r.Exit != 2 || len(r.Printed) != 0 || !strings.Contains(string(r.PrintedErr), "extensions/dangling.md cannot be read") {
				t.Errorf("an unreadable layer: exit %d, %q, %s", r.Exit, r.Printed, r.PrintedErr)
			}
		})
	}
}
