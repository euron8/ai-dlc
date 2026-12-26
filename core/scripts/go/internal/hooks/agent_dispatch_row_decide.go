package hooks

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// agentScalar is a JSON value as text: a string's text, "" for a value that is absent, null or false, and any other
// value as it is written. NUL bytes and closing line ends are left out.
func agentScalar(raw json.RawMessage) string {
	text := agentText(raw)
	if s := string(raw); s != "null" && s != "false" && !strings.HasPrefix(s, `"`) {
		text = s
	}
	return agentPlain(text)
}

// agentPlain is a text without its NUL bytes and its closing line ends.
func agentPlain(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}

// agentCut is the longest opening of s that is at most n bytes and ends at a character's end.
func agentCut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// agentUnfenced calls f with each line of a brief that stands outside a fence of three backticks or tildes.
func agentUnfenced(text string, f func(line string)) {
	fence := false
	for _, l := range strings.Split(text, "\n") {
		if agentFence(l) {
			fence = !fence
		} else if !fence {
			f(l)
		}
	}
}

func agentFence(line string) bool {
	l := strings.TrimLeft(line, base.Blanks)
	return strings.HasPrefix(l, "```") || strings.HasPrefix(l, "~~~")
}

var agentBulletRE = regexp.MustCompile(`^[ \t]*([-*][ \t]+)?`)

// agentKeyed reads a brief line `<key>: <value>`: blanks, one list marker, and emphasis round the key are passed
// over, and the key is read in any letter case. value is what stands after the colon, as written.
func agentKeyed(line, key string) (value string, ok bool) {
	l := line[len(agentBulletRE.FindString(line)):]
	l = strings.TrimLeft(l, "*_`")
	if len(l) < len(key) || !base.EqualFoldASCII(l[:len(key)], key) {
		return "", false
	}
	l = strings.TrimLeft(l[len(key):], "*_`")
	return strings.CutPrefix(l, ":")
}

// agentWord is a value's first word, without what may be wrapped round it: the bytes of wrap at both ends, and
// closing punctuation. lead is what may stand before the word.
func agentWord(value, lead, wrap string) string {
	v := strings.TrimLeft(value, lead)
	if i := strings.IndexAny(v, base.Blanks); i >= 0 {
		v = v[:i]
	}
	return strings.TrimRight(strings.TrimLeft(v, wrap), wrap+".,;:)")
}

// agentLines is what a dispatch's brief says on the lines the check reads.
type agentLines struct {
	Shard      string // the shard line's value in its one spelling; "" for none, two, or one that does not parse
	ShardRaw   string // with agentShardInvalid: the brief's own words
	Plan       string // the gate plan's path; "" for none
	PlanMulti  bool   // more than one gate-plan line
	Story      bool   // a story line with a value
	Remediates string // the dispatch this one repairs
	RemMulti   bool   // more than one remediates line
}

// agentShardInvalid is the shard value of a brief that names a serial exception outside the four.
const agentShardInvalid = "invalid-exception"

// agentShardRawMost is the most bytes of a brief's own words that go into a row.
const agentShardRawMost = 160

const (
	agentStoryKey      = "story"
	agentRemediatesKey = "remediates"
)

func agentReadLines(text string) (out agentLines) {
	keys, plans, rems, valid := 0, 0, 0, ""
	invalid := false
	shardKey, planKey := strings.TrimSuffix(record.BriefShardKey, ":"), strings.TrimSuffix(record.BriefGatePlanKey, ":")
	agentUnfenced(text, func(l string) {
		if v, ok := agentKeyed(l, agentRemediatesKey); ok {
			rems++
			out.Remediates = agentWord(v, "*_` \t", "*_`\"")
		}
		if v, ok := agentKeyed(l, agentStoryKey); ok {
			out.Story = out.Story || strings.Trim(v, "*_` \t") != ""
			return
		}
		if v, ok := agentKeyed(l, planKey); ok {
			plans++
			// An underscore is never taken off: the plan's own path opens with one.
			out.Plan = agentWord(v, "*` \t", "*`\"")
			return
		}
		v, ok := agentKeyed(l, shardKey)
		if !ok {
			return
		}
		keys++
		value, raw, bad := agentShardValue(v)
		if bad && !invalid {
			invalid, out.ShardRaw = true, agentCut(raw, agentShardRawMost)
		}
		valid = value
	})
	switch {
	case invalid:
		out.Shard = agentShardInvalid
	case keys == 1:
		out.Shard = valid
	}
	if plans > 1 {
		out.Plan, out.PlanMulti = "", true
	}
	if rems > 1 {
		out.Remediates, out.RemMulti = "", true
	}
	return out
}

