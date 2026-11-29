package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectFileDetectsViolations(t *testing.T) {
	src := `package badsim

import (
	"math"
	"math/rand"
	"time"
)

func bad() {
	_ = time.Now()
	_ = rand.Int()
	_ = math.Pow(2, 3)
	_ = math.Sqrt(4)
	m := map[string]int{"a": 1}
	for k := range m {
		_ = k
	}
	go func() {}()
}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "bad.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue),
		Uses:  make(map[*ast.Ident]types.Object),
	}
	conf := types.Config{Importer: importer.Default(), Error: func(error) {}}
	_, _ = conf.Check("badsim", fset, []*ast.File{f}, info)

	issues := InspectFile(fset, f, info)
	joined := strings.Join(issues, "\n")

	wantSubstrings := []string{
		"time is forbidden in sim/",
		"math/rand is forbidden in sim/",
		"math.Pow is forbidden in sim/",
		"ranging over a map is forbidden in sim/",
		"goroutines (go statement) are forbidden in sim/",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(joined, want) {
			t.Errorf("expected violation containing %q, got:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "math.Sqrt") {
		t.Errorf("math.Sqrt should be allowed, got:\n%s", joined)
	}
}

func TestFusedMultiplyAddRule(t *testing.T) {
	cases := map[string]struct {
		src  string
		want int
	}{
		"bare product":        {"package p\nfunc f(a, b, c float64) float64 { return a*b + c }", 1},
		"wrapped":             {"package p\nfunc f(a, b, c float64) float64 { return float64(a*b) + c }", 0},
		"wrapped in parens":   {"package p\nfunc f(a, b, c float64) float64 { return float64((a*b)) + c }", 0},
		"two bare":            {"package p\nfunc f(a, b, c float64) float64 { return a*b + b*c }", 2},
		"integers":            {"package p\nfunc f(a, b, c int) int { return a*b + c }", 0},
		"constant":            {"package p\nconst k = 2.5 * 4\nfunc f(c float64) float64 { return k + c }", 0},
		"named float type":    {"package p\ntype F float64\nfunc f(a, b F) F { return a * b }", 1},
		"product as argument": {"package p\nfunc g(float64) {}\nfunc f(a, b float64) { g(a * b) }", 1},
		"float32 conversion":  {"package p\nfunc f(a, b float32) float32 { return float32(a*b) + 1 }", 0},
	}
	for name, tc := range cases {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(tc.src), 0o644); err != nil {
			t.Fatal(err)
		}
		issues, err := CheckDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, is := range issues {
			if strings.Contains(is, "fused multiply-add") {
				n++
			}
		}
		if n != tc.want {
			t.Errorf("%s: %d FMA issues, want %d: %v", name, n, tc.want, issues)
		}
	}
}
