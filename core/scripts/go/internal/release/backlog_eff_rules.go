package release

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
)

// The efficiency rules: E1 and E2 judge the close of a tagged entry, E3 and E3b its filing, E3c that it
// states no target number.

// backlogEffRule names the rule of each finding code.
var backlogEffRule = map[string]string{
	"SHAPE": "E2", "NO-SCRIPT": "E2", "NO-FIGURES": "E2",
	"F-RULING": "E3", "F-UNTAGGED": "E3",
	"F-BASELINE": "E3b", "F-STEP": "E3b", "F-MOVEMENT": "E3b",
	"F-TARGET": "E3c",
}

// backlogEffSay is what each code asks for.
var backlogEffSay = map[string]string{
	"NO-OUTCOME":        "a closed efficiency entry needs an 'Outcome measured:' line outside a fence, or, when the operator dropped it, the one line " + backlogDroppedForm,
	"DROPPED-CLAIMS":    "a dropped entry claims no result: it has no 'Verdict:' and no 'Removal' line",
	"NO-SPRINT":         "the outcome names no sprint (sNNN or 'sprint NNN'); with no sprint it says '" + backlogEffNoStepText + "' and where 'the cost lives in'",
	"SHAPE":             "the outcome needs the words token-equivalent, API and gap-inclusive, and a figure ('<n> h' or '$<n>') as the first number after each of lead and subagent",
	"NO-SCRIPT":         "the outcome names no tracked script that measured it: a path to one, or a directory and a script name under it",
	"NO-FIGURES":        "the outcome gives no before and after figure",
	"NO-TOKENS":         "the outcome gives no token figure ('<n>M tokens')",
	"NO-STEP-BOUND":     "the entry has no 'Step:' line naming a step",
	"NO-DIRECTION":      "the entry has no 'Verdict: <step> fell' or 'Verdict: <step> did not fall' line",
	"OFF-STEP":          "the verdict's group does not name the entry's own step, or names a bucket other than it",
	"STEP-AT-CLOSE":     "the step was not declared, as it is now, at the merge-base: it is declared before the close, not with it",
	"VERDICT-CONFLICT":  "the verdict says fell and the outcome says did not fall",
	"FELL-ROSE":         "the verdict says fell and the outcome's own figures do not fall",
	"NO-VALUE-CITATION": "the close needs a path:line \"phrase\" citation of a catch, and none names a line of a tracked file that states one",
	"VALUE-NULL":        "the cited line states no catch, or the phrase is on more than one line",
	"REMOVED-CAUGHT":    "the step is closed as removed and the outcome cites a catch, or a citation that cannot be checked",
	"REMOVAL-TABLE":     "the 'Removal catch search:' line must cite one row, naming this entry, of a table under " + backlogEffAnalysis + " with no catch in it, in a file with a 'Source:' line",
	"REMOVAL-PRESENT":   "the phrase named as removed is still in the tree",
	"REMOVAL-NOT-SEEN":  "a 'Removal absent: <path> \"<phrase>\"' line must name a phrase that a commit since the merge-base took out of that path",
	"F-RULING":          "an efficiency entry cites \"" + backlogEffRulingText + "\" in " + backlogEffRulingFile,
	"F-UNTAGGED":        "an entry citing " + backlogEffAnalysis + " carries an efficiency tag, says '" + backlogEffNoStepText + "', or gives a reason after 'Not an efficiency filing:'",
	"F-BASELINE":        "a new efficiency entry has a 'Baseline: s3NN' line",
	"F-STEP":            "a new efficiency entry has a 'Step:' line naming a step",
	"F-MOVEMENT":        "a new efficiency entry has an 'Expected movement:' line that says something",
	"F-TARGET":          "an efficiency goal states no target number",
}

// backlogEffReport collects findings, one for each entry and code.
type backlogEffReport struct {
	path string
	seen map[string]bool
	out  []base.Finding
}

