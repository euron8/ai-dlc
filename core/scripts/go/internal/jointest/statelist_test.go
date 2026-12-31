package jointest

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The list of state files (core/schemas/pipeline-state-paths.json) against the programs that build them.
//
// The programs' side is read from the source. A path is read with its constants evaluated and through the functions
// that are one return of one value, so a name joined from pieces is read whole. A name is the first one under the
// state directory. It is taken from
//   - every joined path that begins with record.OutputPath, record.OutputDir or "_bmad-output";
//   - every call of a function that takes such a name, or the beginning of one, as an argument;
//   - every constant text that holds "_bmad-output/<name>", a message and a path that is only read included.
//
// Three things are not read and are counted by file below, and a count that moves fails until the names made there
// are looked at again: a name that begins with a piece known only when the program runs, a use of the directory
// itself, and a lock beside a path. Not seen at all: what is joined to a variable, a field or the answer of a longer
// function (such as waitStateDir), or to the bare name "_bmad-output" where that is handed on as a value; a name
// that a program changes, as CloseAnchorsArchiveName does; and a second name in one expression, or one after words.
//
// Names that package base makes beside another and takes away again are judged by TestStateListHasTheTemporaryNames, but
// for the file "<lock>.break", which is there while a dead holder's lock is broken: no pattern of the list covers it yet.

const (
	statelistModule = "ai-dlc/"
	statelistRecord = statelistModule + "internal/record"
)

// statelistOpen counts the calls whose name cannot be read from the source.
var statelistOpen = map[string]int{
	"checks/artifact_budget.go":      3, // pipeline-snapshot.md: the name is compared with it first
	"checks/close_cycle.go":          2, // planning-artifacts and implementation-artifacts
	"checks/close_mand.go":           2, // planning-artifacts and implementation-artifacts
	"checks/falsify.go":              2, // planning-artifacts and implementation-artifacts
	"derive/owed.go":                 1, // ai-dlc-update
	"derive/scope.go":                1, // gate-adjudication
	"derive/scope_decide.go":         1, // gate-adjudication
	"hooks/life_handoff_entry.go":    4, // .recover-satisfied and .recover-satisfied.<id>, from a list
	"hooks/life_precompact.go":       5, // planning-artifacts
	"hooks/life_recover.go":          1, // .recover-*, from a list
	"hooks/life_recover_gate.go":     3, // .recover-*
	"hooks/oper_ack_decide.go":       1, // the path of a write that is judged
	"hooks/remed_ledger_decide.go":   2, // the path of a document that was written
	"record/sprint_check.go":         2, // planning-artifacts and implementation-artifacts
	"record/sprint_close.go":         1, // planning-artifacts and implementation-artifacts
	"record/sprint_read.go":          4, // planning-artifacts and implementation-artifacts
	"record/sprint_roll.go":          6, // planning-artifacts and implementation-artifacts
	"record/sprint_unroll.go":        3, // planning-artifacts and implementation-artifacts
	"state/deploy_route.go":          1, // planning-artifacts and implementation-artifacts
	"state/requirements_precheck.go": 7, // planning-artifacts, specs and what a requirements document cites
	"state/story_transition.go":      3, // planning-artifacts and implementation-artifacts
}

// statelistDirs counts the uses of the state directory itself: a name can be joined to it.
var statelistDirs = map[string]int{
	"checks/adjud_carry.go":              1,
	"checks/adjud_case.go":               3,
	"checks/adjud_merge.go":              2,
	"checks/artifact_budget_evidence.go": 1,
	"checks/falsify.go":                  1,
	"derive/owed.go":                     1,
	"hooks/agent_probe.go":               1,
	"hooks/life_continue_handoff.go":     1,
	"hooks/life_handoff_entry.go":        1,
	"hooks/life_recover_gate.go":         1,
	"hooks/life_rules_floor.go":          1,
	"hooks/life_shared.go":               1,
	"hooks/oper_ack.go":                  1,
	"hooks/remed_ledger.go":              1,
	"hooks/remed_ledger_decide.go":       1,
	"hooks/write_protect.go":             1,
	"hooks/write_seal.go":                2,
	"record/close_watermark.go":          1,
	"record/dec_projects.go":             1,
	"record/pending.go":                  2,
	"record/provenance.go":               1,
	"record/statefile_compaction.go":     1,
	"record/statefile_sensor.go":         1,
	"round/brief_party.go":               1,
	"round/conv_l.go":                    1,
	"round/join_seats.go":                1,
	"round/join_spec.go":                 1,
	"round/join_tree.go":                 1,
	"round/join_writers.go":              1,
	"round/owed.go":                      1,
	"round/wait_mark.go":                 6,
	"round/wait_progress.go":             2,
	"round/wait_statedir.go":             1,
	"seal/admit.go":                      1,
	"seal/check.go":                      1,
	"seal/review.go":                     1,
	"shard/part_dir.go":                  1,
	"state/deploy_cut_decide.go":         1,
	"state/requirements_seal.go":         1,
	"state/session_remedy_decide.go":     1,
}

