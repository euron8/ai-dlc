package round

import (
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The one word a refused mark answers with in Values[WaitValueRefused].
const (
	waitMarkCauseUsage    = "usage"       // the words given cannot be a mark
	waitMarkCauseFile     = "file"        // the file cannot be read, or is not a file with text in it
	waitMarkCauseKey      = "key"         // a review shard marked under a key that is not its own
	waitMarkCauseSeal     = "seal"        // the bytes are not those its newest seal row records
	waitMarkCauseCheck    = "check"       // the merge's or the join's own check refuses the file
	waitMarkCauseReplay   = "replay"      // a derivation the file states does not reproduce
	waitMarkCauseSources  = "sources"     // a source line the join refuses
	waitMarkCauseFence    = "fence"       // the marker would not close the file
	waitMarkCauseMoved    = "moved"       // the file changed while it was being checked
	waitMarkCauseEnv      = "environment" // a ledger, git or a check could not be asked
	waitMarkCauseNoRow    = "no-row"      // the file was replaced and its seal row was not recorded
	waitMarkCauseLate     = "late"        // the file changed again after it was marked
	waitMarkCauseStopped  = "stopped"     // the program was told to stop before anything was written
	waitMarkCauseNoAnswer = "no-verdict"  // the replay ran to no verdict, or out of time
)

// waitMarkDeadline is how long a mark gives the replay of a record's derivations.
const waitMarkDeadlineSeconds = 590

// waitMarkWords is a mark as its words give it.
type waitMarkWords struct {
	Repair   bool
	Check    []string // the words of the serial check given before the file, as they were given; nil for none
	File     string
	Fields   string // the marker's words between the token and sha=, joined by one space
	Tail     string // "" or findings=<n>
	Findings int    // with Tail
	Token    string
}

// waitMarkCheckFlags are the flags of the serial check a mark takes before its file and hands on.
const waitMarkCheckFlags = "--story --range --lead-range"

// waitMarkCheckNeeds is how many values a flag of the serial check takes; 0 for a word that is none of them.
func waitMarkCheckNeeds(word string) int {
	switch word {
	case "--story":
		return 1
	case "--range", "--lead-range":
		return 2
	}
	return 0
}

// waitMarkParse reads the words after the verb. why is "" for a mark that can be asked.
func waitMarkParse(args []string) (m waitMarkWords, why string) {
	if len(args) > 0 && args[0] == WaitMarkRepairFlag {
		m.Repair = true
		args = args[1:]
	}
	for len(args) > 0 && waitMarkCheckNeeds(args[0]) > 0 {
		need := waitMarkCheckNeeds(args[0])
		if m.Repair {
			return m, args[0] + " goes with the mark of a serial validation, not with " + WaitMarkRepairFlag + "."
		}
		if len(args) <= need {
			return m, args[0] + " needs " + strconv.Itoa(need) + " value(s), and the file to mark after them."
		}
		for _, v := range args[1 : need+1] {
			if waitHasPrefix(v, "--") {
				return m, args[0] + " needs " + strconv.Itoa(need) + " value(s), and '" + base.ShownName(v) + "' is a flag."
			}
		}
		m.Check = append(m.Check, args[:need+1]...)
		args = args[need+1:]
	}
	if _, ok := mergeReviewArgsParse(m.Check, waitMarkCheckFlags); !ok {
		return m, "the words before the file are not the serial check's: an empty value, or a second range. They are [--story <story file>] [--range <base> <sha> | --lead-range <base> <sha>]."
	}
	if len(args) == 0 || args[0] == "" {
		return m, "needs the file to mark."
	}
	m.File = args[0]
	words := args[1:]
	for _, word := range words {
		if waitMarkCheckNeeds(word) > 0 {
			return m, word + " goes before the file, with its value(s); after the file it would be sealed into the marker."
		}
		// Asked first: the refusal below takes these bytes too, and would call them a line end.
		if !waitPlain([]byte(word)) {
			return m, "a marker field is no text: it holds a NUL byte or bytes that are not UTF-8."
		}
		// The marker field is sealed into the file and read back by every wait, so a character that ends a line is
		// refused and not quoted. Every one is refused, not only a carriage return or a line feed, and a tab alone
		// ends no line and passes.
		if word == "" || waitMarkEndsLine(word) {
			return m, "a marker field is empty or carries a character that ends a line."
		}
	}
	if m.Repair {
		if len(words) != 1 {
			return m, "takes <file> <pass>."
		}
		m.Token, m.Fields = WaitRepairToken, words[0]
		return m, ""
	}
	if len(words) < 4 {
		return m, "takes [--story <f>] [--range <base> <sha> | --lead-range <base> <sha>] <file> <step> <seat> <shard>... " + WaitFindingsField + "<n>."
	}
	last := words[len(words)-1]
	count := ""
	if waitHasPrefix(last, WaitFindingsField) {
		count = last[len(WaitFindingsField):]
	}
	n, err := strconv.Atoi(count)
	if !waitDigits(count) || err != nil {
		return m, "the last field must be " + WaitFindingsField + "<n> (got '" + base.ShownName(last) + "')."
	}
	m.Token, m.Tail, m.Findings = WaitSeatToken, last, n
	for i, word := range words[:len(words)-1] {
		if i > 0 {
			m.Fields += " "
		}
		m.Fields += word
	}
	return m, ""
}

// waitMarkLine is the marker's line, without a line end.
func waitMarkLine(token, fields, sha, tail string) string {
	line := token + fields + " sha=" + sha
	if tail != "" {
		line += " " + tail
	}
	return line
}

// waitMarkLogical is the absolute path of a file as its caller spells it: under cwd when it is relative,
// with every empty step and every `.` step left out, and no link resolved. ok is false for a path with a
// `..` step, which names a different file once a link stands before it.
func waitMarkLogical(cwd, file string) (path string, ok bool) {
	if !waitHasPrefix(file, "/") {
		file = cwd + "/" + file
	}
	out := ""
	for len(file) > 0 {
		step := file
		if i := waitIndex(file, "/"); i >= 0 {
			step, file = file[:i], file[i+1:]
		} else {
			file = ""
		}
		switch step {
		case "", ".":
		case "..":
			return "", false
		default:
			out += "/" + step
		}
	}
	if out == "" {
		out = "/"
	}
	return out, true
}

// waitMarkState is the state directory a file's seal rows are named under: the text before the FIRST
// `/planning-artifacts/` of its path; "" for a path that holds none.
func waitMarkState(path string) string {
	if i := waitIndex(path, "/planning-artifacts/"); i >= 0 {
		return path[:i]
	}
	return ""
}

// waitMarkShardFile says whether path is a file `<x>.md`, x not empty, in a directory of a sprint's shards.
func waitMarkShardFile(path string) bool {
	const md = ".md"
	file := waitBaseName(path)
	return waitUnderSprintShards(waitDirName(waitDirName(path))) && len(file) > len(md) && waitHasSuffix(file, md)
}

// waitMarkHidden says whether the place a file really has makes it something its spelled path does not show: a
// file whose seal rows are under a state directory, a remediator's part, a sprint's shard, a review shard, a serial
// review or validation. The checks a mark makes, and the row it writes, are chosen from the spelled path.
func waitMarkHidden(spelled, physical string) bool {
	shown := waitMarkKinds(spelled)
	for i, is := range waitMarkKinds(physical) {
		if is && !shown[i] {
			return true
		}
	}
	return false
}

// waitMarkSeatShard says whether path is a shard a plain mark holds to the merge's own check, a review's or an
// adversary's, and gives its name without `.md`. A remediator's part is none, and neither is a file named as a
// round's own repair record, which may lie beside shards.
func waitMarkSeatShard(path string) (key string, ok bool) {
	const md = ".md"
	name := waitBaseName(path)
	if waitMarkOwnRecord(name) {
		return "", false
	}
	if _, _, part := waitPartWords(path); part {
		return "", false
	}
	if _, review := waitReviewGate(waitBaseName(waitDirName(path))); !review && !waitMarkShardFile(path) {
		return "", false
	}
	if waitHasSuffix(name, md) {
		name = name[:len(name)-len(md)]
	}
	return name, true
}

// waitMarkLines is a file's lines without their line ends; a last line with no line end is a line.
func waitMarkLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	if data[len(data)-1] == '\n' {
		data = data[:len(data)-1]
	}
	var out []string
	start := 0
	for i, c := range data {
		if c == '\n' {
			out = append(out, string(data[start:i]))
			start = i + 1
		}
	}
	return append(out, string(data[start:]))
}

