package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const tFloorMet = "claude-code_2-1-300_agent"

// tFloorNew is a project with one rule file of ours, a harness above the floor and a home of its own.
func tFloorNew(t *testing.T, opts ...basetest.Option) *tRec {
	t.Helper()
	t.Setenv("HOME", t.TempDir()) // a program started without a home of its own finds this one, never the user's
	x := tRecNew(t, opts...)
	x.put(lifeFloorRules+"/ai-dlc-a.md", "r\n")
	x.c.SetEnv("AI_AGENT", tFloorMet)
	x.c.SetEnv("HOME", filepath.Join(x.w.Root, "home"))
	return x
}

func tFloorPayload(source string) Payload {
	return Payload{Event: evStart, Source: source, SessionID: "s-1", ContextLeft: FrameContextCap}
}

// tFloorStub puts a program of that name first on the path.
func tFloorStub(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/bash\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

// At every kind of start, in both layouts, a project with a rule file of ours gets one contract under a marker
// whose nonce is stored, and nothing else when the floor is met.
func TestLifeRulesFloorContract(t *testing.T) {
	for _, source := range []string{"startup", "resume", "clear", "compact"} {
		tRecBoth(t, func(t *testing.T, x *tRec) {
			x.put(lifeFloorRules+"/ai-dlc-a.md", "r\n")
			x.c.SetEnv("AI_AGENT", tFloorMet)
			a := lifeFloorRow(x.w, tFloorPayload(source))
			nonce, err := record.ProvenanceNonce(x.w)
			want := record.ProvenanceMarker("ai-dlc-rules-floor", evStart, nonce) + "\n" + lifeContract(lifeRecoverFromRoot(x.w, record.ProvenancePath(x.w)))
			if err != nil || a.Context != want || a.Message != "" {
				t.Errorf("%s: %q, message %q", source, a.Context, a.Message)
			}
		})
	}
	// No rule file of ours: nothing. A directory that cannot be listed: said.
	x := tRecNew(t)
	if a := lifeFloorRow(x.w, tFloorPayload("startup")); a.Context != "" || a.Message != "" {
		t.Errorf("no rules directory: %+v", a)
	}
	x.put(lifeFloorRules+"/other.md", "r\n")
	x.put(lifeFloorRules+"/ai-dlc-a.txt", "r\n")
	if a := lifeFloorRow(x.w, tFloorPayload("startup")); a.Context != "" || a.Message != "" {
		t.Errorf("no rule file: %+v", a)
	}
	if os.Getuid() != 0 {
		dir := filepath.Join(x.w.Root, lifeFloorRules)
		os.Chmod(dir, 0)
		defer os.Chmod(dir, 0o755)
		a := lifeFloorRow(x.w, tFloorPayload("startup"))
		tRecWant(t, "unlisted", a.Context, "UNRESOLVED", "could not be listed", "PROVENANCE CONTRACT")
	}
}

func TestLifeRulesFloorVersion(t *testing.T) {
	for version, want := range map[string][2]bool{
		"2.0.64": {true, true}, "2.0.63": {false, true}, "2.1.0": {true, true}, "1.99.99": {false, true}, "3.0.0": {true, true}, "10.0.0": {true, true},
		"": {}, "2.0": {}, "2.0.64.1": {}, "2.0.x": {}, "2.0.6\u0664": {}, "2.0.64\n": {}, "99999999999999999999.0.0": {}, "-2.0.64": {},
	} {
		if met, known := lifeFloorMet(version); met != want[0] || known != want[1] {
			t.Errorf("%q: met %v, known %v", version, met, known)
		}
	}
	for agent, want := range map[string]string{
		"claude-code_2-1-226_agent": "2.1.226", "claude-code_2-1-3-beta_agent": "2.1.3", "claude-code_2-1_agent": "", "claude-code_x_agent": "",
		"other_2-1-3_agent": "", "claude-code_2-1-3": "", "": "", "claude-code_2-1-3\u00a0_agent": "2.1.3", "claude-code_2\t1-3_agent": "",
	} {
		if got := lifeFloorAgentVersion(agent); got != want {
			t.Errorf("%q: %q", agent, got)
		}
	}
}

// The variable is asked first, then the program with a bound; what neither tells is said.
func TestLifeRulesFloorAsked(t *testing.T) {
	x := tFloorNew(t)
	var asked []base.Cmd
	answer := base.Out{}
	run := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "claude" {
			asked = append(asked, c)
			return answer
		}
		return run(c)
	}
	lifeFloorRow(x.w, tFloorPayload("startup"))
	if len(asked) != 0 {
		t.Error("the program was asked although the variable answers")
	}
	x.c.SetEnv("AI_AGENT", "claude-code_new_agent")
	for _, c := range []struct {
		name string
		out  base.Out
		say  string // "" for nothing about the floor
	}{
		{"above", base.Out{Stdout: []byte("2.1.300 (Claude Code)\n")}, ""},
		{"below", base.Out{Stdout: []byte("1.0.9 (Claude Code)\n")}, "RULES FLOOR NOT MET -- an installed rule file is INERT. Claude Code 1.0.9 is below 2.0.64"},
		{"no version", base.Out{Stdout: []byte("soon\n")}, "UNRESOLVED"},
		{"failed", base.Out{Stdout: []byte("2.1.300\n"), Exit: 1}, "UNRESOLVED"},
		{"hung", base.Out{Stdout: []byte("2.1.300\n"), Err: base.ErrTimeout}, "UNRESOLVED"},
		{"not there", base.Out{Exit: -1, Err: errors.New("not found")}, "UNRESOLVED"},
	} {
		asked, answer = nil, c.out
		a := lifeFloorRow(x.w, tFloorPayload("clear"))
		if len(asked) != 1 || asked[0].Timeout != 10*time.Second || len(asked[0].Argv) != 2 || asked[0].Argv[1] != "--version" {
			t.Errorf("%s: asked %+v", c.name, asked)
		}
		if c.say == "" {
			tRecNot(t, c.name, a.Context, "RULES FLOOR")
			continue
		}
		tRecWant(t, c.name, a.Context, c.say, "ai-dlc-a.md", "PROVENANCE CONTRACT")
	}
}

