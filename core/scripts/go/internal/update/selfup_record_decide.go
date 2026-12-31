package update

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The gate record: what the gate answered for one range, and the files it read to answer. The format is the
// one the old gate wrote.

// The words that open a row of the gate's answer.
const (
	selfupRowOK        = "SELF-UPDATE-OK"
	selfupRowDefer     = "SELF-UPDATE-DEFER"
	selfupRowUndecided = "SELF-UPDATE-UNDECIDED"
	selfupRowCarry     = "SELF-UPDATE-CARRY"
	selfupRowSafeStop  = "SELF-UPDATE-SAFE-STOP"
)

const (
	selfupRecordTitle = "# ai-dlc-update step-2 self-update — gate verdict record"
	selfupRecordScope = "# scope: this verdict says the project edited nothing the self-update would write but the carried paths, and that the incoming programs build. It says NOTHING about whether this consumer's push succeeds."
	selfupAbsent      = "ABSENT"
	selfupNoCommit    = "-"          // a skill commit that is missing or does not resolve
	selfupUnresolved  = "unresolved" // a base or theirs that does not resolve
)

// selfupInput is one file the verdict rests on: its path from the project's root, the id of its content or
// selfupAbsent, and its path in the distribution.
type selfupInput struct{ Path, Digest, Core string }

// selfupRecord is one gate record. Verdict is one of the three outcome words.
type selfupRecord struct {
	Generated          string
	Base, Theirs       string // as the caller named them
	Consumer, Dist     string
	BaseSha, TheirsSha string // whole ids, or selfupUnresolved
	SkillCommit        string // whole id, or selfupNoCommit
	Rows               []SelfupRow
	Inputs             []selfupInput
	Verdict            string
}

// selfupVerdict: any DEFER wins, then any UNDECIDED. Rows with none of the three words are UNDECIDED: an OK is
// said, never concluded from silence.
func selfupVerdict(rows []SelfupRow) string {
	said := map[string]bool{}
	for _, r := range rows {
		said[r.Word] = true
	}
	switch {
	case said[selfupRowDefer]:
		return SelfupDefer
	case said[selfupRowUndecided], !said[selfupRowOK]:
		return SelfupUndecided
	}
	return SelfupOK
}

// selfupRowLine is a row as it is printed and recorded. A tab or a line end inside a field becomes a blank, so
// that a row is always three fields on one line; a field that would still not print on one is quoted.
func selfupRowLine(r SelfupRow) string {
	flat := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
	return base.ShownName(flat.Replace(r.Word)) + "\t" + base.ShownName(flat.Replace(r.Subject)) + "\t" + base.ShownName(flat.Replace(r.Text))
}

// selfupRecordText renders a record. A path no line can hold is an error: the record would name another file.
func selfupRecordText(r selfupRecord) ([]byte, error) {
	for _, v := range []string{r.Generated, r.Base, r.Theirs, r.Consumer, r.Dist} {
		if strings.ContainsAny(v, "\n\r\x00") {
			return nil, fmt.Errorf("%s cannot be written on one line of the gate record", base.ShownName(v))
		}
	}
	var b strings.Builder
	line := func(s string) { b.WriteString(s); b.WriteByte('\n') }
	line(selfupRecordTitle)
	line("# generated: " + r.Generated)
	line("# base " + r.Base + " -> theirs " + r.Theirs)
	line("# consumer: " + r.Consumer + "   dist: " + r.Dist)
	line("# base-sha: " + r.BaseSha)
	line("# theirs-sha: " + r.TheirsSha)
	line("# skill-commit: " + r.SkillCommit)
	line(selfupRecordScope)
	line("# Rows below are byte-identical to this run's stdout, in emission order.")
	line("")
	for _, row := range r.Rows {
		line(selfupRowLine(row))
	}
	seen := map[string]bool{}
	var inputs []string
	for _, in := range r.Inputs {
		if strings.ContainsAny(in.Path+in.Core, "\t\n\r\x00") {
			return nil, fmt.Errorf("%s cannot be written on one line of the gate record", base.ShownName(in.Path))
		}
		if s := in.Path + "\t" + in.Digest + "\t" + in.Core; !seen[s] {
			seen[s] = true
			inputs = append(inputs, s)
		}
	}
	sort.Strings(inputs)
	for _, s := range inputs {
		line("# input: " + s)
	}
	line("# verdict: " + selfupShellVerdict[selfupVerdict(r.Rows)])
	line("# rows: " + strconv.Itoa(len(r.Rows)))
	return []byte(b.String()), nil
}

// selfupShellVerdict: the verdict's word in the record.
var selfupShellVerdict = map[string]string{SelfupOK: "OK", SelfupDefer: "DEFER", SelfupUndecided: "UNDECIDED"}

// selfupRecordRange reads only which range a record is for. known is false for a record that says neither end:
// a gate older than those lines wrote it, and it is for no range. One end without the other, an end said twice
// and an end that is no commit id are errors.
func selfupRecordRange(text []byte) (baseSha, theirsSha string, known bool, err error) {
	b, nb := selfupField(text, "base-sha")
	t, nt := selfupField(text, "theirs-sha")
	if nb == 0 && nt == 0 {
		return "", "", false, nil
	}
	if nb != 1 || nt != 1 {
		return "", "", false, fmt.Errorf("it names the ends of its range %d and %d times", nb, nt)
	}
	for _, v := range []string{b, t} {
		if v != selfupUnresolved && !selfupFullCommit(v) {
			return "", "", false, fmt.Errorf("%s is no commit id", base.ShownName(v))
		}
	}
	return b, t, true, nil
}