// waitMarkIndent is how much of a line opens it as blanks and hyphens: space, tab, vertical tab, form feed,
// carriage return and `-`.
func waitMarkIndent(line string) int {
	i := 0
	for i < len(line) {
		switch line[i] {
		case ' ', '\t', '\v', '\f', '\r', '-':
			i++
			continue
		}
		break
	}
	return i
}

// waitMarkStatesReplay says whether a file holds a `derivations:` line that states its derivations were not
// replayed, or were replayed a number of times. The line opens with blanks and hyphens, then the word, which
// may stand in `*`, `_` or backticks; capitals after the word are read as small letters.
func waitMarkStatesReplay(data []byte) bool {
	for _, line := range waitMarkLines(data) {
		rest := line[waitMarkIndent(line):]
		rest = waitMarkSkipMarks(rest)
		const word = "derivations"
		if !waitHasPrefix(rest, word) {
			continue
		}
		rest = waitMarkSkipMarks(rest[len(word):])
		if !waitHasPrefix(rest, ":") {
			continue
		}
		plain := ""
		for i := 0; i < len(line); i++ {
			switch line[i] {
			case '*', '_', '`', '\r':
			default:
				plain += line[i : i+1]
			}
		}
		plain = base.LowerASCII(plain)
		if waitIndex(plain, "not replayed") >= 0 {
			return true
		}
		const said = "replayed "
		for at := 0; ; {
			i := waitIndex(plain[at:], said)
			if i < 0 {
				break
			}
			at += i + len(said)
			if at < len(plain) && plain[at] >= '0' && plain[at] <= '9' {
				return true
			}
		}
	}
	return false
}