// Every text about the floor keeps the block inside its room, however many rule files there are, and never at
// the contract's cost.
func TestLifeRulesFloorRoom(t *testing.T) {
	var files []string
	for i := 0; i < 200; i++ {
		files = append(files, fmt.Sprintf("ai-dlc-%03d-a-rule-file-with-a-name.md", i))
	}
	contract := lifeContract(record.OutputName + "/x")
	for version, say := range map[string]string{"1.0.0": "NOT MET", "": "UNRESOLVED", "2.1.0": ""} {
		got := lifeFloorBody(contract, version, files, false, lifeFloorRoom)
		if n := lifeRecoverLen(got); n > lifeFloorRoom || !strings.HasPrefix(got, contract) || say != "" && n < lifeFloorRoom-100 {
			t.Errorf("%q: %d characters", version, n)
		}
		tRecWant(t, version, got, say)
		if say != "" {
			tRecWant(t, version, got, files[0]+", "+files[1], " more")
		}
		got = lifeFloorBody(contract, version, files, false, 10)
		if !strings.HasPrefix(got, contract) {
			t.Errorf("%q: the contract gave way", version)
		}
		if say != "" {
			tRecWant(t, version, got, say, "200 rule file(s)")
		}
	}
	got := lifeFloorBody(contract, "1.0.0", files[:2], false, lifeFloorRoom)
	tRecWant(t, "two", got, files[0]+", "+files[1]+". Rule 23")
	exact := lifeRecoverLen(got)
	if lifeFloorBody(contract, "1.0.0", files[:2], false, exact) != got || !strings.Contains(lifeFloorBody(contract, "1.0.0", files[:2], false, exact-1), files[0]+" and 1 more") {
		t.Error("the names are not cut at one character over the room")
	}

	// A row that has less than its room leaves the last character free.
	z := tFloorNew(t)
	z.c.SetEnv("AI_AGENT", "claude-code_1-0-0_agent")
	z.put(lifeFloorRules+"/ai-dlc-b.md", "r\n")
	p := tFloorPayload("clear")
	n := lifeRecoverLen(lifeFloorRow(z.w, p).Context)
	for left, names := range map[int]string{n + 1: "ai-dlc-a.md, ai-dlc-b.md.", n: "ai-dlc-a.md and 1 more."} {
		p.ContextLeft = left
		tRecWant(t, fmt.Sprint("left ", left), lifeFloorRow(z.w, p).Context, names)
	}

	// As a row, with files on disk and a name that holds a line end and no UTF-8 letter.
	x := tFloorNew(t)
	x.c.SetEnv("AI_AGENT", "claude-code_1-0-0_agent")
	for _, f := range append([]string{"ai-dlc-\n`b.md"}, files...) {
		x.put(lifeFloorRules+"/"+f, "r\n")
	}
	a := lifeFloorRow(x.w, tFloorPayload("clear"))
	if n := lifeRecoverLen(a.Context); n > lifeFloorRoom || strings.Count(a.Context, "\n") != 2 {
		t.Errorf("%d characters:\n%s", n, a.Context)
	}
}

