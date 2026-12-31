package jointest

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/round"
)

// The step files that run a planning, story or sprint-review gate are the rows of the seats row's table, and each
// party row holds the seats and the seat word its step states.
var (
	owedGateRE  = regexp.MustCompile(`gate validation \[(planning|story)\]|--gate (planning|story|sprint-review) `)
	owedSeatsRE = regexp.MustCompile(`(?m)(?:\*\*party-mode seats / subject:\*\* |^)((?:PM|SM|UX|CIS|QA|TEA|Dev|Architect)(?:(?:, | and )(?:PM|SM|UX|CIS|QA|TEA|Dev|Architect))+)(?: \(seat word| walk through| evaluate every)`)
)

func TestJoinSeatsOwedSteps(t *testing.T) {
	files := proseFiles(t, repoRoot(t), skillDir+"/steps/")
	rows := map[string]round.OwedStep{}
	for _, r := range round.OwedSteps() {
		if _, twice := rows[r.Step]; twice {
			t.Errorf("%s has two rows", r.Step)
		}
		rows[r.Step] = r
	}
	gated := 0
	for path, text := range files {
		name := strings.TrimPrefix(path, skillDir+"/steps/")
		if name == "gate-validation.md" || !owedGateRE.MatchString(strings.Join(base.FieldsAwk(text), " ")+" ") {
			continue
		}
		gated++
		row, ok := rows[name]
		if !ok {
			t.Errorf("%s runs a gate and has no row", name)
			continue
		}
		seats := owedSeatsRE.FindAllStringSubmatch(text, -1)
		if row.NoParty {
			if len(seats) != 0 || strings.Contains(text, "seat word") {
				t.Errorf("%s is a row with no party round and states seats", name)
			}
			continue
		}
		if len(seats) != 1 {
			t.Errorf("%s: %d seat lists", name, len(seats))
			continue
		}
		var got []string
		for _, s := range strings.Split(strings.ReplaceAll(seats[0][1], " and ", ", "), ", ") {
			got = append(got, base.LowerASCII(s))
		}
		want := slices.Clone(row.Seats)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s states the seats %v, the row holds %v", name, got, want)
		}
		if n := strings.Count(text, "seat word `"); n != 1 || !strings.Contains(text, "seat word `"+row.Word+"`") {
			t.Errorf("%s does not state the seat word %q once", name, row.Word)
		}
	}
	for name := range rows {
		if _, ok := files[skillDir+"/steps/"+name]; !ok || !owedGateRE.MatchString(strings.Join(base.FieldsAwk(files[skillDir+"/steps/"+name]), " ")+" ") {
			t.Errorf("the row %s is no step file that runs a planning, story or sprint-review gate", name)
		}
	}
	if gated == 0 {
		t.Fatal("no step file runs a gate: the scan is blind")
	}
}
