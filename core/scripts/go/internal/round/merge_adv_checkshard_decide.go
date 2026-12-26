package round

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"ai-dlc/internal/seal"
)

// The check of one shard while its adversary can still mend it.

// mergeAdvCSSeries is what a shard directory's name says the shard is a part of.
type mergeAdvCSSeries struct {
	Artifact string
	Axis     string
	Subject  bool // the requirements subject
	Alone    bool // an elicitation directory no merge reads: the header is all there is to check
}

var (
	mergeAdvCSCross  = regexp.MustCompile(`(?s)^cross(-[0-9].*)?\.md$`)
	mergeAdvCSSib    = regexp.MustCompile(`(?s)^(cross|cross-.*|[0-9].*)\.md$`)
	mergeAdvCSMarked = regexp.MustCompile(`[ \t]sha=[^ \t]`)
)

// mergeAdvCSName reads a shard's own file name: its key and whether it is a cross shard, or why it is not
// one to check.
func mergeAdvCSName(name string) (key string, cross bool, skip string) {
	if strings.HasSuffix(name, ".draft") {
		return "", false, name + " is a draft; only a shard is checked"
	}
	key = strings.TrimSuffix(name, ".md")
	if mergeAdvCSCross.MatchString(name) {
		return key, true, ""
	}
	if key == name || !mergeAdvHdrDigits.MatchString(key) {
		return "", false, name + " is not a shard name; the shard-set walk is the merge's"
	}
	return key, false, ""
}

// mergeAdvCSSeriesOf reads the shard directory's name; skip says why it holds no adversary shard.
func mergeAdvCSSeriesOf(dir string) (s mergeAdvCSSeries, skip string) {
	if dir == "requirements-elicitation" {
		return mergeAdvCSSeries{Artifact: "requirements", Axis: MergeAdvAxisElicitation, Subject: true}, ""
	}
	if strings.HasSuffix(dir, "-elicitation") {
		return mergeAdvCSSeries{Axis: MergeAdvAxisElicitation, Alone: true}, ""
	}
	artifact, pass := mergeAdvPlaceDerive(dir)
	if artifact == "" {
		return s, "shard directory name " + dir + " is not <artifact>-p<M>; pass a shard dir named <artifact>-p<M> (e.g. stories-p2)"
	}
	if strings.HasSuffix(artifact, "-adversarial") {
		return s, "shard directory " + dir + " names the series, not the artifact"
	}
	for _, v := range []string{dir, artifact + "-adversarial-p" + pass + ".md"} {
		for _, part := range []string{"-resolution-p", "-repair-p", "-repair-"} {
			if strings.Contains(v, part) {
				return s, dir + " is a repair or resolution series, not an adversary shard dir"
			}
		}
	}
	return mergeAdvCSSeries{Artifact: artifact, Axis: MergeAdvAxisConvergence, Subject: artifact == "requirements"}, ""
}

// mergeAdvCSSibling: a file name that is another shard of the directory.
func mergeAdvCSSibling(name, own string) bool {
	return name != own && mergeAdvCSSib.MatchString(name)
}

// mergeAdvCSClaimsSeal: the file's last line is a completion marker that carries a hash.
func mergeAdvCSClaimsSeal(data []byte) bool {
	last := seal.LastLine(mergeAdvHdrText(data))
	return strings.HasPrefix(last, mergeAdvHdrMarker) && mergeAdvCSMarked.MatchString(last)
}

// mergeAdvCSSealed is one sealed shard beside the one being checked.
type mergeAdvCSSealed struct {
	Name   string
	Parsed MergeAdvParsed
}

// mergeAdvCSAgreed is the value the sealed shards declare for a field, with the name of the first that does;
// split is true when they do not agree among themselves. Shards that declare none are passed over.
func mergeAdvCSAgreed(sibs []mergeAdvCSSealed, field string) (value, from string, split bool) {
	for _, s := range sibs {
		v, _ := s.Parsed.Field(field)
		switch {
		case v == "":
		case value == "":
			value, from = v, s.Name
		case v != value:
			split = true
		}
	}
	return value, from, split
}

