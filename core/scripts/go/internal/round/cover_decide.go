package round

import (
	"slices"
	"strconv"
	"strings"
)

// The cover record of a party round on the files axis: the story file names of the sprint as the round starts,
// one a line, sorted. It is written by `round brief party` and by the first unsharded seat's `round mark`, and
// gate row 20a judges the round's coverage over it.

// coverFileName is the record's name in the sprint's seat directory, for a step word.
func coverFileName(word string) string { return word + "-cover.md" }

// coverNameBad says why a story file name cannot stand in a cover record, "" for one that can. The writers and the
// reader hold a name to this one rule, so that no writer writes a record the reader calls malformed.
func coverNameBad(name string) string {
	switch {
	case name == "":
		return "an empty name"
	case strings.ContainsAny(name, "/\t\r\n"):
		return "a name that holds a slash, a tab or a line end"
	case !strings.HasSuffix(name, ".md"):
		return "a name that does not end in .md"
	}
	return ""
}

// coverText is the record's bytes: the names sorted, each closed by a line end, nothing for none.
func coverText(names []string) []byte {
	sorted := slices.Clone(names)
	slices.Sort(sorted)
	if len(sorted) == 0 {
		return []byte{}
	}
	return []byte(strings.Join(sorted, "\n") + "\n")
}

// coverParse reads a record's names, or says why it is malformed.
func coverParse(data []byte) (names []string, why string) {
	if len(data) == 0 {
		return nil, ""
	}
	for i, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if bad := coverNameBad(l); bad != "" {
			return nil, "line " + strconv.Itoa(i+1) + " is " + bad
		}
		names = append(names, l)
	}
	return names, ""
}

// coverWithoutFolded leaves the folded stories out of names. Where that would leave none, every name is kept: a
// record that names no story is one no re-run can satisfy.
func coverWithoutFolded(names, folded []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(folded, n) {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return names
	}
	return out
}

// coverRowStory is the story file a part's spawn row names, "" for none. A row's shard is `<ordinal>/<K> <name>`.
func coverRowStory(shard string) string {
	_, name, ok := strings.Cut(shard, " ")
	if !ok || owedShardCount(shard) == "" || !strings.HasSuffix(name, ".md") {
		return ""
	}
	return name
}

// coverJudge judges a round's coverage of the recorded stories, per seat: the reasons it fails, and what it only
// notes. A recorded story no seat covers fails the round only where the sprint still holds it; a story covered but
// not recorded, and a story recorded that the sprint no longer holds, are notes. Where the story files were not
// read nothing fails.
func coverJudge(r owedRound, recorded []string) (refusals []string, note string) {
	prefix := "the party round '" + r.Step.Word + "': "
	refuse := func(why string) { refusals = append(refusals, prefix+why) }
	var covered []string // by any seat
	missed := map[string][]string{}
	sharded := len(r.Parts) > 0
	if sharded {
		by := map[string][]string{}
		unnamed := map[string]bool{}
		for _, n := range r.Parts {
			_, seat, ord, _ := JoinSeatParse(n)
			if ord == "cross" {
				continue
			}
			story := coverRowStory(r.Rows[n])
			if story == "" {
				unnamed[seat] = true
				if !r.Unread {
					refuse("part seat file " + n + ": the spawn ledger holds no row naming the story it covers; the dispatch guard writes the row for a role-bound spawn — re-dispatch that seat from its brief")
				}
				continue
			}
			by[seat] = append(by[seat], story)
			covered = append(covered, story)
		}
		for _, seat := range r.Step.Seats {
			// A seat with a part that names no story is refused above: that part may hold what seems missed.
			if unnamed[seat] {
				continue
			}
			for _, s := range recorded {
				if !slices.Contains(by[seat], s) {
					missed[s] = append(missed[s], seat)
				}
			}
		}
	} else if _, name, ok := strings.Cut(owedNamed(r), " "); ok {
		// Every seat of an unsharded round closes under one story; with none stating one the seat findings refuse.
		covered = []string{name}
		for _, s := range recorded {
			if s != name {
				missed[s] = r.Step.Seats
			}
		}
	}
	var unread []string
	for _, s := range recorded {
		seats := missed[s]
		switch {
		case len(seats) == 0:
		case r.Unread:
			unread = append(unread, s)
		case !slices.Contains(r.Stories, s):
		case sharded:
			refuse("story file " + s + ", which the cover record names, is covered by no part of seat(s) " + strings.Join(seats, " ") +
				": dispatch the missing part for every seat, or commit and delete the round's seat files and its round record and run it sharded over every story the record names")
		default:
			refuse("story file " + s + ", which the cover record names, is covered by no seat: an unsharded round over two or more stories is not sharded: commit and delete its seat files and round record, generate the briefs with round brief party and run it sharded")
		}
	}
	var say []string
	if extra := owedWithout(covered, recorded); len(extra) > 0 {
		say = append(say, "story file(s) a seat of the round covers that the cover record does not name: "+strings.Join(extra, " "))
	}
	if len(unread) > 0 {
		say = append(say, "story file(s) the cover record names that not every seat covers, not judged while the story files cannot be read: "+strings.Join(unread, " "))
	}
	if !r.Unread {
		if not := owedWithout(r.Stories, recorded); len(not) > 0 {
			say = append(say, "story file(s) no record of the round names: "+strings.Join(not, " "))
		}
		if gone := owedWithout(recorded, r.Stories); len(gone) > 0 {
			say = append(say, "story file(s) the records name that the sprint does not hold: "+strings.Join(gone, " "))
		}
	}
	return refusals, strings.Join(say, "; ")
}

// coverMarkRound is the round an unsharded party seat mark of a files-axis step opens: path is the marked file,
// `<tree>/<state directory>/party-mode/s<N>/<step word>-<seat>.md`, and fields are the marker's words, which name
// the same step word and seat. ok is false for every other mark.
func coverMarkRound(path, stateName, fields string) (r coverRound, tree string, ok bool) {
	dir := waitDirName(path)
	party := waitDirName(dir)
	state := waitDirName(party)
	sprint, s := strings.CutPrefix(waitBaseName(dir), "s")
	name := waitBaseName(path)
	words := waitWords(fields)
	if !s || !joinSeatDigits(sprint) || waitBaseName(party) != joinSeatParty || waitBaseName(state) != stateName || len(words) < 2 {
		return r, "", false
	}
	if _, _, _, sharded := JoinSeatParse(name); sharded {
		return r, "", false
	}
	for _, step := range OwedSteps() {
		if step.Axis == OwedFiles && words[0] == step.Word && slices.Contains(step.Seats, words[1]) && name == step.Word+"-"+words[1]+".md" {
			return coverRound{state: state, sprint: sprint, word: step.Word, seats: step.Seats}, waitDirName(state), true
		}
	}
	return r, "", false
}
