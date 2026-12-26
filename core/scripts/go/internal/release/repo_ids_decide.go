package release

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

const (
	repoAdversary = repoRolesDir + "/adversary" + repoMD
	repoClassPage = repoTemplates + "/pr-classes" + repoMD
)

var (
	repoAnchorLine = regexp.MustCompile(`^<!-- CHECK_LOADED: ([^ ]+) -->`)
	// The one form a check's heading has in the catalog. Each reader of the catalog finds this form.
	repoCatalogHead = regexp.MustCompile(`^### ([0-9]+[a-z]?|H[0-9]+)\.`)
	repoWordHead    = regexp.MustCompile(`^#{2,4}` + repoGap + `+Check` + repoGap + `+[0-9]`)
)

// repoWordChecks is the two checks of the catalog whose heading is words and no id.
var repoWordChecks = []string{"core-layer-immutability", "failure"}

// repoCatalog joins three lists of the checks, each both ways: the anchors of the gate file, the rows of the
// enforcement map, and the headings of the gate file.
func repoCatalog(gate string, m checks.AdjudMap) (out []base.Finding, err error) {
	anchors, heads, rows := map[string]int{}, map[string]int{}, map[string]int{}
	var anchorIDs, headIDs []string
	for i, l := range repoLines(gate) {
		if a := repoAnchorLine.FindStringSubmatch(l); a != nil && !strings.Contains(a[1], "<id>") && anchors[a[1]] == 0 {
			anchors[a[1]] = i + 1
			anchorIDs = append(anchorIDs, a[1])
		}
		if h := repoCatalogHead.FindStringSubmatch(l); h != nil && heads[h[1]] == 0 {
			heads[h[1]] = i + 1
			headIDs = append(headIDs, h[1])
		}
		if repoWordHead.MatchString(l) {
			out = append(out, repoFind("I6", repoGateFile, i+1, "a check's heading is `### <id>.`; with the word Check in it no reader of the catalog finds it"))
		}
	}
	if len(anchorIDs) == 0 || len(headIDs) == 0 || len(m.Checks) == 0 {
		return out, fmt.Errorf("%s has %d anchors and %d check headings and %s has %d checks; none of them may be 0",
			repoGateFile, len(anchorIDs), len(headIDs), repoMapFile, len(m.Checks))
	}
	for _, c := range m.Checks {
		rows[c.ID] = c.Line
		if anchors[c.ID] == 0 {
			out = append(out, repoFind("I2", repoMapFile, c.Line, "the row of check %q has no CHECK_LOADED anchor in %s", c.ID, repoGateFile))
		}
	}
	for _, id := range anchorIDs {
		if _, ok := rows[id]; !ok {
			out = append(out, repoFind("I1", repoGateFile, anchors[id], "the check %q has an anchor and no row under `checks:` of %s", id, repoMapFile))
		}
		if heads[id] == 0 && !slices.Contains(repoWordChecks, id) {
			out = append(out, repoFind("I6", repoGateFile, anchors[id], "the check %q has an anchor and no heading `### %s.`", id, id))
		}
	}
	for _, id := range headIDs {
		if anchors[id] == 0 {
			out = append(out, repoFind("I6", repoGateFile, heads[id], "the check %q has a heading and no CHECK_LOADED anchor", id))
		}
	}
	return out, nil
}

// repoEmptyVerdict holds each file that the map names as a reader of the empty-subject verdict to the words a
// run prints, and to none of the words that were given up. texts holds nil for a file that is not there.
func repoEmptyVerdict(v checks.AdjudMapEmpty, texts map[string]*string) (out []base.Finding, err error) {
	if v.Token == "" || len(v.Readers) == 0 || len(v.Retired) == 0 {
		return nil, fmt.Errorf("%s gives the empty-subject verdict no token, no reader or no retired word", repoMapFile)
	}
	for _, r := range v.Readers {
		text := texts[r]
		if text == nil {
			out = append(out, repoFind("I93", repoMapFile, v.Line, "%q is declared a reader of the empty-subject verdict and is not there", r))
			continue
		}
		if !strings.Contains(*text, v.Token) {
			out = append(out, repoFind("I93", r, 0, "a declared reader of the empty-subject verdict never writes %q, which is what a run prints", v.Token))
		}
		for _, old := range v.Retired {
			if strings.Contains(*text, old) {
				out = append(out, repoFind("I93", r, 1+strings.Count((*text)[:strings.Index(*text, old)], "\n"), "writes %q, which no run prints any more: the verdict is %q", old, v.Token))
			}
		}
	}
	return out, nil
}

