package push

import (
	"slices"

	"ai-dlc/internal/base"
)

// When says at which point of a push a row runs.
type When int

const (
	BeforeDeleteOnly When = iota // before a push that only deletes ends; the row is given git's ref lines
	OnTheTree                    // over the pushed tree
	WithTests                    // just before the project's own tests, when it has a test directory
)

// Row is one rule a push runs: the verb that owns it, the arguments the push gives it, and the reasons for
// which its SKIP lets the push through. Any other SKIP fails the push, as at the gate.
type Row struct {
	Title string
	Verb  string
	Args  []string
	Skips []string
	When  When
}

// Rows is the list of rules a push runs in a layout, in the order they run.
func Rows(l base.Layout) []Row {
	var out []Row
	for _, r := range table {
		if of, ok := r.in[l]; ok {
			r.row.Args, r.row.Skips = slices.Clone(of.args), slices.Clone(of.skips)
			out = append(out, r.row)
		}
	}
	return out
}

type given struct{ args, skips []string }

type tableRow struct {
	row Row
	in  map[base.Layout]given // the layouts the row runs in, and what it is given there
}

const (
	in = base.Installed
	di = base.Distribution
)

// A project that has produced no artifact, declares no roles or registers nothing has nothing for the row
// to judge: those are the reasons declared here.
var table = []tableRow{
	{Row{Title: "trunk push (the Step 5b backfill commit is the only one this arm bounds)",
		Verb: "check audit-backfill", When: BeforeDeleteOnly},
		map[base.Layout]given{in: {skips: []string{"empty"}}}},
	{Row{Title: "layer entries (Rule 27: override base_sha, catalog collisions)", Verb: "check layer-entries", When: OnTheTree},
		map[base.Layout]given{in: {}}},
	{Row{Title: "compact-window invariant", Verb: "check compact-window", When: OnTheTree},
		map[base.Layout]given{in: {}}},
	{Row{Title: "taught schema == read schema (provenance examples derive from schemas/)", Verb: "sync taught-schema", When: OnTheTree},
		map[base.Layout]given{in: {args: []string{"--check"}}, di: {args: []string{"--check"}}}},
	{Row{Title: "stray party-mode provenance (no forged block outside a ceremony home)", Verb: "provenance strays", When: OnTheTree},
		map[base.Layout]given{in: {}, di: {}}},
	{Row{Title: "re-attach budget (SKILL.md resident region)", Verb: "check reattach-budget", When: OnTheTree},
		map[base.Layout]given{di: {}}},
	{Row{Title: "rule-file audit (origin tags, dates, dangling pointers)", Verb: "check rule-files", When: OnTheTree},
		map[base.Layout]given{
			in: {args: []string{"--fail-on", "local-deterministic"}},
			di: {args: []string{"--fail-on", "deterministic"}}}},
	{Row{Title: "artifact paths (the directory is the only sprint slot)", Verb: "check artifact-paths", When: OnTheTree},
		map[base.Layout]given{in: {skips: []string{"empty"}}}},
	{Row{Title: "write-format steering (each shared append-only artifact declares its entry format)", Verb: "check write-format", When: OnTheTree},
		map[base.Layout]given{
			in: {args: []string{"--report"}, skips: []string{"pre-adoption"}},
			di: {args: []string{"--max-undeclared", "15"}}}},
	{Row{Title: "agent definitions (a role's configured effort binds through .claude/agents/, or not at all)", Verb: "sync agents", When: OnTheTree},
		map[base.Layout]given{
			in: {args: []string{"--check"}, skips: []string{"empty"}},
			di: {args: []string{"--check"}, skips: []string{"empty"}}}},
	{Row{Title: "hook registration (a hook on disk that nothing registers never fires)", Verb: "check hook-registration", When: OnTheTree},
		map[base.Layout]given{in: {skips: []string{"empty"}}}},
	{Row{Title: "fixture drivability (a skipped fixture reads like one that passed)", Verb: "check drivability", When: WithTests},
		map[base.Layout]given{in: {skips: []string{"empty"}}}},
}
