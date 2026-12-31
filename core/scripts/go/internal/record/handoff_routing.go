package record

import (
	"encoding/json"
	"errors"

	"ai-dlc/internal/base"
)

// HandoffRouting is the pause-routing declaration: what the lead is told when the pipeline pauses, and the
// two patterns that say an operator asked for a handoff. Its values live in the declaration alone; they are
// read from the installed file at run time and no Go file holds one.
type HandoffRouting struct {
	BranchText     string `json:"pause_branch_text"`
	PromptPreamble string `json:"prompt_pause_preamble"`
	AnswerPreamble string `json:"answer_pause_preamble"`
	IntentPattern  string `json:"handoff_intent_pattern"`
	MentionPattern string `json:"handoff_mention_exclusion_pattern"`
}

// HandoffRoutingPath is where the declaration is in the World's layout.
func HandoffRoutingPath(w base.World) (string, error) {
	p, ok := OursPath(w, handoffRoutingDist)
	if !ok {
		return "", errors.New("the layout has no place for " + handoffRoutingDist)
	}
	return p, nil
}

// HandoffRoutingRead reads the installed declaration. A missing file wraps fs.ErrNotExist. A declaration
// that is not JSON, or has one of its five values empty, is an error: every reader joins these texts, and
// an empty one would shorten the instruction on every channel at once.
func HandoffRoutingRead(w base.World) (HandoffRouting, error) {
	p, err := HandoffRoutingPath(w)
	if err != nil {
		return HandoffRouting{}, err
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return HandoffRouting{}, err
	}
	var r HandoffRouting
	if err := json.Unmarshal(data, &r); err != nil {
		return HandoffRouting{}, errors.New(base.ShownName(p) + " is not JSON: " + err.Error())
	}
	for name, v := range map[string]string{
		"pause_branch_text": r.BranchText, "prompt_pause_preamble": r.PromptPreamble, "answer_pause_preamble": r.AnswerPreamble,
		"handoff_intent_pattern": r.IntentPattern, "handoff_mention_exclusion_pattern": r.MentionPattern,
	} {
		if v == "" {
			return HandoffRouting{}, errors.New(base.ShownName(p) + " declares no " + name)
		}
	}
	return r, nil
}

// HandoffRequest says whether one piece of operator text asks for a handoff: it matches the declaration's
// intent pattern and not its exclusion, in any letter case. ok is false when the declaration cannot be read
// or a pattern does not compile; the text is then not known to be a request.
func HandoffRequest(w base.World, text string) (request, ok bool) {
	p, err := HandoffRoutingPath(w)
	if err != nil {
		return false, false
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return false, false
	}
	intent, mention, ok := handoffPatterns(data)
	if !ok {
		return false, false
	}
	return handoffRequestRow(text, intent, mention), true
}
