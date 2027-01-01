package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormula(t *testing.T) {
	let, err := parseLet(map[string]Formula{"twice(a)": "a*2", "far": "twice(x) + y", "loop": "loop + 1"})
	if err != nil {
		t.Fatal(err)
	}
	sc := scope{vars: []string{"x", "y"}, noise: noiseField{1}, dark: 1, let: let}
	for f, want := range map[Formula]float64{
		"1 + 2*x":                     7,
		"choose(1, 5, 6, 7)":          6,
		"choose(9, 5, 6, 7)":          7,
		"pick(dark, x, y)":            3,
		"far":                         10,
		"twice(twice(y))":             16,
		"-y / 2":                      -2,
		"pick(x > y, 10, 20)":         20,
		"!(x < y) || y == 4":          1,
		"mod(-1, 3)":                  2,
		"hypot(x, y)":                 5,
		"smoothstep(0, 1, 0.5)":       0.5,
		"box(5, 0, x, 1)":             2,
		"segment(0, 2, -1, 0, 1, 0)":  2,
		"cos(pi) + clamp(y, 0, 1)":    0,
		"rand(1, 2) - rand(1.0, 2.0)": 0,
	} {
		p, err := compile(f, sc)
		if err != nil {
			t.Errorf("%s: %v", f, err)
		} else if got := p([]float64{3, 4}); math.Abs(got-want) > 1e-9 {
			t.Errorf("%s = %v, want %v", f, got, want)
		}
	}
	for f, want := range map[Formula]string{
		"1 +":                     "does not parse",
		"loop":                    "in terms of itself",
		"twice(1, 2)":             "takes 1 arguments, got 2",
		"choose(1)":               "takes 2 to 16",
		"q * 2":                   "available here: x, y",
		"sine(x)":                 "unknown function",
		"pow(x)":                  "takes 2 arguments, got 1",
		"x ^ 2":                   "use mod(a, b) and pow(a, b)",
		`"text"`:                  "not a number",
		"func() int {return 1}()": "only plain function calls",
	} {
		if _, err := compile(f, sc); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v, want one containing %q", f, err, want)
		}
	}
}

func TestNoiseStaysInRange(t *testing.T) {
	n := noiseField{5}
	for i := 0; i < 20000; i++ {
		x := float64(i)*0.371 - 3000
		if v := n.fbm(x, x*0.7, -x*0.3, 5); v < 0 || v > 1 {
			t.Fatalf("fbm at %v = %v", x, v)
		}
	}
}

func TestEveryWorldRenders(t *testing.T) {
	files, _ := filepath.Glob("worlds/*.json")
	if len(files) == 0 {
		t.Fatal("no worlds found")
	}
	for _, f := range files {
		w, err := loadWorld(f)
		if err != nil {
			t.Error(err)
			continue
		}
		if w.Post+".json" != filepath.Base(f) {
			t.Errorf("%s belongs to post %q", f, w.Post)
		}
		if _, err := render(w, 160, false); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func TestAllProblemsAreReportedTogether(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.json")
	os.WriteFile(path, []byte(`{"post": "p", "thesis": "short", "sky": {"ramp": ["nope"]},
		"layers": [{"planet": {"r": 0.3, "night": "black", "shells": [{"crust": "zap(x)", "ramp": ["white"]}]}}, {}]}`), 0o644)
	w, err := loadWorld(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = render(w, 160, true)
	if err == nil {
		t.Fatal("expected problems")
	}
	for _, want := range []string{"thesis:", "metaphor:", "rocket:", `"nope"`, `"zap"`, "layers[1]: needs exactly one"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %s in:\n%v", want, err)
		}
	}
}

func TestGuideNamesEveryFunction(t *testing.T) {
	_, section, _ := strings.Cut(guide, "## Formulas")
	for name := range functions {
		if !strings.Contains(section, name) {
			t.Errorf("GUIDE.md does not mention %s", name)
		}
	}
}
