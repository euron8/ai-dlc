package jointest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
	"testing"
)

// A step of the pipeline snapshot is set by `snapshot update` alone, because that is where a step change gets its row in
// step-changes.jsonl. The test reads the source and fails on any other write that is given the snapshot's path, but the
// one the table names beside it: `snapshot rotate --absorb`, which empties a snapshot and sets no step.
//
// It sees a path that is written at the call, or that a name or a field got in the same function: from a function or a
// constant below, joined or resolved. It does not see a path that a function was handed or answers, one in a variable of
// the package or put together by a format, a field given by its place alone, or a write through a function that is not
// named below. It reads internal/ and not cmd/. It goes by names: a field called `snapshot`, or by one of the file names
// below, is taken for the path wherever it was filled; any other field is seen only if it got the path in the same
// function.

// snapshotWrites counts the writes of the snapshot by file.
// rotate --absorb empties a snapshot after appending it to the archive; it sets no step.
var snapshotWrites = map[string]int{"record/snapshot_rotate.go": 1, "record/snapshot_update.go": 1}

var (
	snapshotSources   = []string{"SnapshotPath", "InflightSnapshotPath"}
	snapshotFileNames = []string{"SnapshotName", "inflightSnapshotName", "snapshotName"}
	snapshotFields    = []string{"snapshot"} // names that are the path as a field, not as a name of its own
	snapshotResolvers = []string{"PhysicalPath", "PhysicalFile", "PhysicalNew", "OutputPath", "Join", "retroAt", "retroStateRel", "physical"}
	// The writers by name, with the place of the path among the arguments.
	snapshotWriters = map[string]int{"WriteFile": 0, "Append": 0, "Rename": 1, "RetroRewrite": 1, "retroWrite": 1, "ledgerAppend": 1}
)

func snapshotCallee(c *ast.CallExpr) string {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

// snapshotWritesIn gives the lines of a file that write the snapshot.
func snapshotWritesIn(name, src string) ([]int, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		return nil, err
	}
	var lines []int
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		held := map[string]bool{} // the names and fields that hold the path
		var is func(e ast.Expr) bool
		is = func(e ast.Expr) bool {
			switch e := e.(type) {
			case *ast.ParenExpr:
				return is(e.X)
			case *ast.BasicLit:
				return e.Kind == token.STRING && strings.HasSuffix(strings.Trim(e.Value, "\"`"), "pipeline-snapshot.md")
			case *ast.Ident:
				return held[e.Name] || slices.Contains(snapshotFileNames, e.Name)
			case *ast.SelectorExpr:
				return held[types.ExprString(e)] || slices.Contains(snapshotFileNames, e.Sel.Name) || slices.Contains(snapshotFields, e.Sel.Name)
			case *ast.BinaryExpr:
				return e.Op == token.ADD && is(e.Y)
			case *ast.CallExpr:
				callee := snapshotCallee(e)
				return slices.Contains(snapshotSources, callee) ||
					slices.Contains(snapshotResolvers, callee) && len(e.Args) > 0 && is(e.Args[len(e.Args)-1])
			}
			return false
		}
		for grew := true; grew; {
			grew = false
			var hold func(to, from ast.Expr)
			hold = func(to, from ast.Expr) {
				if at, ok := from.(*ast.UnaryExpr); ok && at.Op == token.AND {
					from = at.X
				}
				if made, ok := from.(*ast.CompositeLit); ok {
					for _, e := range made.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							hold(&ast.SelectorExpr{X: to, Sel: ast.NewIdent(types.ExprString(kv.Key))}, kv.Value)
						}
					}
					return
				}
				if key := types.ExprString(to); key != "_" && !held[key] && is(from) {
					held[key], grew = true, true
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					for i, from := range n.Rhs { // of several answers of one call the first is the path
						hold(n.Lhs[i], from)
					}
				case *ast.ValueSpec:
					for i, from := range n.Values {
						hold(n.Names[i], from)
					}
				}
				return true
			})
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if at, writes := snapshotWriters[snapshotCallee(c)]; writes && at < len(c.Args) && is(c.Args[at]) {
					lines = append(lines, fset.Position(c.Pos()).Line)
				}
			}
			return true
		})
	}
	return lines, nil
}

func TestSnapshotHasOneWriter(t *testing.T) {
	got := map[string][]int{}
	for _, files := range statelistModuleSources(t) {
		for name, src := range files {
			lines, err := snapshotWritesIn(name, src)
			if err != nil {
				t.Fatal(err)
			}
			if len(lines) > 0 {
				got[name] = lines
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if len(got[name]) != snapshotWrites[name] {
			t.Errorf("%s writes the pipeline snapshot at lines %v, %d in the table: a step set by any write but `snapshot update` gets no row in step-changes.jsonl; write through record.SnapshotUpdate", name, got[name], snapshotWrites[name])
		}
	}
	for name := range snapshotWrites {
		if len(got[name]) == 0 {
			t.Errorf("%s: the table has a write of the snapshot there, and none was found", name)
		}
	}
}

func TestSnapshotWritesScan(t *testing.T) {
	for _, c := range []struct {
		body string
		want int
	}{
		{`w.FS.WriteFile(record.SnapshotPath(w), b, 0o644)`, 1},
		{`p := record.SnapshotPath(w); w.FS.WriteFile(p, b, 0o644)`, 1},
		{`var p = record.SnapshotPath(w); q, err := base.PhysicalPath(w.FS, w.Cwd, p); w.FS.Append(q, b, 0o644)`, 1},
		{`r.at = SnapshotPath(w); func() { r.w.FS.WriteFile(r.at, b, 0o644) }()`, 1},
		{`r := &run{w: w, snap: record.SnapshotPath(w)}; r.w.FS.WriteFile(r.snap, b, 0o644)`, 1},
		{`r := run{w: w, snap: record.SnapshotPath(w)}; r.w.FS.WriteFile(r.other, b, 0o644)`, 0},
		{`w.FS.Rename(tmp, w.Root+"/_bmad-output/pipeline-snapshot.md")`, 1},
		{`w.FS.WriteFile(filepath.Join(dir, record.SnapshotName), b, 0o644)`, 1},
		{`record.RetroRewrite(w, retroAt(w, retroStateRel(record.SnapshotName)), was, f)`, 1},
		{`p := record.SnapshotPath(w); b, _ := w.FS.ReadFile(p); w.FS.WriteFile(other, b, 0o644)`, 0},
		{`w.FS.WriteFile(record.SnapshotHistoryPath(w), b, 0o644)`, 0},
		{`w.FS.WriteFile(filepath.Join(filepath.Dir(record.SnapshotPath(w)), "x"), b, 0o644)`, 0},
		{`p := record.SnapshotPath(w); w.FS.Stat(p)`, 0},
		{`file, _, err = r.physical(r.snapshot); r.w.FS.WriteFile(file, nil, 0o644)`, 1},
		{`file, _, err = r.physical(r.history); r.w.FS.WriteFile(file, nil, 0o644)`, 0},
	} {
		lines, err := snapshotWritesIn("x.go", fmt.Sprintf("package x\nfunc f() {\n%s\n}\n", c.body))
		if err != nil || len(lines) != c.want {
			t.Errorf("%s: %v %v, want %d", c.body, lines, err, c.want)
		}
	}
}
