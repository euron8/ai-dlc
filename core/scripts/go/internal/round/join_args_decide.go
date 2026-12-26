package round

import (
	"time"

	"ai-dlc/internal/base"
)

// joinArgs is what `round join` was asked, after its arguments were read and judged.
type joinArgs struct {
	Sprint   string // digits
	Artifact string // the artifact's name; "requirements" for a subject
	Pass     string // digits; in subject mode also "party" or "elicitation"
	APath    string // --artifact-path with one closing slash dropped; set by the caller in the other modes
	Since    string
	Until    string
	Document string // --document, as given
	RepDir   string // the repair directory named last, as given; "" for none
	SubjBase string // --base
	DocMode  bool
	SubjMode bool
	KeepSec  bool
	Party    bool     // a party round's repair: every entry names the seat finding it applies
	Rerun    []string // each --rerun value, in order
	// Subject mode: the repair directory's name and the record's name.
	SubjDirName, SubjRecName string
}

// joinISO: the text is YYYY-MM-DDTHH:MM:SSZ, digits in every number place.
func joinISO(s string) bool {
	const shape = "dddd-dd-ddTdd:dd:ddZ"
	if len(s) != len(shape) {
		return false
	}
	for i := 0; i < len(shape); i++ {
		if shape[i] == 'd' {
			if !base.IsDigitC(s[i]) {
				return false
			}
		} else if s[i] != shape[i] {
			return false
		}
	}
	return true
}

// joinDigits: at least one byte, every byte a digit.
func joinDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return false
		}
	}
	return true
}

// joinHasSuffix and joinHasPrefix compare bytes.
func joinHasSuffix(s, suf string) bool { return len(s) >= len(suf) && s[len(s)-len(suf):] == suf }
func joinHasPrefix(s, pre string) bool { return len(s) >= len(pre) && s[:len(pre)] == pre }

