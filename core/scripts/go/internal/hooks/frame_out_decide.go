package hooks

import (
	"bytes"
	"encoding/json"
	"strings"
)

// frameSpecific is the event's own part of the answer.
type frameSpecific struct {
	HookEventName            string          `json:"hookEventName"`
	PermissionDecision       string          `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string          `json:"permissionDecisionReason,omitempty"`
	UpdatedInput             json.RawMessage `json:"updatedInput,omitempty"`
	AdditionalContext        string          `json:"additionalContext,omitempty"`
}

// frameObject is the one JSON object the program prints.
type frameObject struct {
	Decision           string         `json:"decision,omitempty"`
	Reason             string         `json:"reason,omitempty"`
	SuppressOutput     bool           `json:"suppressOutput,omitempty"`
	HookSpecificOutput *frameSpecific `json:"hookSpecificOutput,omitempty"`
	SystemMessage      string         `json:"systemMessage,omitempty"`
	TerminalSequence   string         `json:"terminalSequence,omitempty"`
}

// frameRender turns the total into what the program writes: standard output, and for the one event that has
// no other place for them (PreCompact) the operator's messages on standard error. The exit is 0.
//
// Every event but the two compaction events gets exactly one JSON object. PreCompact's standard output IS
// the instructions for the compaction, and PostCompact's is a line shown to the operator, so those two get
// plain text, never an object, and nothing at all when there is nothing to say.
func frameRender(t frameTotal, notes ...string) (stdout, stderr []byte) {
	msgs := t.messages(notes...)
	context := strings.Join(t.Context, frameJoin)
	message := strings.Join(msgs, frameJoin)

	switch t.Event {
	case evPreC:
		// Observed: whatever stands on standard output here, a JSON object included, is handed to the
		// compaction as its instructions. So only the rows' context goes there, and what is for the
		// operator goes to standard error.
		if message != "" {
			stderr = []byte(message + "\n")
		}
		if context != "" {
			stdout = []byte(context + "\n")
		}
		return stdout, stderr
	case evPostC:
		all := append(append([]string{}, msgs...), t.Context...)
		if len(all) == 0 {
			return nil, nil
		}
		return []byte(strings.Join(all, "\n") + "\n"), nil
	}

	o := frameObject{SystemMessage: message, TerminalSequence: t.Terminal}
	spec := frameSpecific{HookEventName: t.Event}
	switch t.Event {
	case evPre:
		switch {
		case len(t.Deny) > 0:
			spec.PermissionDecision = "deny"
			spec.PermissionDecisionReason = strings.Join(t.Deny, frameJoin)
		case len(t.Allow) > 0:
			spec.PermissionDecision = "allow"
			spec.PermissionDecisionReason = strings.Join(t.Allow, frameJoin)
		}
		if len(t.Deny) == 0 && len(t.Rewrite) > 0 {
			spec.UpdatedInput = t.Rewrite
		}
		spec.AdditionalContext = context
	case evStop, evSub:
		if len(t.Deny) > 0 {
			o.Decision = "block"
			o.Reason = strings.Join(t.Deny, frameJoin)
			o.SuppressOutput = t.Event == evStop
		}
		spec.AdditionalContext = context
	case evPost:
		if len(t.Feedback) > 0 {
			o.Decision = "block"
			o.Reason = strings.Join(t.Feedback, frameJoin)
		}
		spec.AdditionalContext = context
	case evNotify:
		// A notification takes no context: what a row gave as context is shown to the operator.
		if context != "" {
			o.SystemMessage = strings.Join(append(append([]string{}, msgs...), t.Context...), frameJoin)
		}
	default: // UserPromptSubmit, SessionStart, PostToolBatch
		spec.AdditionalContext = context
	}
	if spec.PermissionDecision != "" || len(spec.UpdatedInput) > 0 || spec.AdditionalContext != "" {
		o.HookSpecificOutput = &spec
	}
	return frameJSON(o), nil
}

// frameJSON is one object on one line. The characters <, > and & are written as they are.
func frameJSON(o frameObject) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(o); err != nil {
		return []byte("{}\n")
	}
	return b.Bytes()
}
