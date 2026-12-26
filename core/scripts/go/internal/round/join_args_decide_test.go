package round

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var joinArgsTestNow = time.Date(2030, 1, 2, 3, 4, 5, 999, time.FixedZone("x", 3600)).Add(time.Hour)

const (
	joinArgsTestSince = "2030-01-02T01:00:00Z"
	joinArgsTestUntil = "2030-01-02T02:00:00Z"
)

func TestJoinArgsRead(t *testing.T) {
	for _, c := range []struct {
		line string // the words, split at single spaces; "_" stands for an empty word
		want joinArgs
		says string
	}{
		{"--sprint 7 --artifact a --pass 1 --artifact-path p --since s --until u --base b", joinArgs{Sprint: "7", Artifact: "a", Pass: "1", APath: "p", Since: "s", Until: "u", SubjBase: "b"}, ""},
		{"--subject 7 d", joinArgs{Sprint: "7", SubjMode: true, RepDir: "d"}, ""},
		{"--document x --keep-sections d/", joinArgs{Document: "x", DocMode: true, KeepSec: true, RepDir: "d/"}, ""},
		{"--sprint 7 --sprint 8", joinArgs{Sprint: "8"}, ""},
		{"--artifact a --artifact _", joinArgs{}, ""},
		{"--rerun 1.md@x --rerun 1.md@x --rerun _", joinArgs{Rerun: []string{"1.md@x", "1.md@x", ""}}, ""},
		{"--sprint --pass", joinArgs{Sprint: "--pass"}, ""},
		{"--rerun", joinArgs{}, "--rerun needs <part>.md@<ISO>"},
		{"--keep-sections --keep-sections", joinArgs{KeepSec: true}, ""},
		{"d", joinArgs{}, "unknown argument 'd'"},
		{"d --document x", joinArgs{}, "unknown argument 'd'"},
		{"--subject 7 d e", joinArgs{}, "unknown argument 'e'"},
		{"_", joinArgs{}, "unknown argument ''"},
		{"--nope", joinArgs{}, "unknown argument '--nope'"},
		{"--document x -", joinArgs{}, "unknown argument '-'"},
		{"--sprint=7", joinArgs{}, "unknown argument '--sprint=7'"},
		{"--sources r", joinArgs{}, "unknown argument '--sources'"},
		{"--escalations r", joinArgs{}, "unknown argument '--escalations'"},
		{"--check-part r", joinArgs{}, "unknown argument '--check-part'"},
		{"--agent-writes a", joinArgs{}, "unknown argument '--agent-writes'"},
		{"--seat-round p", joinArgs{}, "unknown argument '--seat-round'"},
		{"--state-dir d", joinArgs{}, "unknown argument '--state-dir'"},
	} {
		words := strings.Split(c.line, " ")
		for i := range words {
			if words[i] == "_" {
				words[i] = ""
			}
		}
		a, says := joinArgsRead(words)
		if says != c.says || says == "" && !reflect.DeepEqual(a, c.want) {
			t.Errorf("%q: %+v %q", c.line, a, says)
		}
	}
	for _, f := range []string{"--subject", "--base", "--sprint", "--artifact", "--pass", "--artifact-path", "--since", "--until", "--document"} {
		if _, says := joinArgsRead([]string{"--keep-sections", f}); says != f+" needs a value" {
			t.Errorf("%s with no value: %q", f, says)
		}
	}
}

