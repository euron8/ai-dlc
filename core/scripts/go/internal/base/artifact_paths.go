package base

import (
	"errors"
	"fmt"
	"io/fs"
)

// PathsArtifactVerb answers one question about what artifact-path-grammar.md and the consumer's own
// artifact-paths file declare. The functions below are the one reader of both.
const PathsArtifactVerb = "paths artifact"

// Each function takes the tree to read (a directory; relative to w.Cwd when not absolute). Where a grammar
// is asked for, "" means the tree's own; a caller's own is given as a path relative to w.Cwd. An error means
// the question could not be answered and is never to be read as "nothing declared".

// ArtifactScanRoots is what the path checks read, in the grammar's order. Never empty without an error.
func ArtifactScanRoots(w World, tree, grammar string) ([]string, error) {
	f, err := readArtifactFiles(w, tree, grammar)
	if err != nil {
		return nil, err
	}
	return decideArtifactScanRoots(f)
}

// ArtifactAreas is where a sprint directory may live: the grammar's areas and the consumer's, sorted, each
// once. Never empty without an error.
func ArtifactAreas(w World, tree, grammar string) ([]string, error) {
	f, err := readArtifactFiles(w, tree, grammar)
	if err != nil {
		return nil, err
	}
	return decideArtifactAreas(f)
}

// ArtifactGrammarFile is the grammar the other answers come from, relative to the tree when it is the
// tree's own.
func ArtifactGrammarFile(w World, tree, grammar string) (string, error) {
	f, err := readArtifactFiles(w, tree, grammar)
	if err != nil {
		return "", err
	}
	return decideArtifactGrammarFile(f)
}

// ArtifactConsumerFile is the consumer's artifact-paths file as the contract names it, relative to the
// tree, whether or not it exists.
func ArtifactConsumerFile(w World, tree string) (string, error) {
	f, err := readArtifactFiles(w, tree, "")
	if err != nil {
		return "", err
	}
	return decideArtifactConsumerFile(f)
}

// ArtifactConsumerSyntax is one line for each declaration in the consumer's file that is not being read.
func ArtifactConsumerSyntax(w World, tree, grammar string) ([]string, error) {
	f, err := readArtifactFiles(w, tree, grammar)
	if err != nil {
		return nil, err
	}
	return decideArtifactConsumerSyntax(f)
}

// ArtifactNotSprintIDs is the ids the consumer declares as not sprints, for ArtifactMask. None is a valid
// answer.
func ArtifactNotSprintIDs(w World, tree string) ([]string, error) {
	f, err := readArtifactFiles(w, tree, "")
	if err != nil {
		return nil, err
	}
	return decideArtifactNotSprintIDs(f)
}

func readArtifactFiles(w World, tree, grammar string) (f artifactFiles, err error) {
	if st, err := w.FS.Stat(tree); err != nil || !st.IsDir {
		return f, fmt.Errorf("not a directory: %s", ShownName(tree))
	}
	find := func(name string) ArtifactFile {
		var got []ArtifactFile
		for _, c := range artifactCandidates(name) {
			got = append(got, readArtifactFile(w, tree, c))
		}
		return pickArtifactFile(got)
	}
	f.Contract = find("layer-contract.yaml")
	if grammar != "" {
		// The file the system resolves the name to, so the path answered is one a caller may cut as text.
		// A name with a directory that is not there is handed on as given, and read as missing; one that
		// cannot be resolved for any other reason is refused.
		at, err := PhysicalPath(w.FS, w.Cwd, grammar)
		if NothingThere(err) {
			at = against(w.Cwd, grammar)
		} else if err != nil {
			return f, fmt.Errorf("the grammar file %s does not resolve: %v", ShownName(grammar), err)
		}
		f.Grammar = readArtifactFile(w, tree, at)
	} else {
		f.Grammar = find("artifact-path-grammar.md")
	}
	if rel := artifactConsumerPath(f.Contract.Text); rel != "" {
		f.Consumer = readArtifactFile(w, tree, rel)
	}
	return f, nil
}

func readArtifactFile(w World, tree, p string) ArtifactFile {
	at := against(tree, p)
	st, err := w.FS.Stat(at)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && st.IsDir) {
		return artifactFileFrom(p, true, false, nil)
	}
	data, err := w.FS.ReadFile(at)
	return artifactFileFrom(p, false, err != nil, data)
}

// PathsArtifact is the verb: the answer one item a line. Exit 2 when it could not be answered.
func PathsArtifact(w World, args []string) Result {
	a, ok := parseArtifactArgs(args)
	if !ok {
		return Usage(w, PathsArtifactVerb)
	}
	tree := w.Root
	if a.Root != "" {
		var err error
		if tree, err = PhysicalPath(w.FS, w.Cwd, a.Root); err != nil {
			return Refuse(w, "%s: --root %s does not resolve: %v", PathsArtifactVerb, ShownName(a.Root), err)
		}
	}
	var lines []string
	var one string
	var err error
	switch a.What {
	case artifactScanRoots:
		lines, err = ArtifactScanRoots(w, tree, a.Grammar)
	case artifactAreas:
		lines, err = ArtifactAreas(w, tree, a.Grammar)
	case artifactGrammarFile:
		one, err = ArtifactGrammarFile(w, tree, a.Grammar)
		lines = []string{one}
	case artifactConsumerFile:
		one, err = ArtifactConsumerFile(w, tree)
		lines = []string{one}
	case artifactConsumerSyntax:
		lines, err = ArtifactConsumerSyntax(w, tree, a.Grammar)
	case artifactNotSprintIDs:
		lines, err = ArtifactNotSprintIDs(w, tree)
	}
	if err != nil {
		return Refuse(w, "%s %s: %v (tree %s)", PathsArtifactVerb, a.What, err, ShownName(tree))
	}
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	return Result{}
}

func init() {
	Register(Verb{
		Name:  PathsArtifactVerb,
		Usage: "scan-roots|areas|grammar-file|consumer-file|consumer-syntax|not-sprint-ids [--root <dir>] [--grammar <file>]",
		Run:   PathsArtifact,
	})
}
