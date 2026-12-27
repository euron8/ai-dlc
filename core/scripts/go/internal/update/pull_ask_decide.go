package update

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// pullAskLine is one question as it is printed. at is where the operator reads what it is about.
func pullAskLine(a ApplyAsk, at string) (string, error) {
	for _, f := range KeyFamilies() {
		if f.Name == a.Family {
			return fmt.Sprintf("ASK %s %s %s %s (premise: %s)", a.Family, base.ShownName(a.Path), a.Digest, f.Question, at), nil
		}
	}
	return "", fmt.Errorf("%s is no family of question", base.ShownName(a.Family))
}

// pullAskPlaces are the project paths a question's path can stand for, the likeliest first.
func pullAskPlaces(path string) []string {
	out := []string{path}
	for _, core := range []string{path, "core/" + path} {
		if at, ok := base.MapToInstalled(core); ok && at != path {
			out = append(out, at)
		}
	}
	return out
}

// pullLineOf is the number of the first line that found accepts, 0 for none.
func pullLineOf(text []byte, found func([]byte) bool) int {
	for i, l := range bytes.Split(text, []byte("\n")) {
		if found(l) {
			return i + 1
		}
	}
	return 0
}

// pullDecisionsAdd is the decisions file with the rows it does not hold yet added, each once.
func pullDecisionsAdd(text []byte, add []ApplyDecision) ([]byte, error) {
	if _, err := pullDecisionPaths(text); err != nil {
		return nil, err
	}
	out := string(text)
	if out == "" {
		out = ApplyDecisionHead
	}
	have := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		have[l] = true
	}
	out = strings.TrimSuffix(out, "\n") + "\n"
	for _, d := range add {
		line, err := ApplyDecisionLine(d)
		if err != nil {
			return nil, err
		}
		if !have[line] {
			have[line] = true
			out += line + "\n"
		}
	}
	return []byte(out), nil
}
