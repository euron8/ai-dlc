package record

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const spawnTS = "2030-01-02T03:04:05Z"

// spawnOdd holds every character a JSON writer may spell in more than one way.
const spawnOdd = "a\nb\"\\\t\r\b\f\x01\x7f<&>/\u2028\u00e9\U0001F600"

func spawnNum(n int64) *int64 { return &n }

func spawnFull() SpawnRow {
	return SpawnRow{TS: spawnTS, Sprint: spawnNum(12), Name: spawnOdd, Role: "dev", ModelPinned: "opus", TierPinned: "t",
		ModelRequested: "sonnet", ModelBound: "opus", EffortBound: "high", RoleContractCited: true, ContractVia: "prompt",
		RoleFileReadable: true, DefinitionBound: true, DefinitionStale: true, NameStripped: "n", ToolUseID: "toolu_1",
		ParentAgentID: "a1", Shard: spawnShardInvalid, ShardRaw: "raw", Mark: "rendered", MarkFile: "x/y.md",
		Remediates: "k1", RemediatesInvalid: "k2"}
}

const (
	spawnPinnedEmpty = `{"v":1,"ts":"2030-01-02T03:04:05Z","sprint":null,"name":null,"role":"dev","model_pinned":null,"tier_pinned":null,"model_requested":null,"model_bound":"inherited","effort_bound":null,"role_contract_cited":false,"contract_via":null,"role_file_readable":false,"definition_bound":false,"definition_stale":false,"name_stripped":null,"tool_use_id":null,"parent_agent_id":"","shard":null,"invoked_bound":true}` + "\n"
	spawnPinnedFull  = `{"v":1,"ts":"2030-01-02T03:04:05Z","sprint":12,"name":"a\nb\"\\\t\r\b\f\u0001\u007f<&>/` + "\u2028\u00e9\U0001F600" + `","role":"dev","model_pinned":"opus","tier_pinned":"t","model_requested":"sonnet","model_bound":"opus","effort_bound":"high","role_contract_cited":true,"contract_via":"prompt","role_file_readable":true,"definition_bound":true,"definition_stale":true,"name_stripped":"n","tool_use_id":"toolu_1","parent_agent_id":"a1","shard":"invalid-exception","invoked_bound":true,"shard_raw":"raw","mark":"rendered","mark_file":"x/y.md","remediates":"k1","remediates_invalid":"k2"}` + "\n"
)

func TestSpawnEncode(t *testing.T) {
	if got := string(SpawnEncode(SpawnRow{TS: spawnTS, Role: "dev", ModelBound: "inherited"})); got != spawnPinnedEmpty {
		t.Errorf("the empty row:\n%s", got)
	}
	got := SpawnEncode(spawnFull())
	if string(got) != spawnPinnedFull {
		t.Errorf("the full row:\n%s", got)
	}
	if bytes.Count(got, []byte("\n")) != 1 {
		t.Error("a value split the row")
	}
	r := spawnFull()
	r.Shard = "1/2"
	if strings.Contains(string(SpawnEncode(r)), "shard_raw") {
		t.Error("shard_raw beside a good shard")
	}
}

// spawnShellBlock cuts the jq call that appends a row out of a shell file: from the line that starts it to
// the redirection into its ledger.
func spawnShellBlock(t *testing.T, path, from, to, mustHold string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, from)
	if i < 0 || strings.Count(s, from) != 1 {
		t.Fatalf("%s: the appender's first line was found %d times", path, strings.Count(s, from))
	}
	j := strings.Index(s[i:], to)
	if j < 0 || !strings.Contains(s[i:i+j], mustHold) {
		t.Fatalf("%s: the block cut out is not the appender", path)
	}
	return "date() { echo " + spawnTS + "; }\n" + s[i:i+j]
}