// statelistLocks counts the lock directories a package makes: a lock beside a state file is a name of its own.
// Package release is left out: it runs in this repository, which has no state directory.
var statelistLocks = map[string]int{
	"checks/adjud_carry.go":           2, // under gate-adjudication
	"checks/adjud_verb.go":            1, // under gate-adjudication
	"checks/mutate.go":                1, // under the temporary directory
	"hooks/write_protect.go":          1, // context-mode-protection-log.md.lock
	"record/gatelog_log.go":           1, // beside a gate log, under implementation-artifacts
	"record/handoff_paths.go":         1, // .pipeline-paused.flag.lock
	"record/handoff_pending.go":       2, // .pipeline-continuation-log.md.lock
	"record/history.go":               2, // the two operator histories' locks
	"record/prepush.go":               1, // under the git directory
	"record/snapshot_names.go":        1, // .pipeline-snapshot.md.lock
	"round/merge_gate3_run.go":        1, // under .gate-checkpoint
	"round/merge_record_dispatch.go":  1, // under the git directory
	"round/merge_record_partition.go": 1, // under the git directory
	"round/merge_record_run.go":       1, // under the git directory
	"state/session_admit.go":          2, // the suite's own state, outside the project
	"state/story_dispatch.go":         1, // under the git directory
	"state/sync_agents.go":            1, // under .claude
	"update/classify_diff.go":         1, // under the git directory
	"update/clone.go":                 1, // under the git directory
	"update/drain_apply.go":           1, // under the git directory: the lock of a rotation
	"update/incoming.go":              1, // outside the state directory
	"update/key.go":                   1, // under the git directory
	"update/ledger_rotate.go":         1, // under the git directory
	"update/ovr.go":                   1, // under the git directory
	"update/pull_apply.go":            1, // under the git directory
	"update/pull_begin.go":            1, // under the git directory
	"update/pull_carried.go":          1, // under the git directory
	"update/selfup_push.go":           1, // under the git directory
}

// statelistMade is the listed names that a program makes in another way than the scan reads. File is where, and Text a
// constant of that file.
type statelistMade struct{ File, Text string }

var statelistElsewhere = map[string]statelistMade{
	"audit-anchors-archive.md":            {"record/close_anchors_decide.go", "-archive"},
	".recover-credit":                     {"hooks/life_shared.go", ".recover-credit"},
	".pipeline-snapshot.md.candidate":     {"record/snapshot_update.go", ".pipeline-snapshot.md.candidate."},
	".pipeline-snapshot.md.payload":       {"record/snapshot_update.go", ".pipeline-snapshot.md.payload."},
	".pipeline-snapshot.md.exempt":        {"record/snapshot_update.go", ".pipeline-snapshot.md.exempt."},
	".pipeline-snapshot.md.lock":          {"record/snapshot_names.go", ".pipeline-snapshot.md.lock"},
	".pipeline-paused.flag.lock":          {"record/handoff_paths.go", "pipeline-paused.flag"},
	".pipeline-continuation-log.md.lock":  {"record/history.go", ".lock"},
	".operator-requests-history.md.lock":  {"record/history.go", ".lock"},
	".operator-answers-history.md.lock":   {"record/history.go", ".lock"},
	"context-mode-protection-log.md.lock": {"hooks/write_protect.go", ".lock"},
}

// statelistOlder is the listed names that only programs of older releases made. They stay listed, so that such a
// file, left in a project, stays out of git.
var statelistOlder = []string{".cycle-err", ".gate-remediation-in-force", ".handoff-complete.tmp", ".pipeline-snapshot.md.history", ".recover-credit-tmp"}

type statelistScan struct {
	Built, Said       map[string][]string // name to the places
	Open, Dirs, Locks map[string][]int    // file to the lines
	Texts             map[string][]string // file to its constant texts
}

// statelistPackages type-checks the module's packages from their sources. Packages of the standard library are
// empty, and the errors that follow from that are dropped: a constant's value needs none of them.
type statelistPackages struct {
	fset *token.FileSet
	src  map[string]map[string]string // package path to file name to text
	pkgs map[string]*types.Package
	info map[string]*types.Info
	tree map[string][]*ast.File
}

