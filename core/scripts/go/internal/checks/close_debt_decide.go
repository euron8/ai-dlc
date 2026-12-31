package checks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// closeDebtSkew is how many seconds past this run a row's instant may lie before the row is called future.
const closeDebtSkew = 300

// closeDebtArgs reads the arguments of a report: one flag that takes a path, and --json. The path is "" when
// the flag was not given or was given an empty value.
func closeDebtArgs(args []string, flag string) (path string, asJSON, ok bool) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case flag:
			if i++; i == len(args) {
				return "", false, false
			}
			path = args[i]
		default:
			return "", false, false
		}
	}
	return path, asJSON, true
}

// closeDebtRec is one row of the register as the report reads it. An empty Entry, Clause or UTC is a row that
// names none: it is never the same entry, clause or instant as another row's.
type closeDebtRec struct {
	Entry, Clause, UTC, Verdict string
	Cues                        []string // what its prose still says is owed; not read on a row with Owed or a close
	Reason                      string
	Owed                        bool // it carries an owed object, with or without an id
	ID, What, ClosesWhen        string
	Closes                      []string // the ids it discharges
	Mistyped                    bool     // closes_owed is there and is no list
	Withdraws                   []string
	BadWithdraws                string // how a withdraws that is no list of strings reads; "" otherwise
}

// closeDebtTruthy reports whether a value says anything: null, false, zero and the empty string, list and
// object do not.
func closeDebtTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, err := strconv.ParseFloat(string(x), 64)
		return err != nil || f != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