func TestSpawnEncodeAgainstShell(t *testing.T) {
	w, _ := basetest.World(t)
	guard := transcriptShell(t, w, "hooks", "ai-dlc-dispatch-guard")
	block := spawnShellBlock(t, guard, "jq -nc \\\n   --arg ts", ` >> "$SPAWN_LEDGER"`, "invoked_bound: true")
	env := func(r SpawnRow) []string {
		sprint := ""
		if r.Sprint != nil {
			sprint = strconv.FormatInt(*r.Sprint, 10)
		}
		return []string{"SPAWN_SPRINT=" + sprint, "SPAWN_NAME=" + r.Name, "ROLE=" + r.Role, "SPAWN_PINS=" + r.ModelPinned,
			"EXPECT=" + r.TierPinned, "REQUESTED=" + r.ModelRequested, "SPAWN_BOUND=" + r.ModelBound,
			"SPAWN_EFFORT=" + r.EffortBound, "SPAWN_TUI=" + r.ToolUseID, "SPAWN_NAME_STRIPPED=" + r.NameStripped,
			"CONTRACT_VIA=" + r.ContractVia, "SPAWN_SHARD=" + r.Shard, "SPAWN_SHARD_RAW=" + r.ShardRaw,
			"DG_AGENT_ID=" + r.ParentAgentID, "SPAWN_MARK=" + r.Mark, "SPAWN_MARK_FILE=" + r.MarkFile,
			"SPAWN_REMEDIATES=" + r.Remediates, "SPAWN_REMEDIATES_INVALID=" + r.RemediatesInvalid,
			"ROLE_CONTRACT_CITED=" + strconv.FormatBool(r.RoleContractCited),
			"ROLE_FILE_READABLE=" + strconv.FormatBool(r.RoleFileReadable),
			"DEFINITION_BOUND=" + strconv.FormatBool(r.DefinitionBound),
			"DEFINITION_STALE=" + strconv.FormatBool(r.DefinitionStale)}
	}
	for _, r := range []SpawnRow{{TS: spawnTS, Role: "dev", ModelBound: "inherited"}, spawnFull()} {
		if shell, ours := transcriptBash(t, w, block, env(r)), string(SpawnEncode(r)); shell != ours {
			t.Errorf("the shell writes\n%sGo writes\n%s", shell, ours)
		}
	}
}

func spawnStoppedFull() SpawnStoppedRow {
	return SpawnStoppedRow{TS: spawnTS, Sprint: spawnNum(12), AgentID: "a1", Model: "claude-x", Role: "dev", Turns: 4,
		PeakTokens: 1234, Compactions: 1, DurationS: spawnNum(60), Effort: "high", Definition: "d", ToolUseID: "toolu_1",
		TranscriptVersion: "2.1"}
}

const (
	spawnStoppedPinnedEmpty = `{"v":3,"ts":"2030-01-02T03:04:05Z","sprint":null,"agent_id":"a1","model":null,"role":null,"turns":0,"peak_tokens":0,"compactions":0,"duration_s":null,"effort":null,"definition":null,"tool_use_id":null,"transcript_version":null}` + "\n"
	spawnStoppedPinnedFull  = `{"v":3,"ts":"2030-01-02T03:04:05Z","sprint":12,"agent_id":"a1","model":"claude-x","role":"dev","turns":4,"peak_tokens":1234,"compactions":1,"duration_s":60,"effort":"high","definition":"d","tool_use_id":"toolu_1","transcript_version":"2.1"}` + "\n"
)

func TestSpawnStoppedEncode(t *testing.T) {
	if got := string(SpawnStoppedEncode(SpawnStoppedRow{TS: spawnTS, AgentID: "a1"})); got != spawnStoppedPinnedEmpty {
		t.Errorf("the empty row:\n%s", got)
	}
	if got := string(SpawnStoppedEncode(spawnStoppedFull())); got != spawnStoppedPinnedFull {
		t.Errorf("the full row:\n%s", got)
	}
}

func TestSpawnStoppedAgainstShell(t *testing.T) {
	w, _ := basetest.World(t)
	probe := transcriptShell(t, w, "hooks", "ai-dlc-subagent-probe")
	block := spawnShellBlock(t, probe, `jq -nc --arg ts "$(date`, "\\\n  >> \"$OUT\"", "peak_tokens:$peak")
	if got := transcriptBash(t, w, block, []string{"AGENT_ID=a1"}); got != spawnStoppedPinnedEmpty {
		t.Errorf("the shell's empty row:\n%s", got)
	}
	if got := transcriptBash(t, w, block, []string{"SPRINT=12", "AGENT_ID=a1", "MODEL=claude-x", "ROLE=dev", "TURNS=4", "PEAK=1234",
		"COMPACTIONS=1", "DURATION=60", "EFFORT=high", "DEFINITION=d", "TOOL_USE_ID=toolu_1", "TVERSION=2.1"}); got != spawnStoppedPinnedFull {
		t.Errorf("the shell's full row:\n%s", got)
	}
}

