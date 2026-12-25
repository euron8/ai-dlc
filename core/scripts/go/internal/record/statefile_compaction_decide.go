package record

import (
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// StatefileCompaction is one compaction of the lead's conversation.
type StatefileCompaction struct {
	At            string // UTC, 2030-01-02T03:04:05Z
	Trigger       string
	Recovery      string // yes, no or degraded-persisted: whether the recovery text reached the lead
	InjectedBytes string // "" when nothing was injected; the line is then left out
	SummaryBytes  string
	Branch        string // "" when no branch is checked out
}

const statefileCompactionHeader = "# Compaction Log\n\n" +
	"Every conversation compaction during an AI/DLC sprint, written by\n" +
	"`.claude/hooks/ai-dlc-postcompact" + ".sh" + "`.\n\n" +
	"`recovery_injected: no` on an auto trigger means the lead resumed from the\n" +
	"summary alone -- the snapshot was never re-injected. That is the failure this\n" +
	"machinery exists to prevent; investigate before trusting the sprint's output.\n\n" +
	"Append-only. Rotates at sprint boundaries per Rule 25(c).\n\n" +
	"---\n"

// StatefileStampTime is a time as every state file writes it.
func StatefileStampTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// StatefileCompactionRender is what one compaction adds to the log: the log's own opening first when the log
// is missing or empty, then the entry. A line break inside a value becomes a blank, so an entry keeps its
// lines.
func StatefileCompactionRender(logIsEmpty bool, c StatefileCompaction) []byte {
	flat := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")
	var b strings.Builder
	if logIsEmpty {
		b.WriteString(statefileCompactionHeader)
	}
	b.WriteString("\n## " + flat.Replace(c.At) + "\n\n")
	b.WriteString("- trigger: " + flat.Replace(c.Trigger) + "\n")
	b.WriteString("- recovery_injected: " + flat.Replace(c.Recovery) + "\n")
	if c.InjectedBytes != "" {
		b.WriteString("- injected_bytes: " + flat.Replace(c.InjectedBytes) + "\n")
	}
	b.WriteString("- summary_bytes: " + flat.Replace(c.SummaryBytes) + "\n")
	b.WriteString("- branch: " + flat.Replace(c.Branch) + "\n")
	return []byte(b.String())
}

// StatefileCompactionParse reads the entries in file order: each "## " heading opens one, and its "- key:"
// lines fill it. The log's opening is not an entry.
func StatefileCompactionParse(data []byte) []StatefileCompaction {
	var out []StatefileCompaction
	for _, l := range splitLines(data) {
		l = strings.TrimRight(l, " \t\r")
		if at, ok := strings.CutPrefix(l, "## "); ok {
			out = append(out, StatefileCompaction{At: base.TrimSpaceC(at)})
			continue
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok || len(out) == 0 {
			continue
		}
		c, v := &out[len(out)-1], base.TrimSpaceC(v)
		switch k {
		case "- trigger":
			c.Trigger = v
		case "- recovery_injected":
			c.Recovery = v
		case "- injected_bytes":
			c.InjectedBytes = v
		case "- summary_bytes":
			c.SummaryBytes = v
		case "- branch":
			c.Branch = v
		}
	}
	return out
}
