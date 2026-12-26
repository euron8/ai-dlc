package checks

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{Name: AnchorVerb, Usage: "<story-file> [--sor <path-or-name>]", Run: Anchor})
}

// The names of the artifacts that hold locked requirements word for word. The second is the place they
// were written before each sprint had its own.
func anchorRecords() []string {
	return []string{"locked-requirements" + ".md", anchorLegacy(), "carry-over-backlog" + ".md"}
}

func anchorLegacy() string { return "product-brief" + ".md" }

// anchorText reads a file as text. A file that is not UTF-8 is an error.
func anchorText(w base.World, path string) (string, error) {
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("%s is not UTF-8 text", base.ShownName(path))
	}
	if n := bytes.IndexByte(data, 0); n >= 0 {
		return "", fmt.Errorf("%s holds a NUL byte", base.ShownName(path))
	}
	return string(data), nil
}

func anchorNumbers(ns []int) string {
	s := make([]string, len(ns))
	for i, n := range ns {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ", ")
}

// AnchorBlocks gives the bodies of a file's locked-requirement blocks, in order: the lines strictly between
// each opener and its closer. An opener with no closer is an error, and so is a line that cannot be told
// from an opener or a closer, and a file that cannot be read as text.
func AnchorBlocks(w base.World, file string) ([]string, error) {
	st, err := w.FS.Stat(file)
	if err != nil {
		return nil, err
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("%s is not a plain file", base.ShownName(file))
	}
	text, err := anchorText(w, file)
	if err != nil {
		return nil, err
	}
	bodies, dangling, doubt := AnchorBlocksOf(text)
	if doubt != nil {
		return nil, fmt.Errorf("%s: line(s) %s cannot be told from a block's opener or closer: a character outside ASCII stands directly after the sentinel word", base.ShownName(file), anchorNumbers(doubt))
	}
	if dangling != nil {
		return nil, fmt.Errorf("%d LOCKED_REQUIREMENTS opener(s) with no recognised closer at line(s) %s", len(dangling), anchorNumbers(dangling))
	}
	return bodies, nil
}

// errAnchorDoubt marks a citation whose anchor could not be read.
var errAnchorDoubt = errors.New("anchor not read")

// anchorResolve finds the file a citation names; "" when no candidate is a plain file.
func anchorResolve(w base.World, cited, storyDir, anchor string) (string, error) {
	sprint, _, doubt := AnchorSprint(anchor)
	if doubt {
		return "", errAnchorDoubt
	}
	for _, c := range AnchorCandidates(cited, storyDir, w.Cwd, sprint) {
		there, err := specFile(w, c)
		if err != nil {
			return "", err
		}
		if there {
			return c, nil
		}
	}
	return "", nil
}

// anchorStoryDir is the directory a story's path names, each `..` taken from the name before it: a citation is
// looked for in the directories above that name, not above the place a link in it leads to. Where a `..` after a
// link makes the name and the place two directories, that is an error.
func anchorStoryDir(w base.World, story string) (string, error) {
	written := story
	if !strings.HasPrefix(story, "/") {
		cwd, err := base.PhysicalPath(w.FS, "/", w.Cwd)
		if err != nil {
			return "", err
		}
		written = cwd + "/" + story
	}
	written = written[:strings.LastIndexByte(written, '/')]
	var names []string
	up := false
	for _, name := range strings.Split(written, "/") {
		switch name {
		case "", ".":
		case "..":
			up = true
			if len(names) > 0 {
				names = names[:len(names)-1]
			}
		default:
			names = append(names, name)
		}
	}
	dir := "/" + strings.Join(names, "/")
	if up {
		if same, err := w.FS.SameFile(dir, written); err != nil || !same {
			return "", fmt.Errorf("%s passes through a link and holds '..', and %s is not where it leads: name the story without one of them", base.ShownName(story), base.ShownName(dir))
		}
	}
	return dir, nil
}