func waitMarkSkipMarks(s string) string {
	for len(s) > 0 && (s[0] == '*' || s[0] == '_' || s[0] == '`') {
		s = s[1:]
	}
	return s
}

// waitMarkReplayed rewrites each line of data whose number (from 1) is in lines to its own indent followed
// by `derivations: replayed <n>`. Every line is written back with one line end.
func waitMarkReplayed(data []byte, lines []int, n int) []byte {
	at := map[int]bool{}
	for _, l := range lines {
		at[l] = true
	}
	var out []byte
	for i, line := range waitMarkLines(data) {
		if at[i+1] {
			line = line[:waitMarkIndent(line)] + "derivations: replayed " + strconv.Itoa(n)
		}
		out = append(out, line...)
		out = append(out, '\n')
	}
	return out
}

// waitMarkSegments splits a record's body after its last line that, outside every fence, opens at the first
// column with `repair-complete:` or `seat-complete:`: head is every line through that one (the segments
// earlier writers closed), own is what this call closes. With no such line head is empty.
func waitMarkSegments(body []byte) (head, own []byte) {
	var fence record.Fence
	lines := waitMarkLines(body)
	last := 0
	for i, line := range lines {
		if !fence.Skip(line) && (waitHasPrefix(line, "repair-complete:") || waitHasPrefix(line, "seat-complete:")) {
			last = i + 1
		}
	}
	for i, line := range lines {
		if i < last {
			head = append(append(head, line...), '\n')
		} else {
			own = append(append(own, line...), '\n')
		}
	}
	return head, own
}

