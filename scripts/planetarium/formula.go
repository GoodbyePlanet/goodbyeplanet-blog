package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Formula is a small math expression written by the agent, for example
// "fbm(x*3, y*3, z*3, 5) + 0.2*sin(lat*12)". Go's own parser provides the
// syntax tree; only arithmetic, comparisons and the functions below compile,
// so a world file can never run code. JSON numbers are accepted too.
type Formula string

func (f *Formula) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*f = Formula(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("a formula must be a string or a number, got %s", b)
	}
	*f = Formula(n.String())
	return nil
}

func (f Formula) or(fallback string) Formula {
	if f == "" {
		return Formula(fallback)
	}
	return f
}

// program is a compiled formula. Its argument holds the values of the
// variables, in the order of the names passed to compile.
type program func(v []float64) float64

type function struct {
	args int // -1 for any number
	call func(n noiseField, a []float64) float64
}

func truth(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func f1(f func(float64) float64) function {
	return function{1, func(_ noiseField, a []float64) float64 { return f(a[0]) }}
}

func f2(f func(a, b float64) float64) function {
	return function{2, func(_ noiseField, a []float64) float64 { return f(a[0], a[1]) }}
}

var functions = map[string]function{
	"sin": f1(math.Sin), "cos": f1(math.Cos), "tan": f1(math.Tan),
	"asin": f1(math.Asin), "acos": f1(math.Acos),
	"abs": f1(math.Abs), "sqrt": f1(math.Sqrt), "exp": f1(math.Exp), "log": f1(math.Log),
	"floor": f1(math.Floor), "ceil": f1(math.Ceil), "round": f1(math.Round),
	"fract": f1(func(x float64) float64 { return x - math.Floor(x) }),
	"sign":  f1(func(x float64) float64 { return truth(x > 0) - truth(x < 0) }),
	"min":   f2(math.Min), "max": f2(math.Max), "pow": f2(math.Pow),
	"atan2": f2(math.Atan2), "hypot": f2(math.Hypot),
	"mod":   f2(func(a, b float64) float64 { return a - b*math.Floor(a/b) }),
	"clamp": {3, func(_ noiseField, a []float64) float64 { return clamp(a[0], a[1], a[2]) }},
	"mix":   {3, func(_ noiseField, a []float64) float64 { return lerp(a[0], a[1], a[2]) }},
	"pick": {3, func(_ noiseField, a []float64) float64 {
		if a[0] != 0 {
			return a[1]
		}
		return a[2]
	}},
	"choose": {-1, func(_ noiseField, a []float64) float64 {
		return a[1+int(clamp(a[0], 0, float64(len(a)-2)))]
	}},
	"smoothstep": {3, func(_ noiseField, a []float64) float64 { return smoothstep(a[0], a[1], a[2]) }},
	"box": {4, func(_ noiseField, a []float64) float64 {
		dx, dy := math.Abs(a[0])-a[2], math.Abs(a[1])-a[3]
		return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0)
	}},
	"segment": {6, func(_ noiseField, a []float64) float64 {
		px, py, bx, by := a[0]-a[2], a[1]-a[3], a[4]-a[2], a[5]-a[3]
		h := clamp((px*bx+py*by)/(bx*bx+by*by), 0, 1)
		return math.Hypot(px-bx*h, py-by*h)
	}},
	"rand":  {2, func(n noiseField, a []float64) float64 { return n.rand(int64(a[0]), int64(a[1]), 7919) }},
	"noise": {3, func(n noiseField, a []float64) float64 { return n.noise(a[0], a[1], a[2]) }},
	"fbm":   {4, func(n noiseField, a []float64) float64 { return n.fbm(a[0], a[1], a[2], a[3]) }},
	"cell": {3, func(n noiseField, a []float64) float64 {
		near, _, _ := n.cells(a[0], a[1], a[2])
		return near
	}},
	"crack": {3, func(n noiseField, a []float64) float64 {
		_, border, _ := n.cells(a[0], a[1], a[2])
		return border
	}},
	"cellid": {3, func(n noiseField, a []float64) float64 {
		_, _, id := n.cells(a[0], a[1], a[2])
		return id
	}},
}

// maxArgs bounds choose, the one function that takes any number of arguments.
const maxArgs = 16

// scope is what a formula can see: the variables of its layer, the world's own
// named formulas, and, inside one of those, the arguments it was called with.
type scope struct {
	vars   []string
	noise  noiseField
	dark   float64 // 1 in the dark version of the picture, else 0
	let    map[string]named
	args   map[string]program
	active []string // named formulas being expanded, to catch cycles
}

// named is a formula from the world's "let", such as "wave(a)": "sin(a*3)".
type named struct {
	params []string
	body   Formula
}

func parseLet(let map[string]Formula) (map[string]named, error) {
	out := map[string]named{}
	for head, body := range let {
		bad := fmt.Errorf("%q must look like \"name\" or \"name(a, b)\"", head)
		tree, err := parser.ParseExpr(head)
		if err != nil {
			return nil, bad
		}
		var params []string
		if call, ok := tree.(*ast.CallExpr); ok {
			for _, a := range call.Args {
				p, ok := a.(*ast.Ident)
				if !ok {
					return nil, bad
				}
				params = append(params, p.Name)
			}
			tree = call.Fun
		}
		name, ok := tree.(*ast.Ident)
		if !ok {
			return nil, bad
		}
		if _, taken := functions[name.Name]; taken {
			return nil, fmt.Errorf("%q is already a built-in function", name.Name)
		}
		if _, taken := out[name.Name]; taken {
			return nil, fmt.Errorf("%q is defined twice", name.Name)
		}
		out[name.Name] = named{params, body}
	}
	return out, nil
}

