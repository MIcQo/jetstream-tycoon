// Command simlint enforces simulation determinism rules in sim/ (ADR-0006, ADR-0021):
//   - No range over maps
//   - No goroutines (go statements) or select statements
//   - No imports of time, math/rand, or math/rand/v2
//   - No math.* calls beyond Sqrt, Floor, Abs, Min, Max, IsNaN, IsInf, Float64bits, Float64frombits, Inf, NaN
//   - Every non-constant float multiplication is directly inside a float64()
//     conversion. Go may fuse x*y + z into one FMA instruction on arm64 (but
//     not on amd64 or wasm), which rounds differently; an explicit conversion
//     is the only thing the spec guarantees prevents fusion.
package main

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var allowedMathFuncs = map[string]bool{
	"Sqrt":            true,
	"Floor":           true,
	"Abs":             true,
	"Min":             true,
	"Max":             true,
	"IsNaN":           true,
	"IsInf":           true,
	"Float64bits":     true,
	"Float64frombits": true,
	// Inf and NaN only construct fixed bit patterns, so they are deterministic.
	"Inf": true,
	"NaN": true,
}

var forbiddenImports = map[string]string{
	"time":         "time is forbidden in sim/ (use tick count, ADR-0006)",
	"math/rand":    "math/rand is forbidden in sim/ (use per-system PCG stream, ADR-0006)",
	"math/rand/v2": "math/rand/v2 is forbidden in sim/ (use per-system PCG stream, ADR-0006)",
	"os":           "os is forbidden in sim/ (pure simulation without I/O, ADR-0002)",
	"net":          "net is forbidden in sim/ (pure simulation without I/O, ADR-0002)",
	"net/http":     "net/http is forbidden in sim/ (pure simulation without I/O, ADR-0002)",
	"database/sql": "database/sql is forbidden in sim/ (pure simulation without I/O, ADR-0002)",
}

func main() {
	root := "sim"
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	issues, err := CheckDir(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "simlint error: %v\n", err)
		os.Exit(2)
	}
	if len(issues) > 0 {
		for _, issue := range issues {
			fmt.Fprintln(os.Stderr, issue)
		}
		os.Exit(1)
	}
}

// CheckDir walks root and checks every Go package under it.
func CheckDir(root string) ([]string, error) {
	var dirs []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var allIssues []string
	for _, dir := range dirs {
		issues, err := checkPackageDir(dir)
		if err != nil {
			return nil, err
		}
		allIssues = append(allIssues, issues...)
	}
	return allIssues, nil
}

func checkPackageDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		fullPath := filepath.Join(dir, e.Name())
		f, err := parser.ParseFile(fset, fullPath, nil, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return nil, nil
	}

	info := &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue),
		Uses:  make(map[*ast.Ident]types.Object),
	}
	conf := types.Config{
		Importer:                 importer.ForCompiler(fset, "source", nil),
		DisableUnusedImportCheck: true,
		Error:                    func(error) {},
	}
	_, _ = conf.Check(dir, fset, files, info)

	var issues []string
	for _, f := range files {
		issues = append(issues, InspectFile(fset, f, info)...)
	}
	return issues, nil
}

// InspectFile checks a single parsed file against ADR-0006 and ADR-0021 rules.
func InspectFile(fset *token.FileSet, f *ast.File, info *types.Info) []string {
	var issues []string
	mathAliases := make(map[string]bool)

	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if msg, bad := forbiddenImports[path]; bad {
			pos := fset.Position(imp.Pos())
			issues = append(issues, fmt.Sprintf("%s: %s", pos, msg))
		}
		if strings.HasPrefix(path, "github.com/MIcQo/jetstream-tycoon/server") {
			pos := fset.Position(imp.Pos())
			issues = append(issues, fmt.Sprintf("%s: sim/ must not import server/ packages (%s)", pos, path))
		}
		if path == "math" {
			name := "math"
			if imp.Name != nil {
				name = imp.Name.Name
			}
			mathAliases[name] = true
		}
	}

	// Multiplications that are the direct argument of a float64(...) conversion.
	wrapped := map[ast.Expr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); ok && (id.Name == "float64" || id.Name == "float32") {
			wrapped[unparen(call.Args[0])] = true
		}
		return true
	})

	ast.Inspect(f, func(n ast.Node) bool {
		switch stmt := n.(type) {
		case *ast.BinaryExpr:
			if stmt.Op == token.MUL && info != nil && !wrapped[stmt] {
				if tv, ok := info.Types[stmt]; ok && tv.Value == nil && isFloat(tv.Type) {
					pos := fset.Position(stmt.Pos())
					issues = append(issues, fmt.Sprintf("%s: wrap float multiplication in float64() to prevent fused multiply-add (ADR-0021)", pos))
				}
			}
		case *ast.GoStmt:
			pos := fset.Position(stmt.Pos())
			issues = append(issues, fmt.Sprintf("%s: goroutines (go statement) are forbidden in sim/ (ADR-0006)", pos))
		case *ast.SelectStmt:
			pos := fset.Position(stmt.Pos())
			issues = append(issues, fmt.Sprintf("%s: select statements are forbidden in sim/ (ADR-0006)", pos))
		case *ast.RangeStmt:
			if info != nil {
				if tv, ok := info.Types[stmt.X]; ok && tv.Type != nil {
					if _, isMap := tv.Type.Underlying().(*types.Map); isMap {
						pos := fset.Position(stmt.Pos())
						issues = append(issues, fmt.Sprintf("%s: ranging over a map is forbidden in sim/ (iterate sorted keys, ADR-0006)", pos))
					}
				}
			}
		case *ast.CallExpr:
			if sel, ok := stmt.Fun.(*ast.SelectorExpr); ok {
				if pkgIdent, ok := sel.X.(*ast.Ident); ok && mathAliases[pkgIdent.Name] {
					if !allowedMathFuncs[sel.Sel.Name] {
						pos := fset.Position(sel.Pos())
						issues = append(issues, fmt.Sprintf("%s: math.%s is forbidden in sim/ (use sim/detmath, ADR-0021)", pos, sel.Sel.Name))
					}
				}
			}
		}
		return true
	})

	return issues
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func isFloat(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsFloat != 0
}
