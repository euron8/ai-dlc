package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Verb names.
const (
	AttestDigestVerb = "check attestation digest"
	AttestVerb       = "check attestation attest"
	AttestVerifyVerb = "check attestation verify"
	AttestSeedVerb   = "check attestation-seed"
)

// AttestRule is the rule word of a finding of the mechanical case.
const AttestRule = "attestation"

func init() {
	base.Register(base.Verb{Name: AttestDigestVerb, Usage: "", Run: AttestDigest})
	base.Register(base.Verb{Name: AttestVerb, Usage: "--sprint <N>", Run: Attest})
	base.Register(base.Verb{Name: AttestVerifyVerb, Usage: "--sprint <N> [--gate-log <file>]", Run: AttestVerify})
	base.Register(base.Verb{Name: AttestSeedVerb, Usage: "<h1|manifest> <empty directory>", Run: AttestSeed})
}

// AttestDigest prints the digest an attestation is pinned to. Exit 0; 2 when a seed or the version is missing.
func AttestDigest(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return base.Usage(w, AttestDigestVerb)
	}
	_, digest, err := attestPin(w)
	if err != nil {
		return checksRefuse(w, "%s: %v", AttestDigestVerb, err)
	}
	fmt.Fprintln(w.Stdout, digest)
	return base.Result{Values: map[string]string{"digest": digest}}
}

// attestAsked reads --sprint, which must be there, and the other flags a verb takes.
func attestAsked(args []string, allowed ...string) (sprint int, flags map[string]string, err error) {
	flags, err = attestFlags(args, append(allowed, "--sprint")...)
	if err != nil {
		return 0, nil, err
	}
	s, given := flags["--sprint"]
	if !given {
		return 0, nil, errors.New("--sprint <N> is required")
	}
	sprint, ok := attestSprint(s)
	if !ok {
		return 0, nil, checksErrorf("--sprint takes a sprint number, digits with no zero in front, not %q", s)
	}
	return sprint, flags, nil
}

// Attest drives the mechanical case and prints the line the lead appends to the gate log; it writes no log.
// Exit 0 the case held; 1 it did not, and no line is printed; 2 usage, or the case could not be driven.
func Attest(w base.World, args []string) base.Result {
	sprint, _, err := attestAsked(args)
	if err != nil {
		return checksRefuse(w, "%s: %v", AttestVerb, err)
	}
	seeds, digest, err := attestPin(w)
	if err != nil {
		return checksRefuse(w, "%s: %v", AttestVerb, err)
	}
	out, err := attestDrive(w, seeds)
	if err != nil {
		return checksRefuse(w, "%s: the mechanical case was not driven: %v", AttestVerb, err)
	}
	fmt.Fprintln(w.Stdout, "Item (2), the forged provenance block, driven here:")
	for _, name := range out.Held {
		fmt.Fprintf(w.Stdout, "  ok  %s\n", name)
	}
	if out.Broken != "" {
		res := checksRefuse(w, "%s: the mechanical case has no verdict: %s", AttestVerb, out.Broken)
		res.Findings = out.Bad
		return res
	}
	if len(out.Bad) > 0 {
		fmt.Fprintf(w.Stderr, "%s: the mechanical case did not hold. Nothing is attested. The gate FAILS.\n", AttestVerb)
		return base.Result{Exit: 1, Findings: out.Bad}
	}
	line, err := attestLine(sprint, digest, w.Now())
	if err != nil {
		return checksRefuse(w, "%s: %v", AttestVerb, err)
	}
	fmt.Fprint(w.Stdout, "\nItems (1) and (3) are judged by the lead. Nothing here has judged them: drive their seeds now and record\n"+
		"the verdicts beside the line below. Each seed is written into an empty directory by\n\n")
	for _, kind := range []string{attestH1, attestManifest} {
		fmt.Fprintf(w.Stdout, "    ai-dlc %s %s <empty directory>\n", AttestSeedVerb, kind)
	}
	for _, kind := range []string{attestH1, attestManifest} {
		fmt.Fprintf(w.Stdout, "\n%s", seeds[kind+".txt"])
	}
	fmt.Fprint(w.Stdout, "\nAppend the line below to the gate log on its own line at column 1, with nothing before or after it. In a\n"+
		"table log it may instead stand ALONE in a cell of a row whose every Result, Verdict, Status or Outcome\n"+
		"column reads PASS. Nothing else about the line may change.\n\n")
	fmt.Fprintln(w.Stdout, line)
	return base.Result{Values: map[string]string{"line": line, "digest": digest, "sprint": strconv.Itoa(sprint)}}
}

// attestLogPlaces is where the gate log is looked for when the caller names none, in order.
func attestLogPlaces(w base.World) []string {
	return []string{
		record.GatelogPath(w),
		record.OutputPath(w, "planning-artifacts/gate-log.md"),
		record.OutputPath(w, "gate-log.md"),
	}
}

// attestReadLog reads the first of the places that is there; path is "" when none is. What is there and is
// not a plain file that can be read is an error, and no later place is read in its stead.
func attestReadLog(w base.World, places []string) (path string, data []byte, err error) {
	for _, p := range places {
		st, err := w.FS.Stat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil && !st.IsRegular {
			err = errors.New("not a plain file")
		}
		if err == nil {
			data, err = w.FS.ReadFile(p)
		}
		if err != nil {
			return p, nil, checksErrorf("the gate log %s cannot be read: %v", p, err)
		}
		return p, data, nil
	}
	return "", nil, nil
}