// expand compiles a named formula in place, with its parameters bound to args.
func (sc scope) expand(name string, args []program) (program, error) {
	def := sc.let[name]
	if len(args) != len(def.params) {
		return nil, fmt.Errorf("%s takes %d arguments, got %d", name, len(def.params), len(args))
	}
	for _, a := range sc.active {
		if a == name {
			return nil, fmt.Errorf("%s is defined in terms of itself", name)
		}
	}
	inner := sc
	inner.active = append(append([]string{}, sc.active...), name)
	inner.args = map[string]program{}
	for i, p := range def.params {
		inner.args[p] = args[i]
	}
	return compile(def.body, inner)
}

func compile(f Formula, sc scope) (program, error) {
	tree, err := parser.ParseExpr(string(f))
	if err != nil {
		return nil, fmt.Errorf("%q does not parse: %v", f, err)
	}
	p, err := sc.build(tree)
	if err != nil {
		return nil, fmt.Errorf("%q: %v", f, err)
	}
	return p, nil
}

func (sc scope) build(e ast.Expr) (program, error) {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return sc.build(e.X)

	case *ast.BasicLit:
		if e.Kind != token.INT && e.Kind != token.FLOAT {
			return nil, fmt.Errorf("%s is not a number", e.Value)
		}
		c, err := strconv.ParseFloat(e.Value, 64)
		return func([]float64) float64 { return c }, err

	case *ast.Ident:
		if p, ok := sc.args[e.Name]; ok {
			return p, nil
		}
		for i, name := range sc.vars {
			if name == e.Name {
				return func(v []float64) float64 { return v[i] }, nil
			}
		}
		if c, ok := map[string]float64{"pi": math.Pi, "tau": 2 * math.Pi, "dark": sc.dark}[e.Name]; ok {
			return func([]float64) float64 { return c }, nil
		}
		if _, ok := sc.let[e.Name]; ok {
			return sc.expand(e.Name, nil)
		}
		return nil, fmt.Errorf("unknown variable %q; available here: %s, pi, tau, dark", e.Name, strings.Join(sc.vars, ", "))

	case *ast.UnaryExpr:
		x, err := sc.build(e.X)
		if err != nil {
			return nil, err
		}
		switch e.Op {
		case token.SUB:
			return func(v []float64) float64 { return -x(v) }, nil
		case token.ADD:
			return x, nil
		case token.NOT:
			return func(v []float64) float64 { return truth(x(v) == 0) }, nil
		}
		return nil, fmt.Errorf("operator %s is not supported", e.Op)

	case *ast.BinaryExpr:
		x, err := sc.build(e.X)
		if err != nil {
			return nil, err
		}
		y, err := sc.build(e.Y)
		if err != nil {
			return nil, err
		}
		switch e.Op {
		case token.ADD:
			return func(v []float64) float64 { return x(v) + y(v) }, nil
		case token.SUB:
			return func(v []float64) float64 { return x(v) - y(v) }, nil
		case token.MUL:
			return func(v []float64) float64 { return x(v) * y(v) }, nil
		case token.QUO:
			return func(v []float64) float64 { return x(v) / y(v) }, nil
		case token.LSS:
			return func(v []float64) float64 { return truth(x(v) < y(v)) }, nil
		case token.GTR:
			return func(v []float64) float64 { return truth(x(v) > y(v)) }, nil
		case token.LEQ:
			return func(v []float64) float64 { return truth(x(v) <= y(v)) }, nil
		case token.GEQ:
			return func(v []float64) float64 { return truth(x(v) >= y(v)) }, nil
		case token.EQL:
			return func(v []float64) float64 { return truth(x(v) == y(v)) }, nil
		case token.NEQ:
			return func(v []float64) float64 { return truth(x(v) != y(v)) }, nil
		case token.LAND:
			return func(v []float64) float64 { return truth(x(v) != 0 && y(v) != 0) }, nil
		case token.LOR:
			return func(v []float64) float64 { return truth(x(v) != 0 || y(v) != 0) }, nil
		}
		return nil, fmt.Errorf("operator %s is not supported; use mod(a, b) and pow(a, b)", e.Op)

	case *ast.CallExpr:
		name, ok := e.Fun.(*ast.Ident)
		if !ok {
			return nil, fmt.Errorf("only plain function calls are supported")
		}
		args := make([]program, len(e.Args))
		for i, a := range e.Args {
			p, err := sc.build(a)
			if err != nil {
				return nil, err
			}
			args[i] = p
		}
		if _, ok := sc.let[name.Name]; ok {
			return sc.expand(name.Name, args)
		}
		fn, ok := functions[name.Name]
		if !ok {
			known := make([]string, 0, len(functions))
			for k := range functions {
				known = append(known, k)
			}
			sort.Strings(known)
			return nil, fmt.Errorf("unknown function %q; available: %s", name.Name, strings.Join(known, ", "))
		}
		if fn.args < 0 {
			if len(args) < 2 || len(args) > maxArgs {
				return nil, fmt.Errorf("%s takes 2 to %d arguments, got %d", name.Name, maxArgs, len(args))
			}
		} else if len(args) != fn.args {
			return nil, fmt.Errorf("%s takes %d arguments, got %d", name.Name, fn.args, len(args))
		}
		n := sc.noise
		return func(v []float64) float64 {
			var buf [maxArgs]float64
			for i, p := range args {
				buf[i] = p(v)
			}
			return fn.call(n, buf[:len(args)])
		}, nil
	}
	return nil, fmt.Errorf("only arithmetic, comparisons and function calls are supported")
}