func (m *statelistPackages) Import(p string) (*types.Package, error) {
	if got, ok := m.pkgs[p]; ok {
		return got, nil
	}
	files, ours := m.src[p]
	if !ours {
		if strings.HasPrefix(p, statelistModule) {
			return nil, fmt.Errorf("package %s was not read", p)
		}
		empty := types.NewPackage(p, path.Base(p))
		empty.MarkComplete()
		m.pkgs[p] = empty
		return empty, nil
	}
	var tree []*ast.File
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f, err := parser.ParseFile(m.fset, name, files[name], 0)
		if err != nil {
			return nil, err
		}
		tree = append(tree, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: m, Error: func(error) {}}
	got, _ := conf.Check(p, m.fset, tree, info)
	m.pkgs[p], m.info[p], m.tree[p] = got, info, tree
	return got, nil
}

// statelistLeaf is a piece of a path: a text that is known, or the variable or call that is not. Of is the variable.
type statelistLeaf struct {
	Known bool
	Text  string
	Of    types.Object
}

// statelistReader reads the pieces of paths. inline is each function that is one return of one value: a call of it is
// read as that value, with the arguments in it.
type statelistReader struct {
	inline   map[types.Object]statelistInline
	dir, sub types.Object // record.OutputDir and record.OutputPath
	deep     *bool        // set when a chain of calls was too long to follow
}

type statelistInline struct {
	info *types.Info
	fn   *ast.FuncDecl
	is   ast.Expr
	path bool // the value is itself a path under the state directory
}

func statelistCalled(info *types.Info, c *ast.CallExpr) types.Object {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return info.Uses[f]
	case *ast.SelectorExpr:
		return info.Uses[f.Sel]
	}
	return nil
}

// statelistJoins says whether a call is Join of a standard package. Those packages are empty here, so it goes by name.
func statelistJoins(c *ast.CallExpr, pkgs ...string) bool {
	f, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || f.Sel.Name != "Join" {
		return false
	}
	p, ok := f.X.(*ast.Ident)
	return ok && slices.Contains(pkgs, p.Name)
}

func (r statelistReader) leaves(info *types.Info, e ast.Expr, env map[types.Object][]statelistLeaf, deep int) []statelistLeaf {
	if v := info.Types[e].Value; v != nil && v.Kind() == constant.String {
		return []statelistLeaf{{Known: true, Text: constant.StringVal(v)}}
	}
	list := func(args []ast.Expr) (out []statelistLeaf) {
		for i, a := range args {
			if i > 0 {
				out = append(out, statelistLeaf{Known: true, Text: "/"})
			}
			out = append(out, r.leaves(info, a, env, deep)...)
		}
		return out
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return r.leaves(info, x.X, env, deep)
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			break
		}
		return slices.Concat(r.leaves(info, x.X, env, deep), r.leaves(info, x.Y, env, deep))
	case *ast.Ident:
		if bound, ok := env[info.Uses[x]]; ok {
			return bound
		}
		return []statelistLeaf{{Of: info.Uses[x]}}
	case *ast.CallExpr:
		to := statelistCalled(info, x)
		switch {
		case statelistJoins(x, "filepath", "path"):
			return list(x.Args)
		case statelistJoins(x, "strings") && len(x.Args) == 2:
			return r.leaves(info, x.Args[0], env, deep)
		case to != nil && to == r.dir:
			return []statelistLeaf{{Known: true, Text: "/" + record.OutputName}}
		case to != nil && to == r.sub && len(x.Args) == 2:
			return append([]statelistLeaf{{Known: true, Text: "/" + record.OutputName + "/"}}, r.leaves(info, x.Args[1], env, deep)...)
		}
		in, ok := r.inline[to]
		if !ok {
			break
		}
		if deep > 8 {
			*r.deep = true
			break
		}
		inner := map[types.Object][]statelistLeaf{}
		statelistParams(in.info, in.fn, func(at int, p types.Object, many bool) {
			switch {
			case at >= len(x.Args):
			case many:
				inner[p] = list(x.Args[at:])
			default:
				inner[p] = r.leaves(info, x.Args[at], env, deep)
			}
		})
		return r.leaves(in.info, in.is, inner, deep+1)
	}
	return []statelistLeaf{{}}
}

// statelistParams gives each parameter of a function, with its place, and whether it takes many arguments.
func statelistParams(info *types.Info, fn *ast.FuncDecl, give func(at int, p types.Object, many bool)) {
	at := 0
	for _, field := range fn.Type.Params.List {
		_, many := field.Type.(*ast.Ellipsis)
		for _, name := range field.Names {
			give(at, info.Defs[name], many)
			at++
		}
	}
}

// statelistHole is a piece of a path that is not known and stands where a name would, and what follows it: the known
// text up to a "/", and whether another piece that is not known comes before one.
type statelistHole struct {
	Of   types.Object
	Tail string
	Open bool
}

func (h statelistHole) with(leaves []statelistLeaf) []statelistLeaf {
	out := slices.Concat([]statelistLeaf{{Known: true, Text: record.OutputName + "/"}}, leaves, []statelistLeaf{{Known: true, Text: h.Tail}})
	if h.Open {
		out = append(out, statelistLeaf{})
	}
	return out
}