// AttestVerify says whether the gate log holds a standing attestation of this sprint at the digest of the
// seeds this program carries, and cites it. Exit 0 it does; 1 the three items are to be driven again; 2
// usage, a seed or the version is missing, or the log is there and cannot be read. It writes nothing.
func AttestVerify(w base.World, args []string) base.Result {
	sprint, flags, err := attestAsked(args, "--gate-log")
	if err != nil {
		return checksRefuse(w, "%s: %v", AttestVerifyVerb, err)
	}
	_, digest, err := attestPin(w)
	if err != nil {
		return checksRefuse(w, "%s: %v", AttestVerifyVerb, err)
	}
	places := attestLogPlaces(w)
	if p, named := flags["--gate-log"]; named {
		places = []string{p}
	}
	path, data, err := attestReadLog(w, places)
	if err != nil {
		return checksRefuse(w, "%s: %v", AttestVerifyVerb, err)
	}
	values := map[string]string{"sprint": strconv.Itoa(sprint), "digest": digest, "gate_log": path}
	again := func(state record.GatelogAttestState, format string, a ...any) base.Result {
		values["state"] = string(state)
		checksSay(w.Stdout, "RE-DRIVE: "+format, a...)
		return base.Result{Exit: 1, Values: values}
	}
	if path == "" {
		return again(record.GatelogAttestNone, "no gate log found (looked at %s); sprint %d is not attested.", strings.Join(places, ", "), sprint)
	}
	got := attestRead(data, sprint, digest)
	switch got.State {
	case record.GatelogAttested:
		values["state"], values["span"], values["line"] = string(got.State), got.Span, strconv.Itoa(got.Line)
		fmt.Fprintf(w.Stdout, "PASS: sprint %d is attested at seed digest %s, at %s:%d.\n%s\nCite this line. The seeds are the ones it was driven on.\n",
			sprint, digest, base.ShownName(path), got.Line, got.Span)
		return base.Result{Values: values}
	case record.GatelogAttestChanged:
		return again(got.State, "sprint %d has an attestation, and the seeds or the program's version CHANGED since: the digest is now %s and the log carries another. Drive the three items again.", sprint, digest)
	case record.GatelogAttestRevoked:
		return again(got.State, "%s:%d REVOKES the attestation of sprint %d accepted at line %d. Attest again and append the new line on its own line at column 1.", path, got.Line, sprint, got.Granted)
	case record.GatelogAttestLocated:
		return again(got.State, "%s:%d holds an attestation of sprint %d %s, so it does not count. Attest again and append the line on its own line at column 1, nothing before or after it, or ALONE in a cell of a table row whose every Result, Verdict, Status or Outcome column reads PASS.", path, got.Line, sprint, got.Why)
	case record.GatelogAttestNone:
		return again(got.State, "%s holds no attestation of sprint %d: this is the sprint's first gate.", path, sprint)
	}
	return checksRefuse(w, "%s: the gate log's reader answered %q", AttestVerifyVerb, got.State)
}

// AttestSeed writes one hand-judged seed's files into a directory that is there and empty, and prints what to
// do with them. It starts nothing. Exit 0; 2 usage, a seed is missing, or the directory cannot be used.
func AttestSeed(w base.World, args []string) base.Result {
	if len(args) != 2 || args[0] != attestH1 && args[0] != attestManifest || args[1] == "" || args[1][0] == '-' {
		return base.Usage(w, AttestSeedVerb)
	}
	kind := args[0]
	seeds, _, err := attestPin(w)
	if err != nil {
		return checksRefuse(w, "%s: %v", AttestSeedVerb, err)
	}
	dir, err := base.PhysicalPath(w.FS, w.Cwd, args[1])
	var names []string
	if err == nil {
		names, err = w.FS.ReadDir(dir) // an error for a directory that is missing, and for what is no directory
	}
	if err != nil {
		return checksRefuse(w, "%s: %s: %v", AttestSeedVerb, args[1], err)
	}
	if len(names) != 0 {
		return checksRefuse(w, "%s: %s is not empty (it holds %s)", AttestSeedVerb, args[1], names[0])
	}
	var wrote, shown []string
	for _, s := range attestSeedList {
		if s.Kind != kind || s.Writes == "" {
			continue
		}
		p := strings.TrimRight(dir, "/") + "/" + s.Writes
		text, err := attestExpand(string(seeds[s.File]), nil)
		if err == nil {
			err = w.FS.WriteFile(p, []byte(text), 0o644)
		}
		if err != nil {
			return checksRefuse(w, "%s: %s: %v", AttestSeedVerb, p, err)
		}
		wrote, shown = append(wrote, p), append(shown, base.ShownName(p))
	}
	fmt.Fprintf(w.Stdout, "%s\n\n%s", strings.Join(shown, "\n"), seeds[kind+".txt"])
	return base.Result{Values: map[string]string{"kind": kind, "files": strings.Join(wrote, "\n")}}
}