func TestJoinArgsJudge(t *testing.T) {
	files := func(change func(*joinArgs)) joinArgs {
		a := joinArgs{Sprint: "7", Artifact: "stories", Pass: "2", APath: "p", Since: joinArgsTestSince, Until: joinArgsTestUntil}
		change(&a)
		return a
	}
	subject := func(pass, artifact string) joinArgs {
		return joinArgs{SubjMode: true, Sprint: "7", Pass: pass, Artifact: artifact, Since: joinArgsTestSince, Until: joinArgsTestUntil}
	}
	document := func(dir string) joinArgs {
		return joinArgs{DocMode: true, Document: "d.md", RepDir: dir, Since: joinArgsTestSince, Until: joinArgsTestUntil}
	}
	for _, c := range []struct {
		label string
		in    joinArgs
		want  string // sprint artifact pass apath party subject-dir, or the refusal's opening after "!"
	}{
		{"a files round", files(func(a *joinArgs) {}), "7 stories 2 p false "},
		{"a sprint with its letter", files(func(a *joinArgs) { a.Sprint = "s7" }), "7 stories 2 p false "},
		{"a sprint with zeros", files(func(a *joinArgs) { a.Sprint = "07" }), "07 stories 2 p false "},
		{"no sprint", files(func(a *joinArgs) { a.Sprint = "" }), "!--sprint must be a sprint number (got '')"},
		{"the letter alone", files(func(a *joinArgs) { a.Sprint = "s" }), "!--sprint must be a sprint number (got '')"},
		{"a sprint in capitals", files(func(a *joinArgs) { a.Sprint = "S7" }), "!--sprint must be a sprint number (got 'S7')"},
		{"a sprint below zero", files(func(a *joinArgs) { a.Sprint = "-7" }), "!--sprint must be a sprint number (got '-7')"},
		{"no pass", files(func(a *joinArgs) { a.Pass = "" }), "!--pass must be a pass number (got '')"},
		{"a pass of a subject", files(func(a *joinArgs) { a.Pass = "party" }), "!--pass must be a pass number (got 'party')"},
		{"a pass with a line end", files(func(a *joinArgs) { a.Pass = "2\n" }), "!--pass must be a pass number"},
		{"no artifact", files(func(a *joinArgs) { a.Artifact = "" }), "!--artifact must be a bare artifact name (got '')"},
		{"an artifact with a slash", files(func(a *joinArgs) { a.Artifact = "a/b" }), "!--artifact must be a bare artifact name (got 'a/b')"},
		{"an adversarial artifact", files(func(a *joinArgs) { a.Artifact = "prd-adversarial" }), "!the artifact 'prd-adversarial' ends in -adversarial (given as --artifact prd-adversarial): the adversarial repair record carries no round word. Name the shard dir shards/prd-repair-p2/ and the record prd-repair-p2.md; arm H of "},
		{"adversarial not at the end", files(func(a *joinArgs) { a.Artifact = "adversarial-prd" }), "7 adversarial-prd 2 p false "},
		{"a party artifact", files(func(a *joinArgs) { a.Artifact = "prd-party" }), "7 prd-party 2 p true "},
		{"a party's lane round", files(func(a *joinArgs) { a.Artifact = "prd-party-serial" }), "7 prd-party-serial 2 p true "},
		{"party inside the name", files(func(a *joinArgs) { a.Artifact = "prd-party-x" }), "7 prd-party-x 2 p false "},
		{"no artifact path", files(func(a *joinArgs) { a.APath = "" }), "!--artifact-path is required"},
		{"a path with a closing slash", files(func(a *joinArgs) { a.APath = "p/" }), "7 stories 2 p false "},
		{"sections kept with no document", files(func(a *joinArgs) { a.KeepSec = true }), "!--keep-sections applies with --document only"},
		{"since of another form", files(func(a *joinArgs) { a.Since = "2030-01-02T01:00:00" }), "!--since must be YYYY-MM-DDTHH:MM:SSZ (got '2030-01-02T01:00:00')"},
		{"since with an offset", files(func(a *joinArgs) { a.Since = "2030-01-02T01:00:00+01:00" }), "!--since must be"},
		{"until with parts of a second", files(func(a *joinArgs) { a.Until = "2030-01-02T02:00:00.5Z" }), "!--until must be"},
		{"no until", files(func(a *joinArgs) { a.Until = "" }), "!--until must be YYYY-MM-DDTHH:MM:SSZ (got '')"},
		{"since after until", files(func(a *joinArgs) { a.Since = "2030-01-02T02:00:01Z" }), "!--since 2030-01-02T02:00:01Z is after --until " + joinArgsTestUntil},
		{"since at until", files(func(a *joinArgs) { a.Since = joinArgsTestUntil }), "7 stories 2 p false "},
		{"until at the slack's end", files(func(a *joinArgs) { a.Until = "2030-01-02T03:06:05Z" }), "7 stories 2 p false "},
		{"until a second past it", files(func(a *joinArgs) { a.Until = "2030-01-02T03:06:06Z" }), "!--until 2030-01-02T03:06:06Z is later than this join's clock (2030-01-02T03:04:05Z) by more than 120s"},
		{"until on no day", files(func(a *joinArgs) { a.Since, a.Until = "2029-01-01T00:00:00Z", "2029-02-30T00:00:00Z" }), "!--until 2029-02-30T00:00:00Z could not be compared"},

		{"a subject pass", subject("3", ""), "7 requirements 3  false requirements-repair-p3"},
		{"a subject's party", subject("party", ""), "7 requirements party  true requirements-party-repair"},
		{"a subject's elicitation", subject("elicitation", ""), "7 requirements elicitation  false requirements-elicitation-repair"},
		{"a subject's pass of another form", subject("p3", ""), "!--pass must be a pass number, party or elicitation in subject mode (got 'p3')"},
		{"no subject pass", subject("", ""), "!--pass must be a pass number, party or elicitation in subject mode (got '')"},
		{"a gate", subject("1", "gate-prd-2"), "7 requirements 1  false gate-prd-2-repair-p1"},
		{"a gate's party", subject("party", "gate-prd"), "!--artifact gate-prd names a gate repair, which needs a numeric --pass (got 'party')"},
		{"a gate in capitals", subject("1", "gate-PRD"), "!--artifact gate-PRD is not gate-<type>"},
		{"a gate of no type", subject("1", "gate-"), "!--artifact applies with --subject only as gate-<type>"},
		{"another artifact", subject("1", "stories"), "!--artifact applies with --subject only as gate-<type>"},
		{"a subject and a document", func() joinArgs { a := subject("1", ""); a.DocMode = true; return a }(), "!--subject and --document are two modes; pass one"},
		{"a subject with a path", func() joinArgs { a := subject("1", ""); a.APath = "p"; return a }(), "!--artifact-path does not apply with --subject"},
		{"a subject, sections kept", func() joinArgs { a := subject("1", ""); a.KeepSec = true; return a }(), "!--keep-sections applies with --document only"},

		{"a document's round from its directory", document("x/s7/shards/prd-repair-p2/"), "7 prd 2  false "},
		{"the last pass of the name", document("s7/shards/a-repair-p1-repair-p2"), "7 a-repair-p1 2  false "},
		{"a party's document", document("s7/shards/prd-party-repair-p1"), "7 prd-party 1  true "},
		{"a directory of another name", document("s7/shards/prd-p2"), "!the repair dir s7/shards/prd-p2 is not named <artifact>-repair-p<M>"},
		{"a directory with no pass", document("s7/shards/prd-repair-p"), "!--pass must be a pass number (got '')"},
		{"a directory with no artifact", document("s7/shards/-repair-p1"), "!--artifact must be a bare artifact name (got '')"},
		{"a directory outside a sprint", document("prd-repair-p1"), "!--sprint must be a sprint number (got '.')"},
		{"an adversarial directory", document("s7/shards/prd-adversarial-repair-p1"), "!the artifact 'prd-adversarial' ends in -adversarial (given as s7/shards/prd-adversarial-repair-p1)"},
		{"the flags stand before the directory", func() joinArgs {
			a := document("s7/shards/prd-repair-p2")
			a.Sprint, a.Artifact, a.Pass = "8", "x", "3"
			return a
		}(), "8 x 3  false "},
		{"a document with no path", func() joinArgs { a := document("s7/shards/prd-repair-p2"); a.Document = ""; return a }(), "!--document needs a path"},
		{"a document with an artifact path", func() joinArgs { a := document("s7/shards/prd-repair-p2"); a.APath = "p"; return a }(), "!--artifact-path does not apply with --document"},
		{"a document, nothing named", document(""), "!--sprint must be a sprint number (got '')"},
		{"a document, sections kept", func() joinArgs { a := document("s7/shards/prd-repair-p2"); a.KeepSec = true; return a }(), "7 prd 2  false "},
	} {
		a, says := joinArgsJudge(c.in, joinArgsTestNow)
		if strings.HasPrefix(c.want, "!") {
			if says == "" || !strings.HasPrefix(says, c.want[1:]) {
				t.Errorf("%s: %q, want %q", c.label, says, c.want[1:])
			}
			continue
		}
		party := "false"
		if a.Party {
			party = "true"
		}
		if got := strings.Join([]string{a.Sprint, a.Artifact, a.Pass, a.APath, party, a.SubjDirName}, " "); says != "" || got != c.want {
			t.Errorf("%s: %q %q, want %q", c.label, got, says, c.want)
		}
		if a.SubjMode && a.SubjRecName != a.SubjDirName+".md" {
			t.Errorf("%s: the record %q", c.label, a.SubjRecName)
		}
	}
}
