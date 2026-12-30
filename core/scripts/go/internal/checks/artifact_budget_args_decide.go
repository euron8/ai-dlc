package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The three forms of the verb.
const (
	artifactBudgetFormSweep   = "sweep"
	artifactBudgetFormStamps  = "stamps"
	artifactBudgetFormMeasure = "measure"
)

// artifactBudgetPoolToken is the one name --fail-on takes that is no file: the pool of whole-read artifacts.
const artifactBudgetPoolToken = "whole-read-pool"

// artifactBudgetCall is a command line as read.
type artifactBudgetCall struct {
	Form      string
	Only      string
	WarnOnly  bool
	FailOn    []string
	Candidate string
	Payload   string
}

// hard says whether --fail-on named this artifact, by its file name, or the pool by its token.
func (c artifactBudgetCall) hard(name string) bool {
	for _, n := range c.FailOn {
		if n == name {
			return true
		}
	}
	return false
}

// blocks says whether a finding of an artifact makes the sweep exit 1.
func (c artifactBudgetCall) blocks(name string) bool { return !c.WarnOnly || c.hard(name) }

// artifactBudgetArgs reads the command line. why is "" when it is one of the three forms and nothing else.
func artifactBudgetArgs(args []string) (c artifactBudgetCall, why string) {
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if seen[a] && a != "--fail-on" {
			return c, a + " is given twice"
		}
		seen[a] = true
		switch a {
		case "--warn-only":
			c.WarnOnly = true
			continue
		case "--only", "--fail-on", "--stamps", "--payload", "--measure":
		default:
			return c, "unknown argument: " + a
		}
		i++
		if i == len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
			return c, a + " needs a value"
		}
		v := args[i]
		switch a {
		case "--only":
			if v == artifactBudgetPoolToken || !artifactBudgetCanHarden(v) && !artifactBudgetIsPooled(v) {
				return c, fmt.Sprintf("--only %q names no artifact this rule measures", v)
			}
			c.Only = v
		case "--fail-on":
			if !artifactBudgetCanHarden(v) {
				return c, fmt.Sprintf("--fail-on %q names no artifact with a budget of its own; it takes %s", v, strings.Join(artifactBudgetHardenable(), ", "))
			}
			c.FailOn = append(c.FailOn, v)
		case "--stamps":
			c.Candidate = v
		case "--payload":
			c.Payload = v
		case "--measure":
			c.Candidate = v
		}
	}
	sweep := seen["--only"] || seen["--warn-only"] || seen["--fail-on"]
	stamps := seen["--stamps"] || seen["--payload"]
	switch {
	case stamps && (sweep || seen["--measure"]), sweep && seen["--measure"]:
		return c, "one form a call: the sweep, --stamps with --payload, or --measure"
	case stamps && !(seen["--stamps"] && seen["--payload"]):
		return c, "--stamps and --payload go together"
	case stamps:
		c.Form = artifactBudgetFormStamps
	case seen["--measure"]:
		c.Form = artifactBudgetFormMeasure
	default:
		c.Form = artifactBudgetFormSweep
	}
	return c, ""
}

func artifactBudgetHardenable() []string {
	var out []string
	for _, r := range artifactBudgetTable() {
		out = append(out, r.Name)
	}
	return append(out, artifactBudgetPoolToken)
}

func artifactBudgetCanHarden(name string) bool {
	for _, n := range artifactBudgetHardenable() {
		if n == name {
			return true
		}
	}
	return false
}

// artifactBudgetRow is one artifact with a budget of its own.
type artifactBudgetRow struct {
	Name   string
	Tokens int64
	Remedy string // what bounds this kind of artifact: rotate a log, prune the audit anchors, trim the snapshot
}

// artifactBudgetTable is the budget of every artifact the lead reads whole, in tokens. This is its one home.
func artifactBudgetTable() []artifactBudgetRow {
	return []artifactBudgetRow{
		{"gate-log.md", 25000, "rotate"},
		{"compaction-log.md", 10000, "rotate"},
		{"pipeline-continuation-log.md", 10000, "rotate"},
		{"context-mode-protection-log.md", 10000, "rotate"},
		{"audit-anchors.md", 4000, "prune"},
		{record.SnapshotName, 6000, "trim"},
	}
}

// ArtifactBudgetRotated is the name of every artifact whose remedy is rotate, as the table holds them.
func ArtifactBudgetRotated() []string {
	var out []string
	for _, r := range artifactBudgetTable() {
		if r.Remedy == "rotate" {
			out = append(out, r.Name)
		}
	}
	return out
}

// artifactBudgetBacklogName is the pooled artifact that also records a breach of the pool.
const artifactBudgetBacklogName = "carry-over-backlog.md"