// mergeAdvCSAgreement holds skill, mode and lead_role against the sealed shards, spelled as they spell them.
// Sealed shards that disagree among themselves decide nothing, and that is a warning.
func mergeAdvCSAgreement(p MergeAdvParsed, file string, sibs []mergeAdvCSSealed) (refusals, warnings []string) {
	dir, _ := mergeAdvPlaceSplit(file)
	for _, key := range mergeAdvHdrRoleKeys {
		own, _ := p.Field(key)
		if own == "" {
			continue
		}
		ref, from, split := mergeAdvCSAgreed(sibs, key)
		if split {
			warnings = append(warnings, fmt.Sprintf("the sealed shards in %s disagree on %s among themselves; %s is not compared with them", dir, key, file))
		} else if ref != "" && ref != own {
			refusals = append(refusals, fmt.Sprintf("%s declares %s '%s' where the sealed shard %s/%s declares '%s'; every shard in a pass declares one %s, spelled as the first shard sealed spells it -- write '%s'",
				file, key, own, dir, from, ref, key, ref))
		}
	}
	return refusals, warnings
}

// mergeAdvCSOther is the citation label a shard citing by cite must not use, "" for none: a pass over
// sections cites no stories.
func mergeAdvCSOther(cite string) string {
	if cite == "sections" {
		return "stories"
	}
	return ""
}

// mergeAdvCSSelf is every refusal the shard answers for alone, but the agreement with its neighbours. stop
// says that the provenance block does not parse, so that nothing after it means anything. cite is "" when
// nothing says which citation label the shard uses.
func mergeAdvCSSelf(p MergeAdvParsed, data []byte, file, axis, cite string, findings int) (refusals []string, stop bool) {
	if refusal := mergeAdvHdrCheck(p, data, file, axis); refusal != "" {
		refusals = append(refusals, refusal)
		if mergeAdvHdrBlocks(p, file) != "" {
			return refusals, true
		}
	}
	for _, refusal := range []string{mergeAdvHdrWrongAxis(p, file, mergeAdvCSOther(cite)), mergeAdvHdrIDHeading(p, file)} {
		if refusal != "" {
			refusals = append(refusals, refusal)
		}
	}
	if _, marked := mergeAdvHdrMarkerN(data); !marked {
		if refusal := mergeAdvHdrMarkerCount(p, file, strconv.Itoa(findings)); refusal != "" {
			refusals = append(refusals, refusal)
		}
	}
	if cite != "" {
		for _, f := range p.Findings {
			if refusal := mergeAdvSubjCite(file, f, cite); refusal != "" {
				refusals = append(refusals, refusal)
			}
		}
	}
	return refusals, false
}

// mergeAdvCSKey is the shard's key as the map spells it: a story's ordinal with the map's width. units is
// how many stories there are. The error: the ordinal is too large to hold.
func mergeAdvCSKey(name, key string, cross bool, units int) (at, skip string, err error) {
	if cross {
		return key, "", nil
	}
	n, err := strconv.Atoi(key)
	if err != nil {
		return "", "", fmt.Errorf("%s names ordinal %s, too large to hold", name, key)
	}
	if n < 1 || n > units {
		return "", fmt.Sprintf("%s names ordinal %s, outside 1..%d", name, key, units), nil
	}
	return fmt.Sprintf("%0*d", len(strconv.Itoa(units)), n), "", nil
}

// mergeAdvCSRan is what a skip that comes after the shard's own checks adds: which of them ran.
func mergeAdvCSRan(checks string) string {
	return " -- the self-only checks ran and passed (" + checks + "); only the subject-dependent artifact/artifact_sha check did not run"
}

// mergeAdvCSChecks names the checks that ran on a shard whose citation label is cite, "" for none.
func mergeAdvCSChecks(cite string) string {
	out := "check_header, the marker count, "
	if cite != "" {
		out += "the " + cite + ": cite-line check, "
	}
	return out + "the skill/mode/lead_role agreement"
}

// The skips that name the shard's place.

func mergeAdvCSAloneText(dir string) string {
	return dir + " is an elicitation shard dir; no merge reads it"
}

func mergeAdvCSNoBlockText(file, dir string) string {
	return file + " carries no provenance block and " + dir + " resolves no subject (no files, subject or document mode); it is no adversary shard"
}

func mergeAdvCSNoSubjectText(sprintDir, artifact string) string {
	return "no subject resolvable: " + sprintDir + " holds no entry spelled exactly " + artifact +
		" with two or more story files, and the shard's artifact names no file partition-document" + ".sh splits"
}

func mergeAdvCSNoDocumentText(dir, name string) string {
	return "the sealed shards in " + dir + " disagree on artifact among themselves; " + name + " takes no document from them"
}