// closeDebtShown is a value that is only ever printed: text as it is, nothing for null, JSON for the rest.
func closeDebtShown(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// closeDebtRead reads one row. ok is false when it is no object, or when a field the report would read holds
// a value of a type it cannot be read as: such a row is counted as malformed and nothing in it is believed.
func closeDebtRead(f map[string]any) (r closeDebtRec, ok bool) {
	if f == nil {
		return r, false
	}
	if v, is := f["owed"].(map[string]any); is {
		r.Owed = true
		if closeDebtTruthy(v["id"]) {
			if r.ID, ok = v["id"].(string); !ok {
				return r, false
			}
			if closeDebtTruthy(v["closes_when"]) {
				if r.ClosesWhen, ok = v["closes_when"].(string); !ok {
					return r, false
				}
			}
			r.What = closeDebtShown(v["what"])
		}
	}
	switch v := f["closes_owed"].(type) {
	case nil:
	case string:
		r.Closes, r.Mistyped = []string{v}, true
	case []any:
		for _, m := range v {
			switch id := m.(type) {
			case string:
				r.Closes = append(r.Closes, id)
			case []any, map[string]any:
				return r, false
			}
		}
	default:
		r.Mistyped = true
	}
	r.Verdict = closeDebtShown(f["verdict"])
	// text reads a field: null counts as absent unless needed says that this row cannot do without it.
	text := func(name string, needed bool) (string, bool) {
		v, there := f[name]
		if v == nil {
			return "", !there || !needed
		}
		s, is := v.(string)
		return s, is
	}
	if !r.Owed && !r.discharges() {
		if r.Reason, ok = text("reason", false); !ok {
			return r, false
		}
		r.Cues = closeDebtCues(r.Reason)
	}
	if r.Entry, ok = text("entry", r.ID != "" || len(r.Cues) > 0); !ok {
		return r, false
	}
	if r.UTC, ok = text("recorded_utc", r.ID != ""); !ok {
		return r, false
	}
	if r.ID != "" || r.Verdict == closeDebtContradicts {
		if r.Clause, ok = text("clause", false); !ok {
			return r, false
		}
	}
	if v, there := f["withdraws"]; there {
		list, is := v.([]any)
		for _, m := range list {
			s, text := m.(string)
			is = is && text
			r.Withdraws = append(r.Withdraws, s)
		}
		if !is {
			r.Withdraws, r.BadWithdraws = nil, closeDebtCut(closeDebtQuote(v), 60)
		}
	}
	return r, true
}

// discharges reports whether the row closes a debt it names.
func (r closeDebtRec) discharges() bool {
	for _, id := range r.Closes {
		if id != "" {
			return true
		}
	}
	return false
}

// closeDebtCut is the first n characters of s.
func closeDebtCut(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// closeDebtQuote writes a value on one line, its strings in single quotes.
func closeDebtQuote(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		quote := "'"
		if strings.Contains(x, "'") && !strings.Contains(x, `"`) {
			quote = `"`
		}
		var b strings.Builder
		for _, r := range x {
			switch {
			case r == '\\' || string(r) == quote:
				b.WriteString(`\` + string(r))
			case r == '\n':
				b.WriteString(`\n`)
			case r == '\r':
				b.WriteString(`\r`)
			case r == '\t':
				b.WriteString(`\t`)
			case r < 0x20 || r >= 0x7f && r <= 0xa0:
				fmt.Fprintf(&b, `\x%02x`, r)
			case r == 0x2028 || r == 0x2029:
				fmt.Fprintf(&b, `\u%04x`, r)
			default:
				b.WriteRune(r)
			}
		}
		return quote + b.String() + quote
	case []any:
		parts := make([]string, len(x))
		for i, m := range x {
			parts[i] = closeDebtQuote(m)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		parts := make([]string, 0, len(x))
		for k, m := range x {
			parts = append(parts, closeDebtQuote(k)+": "+closeDebtQuote(m))
		}
		sort.Strings(parts)
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

var closeDebtInstantForm = regexp.MustCompile(`^([0-9]{4})-(1[0-2]|0[1-9]|[1-9])-(3[01]|[12][0-9]|0[1-9]|[1-9]| [1-9])[Tt](2[0-3]|[01][0-9]|[0-9]):([0-5][0-9]|[0-9]):(6[01]|[0-5][0-9]|[0-9])[Zz]$`)

// closeDebtASCII is s with every decimal digit, of whatever script, written as the ASCII digit of its value.
func closeDebtASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		if d, ok := record.CloseCycleNumber(string(r)); ok {
			b.WriteString(d)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// closeDebtInstant is the epoch second a recorded_utc names; ok is false when it names none. A field may be
// written without its leading zero, and in the decimal digits of any script.
func closeDebtInstant(s string) (sec int64, ok bool) {
	m := closeDebtInstantForm.FindStringSubmatch(closeDebtASCII(s))
	if m == nil {
		return 0, false
	}
	var n [6]int
	for i := range n {
		n[i], _ = strconv.Atoi(strings.TrimPrefix(m[i+1], " "))
	}
	day := time.Date(n[0], time.Month(n[1]), n[2], 0, 0, 0, 0, time.UTC)
	if n[0] == 0 || day.Day() != n[2] {
		return 0, false
	}
	return day.Unix() + int64(n[3])*3600 + int64(n[4])*60 + int64(n[5]), true
}

const closeDebtContradicts = "contradicts-core"

// The report as data, and as the JSON document it prints.
type closeDebtReport struct {
	Open        []closeDebtOpen       `json:"open"`
	Undeclared  []closeDebtUndeclared `json:"undeclared"`
	Rows        int                   `json:"rows"`
	Malformed   int                   `json:"malformed"`
	Mistyped    int                   `json:"mistyped_closes_owed"`
	Unowed      []closeDebtRuling     `json:"contradicts_core_unowed"`
	Withdrawals []closeDebtWithdrawal `json:"unresolved_withdrawals,omitempty"`
	Future      []closeDebtFuture     `json:"future_recorded_utc,omitempty"`
}

type closeDebtOpen struct {
	ID         string `json:"id"`
	What       string `json:"what"`
	ClosesWhen string `json:"closes_when"`
	Entry      string `json:"entry"`
	Opened     string `json:"opened"`
}

type closeDebtUndeclared struct {
	Entry   string   `json:"entry"`
	UTC     string   `json:"recorded_utc"`
	Verdict string   `json:"verdict"`
	Cues    []string `json:"cues"`
}

type closeDebtRuling struct {
	Clause string `json:"clause"`
	Entry  string `json:"entry"`
}

type closeDebtWithdrawal struct {
	Entry string `json:"entry"`
	UTC   string `json:"recorded_utc"`
	Names string `json:"names"`
	Why   string `json:"why"`
}

type closeDebtFuture struct {
	Entry string `json:"entry"`
	UTC   string `json:"recorded_utc"`
}

// closeDebtCompute is the whole report over the register's rows; now is the run's epoch second.
func closeDebtCompute(rows []record.CloseRegisterRow, now int64) closeDebtReport {
	rep := closeDebtReport{Open: []closeDebtOpen{}, Undeclared: []closeDebtUndeclared{}, Unowed: []closeDebtRuling{}}
	var recs []closeDebtRec
	for _, row := range rows {
		r, ok := closeDebtRead(row.Fields)
		if !ok {
			rep.Malformed++
			continue
		}
		recs = append(recs, r)
		if r.Mistyped {
			rep.Mistyped++
		}
		if t, ok := closeDebtInstant(r.UTC); ok && t > now+closeDebtSkew {
			rep.Future = append(rep.Future, closeDebtFuture{r.Entry, r.UTC})
		}
	}
	rep.Rows = len(recs)
	ids, open := closeDebtJoin(recs)
	rep.Open = append(rep.Open, open...)
	rep.Unowed = append(rep.Unowed, closeDebtUnowed(recs)...)
	withdrawn, bad := closeDebtWithdrawn(recs)
	rep.Withdrawals = bad
	rep.Undeclared = append(rep.Undeclared, closeDebtProse(recs, ids, withdrawn)...)
	return rep
}

// closeDebtJoin is every declared id, longest first, and the declared debts no row closes, oldest first. The
// first row that declares an id speaks for it.
func closeDebtJoin(recs []closeDebtRec) (ids []string, open []closeDebtOpen) {
	declared, closed := map[string]bool{}, map[string]bool{}
	for _, r := range recs {
		for _, id := range r.Closes {
			closed[id] = true
		}
	}
	for _, r := range recs {
		if r.ID == "" || declared[r.ID] {
			continue
		}
		declared[r.ID] = true
		ids = append(ids, r.ID)
		if !closed[r.ID] {
			open = append(open, closeDebtOpen{r.ID, r.What, r.ClosesWhen, r.Entry, r.UTC})
		}
	}
	sort.SliceStable(open, func(i, j int) bool {
		if open[i].Opened != open[j].Opened {
			return open[i].Opened < open[j].Opened
		}
		return open[i].ID < open[j].ID
	})
	return closeDebtLongestFirst(ids), open
}

// closeDebtUnowed is every contradicts-core ruling, by clause and entry, with no debt declared under both.
func closeDebtUnowed(recs []closeDebtRec) []closeDebtRuling {
	done := map[closeDebtRuling]bool{}
	for _, r := range recs {
		if r.ID != "" && r.Clause != "" && r.Entry != "" {
			done[closeDebtRuling{r.Clause, r.Entry}] = true
		}
	}
	var out []closeDebtRuling
	for _, r := range recs {
		key := closeDebtRuling{r.Clause, r.Entry}
		if r.Verdict == closeDebtContradicts && !done[key] {
			done[key] = true
			out = append(out, key)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Clause != out[j].Clause {
			return out[i].Clause < out[j].Clause
		}
		return out[i].Entry < out[j].Entry
	})
	return out
}

// closeDebtWithdrawn is the records a later row on the same entry withdraws, and every withdrawal that names
// none: a value that is no list of strings, an instant no record on that entry carries, or an instant that is
// not before the withdrawing row's own.
func closeDebtWithdrawn(recs []closeDebtRec) (withdrawn map[closeDebtFuture]bool, bad []closeDebtWithdrawal) {
	there := map[closeDebtFuture]bool{}
	for _, r := range recs {
		if r.Entry != "" && r.UTC != "" {
			there[closeDebtFuture{r.Entry, r.UTC}] = true
		}
	}
	withdrawn = map[closeDebtFuture]bool{}
	for _, r := range recs {
		if r.BadWithdraws != "" {
			bad = append(bad, closeDebtWithdrawal{r.Entry, r.UTC, r.BadWithdraws, "not an array of recorded_utc strings"})
		}
		for _, t := range r.Withdraws {
			key := closeDebtFuture{r.Entry, t}
			switch {
			case !there[key]:
				bad = append(bad, closeDebtWithdrawal{r.Entry, r.UTC, t, "no record on this entry carries that recorded_utc"})
			case t >= r.UTC:
				bad = append(bad, closeDebtWithdrawal{r.Entry, r.UTC, t, "names a record at or after the withdrawing row's own instant"})
			default:
				withdrawn[key] = true
			}
		}
	}
	return withdrawn, bad
}

// closeDebtProse is the rows whose prose reads like an obligation nobody declared. A row with an owed object,
// a row that discharges a debt, a row whose entry declares a debt on any row, a withdrawn record, and a row
// that cites a declared id are not among them.
func closeDebtProse(recs []closeDebtRec, ids []string, withdrawn map[closeDebtFuture]bool) []closeDebtUndeclared {
	declares := map[string]bool{}
	for _, r := range recs {
		if r.ID != "" && r.Entry != "" {
			declares[r.Entry] = true
		}
	}
	var out []closeDebtUndeclared
	for _, r := range recs {
		if len(r.Cues) == 0 || declares[r.Entry] || withdrawn[closeDebtFuture{r.Entry, r.UTC}] || closeDebtCited(r.Reason, ids) {
			continue
		}
		out = append(out, closeDebtUndeclared{r.Entry, r.UTC, r.Verdict, r.Cues})
	}
	return out
}

// closeDebtJSON writes a report as one JSON document in ASCII, each level indented by indent.
func closeDebtJSON(v any, indent string) string {
	var raw bytes.Buffer
	enc := json.NewEncoder(&raw)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", indent)
	if enc.Encode(v) != nil {
		return ""
	}
	var b strings.Builder
	for _, r := range raw.String() {
		switch {
		case r < 0x7f:
			b.WriteRune(r)
		case r > 0xffff:
			r -= 0x10000
			fmt.Fprintf(&b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}

// closeDebtName is the last part of an entry's path.
func closeDebtName(entry string) string {
	return base.ShownName(entry[strings.LastIndex(entry, "/")+1:])
}

// closeDebtText is the report as a person reads it; path is the register as the caller named it.
func closeDebtText(rep closeDebtReport, path string) string {
	var b strings.Builder
	say := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	head := fmt.Sprintf("LAYER DEBT  register=%s  rows=%d", path, rep.Rows)
	if rep.Malformed > 0 {
		head += fmt.Sprintf("  MALFORMED=%d", rep.Malformed)
	}
	if len(rep.Future) > 0 {
		head += fmt.Sprintf("  FUTURE=%d", len(rep.Future))
	}
	if rep.Mistyped > 0 {
		head += fmt.Sprintf("  MISTYPED_CLOSES_OWED=%d (coerced to a list for this run; the schema says array — fix the row)", rep.Mistyped)
	}
	say("%s\n", head)
	if len(rep.Future) > 0 {
		say("FUTURE recorded_utc (%d) — later than this run by more than %ds; a later correct record sorts before it:", len(rep.Future), closeDebtSkew)
		for _, f := range rep.Future {
			say("  %-44s %s", closeDebtCut(closeDebtName(f.Entry), 44), f.UTC)
		}
		say("\n  Append a corrected row stamped from `date -u`; the register is append-only.\n")
	}
	if len(rep.Open) == 0 {
		say("OPEN (0) — no row declares an undischarged `owed` object.")
	} else {
		say("OPEN (%d) — declared by a row, closed by none:", len(rep.Open))
	}
	for _, d := range rep.Open {
		// The id is raw: a later row names it in closes_owed as it stands here.
		say("  %s  [%s]", d.ID, closeDebtName(d.Entry))
		say("      what: %s", base.ShownLine(d.What))
		if d.ClosesWhen != "" {
			by := "a prose condition nothing evaluates; re-read it by hand"
			if closeDebtNamesOwn(d.ID, d.ClosesWhen) {
				by = "the register join, when a later row names this id in closes_owed"
			}
			say("      closes when: %s", base.ShownLine(d.ClosesWhen))
			say("      closes by: %s", by)
		}
		say("      opened: %s", base.ShownLine(d.Opened))
	}
	say("")
	if len(rep.Undeclared) == 0 {
		say("UNDECLARED (0) — no row's prose reads like an undeclared obligation.")
	} else {
		say("UNDECLARED (%d) — reason prose reads like an obligation, entry declares no `owed`:", len(rep.Undeclared))
		for _, u := range rep.Undeclared {
			say("  %-44s %-16s cues: %s", closeDebtCut(closeDebtName(u.Entry), 44), base.ShownLine(u.Verdict), strings.Join(u.Cues, ","))
		}
		say("\n  These are the migration backlog: re-record each with an `owed` object so it can be")
		say("  enumerated and closed. A prose obligation is invisible to every reader but a grep.")
	}
	say("")
	if len(rep.Withdrawals) > 0 {
		say("WITHDRAWALS THAT RESOLVE TO NOTHING (%d) — honoured by no arm; the named row is still read:", len(rep.Withdrawals))
		for _, x := range rep.Withdrawals {
			say("  %-44s %s  withdraws %s — %s", closeDebtCut(closeDebtName(x.Entry), 44), base.ShownLine(x.UTC), base.ShownLine(x.Names), x.Why)
		}
		say("\n  `withdraws` names the `recorded_utc` of an EARLIER record on the SAME entry. Append a")
		say("  corrected row; the register is append-only, so the bad value cannot be edited away.\n")
	}
	if len(rep.Unowed) == 0 {
		say("CONTRADICTS-CORE WITHOUT AN `owed` (0) — every contradicts-core entry declares its debt.")
		return b.String()
	}
	say("CONTRADICTS-CORE WITHOUT AN `owed` (%d) — a ruling nothing will surface again:", len(rep.Unowed))
	for _, r := range rep.Unowed {
		say("  %-16s %s", base.ShownLine(r.Clause), base.ShownName(r.Entry))
	}
	say("%s", closeDebtRulingNote)
	return b.String()
}

const closeDebtRulingNote = "\n" +
	"  A `contradicts-core` verdict is the one judgement no detector can re-derive, and it is\n" +
	"  keyed on a subject_digest that expires the next time the entry or its hooked core file\n" +
	"  moves. After that the ruling is not overwritten — it is unaddressable, and no later row\n" +
	"  disagrees with it because later rows carry different digests. `owed` is the only handle\n" +
	"  in this register that survives a digest change, because the debt join never reads one.\n" +
	"  Declare an `owed` on the entry naming the migration, or — if the conflict was already\n" +
	"  resolved rather than deferred — record that resolution, so the ruling stops reading as\n" +
	"  live work nobody is doing."
