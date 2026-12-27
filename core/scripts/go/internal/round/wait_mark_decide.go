package round

import (
	"strconv"

	"ai-dlc/internal/base"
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
	File     string
	Fields   string // the marker's words between the token and sha=, joined by one space
	Tail     string // "" or findings=<n>
	Findings int    // with Tail
	Token    string
}

// waitMarkParse reads the words after the verb. why is "" for a mark that can be asked.
func waitMarkParse(args []string) (m waitMarkWords, why string) {
	if len(args) > 0 && args[0] == WaitMarkRepairFlag {
		m.Repair = true
		args = args[1:]
	}
	if len(args) == 0 || args[0] == "" {
		return m, "needs the file to mark."
	}
	m.File = args[0]
	words := args[1:]
	for _, word := range words {
		if word == "" || waitIndex(word, "\r") >= 0 || waitIndex(word, "\n") >= 0 {
			return m, "a marker field is empty or carries a line break."
		}
		if !waitPlain([]byte(word)) {
			return m, "a marker field is no text: it holds a NUL byte or bytes that are not UTF-8."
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
		return m, "takes <file> <step> <seat> <shard>... " + WaitFindingsField + "<n>."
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
// file whose seal rows are under a state directory, a remediator's part, a sprint's shard, a review shard. The
// checks a mark makes, and the row it writes, are chosen from the spelled path.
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

// waitMarkFence follows the fences of a text line by line. A fence opens on three or more backticks with no
// backtick after them, or three or more tildes, after blanks; it closes on at least as many of the same
// character with nothing but blanks after them.
type waitMarkFence struct {
	char byte
	run  int
}

func (f *waitMarkFence) open() bool { return f.char != 0 }

func (f *waitMarkFence) line(line string) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return
	}
	c, start := line[i], i
	for i < len(line) && line[i] == c {
		i++
	}
	run, rest := i-start, line[i:]
	if run < 3 {
		return
	}
	if !f.open() {
		if c == '`' && waitIndex(rest, "`") >= 0 {
			return
		}
		f.char, f.run = c, run
		return
	}
	if c != f.char || run < f.run {
		return
	}
	for j := 0; j < len(rest); j++ {
		if rest[j] != ' ' && rest[j] != '\t' && rest[j] != '\r' {
			return
		}
	}
	f.char, f.run = 0, 0
}

// waitMarkSegments splits a record's body after its last line that, outside every fence, opens at the first
// column with `repair-complete:` or `seat-complete:`: head is every line through that one (the segments
// earlier writers closed), own is what this call closes. With no such line head is empty.
func waitMarkSegments(body []byte) (head, own []byte) {
	var fence waitMarkFence
	lines := waitMarkLines(body)
	last := 0
	for i, line := range lines {
		fence.line(line)
		if !fence.open() && (waitHasPrefix(line, "repair-complete:") || waitHasPrefix(line, "seat-complete:")) {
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
// seal rows are under a state directory, a remediator's part, a sprint's shard, a review shard.
func waitMarkKinds(path string) (k [4]bool) {
	k[0] = waitMarkState(path) != ""
	_, _, k[1] = waitPartWords(path)
	k[2] = waitMarkShardFile(path)
	_, k[3] = waitReviewGate(waitBaseName(waitDirName(path)))
	return k
}

// waitMarkJudged says whether a path's names make a file one that a mark checks or gives a row.
func waitMarkJudged(path string) bool { return waitMarkKinds(path) != [4]bool{} }
