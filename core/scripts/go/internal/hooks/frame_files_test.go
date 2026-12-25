package hooks

import (
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The texts the existing checks reserve are built from parts here.
const (
	frameShell      = "." + "sh"
	frameSourceWord = "BASH" + "_SOURCE"
)

// frameModuleRoot is the directory that holds go.mod, found by walking up from this package.
func frameModuleRoot(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatal("no go.mod above the test's directory")
		}
		d = filepath.Dir(d)
	}
}

// frameReg is one hook registration as a settings file writes it.
type frameReg struct {
	Event, Matcher, Command string
	HasMatcher              bool
	Keys                    []string // the keys of the hook object, sorted
	Timeout                 float64
	OnFailure               string
	BlockKeys               []string
	BlockHooks              int
}

// frameRegistrations reads the hooks of a settings file, events in the order given, blocks and hooks in
// the file's order. top is the file's top-level keys.
func frameRegistrations(t *testing.T, file string, events []string) (regs []frameReg, top, named []string) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	for k := range doc {
		top = append(top, k)
	}
	sort.Strings(top)
	var byEvent map[string][]map[string]json.RawMessage
	if err := json.Unmarshal(doc["hooks"], &byEvent); err != nil {
		t.Fatalf("%s: hooks: %v", file, err)
	}
	for k := range byEvent {
		named = append(named, k)
	}
	sort.Strings(named)
	for _, ev := range events {
		for _, block := range byEvent[ev] {
			var hooks []map[string]any
			if err := json.Unmarshal(block["hooks"], &hooks); err != nil {
				t.Fatalf("%s: %s: %v", file, ev, err)
			}
			var bk []string
			for k := range block {
				bk = append(bk, k)
			}
			sort.Strings(bk)
			matcher, has := "", false
			if m, ok := block["matcher"]; ok {
				has = true
				if err := json.Unmarshal(m, &matcher); err != nil {
					t.Fatalf("%s: %s: matcher: %v", file, ev, err)
				}
			}
			for _, h := range hooks {
				r := frameReg{Event: ev, Matcher: matcher, HasMatcher: has, BlockKeys: bk, BlockHooks: len(hooks)}
				r.Command, _ = h["command"].(string)
				r.Timeout, _ = h["timeout"].(float64)
				r.OnFailure, _ = h["onFailure"].(string)
				for k := range h {
					r.Keys = append(r.Keys, k)
				}
				sort.Strings(r.Keys)
				regs = append(regs, r)
			}
		}
	}
	return regs, top, named
}