// artifactBudgetPooled are the planning artifacts one analyst reads whole, bounded as a sum.
func artifactBudgetPooled() []string {
	return []string{"prd.md", "product-brief.md", "architecture.md", artifactBudgetBacklogName}
}

// artifactBudgetSlotted is pooled as well, from the live sprint's own directory and from no other sprint's.
const artifactBudgetSlotted = "locked-requirements.md"

func artifactBudgetIsPooled(name string) bool {
	for _, n := range artifactBudgetPooled() {
		if n == name {
			return true
		}
	}
	return false
}

// The settings a project may hold, by name.
const (
	artifactBudgetEnvBPT    = "AI_DLC_BYTES_PER_TOKEN"
	artifactBudgetEnvGrace  = "AI_DLC_BUDGET_GRACE_PCT"
	artifactBudgetEnvExtra  = "AI_DLC_SNAPSHOT_EXTRA_SECTIONS"
	artifactBudgetEnvStrike = "AI_DLC_SNAPSHOT_STRIKETHROUGH"
	artifactBudgetEnvWindow = "AI_DLC_READER_WINDOW_TOKENS"
	artifactBudgetEnvShare  = "AI_DLC_ARTIFACT_SHARE_PCT"
	artifactBudgetEnvFloor  = "AI_DLC_UNGOVERNED_FLOOR"
	artifactBudgetEnvHead   = "AI_DLC_BUDGET_"
)

// artifactBudgetEnvOf names the setting that replaces one artifact's budget: prd.md is AI_DLC_BUDGET_PRD_MD.
func artifactBudgetEnvOf(name string) string {
	return artifactBudgetEnvHead + strings.NewReplacer(".", "_", "-", "_").Replace(base.UpperASCII(name))
}

// artifactBudgetNumber reads a whole-number setting; "" is def. Anything but digits, a leading zero, a value
// under min or one of more than nine digits is an error: a figure is never guessed.
func artifactBudgetNumber(name, raw string, def, min int64) (int64, error) {
	if raw == "" {
		return def, nil
	}
	bad := fmt.Errorf("%s must be a whole number of at least %d and at most nine digits, got %q", name, min, raw)
	if len(raw) > 9 || len(raw) > 1 && raw[0] == '0' {
		return 0, bad
	}
	n := int64(0)
	for i := 0; i < len(raw); i++ {
		if !base.IsDigitC(raw[i]) {
			return 0, bad
		}
		n = n*10 + int64(raw[i]-'0')
	}
	if n < min {
		return 0, bad
	}
	return n, nil
}

// artifactBudgetSettings are the settings the sweep and the measure read.
type artifactBudgetSettings struct {
	BPT, Grace   int64
	Snapshot     int64    // the snapshot's budget
	ForbidStrike bool     // struck-through text anywhere in the snapshot is a finding
	Extra        []string // section names the project declares beside the seven
}

func artifactBudgetSettingsOf(env func(string) string) (s artifactBudgetSettings, err error) {
	if s.BPT, err = artifactBudgetNumber(artifactBudgetEnvBPT, env(artifactBudgetEnvBPT), 4, 1); err != nil {
		return s, err
	}
	if s.Grace, err = artifactBudgetNumber(artifactBudgetEnvGrace, env(artifactBudgetEnvGrace), 10, 0); err != nil {
		return s, err
	}
	if s.Snapshot, err = artifactBudgetOf(env, record.SnapshotName); err != nil {
		return s, err
	}
	if s.ForbidStrike, err = artifactBudgetStrike(env); err != nil {
		return s, err
	}
	for _, p := range strings.FieldsFunc(env(artifactBudgetEnvExtra), func(r rune) bool { return r == ',' || r == '\n' }) {
		if p = base.TrimSpaceC(p); p != "" {
			s.Extra = append(s.Extra, p)
		}
	}
	return s, nil
}

// artifactBudgetStrike says whether the project forbids struck-through text.
func artifactBudgetStrike(env func(string) string) (forbid bool, err error) {
	switch v := env(artifactBudgetEnvStrike); v {
	case "", "allow":
		return false, nil
	case "forbid":
		return true, nil
	default:
		return false, fmt.Errorf("%s must be 'allow' or 'forbid', got %q", artifactBudgetEnvStrike, v)
	}
}

// artifactBudgetOf is the budget of an artifact of the table: the project's own, else the table's.
func artifactBudgetOf(env func(string) string, name string) (int64, error) {
	for _, r := range artifactBudgetTable() {
		if r.Name == name {
			key := artifactBudgetEnvOf(name)
			return artifactBudgetNumber(key, env(key), r.Tokens, 1)
		}
	}
	return 0, fmt.Errorf("%s has no budget", name)
}

// artifactBudgetCeiling is the figure past which a budget blocks.
func artifactBudgetCeiling(budget, grace int64) int64 { return budget + budget*grace/100 }