// repoKinds holds the kinds that the extensions' page teaches to the ones the layer audit takes, both ways. The
// page gives them on its first `kind:` line that has a bar.
func repoKinds(page string, kinds []string) ([]base.Finding, error) {
	var taught []string
	line := 0
	for i, l := range repoLines(page) {
		if v, ok := strings.CutPrefix(l, "kind:"); ok && strings.Contains(v, "|") {
			line = i + 1
			for _, k := range strings.Split(v, "|") {
				if k = base.TrimSpaceC(k); k != "" {
					taught = append(taught, k)
				}
			}
			break
		}
	}
	if len(taught) < 2 || len(kinds) < 2 {
		return nil, fmt.Errorf("%s teaches %d kinds and the layer audit takes %d; neither may be under 2", repoExtReadme, len(taught), len(kinds))
	}
	var out []base.Finding
	if d := repoSetLess(taught, kinds); len(d) > 0 {
		out = append(out, repoFind("I46", repoExtReadme, line, "teaches the kinds %q, which the layer audit refuses", d))
	}
	if d := repoSetLess(kinds, taught); len(d) > 0 {
		out = append(out, repoFind("I46", repoExtReadme, line, "does not teach the kinds %q, which the layer audit takes", d))
	}
	return out, nil
}

var repoCeiling = regexp.MustCompile(`findings_major - findings_major_underived <= ([0-9]+)`)

// repoMajorCeiling holds each place where the adversary's role file writes the most MAJOR findings a series may
// close with to the number the convergence check uses.
func repoMajorCeiling(role string, most int) (out []base.Finding, err error) {
	seen := 0
	for i, l := range repoLines(role) {
		for _, m := range repoCeiling.FindAllStringSubmatch(l, -1) {
			seen++
			if m[1] != strconv.Itoa(most) {
				out = append(out, repoFind("I101", repoAdversary, i+1, "says a series may close with %s MAJOR findings, and the convergence check allows %d", m[1], most))
			}
		}
	}
	if seen == 0 {
		return nil, fmt.Errorf("%s does not write the most MAJOR findings a series may close with", repoAdversary)
	}
	return out, nil
}

var repoClassKey = regexp.MustCompile("^- `([a-z]+):")

// repoClassKeys holds the keys of a PR class that the shipped page teaches, from its grammar heading to the next
// heading of the third level, to the ones the trunk audit reads, both ways.
func repoClassKeys(page string, keys []string) ([]base.Finding, error) {
	var taught []string
	at, in := 0, false
	for i, l := range repoLines(page) {
		if strings.HasPrefix(l, "## The grammar") {
			in, at = true, i+1
		} else if strings.HasPrefix(l, "### ") {
			in = false
		}
		if m := repoClassKey.FindStringSubmatch(l); in && m != nil {
			taught = append(taught, m[1])
		}
	}
	if len(taught) < 2 || len(keys) < 2 {
		return nil, fmt.Errorf("%s teaches %d keys of a PR class and the trunk audit reads %d; neither may be under 2", repoClassPage, len(taught), len(keys))
	}
	var out []base.Finding
	if d := repoSetLess(taught, keys); len(d) > 0 {
		out = append(out, repoFind("I72", repoClassPage, at, "teaches the keys %q, which the trunk audit refuses", d))
	}
	if d := repoSetLess(keys, taught); len(d) > 0 {
		out = append(out, repoFind("I72", repoClassPage, at, "does not teach the keys %q, which the trunk audit reads", d))
	}
	return out, nil
}