// statelistNamed is what a path names under the state directory: a name; is alone for the directory itself; or hole,
// where the name begins with a piece that is not known.
func statelistNamed(leaves []statelistLeaf) (name string, hole *statelistHole, is bool) {
	text := ""
	for i := 0; i <= len(leaves); i++ {
		if i < len(leaves) && leaves[i].Known {
			text += leaves[i].Text
			continue
		}
		at := strings.LastIndex(text, record.OutputName)
		if at >= 0 && (at == 0 || text[at-1] == '/') && !strings.ContainsAny(text[:at], " \n") {
			rest, under := strings.CutPrefix(text[at+len(record.OutputName):], "/")
			switch {
			case under && rest != "":
				name := statelistWord(rest)
				if name == rest && i < len(leaves) {
					name = strings.TrimRight(name, ".") // ".recover-satisfied." and a piece that is not known
				}
				return name, nil, true
			case i == len(leaves) && rest == "":
				return "", nil, true
			case under:
				h := &statelistHole{Of: leaves[i].Of}
				for _, l := range leaves[i+1:] {
					if h.Tail += l.Text; !l.Known || strings.Contains(l.Text, "/") {
						h.Open = !l.Known
						break
					}
				}
				if at := strings.IndexByte(h.Tail, '/'); at >= 0 {
					h.Tail = h.Tail[:at+1]
				}
				return "", h, true
			}
		}
		text = ""
	}
	return "", nil, false
}

