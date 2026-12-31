package hooks

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/round"
)

// agentMark is what a brief's mark commands say. A mark command closes a finished file; it is refused, after the
// work is done, when its last word is not findings=<n>.
type agentMark struct {
	Mark string // agentMarkRendered when every mark command in the brief is one the program takes; else ""
	File string // the seat file, when the brief holds exactly one command and it names one
	Seat string // the file's seat, when it lies in a party directory and its name has one
	// Sprint is the number in the party directory's name, "" for a file outside one.
	Sprint string

	Refused bool // a command the program will refuse
	Last    string
	Remedy  string
	Line    string
}

const agentMarkRendered = "rendered"

// agentMarkLineMost is the most bytes of a brief's line that a refusal prints.
const agentMarkLineMost = 400

var (
	agentMarkNewRE     = regexp.MustCompile(shcmdEntry + `[ \t\v\f\r]+` + strings.ReplaceAll(round.WaitMarkVerb, " ", `[ \t\v\f\r]+`) + `[ \t\v\f\r]`)
	agentMarkOldFlagRE = regexp.MustCompile(`[ \t\v\f\r]` + shcmdOldFlagMark + `[ \t\v\f\r]`)
	agentMarkOldNextRE = regexp.MustCompile(regexp.QuoteMeta(shcmdOldWait) + `[ \t\v\f\r]` + shcmdOldFlagMark + `[ \t\v\f\r]`)
	agentMarkRepairRE  = regexp.MustCompile(`^[ \t\v\f\r]*` + round.WaitMarkRepairFlag + `([ \t\v\f\r]|$)`)
	agentSentenceEndRE = regexp.MustCompile(`\. [A-Z]`)
	agentPairRE        = regexp.MustCompile(`^[A-Za-z_]+=`)
	agentPlaceholderRE = regexp.MustCompile(`<[^>]*>`)
	agentFindingsRE    = regexp.MustCompile(`^` + round.WaitFindingsField + `([0-9]+|<x>)$`)
	agentPartyTailRE   = regexp.MustCompile(`party-mode/s[0-9]+/[^ \t\v\f\r"']+`)
)

// agentMarkNext finds the first mark command in s, in the program's words or in the old script's: what follows it
// begins at after.
func agentMarkNext(s string) (after int, ok bool) {
	after = -1
	for from := 0; ; {
		at := agentMarkNewRE.FindStringIndex(s[from:])
		if at == nil {
			break
		}
		end := from + at[1] - 1
		if agentMarkRepairRE.MatchString(s[end:]) {
			from = end
			continue
		}
		after = end
		break
	}
	if i := strings.Index(s, shcmdOldWait); i >= 0 {
		i += len(shcmdOldWait)
		if at := agentMarkOldFlagRE.FindStringIndex(s[i:]); at != nil && (after < 0 || i+at[1]-1 < after) {
			after = i + at[1] - 1
		}
	}
	return after, after >= 0
}

// agentMarkUntil is t up to the word that carries the next mark command.
func agentMarkUntil(t string) string {
	end := -1
	for from := 0; from < len(t); {
		at := agentMarkNewRE.FindStringIndex(t[from:])
		if at == nil {
			break
		}
		if !agentMarkRepairRE.MatchString(t[from+at[1]-1:]) {
			end = from + at[0]
			break
		}
		from += at[1] - 1
	}
	if at := agentMarkOldNextRE.FindStringIndex(t); at != nil && (end < 0 || at[0] < end) {
		end = at[0]
	}
	if end < 0 {
		return t
	}
	for end > 0 && !base.IsSpaceC(t[end-1]) {
		end--
	}
	return t[:end]
}

// agentMarkScan reads every mark command in a brief. shard is the brief's own shard value: a period inside it ends
// no command.
func agentMarkScan(engine, text, shard string) (m agentMark) {
	found, good, file, whole := 0, 0, "", ""
	for _, line := range strings.Split(text, "\n") {
		for s := line; ; {
			after, ok := agentMarkNext(s)
			if !ok {
				break
			}
			found++
			s = s[after:]
			t := agentMarkUntil(s)
			t, dot := agentMarkCut(t, shard)
			f := agentSpaceFields(t)
			whole = t
			if len(f) < 2 {
				continue
			}
			file = f[0]
			last := f[len(f)-1]
			if agentPairRE.MatchString(last) && !strings.HasPrefix(last, round.WaitFindingsField) {
				return agentMark{Refused: true, Last: last, Line: agentCut(line, agentMarkLineMost),
					Remedy: base.EngineCommand(engine, round.WaitMarkVerb, append(f[:len(f)-1:len(f)-1], round.WaitFindingsField+"<n>")...)}
			}
			g := agentSpaceFields(agentPlaceholderRE.ReplaceAllString(t, "<x>"))
			if len(g) >= 5 && agentFindingsRE.MatchString(g[len(g)-1]) && !dot {
				good++
			}
		}
	}
	if good == 0 || good != found {
		return agentMark{}
	}
	m.Mark = agentMarkRendered
	if found > 1 {
		return m
	}
	if tails := agentPartyTailRE.FindAllString(whole, -1); tails != nil {
		file = tails[len(tails)-1]
	}
	if strings.Contains(file, "<") {
		return m // a placeholder names no file
	}
	m.File = file
	if n, name, ok := strings.Cut(round.JoinSeatTail(file), "/"); ok {
		m.Sprint = strings.TrimPrefix(n, "s")
		if _, seat, _, ok := round.JoinSeatParse(name); ok {
			m.Seat = seat
		}
	}
	return m
}