// The session's copy of the agent definitions is taken when the process starts, and at no other start.
func TestLifeRulesFloorDefinitions(t *testing.T) {
	x := tFloorNew(t)
	x.c.SetNow(time.Now())
	x.put(".claude/agents/dev.md", "one")
	copied := func() string {
		body, _, err := record.AgentDefSnapRead(x.w, "s-1", "dev")
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	for _, c := range []struct{ source, body, want string }{
		{"clear", "one", ""}, {"compact", "one", ""}, {"", "one", ""}, {"startup", "one", "one"}, {"compact", "two", "one"}, {"clear", "two", "one"}, {"resume", "two", "two"},
	} {
		x.put(".claude/agents/dev.md", c.body)
		if a := lifeFloorRow(x.w, tFloorPayload(c.source)); a.Message != "" || copied() != c.want {
			t.Errorf("%q: copied %q, message %q", c.source, copied(), a.Message)
		}
	}
	// Another session's old copy goes, and an id that is no name writes nothing.
	old, _ := record.AgentDefSnapDir(x.w.Root, "s-old")
	x.put(old+"/dev.md", "x")
	os.Chtimes(old, time.Now().Add(-8*24*time.Hour), time.Now().Add(-8*24*time.Hour))
	p := tFloorPayload("startup")
	p.SessionID = "s\u00e4/.."
	lifeFloorRow(x.w, p)
	if _, err := os.Stat(old); err != nil {
		t.Error("a start with no usable id touched the copies")
	}
	lifeFloorRow(x.w, tFloorPayload("startup"))
	if _, err := os.Stat(old); err == nil {
		t.Error("the old copy is still there")
	}
	// A definition that cannot be copied is said, and the start goes on.
	os.Mkdir(filepath.Join(x.w.Root, ".claude/agents/dir.md"), 0o755)
	a := lifeFloorRow(x.w, tFloorPayload("startup"))
	tRecWant(t, "message", a.Message, "agent definitions is not whole", "dir.md")
	tRecWant(t, "context", a.Context, "PROVENANCE CONTRACT")
}

func TestLifeRulesFloorInstalled(t *testing.T) {
	entry := func(scope, project, path string) string {
		return `{"scope":"` + scope + `","projectPath":"` + project + `","installPath":"` + path + `","version":"1.0"}`
	}
	list := func(entries ...string) string {
		return `{"version":2,"plugins":{"context-mode@context-mode":[` + strings.Join(entries, ",") + `]}}`
	}
	for _, c := range []struct {
		name, data string
		users      int
		path       string
		bad        bool
	}{
		{"user", list(entry("user", "", "/u")), 1, "/u", false},
		{"managed", list(entry("managed", "", "/m")), 1, "/m", false},
		{"first in the file's order", list(entry("project", "/p", "/a"), entry("user", "", "/u")), 1, "/a", false},
		{"another project's", list(entry("project", "/q", "/a"), entry("user", "", "/u")), 1, "/u", false},
		{"another project's alone", list(entry("project", "/q", "/a")), 0, "", false},
		{"the project's real name", list(entry("local", "/real", "/a")), 0, "/a", false},
		{"in other letters", list(entry("local", "/P", "/a")), 0, "", false},
		{"no path in it", list(`{"scope":"project"}`), 0, "", false},
		{"none", `{"version":2,"plugins":{}}`, 0, "", false},
		{"another version", `{"version":3,"plugins":{}}`, 0, "", true},
		{"no plugins", `{"version":2}`, 0, "", true},
		{"no JSON", "\x00\xff", 0, "", true},
		{"empty", "", 0, "", true},
	} {
		got, err := lifeFloorInstalled([]byte(c.data), "/p", "/real", "")
		if (err != nil) != c.bad || got.Users != c.users || got.Path != c.path || got.Active != (c.path != "") {
			t.Errorf("%s: %+v, %v", c.name, got, err)
		}
	}
	for text, want := range map[string]bool{
		`{"enabledPlugins":{"context-mode@context-mode":false}}`: true, `{"enabledPlugins":{"context-mode@context-mode":true}}`: false,
		`{"enabledPlugins":{"context-mode@context-mode":"false"}}`: false, `{}`: false, "": false, "\xff": false,
	} {
		if lifeFloorOff([]byte(text)) != want {
			t.Errorf("settings %q", text)
		}
	}
	for v, want := range map[string]string{"2.2.24": "2.2.24", "": "unknown", "2 3": "unknown", "2\t": "unknown", "\u00e4": "unknown", "1\x00": "unknown", "1\n": "unknown"} {
		if got := lifeFloorVersionWord(v); got != want {
			t.Errorf("version %q: %q", v, got)
		}
	}
}

func TestLifeRulesFloorVerdict(t *testing.T) {
	const none, failed, left, cut = lifeFloorNoRun, lifeFloorFailed, lifeFloorLeft, lifeFloorCutIt
	for _, c := range []struct {
		did  []lifeFloorDid // the run with an offset, the bare one, the Bash one
		want string
		runs int
	}{
		{[]lifeFloorDid{left, cut, none}, lifeFloorClean, 2}, {[]lifeFloorDid{cut, cut, none}, lifeFloorCut, 2}, {[]lifeFloorDid{cut, left, none}, lifeFloorCut, 2},
		{[]lifeFloorDid{cut, failed, none}, lifeFloorCut, 2}, {[]lifeFloorDid{failed, cut, none}, lifeFloorUnresolved, 2}, {[]lifeFloorDid{left, failed, none}, lifeFloorUnresolved, 2},
		{[]lifeFloorDid{left, left, cut}, lifeFloorNoCut, 3}, {[]lifeFloorDid{left, left, left}, lifeFloorUnresolved, 3}, {[]lifeFloorDid{left, left, failed}, lifeFloorUnresolved, 3},
		{[]lifeFloorDid{none, cut, cut}, "", 1}, {[]lifeFloorDid{cut, none, cut}, "", 2}, {[]lifeFloorDid{left, left, none}, "", 3},
	} {
		var events []string
		verdict, why := lifeFloorCheck(func(event []byte) lifeFloorAnswer {
			var e struct {
				Tool  string         `json:"tool_name"`
				Input map[string]any `json:"tool_input"`
			}
			if err := json.Unmarshal(event, &e); err != nil || len(event) < 100000 {
				t.Fatalf("event of %d bytes: %v", len(event), err)
			}
			events = append(events, fmt.Sprint(e.Tool, " ", e.Input["offset"]))
			return lifeFloorAnswer{c.did[len(events)-1], "why"}
		})
		if verdict != c.want || len(events) != c.runs || verdict == "" && why != "why" {
			t.Errorf("%v: %q (%q) after %v", c.did, verdict, why, events)
		}
		if want := []string{"Read 1", "Read <nil>", "Bash <nil>"}[:c.runs]; strings.Join(events, ",") != strings.Join(want, ",") {
			t.Errorf("%v: asked %v", c.did, events)
		}
	}
	for _, c := range []struct {
		out  base.Out
		want lifeFloorDid
	}{
		{base.Out{Err: base.ErrTimeout}, none}, {base.Out{Err: errors.New("x"), Exit: -1}, none}, {base.Out{Exit: 1, Stdout: []byte(`"updatedToolOutput"`)}, failed},
		{base.Out{Stderr: []byte("x"), Stdout: []byte(`"updatedToolOutput"`)}, failed}, {base.Out{Stdout: []byte(`{"updatedToolOutput":1}`)}, cut}, {base.Out{}, left},
	} {
		if got := lifeFloorAnswerOf(c.out, time.Second).Did; got != c.want {
			t.Errorf("%+v: %v", c.out, got)
		}
	}
	const build = "1.0 aa-7"
	for text, want := range map[string]string{
		build + " clean\n": "clean", build + " cut": "cut", build + " nocut\n": "nocut", build + " unresolved\n": "unresolved", build + " fine\n": "", build + " clean\nx\n": "",
		"1.1 aa-7 clean\n": "", " " + build + " clean\n": "", build + " clean \n": "", build + "\u00a0clean\n": "", build + "\tclean\n": "", build + " clean\x00\n": "", "clean": "", "": "",
	} {
		if got := lifeFloorRecorded([]byte(text), build); got != want {
			t.Errorf("record %q: %q", text, got)
		}
	}
	if lifeFloorBuild("1", []byte("a")) == lifeFloorBuild("1", []byte("b")) || lifeFloorBuild("1", nil) == lifeFloorBuild("2", nil) {
		t.Error("two builds have one name")
	}
}

// tFloorPlugin installs a stand-in for the plugin and a `node` that logs each run and then does what script
// says. ask counts the runs so far.
func tFloorPlugin(t *testing.T, x *tRec, script string) (runs func() string) {
	t.Helper()
	x.put("home/.claude/plugins/installed_plugins.json", `{"version":2,"plugins":{"context-mode@context-mode":[{"scope":"user","installPath":"`+x.w.Root+`/plug","version":"9.9"}]}}`)
	x.put("plug/hook.mjs", "hook 1\n")
	x.put("kept/file", "x")
	os.MkdirAll(record.OutputDir(x.w), 0o755)
	log := filepath.Join(t.TempDir(), "log")
	tmp := t.TempDir()
	x.c.SetEnv("TMPDIR", tmp)
	tFloorStub(t, "node", "in=$(cat)\ncase \"$HOME\" in "+tmp+"/*) ;; *) echo \"no home of its own\" >> "+log+"; exit 9;; esac\nmkdir -p \"$HOME/deep/er\"; echo x > \"$HOME/deep/er/f\"; [ -L \"$HOME/link\" ] || ln -s "+x.w.Root+"/kept \"$HOME/link\"\n"+
		"echo \"$HOME $CLAUDE_CONFIG_DIR $CONTEXT_MODE_DATA_DIR $CLAUDE_PROJECT_DIR $PWD $*\" >> "+log+"\n"+
		"cut() { echo '{\"updatedToolOutput\":1}'; }\ncase \"$in\" in *'\"offset\":1'*) k=ranged;; *'\"tool_name\":\"Bash\"'*) k=bash;; *) k=bare;; esac\n"+script)
	t.Cleanup(func() {
		if names, _ := os.ReadDir(tmp); len(names) != 0 {
			t.Errorf("%d temporary directories are left", len(names))
		}
		if _, err := os.Stat(x.w.Root + "/kept/file"); err != nil {
			t.Error("what a link in the temporary directory names was removed")
		}
	})
	return func() string { b, _ := os.ReadFile(log); return string(b) }
}

func tFloorRecord(x *tRec) string {
	b, _ := os.ReadFile(record.OutputPath(x.w, lifeFloorRecordName))
	return string(b)
}

// The plugin runs in a home of its own, its verdict is kept for its build, and a warning is given at every start.
func TestLifeRulesFloorPlugin(t *testing.T) {
	for _, c := range []struct {
		name, script, verdict string
		runs                  int
		say, again            string // what the first start says, and the second
	}{
		{"clean", "[ $k = bare ] && cut; exit 0", "clean", 2, "", ""},
		{"cut", "cut", "cut", 2, "may arrive as stubs", "may arrive as stubs"},
		{"nothing but Bash", "[ $k = bash ] && cut; exit 0", "nocut", 3, "no longer cuts", ""},
		{"nothing", "exit 0", "unresolved", 3, "got no clear answer", "got no clear answer"},
		{"failing", "cut; exit 3", "unresolved", 2, "its hook exited 3", "got no clear answer"},
		{"complaining", "cut; echo x >&2", "unresolved", 2, "wrote to stderr", "got no clear answer"},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := tFloorNew(t)
			runs := tFloorPlugin(t, x, c.script)
			a := lifeFloorRow(x.w, tFloorPayload("startup"))
			if n := strings.Count(runs(), "\n"); n != c.runs || !strings.HasSuffix(tFloorRecord(x), " "+c.verdict+"\n") || !strings.HasPrefix(tFloorRecord(x), "9.9 ") {
				t.Errorf("%d runs, record %q", n, tFloorRecord(x))
			}
			for _, l := range strings.Split(strings.TrimSpace(runs()), "\n") {
				f := strings.Fields(l)
				if len(f) != 8 || !strings.HasPrefix(f[0], x.w.Env("TMPDIR")+"/") || f[1] != f[0]+"/.claude" || f[2] != f[0]+"/data" || f[3] != f[0] || !strings.HasSuffix(f[4], f[0]) ||
					strings.Join(f[5:], " ") != x.w.Root+"/plug/hook.mjs --agent claude-code" {
					t.Errorf("a run: %q", l)
				}
			}
			second := lifeFloorRow(x.w, tFloorPayload("compact"))
			if strings.Count(runs(), "\n") != c.runs {
				t.Error("a recorded build was run again")
			}
			for i, got := range []Answer{a, second} {
				say := []string{c.say, c.again}[i]
				if say == "" {
					if strings.Contains(got.Context+got.Message, "CANARY") {
						t.Errorf("start %d: %q", i, got.Message)
					}
					continue
				}
				tRecWant(t, "context", got.Context, say)
				tRecWant(t, "message", got.Message, say)
				if n := strings.Count(got.Context, "PROVENANCE CONTRACT"); n != 1 {
					t.Errorf("%d contracts", n)
				}
			}
			// Another build is asked, and one that is turned off is not.
			x.put("plug/hook.mjs", "hook 2\n")
			lifeFloorRow(x.w, tFloorPayload("resume"))
			if strings.Count(runs(), "\n") != 2*c.runs {
				t.Error("a new build was not run")
			}
			x.put(".claude/settings.local.json", `{"enabledPlugins":{"context-mode@context-mode":false}}`)
			if a := lifeFloorRow(x.w, tFloorPayload("startup")); strings.Contains(a.Message+a.Context, "CANARY") {
				t.Errorf("turned off with a verdict on record: %q", a.Message)
			}
			x.put("plug/hook.mjs", "hook 3\n")
			if a := lifeFloorRow(x.w, tFloorPayload("startup")); strings.Count(runs(), "\n") != 2*c.runs || strings.Contains(a.Message, "CANARY") {
				t.Errorf("turned off: %q", a.Message)
			}
		})
	}
}

