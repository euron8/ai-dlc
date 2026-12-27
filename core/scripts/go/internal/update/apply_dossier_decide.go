package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// applyDossier is what the operator reads to answer whether core's change supersedes an override. Diffs holds
// what the release changed in each shadowed section, "" for none; it is not read when nothing could be compared.
func applyDossier(r applyReadopt, diffs []string) []string {
	rule := strings.Repeat("=", 80)
	var out []string
	if len(r.Stub) > 0 {
		out = append(applyStubLines(r, "BLOCKED"), "")
	}
	was := base.ShownName(r.Override.BaseSHA)
	out = append(out, rule, "RE-ADOPTION DOSSIER -- "+r.Name, rule,
		"file      : "+base.ShownName(r.Rel),
		"shadows   : "+base.ShownName(r.Override.Shadows),
		"base_sha  : "+was+"  ->  theirs: "+r.Short)
	if r.Core != "" {
		out = append(out, "core file : "+base.ShownName(r.Core))
	}
	out = append(out, "", "--- WHY THIS OVERRIDE EXISTS (its own reason)")
	if len(r.Override.Reason) == 0 {
		out = append(out, "  (it gives none)")
	}
	for _, l := range r.Override.Reason {
		out = append(out, "  "+applyDossierText(l))
	}

	out = append(out, "", "--- WHAT CORE CHANGED IN THE SHADOWED TEXT ("+was+".."+r.Short+")")
	if len(r.Unresolved) > 0 {
		out = append(out, "  NOT COMPARED, so this says nothing about whether core moved:")
		out = append(out, applyBars(r.Unresolved)...)
	} else {
		changed := 0
		for i, a := range r.Shadow.Anchors {
			if diffs[i] == "" {
				continue
			}
			changed++
			out = append(out, "  ## "+base.ShownName(a))
			for _, l := range strings.Split(strings.TrimSuffix(diffs[i], "\n"), "\n") {
				out = append(out, "    "+applyDossierText(l))
			}
		}
		if same := len(r.Shadow.Anchors) - changed; same > 0 {
			out = append(out, fmt.Sprintf("  %d of %d shadowed section(s) did not change.", same, len(r.Shadow.Anchors)))
		}
		out = append(out, "", "--- TEXT CORE HAS DROPPED THAT IS STILL IN THIS BODY")
		out = append(out, applyDossierList(r.Stale, "A session obeys the override, not core: until it is changed, core's fix does nothing here.")...)
		out = append(out, "", "--- TEXT CORE HAS ADDED THAT THIS BODY DOES NOT HOLD")
		out = append(out, applyDossierList(r.Unadopted, "The override stands in place of the section, so no session sees this text until it is merged.")...)
	}

	out = append(out, "", "--- THE ONE QUESTION", "  Does core's change supersede the reason this override exists?", "",
		"  Yes, entirely -> retire: core does this now, and the file goes.", "    "+applyStampStep(r, "retire"))
	switch {
	case len(r.Stub) > 0:
		out = append(out, "", "  Nothing else is open while a shadowed section is only a pointer to the rule.")
	case len(r.Unresolved) > 0:
		out = append(append(out, "", "  No -> it cannot be stamped as re-adopted as it stands:"), applyUnresolvedLines(r)[len(r.Unresolved):]...)
	default:
		out = append(out, "", "  No, but core's new text belongs in it -> readopt: take that text into the body, then stamp.",
			"  The stamp is refused while text that core has dropped is still there.", "    "+applyStampStep(r, "readopt"),
			"", "  No, and the old text stands as it is -> reaffirm: the reason goes on record.",
			"    "+applyStampStep(r, "reaffirm", "--note", applyReadoptWhy))
	}
	return append(out, "", "  Leaving it is no answer: the pull stays blocked until the override is stamped or retired.", rule)
}

func applyDossierList(rows []string, why string) []string {
	if len(rows) == 0 {
		return []string{fmt.Sprintf("  (none longer than %d characters; other lines are not looked at, so read the change above)", applyFloor)}
	}
	var shown []string
	for _, r := range rows {
		shown = append(shown, applyDossierText(r))
	}
	return append(applyBars(shown), fmt.Sprintf("  %d line(s). %s", len(rows), why))
}

// applyDossierText is a line of a file as a terminal may have it: a control byte would act on it. A tab stays.
func applyDossierText(l string) string {
	if strings.IndexFunc(l, func(c rune) bool { return c != '\t' && (c < ' ' || c == 0x7f || c >= 0x80 && c < 0xa0) }) < 0 {
		return l
	}
	return fmt.Sprintf("%q", l)
}