// selfupField: the value of the first `# <key>: ` line, and how many such lines there are.
func selfupField(text []byte, key string) (value string, n int) {
	for _, l := range strings.Split(string(text), "\n") {
		if v, ok := strings.CutPrefix(l, "# "+key+":"); ok {
			if n++; n == 1 {
				value = strings.TrimPrefix(v, " ")
			}
		}
	}
	return value, n
}

// selfupRecordParse reads a whole record. Anything it cannot place is an error: a line passed over could be the
// input that moved.
func selfupRecordParse(text []byte) (selfupRecord, error) {
	var r selfupRecord
	if bytes.IndexByte(text, 0) >= 0 {
		return r, fmt.Errorf("it holds a NUL byte")
	}
	var known bool
	var err error
	if r.BaseSha, r.TheirsSha, known, err = selfupRecordRange(text); err != nil {
		return r, err
	} else if !known {
		return r, fmt.Errorf("it does not say which range it is for")
	}
	// A record with no skill-commit line is an older gate's: no value, which excuses nothing.
	skill, n := selfupField(text, "skill-commit")
	switch {
	case n == 0:
		r.SkillCommit = selfupNoCommit
	case n > 1 || skill != selfupNoCommit && !selfupFullCommit(skill):
		return r, fmt.Errorf("its skill-commit line is said %d times or is no commit id", n)
	default:
		r.SkillCommit = skill
	}
	word, n := selfupField(text, "verdict")
	for outcome, w := range selfupShellVerdict {
		if n == 1 && w == word {
			r.Verdict = outcome
		}
	}
	if r.Verdict == "" {
		return r, fmt.Errorf("its verdict is said %d times and is %s", n, base.ShownName(word))
	}
	rows, n := selfupField(text, "rows")
	count, err := strconv.Atoi(rows)
	if n != 1 || err != nil {
		return r, fmt.Errorf("it does not say once how many rows it holds")
	}
	for i, l := range strings.Split(string(text), "\n") {
		if in, ok := strings.CutPrefix(l, "# input:"); ok {
			f := strings.Split(strings.TrimPrefix(in, " "), "\t")
			if len(f) != 3 || f[0] == "" || f[2] == "" || f[1] != selfupAbsent && !selfupFullCommit(f[1]) {
				return r, fmt.Errorf("line %d is not a path, a content id or %s, and a distribution path", i+1, selfupAbsent)
			}
			r.Inputs = append(r.Inputs, selfupInput{f[0], f[1], f[2]})
			continue
		}
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.SplitN(l, "\t", 3)
		if len(f) != 3 || !strings.HasPrefix(f[0], "SELF-UPDATE-") {
			return r, fmt.Errorf("line %d is neither a row nor a comment", i+1)
		}
		r.Rows = append(r.Rows, SelfupRow{f[0], f[1], f[2]})
	}
	if len(r.Rows) != count {
		return r, fmt.Errorf("it says %d rows and holds %d", count, len(r.Rows))
	}
	if v := selfupVerdict(r.Rows); v != r.Verdict {
		return r, fmt.Errorf("its verdict is %s and its rows say %s", selfupShellVerdict[r.Verdict], selfupShellVerdict[v])
	}
	return r, nil
}

// selfupFact is what one input is now, and what the release clone says of it. An id is "" where the path is
// not in that commit.
type selfupFact struct {
	Present      bool   // something has that name now, whatever it is
	Now          string // the id of its content; "" for what is no plain file
	Base, Theirs string
	Skill        string   // at the record's skill commit; "" when that is no commit or is theirs itself
	Between      []string // every id the path had from base to theirs, both ends included
}

// The ways an input can fail, as the old checker tagged them.
const (
	selfupInputMoved = "INPUT-MOVED"
	selfupPreWritten = "PRE-WRITTEN"
)

// selfupInputJudge compares one input as recorded with what is there now. tag is "" for an input that still
// carries the verdict: it is as recorded, or it now is what this release ships in the place of a content the
// path really had in the range.
func selfupInputJudge(in selfupInput, f selfupFact) (tag, why string) {
	switch {
	case in.Digest == selfupAbsent && !f.Present:
		return "", ""
	case in.Digest == selfupAbsent && f.Now != "" && f.Now == f.Theirs:
		return "", ""
	case in.Digest == selfupAbsent:
		return selfupInputMoved, "recorded absent, and there now with content this release does not ship"
	case f.Theirs != "" && f.Base != "" && f.Base != f.Theirs && in.Digest == f.Theirs && f.Skill != f.Theirs:
		return selfupPreWritten, "recorded with the content of the incoming release, for a path the range changes: the gate ran after the write"
	case !f.Present:
		return selfupInputMoved, "recorded " + in.Digest + ", and absent now"
	case f.Now == in.Digest:
		return "", ""
	case f.Now == "" || f.Now != f.Theirs:
		return selfupInputMoved, "recorded " + in.Digest + ", and now neither that nor what this release ships"
	}
	for _, id := range f.Between {
		if id == in.Digest {
			return "", ""
		}
	}
	return selfupInputMoved, "recorded " + in.Digest + ", which the path never held between the two releases"
}

// selfupInputsMissing: the required paths, in their order, that no input names.
func selfupInputsMissing(inputs []selfupInput, required []string) []string {
	have := map[string]bool{}
	for _, in := range inputs {
		have[in.Path] = true
	}
	var out []string
	for _, p := range required {
		if !have[p] {
			out = append(out, p)
		}
	}
	return out
}
