package round

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The brief of one dispatch: its Deliverable, shard and gate-plan lines and its closing mark command are
// written here, never typed by the lead.

// briefDispatchAsk is what one dispatch brief is rendered from. Fields are `k=v`, in the order given.
type briefDispatchAsk struct {
	Role, Step, Shard, Deliverable, MarkStep, Plan string
	Engine                                         string // record.EngineDir
	Fields                                         []string
}

// briefMarkCommand is the mark command of a brief, whose reader may stand in any tree.
func briefMarkCommand(engine, verb string, words ...string) string {
	return base.EngineCommand(engine, verb, words...)
}

// briefDispatched is the brief: its file's name in the out directory, and its text.
type briefDispatched struct{ Name, Text string }

// briefSpaceAt is the length of the separator that opens s: an ASCII blank or line break, or any other
// character a locale may count as white space, in its UTF-8 bytes; 0 for none. The answer is the same
// under every locale.
func briefSpaceAt(s string) int {
	if s == "" {
		return 0
	}
	switch c := s[0]; {
	case c == ' ' || c >= '\t' && c <= '\r':
		return 1
	case c == 0xC2 && len(s) >= 2 && (s[1] == 0x85 || s[1] == 0xA0):
		return 2
	case len(s) < 3:
		return 0
	case c == 0xE1 && s[1] == 0x9A && s[2] == 0x80:
		return 3
	case c == 0xE2 && s[1] == 0x80 && (s[2] >= 0x80 && s[2] <= 0x8A || s[2] == 0xA8 || s[2] == 0xA9 || s[2] == 0xAF):
		return 3
	case c == 0xE2 && s[1] == 0x81 && s[2] == 0x9F:
		return 3
	case c == 0xE3 && s[1] == 0x80 && s[2] == 0x80:
		return 3
	}
	return 0
}

// briefHasSpace: s holds a separator anywhere, or is not UTF-8 text, whose bytes a reader may judge one by
// one.
func briefHasSpace(s string) bool {
	if !utf8.ValidString(s) {
		return true
	}
	for i := range len(s) {
		if briefSpaceAt(s[i:]) > 0 {
			return true
		}
	}
	return false
}

// briefSpaceEnd is the length of the separator that closes s; 0 for none.
func briefSpaceEnd(s string) int {
	for n := 1; n <= 3 && n <= len(s); n++ {
		if briefSpaceAt(s[len(s)-n:]) == n {
			return n
		}
	}
	return 0
}

// briefFieldKeyBare is a field's key without the separators, `*`, `_` and backticks around it.
func briefFieldKeyBare(k string) string {
	mark := func(c byte) bool { return c == '*' || c == '_' || c == '`' }
	for k != "" {
		switch {
		case mark(k[0]):
			k = k[1:]
		case briefSpaceAt(k) > 0:
			k = k[briefSpaceAt(k):]
		case mark(k[len(k)-1]):
			k = k[:len(k)-1]
		case briefSpaceEnd(k) > 0:
			k = k[:len(k)-briefSpaceEnd(k)]
		default:
			return k
		}
	}
	return k
}