func TestSpawnReadBack(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opts...)
		if got, err := SpawnRead(w); err != nil || !got.Absent || got.Rows != nil || got.Skipped != 0 {
			t.Errorf("no file: %+v, %v", got, err)
		}
		want := spawnFull()
		if err := SpawnAppend(w, want); err != nil {
			t.Fatal(err)
		}
		if err := SpawnAppend(w, SpawnRow{Role: "qa"}); err != nil {
			t.Fatal(err)
		}
		if SpawnLedgerPath(w) != w.Root+"/_bmad-output/spawn-ledger.jsonl" {
			t.Error(SpawnLedgerPath(w))
		}
		got, err := SpawnRead(w)
		if err != nil || got.Absent || got.Skipped != 0 || len(got.Rows) != 2 {
			t.Fatalf("%+v, %v", got, err)
		}
		first := got.Rows[0]
		if first.V != 1 || !first.InvokedBound || first.Line != 1 || !first.Has("remediates") {
			t.Errorf("%+v", first)
		}
		first.V, first.InvokedBound, first.Line, first.Fields = 0, false, 0, nil
		if !reflect.DeepEqual(first, want) {
			t.Errorf("read back\n%+v\nwant\n%+v", first, want)
		}
		if second := got.Rows[1]; second.TS != basetest.Start.Format(time.RFC3339) || second.Has("mark") || !second.Has("shard") || second.Sprint != nil {
			t.Errorf("%+v", second)
		}
	}
}

func TestSpawnReadStates(t *testing.T) {
	w, _ := basetest.World(t)
	path := transcriptWrite(t, SpawnLedgerPath(w), "")
	if got, err := SpawnRead(w); err != nil || got.Absent || got.Rows != nil || got.Skipped != 0 {
		t.Errorf("an empty file: %+v, %v", got, err)
	}
	// A bad line in the middle, a line of another shape, a field of another type, and no last newline.
	transcriptWrite(t, path, `{"v":1,"role":"a"}`+"\n"+`{"v":1,"role":"b`+"\n\n7\n"+`{"v":1,"role":"c","name":5,"sprint":"x"}`)
	got, err := SpawnRead(w)
	if err != nil || got.Skipped != 2 || len(got.Rows) != 2 || got.Rows[1].Role != "c" || got.Rows[1].Line != 5 || got.Rows[1].Sprint != nil {
		t.Errorf("a bad line: %+v, %v", got, err)
	}
	if got.Rows[0].Has("parent_agent_id") {
		t.Error("an older row says who dispatched")
	}
	transcriptUnreadable(t, path)
	if got, err := SpawnRead(w); err == nil || got.Absent {
		t.Errorf("an unreadable file: %+v, %v", got, err)
	}
}

func TestSpawnStoppedReadStates(t *testing.T) {
	w, _ := basetest.World(t)
	if got, err := SpawnStoppedRead(w); err != nil || !got.Absent || got.Rows != nil {
		t.Errorf("no file: %+v, %v", got, err)
	}
	if err := SpawnStoppedAppend(w, spawnStoppedFull()); err != nil {
		t.Fatal(err)
	}
	got, err := SpawnStoppedRead(w)
	if err != nil || len(got.Rows) != 1 || got.Skipped != 0 {
		t.Fatalf("%+v, %v", got, err)
	}
	r := got.Rows[0]
	if r.V != 3 || !r.Has("effort") || r.Has("name") {
		t.Errorf("%+v", r)
	}
	r.V, r.Line, r.Fields = 0, 0, nil
	if !reflect.DeepEqual(r, spawnStoppedFull()) {
		t.Errorf("read back %+v", r)
	}
	path := transcriptWrite(t, SpawnStoppedPath(w), `{"tool_use_id":"t1"}{"tool_use_id": "t2"}`+"\n"+`{"tool_use_id":"t3"}`+"\n"+`{"tool_use`+"\n")
	got, err = SpawnStoppedRead(w)
	if err != nil || got.Skipped != 2 || len(got.Rows) != 1 || strings.Join(got.DamagedIDs, " ") != "t1 t2" {
		t.Errorf("bad lines: %+v, %v", got, err)
	}
	transcriptWrite(t, path, "")
	if got, err := SpawnStoppedRead(w); err != nil || got.Absent || got.Rows != nil {
		t.Errorf("an empty file: %+v, %v", got, err)
	}
	transcriptUnreadable(t, path)
	if _, err := SpawnStoppedRead(w); err == nil {
		t.Error("an unreadable file was read as empty")
	}
}

