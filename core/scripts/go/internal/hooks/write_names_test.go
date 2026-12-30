package hooks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

// writeNamesOdd are pieces of a name after which FORGED would begin a line of its own.
var writeNamesOdd = []string{"\n", "\r", "\u0085", "\u2028", "\u2029", "\x1b\n"}

// writeNamesHold fails when a line of the text begins with FORGED; the text must hold the word.
func writeNamesHold(t *testing.T, label, text string) {
	t.Helper()
	if !strings.Contains(text, "FORGED") {
		t.Errorf("%s: the name is not in %q", label, text)
	}
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\n\r\v\f\u0085\u2028\u2029", r) }) {
		if strings.HasPrefix(line, "FORGED") {
			t.Errorf("%s: a line begins with the name's text: %q", label, text)
		}
	}
}

// Every text of the write checks that holds a name or a reason, with an odd one and with a plain one.
func TestWriteNamesOneLine(t *testing.T) {
	const at, session = "2026-01-01T00:00:00Z", "s"
	texts := func(n string) map[string]string {
		out := map[string]string{}
		both := func(label, a, b string) { out[label], out[label+", context"] = a, b }
		hit := []writeDerivHit{{2, "wc -l x"}}
		one := func(kind, command, why string) derive.Report {
			rep := derive.Report{Failed: 1, Derivations: []derive.Derivation{{Path: "/t/mask.md", Line: 2, Command: command, Kind: kind, Why: why}}}
			if kind == derive.KindUnrun {
				rep.Failed, rep.Unrun = 0, 1
			}
			return rep
		}
		out["derivation, stale"] = writeDerivAnswer(one(derive.KindStale, "wc -l x", ""), "/t/mask.md", n)
		out["derivation, unrun"] = writeDerivAnswer(one(derive.KindUnrun, "wc -l x", "no time for "+n), "/t/mask.md", n)
		if !strings.Contains(n, "\n") { // a command is one line of its file
			out["derivation, a command"] = writeDerivAnswer(one(derive.KindUnrun, "wc -l "+n, "why"), "/t/mask.md", "n.md")
			out["derivation, a command of a part"] = writeDerivDoomed("n.md", "s", "d", false, []writeDerivHit{{2, "wc -l " + n}})
		}
		out["derivation, the copy in a command"] = writeDerivAnswer(one(derive.KindUnrun, "wc -l /t/mask.md", "why"), "/t/mask.md", n)
		out["derivation, the copy in a reason"] = writeDerivAnswer(one(derive.KindRefused, "wc -l x", "it reads /t/mask.md"), "/t/mask.md", n)
		out["derivation, refused"] = writeDerivAnswer(derive.Report{Refused: "/t/mask.md: " + n}, "/t/mask.md", "n.md")
		out["derivation, unchecked"] = writeDerivUnchecked(n, "why")
		out["derivation, unchecked, why"] = writeDerivUnchecked("n.md", n)
		out["derivation, section copies"] = writeDerivDoomed("n.md", n, "", false, hit)
		out["derivation, document"] = writeDerivDoomed("n.md", "s", n, true, hit)
		out["derivation, part"] = writeDerivDoomed(n, "s", "d", false, hit)
		out["path, refused"] = writeArtpathDeny(n, writeArtpathPlace{Dest: "d"})
		out["path, suggested"] = writeArtpathDeny("n", writeArtpathPlace{Dest: n})
		out["path, no place"] = writeArtpathDeny("n", writeArtpathPlace{Why: n})
		out["path, a place taken"] = writeArtpathDeny("n", writeArtpathPlace{Dest: n, Why: n})
		out["path, unread"] = writeArtpathUnread(n, "why")
		out["path, unread, why"] = writeArtpathUnread("n", n)
		out["path, unchecked"] = writeArtpathUnchecked(n)
		out["path, report"] = writeArtpathLine("d/"+n, writeArtpathPlace{Dest: "e/f"})
		out["path, report, suggested"] = writeArtpathLine("d/f", writeArtpathPlace{Dest: "e/" + n})
		out["path, report, no place"] = writeArtpathLine("d/"+n, writeArtpathPlace{Why: n})
		out["path, report, a place taken"] = writeArtpathLine("d/f", writeArtpathPlace{Dest: "e/" + n, Why: n})
		reason, _ := writeCoreRoute(".claude/skills/"+n, writeCoreHomesOf(""))
		out["core"] = reason
		reason, _ = writeCoreRoute(".claude/hooks/"+n, writeCoreHomesOf(""))
		out["core hook"] = reason
		reason, _ = writeCoreRoute("tests/fixtures/"+n, writeCoreHomesOf(""))
		out["core fixture"] = reason
		if !strings.Contains(n, "\n") { // a home is one line of the manifest
			both("core validator", writeNamesReason(writeCoreRoute(writeCoreScripts+n, writeCoreHomesOf(""))), writeNamesContext(writeCoreRoute(writeCoreScripts+"a", writeCoreHomesOf("consumer_machinery_home: "+n))))
			both("core template", writeNamesReason(writeCoreRoute(writeCoreTemplates+"/"+n, writeCoreHomesOf(""))), writeNamesContext(writeCoreRoute(writeCoreTemplates+"/a", writeCoreHomesOf("templates_local_home: "+n))))
		}
		out["core, untold"] = writeNamesReason(writeCoreUntold(n, "why"))
		out["core, untold, why"] = writeNamesReason(writeCoreUntold("n", n))
		out["core, unread"] = writeNamesReason(writeCoreUnread(n, "why"))
		out["core, unread, why"] = writeNamesReason(writeCoreUnread("n", n))
		out["core, site"] = writeCoreBadSite(writeCoreVerdict{BadSite: n, Why: "why"}, "r")
		out["core, site, why"] = writeCoreBadSite(writeCoreVerdict{BadSite: "b", Why: n}, "r")
		out["core, site, file"] = writeCoreBadSite(writeCoreVerdict{BadSite: "b", Why: "why"}, n)
		out["seal"] = writeSealUnrecorded(n, "why")
		out["seal, why"] = writeSealUnrecorded("n", n)
		c := writeProtectCall{Paths: []string{"a", n}, Hits: []string{n}, Commands: 2, Offending: []int{1}, Labels: []string{"l"}}
		out["protect"] = writeNamesReason(writeProtectWords(c, ""))
		out["protect, bad file"] = writeNamesReason(writeProtectWords(writeProtectCall{}, n))
		out["protect, log"] = writeProtectDenied(at, "T", session, c, "")
		out["protect, log, bad file"] = writeProtectDenied(at, "T", session, writeProtectCall{}, n)
		out["protect, log, allowed"] = writeProtectAllowed(at, "T", session, c)
		out["protect, log, tool"] = writeProtectAllowed(at, n, n, writeProtectCall{})
		c.Labels = []string{writeProtectOneLine(n)}
		out["protect, label"] = writeNamesReason(writeProtectWords(c, ""))
		return out
	}
	for _, odd := range writeNamesOdd {
		for label, text := range texts("x" + odd + "FORGED y") {
			if strings.Contains(text, "mask.md") {
				t.Errorf("%s: the working copy is named: %q", label, text)
			}
			writeNamesHold(t, label+" "+base.ShownName(odd), text)
		}
	}
	// A name that prints on one line is printed as it is.
	for label, text := range texts("caf\u00e9 'FORGED'/n.md") {
		quoted := strings.HasPrefix(label, "path, report") // a name in the command is quoted for the shell
		if !strings.Contains(text, "caf\u00e9 'FORGED'/n.md") && !quoted {
			t.Errorf("%s: a plain name is changed in %q", label, text)
		}
	}
}