// A check that could not be run is told and not recorded, so that the next start tries again.
func TestLifeRulesFloorPluginNotRun(t *testing.T) {
	start := func(x *tRec) Answer { return lifeFloorRow(x.w, tFloorPayload("startup")) }

	x := tFloorNew(t)
	pidFile := x.w.Root + "/pid"
	runs := tFloorPlugin(t, x, "(while kill -0 "+strconv.Itoa(os.Getpid())+" 2>/dev/null; do sleep 0.1; done) & echo $! > "+pidFile+"; wait")
	x.c.SetEnv(lifeFloorLimitEnv, "1")
	hang := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out { // the hook is stopped once its child is there, however long that takes
		if c.Argv[0] != "node" {
			return hang(c)
		}
		if c.Timeout != time.Second {
			t.Errorf("the hook is given %v", c.Timeout)
		}
		c.Timeout, c.Idle = time.Hour, 100*time.Millisecond
		c.Alive = func() bool { b, _ := os.ReadFile(pidFile); return len(b) == 0 }
		out := hang(c)
		if errors.Is(out.Err, base.ErrIdle) {
			out.Err = base.ErrTimeout
		}
		return out
	}
	a := start(x)
	tRecWant(t, "hung", a.Message, "could not run because its hook did not answer in 1 s")
	if tFloorRecord(x) != "" || strings.Count(runs(), "\n") != 1 {
		t.Errorf("hung: record %q, runs %q", tFloorRecord(x), runs())
	}
	var pid int
	b, _ := os.ReadFile(pidFile)
	fmt.Sscan(string(b), &pid)
	basetest.Gone(t, pid)

	p := tFloorPayload("startup")
	p.Deadline = x.w.Now()
	tRecWant(t, "no time", lifeFloorRow(x.w, p).Message, "no time was left for it")

	os.Remove(x.w.Root + "/plug/hook.mjs")
	tRecWant(t, "no hook", start(x).Message, "its hook.mjs is missing or cannot be read")

	x = tFloorNew(t)
	tFloorPlugin(t, x, "cut")
	run := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "node" {
			return base.Out{Exit: -1, Err: errors.New("not found")}
		}
		return run(c)
	}
	tRecWant(t, "no node", start(x).Message, "node could not be started: not found")
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "mktemp" {
			return base.Out{Exit: 1}
		}
		return run(c)
	}
	tRecWant(t, "no directory", start(x).Message, "no temporary directory could be made")
	if tFloorRecord(x) != "" {
		t.Errorf("recorded %q", tFloorRecord(x))
	}
	for _, source := range []string{"clear", ""} {
		if a := lifeFloorRow(x.w, tFloorPayload(source)); a.Message != "" {
			t.Errorf("%q: %q", source, a.Message)
		}
	}
	// No limit past the bound of one run.
	x.c.SetEnv(lifeFloorLimitEnv, "600")
	var limits []time.Duration
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "node" {
			limits = append(limits, c.Timeout)
			return base.Out{}
		}
		return run(c)
	}
	start(x)
	if len(limits) != 3 || limits[0] != 15*time.Second {
		t.Errorf("limits %v", limits)
	}
}

