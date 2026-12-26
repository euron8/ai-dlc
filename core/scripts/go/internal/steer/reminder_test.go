package steer

import (
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/record"
)

const (
	tagOpen  = reminderOpen
	tagClose = reminderClose
	note     = tagOpen + "note" + tagClose
	noteLong = tagOpen + "\none\ntwo\n" + tagClose
)

// transcriptLine is one written line as the readers are given it.
func transcriptLine(t *testing.T, line any) record.TranscriptLine {
	t.Helper()
	lines, _ := record.TranscriptParse(jsonl(t, line), record.TranscriptOptions{})
	if len(lines) != 1 {
		t.Fatalf("%d lines", len(lines))
	}
	return lines[0]
}

func TestReminderCut(t *testing.T) {
	for _, c := range []struct{ name, raw, want string }{
		{"no tag", "a b", "a b"},
		{"a block between words", "a " + note + "b" + note + " c", "a b c"},
		{"a block of many lines", "a\n" + noteLong + "\nb", "a\n\nb"},
		{"a tag named first, then a block", tagOpen + " shows up in my log. Stop story 4.\n" + noteLong, tagOpen + " shows up in my log. Stop story 4.\n"},
		{"a tag named within, then a block on one line", "why does " + tagOpen + " show?\nStop story 4.\n" + note, "why does " + tagOpen + " show?\nStop story 4.\n"},
		{"a tag named at a line's end, then a block", "what is " + tagOpen + "\nStop story 4.\n" + noteLong, "what is " + tagOpen + "\nStop story 4.\n"},
		{"a block straight after a block", noteLong + noteLong + "go", "go"},
		{"a closing tag alone", "a " + tagClose + " b", "a " + tagClose + " b"},
		{"an opening tag alone", "a " + tagOpen + " b", "a " + tagOpen + " b"},
		{"a closing tag after a block", note + "a" + tagClose + "b" + note, "a" + tagClose + "b"},
		{"a block as the harness writes one that names the tag", "go on\n" + tagOpen + "\nthe " + tagOpen + " block is ours\n" + tagClose, "go on\n"},
		{"a block with the tag named at the end of a line", tagOpen + "\nthe tag is " + tagOpen + "\nand it goes on\n" + tagClose + " stop", " stop"},
		{"the same with text after it", tagOpen + "\nsee `" + tagOpen + "`\n" + tagClose + "\nstop", "\nstop"},
		{"a block inside a block, on one line", tagOpen + "a" + tagOpen + "b" + tagClose + "c" + tagClose, tagOpen + "ac" + tagClose},
	} {
		if got := reminderCut(c.raw); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The operator's words between a named tag and a real block count for the audit and for OperatorPrompt. They are
// no quote for the citation, which keeps the cut of the program it replaces, and neither is a block's own text.
func TestReminderWordsAuditedNotCited(t *testing.T) {
	o := realOrigin(t)
	raw := tagOpen + " shows up in my log. " + quote + ".\n" + noteLong
	if got, want := OperatorPrompt(o, raw), tagOpen+" shows up in my log. "+quote+"."; got != want {
		t.Errorf("OperatorPrompt: %q, want %q", got, want)
	}
	if got := OperatorPrompt(o, noteLong+"\n"+note); got != "" {
		t.Errorf("blocks alone are a prompt: %q", got)
	}
	agent := toolUse("a1", "Agent", obj{"prompt": "x", "name": "dev-1"})
	if got := audited(t, userText(10, raw), assistant(20, "m1", agent)); len(got.steamrolled) != 1 {
		t.Errorf("a dispatch after the operator's words: %+v", got.all())
	}
	if got := audited(t, userText(10, noteLong), assistant(20, "m1", agent)); len(got.steamrolled) != 0 {
		t.Errorf("a dispatch after a block alone: %+v", got.all())
	}
	w, _ := world(t)
	for _, c := range []struct {
		name, text string
		match      bool
	}{
		{"words after a block", noteLong + "\n" + quote, true},
		{"words before a block", quote + "\n" + noteLong, true},
		{"words between a named tag and a block", raw, false},
		{"a block's own words, before a tag it names", tagOpen + quote + ", says " + tagOpen + " more" + tagClose + "hello", false},
	} {
		text := map[string]any{
			"typed":  userText(5, c.text),
			"queued": attachment(5, obj{"type": "queued_command", "prompt": c.text, "origin": obj{"kind": "human"}}),
		}
		for how, line := range text {
			a := cited(w, oneFile(t, userText(1, "good morning to you all"), line), quote)
			if (a.Exit == 0) != c.match {
				t.Errorf("%s, %s: %+v", c.name, how, a)
			}
			if got := OperatorCitable(o, transcriptLine(t, line), nil, time.UTC); strings.Contains(got, quote) != c.match {
				t.Errorf("%s, %s: citable %q", c.name, how, got)
			}
		}
	}
}