func (p *backlogEffReport) add(e backlogEffEntry, code, detail string) {
	key := fmt.Sprintf("%d %s", e.Line, code)
	if p.seen[key] {
		return
	}
	p.seen[key] = true
	rule := backlogEffRule[code]
	if rule == "" {
		rule = "E1"
	}
	text := e.Label + " " + code + ": " + backlogEffSay[code]
	if detail != "" {
		text += " (" + detail + ")"
	}
	p.out = append(p.out, base.Finding{Rule: rule, Path: p.path, Line: e.Line, Text: text})
}

// backlogEffTreeRel is a file's path under the repository's top.
func backlogEffTreeRel(r *backlogRun, path string) (string, error) {
	if !strings.HasPrefix(path, r.L.Top+"/") {
		return "", fmt.Errorf("%s is not under the repository %s, so its base version cannot be read", path, r.L.Top)
	}
	return path[len(r.L.Top)+1:], nil
}

// backlogEffAt reads the entries a ledger held at the merge-base; tracked is false when it was not there.
func backlogEffAt(r *backlogRun, rel string) (entries []backlogEffEntry, tracked bool, err error) {
	ls := backlogGit(r.W, r.L.Top, "--literal-pathspecs", "ls-tree", "--name-only", "-z", r.MergeBase, "--", rel)
	if ls.Err != nil || ls.Exit != 0 {
		return nil, false, fmt.Errorf("the merge-base %s cannot be read for %s", r.MergeBase, rel)
	}
	if len(ls.Stdout) == 0 {
		return nil, false, nil
	}
	show := backlogGit(r.W, r.L.Top, "show", r.MergeBase+":"+rel)
	if show.Err != nil || show.Exit != 0 {
		return nil, false, fmt.Errorf("%s cannot be read at the merge-base %s", rel, r.MergeBase)
	}
	if !backlogText(show.Stdout) {
		return nil, false, fmt.Errorf("%s holds bytes that are not UTF-8 text at the merge-base %s", rel, r.MergeBase)
	}
	return backlogEffEntries(backlogParse(show.Stdout, r.L.Version)), true, nil
}

// backlogEffVocabularyOf reads the vocabulary from the step files on disk.
func backlogEffVocabularyOf(r *backlogRun) (backlogEffSteps, error) {
	rules, err := backlogEffStepTable(backlogEffStepRows)
	if err != nil {
		return backlogEffSteps{}, err
	}
	const skills = "core/skills"
	names, err := r.W.FS.ReadDir(filepath.Join(r.L.Top, skills))
	if err != nil {
		return backlogEffSteps{}, fmt.Errorf("the step files cannot be listed: %v", err)
	}
	var paths []string
	for _, n := range names {
		dir := skills + "/" + n + "/steps"
		if info, err := r.W.FS.Stat(filepath.Join(r.L.Top, dir)); err != nil || !info.IsDir {
			continue
		}
		files, err := r.W.FS.ReadDir(filepath.Join(r.L.Top, dir))
		if err != nil {
			return backlogEffSteps{}, fmt.Errorf("the step files of %s cannot be listed: %v", dir, err)
		}
		for _, f := range files {
			if info, err := r.W.FS.Stat(filepath.Join(r.L.Top, dir, f)); err == nil && info.IsRegular {
				paths = append(paths, dir+"/"+f)
			}
		}
	}
	return backlogEffVocabulary(rules, paths)
}

