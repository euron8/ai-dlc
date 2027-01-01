package round

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// owedBriefed is one member of a party round as `round brief party` wrote it: the base name of its deliverable, and
// the shard line and the mark word of its brief.
type owedBriefed struct{ seat, name, shard, token string }

// plain is the member's file name with its ordinal as a bare number.
func (m owedBriefed) plain() string {
	step, seat, ord, _ := JoinSeatParse(m.name)
	return step + "-" + seat + "-" + ord + ".md"
}

// owedBriefedScene is a project whose party round of a step over k parts has its briefs written by BriefParty, over a
// map whose ordinals the map's own numbering gives.
func owedBriefedScene(t *testing.T, step string, k int) (*owedScene, []owedBriefed) {
	t.Helper()
	row, _ := owedStepNamed(step)
	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	tBriefCurrent(t, false)
	stories := record.OutputName + "/planning-artifacts/s7/stories"
	var names []string
	for i := 1; i <= k; i++ {
		names = append(names, fmt.Sprintf("s7-%d.md", i))
	}
	args := []string{"--sprint", "7", "--step", row.Word, "--seats", strings.Join(row.Seats, " "), "--map", "in/map.tsv",
		"--cited-paths", "in/cited.txt", "--out-dir", tBriefRounds("r1"), "--since", "E1", "--axis"}
	if row.Axis == OwedFiles {
		args = append(args, briefAxisFiles, "--subject-dir", stories)
	} else {
		args = append(args, briefAxisSubject)
	}
	list := ""
	for i, u := range mergeAdvSubjNumber(names) {
		if row.Axis == OwedFiles {
			s.story(u.Name)
			list += u.Ordinal + "\t" + u.Name + "\n"
		} else {
			list += fmt.Sprintf("%s\tdocs/prd.md\t%d\t%d\tprd ## Part %d\n", u.Ordinal, 10*i+1, 10*i+10, i+1)
		}
	}
	tWaitPut(t, s.w, "in/map.tsv", list)
	tWaitPut(t, s.w, "in/cited.txt", "SUFFIX a b\n")
	if r := BriefParty(s.w, args); r.Exit != 0 {
		t.Fatalf("brief party: exit %d: %s", r.Exit, s.c.Stderr())
	}
	out := filepath.Join(s.w.Root, tBriefRounds("r1"))
	var members []owedBriefed
	for _, l := range strings.Split(strings.TrimSuffix(tWaitRead(t, out+"/"+briefMembersFile), "\n"), "\n") {
		f := strings.Split(l, "\t")
		text := tWaitRead(t, out+"/"+filepath.Base(f[1]))
		_, shard, _ := strings.Cut(text, "\n"+record.BriefShardKey+" ")
		shard, _, _ = strings.Cut(shard, "\n")
		_, token, _ := strings.Cut(text, " "+f[2]+" "+row.Word+" "+f[0]+" ")
		token, _, _ = strings.Cut(token, " ")
		if shard == "" || token == "" {
			t.Fatalf("the brief of %s has no shard line or no mark command:\n%s", f[2], text)
		}
		members = append(members, owedBriefed{f[0], filepath.Base(f[2]), shard, token})
	}
	if want := len(row.Seats) * (k + 1); len(members) != want {
		t.Fatalf("%d members, want %d", len(members), want)
	}
	return s, members
}

// stand closes a member's seat file under one name and adds its spawn row under another.
func (s *owedScene) stand(m owedBriefed, file, row string) {
	s.t.Helper()
	word, _, _, _ := JoinSeatParse(m.name)
	s.seat(file, owedSeal(word, m.seat, m.token))
	s.row(m.seat, m.shard, row, 900)
}

// owedPart is the member of a seat with an ordinal.
func owedPart(t *testing.T, members []owedBriefed, seat, ord string) owedBriefed {
	t.Helper()
	i := slices.IndexFunc(members, func(m owedBriefed) bool {
		_, of, n, _ := JoinSeatParse(m.name)
		return of == seat && n == ord
	})
	if i < 0 {
		t.Fatalf("no part %s of seat %s", ord, seat)
	}
	return members[i]
}

const owedReview = "sprint-review.md"

// A round of twelve parts is read under the names its briefs gave, and a missing part is named as they name it.
func TestSeatsOwedAsTheBriefNamesThem(t *testing.T) {
	s, members := owedBriefedScene(t, owedReview, 12)
	for _, m := range members {
		s.stand(m, m.name, m.name)
	}
	seven := owedPart(t, members, "pm", "7")
	if seven.name == seven.plain() {
		t.Fatalf("the round's briefs name %s, so its ordinals have no leading zero and this test shows nothing", seven.name)
	}
	const all = "PASS every owed seat file of sprint 7 is there and finished: 'sprint-review' 65 seat file(s)"
	s.want("every file as its brief names it", owedReview, 0, "", all)

	s.unseat(seven.name)
	s.want("the seventh part is missing", owedReview, 1, "", "seat file "+seven.name+" is missing from ")
	s.seat(seven.name, "## Findings\n")
	s.want("the seventh part is not finished", owedReview, 1, "", "seat file "+seven.name+" is not finished")
	s.stand(seven, seven.name, seven.name)

	// Another number of leading zeros is the same part.
	one := owedPart(t, members, "pm", "1")
	longer := strings.TrimSuffix(one.name, one.token+".md") + "0" + one.token + ".md"
	s.unseat(one.name)
	s.stand(one, longer, longer)
	s.want("one zero more", owedReview, 0, "", all)

	// A part the round does not have, beside the twelve it has.
	last := owedPart(t, members, "pm", "12")
	head := strings.TrimSuffix(last.name, last.token+".md")
	for _, ord := range []string{"13", strings.Repeat("0", len(last.token))} {
		s.seat(head+ord+".md", owedSeal("sprint-review", "pm", ord))
		s.want("part "+ord, owedReview, 1, "", "seat file "+head+ord+".md names a part that a round of 12 part(s) does not have")
		s.unseat(head + ord + ".md")
	}

	// A numbered cross file is no second cross file and does not stand for it.
	cross := owedPart(t, members, "pm", "cross")
	s.seat(head+"cross-1.md", owedSeal("sprint-review", "pm", "cross"))
	s.want("a numbered cross file beside the cross file", owedReview, 0, "", all)
	s.unseat(cross.name)
	s.want("a numbered cross file alone", owedReview, 1, "", "seat file "+cross.name+" is missing from ")
}

