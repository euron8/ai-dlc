package round

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/shard"
)

// mergeAdvMapped is a merge's place and its ordinal map, with the part of it the pass owes.
type mergeAdvMapped struct {
	mergeAdvMainArgs
	At       mergeAdvPlaceDir
	Phys     string // the sprint directory with no link in it
	Artifact string
	Pass     string // "" for an elicitation round
	PassN    int64
	Out      string // the pass file

	Rows     []string // the map, one row a line
	Ordinals []string // of every row
	Owed     []string // of the rows this pass owes
	From     string   // the pass file the owed set was derived from; "" for none
	Full     string   // with From: why every row is owed; "" for a narrowed set

	Stories string // files: the artifact's directory
	Units   []mergeAdvSubjUnit
	DocSHA  string                  // document
	Mapped  shard.PartSubjectMapped // subject
	Root    string                  // subject: the directory its files are listed from
	Stems   []mergeAdvSubjStem
	ShaList string // subject: the artifact_sha value, each pair after a blank

	PartSha, PartRun string // document and subject convergence passes: the two notarized lists
}

// mergeAdvMapPair stands between a stem and its hash in the lists a merge writes.
const mergeAdvMapPair = "@"

// Ordinal is the map's own spelling of an ordinal, "" for one the map does not have.
func (m mergeAdvMapped) Ordinal(digits string) string {
	n, err := strconv.Atoi(digits)
	if !convDigits(digits) || err != nil || n < 1 || n > len(m.Ordinals) {
		return ""
	}
	return m.Ordinals[n-1]
}

// What names the count of units in a refusal.
func (m mergeAdvMapped) What() string {
	switch m.Mode {
	case mergeAdvDeriveSubject:
		return "part count of the sprint " + m.Subject + " subject"
	case mergeAdvDeriveDocument:
		return "part count of " + m.Document
	}
	return "story count of " + m.Stories
}

// mergeAdvMapTake puts a map's rows in m.
func (m *mergeAdvMapped) mergeAdvMapTake(rows []string) {
	m.Rows = rows
	for _, r := range rows {
		o, _ := mergeAdvDeriveCells(r)
		m.Ordinals = append(m.Ordinals, o)
	}
	m.Owed = m.Ordinals
}

// mergeAdvMapPlace refuses a directory whose name is not the kind of merge that was asked for, and gives the
// pass file it is merged into.
func mergeAdvMapPlace(a mergeAdvMainArgs, at mergeAdvPlaceDir) (m mergeAdvMapped, refusal string) {
	m = mergeAdvMapped{mergeAdvMainArgs: a, At: at}
	if a.Elicitation {
		if at.Base != "requirements-elicitation" {
			return m, "an elicitation merge reads s<N>/shards/requirements-elicitation/, not " + at.Base + "; pass that directory, or drop --elicitation"
		}
		m.Artifact, m.Out = "requirements", at.SprintDir+"/requirements-elicitation"+".md"
	} else {
		if m.Artifact, m.Pass, refusal = mergeAdvPlaceName(at.Base); refusal != "" {
			return m, refusal
		}
		n, err := strconv.ParseInt(m.Pass, 10, 64)
		if err != nil {
			return m, "shard directory name " + at.Base + " carries no pass number that can be counted"
		}
		m.PassN, m.Out = n, at.SprintDir+"/"+m.Artifact+mergeAdvDeriveNeedle+m.Pass+".md"
	}
	m.Stories = at.SprintDir + "/" + m.Artifact
	if a.Mode != mergeAdvDeriveSubject && m.Artifact == "requirements" {
		return m, at.Base + " is the requirements subject's series; merge it with --subject <N>, never --document or files mode"
	}
	return m, ""
}

