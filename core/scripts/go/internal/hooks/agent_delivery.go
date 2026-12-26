package hooks

import (
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// agentDeliveryRow records a message that did not arrive in the pipeline's flow log. It judges nothing: the call
// goes on as it was, and a record that could not be written is told to the operator.
func agentDeliveryRow(w base.World, p Payload) Answer {
	if p.ToolName != "SendMessage" || !agentDeliveryFailed(p.ToolResponse) {
		return Answer{}
	}
	entry := agentDeliveryEntry(w.Now().UTC().Format(time.RFC3339), p.SessionID, p.ToolInput, p.ToolResponse)
	if err := record.HandoffLogAppend(w, entry); err != nil {
		return Answer{Message: "a message that did not arrive could not be recorded in the flow log: " + err.Error()}
	}
	return Answer{}
}