// Anchor is `check locked-anchor <story-file> [--sor <path-or-name>]`: every block's full-text claim names
// the record that holds the requirements word for word, at an anchor that is there, and every bullet of
// the block stands in what the block cites; every load pointer names an artifact and an anchor that are
// there. Exit 0 with a PASS line; Exit 1 with the findings, also for a story that cites nothing that could
// be examined; Exit 2 when it could not run.
func Anchor(w base.World, args []string) base.Result {
	if len(args) == 0 || args[0] == "" {
		return base.Usage(w, AnchorVerb)
	}
	story := args[0]
	records := anchorRecords()
	override := false
	for i := 1; i < len(args); i++ {
		if args[i] != "--sor" {
			return base.Refuse(w, "ERROR: unknown argument: %s", base.ShownName(args[i]))
		}
		if i+1 >= len(args) || args[i+1] == "" {
			return base.Refuse(w, "ERROR: --sor needs a value")
		}
		records, override = []string{anchorBase(args[i+1])}, true
		i++
	}
	st, err := w.FS.Stat(story)
	if err != nil || !st.IsRegular {
		return base.Refuse(w, "ERROR: story file not found: %s", base.ShownName(story))
	}
	content, err := anchorText(w, story)
	if err != nil {
		return base.Refuse(w, "ERROR: the story could not be read: %v", err)
	}
	storyDir, err := anchorStoryDir(w, story)
	if err != nil {
		return base.Refuse(w, "ERROR: the story's directory could not be resolved: %v", err)
	}

	fail := func(lines ...string) base.Result {
		fmt.Fprintf(w.Stderr, "VALIDATE-LOCKED-ANCHOR: FAIL (%s)\n", base.ShownName(story))
		for _, l := range lines {
			fmt.Fprintln(w.Stderr, l)
		}
		return base.Result{Exit: 1}
	}
	bodies, dangling, doubt := AnchorBlocksOf(content)
	if doubt != nil {
		return fail(fmt.Sprintf("  - line(s) %s cannot be told from a block's opener or closer: a character outside ASCII stands directly after the sentinel word.", anchorNumbers(doubt)),
			"    Put a space or an ASCII character there.")
	}
	if dangling != nil {
		return fail(fmt.Sprintf("  - %d LOCKED_REQUIREMENTS opener(s) with no closing sentinel, at line(s) %s.", len(dangling), anchorNumbers(dangling)),
			"    Close each block with `<!-- END LOCKED_REQUIREMENTS -->`. A per-block discriminator is allowed (`<!-- END S<N> LOCKED_REQUIREMENTS -->`), and so is the whole-block-in-one-comment form (`END LOCKED_REQUIREMENTS -->`).")
	}

	var failures []string
	claims, pointers, legacy, present, absent := 0, 0, 0, 0, 0
	const unread = "a character outside ASCII in anchor '%s' leaves open which lines or which sprint it names; write it in ASCII"
	for n, body := range bodies {
		bidx := n + 1
		b := AnchorBlockOf(body)

		var ctx []string
		for _, cite := range b.Pointers {
			artifact, anchor := AnchorSplitCite(cite)
			resolved, err := anchorResolve(w, artifact, storyDir, anchor)
			if errors.Is(err, errAnchorDoubt) {
				failures = append(failures, fmt.Sprintf("block #%d: requires_context: "+unread, bidx, base.ShownName(anchor)))
				continue
			}
			if err != nil {
				return base.Refuse(w, "ERROR: a cited artifact could not be looked for: %v", err)
			}
			if resolved == "" {
				failures = append(failures, fmt.Sprintf("block #%d: requires_context artifact '%s' not found on disk (searched relative to the story file). A dev told to load this at implementation time gets nothing.", bidx, base.ShownName(artifact)))
				continue
			}
			pointers++
			if anchor == "" {
				continue
			}
			source, err := anchorText(w, resolved)
			if err != nil {
				return base.Refuse(w, "ERROR: a cited artifact could not be read: %v", err)
			}
			window, ok, doubt := AnchorWindow(source, anchor)
			switch {
			case doubt:
				failures = append(failures, fmt.Sprintf("block #%d: requires_context: "+unread, bidx, base.ShownName(anchor)))
			case !ok:
				failures = append(failures, fmt.Sprintf("block #%d: requires_context anchor '%s' is absent from '%s' (dangling load pointer). The file resolves and the anchor does not, so the pointer names a section the artifact no longer has.", bidx, base.ShownName(anchor), base.ShownName(artifact)))
			default:
				ctx = append(ctx, window)
			}
		}
		// Counted and printed, never a finding: how many bullets stand in what the pointers name.
		if ctx != nil {
			norm := AnchorCollapse(strings.Join(ctx, "\n"))
			for _, bullet := range b.Bullets {
				if bn := AnchorCollapse(bullet); bn == "" {
					continue
				} else if strings.Contains(norm, bn) {
					present++
				} else {
					absent++
				}
			}
		}

		if b.Sources == nil {
			if b.Bullets != nil && !b.HasCtx {
				failures = append(failures, fmt.Sprintf("block #%d: %d requirement bullet(s) but no parseable full_text_source: or requires_context: line -- the block is uncheckable and cannot be byte-verified against the source of record", bidx, len(b.Bullets)))
			}
			continue
		}

		var windows []string
		for _, cited := range b.Sources {
			claims++
			artifact, anchor := AnchorSplitCite(cited)
			if anchor == "" {
				failures = append(failures, fmt.Sprintf("block #%d: full_text_source '%s' is not in <artifact>:<anchor> form", bidx, base.ShownName(cited)))
				continue
			}
			name := anchorBase(artifact)
			known := false
			for _, r := range records {
				known = known || r == name
			}
			if !known {
				quoted := make([]string, len(records))
				for i, r := range records {
					quoted[i] = "'" + base.ShownName(r) + "'"
				}
				failures = append(failures, fmt.Sprintf("block #%d: full_text_source cites '%s' but the byte-verbatim source of record is %s. A full-text citation must resolve to the source of record, not a condensed index (e.g. prd.md). Use requires_context: for a load pointer.", bidx, base.ShownName(artifact), strings.Join(quoted, " or ")))
				continue
			}
			if !override && name == anchorLegacy() {
				legacy++
			}
			resolved, err := anchorResolve(w, artifact, storyDir, anchor)
			if errors.Is(err, errAnchorDoubt) {
				failures = append(failures, fmt.Sprintf("block #%d: full_text_source: "+unread, bidx, base.ShownName(anchor)))
				continue
			}
			if err != nil {
				return base.Refuse(w, "ERROR: a cited artifact could not be looked for: %v", err)
			}
			if resolved == "" {
				failures = append(failures, fmt.Sprintf("block #%d: full_text_source artifact '%s' not found on disk (searched relative to the story file)", bidx, base.ShownName(artifact)))
				continue
			}
			source, err := anchorText(w, resolved)
			if err != nil {
				return base.Refuse(w, "ERROR: a cited artifact could not be read: %v", err)
			}
			if AnchorIsIndex(source) {
				failures = append(failures, fmt.Sprintf("block #%d: full_text_source '%s' self-declares as a condensed index (not the byte-verbatim record). Cite the source of record for full text.", bidx, base.ShownName(artifact)))
				continue
			}
			window, ok, doubt := AnchorWindow(source, anchor)
			switch {
			case doubt:
				failures = append(failures, fmt.Sprintf("block #%d: full_text_source: "+unread, bidx, base.ShownName(anchor)))
			case !ok:
				failures = append(failures, fmt.Sprintf("block #%d: anchor '%s' not found in '%s' (dangling full_text_source citation)", bidx, base.ShownName(anchor), base.ShownName(artifact)))
			default:
				windows = append(windows, window)
			}
		}
		if windows != nil {
			norm := AnchorCollapse(strings.Join(windows, "\n"))
			for _, bullet := range b.Bullets {
				if bn := AnchorCollapse(bullet); bn != "" && !strings.Contains(norm, bn) {
					failures = append(failures, fmt.Sprintf("block #%d: requirement not byte-present at the cited anchor(s) '%s' — lossy/summarized propagation, or text that lives elsewhere in the artifact than where this block says it does: \"%s\"", bidx, base.ShownName(strings.Join(b.Sources, ", ")), anchorSnippet(bullet)))
				}
			}
		}
	}

	if failures != nil {
		lines := make([]string, len(failures))
		for i, f := range failures {
			lines[i] = "  - " + f
		}
		return fail(lines...)
	}
	if claims == 0 && pointers == 0 {
		fmt.Fprintf(w.Stderr, "VALIDATE-LOCKED-ANCHOR: FAIL (%s) — EXAMINED NOTHING: %d block(s), no resolvable citation\n", base.ShownName(story), len(bodies))
		fmt.Fprintln(w.Stderr, "  - remedy: write this story's LOCKED_REQUIREMENTS block with a full_text_source: or requires_context: citation, as steps/stories-test-strategy"+".md §2a directs")
		return base.Result{Exit: 1}
	}
	legacyNote := ""
	if legacy > 0 {
		legacyNote = fmt.Sprintf(", %d of them still at the legacy '%s'", legacy, anchorLegacy())
	}
	ctxNote := ""
	if present > 0 || absent > 0 {
		ctxNote = fmt.Sprintf(", requires_context bullets %d byte-present / %d not byte-present at the cited anchor(s) (observation only — an abridged restatement is the honest shape on this road and is never failed here)", present, absent)
	}
	fmt.Fprintf(w.Stdout, "VALIDATE-LOCKED-ANCHOR: PASS (%s, %d block(s), %d full_text_source claim(s) verified against '%s'%s, %d requires_context pointer(s) resolved%s)\n",
		base.ShownName(story), len(bodies), claims, base.ShownName(records[0]), legacyNote, pointers, ctxNote)
	return base.Result{}
}