// backlogEffTreeOf answers for the run's tree. The tracked files are listed once, on first use.
func backlogEffTreeOf(r *backlogRun) backlogEffTree {
	var tracked map[string]bool
	return backlogEffTree{
		File: func(path string) ([]byte, backlogEffFile, error) {
			if tracked == nil {
				ls := backlogGit(r.W, r.L.Top, "ls-files", "-z")
				if ls.Err != nil || ls.Exit != 0 {
					return nil, backlogEffAbsent, errors.New("the tracked files cannot be listed")
				}
				tracked = map[string]bool{}
				for _, f := range strings.Split(string(ls.Stdout), "\x00") {
					tracked[f] = true
				}
			}
			full := r.L.Top + "/" + path
			info, err := r.W.FS.Stat(full)
			if err != nil || !info.IsRegular {
				return nil, backlogEffAbsent, nil
			}
			if !tracked[path] {
				return nil, backlogEffStray, nil
			}
			data, err := r.W.FS.ReadFile(full)
			if err != nil {
				return nil, backlogEffAbsent, fmt.Errorf("the cited file %s cannot be read: %v", path, err)
			}
			return data, backlogEffTracked, nil
		},
		Holds: func(phrase string) (bool, error) {
			not := ":(exclude)"
			out := backlogGit(r.W, r.L.Top, "grep", "-qF", "-e", phrase, "--", ".",
				not+backlogDocs+"/backlog"+backlogMD, not+backlogDocs+"/backlog.archive"+backlogMD, not+backlogEffAnalysis, not+"CHANGELOG"+backlogMD)
			if out.Err != nil || out.Exit > 1 {
				return false, fmt.Errorf("the tree cannot be searched for %q", phrase)
			}
			return out.Exit == 0, nil
		},
		Touched: func(path, phrase string) (bool, error) {
			out := backlogGit(r.W, r.L.Top, "-c", "log.follow=false", "--literal-pathspecs", "log", "-S"+phrase, "--oneline", "-1", r.MergeBase+"..HEAD", "--", path)
			if out.Err != nil || out.Exit != 0 { // a phrase that no commit touched is exit 0 and no line
				return false, fmt.Errorf("the history of %s cannot be read%s", path, base.GitSaid(out))
			}
			return len(out.Stdout) > 0, nil
		},
	}
}

// backlogEffJudge judges the close of one entry on each of its readings.
func backlogEffJudge(p *backlogEffReport, e backlogEffEntry, reads []backlogEffFields, v backlogEffSteps, c backlogEffChange, tree backlogEffTree) error {
	for _, f := range reads {
		bad, err := backlogEffClose(e.Label, f, v, c.Step, c.Removal, tree)
		if err != nil {
			return fmt.Errorf("the close of %s could not be judged: %v", e.Label, err)
		}
		if bad != nil {
			p.add(e, bad.Code, bad.Detail)
		}
	}
	return nil
}

var errBacklogEffNoBase = errors.New("no merge-base with the base ref: which entries this push adds or changes cannot be told, so no efficiency rule was judged")

// backlogEffRules judges the live ledger: the close of every tagged entry closed there; that every tagged
// entry cites the step-value ruling, and every entry citing an analysis is tagged or says why not; the
// baseline, step and expected movement of every tagged entry the push adds; and the absence of a target
// number in every tagged entry the push adds or whose expected movement it changes. It runs inside a
// receipt's own run too: it starts no receipt.
func backlogEffRules(r *backlogRun) backlogVerdict {
	fail := func(err error) backlogVerdict { return backlogVerdict{Err: err} }
	if r.MergeBase == "" {
		return fail(errBacklogEffNoBase)
	}
	rel, err := backlogEffTreeRel(r, r.L.Path)
	if err != nil {
		return fail(err)
	}
	now := backlogEffEntries(r.L.Doc)
	if len(now) == 0 && !BacklogDeclaredEmpty(r.L.Raw) {
		return fail(errBacklogNoEntries)
	}
	v, err := backlogEffVocabularyOf(r)
	if err != nil {
		return fail(err)
	}
	was, _, err := backlogEffAt(r, rel)
	if err != nil {
		return fail(err)
	}
	added, changed := backlogEffAdded(now, was), backlogEffChanges(now, was)
	tree := backlogEffTreeOf(r)
	p := &backlogEffReport{path: rel, seen: map[string]bool{}}
	tagged, closes, filed := 0, 0, 0
	for i, e := range now {
		reads := e.readings()
		if reads[0].Tagged {
			tagged++
			if added[i] {
				filed++
			}
		}
		for _, f := range reads {
			if !f.Tagged {
				if f.Analysis && !f.NoStep {
					p.add(e, "F-UNTAGGED", "")
				}
				continue
			}
			if !f.Ruling {
				p.add(e, "F-RULING", "")
			}
			if f.NoStep {
				continue
			}
			if added[i] {
				if !f.Baseline {
					p.add(e, "F-BASELINE", "")
				}
				if !v.has(f.Step) {
					p.add(e, "F-STEP", f.Step)
				}
				if !f.Movement {
					p.add(e, "F-MOVEMENT", "")
				}
			}
			if f.Target && (added[i] || changed[e.Label].Movement) {
				p.add(e, "F-TARGET", "")
			}
		}
		if reads[0].Landed && reads[0].Tagged {
			closes++
			if err := backlogEffJudge(p, e, reads, v, changed[e.Label], tree); err != nil {
				return fail(err)
			}
		}
	}
	return backlogVerdict{Findings: p.out, Notes: []string{fmt.Sprintf(
		"efficiency: %d entr(ies), %d tagged; %d close(s) judged, %d new filing(s) judged against merge-base %s; %d finding(s)",
		len(now), tagged, closes, filed, r.MergeBase, len(p.out))}}
}

