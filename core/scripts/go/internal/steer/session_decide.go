package steer

import (
	"bytes"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The two skills a session can be started by.
const (
	SkillPipeline = "ai-dlc"
	SkillUpdater  = "ai-dlc-update"
)

// Marker is what kind of session a transcript's marker says it is.
type Marker int

const (
	MarkerNone Marker = iota
	MarkerPipeline
	MarkerUpdater
)

func (m Marker) String() string {
	switch m {
	case MarkerPipeline:
		return "pipeline"
	case MarkerUpdater:
		return "updater"
	}
	return "none"
}

// SessionMarkerPattern finds a session marker in one raw transcript line: the user record of either skill
// typed as a command, or a Skill call naming either. It is matched on the line's bytes as written, never on
// a record written out again.
const SessionMarkerPattern = `"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"`

var (
	sessionMarkerRe = regexp.MustCompile(SessionMarkerPattern)
	sessionBlobOpen = []byte(`{"type":"api-request-blob"`)
	// A line that lists the skills a session was started with names each as an object opening with its name
	// and path.
	attachPipelineRe = regexp.MustCompile(`"type":"invoked_skills".*\{"name":"` + SkillPipeline + `","path":"`)
	attachUpdaterRe  = regexp.MustCompile(`"type":"invoked_skills".*\{"name":"` + SkillUpdater + `","path":"`)
	markerUpdaterEnd = [][]byte{[]byte("/" + SkillUpdater + "</command-name>"), []byte(`"skill":"` + SkillUpdater + `"`)}
	markerPipeEnd    = [][]byte{[]byte("/" + SkillPipeline + "</command-name>"), []byte(`"skill":"` + SkillPipeline + `"`)}
)

// SessionLineMarker is the LAST marker on one raw line: MarkerNone for a line with none, and for a line that
// copies earlier messages (an api-request blob line), whatever it holds. Bytes that are not UTF-8 change nothing.
func SessionLineMarker(line []byte) Marker {
	return sessionMarkerIn(line, true)
}

// sessionMarkerIn is the last marker on a line; without updater, the last one of the pipeline's.
func sessionMarkerIn(line []byte, updater bool) Marker {
	if bytes.HasPrefix(line, sessionBlobOpen) {
		return MarkerNone
	}
	m := MarkerNone
	for _, hit := range sessionMarkerRe.FindAll(line, -1) {
		switch {
		case bytes.HasSuffix(hit, markerUpdaterEnd[0]), bytes.HasSuffix(hit, markerUpdaterEnd[1]):
			if updater {
				m = MarkerUpdater
			}
		case bytes.HasSuffix(hit, markerPipeEnd[0]), bytes.HasSuffix(hit, markerPipeEnd[1]):
			m = MarkerPipeline
		}
	}
	return m
}

// SessionFacts are the three things a transcript says about its session's kind, kept apart so that each
// check composes its own answer from them.
type SessionFacts struct {
	Marker         Marker // the last marker in the transcript, less an updater's on a line that is not UTF-8
	AttachPipeline bool   // a skills-attachment line names the pipeline skill
	AttachUpdater  bool   // one names the updater skill, before any NUL on the line
}

// SessionKindOf reads the facts from transcript bytes, every raw line, a teammate's and a damaged one
// included; lines that copy earlier messages are left out. An updater's marker on a line that is not UTF-8 does
// not count: the hooks' grep finds it under C and may miss it under a UTF-8 locale, and it frees calls that the
// pipeline's holds back. The pipeline's counts on any line. The updater's attachment is looked for up to the
// line's first NUL, where the hooks' awk stops.
func SessionKindOf(data []byte) SessionFacts {
	var f SessionFacts
	record.TranscriptEachLine(data, func(_ int, line []byte) {
		if bytes.HasPrefix(line, sessionBlobOpen) {
			return
		}
		m := SessionLineMarker(line)
		if m == MarkerUpdater && !utf8.Valid(line) {
			m = sessionMarkerIn(line, false)
		}
		if m != MarkerNone {
			f.Marker = m
		}
		if attachPipelineRe.Match(line) {
			f.AttachPipeline = true
		}
		if text, _, _ := bytes.Cut(line, []byte{0}); attachUpdaterRe.Match(text) {
			f.AttachUpdater = true
		}
	})
	return f
}

// SessionKindOverride is the rule that a call's own payload decides for that call: a Skill call naming the
// updater skill is an updater's, one naming the pipeline skill is the pipeline's, and any other call takes
// the marker in force before it. skill is the call's skill input, "" when it has none.
func SessionKindOverride(tool, skill string, before Marker) Marker {
	if tool == "Skill" {
		switch skill {
		case SkillUpdater:
			return MarkerUpdater
		case SkillPipeline:
			return MarkerPipeline
		}
	}
	return before
}