// The same on the axis whose number of parts the records alone give.
func TestSeatsOwedSubjectAsTheBriefNamesThem(t *testing.T) {
	s, members := owedBriefedScene(t, "requirements.md", 12)
	for _, m := range members {
		s.stand(m, m.name, m.name)
	}
	s.want("every file as its brief names it", "requirements.md", 0, "", "'requirements' 52 seat file(s)")
	seven := owedPart(t, members, "dev", "7")
	s.unseat(seven.name)
	s.want("the seventh part is missing", "requirements.md", 1, "", "seat file "+seven.name+" is missing from ")
}

// A round of twelve parts that stands with bare ordinals passes too. Each part may have its own spelling, but not two.
func TestSeatsOwedOnePartOneFile(t *testing.T) {
	s, members := owedBriefedScene(t, owedReview, 12)
	for _, m := range members {
		s.stand(m, m.plain(), m.plain())
	}
	s.want("bare ordinals", owedReview, 0, "", "'sprint-review' 65 seat file(s)")

	// pm's seventh part as the brief names it, beside its other parts and qa's seventh with bare ordinals.
	seven := owedPart(t, members, "pm", "7")
	s.unseat(seven.plain())
	s.stand(seven, seven.name, seven.name)
	s.want("parts in both spellings", owedReview, 0, "", "'sprint-review' 65 seat file(s)")

	two := func(label string, twice ...owedBriefed) {
		t.Helper()
		res := SeatsOwed(s.w, []string{"--sprint", "7", "--step", owedReview})
		if res.Exit != 1 || len(res.Findings) != len(twice) {
			t.Fatalf("%s: exit %d, findings %v, want exit 1 and %d", label, res.Exit, res.Findings, len(twice))
		}
		for _, m := range twice {
			if !slices.ContainsFunc(res.Findings, func(f base.Finding) bool {
				return strings.Contains(f.Text, m.name) && strings.Contains(f.Text, m.plain()) &&
					strings.Contains(f.Text, "one seat file stands for one part: commit the findings into one of them, delete the other, and `round mark` the kept file")
			}) {
				t.Errorf("%s: no finding names %s, %s and what to do: %v", label, m.name, m.plain(), res.Findings)
			}
		}
	}
	s.stand(seven, seven.plain(), seven.plain())
	two("one part twice", seven)
	three := owedPart(t, members, "qa", "3")
	s.stand(three, three.name, three.name)
	two("two parts twice", seven, three)
}

// A round of under ten parts has bare ordinals in its briefs, and a missing part is named so.
func TestSeatsOwedNineParts(t *testing.T) {
	s, members := owedBriefedScene(t, owedReview, 9)
	for _, m := range members {
		s.stand(m, m.name, m.name)
	}
	s.want("all there", owedReview, 0, "", "'sprint-review' 50 seat file(s)")
	seven := owedPart(t, members, "pm", "7")
	if seven.name != seven.plain() {
		t.Fatalf("the briefs of nine parts name %s", seven.name)
	}
	s.unseat(seven.name)
	s.want("the seventh part is missing", owedReview, 1, "", "seat file "+seven.name+" is missing from ")
}

// The ordinal of a missing part has as many digits as the number of parts, at a hundred too.
func TestSeatsOwedHundredParts(t *testing.T) {
	row, _ := owedStepNamed(owedReview)
	_, refusals, _ := owedSeatsJudge(owedRound{Step: row, Dir: "d", Parts: []string{"sprint-review-pm-cross.md"}, Stories: make([]string, 100)})
	name := "sprint-review-qa-" + mergeAdvSubjNumber(make([]string, 100))[6].Ordinal + ".md"
	if !slices.Contains(refusals, "the party round 'sprint-review': seat file "+name+" is missing from d") {
		t.Errorf("no finding says %s is missing, in %d", name, len(refusals))
	}
}

// A spawn row names its seat file by the one name: a row with the ordinal spelled otherwise covers nothing.
func TestSeatsOwedRowOfAnotherSpelling(t *testing.T) {
	s, members := owedBriefedScene(t, owedReview, 12)
	for _, m := range members {
		s.stand(m, m.name, m.plain())
	}
	s.want("rows with bare ordinals", owedReview, 1, "", "the party round 'sprint-review': ", "seat file sprint-review-")
	s.silent("rows with bare ordinals", owedReview, "PASS")
}