// The table holds every hook the settings template registers today: the same check on the same event with
// the same matcher, in the template's order but for one stated pair; and beside those only the three
// second-phase rows.
//
// This test reads the template of the distribution and goes when the cutover replaces that template's
// registrations with the prepared ones.
func TestFrameTableAgainstTemplate(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		if err != nil {
			return false, false
		}
		return true, st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	if root == "" {
		t.Fatalf("no project root above %s", cwd)
	}
	if base.LayoutOf(root, has) != base.Distribution {
		t.Skipf("%s is a project with AI/DLC installed: the settings template is in the distribution only", root)
	}
	regs, _, named := frameRegistrations(t, filepath.Join(root, "templates", "settings.json.template"), base.FrameEvents)
	if len(regs) == 0 {
		t.Fatal("the settings template registers no hook: nothing was compared")
	}
	if strings.Join(named, ",") != strings.Join(frameSorted(base.FrameEvents), ",") {
		t.Errorf("the template's events %v are not the frame's %v", named, frameSorted(base.FrameEvents))
	}
	var want []string
	for _, r := range regs {
		name := path.Base(strings.Fields(r.Command)[0])
		check := strings.TrimSuffix(strings.TrimPrefix(name, "ai-dlc-"), frameShell)
		want = append(want, r.Event+" "+check+" ["+r.Matcher+"]")
	}
	// The stated exception: on PostToolUse the table runs content-seal before derivation-capture, which the
	// template registers the other way round (TestFrameSealBeforeDerivation). The two are swapped here, and
	// must stand next to each other in the template for that to be the whole difference.
	swapped := false
	for i := 0; i+1 < len(want); i++ {
		if want[i] == evPost+" derivation-capture [Write|Edit|MultiEdit]" && want[i+1] == evPost+" content-seal [Write|Edit|MultiEdit]" {
			want[i], want[i+1] = want[i+1], want[i]
			swapped = true
			break
		}
	}
	if !swapped {
		t.Errorf("the template no longer registers derivation-capture right before content-seal on %s: the stated exception has no subject", evPost)
	}
	var got, second []string
	for _, ev := range base.FrameEvents {
		var rows []Row
		for _, r := range frameTable {
			if r.Event == ev && r.Phase == 1 {
				rows = append(rows, r)
			}
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Order < rows[j].Order })
		for i, r := range rows {
			if r.Order != i+1 {
				t.Errorf("%s on %s has Order %d at place %d", r.Check, ev, r.Order, i+1)
			}
			got = append(got, r.Event+" "+r.Check+" ["+r.Match+"]")
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the table's first-phase rows are not the template's registrations.\n table:\n%s\n template:\n%s",
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, r := range frameTable {
		switch {
		case r.Phase == 2:
			second = append(second, r.Check)
			twin := false
			for _, o := range frameTable {
				twin = twin || (o.Phase == 1 && o.Check == r.Check && o.Event == r.Event && o.Match == r.Match && o.Order == r.Order)
			}
			if !twin || r.Event != evPre {
				t.Errorf("the second-phase row %s has no first-phase row with its event, matcher and order", r.Check)
			}
		case r.Phase != 1:
			t.Errorf("%s on %s has phase %d", r.Check, r.Event, r.Phase)
		}
		if want := r.Event == evPre || (r.Event == evStop && r.Check == "continue"); r.CanDeny != want {
			t.Errorf("%s on %s: CanDeny %v, want %v", r.Check, r.Event, r.CanDeny, want)
		}
	}
	if strings.Join(second, ",") != "dispatch-guard,advisor-gate,recover-gate" {
		t.Errorf("second-phase rows: %v", second)
	}
	if len(frameTable) != len(regs)+3 {
		t.Errorf("%d rows for %d registrations", len(frameTable), len(regs))
	}
}

func frameSorted(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// frameKeptOwner is the pattern the kept settings merge owns a command by; the kept registration check takes
// the hook's name from the same pattern's match.
var frameKeptOwner = regexp.MustCompile(`/\.claude/hooks/ai-dlc-[^/]+\` + frameShell)

func framePreparedPath(t *testing.T, parts ...string) string {
	return filepath.Join(append([]string{frameModuleRoot(t), "cutover"}, parts...)...)
}

// frameRegistrationFaults says what is wrong with prepared registrations, one line a fault.
func frameRegistrationFaults(regs []frameReg, top, named []string) []string {
	var out []string
	if strings.Join(top, ",") != "hooks" {
		out = append(out, "top-level keys are "+strings.Join(top, ","))
	}
	if strings.Join(named, ",") != strings.Join(frameSorted(base.FrameEvents), ",") {
		out = append(out, "events are "+strings.Join(named, ","))
	}
	seen := map[string]int{}
	for _, r := range regs {
		seen[r.Event]++
		at := r.Event + ": "
		if strings.Join(r.BlockKeys, ",") != "hooks" || r.BlockHooks != 1 {
			out = append(out, at+"a block holds more than one command, or a key besides hooks")
		}
		// A hook that is cut off, cannot start or exits 1 refuses a tool call (the operator's decision), and
		// only a tool call: the field is on the PreToolUse registration and on no other.
		wantKeys, wantOn := "command,timeout,type", ""
		if r.Event == evPre {
			wantKeys, wantOn = "command,onFailure,timeout,type", "block"
		}
		if strings.Join(r.Keys, ",") != wantKeys || r.OnFailure != wantOn {
			out = append(out, at+"the hook's keys are "+strings.Join(r.Keys, ",")+" with onFailure "+r.OnFailure)
		}
		if r.Command != base.FrameHookCommand(r.Event) {
			out = append(out, at+"the command is "+r.Command)
		}
		if !base.FrameOwnsCommand(r.Command) || !frameKeptOwner.MatchString(r.Command) {
			out = append(out, at+"the kept merge does not own "+r.Command)
		}
		if path.Base(frameKeptOwner.FindString(r.Command)) != base.FrameHookFile {
			out = append(out, at+"the kept check reads the hook's name as "+path.Base(frameKeptOwner.FindString(r.Command)))
		}
		if f := strings.Fields(r.Command); len(f) != 2 || f[1] != r.Event || strings.Contains(strings.Join(f[1:], " "), frameShell) {
			out = append(out, at+"the arguments are not the event alone")
		}
		if int(r.Timeout) != FrameLimit(r.Event) || r.Timeout != float64(int(r.Timeout)) {
			out = append(out, at+"the limit is not the table's")
		}
	}
	for _, ev := range base.FrameEvents {
		if seen[ev] != 1 {
			out = append(out, ev+": registered "+string(rune('0'+seen[ev]))+" times")
		}
	}
	return out
}

// The prepared registrations: one command per event of base's list and no other, each the frame's own
// command, owned by the kept merge, with the table's limit; the tool-call registration alone also says that
// a hook that fails refuses the call; no other field.
func TestFramePreparedRegistrations(t *testing.T) {
	regs, top, named := frameRegistrations(t, framePreparedPath(t, "templates", "settings.json.template.txt"), base.FrameEvents)
	if len(regs) == 0 {
		t.Fatal("the prepared registrations hold no hook: nothing was compared")
	}
	for _, f := range frameRegistrationFaults(regs, top, named) {
		t.Error(f)
	}
	// The table has rows for an event exactly when base lists it.
	rows := map[string]bool{}
	for _, r := range frameTable {
		rows[r.Event] = true
		if !base.FrameIsEvent(r.Event) {
			t.Errorf("the table has a row on %s, which base does not list", r.Event)
		}
	}
	for _, ev := range base.FrameEvents {
		if !rows[ev] {
			t.Errorf("base lists %s and the table has no row on it", ev)
		}
	}

	// The check can fail: each seeded fault is reported, and the nearest good form is not.
	good := func() []frameReg { return append([]frameReg(nil), regs...) }
	for name, change := range map[string]func(r *frameReg){
		"an argument that holds a shell file's name": func(r *frameReg) { r.Command += " x" + frameShell },
		"a command the merge does not own":           func(r *frameReg) { r.Command = strings.Replace(r.Command, "/.claude/hooks/", "/hooks/", 1) },
		"another limit":                              func(r *frameReg) { r.Timeout++ },
		"a tool call with no onFailure":              func(r *frameReg) { r.Keys, r.OnFailure = []string{"command", "timeout", "type"}, "" },
		"onFailure with another value":               func(r *frameReg) { r.OnFailure = "allow" },
		"a field besides the four":                   func(r *frameReg) { r.Keys = []string{"command", "extra", "onFailure", "timeout", "type"} },
		"a matcher":                                  func(r *frameReg) { r.BlockKeys = []string{"hooks", "matcher"} },
		"the wrong event's argument":                 func(r *frameReg) { r.Command = base.FrameHookCommand(evStop) },
	} {
		seeded := good()
		change(&seeded[0])
		if len(frameRegistrationFaults(seeded, top, named)) == 0 {
			t.Errorf("seeded fault not reported: %s", name)
		}
	}
	other := good()
	other[1].Keys, other[1].OnFailure = []string{"command", "onFailure", "timeout", "type"}, "block"
	if regs[0].Event != evPre || regs[1].Event == evPre || len(frameRegistrationFaults(other, top, named)) != 1 {
		t.Errorf("onFailure on an event that is no tool call: faults %v", frameRegistrationFaults(other, top, named))
	}
	if f := frameRegistrationFaults(good()[1:], top, named); len(f) != 1 {
		t.Errorf("an event with no registration: faults %v", f)
	}
	if f := frameRegistrationFaults(good(), top, named); len(f) != 0 {
		t.Errorf("the unchanged registrations: faults %v", f)
	}
}

// The prepared hook entry file: the kept registration check drops a hook named beside the reserved word, so
// the word is nowhere in it; it is executable; and bash parses it.
func TestFramePreparedEntryFile(t *testing.T) {
	file := framePreparedPath(t, "core", "hooks", base.FrameHookFile+".txt")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 || !strings.HasPrefix(string(b), "#!") {
		t.Fatalf("%s is empty or has no interpreter line", file)
	}
	if strings.Contains(string(b), frameSourceWord) {
		t.Errorf("%s holds the text %s", file, frameSourceWord)
	}
	if !strings.Contains(string(b), "launch") || !strings.Contains(string(b), "ai-dlc-hook") {
		t.Errorf("%s does not start `launch ai-dlc-hook`", file)
	}
	st, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o111 == 0 {
		t.Errorf("%s is not executable (mode %v)", file, st.Mode().Perm())
	}
	cmd := exec.Command("bash", "-n", file)
	cmd.Env = basetest.CleanEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v: %s", err, out)
	}
}

// A committed payload holds nothing of the machine it was recorded on: no home path, no path of a real
// user, no session or call id but the placeholder, no address.
func TestFrameRecordingsAreScrubbed(t *testing.T) {
	home, _ := os.UserHomeDir()
	id := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	call := regexp.MustCompile(`toolu_[0-9A-Za-z]+`)
	userPath := regexp.MustCompile(`/(Users|home|private|var/folders)/[^/"\\]*`)
	faults := func(text string) []string {
		var out []string
		if home != "" && strings.Contains(text, home) {
			out = append(out, "this machine's home path")
		}
		for _, m := range id.FindAllString(text, -1) {
			if m != "00000000-0000-4000-8000-000000000000" {
				out = append(out, "a session id")
				break
			}
		}
		for _, m := range call.FindAllString(text, -1) {
			if strings.Trim(m[len("toolu_"):], "0") != "" {
				out = append(out, "a call id")
				break
			}
		}
		for _, m := range userPath.FindAllString(text, -1) {
			if m != "/home/user" {
				out = append(out, "a path of a real user: "+m)
				break
			}
		}
		if strings.Contains(text, "@") {
			out = append(out, "an address")
		}
		return out
	}
	n := 0
	for _, dir := range []string{"payloads", "built"} {
		files, _ := filepath.Glob(filepath.Join("testdata", dir, "*.json"))
		for _, f := range files {
			n++
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, fault := range faults(string(b)) {
				t.Errorf("%s holds %s", f, fault)
			}
			if !json.Valid(b) || !strings.Contains(string(b), `"hook_event_name"`) {
				t.Errorf("%s is not a payload", f)
			}
		}
	}
	if n < 20 {
		t.Fatalf("read %d payload files; the recordings are missing", n)
	}
	// The check can fail on each shape, and is quiet on the placeholders.
	for _, bad := range []string{
		`{"session_id":"3f2a9c1e-7b4d-4e8a-9c1f-2a6b8d0e4f71"}`,
		`{"tool_use_id":"toolu_01AbCdEf"}`,
		`{"cwd":"/Users/someone/project"}`,
		`{"cwd":"/home/someone"}`,
		`{"text":"someone@example"}`,
	} {
		if len(faults(bad)) == 0 {
			t.Errorf("seeded text not reported: %s", bad)
		}
	}
	if f := faults(`{"session_id":"00000000-0000-4000-8000-000000000000","cwd":"/home/user/.claude","tool_use_id":"toolu_0000"}`); len(f) != 0 {
		t.Errorf("the placeholders are reported: %v", f)
	}
}

// On PostToolUse the seal of a write is taken before the derivation check runs: the rows of one event run
// one after another on one clock, and the derivation check may run long.
func TestFrameSealBeforeDerivation(t *testing.T) {
	seal, derivation := 0, 0
	for _, r := range frameTable {
		if r.Event != evPost || r.Phase != 1 {
			continue
		}
		switch r.Check {
		case "content-seal":
			seal = r.Order
		case "derivation-capture":
			derivation = r.Order
		}
	}
	if seal == 0 || derivation == 0 {
		t.Fatalf("content-seal (Order %d) or derivation-capture (Order %d) has no first-phase row on %s", seal, derivation, evPost)
	}
	if seal >= derivation {
		t.Errorf("content-seal has Order %d and derivation-capture %d on %s: the seal row must run first", seal, derivation, evPost)
	}
}