// mergeAdvMapSprint holds a subject merge to its directory.
func mergeAdvMapSprint(m mergeAdvMapped) string {
	if m.Mode != mergeAdvDeriveSubject {
		return ""
	}
	if m.Artifact != "requirements" {
		return "--subject merges s<N>/shards/requirements-p<M>/ or requirements-elicitation/, not " + m.At.Base
	}
	if _, name := mergeAdvPlaceSplit(m.At.SprintDir); name != "s"+m.Subject {
		return fmt.Sprintf("%s is not under s%s/; --subject %s names another sprint", m.At.ShardDir, m.Subject, m.Subject)
	}
	return ""
}

// mergeAdvMapNames is the stem and the path of every `file:` line of a subject manifest, wherever it stands.
func mergeAdvMapNames(manifest []byte) (files [][2]string) {
	for _, l := range mergeAdvLines(manifest) {
		rest := strings.Trim(l, " \t")
		if f := base.FieldsBlank(rest); len(f) < 3 || f[0] != "file:" {
			continue
		}
		var cut [2]string
		for i := range cut {
			rest = strings.TrimLeft(rest[strings.IndexAny(rest, " \t"):], " \t")
			cut[i] = rest
		}
		stem := cut[0][:strings.IndexAny(cut[0], " \t")]
		files = append(files, [2]string{stem, cut[1]})
	}
	return files
}

// mergeAdvMapShard is how a failure of a map, a digest or a group is refused: with the exit of the function
// that failed, and the command that shows it.
func mergeAdvMapShard(what string, err error) *mergeAdvMainStop {
	first, _, _ := strings.Cut(err.Error(), "\n")
	exit := 2
	var r *shard.PartDocRefusal
	if errors.As(err, &r) && r.Exit == 1 {
		exit = 1
	}
	stop := mergeAdvMainNo("%s exited %d: %s", what, exit, first)
	stop.Exit = exit
	return stop
}

// mergeAdvMapDigests is the part_sha and part_run values of a pass: a digest for each row of the map, in the
// map's order, and the runs of parts that hold one table, `-` for none.
func mergeAdvMapDigests(ordinals []string, d shard.PartDocDigests) (sha, run string, ok bool) {
	if len(d.Parts) != len(ordinals) {
		return "", "", false
	}
	for i, p := range d.Parts {
		if p.Ordinal != ordinals[i] {
			return "", "", false
		}
		sha += " " + p.Ordinal + "=" + p.SHA256
	}
	var runs []string
	for _, r := range d.Runs {
		runs = append(runs, strings.TrimPrefix(r, "run:"))
	}
	if run = strings.Join(runs, ";"); run == "" {
		run = "-"
	}
	return sha, run, true
}

// mergeAdvMapOwed is a derived set as the map spells its ordinals.
func mergeAdvMapOwed(m mergeAdvMapped, bare []string) (owed []string, ok bool) {
	for _, o := range bare {
		at := m.Ordinal(o)
		if at == "" {
			return nil, false
		}
		owed = append(owed, at)
	}
	return owed, true
}

// mergeAdvMapText is the rows of the map a pass owes, a line each.
func mergeAdvMapText(m mergeAdvMapped) string {
	in := map[string]bool{}
	for _, o := range m.Owed {
		in[o] = true
	}
	var b strings.Builder
	for i, r := range m.Rows {
		if at, name, ok := strings.Cut(r, "\t"); ok && m.Mode == mergeAdvDeriveFiles {
			r = at + "\t" + base.ShownName(name)
		}
		if in[m.Ordinals[i]] {
			b.WriteString(r + "\n")
		}
	}
	return b.String()
}

// mergeAdvMapHead says which pass an owed set was derived from.
func mergeAdvMapHead(m mergeAdvMapped) string {
	if m.From == "" {
		return ""
	}
	out := "# derived from " + m.From
	if m.Full != "" {
		out += " (full width: " + m.Full + ")"
	}
	return out
}

// mergeAdvMapEraName is the name the era of the pass's series is asked under: the sprint directory as the caller
// spelled it. An argument that holds a step to a parent directory is handed on whole, step and all, and is
// refused where the era is asked.
func mergeAdvMapEraName(m mergeAdvMapped) string {
	if mergeAdvDeriveParentStep(m.Dir) {
		return m.Dir
	}
	return m.At.SprintDir
}