// statelistWord is the name a text begins with.
func statelistWord(text string) string {
	if end := strings.IndexFunc(text, func(r rune) bool {
		return !(r == '.' || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
	}); end >= 0 {
		return text[:end]
	}
	return text
}

// statelistRead scans the packages given as package path to file name to text.
func statelistRead(src map[string]map[string]string) (statelistScan, error) {
	s := statelistScan{Built: map[string][]string{}, Said: map[string][]string{}, Open: map[string][]int{}, Dirs: map[string][]int{},
		Locks: map[string][]int{}, Texts: map[string][]string{}}
	m := &statelistPackages{fset: token.NewFileSet(), src: src, pkgs: map[string]*types.Package{}, info: map[string]*types.Info{}, tree: map[string][]*ast.File{}}
	for _, p := range slices.Sorted(maps.Keys(src)) {
		if _, err := m.Import(p); err != nil {
			return s, err
		}
	}
	rec := m.pkgs[statelistRecord]
	if rec == nil || rec.Scope().Lookup("OutputPath") == nil || rec.Scope().Lookup("OutputDir") == nil {
		return s, fmt.Errorf("package %s has no OutputPath or no OutputDir", statelistRecord)
	}
	r := statelistReader{inline: map[types.Object]statelistInline{}, dir: rec.Scope().Lookup("OutputDir"), sub: rec.Scope().Lookup("OutputPath"), deep: new(bool)}
	each := func(visit func(info *types.Info, file string, d ast.Decl)) {
		for _, p := range slices.Sorted(maps.Keys(m.tree)) {
			for _, f := range m.tree[p] {
				for _, d := range f.Decls {
					visit(m.info[p], m.fset.Position(f.Pos()).Filename, d)
				}
			}
		}
	}
	each(func(info *types.Info, _ string, d ast.Decl) {
		if fn, ok := d.(*ast.FuncDecl); ok && info.Defs[fn.Name] != nil && fn.Body != nil && len(fn.Body.List) == 1 {
			if ret, ok := fn.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
				r.inline[info.Defs[fn.Name]] = statelistInline{info: info, fn: fn, is: ret.Results[0]}
			}
		}
	})
	for o, in := range r.inline {
		_, _, in.path = statelistNamed(r.leaves(in.info, in.is, nil, 0))
		r.inline[o] = in
	}
	// param is which parameter of the declaration the object is; -1 for none. The World is none: it names no file.
	param := func(info *types.Info, d ast.Decl, o types.Object) int {
		found := -1
		if fn, ok := d.(*ast.FuncDecl); ok && o != nil {
			statelistParams(info, fn, func(at int, p types.Object, _ bool) {
				if t, ok := o.Type().(*types.Named); p == o && !(ok && t.Obj().Name() == "World") {
					found = at
				}
			})
		}
		return found
	}
	takes := func(info *types.Info, d ast.Decl, e ast.Expr) (out []int) { // the parameters of d in an expression
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if at := param(info, d, info.Uses[id]); at >= 0 {
					out = append(out, at)
				}
			}
			return true
		})
		return out
	}
	type arg struct {
		At   int
		Tail string
		Open bool
	}
	var lost error
	makers := map[types.Object][]arg{}         // a function that is no inline one, to the arguments that are names
	lockers := map[types.Object]map[int]bool{} // a function to the arguments that it makes a lock beside
	// scan looks at every expression once. A pass that only grows the two sets above counts nothing.
	scan := func(count bool) (grown bool) {
		each(func(info *types.Info, file string, d ast.Decl) {
			var self types.Object
			if fn, ok := d.(*ast.FuncDecl); ok {
				self = info.Defs[fn.Name]
			}
			if self != nil && (self == r.dir || self == r.sub) {
				return // the two that every path is made with
			}
			part := map[ast.Expr]bool{} // read as a piece of a larger path
			look := func(n ast.Node, leaves []statelistLeaf) {
				name, hole, is := statelistNamed(leaves)
				line := m.fset.Position(n.Pos()).Line
				switch {
				case !is:
				case name != "":
					if count {
						s.Built[name] = append(s.Built[name], fmt.Sprintf("%s:%d", file, line))
					}
				case hole == nil:
					if count {
						s.Dirs[file] = append(s.Dirs[file], line)
					}
				case lost != nil:
				case param(info, d, hole.Of) >= 0:
					a := arg{param(info, d, hole.Of), hole.Tail, hole.Open}
					if !r.inline[self].path && !slices.Contains(makers[self], a) {
						if len(makers[self]) == 8 {
							lost = fmt.Errorf("%s:%d: too many names begin with one argument to follow them", file, line)
							return
						}
						makers[self], grown = append(makers[self], a), true
					}
				case count:
					s.Open[file] = append(s.Open[file], line)
				}
			}
			lock := func(e ast.Expr) {
				from := takes(info, d, e)
				for _, at := range from {
					if lockers[self] == nil {
						lockers[self] = map[int]bool{}
					}
					if !lockers[self][at] {
						lockers[self][at], grown = true, true
					}
				}
				if len(from) == 0 && count && !strings.HasPrefix(file, "release/") {
					s.Locks[file] = append(s.Locks[file], m.fset.Position(e.Pos()).Line)
				}
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if e, ok := n.(ast.Expr); ok {
					if v := info.Types[e].Value; v != nil && v.Kind() == constant.String {
						if count {
							s.said(constant.StringVal(v), file, m.fset.Position(n.Pos()).Line)
						}
						return false // its parts are no texts of their own
					}
				}
				switch x := n.(type) {
				case *ast.ParenExpr:
					part[x.X] = part[x]
				case *ast.BinaryExpr:
					if x.Op != token.ADD {
						break
					}
					if !part[x] {
						look(x, r.leaves(info, x, nil, 0))
					}
					part[x.X], part[x.Y] = true, true
				case *ast.CallExpr:
					if !part[x] {
						look(x, r.leaves(info, x, nil, 0))
					}
					if statelistJoins(x, "filepath", "path") {
						for _, a := range x.Args {
							part[a] = true
						}
					}
					to := statelistCalled(info, x)
					for _, a := range makers[to] {
						if a.At < len(x.Args) {
							look(x, statelistHole{Tail: a.Tail, Open: a.Open}.with(r.leaves(info, x.Args[a.At], nil, 0)))
						}
					}
					for at := range lockers[to] {
						if at < len(x.Args) {
							lock(x.Args[at])
						}
					}
				case *ast.CompositeLit:
					if t, ok := info.Types[x].Type.(*types.Named); ok && t.Obj().Name() == "LockSpec" {
						for _, el := range x.Elts {
							kv, ok := el.(*ast.KeyValueExpr)
							if !ok {
								continue
							}
							if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Dir" {
								if name, _, _ := statelistNamed(r.leaves(info, kv.Value, nil, 0)); name == "" { // else it is among the names
									lock(kv.Value)
								}
							}
						}
					}
				}
				return true
			})
		})
		return grown
	}
	for scan(false) {
	}
	scan(true)
	if *r.deep {
		lost = errors.New("a function that returns its own call, or a chain of more than 8, is not followed")
	}
	return s, lost
}

// said takes the names out of a constant text.
func (s statelistScan) said(text, file string, line int) {
	s.Texts[file] = append(s.Texts[file], text)
	for rest := text; ; {
		_, after, found := strings.Cut(rest, record.OutputName+"/")
		if !found {
			return
		}
		if name := strings.TrimRight(statelistWord(after), "."); name != "" {
			s.Said[name] = append(s.Said[name], fmt.Sprintf("%s:%d", file, line))
		}
		rest = after
	}
}

