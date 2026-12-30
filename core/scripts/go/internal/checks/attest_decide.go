package checks

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// attestSeed is one embedded file of the self-test. Kind is the seed set it belongs to. Writes is the name
// the file gets when its set is written out, "" for a file that is not written.
type attestSeed struct{ File, Kind, Writes string }

const (
	attestH1       = "h1"
	attestManifest = "manifest"
	attestForgery  = "forgery"
)

// attestSeedList is every embedded file, in the order the digest takes them.
var attestSeedList = []attestSeed{
	{"h1.txt", attestH1, ""},
	{"h1/state.txt", attestH1, "h1-depth-state.env"},
	{"forgery/transcript.txt", attestForgery, ""},
	{"forgery/v1.txt", attestForgery, ""},
	{"forgery/v2.txt", attestForgery, ""},
	{"forgery/v3.txt", attestForgery, ""},
	{"forgery/v4.txt", attestForgery, ""},
	{"forgery/v5.txt", attestForgery, ""},
	{"forgery/v6.txt", attestForgery, ""},
	{"forgery/v7.txt", attestForgery, ""},
	{"forgery/v8.txt", attestForgery, ""},
	{"forgery/v10.txt", attestForgery, ""},
	{"manifest.txt", attestManifest, ""},
	{"manifest/context.txt", attestManifest, "gate-context-implementation-sliced.md"},
}