func writeNamesReason(a, _ string) string  { return a }
func writeNamesContext(_, b string) string { return b }

// The command that moves a file is given only for a name it would act on.
func TestWriteNamesRemedy(t *testing.T) {
	if got := writeArtpathLine("d/s3-a b.md", writeArtpathPlace{Dest: "d/s3/a b.md"}); !strings.Contains(got, "&& mv -n 'd/s3-a b.md' 'd/s3/a b.md'\n") {
		t.Errorf("a plain name: %q", got)
	}
	for _, odd := range writeNamesOdd {
		got := writeArtpathLine("d"+odd+"/s3-a.md", writeArtpathPlace{Dest: "d" + odd + "/s3/a.md"})
		if strings.Contains(got, "mkdir") || strings.Contains(got, "mv ") || !strings.Contains(got, "move it by hand") || strings.Count(got, "\n") != 1 {
			t.Errorf("%q: %q", odd, got)
		}
	}
}

// The checks themselves, on a file whose directory's name holds a line end.
func TestWriteNamesCalls(t *testing.T) {
	const dir = "docs/x\nFORGED: y"
	b := writeDerivNew(t)
	b.put("data.txt", "a\nb\n")
	a := b.write(dir+"/n.md", writeDerivFenced("$ grep -c . data.txt", "3"))
	writeDerivSays(t, "stale", a, "actual: 2")
	writeNamesHold(t, "stale", a.Feedback)
	b.put(dir+"/.git", "gitdir: nowhere\n")
	a = b.write(dir+"/n.md", writeDerivFenced("$ grep -c . data.txt", "3"))
	writeDerivSays(t, "no checkout", a, "NOT checked")
	writeNamesHold(t, "no checkout", a.Feedback)

	w, _ := writeWorld(t)
	p := writeDerivPayload(t, "mcp__context-mode__ctx_index", map[string]any{"path": "docs/x\u2028FORGED: y"})
	p.SessionID = "s\u2028FORGED"
	for _, prefix := range WriteCtxPrefixes {
		p.ToolName = prefix + "ctx_index"
		writeProtect(w, p)
	}
	log, err := os.ReadFile(record.OutputPath(w, writeProtectLogName))
	if err != nil {
		t.Fatal(err)
	}
	writeNamesHold(t, "the log", string(log))
}