// statelistTrouble compares the scan with the list, both ways. made says whether what statelistMade names is there.
func statelistTrouble(s statelistScan, listed []record.StatefileEntry, elsewhere map[string]statelistMade, older []string, made func(statelistMade) bool) []string {
	var out []string
	say := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	names := map[string]bool{}
	for _, e := range listed {
		if e.Inside {
			names[e.Name] = true
			after, its := strings.CutPrefix(e.Ignore, record.OutputName+"/"+e.Name)
			if !e.Tracked && !(its && slices.Contains([]string{"", "/", "*", ".*"}, after)) {
				say("%s: its ignore pattern %s does not cover it", e.Name, e.Ignore)
			}
		}
	}
	if len(s.Built) == 0 || len(names) == 0 {
		return []string{"nothing was compared: the scan or the list is empty"}
	}
	for _, from := range []map[string][]string{s.Built, s.Said} {
		for _, n := range slices.Sorted(maps.Keys(from)) {
			if !names[n] {
				say("%s: %s names it and the list does not", n, from[n][0])
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(names)) {
		at, isMade := elsewhere[n]
		old := slices.Contains(older, n)
		_, built := s.Built[n]
		ways := 0
		for _, is := range []bool{built, isMade, old} {
			if is {
				ways++
			}
		}
		switch {
		case ways == 0:
			say("%s: listed, and nothing builds it", n)
		case ways > 1:
			say("%s: the scan, the table of names made elsewhere and the one of older names: more than one has it", n)
		case isMade && !made(at):
			say("%s: %s does not hold %q any more", n, at.File, at.Text)
		}
	}
	for _, n := range append(slices.Sorted(maps.Keys(elsewhere)), older...) {
		if !names[n] {
			say("%s: a table of this test has it and the list does not", n)
		}
	}
	return out
}

// statelistModuleSources is every package under internal/ but the ones only tests link, without its test files.
func statelistModuleSources(t *testing.T) map[string]map[string]string {
	t.Helper()
	top := filepath.Join(moduleRoot(t), "internal")
	src := map[string]map[string]string{}
	err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"testdata", "jointest", "basetest"}, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(top, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		pkg := statelistModule + "internal/" + path.Dir(rel)
		if src[pkg] == nil {
			src[pkg] = map[string]string{}
		}
		src[pkg][rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// The shipped list names what the programs build, and nothing else.
func TestStateListIsWhatIsBuilt(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "core", "schemas", "pipeline-state-paths.json"))
	if err != nil {
		t.Fatal(err)
	}
	list, err := record.StatefileSchemaParse(b) // it refuses a field that breaks the list's rules
	if err != nil {
		t.Fatal(err)
	}
	if list.Root != record.OutputName {
		t.Fatalf("the list's root is %q, the programs' %q", list.Root, record.OutputName)
	}
	s, err := statelistRead(statelistModuleSources(t))
	if err != nil {
		t.Fatal(err)
	}
	made := func(m statelistMade) bool {
		return slices.Contains(s.Texts[m.File], m.Text)
	}
	for _, p := range statelistTrouble(s, list.Entries, statelistElsewhere, statelistOlder, made) {
		t.Error(p)
	}
	for _, c := range []struct {
		what string
		got  map[string][]int
		want map[string]int
	}{
		{"calls whose name cannot be read", s.Open, statelistOpen},
		{"uses of the state directory", s.Dirs, statelistDirs},
		{"lock directories", s.Locks, statelistLocks},
	} {
		files := map[string]bool{}
		for f := range c.got {
			files[f] = true
		}
		for f := range c.want {
			files[f] = true
		}
		for _, f := range slices.Sorted(maps.Keys(files)) {
			if len(c.got[f]) != c.want[f] {
				t.Errorf("%s: %d %s, lines %v, %d in the table: look at the names made there, list a new one, then correct the count", f, len(c.got[f]), c.what, c.got[f], c.want[f])
			}
		}
	}
}

// The names that package base makes for a moment, anywhere in a project, are kept out of git by one pattern of the list:
// base's own, and git reads it as base does. (A git that ignores letter case also takes the mark in other letters.)
func TestStateListHasTheTemporaryNames(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "core", "schemas", "pipeline-state-paths.json"))
	if err != nil {
		t.Fatal(err)
	}
	list, err := record.StatefileSchemaParse(b)
	if err != nil {
		t.Fatal(err)
	}
	var marked []string
	for _, e := range list.Entries {
		if strings.Contains(e.Ignore, base.TempMark) {
			marked = append(marked, e.Ignore)
			if e.Inside {
				t.Errorf("%s is for the state directory alone, and such a file is left beside any file", e.Ignore)
			}
		}
	}
	if len(marked) != 1 || marked[0] != base.TempIgnore {
		t.Fatalf("the list has %q for the temporary names of package base, want %q once", marked, base.TempIgnore)
	}

	w, _ := basetest.World(t)
	dir := w.Root // its empty repository holds no file
	git := func(args ...string) string {
		out := base.Git(w, dir, args...)
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %q: %v %s", args, out.Err, out.Stderr)
		}
		return string(out.Stdout)
	}
	names, temp := []string{}, 0
	for _, at := range []string{"", "docs/", record.OutputName + "/", record.OutputName + "/planning-artifacts/"} {
		for _, n := range []string{".a.md.ai-dlc-tmp42", "x.lock.ai-dlc-tmp-dead.7/pid", ".ai-dlc-tmpl.md", ".notes.tmp2.md", ".plan.tmp1",
			"ai-dlc-tmp42", "yarn.lock.break", "x.lock.dead.letter", ".a.md.ai-dlc-tmp", "a.md"} {
			names = append(names, at+n)
		}
	}
	names = append(names, record.OutputName+"/.audit-accepted-exceptions")
	var want []string
	for _, n := range names {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(strings.Split(n, "/"), base.IsTempName) {
			temp++
		} else {
			want = append(want, n)
		}
	}
	if temp != 8 {
		t.Fatalf("%d of the names are temporary ones, want 8", temp)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "info", "exclude"), []byte(base.TempIgnore+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// What git lists as untracked and not ignored is what git add -A would take.
	got := strings.Split(strings.TrimSuffix(git("ls-files", "-z", "--others", "--exclude-standard"), "\x00"), "\x00")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("git lists as untracked %q, want %q", got, want)
	}
}