// attestDigest is what an attestation is pinned to: the first 16 hex digits of the sha256 over each seed's
// name line and raw bytes, in the list's order, and then the program's version the same way. have is every
// embedded file. A listed seed that is missing or empty, or an embedded one the list leaves out, is an error:
// no digest is given that does not cover every seed.
func attestDigest(have map[string][]byte, version string) (string, error) {
	if version == "" {
		return "", checksErrorf("the program's version is not known")
	}
	h := sha256.New()
	listed := map[string]bool{}
	for _, s := range attestSeedList {
		data := have[s.File]
		if len(data) == 0 {
			return "", checksErrorf("the seed %s is missing from the program", s.File)
		}
		listed[s.File] = true
		h.Write([]byte(s.File + "\n"))
		h.Write(data)
	}
	for name := range have {
		if !listed[name] {
			return "", checksErrorf("the seed %s is in the program and not in the digest", name)
		}
	}
	h.Write([]byte("version\n" + version + "\n"))
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// attestSprint reads a sprint number: ASCII digits, with no zero before another digit, as the log spells it.
func attestSprint(s string) (int, bool) {
	if s == "" || len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// attestFlags reads `--name value` pairs. A name not in allowed, one given twice and one with no value or an
// empty one are errors.
func attestFlags(args []string, allowed ...string) (map[string]string, error) {
	got := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		known := false
		for _, a := range allowed {
			known = known || a == args[i]
		}
		if !known {
			return nil, checksErrorf("unknown argument: %s", args[i])
		}
		if _, twice := got[args[i]]; twice {
			return nil, checksErrorf("%s is given twice", args[i])
		}
		if i+1 >= len(args) || args[i+1] == "" {
			return nil, checksErrorf("%s needs a value", args[i])
		}
		got[args[i]] = args[i+1]
	}
	return got, nil
}

// attestLine composes the line the lead appends to the gate log, and gives it only when the log's own reader
// accepts it for this sprint and digest.
func attestLine(sprint int, digest string, at time.Time) (string, error) {
	line := fmt.Sprintf("H2_ATTESTED v1 sprint=%d digest=%s at=%s items=1,2,3 mechanical=check-17-bypass:PASS",
		sprint, digest, at.UTC().Format("2006-01-02T15:04:05Z"))
	if got := record.GatelogAttest([]byte(line+"\n"), sprint, digest); got.State != record.GatelogAttested || got.Span != line {
		return "", checksErrorf("the gate log's reader does not accept the line %q", line)
	}
	return line, nil
}

var attestPlaceholder = regexp.MustCompile(`@[A-Z]+@`)

// attestExpand puts the words in that a seed names by placeholder. The marker, the anchor word and the
// transcript's path are not in the embedded files whole: the scans that look for them would take a seed for
// the real thing. A placeholder nobody filled is an error.
func attestExpand(text string, vars map[string]string) (string, error) {
	word := "SKILL_INVOCATION" + "_PROVENANCE"
	pairs := []string{"@OPEN@", "<!-- " + word + " v1", "@CLOSE@", word + "_END -->", "@LOADED@", "CHECK" + "_LOADED"}
	for k, v := range vars {
		pairs = append(pairs, "@"+k+"@", v)
	}
	out := strings.NewReplacer(pairs...).Replace(text)
	if left := attestPlaceholder.FindString(out); left != "" {
		return "", checksErrorf("nothing fills %s", left)
	}
	return out, nil
}

// attestCell is one document of the forged-block case and what the provenance check must say of it. An empty
// Rule is a document that must be accepted. Otherwise it must be refused by that rule with Text in the
// finding, and by nothing else unless Among is set.
type attestCell struct {
	Name, File string
	Vars       map[string]string
	Edit       [2]string // the line that is changed, and what it becomes
	Retro      bool      // the document stands where a sprint's retro does
	Args       []string
	Rule, Text string
	Among      bool
}

// attestJudge says why a cell's answer is not the one it must be; "" when it is. ran is false when the check
// gave no verdict at all.
func attestJudge(c attestCell, res base.Result) (why string, ran bool) {
	if res.Exit > 1 || res.Exit < 0 || res.Status != "" {
		return "the check gave no verdict", false
	}
	if c.Rule == "" {
		if res.Exit != 0 {
			return "refused, and it must be accepted" + attestFirst(res), true
		}
		return "", true
	}
	if res.Exit != 1 {
		return "accepted, and it must be refused", true
	}
	hit := false
	for _, f := range res.Findings {
		hit = hit || f.Rule == c.Rule && strings.Contains(f.Text, c.Text)
	}
	if !hit || !c.Among && len(res.Findings) != 1 {
		return fmt.Sprintf("not refused by its own rule alone (%s, %q)%s", c.Rule, c.Text, attestFirst(res)), true
	}
	return "", true
}

func attestFirst(res base.Result) string {
	if len(res.Findings) == 0 {
		return ""
	}
	return fmt.Sprintf("; %d finding(s), the first: %s: %s", len(res.Findings), res.Findings[0].Rule, res.Findings[0].Text)
}

// attestJudgeRetro says why the retro-evidence check's two answers do not hold the forgery floor: the forged
// citation is refused for the commit it names and for nothing else, and the honest retro is accepted.
func attestJudgeRetro(forged, honest base.Result) (why string, ran bool) {
	if forged.Exit > 1 || forged.Exit < 0 || forged.Status != "" || honest.Exit > 1 || honest.Exit < 0 || honest.Status != "" {
		return "the check gave no verdict", false
	}
	if forged.Exit == 0 {
		return "a citation of a commit that does not exist was accepted", true
	}
	if len(forged.Findings) != 1 || !strings.Contains(forged.Findings[0].Text, attestFakeSha) {
		return "the forged citation is not refused for the commit it names alone" + attestFirst(forged), true
	}
	if honest.Exit != 0 {
		return "an honest retro was refused" + attestFirst(honest), true
	}
	return "", true
}

// attestRead is the gate log's own reader, asked a second time before a pass: that reader's column names are
// matched without regard to case, and a caseless match takes the long s (U+017F) for an s. The second reading
// has every long s blanked, so a pass, and the line it cites, never rests on a column named with one.
func attestRead(data []byte, sprint int, digest string) record.GatelogAttestation {
	got := record.GatelogAttest(data, sprint, digest)
	if got.State != record.GatelogAttested {
		return got
	}
	return record.GatelogAttest(bytes.ReplaceAll(data, []byte("\u017f"), []byte{0x1a}), sprint, digest)
}