// joinIndex is the first place sub stands in s, -1 for none.
func joinIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// joinLastIndex is the last place sub stands in s, -1 for none.
func joinLastIndex(s, sub string) int {
	for i := len(s) - len(sub); i >= 0; i-- {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// joinDropSlash drops one closing slash.
func joinDropSlash(s string) string {
	if joinHasSuffix(s, "/") {
		return s[:len(s)-1]
	}
	return s
}

// joinPathBase is a path's last name: closing slashes dropped first; "/" for a path of slashes alone.
func joinPathBase(p string) string {
	if p == "" {
		return ""
	}
	for len(p) > 1 && joinHasSuffix(p, "/") {
		p = p[:len(p)-1]
	}
	if p == "/" {
		return p
	}
	return joinBase(p)
}

// joinPathDir is a path without its last name: "." for a bare name, "/" for a name under the top.
func joinPathDir(p string) string {
	if p == "" {
		return "."
	}
	for len(p) > 1 && joinHasSuffix(p, "/") {
		p = p[:len(p)-1]
	}
	i := joinLastIndex(p, "/")
	if i < 0 {
		return "."
	}
	p = p[:i]
	for len(p) > 1 && joinHasSuffix(p, "/") {
		p = p[:len(p)-1]
	}
	if p == "" {
		return "/"
	}
	return p
}

// joinGateType: lower-case letters, digits and hyphens only.
func joinGateType(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(base.IsDigitC(c) || (c >= 'a' && c <= 'z') || c == '-') {
			return false
		}
	}
	return true
}

// joinArgsRead reads the words after the verb. refusal is the one line that says why they cannot be taken.
func joinArgsRead(args []string) (a joinArgs, refusal string) {
	i := 0
	value := func() (string, bool) {
		if i+1 >= len(args) {
			return "", false
		}
		v := args[i+1]
		i += 2
		return v, true
	}
	for i < len(args) {
		word := args[i]
		var ok bool
		switch word {
		case "--rerun":
			var v string
			if v, ok = value(); !ok {
				return a, "--rerun needs <part>.md@<ISO>"
			}
			a.Rerun = append(a.Rerun, v)
		case "--subject":
			a.Sprint, ok = value()
			a.SubjMode = true
		case "--base":
			a.SubjBase, ok = value()
		case "--sprint":
			a.Sprint, ok = value()
		case "--artifact":
			a.Artifact, ok = value()
		case "--pass":
			a.Pass, ok = value()
		case "--artifact-path":
			a.APath, ok = value()
		case "--since":
			a.Since, ok = value()
		case "--until":
			a.Until, ok = value()
		case "--document":
			a.Document, ok = value()
			a.DocMode = true
		case "--keep-sections":
			a.KeepSec = true
			i++
			ok = true
		default:
			if joinHasPrefix(word, "-") || !(a.DocMode || a.SubjMode) || a.RepDir != "" {
				return a, "unknown argument '" + word + "'"
			}
			a.RepDir = word
			i++
			ok = true
		}
		if !ok {
			return a, word + " needs a value"
		}
	}
	return a, ""
}

// joinArgsJudge holds the arguments to every rule that needs no file. now is the caller's clock.
func joinArgsJudge(a joinArgs, now time.Time) (joinArgs, string) {
	if a.SubjMode && a.Pass == "party" && a.Artifact == "" {
		a.Party = true
	}
	if a.SubjMode {
		if a.DocMode {
			return a, "--subject and --document are two modes; pass one"
		}
		gate := ""
		switch {
		case a.Artifact == "":
		case joinHasPrefix(a.Artifact, "gate-") && len(a.Artifact) > len("gate-"):
			if !joinGateType(a.Artifact[len("gate-"):]) {
				return a, "--artifact " + a.Artifact + " is not gate-<type> (lowercase, digits, hyphens)"
			}
			gate = a.Artifact
		default:
			return a, "--artifact applies with --subject only as gate-<type>, the requirements gate's failure repair; the artifact is the requirements subject"
		}
		if a.APath != "" {
			return a, "--artifact-path does not apply with --subject; the file set is the subject's"
		}
		switch {
		case a.Pass == "party":
			a.SubjDirName = "requirements-party-repair"
		case a.Pass == "elicitation":
			a.SubjDirName = "requirements-elicitation-repair"
		case !joinDigits(a.Pass):
			return a, "--pass must be a pass number, party or elicitation in subject mode (got '" + a.Pass + "')"
		default:
			a.SubjDirName = "requirements-repair-p" + a.Pass
		}
		if gate != "" {
			if !joinDigits(a.Pass) {
				return a, "--artifact " + gate + " names a gate repair, which needs a numeric --pass (got '" + a.Pass + "')"
			}
			a.SubjDirName = gate + "-repair-p" + a.Pass
		}
		a.SubjRecName = a.SubjDirName + ".md"
		a.Artifact = "requirements"
	}
	if a.KeepSec && !a.DocMode {
		return a, "--keep-sections applies with --document only"
	}
	if a.DocMode && a.RepDir != "" {
		dir := joinDropSlash(a.RepDir)
		name := joinPathBase(dir)
		at := joinLastIndex(name, "-repair-p")
		if joinIndex(name, "-repair-p") < 0 {
			return a, "the repair dir " + a.RepDir + " is not named <artifact>-repair-p<M>; pass the shard dir the repair round was split into"
		}
		if a.Artifact == "" {
			// The artifact is the name before its LAST -repair-p; the pass is what follows the last one.
			a.Artifact = name[:at]
		}
		if a.Pass == "" {
			a.Pass = name[at+len("-repair-p"):]
		}
		if a.Sprint == "" {
			a.Sprint = joinPathBase(joinPathDir(joinPathDir(dir)))
		}
	}
	if joinHasPrefix(a.Sprint, "s") {
		a.Sprint = a.Sprint[1:]
	}
	if !joinDigits(a.Sprint) {
		return a, "--sprint must be a sprint number (got '" + a.Sprint + "')"
	}
	if a.Artifact != "" && JoinPartyName(a.Artifact) {
		a.Party = true
	}
	if !a.SubjMode && !joinDigits(a.Pass) {
		return a, "--pass must be a pass number (got '" + a.Pass + "')"
	}
	if a.Artifact == "" || joinIndex(a.Artifact, "/") >= 0 {
		return a, "--artifact must be a bare artifact name (got '" + a.Artifact + "')"
	}
	if !a.SubjMode && joinHasSuffix(a.Artifact, "-adversarial") {
		owed := a.Artifact[:len(a.Artifact)-len("-adversarial")] + "-repair-p" + a.Pass
		given := "--artifact " + a.Artifact
		if a.RepDir != "" {
			given = a.RepDir
		}
		return a, "the artifact '" + a.Artifact + "' ends in -adversarial (given as " + given + "): the adversarial repair record carries no round word. Name the shard dir shards/" + owed + "/ and the record " + owed + ".md; arm H of validate-adversarial-convergence" + ".s" + "h reads only that name"
	}
	switch {
	case a.SubjMode:
	case a.DocMode:
		if a.Document == "" {
			return a, "--document needs a path"
		}
		if a.APath != "" {
			return a, "--artifact-path does not apply with --document; the file set is the repair dir's sections/"
		}
	default:
		if a.APath == "" {
			return a, "--artifact-path is required; pass the path of the artifact the remediators repaired"
		}
	}
	a.APath = joinDropSlash(a.APath)
	if !joinISO(a.Since) {
		return a, "--since must be YYYY-MM-DDTHH:MM:SSZ (got '" + a.Since + "')"
	}
	if !joinISO(a.Until) {
		return a, "--until must be YYYY-MM-DDTHH:MM:SSZ (got '" + a.Until + "')"
	}
	if a.Since > a.Until {
		return a, "--since " + a.Since + " is after --until " + a.Until + "; pass the repair window's start as --since and its end as --until"
	}
	until, err := time.Parse(joinStamp, a.Until)
	if err != nil {
		return a, "--until " + a.Until + " could not be compared with this join's clock; take --until from `date -u` after the last lane reports"
	}
	clock := now.UTC().Truncate(time.Second)
	if until.Unix() > clock.Unix()+joinUntilSlack {
		return a, "--until " + a.Until + " is later than this join's clock (" + clock.Format(joinStamp) + ") by more than 120s: take --until from `date -u` after the last lane reports; a hand-chosen future time mis-scopes the window"
	}
	return a, ""
}

const (
	// joinStamp is the one time form the join reads and prints.
	joinStamp = "2006-01-02T15:04:05Z"
	// joinUntilSlack is how many seconds past the clock --until may lie.
	joinUntilSlack = 120
)