// TestSpawnManyProcesses starts this test binary twenty times; each adds one long row to each of the three
// ledgers, and every row is there whole.
func TestSpawnManyProcesses(t *testing.T) {
	if root := os.Getenv("AI_DLC_SPAWN_CONTENDER"); root != "" {
		spawnContender(root, os.Getenv("AI_DLC_SPAWN_CONTENDER_ID"))
		return
	}
	w, _ := basetest.World(t)
	const n = 20
	cmds := make([]*exec.Cmd, n)
	for i := range cmds {
		cmds[i] = exec.Command(os.Args[0], "-test.run=^TestSpawnManyProcesses$")
		cmds[i].Env = append(os.Environ(), "AI_DLC_SPAWN_CONTENDER="+w.Root, "AI_DLC_SPAWN_CONTENDER_ID=t"+strconv.Itoa(i))
		if err := cmds[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Errorf("process %d: %v", i, err)
		}
	}
	spawned, err := SpawnRead(w)
	if err != nil || spawned.Skipped != 0 || len(spawned.Rows) != n {
		t.Errorf("dispatches: %d rows, %d skipped, %v", len(spawned.Rows), spawned.Skipped, err)
	}
	stopped, err := SpawnStoppedRead(w)
	if err != nil || stopped.Skipped != 0 || len(stopped.Rows) != n {
		t.Errorf("ended teammates: %d rows, %d skipped, %v", len(stopped.Rows), stopped.Skipped, err)
	}
	writes := ArtifactWrites(w)
	if writes.Answer != ArtifactOK || len(writes.Rows) != n {
		t.Errorf("seals: %v, %d rows", writes.Answer, len(writes.Rows))
	}
	seen := map[string]int{}
	for _, r := range spawned.Rows {
		if r.MarkFile == spawnLong(r.ToolUseID) {
			seen["spawn "+r.ToolUseID]++
		}
	}
	for _, r := range stopped.Rows {
		if r.Definition == spawnLong(r.ToolUseID) {
			seen["stopped "+r.ToolUseID]++
		}
	}
	for _, r := range writes.Rows {
		if r.Seal.Path == spawnLong(r.Seal.ToolUseID) {
			seen["seal "+r.Seal.ToolUseID]++
		}
	}
	if len(seen) != 3*n {
		t.Errorf("%d of %d rows are there whole", len(seen), 3*n)
	}
}

func spawnLong(id string) string { return strings.Repeat(id+"/", 4000) }

func spawnContender(root, id string) {
	w := base.World{Root: root, Cwd: root, FS: base.OSFS(root), Now: time.Now}
	for _, err := range []error{
		SpawnAppend(w, SpawnRow{Role: "dev", ToolUseID: id, MarkFile: spawnLong(id)}),
		SpawnStoppedAppend(w, SpawnStoppedRow{AgentID: "a", ToolUseID: id, Definition: spawnLong(id)}),
		ArtifactSealAppend(w, ArtifactSeal{ToolUseID: id, Path: spawnLong(id)}),
	} {
		if err != nil {
			os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(1)
		}
	}
	os.Exit(0)
}

func TestSpawnQuoteReadsBack(t *testing.T) {
	for _, s := range []string{"", spawnOdd, "plain"} {
		var got string
		if err := json.Unmarshal(spawnQuote(nil, s), &got); err != nil || got != s {
			t.Errorf("%q came back as %q, %v", s, got, err)
		}
	}
	if got := string(spawnQuote(nil, "a\xffb")); got != "\"a\uFFFDb\"" {
		t.Errorf("a byte that is no character: %q", got)
	}
}