var (
	agentShardPartRE  = regexp.MustCompile(`^([0-9]+)/([0-9]+) ([^ ].*)$`)
	agentShardCrossRE = regexp.MustCompile(`^cross/([0-9]+) ([^ ].*)$`)
	agentShardNoneRE  = regexp.MustCompile(`^none ?\( ?([^)]*)\)`)
	agentBlankRunRE   = regexp.MustCompile(`[ \t]+`)
)

// agentShardExceptions are the four serial exceptions, by number and by the names each is written with.
var agentShardExceptions = map[string]string{
	"1": "1", "data-dependency": "1", "2": "2", "pass-repair-pass": "2",
	"3": "3", "authoring-chain": "3", "4": "4", "serial-document": "4", "one-file": "4",
}

// agentShardValue is a shard line's value in its one spelling: `<i>/<N> <key>`, `cross/<N> <key>` or
// `none (<1-4>)`. value is "" for one that does not parse. bad is set for a value that opens with `none` and names
// none of the four exceptions in its first brackets; raw is then what the brief says.
func agentShardValue(v string) (value, raw string, bad bool) {
	v = strings.TrimRight(strings.TrimLeft(strings.TrimLeft(v, "*_`"), base.Blanks), base.Blanks)
	v = agentBlankRunRE.ReplaceAllString(v, " ")
	if bare := strings.Trim(v, "*_`\""); len(bare) >= 4 && base.EqualFoldASCII(bare[:4], "none") {
		v = "none" + bare[4:]
	}
	if m := agentShardPartRE.FindStringSubmatch(v); m != nil {
		i, n := agentNumber(m[1]), agentNumber(m[2])
		if i != "0" && agentNumberAtMost(i, n) {
			return i + "/" + n + " " + m[3], "", false
		}
		return "", "", false
	}
	if m := agentShardCrossRE.FindStringSubmatch(v); m != nil {
		if n := agentNumber(m[1]); n != "0" {
			return "cross/" + n + " " + m[2], "", false
		}
		return "", "", false
	}
	if !strings.HasPrefix(v, "none") {
		return "", "", false
	}
	if m := agentShardNoneRE.FindStringSubmatch(v); m != nil {
		if n := agentShardExceptions[strings.TrimSuffix(m[1], " ")]; n != "" {
			return "none (" + n + ")", "", false
		}
	}
	return "", v, true
}

// agentNumber is a run of digits without its leading zeros, of any length.
func agentNumber(digits string) string {
	if s := strings.TrimLeft(digits, "0"); s != "" {
		return s
	}
	return "0"
}

// agentNumberAtMost compares two numbers without leading zeros, of any length.
func agentNumberAtMost(a, b string) bool {
	return len(a) < len(b) || len(a) == len(b) && a <= b
}

// agentShardParts takes a shard value apart: the part ("cross" for a cross agent's), how many there are, and the
// key. All are "" for a value of no part.
func agentShardParts(shard string) (part, of, key string) {
	head, key, ok := strings.Cut(shard, " ")
	part, of, split := strings.Cut(head, "/")
	if !ok || !split {
		return "", "", ""
	}
	return part, of, key
}

// agentRow is the ledger's row of a dispatch, but for its time.
func agentRow(c agentCall, b agentBinding, l agentLines, m agentMark, sprint string) record.SpawnRow {
	row := record.SpawnRow{
		Sprint: agentProbeSprint(sprint, sprint != ""), Role: b.Role,
		ModelPinned: b.PinModel, TierPinned: b.Pin, ModelRequested: c.Model, ModelBound: b.modelBound(c.Model),
		RoleContractCited: b.Cited, ContractVia: b.Via, RoleFileReadable: b.RoleReadable,
		DefinitionBound: b.Bound, DefinitionStale: b.Stale,
		ToolUseID: c.ToolUseID, ParentAgentID: c.AgentID,
		Shard: l.Shard, ShardRaw: l.ShardRaw, Mark: m.Mark, MarkFile: m.File, Remediates: l.Remediates,
	}
	if raw := c.Input.get("name"); len(raw) > 0 && string(raw) != "null" && string(raw) != "false" {
		row.Name = agentScalar(raw)
	} else {
		row.Name = c.Type
	}
	if b.Bound {
		row.EffortBound, row.NameStripped = b.DefEffort, agentScalar(c.Input.get("name"))
	}
	if l.RemMulti {
		row.RemediatesInvalid = "multiple"
	}
	return row
}
