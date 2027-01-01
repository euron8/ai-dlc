package prov

import (
	"fmt"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// DefaultProfile is the stamp profile used when none is named: the convergence cycle's.
const DefaultProfile = "story-provenance"

const verdictMet = "EXIT_CONDITION_MET"

// stampArgs is the stamp verb's command line.
type stampArgs struct {
	Terminal, Series string
	Profile          string
	ToolUseID        string
	Check            bool
	Strip            bool
	Stories          []string
}

// parseStampArgs reads the command line. bad is "" or why it cannot be used; "usage" asks for the usage line.
func parseStampArgs(args []string) (a stampArgs, bad string) {
	a.Profile = DefaultProfile
	value := func(i int) (string, bool) {
		if i+1 >= len(args) {
			return "", false
		}
		return args[i+1], true
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		var to *string
		switch arg {
		case "--terminal":
			to = &a.Terminal
		case "--series":
			to = &a.Series
		case "--profile":
			to = &a.Profile
		case "--tool-use-id":
			to = &a.ToolUseID
		case "--strip":
			a.Strip = true
			continue
		case "--check":
			a.Check = true
			continue
		case "--":
			a.Stories = append(a.Stories, args[i+1:]...)
			i = len(args)
			continue
		default:
			if strings.HasPrefix(arg, "-") {
				return a, "unknown argument: " + arg
			}
			a.Stories = append(a.Stories, arg)
			continue
		}
		v, ok := value(i)
		if !ok {
			return a, arg + " needs a value"
		}
		*to = v
		i++
	}
	if a.Strip {
		if a.Terminal != "" || a.Series != "" || a.Check || a.ToolUseID != "" || a.Profile != DefaultProfile {
			return a, "--strip takes story files alone: no --terminal, --series, --profile, --tool-use-id or --check"
		}
		if len(a.Stories) == 0 {
			return a, "usage"
		}
		return a, ""
	}
	if a.Terminal != "" && a.Series != "" {
		return a, "--terminal and --series were both given: name the pass, or the series whose highest pass is taken, not both"
	}
	if (a.Terminal == "" && a.Series == "") || len(a.Stories) == 0 {
		return a, "usage"
	}
	return a, ""
}

var passNumber = regexp.MustCompile(`p([0-9]+)\.md$`)

// moreDigits reports whether a is the larger of two runs of decimal digits.
func moreDigits(a, b string) bool {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return a > b
}

// pickSeries chooses the terminal pass of a series from the file names in the series' directory: among the
// names that open with the prefix and end in p<N>.md, the one with the highest N, the first in the given
// order on a tie. A repair pass and a resolution record are never a pass of the series.
func pickSeries(prefix string, names []string) (name string, ok bool) {
	best := ""
	for _, n := range names {
		if !strings.HasPrefix(n, prefix) || strings.Contains(n, "-resolution-p") || strings.Contains(n, "-repair-") {
			continue
		}
		m := passNumber.FindStringSubmatch(n)
		if m == nil {
			continue
		}
		if !ok || moreDigits(m[1], best) {
			name, best, ok = n, m[1], true
		}
	}
	return name, ok
}

// stampPlan is what a readable, stampable pass gives.
type stampPlan struct {
	Profile   Profile
	OneShot   bool              // the profile carries no verdict: the pass reviewed one story, named by its artifact field
	Pass      FieldSet          // the fields of the block that was read: the last
	Blocks    []Block           // every whole block of the pass, in its text: they agree, and an id is written into each
	Values    map[string]string // what is written: the pass's batch-invariant values, the skill under its current name
	Legacy    map[string]string // the same with the skill name as the pass wrote it: accepted on a story, never written
	ToolUseID string
	Backfill  bool   // the pass's own id line differs from the id used
	Verdict   string // for the report
}

// decidePass reads the pass and says whether stories can be stamped from it. why is "" or the refusal;
// exit is then 1, or 2 when it is the schema that cannot be judged by.
func decidePass(s Schema, profileName, passPath, text, override string) (plan stampPlan, exit int, why string) {
	prof, known := s.Profiles[profileName]
	if !known || !prof.Stamp {
		return plan, 2, fmt.Sprintf("--profile '%s' is not a profile a story is stamped under. Those are: %s", profileName, strings.Join(s.StampProfiles(), ", "))
	}
	plan.Profile = prof
	plan.OneShot = !contains(prof.BatchInvariant, "verdict")

	blocks := Blocks(s, text)
	if len(blocks) == 0 {
		extra := ""
		if HasMarker(s, text) {
			extra = " (a marker is present but cannot be parsed: a malformed envelope)"
		}
		return plan, 1, fmt.Sprintf("terminal pass %s carries no parseable provenance block%s", passPath, extra)
	}
	plan.Blocks = blocks
	last := blocks[len(blocks)-1]
	f, _, ok := Fields(s, last.Body)
	if !ok {
		return plan, 1, fmt.Sprintf("terminal pass %s's provenance block is malformed", passPath)
	}
	if twice := Clashes(s, last.Body); len(twice) > 0 {
		fix := "Write the next pass, which gives the key once"
		if plan.OneShot { // no pass follows it
			fix = "Have the reviewer give the key once in its block, with the value the review ran with"
		}
		return plan, 1, fmt.Sprintf("terminal pass %s: %s. %s, then stamp again", passPath, twice[0], fix)
	}
	if keys := Differing(s, blocks); len(keys) > 0 {
		fix := "Write the next pass, with one provenance block"
		if plan.OneShot { // no pass follows it
			fix = "Have the reviewer leave one provenance block in the file"
		}
		return plan, 1, fmt.Sprintf("terminal pass %s: %s. %s, then stamp again", passPath, DifferingText(keys), fix)
	}
	plan.Pass = f
	plan.Verdict = f.Get("verdict")

	accepted := AcceptedSkills(s, prof.PinSkill)
	if !contains(accepted, f.Get("skill")) {
		var others []string
		for _, a := range accepted {
			if a != prof.PinSkill {
				others = append(others, a)
			}
		}
		alt := "none"
		if len(others) > 0 {
			alt = strings.Join(others, ", ")
		}
		return plan, 1, fmt.Sprintf("terminal pass cites skill '%s', expected '%s' (or a superseded name for it: %s)", f.Get("skill"), prof.PinSkill, alt)
	}
	if (prof.PinSkill == skillOneShot || prof.PinSkill == skillOneShotWas) && s.LensPins[skillOneShot] != lensOneShot {
		return plan, 2, fmt.Sprintf("profile '%s' pins %s, which needs the schema's lens_pins to map %s to %s, and %s does not. Refusing to stamp a block the check would refuse to judge", profileName, prof.PinSkill, skillOneShot, lensOneShot, s.Path)
	}
	canon := canonicalSkill(s, f.Get("skill"))
	if want, pinned := s.LensPins[canon]; pinned && f.Get("skill") == canon && f.Get("lens") != want {
		return plan, 1, fmt.Sprintf("terminal pass cites %s with lens '%s', and a pin on %s requires lens: %s. Add `lens: %s` to the terminal pass's block, then stamp again", canon, f.Get("lens"), canon, want, want)
	}
	if !plan.OneShot {
		if plan.Verdict != verdictMet {
			return plan, 1, fmt.Sprintf("terminal pass verdict is '%s', not %s. A story's block notarizes a CONVERGED cycle: run more passes (or resolve the hard block) until the terminal pass is %s, then stamp again", plan.Verdict, verdictMet, verdictMet)
		}
	} else if plan.Verdict != "" {
		return plan, 1, fmt.Sprintf("profile '%s' is a ONE-SHOT profile and its terminal pass must carry no verdict, but this one stamps '%s'. A verdict means a convergence pass was handed to the one-shot door; stamp it with the convergence profile instead", profileName, plan.Verdict)
	}

	// The id is judged below: an id given on the command line stands in for the pass's own.
	for _, spec := range s.Fields {
		if v := f.Get(spec.Name); spec.Required && spec.Name != "tool_use_id" && Unfilled(v) {
			return plan, 1, fmt.Sprintf("terminal pass %s leaves %s at the taught placeholder '%s'. Write the value the pass ran with into its block, then stamp again", passPath, spec.Name, v)
		}
	}

	plan.Values, plan.Legacy = map[string]string{}, map[string]string{}
	for _, k := range prof.BatchInvariant {
		if v := f.Get(k); v != "" {
			plan.Values[k], plan.Legacy[k] = v, v
		}
	}
	// No new block is written under a superseded name: the old name is stamped as the current one, with
	// the lens the old name implied.
	if skill, has := plan.Values["skill"]; has {
		plan.Values["skill"] = canonicalSkill(s, skill)
		if lens, pinned := s.LensPins[plan.Values["skill"]]; pinned && contains(prof.BatchInvariant, "lens") {
			plan.Values["lens"] = lens
		}
	}

	tid := override
	from := "the --tool-use-id override"
	if tid == "" {
		tid, from = plan.Values["tool_use_id"], "terminal pass "+passPath
	}
	spec, _ := s.Field("tool_use_id")
	placeholder := isForbidden(spec, tid)
	if re := s.Patterns["tool_use_id"]; re == nil || !matchWhole(re, tid) || placeholder {
		what := "is not a valid toolu_ id"
		if placeholder {
			what = "is a placeholder literal the schema forbids"
		}
		return plan, 1, fmt.Sprintf("tool_use_id from %s %s (%q). Take the tool_use_id of the row of the adversary that wrote %s, in _bmad-output/spawn-ledger.jsonl, and stamp again with --tool-use-id <toolu_...>. Refusing to stamp a malformed id onto the stories", from, what, tid, passPath)
	}
	plan.ToolUseID = tid
	plan.Values["tool_use_id"], plan.Legacy["tool_use_id"] = tid, tid
	plan.Backfill = f.Get("tool_use_id") != tid
	return plan, 0, ""
}

// canonicalSkill is the name a new block is written under: a superseded name becomes its current one.
func canonicalSkill(s Schema, name string) string {
	if cur, old := s.Superseded[name]; old {
		return cur
	}
	return name
}

// render is the block for one story: the profile's fields in the profile's order, the per-story ones
// always, the others when the pass had them.
func render(s Schema, prof Profile, vals map[string]string, artifact, sha string) string {
	out := []string{s.Open}
	for _, name := range prof.Fields {
		switch {
		case name == "artifact" && contains(prof.PerStory, name):
			out = append(out, name+": "+artifact)
		case name == "artifact_sha" && contains(prof.PerStory, name):
			out = append(out, name+": "+sha)
		case contains(prof.PerStory, name):
			out = append(out, name+": "+vals[name])
		default:
			if v, has := vals[name]; has {
				out = append(out, name+": "+v)
			}
		}
	}
	out = append(out, s.Close)
	return strings.Join(out, "\n")
}

// storyAnswer is one story against the pass.
type storyAnswer struct {
	New     string // the story as a stamp leaves it: its body, an empty line, the one block, a newline
	Current bool   // the story is already exactly that
	Legacy  bool   // the story is exactly that under the skill name the pass wrote: current for a check
	Why     string // for a story that is neither: what a check reports
}

// decideStory compares one story with what the pass gives. artifact is the path its block names it by.
func decideStory(s Schema, plan stampPlan, text, artifact string) storyAnswer {
	body := storyBody(s, text)
	sha := BodySha(s, text)
	a := storyAnswer{New: body + "\n" + render(s, plan.Profile, plan.Values, artifact, sha) + "\n"}
	a.Current = text == a.New
	a.Legacy = text == body+"\n"+render(s, plan.Profile, plan.Legacy, artifact, sha)+"\n"
	if !a.Current && !a.Legacy {
		a.Why = "the block does not match the one the terminal pass gives (fields differ from the pass, artifact_sha is stale, or the block is not the one last thing in the file)"
		if len(Blocks(s, text)) == 0 {
			a.Why = "no provenance block"
		}
	}
	return a
}

// storyArtifact is the artifact value a story's own last block carries, "" when it has no readable block.
func storyArtifact(s Schema, text string) string {
	blocks := Blocks(s, text)
	if len(blocks) == 0 {
		return ""
	}
	f, _, ok := Fields(s, blocks[len(blocks)-1].Body)
	if !ok {
		return ""
	}
	return f.Get("artifact")
}

// backfill writes the id into the pass: every "tool_use_id:" line of the blocks gets the id, for one left as it
// was would give the key two values, and no other byte of the pass changes. raw is the pass as it is on disk; the
// offsets of the blocks, which stand in the order of the file, count in the same pass as Text returns it. changed
// is false when no block has such a line at the start of a line that does not hold the id already.
func backfill(raw []byte, blocks []Block, tid string) (out []byte, changed bool) {
	kept := 0 // the bytes of raw that out holds, as they were or rewritten
	const key = "tool_use_id:"
	for _, b := range blocks {
		from, to := rawOffset(raw, b.Start), rawOffset(raw, b.End)
		for i := from; i < to; i++ {
			atLineStart := i == from || raw[i-1] == '\n' || raw[i-1] == '\r'
			if !atLineStart || !strings.HasPrefix(string(raw[i:min(to, i+len(key))]), key) {
				continue
			}
			end := i
			for end < len(raw) && raw[end] != '\n' && raw[end] != '\r' {
				end++
			}
			line := key + " " + tid
			if string(raw[i:end]) != line {
				out = append(append(out, raw[kept:i]...), line...)
				kept = end
			}
		}
	}
	if kept == 0 {
		return raw, false
	}
	return append(out, raw[kept:]...), true
}

// rawOffset turns an offset in a text Text returned into the offset of the same place in the file's
// bytes: a carriage return and newline pair is one character of the text and two bytes of the file.
func rawOffset(raw []byte, textOff int) int {
	t := 0
	for i := 0; i < len(raw); i++ {
		if t == textOff {
			return i
		}
		if raw[i] == '\r' && i+1 < len(raw) && raw[i+1] == '\n' {
			i++
		}
		t++
	}
	return len(raw)
}