type tFloorKeep struct{ base.FS }

func (f tFloorKeep) Remove(p string) error {
	if strings.HasSuffix(p, "/deep/er/f") {
		return errors.New("held")
	}
	return f.FS.Remove(p)
}

// A temporary directory that cannot be removed is named to the operator.
func TestLifeRulesFloorPluginLeft(t *testing.T) {
	x := tFloorNew(t)
	tFloorPlugin(t, x, "cut")
	fs := x.w.FS
	x.w.FS = tFloorKeep{fs}
	a := lifeFloorRow(x.w, tFloorPayload("startup"))
	tRecWant(t, "message", a.Message, "a temporary directory could not be removed: "+x.w.Env("TMPDIR")+"/ai-dlc-canary.", "may arrive as stubs")
	x.w.FS = fs
	names, _ := fs.ReadDir(x.w.Env("TMPDIR"))
	for _, n := range names {
		lifeFloorRemove(x.w, x.w.Env("TMPDIR")+"/"+n)
	}
}

// The plugin's text goes to the lead only where it fits; the operator always has it.
func TestLifeRulesFloorPluginRoom(t *testing.T) {
	x := tFloorNew(t)
	tFloorPlugin(t, x, "cut")
	p := tFloorPayload("compact")
	whole := lifeFloorRow(x.w, p)
	p.ContextLeft = lifeRecoverLen(whole.Context) + 1
	if a := lifeFloorRow(x.w, p); !strings.Contains(a.Context, "CANARY") {
		t.Error("a text that leaves a character free was left out")
	}
	p.ContextLeft--
	a := lifeFloorRow(x.w, p)
	tRecNot(t, "no character free", a.Context, "CANARY")
	tRecContracts(t, "no character free", a.Context)
	tRecWant(t, "no character free", a.Message, "CANARY")
	// With no rule file the plugin's text is the whole reason for a block.
	os.Remove(filepath.Join(x.w.Root, lifeFloorRules, "ai-dlc-a.md"))
	a = lifeFloorRow(x.w, tFloorPayload("compact"))
	tRecWant(t, "no rule file", a.Context, "CANARY", "PROVENANCE CONTRACT")
	tRecNot(t, "no rule file", a.Context, "RULES FLOOR")
	if a = lifeFloorRow(x.w, p); a.Context != "" || !strings.Contains(a.Message, "CANARY") {
		t.Errorf("no rule file and no room: %+v", a)
	}
}