// backlogEffCloses judges the efficiency closes among the entries the push adds to the archive at the given
// path: those there now and not in the archive at the merge-base. An entry the archive already held is
// history and is not judged. judged is how many closes were judged.
func backlogEffCloses(r *backlogRun, archive string) (verdict backlogVerdict, judged int) {
	fail := func(err error) (backlogVerdict, int) { return backlogVerdict{Err: err}, 0 }
	if r.MergeBase == "" {
		return fail(errBacklogEffNoBase)
	}
	rel, err := backlogEffTreeRel(r, archive)
	if err != nil {
		return fail(err)
	}
	was, tracked, err := backlogEffAt(r, rel)
	if err != nil {
		return fail(err)
	}
	note := func(entries, added int) string {
		return fmt.Sprintf("efficiency closes: %d archived entr(ies), %d added since merge-base %s, %d close(s) judged", entries, added, r.MergeBase, judged)
	}
	if _, err := r.W.FS.Lstat(archive); err != nil {
		if tracked {
			return fail(fmt.Errorf("the archive %s was there at the merge-base and cannot be found now: %v", rel, err))
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return fail(fmt.Errorf("the archive %s cannot be read: %v", rel, err))
		}
		return backlogVerdict{Notes: []string{note(0, 0)}}, 0
	}
	raw, err := r.W.FS.ReadFile(archive)
	if err != nil {
		return fail(fmt.Errorf("the archive %s cannot be read: %v", rel, err))
	}
	if !backlogText(raw) {
		return fail(fmt.Errorf("the archive %s holds bytes that are not UTF-8 text; nothing in it was judged", rel))
	}
	now := backlogEffEntries(backlogParse(raw, r.L.Version))
	if len(now) == 0 && len(was) > 0 {
		return fail(fmt.Errorf("the archive %s held %d entr(ies) at the merge-base and none is read now", rel, len(was)))
	}
	var fresh []backlogEffEntry
	for i, yes := range backlogEffAdded(now, was) {
		if yes {
			fresh = append(fresh, now[i])
		}
	}
	p := &backlogEffReport{path: rel, seen: map[string]bool{}}
	var closes []backlogEffEntry
	for _, e := range fresh {
		if f := backlogEffRead(e.Lines, nil); f.Landed && f.Tagged {
			closes = append(closes, e)
		}
	}
	if len(closes) == 0 {
		return backlogVerdict{Notes: []string{note(len(now), len(fresh))}}, 0
	}
	v, err := backlogEffVocabularyOf(r)
	if err != nil {
		return fail(err)
	}
	// An entry stamped and moved in one push had its fields in the live ledger at the merge-base.
	liveRel, err := backlogEffTreeRel(r, r.L.Path)
	if err != nil {
		return fail(err)
	}
	live, _, err := backlogEffAt(r, liveRel)
	if err != nil {
		return fail(err)
	}
	changed := backlogEffChanges(closes, append(live, was...))
	tree := backlogEffTreeOf(r)
	for _, e := range closes {
		if err := backlogEffJudge(p, e, e.readings(), v, changed[e.Label], tree); err != nil {
			return fail(err)
		}
		judged++
	}
	return backlogVerdict{Findings: p.out, Notes: []string{note(len(now), len(fresh))}}, judged
}
