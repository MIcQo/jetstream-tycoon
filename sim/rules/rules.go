// Package rules evaluates the conditions and formulas written in content
// (ADR-0004): event conditions and costs, mission requirements, goals and
// rewards. Expressions use expr-lang/expr over Env, a read-only view of one
// airline in the game. They are compiled once when the content bundle loads.
//
// Determinism (ADR-0006, ADR-0021): only + − × ÷, comparisons and a short list
// of exact builtins (abs, ceil, floor, round, min, max, int, float, len) are
// allowed; `**` and `^` (math.Pow) are rejected. Env gives numbers as ints
// (counts, cents) or floats (factors), and its functions iterate sorted keys.
package rules

import (
	"errors"
	"fmt"
	"slices"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/vm"

	"github.com/MIcQo/jetstream-tycoon/sim/state"
)

// Kind is what an expression must return.
type Kind int

// Expression kinds.
const (
	Bool   Kind = iota // a condition
	Number             // a formula (cents or a factor)
)

// builtins are the expr builtins allowed in content: exact on every platform.
var builtins = []string{"abs", "ceil", "floor", "round", "min", "max", "int", "float", "len"}

// ErrForbidden is returned for an operator that isn't deterministic.
var ErrForbidden = errors.New("rules: forbidden operator")

// forbid rejects `**` and `^` (math.Pow) while compiling.
type forbid struct{ err error }

func (f *forbid) Visit(n *ast.Node) {
	if b, ok := (*n).(*ast.BinaryNode); ok && (b.Operator == "**" || b.Operator == "^") && f.err == nil {
		f.err = fmt.Errorf("%w %q", ErrForbidden, b.Operator)
	}
}

// Compile checks and compiles an expression against Env.
func Compile(src string, kind Kind) (*vm.Program, error) {
	f := &forbid{}
	opts := []expr.Option{expr.Env(&Env{}), expr.DisableAllBuiltins(), expr.Patch(f)}
	for _, b := range builtins {
		opts = append(opts, expr.EnableBuiltin(b))
	}
	if kind == Bool {
		opts = append(opts, expr.AsBool())
	} else {
		opts = append(opts, expr.AsFloat64())
	}
	p, err := expr.Compile(src, opts...)
	if f.err != nil {
		return nil, fmt.Errorf("%q: %w", src, f.err)
	}
	if err != nil {
		return nil, fmt.Errorf("%q: %w", src, err)
	}
	return p, nil
}

// Programs holds the compiled expressions of a content bundle, by source text.
type Programs struct {
	bools, nums map[string]*vm.Program
}

// NewPrograms compiles every expression; errors name each bad one.
func NewPrograms(bools, numbers []string) (*Programs, error) {
	p := &Programs{bools: map[string]*vm.Program{}, nums: map[string]*vm.Program{}}
	var errs []error
	add := func(m map[string]*vm.Program, src string, kind Kind) {
		if _, ok := m[src]; ok || src == "" {
			return
		}
		prog, err := Compile(src, kind)
		if err != nil {
			errs = append(errs, err)
			return
		}
		m[src] = prog
	}
	for _, s := range bools {
		add(p.bools, s, Bool)
	}
	for _, s := range numbers {
		add(p.nums, s, Number)
	}
	return p, errors.Join(errs...)
}

// ErrUnknown: the expression wasn't compiled with the bundle.
var ErrUnknown = errors.New("rules: expression not compiled")

// Check evaluates a condition. An empty condition is true.
func (p *Programs) Check(src string, env *Env) (bool, error) {
	if src == "" {
		return true, nil
	}
	prog, ok := p.bools[src]
	if !ok {
		return false, fmt.Errorf("%w: %q", ErrUnknown, src)
	}
	out, err := expr.Run(prog, env)
	if err != nil {
		return false, err
	}
	return out.(bool), nil
}

// All reports whether every condition holds.
func (p *Programs) All(srcs []string, env *Env) (bool, error) {
	for _, s := range srcs {
		ok, err := p.Check(s, env)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// Value evaluates a formula.
func (p *Programs) Value(src string, env *Env) (float64, error) {
	prog, ok := p.nums[src]
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrUnknown, src)
	}
	out, err := expr.Run(prog, env)
	if err != nil {
		return 0, err
	}
	return out.(float64), nil
}

// Sources lists the compiled expressions, sorted (for tests and tools).
func (p *Programs) Sources() []string {
	out := append(state.SortedKeys(p.bools), state.SortedKeys(p.nums)...)
	slices.Sort(out)
	return out
}