// waitMarkOwnRecord says whether a record's file name, without `.md`, closes with `-repair` or with
// `-repair-p<digits>`: a round's own repair record.
func waitMarkOwnRecord(name string) bool {
	const md = ".md"
	if waitHasSuffix(name, md) {
		name = name[:len(name)-len(md)]
	}
	if waitHasSuffix(name, "-repair") {
		return true
	}
	_, after, found := waitCutLast(name, "-repair-p")
	return found && after != "" && waitDigits(after)
}

// waitMarkWritten is the bytes a mark writes and their marker line: the body, then the line.
func waitMarkWritten(src []byte, keep bool, token, fields, tail string) (out []byte, line string) {
	body := seal.Body(src, keep)
	line = waitMarkLine(token, fields, seal.Sha(body), tail)
	out = append(append(append(out, body...), line...), '\n')
	return out, line
}

// waitMarkKinds is what a path's names make of a file, by which a mark chooses its checks and its row: a file whose
// seal rows are under a state directory, a remediator's part, a sprint's shard, a review shard, and last, one for each
// gate, a serial review and a serial validation.
func waitMarkKinds(path string) (k [6]bool) {
	k[0] = waitMarkState(path) != ""
	_, _, k[1] = waitPartWords(path)
	k[2] = waitMarkShardFile(path)
	_, k[3] = waitReviewGate(waitBaseName(waitDirName(path)))
	gate, serial := waitMarkSerialFile(path)
	k[4], k[5] = serial && gate == WaitGateCodeReview, serial && gate == WaitGateQA
	return k
}

// waitMarkSerialFile says whether path, by the text of its end alone, is a serial review file, and of which gate:
// docs/reviews/s<digits>/<idx>-code-review[-p<text>].md or <idx>-qa-validation[-p<text>].md. Any text after -p
// counts: whether a pass must be a number is the serial check's to say (it holds a validation to that, and no review), and a
// path passed over here is not checked.
func waitMarkSerialFile(path string) (gate string, ok bool) {
	dir := waitDirName(path)
	sprint, ok := mergePathReviewSprint(dir)
	if !ok || !waitHasSuffix(dir, "/"+mergePathReviews+"s"+sprint) {
		return "", false
	}
	const md = ".md"
	stem := waitBaseName(path)
	if !waitHasSuffix(stem, md) {
		return "", false
	}
	stem = stem[:len(stem)-len(md)]
	gates := [2]string{WaitGateCodeReview, WaitGateQA}
	for _, name := range gates {
		g, _ := mergeReviewGateOf(name)
		if end := "-" + g.Suffix; len(stem) > len(end) && waitHasSuffix(stem, end) {
			return name, true
		}
	}
	for _, name := range gates {
		g, _ := mergeReviewGateOf(name)
		if idx, _, found := waitCutLast(stem, "-"+g.Suffix+"-p"); found && idx != "" {
			return name, true
		}
	}
	return "", false
}

// waitMarkJudged says whether a path's names make a file one whose seal row, or whose check, hangs on every name of
// its path being the stored one. The serial kinds are left out: a serial file has no seal row, so a mark by another
// letter case of a directory above its docs/reviews/s<N> leaves nothing behind, and refusing it would refuse a right
// file. Another letter case of its own name, or of one of those three, hides what it is: that is waitMarkHidden's.
func waitMarkJudged(path string) bool {
	k := waitMarkKinds(path)
	return k[0] || k[1] || k[2] || k[3]
}

// waitMarkEndsLine is the one judge of a text that is written on a line and read back from it: whether the text
// holds a line end or another control character, or is not UTF-8. A tab alone ends no line. The mark asks it of its
// path and its fields, and the brief verbs of the paths and the shard key they write into a brief.
func waitMarkEndsLine(text string) bool { return base.ShownLine(text) != text }
