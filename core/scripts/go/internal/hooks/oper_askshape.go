package hooks

import "ai-dlc/internal/base"

func init() { Attach("ask-shape", evPre, 1, OperAskShape) }

// OperAskShape refuses a call with a question that does not badge exactly one option "(Recommended)", or that
// neither carries a locator for what it states nor closes with "No premise: <reason>". A payload whose
// questions cannot be read is no objection.
func OperAskShape(_ base.World, p Payload) Answer {
	if p.ToolName != operAskTool {
		return Answer{}
	}
	questions, ok := operAskQuestions(p.ToolInput)
	if !ok {
		return Answer{}
	}
	return Answer{Deny: operAskJudge(questions)}
}
