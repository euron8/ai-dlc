package round

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What a step's party round splits its subject by.
const (
	OwedFiles    = "files"    // the sprint's story files
	OwedDocument = "document" // the sections of one document
	OwedSubject  = "subject"  // the parts of the requirements subject
)

// The reasons the row of the gate may skip for.
const (
	OwedSkipNoParty     = "no-party-round"
	OwedSkipLightweight = "lightweight"
	OwedSkipFastTrack   = "fast-track"
	OwedSkipPreAdoption = "round-pre-adoption"
)

// owedToken is the rulebook's sentence that installs the row: a round finished before it was committed is not
// judged.
const owedToken = "expected seat files of a party round are derived by gate row 20a"

// owedSerial is the shard word of the one agent of a seat that walks a document or a subject whole.
const owedSerial = "none (serial-document)"

// owedMostParts bounds the shard count a record may state, so that no record makes the expected set unbounded.
const owedMostParts = 1000

// OwedStep is the party round one step file's gate owes.
type OwedStep struct {
	Step    string // the step file's name
	Word    string // what the seat files of its round are named by
	Seats   []string
	Axis    string
	Always  bool // owed at every intensity
	NoParty bool // the step runs a gate and no party round
}

// OwedSteps is one row for each step file that runs a planning, story or sprint-review gate. The retro gate is not
// here: its round's record is the retro transcript.
func OwedSteps() []OwedStep {
	step := func(name, word, axis string, seats ...string) OwedStep {
		return OwedStep{Step: name + ".md", Word: word, Axis: axis, Seats: seats}
	}
	coe := step("carry-over-evaluation", "coe", OwedDocument, "pm", "architect", "dev", "tea")
	coe.Always = true
	// Rule 8 keeps the story validation party round at every intensity, as it keeps the carry-over one.
	stories := step("stories-test-strategy", "stories", OwedFiles, "sm", "dev", "architect", "tea")
	stories.Always = true
	rows := []OwedStep{
		step("discovery", "discovery", OwedDocument, "pm", "architect", "ux", "cis"),
		step("research-requirements", "research-requirements", OwedDocument, "pm", "architect", "ux", "dev", "tea"),
		step("requirements", "requirements", OwedSubject, "architect", "dev", "pm", "tea"),
		step("architecture", "architecture", OwedDocument, "architect", "dev", "tea", "pm"),
		stories,
		coe,
		step("doc-repair-backfill", "doc-repair-backfill", OwedDocument, "pm", "architect", "dev"),
		step("sprint-review", "sprint-review", OwedFiles, "pm", "architect", "dev", "tea", "qa"),
	}
	for _, name := range []string{"codebase-inventory", "deep-codebase-analysis", "doc-reconciliation"} {
		rows = append(rows, OwedStep{Step: name + ".md", NoParty: true})
	}
	return rows
}

func owedStepNamed(name string) (OwedStep, bool) {
	for _, s := range OwedSteps() {
		if s.Step == name {
			return s, true
		}
	}
	return OwedStep{}, false
}

// FastTrackNone is the declared-no-impact predicate of steps/architecture.md, on the bytes of a sprint's impact
// file: some line names architecture_impact and every such line ends in `architecture_impact: none`. A text with a
// NUL does not hold.
func FastTrackNone(data []byte) bool {
	if strings.IndexByte(string(data), 0) >= 0 {
		return false
	}
	found := false
	for _, l := range strings.Split(string(data), "\n") {
		if !strings.Contains(l, "architecture_impact:") {
			continue
		}
		if !strings.HasSuffix(l, "architecture_impact: none") {
			return false
		}
		found = true
	}
	return found
}

// owedPresent is the names of a round's seat files among a seat directory's: unsharded `<word>-<seat>.md` and
// sharded `<word>-<seat>-<ordinal|cross>.md` of a seat of the step.
func owedPresent(s OwedStep, names []string) (whole, parts []string) {
	for _, n := range names {
		if step, seat, _, ok := JoinSeatParse(n); ok {
			if step == s.Word && slices.Contains(s.Seats, seat) {
				parts = append(parts, n)
			}
			continue
		}
		rest, is := strings.CutPrefix(n, s.Word+"-")
		if seat, md := strings.CutSuffix(rest, ".md"); is && md && slices.Contains(s.Seats, seat) {
			whole = append(whole, n)
		}
	}
	return whole, parts
}

// owedMarkShard is the shard words of a marker line: every word after the seat up to the first of key=, sha= and
// findings=.
func owedMarkShard(line string) string {
	words := base.FieldsBlank(line)
	var out []string
	for i := 3; i < len(words); i++ {
		if w := words[i]; strings.HasPrefix(w, "key=") || strings.HasPrefix(w, "sha=") || strings.HasPrefix(w, "findings=") {
			break
		}
		out = append(out, words[i])
	}
	return strings.Join(out, " ")
}

