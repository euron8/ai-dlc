package hooks

import (
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// An authorization by a timed decision, judged by the program that reads decisions: only the steering check under it is
// a stand-in. That reader releases a decision though a file it is judged from holds a NUL; the hook then lifts nothing.
func TestRemedTimedByTheRealReader(t *testing.T) {
	basetest.Stub(t, record.DecSteeringVerb, func(w base.World, args []string) base.Result {
		for _, a := range args {
			if a == "AUTHORIZE "+remedPass1 {
				return base.Result{Values: map[string]string{"answer": "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"}}
			}
		}
		return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-UNBOUND the block carries no such literal"}}
	})
	b := remedNew(t)
	b.c.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
	b.transcript = filepath.Join(record.TranscriptProjectsDir(b.w), record.TranscriptSlug(b.w.Root), "s-1.jsonl")
	b.put(b.transcript, remedUser(remedAt, remedSaid))
	b.verdict(remedPass1, remedFail("core", "3a"), true)
	b.put(remedState+remedGateDir+remedPass1+".authorization.md", "timed_decision: DP-7-1\n")

	decision := func(id, after string) string {
		return "## E-1 2030-01-02T02:00:00Z which way\n**S" + "tatus:** DECIDED_AUTONOMOUSLY\n" +
			"**Decision/Question:** source: recommendation; which way\n**Veto window:** open \u2014 " + id + after + "\n" +
			"**Filed at step:** requirements.md\n**Proceeds at:** 2030-01-02T03:00:00Z\n**Proceeded:** 2030-01-02T03:01:00Z\n"
	}
	const other = "\n## E-2 2030-01-02T02:00:00Z another\n**S" + "tatus:** RESOLVED\n"
	paths := record.DecPendingPaths(b.w)
	b.put(paths[0], decision("DP-7-2", ""))
	b.deny("another decision", remedArch, nil)
	for _, c := range []struct{ name, path, before string }{
		{"in another entry beside the decision", paths[0], decision("DP-7-1", "") + other},
		{"in the archive", paths[1], other},
		{"in the requests", record.HistoryRequestsPath(b.w), ""},
		{"in the answers", record.HistoryAnswersPath(b.w), ""},
		{"right after the id", paths[0], ""},
	} {
		text := func(sep string) string {
			if c.before == "" && c.path == paths[0] {
				return decision("DP-7-1", sep+"x")
			}
			return c.before + "a line" + sep + "its end\n"
		}
		b.put(paths[0], decision("DP-7-1", ""))
		b.put(c.path, text(" "))
		b.allow("a space "+c.name, remedArch)
		b.put(c.path, text("\x00"))
		b.deny("a NUL "+c.name, remedArch, nil)
		b.put(c.path, "")
	}
}