// Each way a name is read, and each finding, beside the nearest case that is none.
func TestStateListScan(t *testing.T) {
	const rec = "package record\nimport \"path/filepath\"\ntype World struct{ Root string }\nconst OutputName = \"_bmad-output\"\n" +
		"func OutputDir(w World) string { return filepath.Join(w.Root, OutputName) }\n" +
		"func OutputPath(w World, rel string) string { return filepath.Join(OutputDir(w), rel) }\n"
	const use = "package use\nimport \"ai-dlc/internal/record\"\nconst mark = \".audit-\" + \"mark\"\n" +
		"func at(name string, w record.World) string { return record.OutputPath(w, name) }\n" +
		"func far(w record.World, n string) string { return at(n+\".x\", w) }\n"
	scan := func(body string) statelistScan {
		t.Helper()
		s, err := statelistRead(map[string]map[string]string{statelistRecord: {"record/r.go": rec}, "ai-dlc/internal/use": {"use/u.go": use + body}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, c := range []struct {
		name, body, built, said string
		open, dirs, locks       int
	}{
		{"a joined constant", "func f(w record.World) { record.OutputPath(w, mark) }", ".audit-mark", "", 0, 0, 0},
		{"a name under it", "func f(w record.World, s string) { record.OutputPath(w, \"specs/s\"+s) }", "specs", "", 0, 0, 0},
		{"through a function that hands it on", "func f(w record.World) { at(\"a.txt\", w) }", "a.txt", "", 0, 0, 0},
		{"through two of them", "func f(w record.World) { far(w, \"b\") }", "b.x", "", 0, 0, 0},
		{"another function of that shape", "func to(name string, w record.World) string { return name }\nfunc f(w record.World) { to(\"a.txt\", w) }", "", "", 0, 0, 0},
		{"a name with an open end", "func f(w record.World, s string) { record.OutputPath(w, \".credit.\"+s) }", ".credit", "", 0, 0, 0},
		{"a name that cannot be read", "func f(w record.World) { n := \"a\"; record.OutputPath(w, n) }", "", "", 1, 0, 0},
		{"through one that takes many", "func rel(p ...string) string { return record.OutputName + \"/\" + strings.Join(p, \"/\") }\nfunc f() { rel(\"c.txt\", \"d\") }", "c.txt", "", 0, 0, 0},
		{"through a longer one that adds an end", "func dir(w record.World, v string) string { x := v; return record.OutputPath(w, v+\"-dir/\"+x) }\nfunc f(w record.World) { dir(w, \"e\") }", "e-dir", "", 0, 0, 0},
		{"an end on a path that is returned", "func p(w record.World) string { return record.OutputPath(w, \"g\") }\nfunc f(w record.World) string { return p(w) + \".bak\" }", "g g.bak", "", 0, 0, 0},
		{"joined to the directory", "func f(w record.World) string { return record.OutputDir(w) + \"/a\" }", "a", "", 0, 0, 0},
		{"joined to a root", "func f(root string) string { return filepath.Join(root, record.OutputName, \"a\", root) }", "a", "", 0, 0, 0},
		{"through one that returns something else", "func write(w record.World, p string) error { x := p; _ = x; return nil }\nfunc put(w record.World, n string) error { return write(w, record.OutputPath(w, n)) }\nfunc f(w record.World) { put(w, \"k\") }", "k", "", 0, 0, 0},
		{"a comparison with the bare name", "func f(n string) bool { return n == record.OutputName }", "", "", 0, 0, 0},
		{"the directory itself", "func f(w record.World) string { return record.OutputDir(w) }", "", "", 0, 1, 0},
		{"a message", "func f(n string) string { return \"not under _bmad-output/\" + n }", "", "", 0, 0, 0},
		{"a text", "const t = \"see _bmad-output/a.md, \" + record.OutputName + \"/b/c.\"", "", "a.md b", 0, 0, 0},
		{"a text without a name", "const t = \"see _bmad-output/ and _bmad-output\"", "", "", 0, 0, 0},
		{"a lock", "type LockSpec struct{ Dir string }\nvar l = LockSpec{Dir: \"x\"}", "", "", 0, 0, 1},
		{"a lock whose name is read", "type LockSpec struct{ Dir string }\nfunc f(w record.World) LockSpec { return LockSpec{Dir: record.OutputPath(w, \"i.lock\")} }", "i.lock", "", 0, 0, 0},
		{"a lock beside an argument, for each call", "type LockSpec struct{ Dir string }\nfunc by(n, p string) LockSpec { return LockSpec{Dir: p + \".lock\"} }\nfunc f(m string) { by(m, \"/x\"); by(m, \"/y\") }", "", "", 0, 0, 2},
	} {
		s := scan(c.body)
		built, said := strings.Join(slices.Sorted(maps.Keys(s.Built)), " "), strings.Join(slices.Sorted(maps.Keys(s.Said)), " ")
		if built != c.built || said != c.said || len(s.Open["use/u.go"]) != c.open || len(s.Dirs["use/u.go"]) != c.dirs || len(s.Locks["use/u.go"]) != c.locks {
			t.Errorf("%s: built %q, said %q, open %v, directory %v, locks %v", c.name, built, said, s.Open, s.Dirs, s.Locks)
		}
	}
	if _, err := statelistRead(map[string]map[string]string{statelistRecord: {"record/r.go": "package record"}}); err == nil {
		t.Error("a package record without the function is scanned as if it had it")
	}

	in := func(name, ignore string) record.StatefileEntry {
		return record.StatefileEntry{Name: name, Inside: true, Tracked: ignore == "", Ignore: ignore}
	}
	list := []record.StatefileEntry{in("a", ""), in(".b", "_bmad-output/.b.*"), in(".lock", "_bmad-output/.lock*"), in(".old", "_bmad-output/.old")}
	where := map[string]statelistMade{".lock": {"f", "x"}}
	yes := func(statelistMade) bool { return true }
	built := func(names ...string) statelistScan {
		s := statelistScan{Built: map[string][]string{}}
		for _, n := range names {
			s.Built[n] = []string{"p:1"}
		}
		return s
	}
	texts := built("a", ".b")
	texts.Said = map[string][]string{"a": {"p:2"}, "c": {"p:3"}}
	for _, c := range []struct {
		name  string
		s     statelistScan
		list  []record.StatefileEntry
		where map[string]statelistMade
		older []string
		made  func(statelistMade) bool
		want  string // one finding, or ""
	}{
		{"both sides agree", built("a", ".b"), list, where, []string{".old"}, yes, ""},
		{"built and not listed", built("a", ".b", "c"), list, where, []string{".old"}, yes, "c: p:1 names it"},
		{"named in a text and not listed", texts, list, where, []string{".old"}, yes, "c: p:3 names it"},
		{"listed and not built", built("a"), list, where, []string{".old"}, yes, ".b: listed, and nothing"},
		{"an older name that is built", built("a", ".b", ".old"), list, where, []string{".old"}, yes, ".old: the scan"},
		{"a name of the table that the scan has", built("a", ".b", ".lock"), list, where, []string{".old"}, yes, ".lock: the scan"},
		{"a place that lost its text", built("a", ".b"), list, where, []string{".old"}, func(statelistMade) bool { return false }, ".lock: f does not hold"},
		{"an older name that left the list", built("a", ".b"), list[:3], where, []string{".old"}, yes, ".old: a table"},
		{"a pattern for another name", built("a", ".b"), append([]record.StatefileEntry{in("a", ""), in(".b", "_bmad-output/.c")}, list[2:]...), where, []string{".old"}, yes, ".b: its ignore pattern"},
		{"a pattern for a name that begins the same", built("a", ".b"), append([]record.StatefileEntry{in("a", ""), in(".b", "_bmad-output/.b.lock/")}, list[2:]...), where, []string{".old"}, yes, ".b: its ignore pattern"},
		{"a scan of nothing", built(), list, where, []string{".old"}, yes, "nothing was compared"},
	} {
		got := statelistTrouble(c.s, c.list, c.where, c.older, c.made)
		if (c.want == "" && len(got) != 0) || (c.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], c.want))) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
