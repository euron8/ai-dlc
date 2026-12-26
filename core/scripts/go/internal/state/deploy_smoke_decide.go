package state

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// Reading the reports of a smoke run and sorting its failures.

// deploySuiteError is the name a failure outside every test case is listed under.
const deploySuiteError = "suite-level::error"

// deployJunit is what one report says.
type deployJunit struct {
	Cases  int             // how many test cases it holds
	Failed []string        // the ids that failed or errored, sorted, each once
	Passed map[string]bool // the ids of the cases that ran and did not fail
}

// deployJunitParse reads a report. It searches the text for the elements instead of parsing the document, so
// that a failure element inside quoted output still counts as a failure: a run is read worse, never better.
func deployJunitParse(text string) (deployJunit, error) {
	j := deployJunit{Passed: map[string]bool{}}
	if strings.IndexByte(text, 0) >= 0 {
		return j, errors.New("holds a NUL byte: it is no junit text")
	}
	failed := map[string]bool{}
	parts := strings.Split(text, "<testcase")
	if len(parts) == 1 {
		return j, errors.New("holds 0 <testcase> elements: an empty or wrong file is not a smoke run (examined 0)")
	}
	if end := base.TrimSpaceC(text); !strings.HasSuffix(end, "</testsuite>") && !strings.HasSuffix(end, "</testsuites>") {
		return j, errors.New("does not end with its closing suite element: a cut file is not a smoke run")
	}
	outside := func(s string) {
		if deployHasElement(s, "failure") || deployHasElement(s, "error") {
			failed[deploySuiteError] = true
		}
	}
	outside(parts[0])
	for i, seg := range parts[1:] {
		j.Cases++
		end := deployTagEnd(seg)
		if end < 0 {
			return j, fmt.Errorf("test case %d has no closed opening tag: a cut file is not a smoke run", i+1)
		}
		tag, rest := seg[:end], seg[end+1:]
		body := ""
		if strings.HasSuffix(tag, "/") {
			outside(rest)
		} else if at := strings.Index(rest, "</testcase>"); at >= 0 {
			body = rest[:at]
			outside(rest[at:])
		} else {
			body = rest
		}
		id := deployAttr(tag, "name")
		if class := deployAttr(tag, "classname"); class != "" {
			id = class + "::" + id
		}
		if base.TrimSpaceC(id) == "" {
			id = fmt.Sprintf("unnamed test case %d", i+1)
		}
		switch {
		case strings.Contains(body, "<failure") || strings.Contains(body, "<error"):
			failed[id] = true
		case !deployHasElement(body, "skipped"):
			j.Passed[id] = true
		}
	}
	for id := range failed {
		j.Failed = append(j.Failed, id)
		delete(j.Passed, id)
	}
	sort.Strings(j.Failed)
	return j, nil
}

// deployHasElement: the text opens an element of that name.
func deployHasElement(s, name string) bool {
	for {
		i := strings.Index(s, "<"+name)
		if i < 0 {
			return false
		}
		s = s[i+1+len(name):]
		if s == "" || s[0] == '>' || s[0] == '/' || base.IsSpaceC(s[0]) {
			return true
		}
	}
}

// deployTagEnd is where the `>` that ends a tag is, one inside a quoted value passed over; -1 for none.
func deployTagEnd(s string) int {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i
		}
	}
	return -1
}

// deployLineEnds makes one line of an attribute, byte by byte: a byte that is no text stays as it is.
var deployLineEnds = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ")

// deployAttr is the value of one attribute of a tag, a line end in it read as a space; "" when it has none.
func deployAttr(tag, key string) string {
	for i := 0; i < len(tag); i++ {
		if c := tag[i]; c == '"' || c == '\'' {
			end := strings.IndexByte(tag[i+1:], c)
			if end < 0 {
				return ""
			}
			i += end + 1
			continue
		}
		if !base.IsSpaceC(tag[i]) || !strings.HasPrefix(tag[i+1:], key) {
			continue
		}
		rest := base.TrimLeftSpaceC(tag[i+1+len(key):])
		if !strings.HasPrefix(rest, "=") {
			continue
		}
		rest = base.TrimLeftSpaceC(rest[1:])
		if rest == "" || rest[0] != '"' && rest[0] != '\'' {
			return ""
		}
		val, _, ok := strings.Cut(rest[1:], rest[:1])
		if !ok {
			return ""
		}
		return deployLineEnds.Replace(val)
	}
	return ""
}

// deployJunitID turns the id a harness prints for a test into the id its report carries: the path's slashes
// become dots and its .py goes, the class chain is joined by dots, the last :: stays, parameters stay as they
// are.
func deployJunitID(id string) string {
	params := ""
	if i := strings.IndexByte(id, '['); i >= 0 {
		id, params = id[:i], id[i:]
	}
	parts := strings.Split(id, "::")
	if len(parts) == 1 {
		return id + params
	}
	parts[0] = strings.ReplaceAll(strings.TrimSuffix(parts[0], ".py"), "/", ".")
	last := len(parts) - 1
	return strings.Join(parts[:last], ".") + "::" + parts[last] + params
}

// deployInRun matches the ids a harness says passed on its own second try against the first run's failures.
// bad is the first id that is none of them.
func deployInRun(list string, failed []string) (cleared map[string]bool, bad string) {
	isFailed := map[string]bool{}
	for _, id := range failed {
		isFailed[id] = id != deploySuiteError
	}
	cleared = map[string]bool{}
	for _, l := range strings.Split(list, "\n") {
		if l = strings.TrimSuffix(l, "\r"); l == "" {
			continue
		}
		id := l
		if !isFailed[id] {
			id = deployJunitID(l)
		}
		if !isFailed[id] {
			return nil, l
		}
		cleared[id] = true
	}
	return cleared, ""
}

// deployRetried is the failures a second run cleared: the id is there again and passed. A failure outside
// every test case is cleared by a second run that had none.
func deployRetried(failed []string, retry deployJunit) map[string]bool {
	cleared := map[string]bool{}
	suite := true
	for _, id := range retry.Failed {
		suite = suite && id != deploySuiteError
	}
	for _, id := range failed {
		if retry.Passed[id] || id == deploySuiteError && suite {
			cleared[id] = true
		}
	}
	return cleared
}

// deploySmokeRecord is the four evidence lines. how says what cleared the transient failures; retry is the
// second report as it was named, "" for none.
func deploySmokeRecord(failed []string, cleared map[string]bool, how, retry, attribution string) (lines []string, persistent int) {
	var gone, stay []string
	for _, id := range failed {
		if cleared[id] {
			gone = append(gone, id)
		} else {
			stay = append(stay, id)
		}
	}
	lines = append(lines, fmt.Sprintf("first_run_failures: %d", len(failed)))
	if len(gone) == 0 {
		if retry == "" {
			retry = "none"
		}
		lines = append(lines, "transient_failures_cleared_on_retry: 0 none "+retry)
	} else {
		lines = append(lines, fmt.Sprintf("transient_failures_cleared_on_retry: %d %s cleared in %s", len(gone), strings.Join(gone, ","), how))
	}
	if len(stay) == 0 {
		lines = append(lines, "persistent_failures: none")
	} else {
		lines = append(lines, "persistent_failures: "+strings.Join(stay, ","))
	}
	return append(lines, "per_action_attribution: "+attribution), len(stay)
}