// briefSameWord: a reads as the lower-case ASCII word w once its ASCII capitals are lowered.
func briefSameWord(a, w string) bool {
	if len(a) != len(w) {
		return false
	}
	for i := 0; i < len(a); i++ {
		c := a[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != w[i] {
			return false
		}
	}
	return true
}

// briefFieldLine is the line one `k=v` writes.
func briefFieldLine(field string) (line string, no *briefNo) {
	eq := strings.IndexByte(field, '=')
	first := byte(0)
	if field != "" {
		first = field[0]
	}
	if eq < 1 || !(first == '_' || first >= 'a' && first <= 'z' || first >= 'A' && first <= 'Z') {
		return "", briefRefuse(BriefRefusedField, "--field wants k=v, got '%s'", base.ShownName(field))
	}
	key, value := field[:eq], field[eq+1:]
	if strings.ContainsAny(field, "\n\r") {
		return "", briefRefuse(BriefRefusedField, "--field takes one line; '%s' carries a line break", base.ShownName(key))
	}
	if strings.IndexByte(key, ':') >= 0 {
		return "", briefRefuse(BriefRefusedField, "--field key '%s' carries a colon; a key holds none, so the line it writes names only that key", base.ShownName(key))
	}
	bare := briefFieldKeyBare(key)
	if briefSameWord(bare, strings.TrimSuffix(record.BriefEngineKey, ":")) {
		return "", briefRefuse(BriefRefusedField, "--field '%s' writes the engine line, which the program writes itself", base.ShownName(key))
	}
	if briefSameWord(bare, "shard") || briefSameWord(bare, "deliverable") || briefSameWord(bare, "gate-plan") {
		return "", briefRefuse(BriefRefusedField, "--field '%s' writes a line only --shard, --deliverable or --plan writes; pass the value there", base.ShownName(key))
	}
	return key + ": " + value + "\n", nil
}

// briefShardWide says whether a shard value is `<i>/<N> <key>` or `cross/<K> <key>`: digits-only numbers,
// and a key that is not empty, neither opens nor closes with a separator, and holds no tab, line break,
// carriage return or two blanks in a row.
func briefShardWide(v string) bool {
	sp := strings.IndexByte(v, ' ')
	if sp < 0 {
		return false
	}
	h, r := v[:sp], v[sp+1:]
	var a, b string
	if rest, ok := strings.CutPrefix(h, "cross/"); ok {
		a, b = "0", rest
	} else if at := strings.IndexByte(h, '/'); at >= 0 {
		a, b = h[:at], h[at+1:]
	} else {
		return false
	}
	if !briefDigits(a) || !briefDigits(b) {
		return false
	}
	if r == "" || briefSpaceAt(r) > 0 || briefSpaceEnd(r) > 0 || strings.Contains(r, "  ") || strings.ContainsAny(r, "\t\n\r") {
		return false
	}
	return true
}

// briefShardMeta is every character a shell reads as syntax; a shard value that holds one never reaches a
// mark command line.
const briefShardMeta = "`*?[]$\\\"'|;&<>(){}#~!"

// briefCksum is the POSIX checksum of some bytes, in decimal.
func briefCksum(data []byte) string {
	sum, _ := waitCksum(data)
	return strconv.FormatUint(uint64(sum), 10)
}

// briefShardTag is the part of the brief's file name that tells two shards of one role and step apart.
func briefShardTag(shard, checked string, wide bool) string {
	if shard == "" {
		return ""
	}
	key := shard
	if sp := strings.IndexByte(shard, ' '); sp >= 0 {
		key = shard[sp+1:]
	}
	kind := ""
	tag := ""
	if wide || (!briefOnly(key, "_-") && briefShardWide(shard)) {
		kind = "wide"
	} else {
		tag = "-" + strings.NewReplacer("/", "-", " ", "-").Replace(checked)
		if strings.HasSuffix(tag, "-") {
			kind = "bare"
			if briefShardWide(shard) {
				kind = "wide"
			}
		}
	}
	if kind == "" {
		return tag
	}
	ck := briefCksum([]byte(shard))
	if kind == "bare" {
		return "-" + ck
	}
	h := shard
	if sp := strings.IndexByte(shard, ' '); sp >= 0 {
		h = shard[:sp]
	}
	head, rest := h, h
	if at := strings.IndexByte(h, '/'); at >= 0 {
		head, rest = h[:at], h[at+1:]
	}
	return "-" + head + "-" + rest + "-" + ck
}

// briefRepairPass is the pass of a serial repair record: a deliverable outside any shards directory whose
// name closes with `-repair-p<digits>.md`. "" for any other deliverable.
func briefRepairPass(deliverable string) string {
	d := "/" + deliverable
	if strings.Contains(d, "/shards/") || strings.Contains(d, "..") || strings.Contains(d, "\\") {
		return ""
	}
	at := strings.LastIndex(d, "-repair-p")
	stem, md := strings.CutSuffix(d, ".md")
	if at < 0 || !md || at+len("-repair-p") > len(stem) {
		return ""
	}
	if n := stem[at+len("-repair-p"):]; briefDigits(n) {
		return n
	}
	return ""
}

// briefReviewSha says whether the directory of a review shard closes, before any `-p<M>`, with a sha of 12
// lower-case hex digits. WaitReviewShardKey takes more as a review shard, which settles the mark word; a shard
// key that holds shell syntax is let through only beside a sha this reads.
func briefReviewSha(deliverable string) bool {
	dir := briefBase(strings.TrimSuffix(deliverable, "/"+briefBase(deliverable)))
	if at := strings.LastIndex(dir, "-p"); at >= 0 && briefDigits(dir[at+2:]) {
		dir = dir[:at]
	}
	sha := dir[strings.LastIndexByte(dir, '-')+1:]
	for i := 0; i < len(sha); i++ {
		if c := sha[i]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return len(sha) == 12
}

// briefDispatchDecide renders one dispatch brief, or says why it cannot be.
func briefDispatchDecide(a briefDispatchAsk) (briefDispatched, *briefNo) {
	fields := ""
	for _, f := range a.Fields {
		line, no := briefFieldLine(f)
		if no != nil {
			return briefDispatched{}, no
		}
		fields += line
	}
	switch {
	case a.Role == "":
		return briefDispatched{}, briefCannot("--role is required")
	case a.Step == "":
		return briefDispatched{}, briefCannot("--step is required")
	case a.MarkStep == "":
		return briefDispatched{}, briefCannot("--mark-step is required")
	case a.Deliverable == "":
		return briefDispatched{}, briefRefuse(BriefRefusedDeliverable, "--deliverable is empty: a brief with no deliverable would write no In-Flight row")
	}
	checked := a.Shard
	if inner, ok := strings.CutPrefix(a.Shard, "none ("); ok && strings.HasSuffix(inner, ")") {
		checked = "none " + inner[:len(inner)-1]
	}
	const class = "_./ -"
	if !briefOnly(a.Role+a.Step+a.MarkStep, class) {
		return briefDispatched{}, briefCannot("role, step and mark-step take letters, digits and _ . / - and blank only")
	}
	wide := !briefOnly(checked, class)
	if wide && !briefShardWide(a.Shard) {
		return briefDispatched{}, briefRefuse(BriefRefusedShard, "--shard takes letters, digits and _ . / - and blank, none (<word>), or <i>/<N> <key> or cross/<K> <key> (digits-only ordinals; a key with no tab, line break or double blank, not starting or ending with a blank)")
	}
	if waitMarkEndsLine(a.Shard) {
		return briefDispatched{}, briefRefuse(BriefRefusedShard, "--shard %s holds a control character, a line end or bytes that are not UTF-8, and the mark that closes the deliverable refuses such a field", base.ShownName(a.Shard))
	}
	if briefHasSpace(a.Deliverable) || strings.ContainsAny(a.Deliverable, "`|") {
		return briefDispatched{}, briefRefuse(BriefRefusedDeliverable, "--deliverable must be one path of UTF-8 text with no blank, backtick or pipe")
	}
	if waitMarkEndsLine(a.Deliverable) {
		return briefDispatched{}, briefRefuse(BriefRefusedDeliverable, "--deliverable %s holds a control character, and the mark that closes it refuses such a path", base.ShownName(a.Deliverable))
	}
	if got, ok := record.BriefDeliverable([]byte(record.BriefDeliverableKey + " " + a.Deliverable + "\n")); !ok || got != a.Deliverable {
		return briefDispatched{}, briefRefuse(BriefRefusedDeliverable, "--deliverable '%s' is not a path the dispatch guard reads (needs a / or a dotted extension)", base.ShownName(a.Deliverable))
	}
	if briefHasSpace(a.Plan) {
		return briefDispatched{}, briefCannot("--plan is one path of UTF-8 text with no blank")
	}
	if waitMarkEndsLine(a.Plan) {
		return briefDispatched{}, briefCannot("--plan %s holds a control character, and the line it is written on is read back", base.ShownName(a.Plan))
	}
	name := a.Role + "-" + a.Step + briefShardTag(a.Shard, checked, wide) + ".md"
	if strings.IndexByte(name, '/') >= 0 {
		return briefDispatched{}, briefCannot("the brief's file name '%s' would hold a slash; a role and a step that name the file hold none", base.ShownName(name))
	}
	word := a.Shard
	if word == "" || checked != a.Shard {
		word = "none"
	}
	pass := ""
	if a.Role == WaitRemediatorSeat {
		pass = briefRepairPass(a.Deliverable)
	}
	_, key, review := WaitReviewShardKey(a.Deliverable)
	if review {
		word = key
	}
	json := strings.HasSuffix(a.Deliverable, ".json") || strings.HasSuffix(a.Deliverable, ".jsonl")
	if wide && !json && pass == "" && !(review && briefReviewSha(a.Deliverable)) && strings.ContainsAny(a.Shard, briefShardMeta) {
		return briefDispatched{}, briefRefuse(BriefRefusedShard, "--shard '%s' carries a shell metacharacter (one of %s), which the mark command would carry; such a key is admitted only for a review shard deliverable whose directory names a sha of 12 lower-case hex digits", base.ShownName(a.Shard), strings.Join(strings.Split(briefShardMeta, ""), " "))
	}
	var b strings.Builder
	b.WriteString("# Brief: " + a.Role + ", " + a.Step)
	if a.Shard != "" {
		b.WriteString(", shard " + a.Shard)
	}
	b.WriteString("\n\n" + record.BriefDeliverableKey + " " + a.Deliverable + "\n")
	if a.Shard != "" {
		b.WriteString(record.BriefShardKey + " " + a.Shard + "\n")
	}
	if a.Plan != "" {
		b.WriteString(record.BriefGatePlanKey + " " + a.Plan + "\n")
	}
	b.WriteString(record.BriefEngineKey + " " + base.ShellWord(a.Engine) + "\n")
	b.WriteString(fields)
	switch {
	case json:
	case pass != "":
		b.WriteString("\nWhen the deliverable is written, run `" + briefMarkCommand(a.Engine, WaitMarkRepairVerb, a.Deliverable, pass) + "` as your last act.\n")
	default:
		b.WriteString("\nWhen the deliverable is written, run `" + briefMarkCommand(a.Engine, WaitMarkVerb, a.Deliverable, a.MarkStep, a.Role, word, WaitFindingsField+"<n>") + "` with <n> the number of findings in it (0 when none).\n")
	}
	text := b.String()
	if len(text) > record.BriefLimit {
		return briefDispatched{}, briefRefuse(BriefRefusedSize, "the brief is %d bytes, over the %d-byte Read ceiling; shorten the fields or the plan", len(text), record.BriefLimit)
	}
	return briefDispatched{Name: name, Text: text}, nil
}
