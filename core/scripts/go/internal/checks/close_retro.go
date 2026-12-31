package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// closeRetroDocName and closeRetroTranscriptName are the two files of a sprint's retro, the first from the
// project root, the second from the state directory.
func closeRetroDocName(sprint string) string { return "docs" + "/retro/s" + sprint + "/retro.md" }

func closeRetroTranscriptName(sprint string) string {
	return "party-mode-transcripts/s" + sprint + "/retro.md"
}

// CloseRetroEvidence is `check retro-evidence <branch> <sprint>`: the retro's party-mode transcript is
// committed on the branch, the retro document cites it by a sha that holds it as it is now, and it stands
// above the floor. Exit 1 has one finding a failure; exit 2 is a wrong argument, a file that is there and
// cannot be read as text, or a git that cannot run here. It never answers SKIP.
func CloseRetroEvidence(w base.World, args []string) base.Result {
	if len(args) != 2 {
		return base.Usage(w, CloseRetroEvidenceVerb)
	}
	branch, sprint := args[0], args[1]
	if !closeRetroSprintOK(sprint) {
		fmt.Fprintf(w.Stderr, "%s: the sprint must be a positive whole number (got: %s)\n", CloseRetroEvidenceVerb, base.ShownName(sprint))
		return base.Usage(w, CloseRetroEvidenceVerb)
	}
	if _, err := base.OwnGitDir(w, w.Root); err != nil {
		return base.Refuse(w, "%s: %v", CloseRetroEvidenceVerb, err)
	}
	g := &closeRetroGit{w: w}
	refs := closeRetroRefs(branch)
	ref := ""
	for _, r := range refs {
		if _, ok, _ := g.run("rev-parse", "--verify", "--quiet", r); ok {
			ref = r
			break
		}
	}
	if ref == "" {
		if _, ok, why := g.run("rev-parse", "--git-dir"); !ok {
			return base.Refuse(w, "%s: git cannot answer in %s: %s", CloseRetroEvidenceVerb, base.ShownName(w.Root), why)
		}
		fmt.Fprintln(w.Stdout, closeRetroVerdict("FAIL"))
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: closeRetroBranchMissing, Path: branch,
			Text: "retro branch not found (looked for: [" + strings.Join(refs, ", ") + "]). It must exist locally or as a pushed origin/<branch>"}}}
	}

	f := closeRetroFacts{Sprint: sprint, Ref: ref, DocPath: closeRetroDocName(sprint),
		Path: record.OutputName + "/" + closeRetroTranscriptName(sprint)}
	doc, present, err := closeRetroRead(w, w.Root+"/"+f.DocPath)
	if err != nil {
		return base.Refuse(w, "%s: %s cannot be read: %v", CloseRetroEvidenceVerb, f.DocPath, err)
	}
	f.DocPresent = present
	f.CiteLine, f.CiteSha = closeRetroCitation(doc, f.Path)
	f.Text, _, err = closeRetroRead(w, record.OutputPath(w, closeRetroTranscriptName(sprint)))
	if err != nil {
		return base.Refuse(w, "%s: %s cannot be read: %v", CloseRetroEvidenceVerb, f.Path, err)
	}

	mb, _, _ := g.run("merge-base", ref, closeTrunk(w))
	f.MergeBase = strings.TrimSuffix(mb, "\n")
	listing, ok, why := g.run("ls-tree", ref, "--", f.Path)
	if !ok {
		return base.Refuse(w, "%s: git cannot list %s: %s", CloseRetroEvidenceVerb, base.ShownName(ref), why)
	}
	f.BranchBlob = closeRetroEntry(listing, f.Path)
	if f.CiteSha != "" {
		if f.CitedBlob, f.CitedErr = g.name(f.CiteSha, f.Path); f.CitedBlob != "" {
			if f.Cited, ok, why = g.run("cat-file", "-p", f.CitedBlob); !ok {
				return base.Refuse(w, "%s: git cannot read the transcript at the cited %s: %s", CloseRetroEvidenceVerb, f.CiteSha, why)
			}
		}
		f.HeadBlob, f.HeadErr = g.name("HEAD", f.Path)
	}
	if f.Blocks, err = closeRetroBlocks(w, g, f, doc); err != nil {
		return base.Refuse(w, "%s: %v", CloseRetroEvidenceVerb, err)
	}
	if g.err != nil {
		return base.Refuse(w, "%s: git could not be run: %v", CloseRetroEvidenceVerb, g.err)
	}

	size := closeRetroMeasure(f.Text)
	found := closeRetroJudge(f, size)
	for _, l := range closeRetroReport(f, size, len(found) > 0) {
		fmt.Fprintln(w.Stdout, l)
	}
	if len(found) > 0 {
		return base.Result{Exit: 1, Findings: found}
	}
	return base.Result{}
}

// closeRetroBlocks is each party-mode block of the document beside whether it cites what the document does. It is
// asked only for a citation that resolved: any other is a finding already.
func closeRetroBlocks(w base.World, g *closeRetroGit, f closeRetroFacts, doc string) ([]closeRetroBlock, error) {
	if !f.DocPresent {
		return nil, nil
	}
	s, err := prov.LoadSchema(w)
	if err != nil || f.CitedBlob == "" {
		return nil, err
	}
	text, _ := prov.Text([]byte(doc)) // read as UTF-8 already
	var out []closeRetroBlock
	for _, c := range prov.PartyCitations(s, text) {
		b := closeRetroBlock{PartyCitation: c}
		if sha := closeRetroBlockSha(c.Value, f.Path); sha != "" {
			if b.Same = sha == f.CiteSha; !b.Same {
				// The same commit written shorter or longer, or another that holds the same transcript.
				blob, _ := g.name(sha, f.Path)
				b.Same = blob == f.CitedBlob
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// closeRetroRead is a project file as text; present is false for a file that is not there. Anything else
// that keeps it from being read as UTF-8 text is an error.
func closeRetroRead(w base.World, p string) (text string, present bool, err error) {
	in, err := w.FS.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !in.IsRegular {
		return "", false, errors.New("not a plain file")
	}
	b, err := w.FS.ReadFile(p)
	if err != nil {
		return "", false, err
	}
	if !record.CloseTextValid(b) {
		return "", false, errors.New("not UTF-8 text")
	}
	return string(b), true, nil
}

// closeRetroGit runs git in the project root and keeps the first failure to run it at all.
type closeRetroGit struct {
	w   base.World
	err error
}

// run answers what git printed, whether it succeeded, and otherwise why not.
func (g *closeRetroGit) run(args ...string) (out string, ok bool, why string) {
	o := closeGit(g.w, g.w.Root, args...)
	if o.Err != nil {
		if g.err == nil {
			g.err = o.Err
		}
		return "", false, base.ShownName(o.Err.Error())
	}
	return string(o.Stdout), o.Exit == 0, base.ShownName(strings.TrimSuffix(string(o.Stderr), "\n")) // printed only, never matched
}

// name is the blob the commit rev holds at p; "" when it holds none, and why.
func (g *closeRetroGit) name(rev, p string) (blob, why string) {
	out, ok, why := g.run("rev-parse", "--verify", rev+":"+p)
	if !ok {
		return "", why
	}
	return strings.TrimSuffix(out, "\n"), ""
}
