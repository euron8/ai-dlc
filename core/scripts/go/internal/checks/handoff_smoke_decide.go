package checks

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const (
	handoffSmokeHeading = "Smoke Test Updates"
	handoffSurfaceKey   = "consumer_smoke_surface_file:"
	handoffSurfaceUsual = "docs/smoke-surface.txt"
)

// handoffListed is a path a story's smoke section lists.
type handoffListed struct {
	Path string
	Gone bool // its line says it was removed
}

var (
	handoffSpanRE   = regexp.MustCompile("`([^`]+)`")
	handoffGoneRE   = regexp.MustCompile(`(^|[^a-z])(removed|deleted)([^a-z]|$)`)
	handoffNotPath  = regexp.MustCompile(`[ \t]|^/|=|://|[*?[]`)
	handoffLineTail = regexp.MustCompile(`:[0-9]+$`)
)

// handoffSmokeListed lists the backticked paths under the level-2 smoke heading, outside fences.
func handoffSmokeListed(lines []string) []handoffListed {
	var out []handoffListed
	var fence handoffFence
	on := false
	for _, l := range lines {
		if fence.step(l) != handoffOutside {
			continue
		}
		if record.StrategyLevel(l, handoffSmokeHeading) == 2 {
			on = true
			continue
		}
		if handoffSectionEnd.MatchString(l) {
			on = false
		}
		if !on {
			continue
		}
		gone := handoffGoneRE.MatchString(handoffLower(l))
		for _, m := range handoffSpanRE.FindAllStringSubmatch(l, -1) {
			p := m[1]
			if handoffNotPath.MatchString(p) {
				continue
			}
			p, _, _ = strings.Cut(p, "::")
			if p = handoffLineTail.ReplaceAllString(p, ""); strings.Contains(p, "/") {
				out = append(out, handoffListed{p, gone})
			}
		}
	}
	return out
}

// handoffSurfaceDeclared is the file a layer contract names for the smoke surface; ok is false when it names none.
func handoffSurfaceDeclared(contract string) (file string, ok bool) {
	for _, l := range strings.Split(contract, "\n") {
		if v, found := strings.CutPrefix(l, handoffSurfaceKey); found {
			return strings.Trim(v, handoffBlanks), true
		}
	}
	return "", false
}

// handoffSurfaceSpecs lists the pathspecs of a surface file: a line each, without comments and blank lines. none
// says the file declares that there is no surface.
func handoffSurfaceSpecs(text string) (specs []string, none bool) {
	for _, l := range strings.Split(text, "\n") {
		l = strings.Trim(strings.TrimSuffix(l, "\r"), " \t")
		if l != "" && l[0] != '#' {
			specs = append(specs, l)
		}
	}
	return specs, len(specs) == 1 && handoffLower(specs[0]) == "none"
}

// handoffSmokeHit is the first listed path that is among the changed ones as git prints them; "" for none.
func handoffSmokeHit(listed []handoffListed, changed []string) string {
	in := map[string]bool{}
	for _, c := range changed {
		in[c] = !handoffQuoted(c)
	}
	for _, l := range listed {
		if in[l.Path] {
			return l.Path
		}
	}
	return ""
}