// agentSpaceFields cuts a text with no blank at either end at its runs of blanks.
func agentSpaceFields(t string) []string {
	return strings.FieldsFunc(t, func(r rune) bool { return r < 0x80 && base.IsSpaceC(byte(r)) })
}

// agentMarkCut ends a command where the brief's sentence goes on: at a backtick, at a period before a blank and a
// capital, or at a closing period. dot says that a closing period was taken off, which a teammate copies.
func agentMarkCut(t, shard string) (cut string, dot bool) {
	end := len(t)
	if i := strings.IndexByte(t, '`'); i >= 0 {
		end = i
	}
	masked := agentMarkMask(t, shard)
	if at := agentSentenceEndRE.FindStringIndex(masked); at != nil && at[0] < end {
		end = at[0]
	}
	if n := len(masked) - 1; n >= 0 && masked[n] == '.' && n < end {
		end = n
	}
	dot = len(t) > 0 && end == len(t)-1 && t[end] == '.'
	return base.TrimSpaceC(t[:end]), dot
}

// agentMarkMask is t with the brief's own shard value blanked out where the command carries it, word for word,
// from its fourth word on. A period that ends it stays.
func agentMarkMask(t, shard string) string {
	words := agentSpaceFields(shard)
	if len(words) == 0 {
		return t
	}
	space := func(i int) int {
		for i < len(t) && base.IsSpaceC(t[i]) {
			i++
		}
		return i
	}
	word := func(i int) int {
		for i < len(t) && !base.IsSpaceC(t[i]) {
			i++
		}
		return i
	}
	at := space(0)
	for k := 0; k < 3; k++ {
		w := word(at)
		next := space(w)
		if w == at || next == w {
			return t
		}
		at = next
	}
	end := at
	for k, want := range words {
		if k > 0 {
			next := space(end)
			if next == end {
				return t
			}
			end = next
		}
		w := word(end)
		if t[end:w] != want {
			return t
		}
		end = w
	}
	b := []byte(t)
	for i := at; i < end; i++ {
		if !base.IsSpaceC(b[i]) && (i < end-1 || b[i] != '.') {
			b[i] = '_'
		}
	}
	return string(b)
}

// agentPartySeat is the party seat file of the role that a prompt names, "" when it names none.
func agentPartySeat(role, text string) string {
	if role == "" || strings.Contains(role, "-") || !strings.Contains(text, "party-mode/s") {
		return ""
	}
	return regexp.MustCompile(`party-mode/s[0-9]+/[^/ \t\n\v\f\r"'` + "`" + `]+-` + role + `-([0-9]+|cross(-[0-9]+)?)\.md`).FindString(text)
}

var agentSeatShardRE = regexp.MustCompile(`^([0-9]+|cross)/[0-9]+ `)

// agentSeatJoins says whether the party join takes the seat's row: a mark whose file is a seat of this role and
// sprint, or, with no such file, a shard value of a part.
func agentSeatJoins(m agentMark, role, shard, sprint string) bool {
	if m.Sprint == "" {
		return agentSeatShardRE.MatchString(shard)
	}
	return m.Seat == role && (sprint == "" || m.Sprint == sprint)
}

// agentSerialRecordRE is the file name of a serial repair record, with its pass.
var agentSerialRecordRE = regexp.MustCompile(`^.*-repair-p([0-9]+)\.md$`)

// agentSerialSeal is the pass of the serial repair record that a remediator's brief closes with a seat's mark, ""
// when it closes none so.
func agentSerialSeal(role, shard string, m agentMark) string {
	if role != "remediator" || m.File == "" || shard != "" && !strings.HasPrefix(shard, "none") {
		return ""
	}
	p := "/" + m.File
	if strings.HasSuffix(p, "/..") || strings.Contains(p, "/../") || strings.ContainsAny(p, `\<`) || strings.Contains(p, "/shards/") {
		return ""
	}
	if g := agentSerialRecordRE.FindStringSubmatch(p[strings.LastIndexByte(p, '/')+1:]); g != nil {
		return g[1]
	}
	return ""
}