// owedShardCount is the count K of a shard word that opens `<ordinal>/<K>` or `cross/<K>`, "" for one that does not.
func owedShardCount(shard string) string {
	first, _, _ := strings.Cut(shard, " ")
	m := joinSeatShard.FindStringSubmatch(first)
	if m == nil {
		return ""
	}
	return joinSeatNumber(m[2])
}

// owedMark is what the closing line of a seat file says.
type owedMark struct {
	Finished         bool
	Step, Seat, Word string // Word is the shard words
}

func owedMarkOf(data []byte) owedMark {
	if !WaitSeatFinished(data) {
		return owedMark{}
	}
	line, ok := record.MergeMarkerLast(joinSeatText(data))
	if !ok {
		return owedMark{}
	}
	m, _ := record.MergeMarkerParse(line)
	return owedMark{Finished: true, Step: m.Step, Seat: m.Seat, Word: owedMarkShard(line)}
}

// owedRound is everything one round's seat files are judged from.
type owedRound struct {
	Step    OwedStep
	Dir     string              // the seat directory
	Whole   []string            // the unsharded seat files that are there
	Parts   []string            // the sharded ones
	Marks   map[string]owedMark // of every file of the two
	Stories []string            // the story files' names; on the files axis only
	Unread  bool                // the story files could not be read, so nothing is compared with them
	Rows    map[string]string   // the shard of the newest spawn row that names each file
}

// owedNamed is the shard word `1/1 <story file name>` that an unsharded round's closing lines record, "" when none
// records one. The first seat of the step that states one is taken.
func owedNamed(r owedRound) string {
	for _, seat := range r.Step.Seats {
		word := r.Marks[r.Step.Word+"-"+seat+".md"].Word
		if name, ok := strings.CutPrefix(word, "1/1 "); ok && strings.HasSuffix(name, ".md") {
			return word
		}
	}
	return ""
}

// owedStated is the number of parts a sharded round on the files axis states: the largest count over the closing lines
// and spawn rows together, 0 when none states one, so that parts dispatched later are owed by every seat.
func owedStated(r owedRound) int {
	set := map[string]bool{}
	for _, n := range r.Parts {
		for _, shard := range []string{r.Marks[n].Word, r.Rows[n]} {
			if c := owedShardCount(shard); c != "" {
				set[c] = true
			}
		}
	}
	counts := joinSeatSorted(set)
	if len(counts) == 0 {
		return 0
	}
	k, err := strconv.Atoi(counts[len(counts)-1])
	if err != nil || k > owedMostParts {
		return owedMostParts + 1
	}
	return k
}

// owedRecorded is the story files the records of a round name: an unsharded round's closing word, and the key of
// each part's spawn row.
func owedRecorded(r owedRound) []string {
	var out []string
	if _, name, ok := strings.Cut(owedNamed(r), " "); ok && len(r.Parts) == 0 {
		out = append(out, name)
	}
	for _, n := range r.Parts {
		if _, _, ord, _ := JoinSeatParse(n); ord != "cross" {
			if _, key, ok := strings.Cut(r.Rows[n], " "); ok {
				out = append(out, key)
			}
		}
	}
	return out
}

// owedNote names where the story files and the records of a round on the files axis part, "" when they do not or
// the records name no story. It decides nothing; it is the note of a round with no cover record.
func owedNote(r owedRound) string {
	named := owedRecorded(r)
	if len(named) == 0 || r.Unread {
		return ""
	}
	var say []string
	if not := owedWithout(r.Stories, named); len(not) > 0 {
		say = append(say, "story file(s) no record of the round names: "+strings.Join(not, " "))
	}
	if gone := owedWithout(named, r.Stories); len(gone) > 0 {
		say = append(say, "story file(s) the records name that the sprint does not hold: "+strings.Join(gone, " "))
	}
	return strings.Join(say, "; ")
}

