package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// inks is the whole palette, in the light and the dark version. The values
// follow the rocket scene in assets/css/custom.css: the sky and what is drawn
// on it swap with the theme, solid objects stay what they are.
var inks = map[string][2]uint32{
	"paper": {0xffffff, 0x21242c},
	"haze":  {0xe6e6e6, 0x393d47},
	"smoke": {0xb4b4b4, 0x6c717d},
	"ink":   {0x111111, 0xffffff},

	"black": {0x0b0b0c, 0x0b0b0c},
	"coal":  {0x2c2c2c, 0x2c2c2c},
	"stone": {0x6a6a6a, 0x6a6a6a},
	"ash":   {0xa8a8a8, 0xa8a8a8},
	"bone":  {0xe8e8e8, 0xe8e8e8},
	"white": {0xffffff, 0xffffff},
}

// A World is the agent's reading of one post, written as a place.
// GUIDE.md documents every field for the agent that fills it in.
type World struct {
	Post     string             `json:"post"`
	Thesis   string             `json:"thesis"`
	Metaphor string             `json:"metaphor"`
	Seed     uint64             `json:"seed"`
	Let      map[string]Formula `json:"let"`
	Light    *[3]float64        `json:"light"`
	Grain    *float64           `json:"grain"`
	Sky      Sky                `json:"sky"`
	Layers   []Layer            `json:"layers"`
	Rocket   *Rocket            `json:"rocket"`
}

type Sky struct {
	Ramp  []string `json:"ramp"`
	Tone  Formula  `json:"tone"`
	Stars int      `json:"stars"`
}

// A Layer holds exactly one of its fields.
type Layer struct {
	Planet *Planet `json:"planet"`
	Ring   *Ring   `json:"ring"`
	Swarm  *Swarm  `json:"swarm"`
	Shape  *Shape  `json:"shape"`
}

type Planet struct {
	At     [2]float64 `json:"at"`
	R      float64    `json:"r"`
	Roll   float64    `json:"roll"`
	Tip    float64    `json:"tip"`
	Spin   float64    `json:"spin"`
	Night  string     `json:"night"`
	Halo   *Halo      `json:"halo"`
	Shells []Shell    `json:"shells"`
}

type Halo struct {
	Ink      string  `json:"ink"`
	Size     float64 `json:"size"`
	Strength float64 `json:"strength"`
}

type Shell struct {
	R      float64  `json:"r"`
	Crust  Formula  `json:"crust"`
	Ramp   []string `json:"ramp"`
	Solid  Formula  `json:"solid"`
	Glow   Formula  `json:"glow"`
	Relief float64  `json:"relief"`
}

type Ring struct {
	At    [2]float64 `json:"at"`
	Inner float64    `json:"inner"`
	Outer float64    `json:"outer"`
	Tilt  float64    `json:"tilt"`
	Roll  float64    `json:"roll"`
	Tone  Formula    `json:"tone"`
	Ramp  []string   `json:"ramp"`
	Alpha Formula    `json:"alpha"`
}

type Swarm struct {
	N     int        `json:"n"`
	At    [2]float64 `json:"at"`
	Roll  float64    `json:"roll"`
	X     Formula    `json:"x"`
	Y     Formula    `json:"y"`
	Z     Formula    `json:"z"`
	R     Formula    `json:"r"`
	Tone  Formula    `json:"tone"`
	Alpha Formula    `json:"alpha"`
	Spin  Formula    `json:"spin"`
	Wide  Formula    `json:"wide"`
	Glow  Formula    `json:"glow"`
	Form  string     `json:"form"`
	Ramp  []string   `json:"ramp"`
	Link  *Link      `json:"link"`
}

type Link struct {
	To    Formula `json:"to"`
	Width float64 `json:"width"`
	Ink   string  `json:"ink"`
	Alpha float64 `json:"alpha"`
}

type Shape struct {
	At     [2]float64 `json:"at"`
	Roll   float64    `json:"roll"`
	Inside Formula    `json:"inside"`
	Tone   Formula    `json:"tone"`
	Alpha  Formula    `json:"alpha"`
	Ramp   []string   `json:"ramp"`
	Behind bool       `json:"behind"`
}

type Rocket struct {
	Path [3][2]float64 `json:"path"`
	Size float64       `json:"size"`
}

var (
	crustVars = []string{"x", "y", "z", "lat", "lon"}
	flatVars  = []string{"x", "y", "d"}
	ringVars  = []string{"d", "a"}
	swarmVars = []string{"i", "t", "h", "x", "y", "z"}
)

func loadWorld(path string) (*World, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	w := &World{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(w); err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			line := 1 + bytes.Count(raw[:syntax.Offset], []byte("\n"))
			return nil, fmt.Errorf("%s:%d: %v", path, line, err)
		}
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	return w, nil
}

// compiler resolves inks and formulas and collects every problem it meets, so
// the agent can fix a world in one pass instead of one error at a time.
type compiler struct {
	world    *World
	dark     bool
	noise    noiseField
	let      map[string]named
	problems []string
}

func (c *compiler) fail(where, format string, args ...any) {
	c.problems = append(c.problems, where+": "+fmt.Sprintf(format, args...))
}

func (c *compiler) formula(where string, f Formula, vars []string) program {
	p, err := compile(f, scope{vars: vars, noise: c.noise, dark: truth(c.dark), let: c.let})
	if err != nil {
		c.fail(where, "%v", err)
		return func([]float64) float64 { return 0 }
	}
	return p
}

func (c *compiler) ink(where, name string) rgb {
	shades, ok := inks[name]
	if !ok {
		known := make([]string, 0, len(inks))
		for k := range inks {
			known = append(known, k)
		}
		sort.Strings(known)
		c.fail(where, "%q is not an ink; the inks are %s", name, strings.Join(known, ", "))
		return rgb{}
	}
	v := shades[0]
	if c.dark {
		v = shades[1]
	}
	return rgb{toLinear(float64(v>>16&255) / 255), toLinear(float64(v>>8&255) / 255), toLinear(float64(v&255) / 255)}
}

func (c *compiler) ramp(where string, names []string) ramp {
	if len(names) == 0 {
		c.fail(where, "needs a ramp with at least one ink")
		return newRamp([]rgb{{}})
	}
	stops := make([]rgb, len(names))
	for i, n := range names {
		stops[i] = c.ink(where, n)
	}
	return newRamp(stops)
}

func (c *compiler) checkStory() {
	w := c.world
	if len(strings.Fields(w.Thesis)) < 5 {
		c.fail("thesis", "say in one sentence what the post argues")
	}
	if len(strings.Fields(w.Metaphor)) < 5 {
		c.fail("metaphor", "say in one sentence how the picture shows the thesis")
	}
	if len(w.Layers) == 0 {
		c.fail("layers", "a world needs at least one layer")
	}
	if w.Rocket == nil {
		c.fail("rocket", "every world has the rocket in it; it is the blog's signature")
	}
}
