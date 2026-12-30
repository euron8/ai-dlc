package gate

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// verdictMost is how many of a rule's lines are shown under its verdict.
const verdictMost = 6

var (
	verdictPassWords = regexp.MustCompile(`\A[ \t]*(?:ok|warn|OK:|PASS|WARN|OVER|FUTURE|BACKDATED|SKIP|LATE)`)
	verdictFailWords = regexp.MustCompile(`\A[ \t]*(?:FAIL|ERROR|REFUSED|OVER|WARN|warn|FUTURE|BACKDATED|SKIP|LATE)`)
)

// verdictLines is one rule's verdict for a gate log: a line that opens with PASS, SKIP or FAIL and names the
// rule, then the lines that carry what it measured or what failed, each behind its number in the rule's
// output. A rule that said nothing of the kind shows its last lines; a pass with no line at all, its counts.
// Lines that are left out are counted. rule is the verb's name.
func verdictLines(rule string, r ruleRun) []string {
	exit, words := r.Result.Exit, verdictFailWords
	head := fmt.Sprintf("FAIL  %s  (exit %d)", rule, exit)
	switch {
	case r.Panic != "":
		head = fmt.Sprintf("FAIL  %s  (it panicked: %s)", rule, r.Panic)
	case exit == 0 && r.Result.Status != "":
		head, words = fmt.Sprintf("%s  %s  reason=%s", r.Result.Status, rule, r.Result.Reason), verdictPassWords
	case exit == 0:
		head, words = "PASS  "+rule, verdictPassWords
	}
	var hits, all []string
	for i, l := range r.Lines {
		if trimBlanks(l) == "" {
			continue
		}
		numbered := strconv.Itoa(i+1) + ":" + l
		all = append(all, numbered)
		if words.MatchString(strings.TrimPrefix(l, rule+": ")) || len(r.Result.Findings) > 0 && i+1 >= r.First {
			hits = append(hits, numbered)
		}
	}
	cut, kind := len(hits)-verdictMost, "matching "
	if len(hits) == 0 {
		hits, cut, kind = all[max(0, len(all)-verdictMost):], len(all)-verdictMost, "earlier "
	} else if cut > 0 {
		hits = hits[:verdictMost]
	}
	if cut > 0 {
		hits = append(hits, fmt.Sprintf("… %d more %sline(s); run %s directly for all", cut, kind, Command(rule)))
	}
	if v := verdictValues(r.Result.Values); len(hits) == 0 && v != "" {
		hits = []string{v}
	}
	out := []string{oneLine(head)}
	for _, h := range hits {
		out = append(out, "      "+oneLine(h))
	}
	return out
}

// verdictValues is what a rule measured, on one line.
func verdictValues(values map[string]string) string {
	var said []string
	for k, v := range values {
		if v != "" {
			said = append(said, k+"="+clip(v, 80))
		}
	}
	sort.Strings(said)
	return strings.Join(said, " ")
}