// owedWithout is the names of a that b does not hold, each once.
func owedWithout(a, b []string) []string {
	var out []string
	for _, n := range a {
		if !slices.Contains(b, n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// owedCount is the shard count of a sharded round off the files axis: it is
// what the closing lines state, and with none stating one what the spawn rows state. why is set when no one count
// can be told, or a record states another.
func owedCount(r owedRound) (k int, why string) {
	stated := func(of func(name string) string) map[string]bool {
		set := map[string]bool{}
		for _, n := range r.Parts {
			if c := owedShardCount(of(n)); c != "" {
				set[c] = true
			}
		}
		return set
	}
	marks := stated(func(n string) string { return r.Marks[n].Word })
	rows := stated(func(n string) string { return r.Rows[n] })
	set := marks
	if len(set) == 0 {
		set = rows
	}
	counts := joinSeatSorted(set)
	switch {
	case len(counts) == 0:
		return 0, "no seat's closing line and no spawn-ledger row states the number of parts of the round (`<ordinal>/<K>` or `cross/<K>`), so which seat files it owes cannot be told"
	case len(counts) > 1:
		return 0, "the records of the round disagree on the number of parts: " + strings.Join(counts, " ")
	}
	k, err := strconv.Atoi(counts[0])
	if err != nil || k < 1 || k > owedMostParts {
		return 0, "the records of the round state " + counts[0] + " part(s), outside 1 to " + strconv.Itoa(owedMostParts)
	}
	return k, ""
}

// owedSeatsJudge judges one round's seat files against the set the step owes: how many files are owed, and every
// reason it fails.
func owedSeatsJudge(r owedRound) (owed int, refusals []string, note string) {
	refuse := func(why string) { refusals = append(refusals, "the party round '"+r.Step.Word+"': "+why) }
	if len(r.Whole) > 0 && len(r.Parts) > 0 {
		refuse("sharded and unsharded seat files are mixed (" + strings.Join(append(slices.Clone(r.Whole), r.Parts...), " ") + ") in " + r.Dir + "; commit and delete every seat file of the round, both shapes, and its round record, then run the round again; when it is sharded its briefs are generated again with `round brief party`")
		return 0, refusals, ""
	}
	type member struct{ name, seat, shard string }
	var want []member
	if r.Step.Axis == OwedFiles {
		note = owedNote(r)
	}
	if len(r.Parts) > 0 {
		// The files each part stands as, by its seat and its ordinal as a number: `-01.md` and `-1.md` are one part. A
		// cross file, and a name without `.md`, is known by its whole name alone.
		standing := map[string][]string{}
		partOf := func(name string) string {
			_, seat, ord, ok := JoinSeatParse(name)
			if !ok || ord == "cross" || !strings.HasSuffix(name, ".md") {
				return ""
			}
			return seat + "|" + ord
		}
		for _, n := range r.Parts {
			if part := partOf(n); part != "" {
				standing[part] = append(standing[part], n)
			}
		}
		for _, n := range r.Parts {
			if names := standing[partOf(n)]; len(names) > 1 && names[0] == n {
				_, seat, ord, _ := JoinSeatParse(n)
				refuse("seat files " + strings.Join(names, " and ") + " in " + r.Dir + " all stand for part " + ord + " of seat " + seat + "; one seat file stands for one part: commit the findings into one of them, delete the other, and `round mark` the kept file")
			}
		}
		var k int
		if r.Step.Axis == OwedFiles {
			// The sprint's count of story files is used only where no record of the round states one.
			if k = owedStated(r); k == 0 {
				k = len(r.Stories)
			}
			switch {
			case k < 2:
				refuse("the seat files are sharded and the round covers " + strconv.Itoa(k) + " story(ies): a round over fewer than two stories is not sharded")
				return 0, refusals, ""
			case k > owedMostParts:
				refuse("the records of the round state more than " + strconv.Itoa(owedMostParts) + " parts")
				return 0, refusals, ""
			}
		} else {
			var why string
			if k, why = owedCount(r); why != "" {
				refuse(why)
				return 0, refusals, ""
			}
		}
		for _, n := range r.Parts {
			if _, _, ord, _ := JoinSeatParse(n); ord != "cross" && (ord == "0" || joinSeatNumberLess(strconv.Itoa(k), ord)) {
				refuse("seat file " + n + " names a part that a round of " + strconv.Itoa(k) + " part(s) does not have")
			}
		}
		for _, seat := range r.Step.Seats {
			for i := 1; i <= k; i++ {
				// A part that stands is judged by its file's own name. A missing one is named as the round's brief names it:
				// the ordinal has as many digits as the number of parts.
				name := fmt.Sprintf("%s-%s-%0*d.md", r.Step.Word, seat, len(strconv.Itoa(k)), i)
				if names := standing[partOf(name)]; len(names) > 0 {
					name = names[0]
				}
				want = append(want, member{name, seat, ""})
			}
			want = append(want, member{r.Step.Word + "-" + seat + "-cross.md", seat, ""})
		}
	} else {
		shard := owedSerial
		if r.Step.Axis == OwedFiles {
			// Every seat closes under one recorded story name, which is not asked of the story files of today.
			if shard = owedNamed(r); shard == "" {
				shard = "1/1 <story file name>"
			}
		}
		for _, seat := range r.Step.Seats {
			want = append(want, member{r.Step.Word + "-" + seat + ".md", seat, shard})
		}
	}
	for _, m := range want {
		mark, there := r.Marks[m.name]
		switch {
		case !there:
			refuse("seat file " + m.name + " is missing from " + r.Dir)
		case !mark.Finished:
			refuse("seat file " + m.name + " is not finished: its last line is no `seat-complete:` line, or the line's sha= is not of the text above it")
		case mark.Step != r.Step.Word || mark.Seat != m.seat:
			refuse("seat file " + m.name + " is closed for step '" + mark.Step + "' seat '" + mark.Seat + "', not step '" + r.Step.Word + "' seat '" + m.seat + "'")
		case m.shard != "" && mark.Word != m.shard:
			refuse("seat file " + m.name + " is closed under the shard word '" + mark.Word + "'; an unsharded seat of this step closes under '" + m.shard + "'")
		}
	}
	return len(want), refusals, note
}