// A machine with no install for every project is told once a session, at its start.
func TestLifeRulesFloorNoInstall(t *testing.T) {
	x := tFloorNew(t)
	const list = "home/.claude/plugins/installed_plugins.json"
	say := func(source string) bool {
		return strings.Contains(lifeFloorRow(x.w, tFloorPayload(source)).Message, "claude plugin install context-mode@context-mode --scope user")
	}
	if say("startup") {
		t.Error("said with no list to read")
	}
	x.put(list, `{"version":2,"plugins":{}}`)
	if !say("startup") || say("resume") || say("compact") {
		t.Error("said at the wrong starts")
	}
	x.put("home/.claude/settings.json", `{"enabledPlugins":{"context-mode@context-mode":false}}`)
	if say("startup") {
		t.Error("said although the plugin is turned off")
	}
	x.put(list, "{")
	tRecWant(t, "malformed", lifeFloorRow(x.w, tFloorPayload("startup")).Message, "context-mode was not checked")
	x.c.SetEnv("CLAUDE_CONFIG_DIR", filepath.Join(x.w.Root, "elsewhere"))
	if a := lifeFloorRow(x.w, tFloorPayload("startup")); a.Message != "" {
		t.Errorf("the other directory was not asked: %q", a.Message)
	}
	x.c.SetEnv("CLAUDE_CONFIG_DIR", "")
	x.c.SetEnv("HOME", "")
	if a := lifeFloorRow(x.w, tFloorPayload("startup")); a.Message != "" {
		t.Errorf("no home: %q", a.Message)
	}
}
