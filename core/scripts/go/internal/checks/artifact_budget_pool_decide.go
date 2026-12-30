package checks

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// artifactBudgetAnalyst is the model the project's settings give the analyst, the one role that reads the pooled
// artifacts whole: the role's model key, through the project's model table when that holds it. why is set when
// the settings name none.
func artifactBudgetAnalyst(settings []byte) (model, why string) {
	const none = "no aiDlcRoles.analyst"
	// Maps, not a struct: a struct's field also takes a key spelled in other letters.
	doc := artifactBudgetObject(settings)
	key, ok := artifactBudgetString(artifactBudgetObject(artifactBudgetObject(doc["aiDlcRoles"])["analyst"])["model"])
	if !ok || key == "" {
		return "", none
	}
	raw := artifactBudgetObject(doc["aiDlcModels"])[key]
	if len(raw) == 0 || string(raw) == "null" {
		return key, ""
	}
	if model, ok = artifactBudgetString(raw); !ok {
		return "", "aiDlcModels names no model for aiDlcRoles.analyst"
	}
	if model == "" {
		return key, ""
	}
	return model, ""
}

func artifactBudgetObject(raw []byte) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

func artifactBudgetString(raw json.RawMessage) (s string, ok bool) {
	return s, len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &s) == nil
}

// artifactBudgetPoolItem is the heading of the first open backlog item that cites the pool, or "". An item is a
// third-level entry up to the next heading of its level or the one above, its mark and its name one plain space
// apart; it is open when a Status line of it leads with OPEN. A closed or partial item is nobody's instruction
// any more.
func artifactBudgetPoolItem(entries []record.CloseBacklogEntry) string {
	for _, e := range entries {
		if !strings.HasPrefix(e.Heading, "### ") {
			continue
		}
		open, cites := false, false
		for i, l := range append([]string{e.Heading}, strings.Split(e.Body, "\n")...) {
			if i > 0 && (strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "### ")) {
				break
			}
			cites = cites || strings.Contains(l, "WHOLE-READ-POOL")
			open = open || artifactBudgetOpenRE.MatchString(l)
		}
		if open && cites {
			return e.Heading
		}
	}
	return ""
}

var artifactBudgetOpenRE = regexp.MustCompile(`(^|[^A-Za-z])Status:?(\*\*)?:?[\t-\r ]*(\*\*)?[\t-\r ]*OPEN([^A-Za-z]|$)`)

// artifactBudgetApart are the directories whose files are never live artifacts, whatever they are named: the
// skill's own source, trees kept from before the install, and other programs' trees.
func artifactBudgetApart(dir string) bool {
	switch dir {
	case ".claude", "pre-ai-dlc", "_divergence", "node_modules", ".git":
		return true
	}
	return false
}

// artifactBudgetArchived says whether a path is a history or an archive, which nothing reads whole and which may
// grow freely.
func artifactBudgetArchived(p string) bool {
	if strings.HasSuffix(p, "-history.md") || strings.HasSuffix(p, "-archive.md") || strings.HasSuffix(p, ".precompact.md") {
		return true
	}
	return strings.HasSuffix(p, ".md") && strings.Contains(strings.TrimSuffix(p, ".md"), "-archive-")
}

// artifactBudgetInSlot says whether a file stands in a sprint's own directory, s and digits: that sprint's
// copy, not the live one. The file's own name is no directory.
func artifactBudgetInSlot(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, p := range parts[:len(parts)-1] {
		if artifactBudgetSlotRE.MatchString(p) {
			return true
		}
	}
	return false
}

var artifactBudgetSlotRE = regexp.MustCompile(`^s[0-9]+$`)

func artifactBudgetBase(rel string) string { return rel[strings.LastIndexByte(rel, '/')+1:] }

var artifactBudgetNamedRE = regexp.MustCompile(regexp.QuoteMeta(record.OutputName) + `/[A-Za-z0-9_./-]*\.(md|yaml|yml|json)`)

// artifactBudgetReadPath is the names of the artifacts the step files tell the pipeline to read that no budget
// covers: not a history, not of the table, not pooled.
func artifactBudgetReadPath(steps []string) []string {
	names := map[string]bool{}
	for _, text := range steps {
		for _, m := range artifactBudgetNamedRE.FindAllString(text, -1) {
			n := artifactBudgetBase(m)
			_, err := artifactBudgetOf(func(string) string { return "" }, n)
			if n != "" && !artifactBudgetArchived(n) && err != nil && !artifactBudgetIsPooled(n) {
				names[n] = true
			}
		}
	}
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// artifactBudgetIsPlain says whether bytes can be read as lines of text: they hold no NUL.
func artifactBudgetIsPlain(data []byte) bool { return !strings.Contains(string(data), "\x00") }

// artifactBudgetOneLine is a text made fit for one line of an answer: each character that base.ShownName quotes a
// name for is written as its escape. The white space at both ends goes; nothing else changes.
func artifactBudgetOneLine(s string) string {
	var b strings.Builder
	for s = base.TrimSpaceC(s); s != ""; {
		_, n := utf8.DecodeRuneInString(s)
		if q := base.ShownName(s[:n]); q != s[:n] {
			b.WriteString(q[1 : len(q)-1])
		} else {
			b.WriteString(q)
		}
		s = s[n:]
	}
	return b.String()
}
