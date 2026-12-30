package hooks

import (
	"bytes"
	"encoding/json"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// operSessionFacts is what one session's transcript says to the acknowledge check.
type operSessionFacts struct {
	Kind       steer.SessionFacts
	SkillCall  bool // a Skill call of the pipeline skill, whatever the order of its keys, plugin-qualified or not
	RouterRead bool // the router step's file was read
}

var (
	operSessionRouterRe    = regexp.MustCompile(`"file_path":"[^"]*steps/route\.md"`)
	operSessionSkillToolRe = regexp.MustCompile(`"name"[ \t]*:[ \t]*"Skill"`)
	operSessionSkillAnyRe  = regexp.MustCompile(`"skill"[ \t]*:[ \t]*"[^"]*"`)
	operSessionSkillPipeRe = regexp.MustCompile(`"skill"[ \t]*:[ \t]*"([^"]*:)?` + steer.SkillPipeline + `"`)
	operSessionNameKey     = []byte(`"name":"`)
	operSessionRouterFile  = []byte("steps/route.md")
	operSessionSkillWord   = []byte("kill")
)

// operSessionScan reads the facts from the transcript's raw lines, a damaged one and a copy of earlier messages
// included. What a damaged line may hold is decided per fact, each time towards the check that then runs:
//   - a Skill call: a damaged line that names the Skill tool without a whole skill value, or that holds the
//     pipeline skill's value without the tool, counts as the call. Rule 8 is then asked.
//   - the router: only a whole path counts, on a damaged line too. A path that is cut, or that is not text in
//     every locale, is no Read of the router. The remedy of the refusal is that one Read.
func operSessionScan(data []byte) operSessionFacts {
	f := operSessionFacts{Kind: steer.SessionKindOf(data)}
	record.TranscriptEachLine(data, func(_ int, line []byte) {
		if !f.RouterRead && bytes.Contains(line, operSessionRouterFile) {
			f.RouterRead = operSessionRouter(line)
		}
		if !f.SkillCall && bytes.Contains(line, operSessionSkillWord) {
			f.SkillCall = operSessionSkill(line)
		}
	})
	return f
}

// operSessionRouter: the line holds the router's path as a tool's file, and that tool is not one that writes: a
// refused write of the router's own file is no Read of it.
func operSessionRouter(line []byte) bool {
	for _, at := range operSessionRouterRe.FindAllIndex(line, -1) {
		hit := line[at[0]:at[1]]
		if !utf8.Valid(hit) || bytes.IndexByte(hit, 0) >= 0 {
			continue
		}
		if i := bytes.LastIndex(line[:at[0]], operSessionNameKey); i >= 0 {
			name := line[i+len(operSessionNameKey) : at[0]]
			if j := bytes.IndexByte(name, '"'); j >= 0 && operAckWrites(string(name[:j])) {
				continue
			}
		}
		return true
	}
	return false
}

func operSessionSkill(line []byte) bool {
	tool, pipe := operSessionSkillToolRe.Match(line), operSessionSkillPipeRe.Match(line)
	if tool && pipe {
		return true
	}
	if !tool && !pipe || json.Valid(line) {
		return false
	}
	return pipe || !operSessionSkillAnyRe.Match(line)
}
