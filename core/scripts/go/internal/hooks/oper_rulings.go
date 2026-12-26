package hooks

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() { Attach("standing-rulings", evPre, 1, OperRulings) }

// OperRulings refuses a call whose question has exactly the header of an active, sourced standing ruling and
// does not carry that row's own escape. A payload with no readable questions, and no record, is no objection.
// A header that could not be judged is not held, and the operator is told why.
func OperRulings(w base.World, p Payload) Answer {
	if p.ToolName != operAskTool {
		return Answer{}
	}
	questions, ok := operAskQuestions(p.ToolInput)
	if !ok {
		return Answer{}
	}
	var asked []operRulingsAsked
	for _, q := range questions {
		header := operRulingsHeader(q.Header)
		if header == "" {
			continue
		}
		// Called through the registry: a panic in the lookup comes back as exit 2, never as a refused call.
		res := base.Call(w, record.DecRulingLookupVerb, header)
		a := operRulingsAsked{Header: header, Text: q.Text, Exit: res.Exit}
		switch res.Exit {
		case 0:
			a.ID, a.Ruling, a.Source = res.Values["id"], res.Values["ruling"], res.Values["source"]
		case 1:
		default:
			var why []string
			for _, f := range res.Findings {
				why = append(why, base.FindingLine(f))
			}
			if len(why) == 0 {
				why = append(why, base.TrimSpaceC(string(res.PrintedErr)))
			}
			a.Why = strings.Join(why, "; ")
		}
		asked = append(asked, a)
	}
	deny, message := operRulingsJudge(asked)
	return Answer{Deny: deny, Message: message}
}
