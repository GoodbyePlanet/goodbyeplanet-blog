package main

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"strings"
	"sync"
)

// The picture is 16:9. Coordinates have their origin in the centre, y points
// up, and the height is 1, so x runs from -0.889 to 0.889.
const aspect = 16.0 / 9

// canvas is supersampled linear light. cover remembers where planets are, so
// that later layers can pass behind them.
type canvas struct {
	w, h, ss int
	unit     float64 // samples per unit of height
	pix      []rgb
	cover    []float32
	bodies   []sphere
	grain    float64
	noise    noiseField
	light    [3]float64
}

type sphere struct{ x, y, r float64 }

func radians(deg float64) float64 { return deg * math.Pi / 180 }

func (c *canvas) point(px, py int) (x, y float64) {
	return (float64(px) + 0.5 - float64(c.w)/2) / c.unit, (float64(c.h)/2 - float64(py) - 0.5) / c.unit
}

// speck is the print grain, in -0.5..0.5. Its cells are sized relative to the
// picture, so a small preview and the final image share the same texture.
func (c *canvas) speck(px, py int, salt int64) float64 {
	cell := c.unit / 720
	return c.noise.rand(int64(float64(px)/cell), int64(float64(py)/cell), 1000+salt) - 0.5
}

// each runs paint for every sample in a box given in picture coordinates, rows
// in parallel. newPaint is called once per worker to give it private scratch.
func (c *canvas) each(x0, y0, x1, y1 float64, newPaint func() func(px, py int, x, y float64)) {
	bound := func(v float64, hi int) int { return int(clamp(v, 0, float64(hi))) }
	left, right := bound(x0*c.unit+float64(c.w)/2-1, c.w), bound(x1*c.unit+float64(c.w)/2+2, c.w)
	top, bottom := bound(float64(c.h)/2-y1*c.unit-1, c.h), bound(float64(c.h)/2-y0*c.unit+2, c.h)
	workers := runtime.NumCPU()
	if (right-left)*(bottom-top) < 20000 {
		workers = 1
	}
	var wg sync.WaitGroup
	for k := 0; k < workers; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			paint := newPaint()
			for py := top + k; py < bottom; py += workers {
				for px := left; px < right; px++ {
					x, y := c.point(px, py)
					paint(px, py, x, y)
				}
			}
		}()
	}
	wg.Wait()
}

func (c *canvas) everywhere(newPaint func() func(px, py int, x, y float64)) {
	c.each(-aspect/2, -0.5, aspect/2, 0.5, newPaint)
}

func (c *canvas) blend(px, py int, col rgb, alpha float64) {
	p := &c.pix[py*c.w+px]
	*p = p.mix(col, clamp(alpha, 0, 1))
}

func rotate(x, y, angle float64) (float64, float64) {
	s, k := math.Sincos(angle)
	return x*k - y*s, x*s + y*k
}

// render paints the light or the dark version of a world.
func render(w *World, width int, dark bool) (*image.NRGBA, error) {
	c := &compiler{world: w, dark: dark, noise: noiseField{w.Seed + 1}}
	c.checkStory()
	let, err := parseLet(w.Let)
	if err != nil {
		c.fail("let", "%v", err)
	}
	c.let = let

	const ss = 3
	height := int(math.Round(float64(width) / aspect))
	cv := &canvas{w: width * ss, h: height * ss, ss: ss, noise: c.noise, grain: 0.5, light: [3]float64{-0.6, 0.5, 0.6}}
	cv.unit = float64(cv.h)
	if w.Grain != nil {
		cv.grain = *w.Grain
	}
	if w.Light != nil {
		cv.light = *w.Light
	}
	l := cv.light
	norm := math.Sqrt(l[0]*l[0] + l[1]*l[1] + l[2]*l[2])
	if norm == 0 {
		c.fail("light", "needs a direction, [0, 0, 0] has none")
	}
	cv.light = [3]float64{l[0] / norm, l[1] / norm, l[2] / norm}

	// Compile every layer before painting any, so that errors arrive together.
	jobs := []func(){c.sky(cv, w.Sky)}
	for i, layer := range w.Layers {
		set := 0
		if layer.Planet != nil {
			set++
			jobs = append(jobs, c.planet(cv, fmt.Sprintf("layers[%d].planet", i), layer.Planet))
		}
		if layer.Ring != nil {
			set++
			jobs = append(jobs, c.ring(cv, fmt.Sprintf("layers[%d].ring", i), layer.Ring))
		}
		if layer.Swarm != nil {
			set++
			jobs = append(jobs, c.swarm(cv, fmt.Sprintf("layers[%d].swarm", i), layer.Swarm))
		}
		if layer.Shape != nil {
			set++
			jobs = append(jobs, c.shape(cv, fmt.Sprintf("layers[%d].shape", i), layer.Shape))
		}
		if set != 1 {
			c.fail(fmt.Sprintf("layers[%d]", i), "needs exactly one of planet, ring, swarm, shape")
		}
	}
	if w.Rocket != nil {
		jobs = append(jobs, c.rocket(cv, w.Rocket))
	}
	if len(c.problems) > 0 {
		return nil, fmt.Errorf("this world has %d problem(s):\n  - %s", len(c.problems), strings.Join(c.problems, "\n  - "))
	}

	cv.pix = make([]rgb, cv.w*cv.h)
	cv.cover = make([]float32, cv.w*cv.h)
	for _, paint := range jobs {
		paint()
	}
	return cv.develop(width, height), nil
}

// develop averages the samples and adds the final film grain.
func (c *canvas) develop(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			var sum rgb
			for j := 0; j < c.ss; j++ {
				for i := 0; i < c.ss; i++ {
					sum = sum.add(c.pix[(y*c.ss+j)*c.w+x*c.ss+i])
				}
			}
			sum = sum.scale(1 / float64(c.ss*c.ss))
			g := c.speck(x*c.ss, y*c.ss, 1) * c.grain * 0.05
			o := img.PixOffset(x, y)
			for k, v := range [3]float64{sum.r, sum.g, sum.b} {
				img.Pix[o+k] = uint8(clamp(toSRGB(v)+g, 0, 1)*255 + 0.5)
			}
			img.Pix[o+3] = 255
		}
	}
	return img
}

func (c *compiler) sky(cv *canvas, s Sky) func() {
	// Without a ramp, the sky is the one behind the rocket in the sidebar.
	if len(s.Ramp) == 0 {
		s.Ramp = []string{"haze", "paper"}
	}
	tone := c.formula("sky.tone", s.Tone.or("hypot(x*0.8, y + 0.3)*1.4"), flatVars[:2])
	colors := c.ramp("sky", s.Ramp)
	star := c.ink("sky", "ink")
	return func() {
		cv.everywhere(func() func(int, int, float64, float64) {
			v := make([]float64, 2)
			return func(px, py int, x, y float64) {
				v[0], v[1] = x, y
				cv.pix[py*cv.w+px] = colors.at(tone(v) + cv.speck(px, py, 2)*cv.grain*0.16)
			}
		})
		for i := int64(0); i < int64(s.Stars); i++ {
			x, y := (cv.noise.rand(i, 1, 5)-0.5)*aspect, cv.noise.rand(i, 2, 5)-0.5
			m := cv.noise.rand(i, 3, 5)
			cv.disc(x, y, 0.0008+0.0024*m*m*m*m, star, 0.25+0.75*m*m)
		}
	}
}

func (c *canvas) disc(x, y, r float64, col rgb, alpha float64) {
	c.each(x-r, y-r, x+r, y+r, func() func(int, int, float64, float64) {
		return func(px, py int, qx, qy float64) {
			if a := clamp((r-math.Hypot(qx-x, qy-y))*c.unit+0.5, 0, 1); a > 0 {
				c.blend(px, py, col, a*alpha)
			}
		}
	})
}

type shell struct {
	r, relief          float64
	crust, solid, glow program
	colors             ramp
}

func (c *compiler) planet(cv *canvas, where string, p *Planet) func() {
	if p.R <= 0 {
		c.fail(where+".r", "must be positive")
	}
	if len(p.Shells) == 0 {
		c.fail(where+".shells", "a planet needs at least one shell")
	}
	if p.Night == "" {
		p.Night = "black"
	}
	night := c.ink(where+".night", p.Night)
	var halo rgb
	if p.Halo != nil {
		halo = c.ink(where+".halo.ink", p.Halo.Ink)
	}
	shells := make([]shell, len(p.Shells))
	for i, s := range p.Shells {
		at := fmt.Sprintf("%s.shells[%d]", where, i)
		if s.R == 0 {
			s.R = 1
		}
		if s.R < 0 || s.R > 1 || i > 0 && s.R >= shells[i-1].r {
			c.fail(at+".r", "shells go from the outside in, each smaller than the one before, within 0..1")
		}
		shells[i] = shell{
			r: s.R, relief: s.Relief,
			crust:  c.formula(at+".crust", s.Crust.or("0.5"), crustVars),
			solid:  c.formula(at+".solid", s.Solid.or("1"), crustVars),
			glow:   c.formula(at+".glow", s.Glow.or("0"), crustVars),
			colors: c.ramp(at, s.Ramp),
		}
	}
	roll, tip, spin := radians(p.Roll), radians(p.Tip), radians(p.Spin)
	light := cv.light

	return func() {
		if p.Halo != nil {
			reach := p.R * (1 + p.Halo.Size)
			cv.each(p.At[0]-reach, p.At[1]-reach, p.At[0]+reach, p.At[1]+reach, func() func(int, int, float64, float64) {
				return func(px, py int, x, y float64) {
					dx, dy := x-p.At[0], y-p.At[1]
					d := math.Hypot(dx, dy)
					t := clamp(1-(d-p.R)/(reach-p.R), 0, 1)
					facing := 0.55 + 0.45*(dx*light[0]+dy*light[1])/math.Max(d, 1e-9)
					a := t * t * t * facing * p.Halo.Strength
					cv.blend(px, py, halo, a*(1+cv.speck(px, py, 3)*cv.grain))
				}
			})
		}
		cv.each(p.At[0]-p.R, p.At[1]-p.R, p.At[0]+p.R, p.At[1]+p.R, func() func(int, int, float64, float64) {
			v := make([]float64, len(crustVars))
			// place loads the formula variables for a direction seen from the camera.
			place := func(x, y, z float64) {
				x, y = rotate(x, y, -roll)
				y, z = rotate(y, z, -tip)
				z, x = rotate(z, x, -spin)
				v[0], v[1], v[2] = x, y, z
				v[3], v[4] = math.Asin(clamp(y, -1, 1)), math.Atan2(x, z)
			}
			shadowed := func(x, y, z float64) bool {
				b := x*light[0] + y*light[1] + z*light[2]
				for i := range shells {
					s := &shells[i]
					disc := b*b - (x*x + y*y + z*z) + s.r*s.r
					if disc <= 0 {
						continue
					}
					root := math.Sqrt(disc)
					for _, t := range [2]float64{-b - root, -b + root} {
						if t > 1e-4 {
							place((x+t*light[0])/s.r, (y+t*light[1])/s.r, (z+t*light[2])/s.r)
							if s.solid(v) > 0 {
								return true
							}
						}
					}
				}
				return false
			}
			return func(px, py int, sx, sy float64) {
				x, y := (sx-p.At[0])/p.R, (sy-p.At[1])/p.R
				rho := x*x + y*y
				if rho >= 1 {
					return
				}
				hit, side, z := -1, 1.0, 0.0
				for k := 0; k < 2*len(shells) && hit < 0; k++ {
					i, sgn := k, 1.0
					if k >= len(shells) {
						i, sgn = 2*len(shells)-1-k, -1.0
					}
					r := shells[i].r
					if rho >= r*r {
						continue
					}
					zz := sgn * math.Sqrt(r*r-rho)
					place(x/r, y/r, zz/r)
					if shells[i].solid(v) > 0 {
						hit, side, z = i, sgn, zz
					}
				}
				if hit < 0 {
					return
				}
				s := &shells[hit]
				nx, ny, nz := x/s.r, y/s.r, z/s.r
				place(nx, ny, nz)
				tone := s.crust(v)
				glow := clamp(s.glow(v), 0, 1)
				hx, hy, hz := nx*side, ny*side, nz*side
				if s.relief != 0 {
					const e = 0.012
					place(nx+e, ny, nz)
					gx := s.crust(v) - tone
					place(nx, ny+e, nz)
					gy := s.crust(v) - tone
					hx -= gx * s.relief / e * 0.1
					hy -= gy * s.relief / e * 0.1
					l := math.Sqrt(hx*hx + hy*hy + hz*hz)
					hx, hy, hz = hx/l, hy/l, hz/l
				}
				lit := hx*light[0] + hy*light[1] + hz*light[2]
				if lit > 0 && len(shells)+int(1-side) > 1 && shadowed(x, y, z) {
					lit = 0
				}
				grit := cv.speck(px, py, 4) * cv.grain
				body := s.colors.at(tone + grit*0.14)
				day := smoothstep(-0.05, 0.85, lit+grit*0.42)
				col := night.mix(body, 0.06+0.94*day)
				if side < 0 && hit+1 < len(shells) {
					// A glowing core lights the inside of the shells around it.
					core := &shells[len(shells)-1]
					place(nx, ny, nz)
					if g := clamp(core.glow(v), 0, 1); g > 0 {
						warm := core.colors.at(0.8)
						k := g * clamp(0.55+grit*0.5, 0, 1)
						col = col.mix(rgb{warm.r * (0.3 + body.r), warm.g * (0.3 + body.g), warm.b * (0.3 + body.b)}, k)
					}
				}
				col = col.mix(body, glow)
				if p.Halo != nil && side > 0 && hit == 0 {
					rim := math.Pow(1-nz, 2.5) * clamp(lit+0.35, 0, 1) * p.Halo.Strength
					col = col.mix(halo, clamp(rim, 0, 0.9))
				}
				o := py*cv.w + px
				cv.pix[o], cv.cover[o] = col, 1
			}
		})
		cv.bodies = append(cv.bodies, sphere{p.At[0], p.At[1], p.R})
	}
}

func (c *compiler) ring(cv *canvas, where string, r *Ring) func() {
	if r.Inner < 0 || r.Outer <= r.Inner {
		c.fail(where, "needs 0 <= inner < outer")
	}
	if math.Abs(r.Tilt) >= 90 {
		c.fail(where+".tilt", "must stay below 90: 0 faces us, 90 would be edge-on and invisible")
	}
	tone := c.formula(where+".tone", r.Tone.or("d"), ringVars)
	alpha := c.formula(where+".alpha", r.Alpha.or("1"), ringVars)
	colors := c.ramp(where, r.Ramp)
	roll, squash, lift := radians(r.Roll), math.Cos(radians(r.Tilt)), math.Sin(radians(r.Tilt))
	return func() {
		o := r.Outer
		cv.each(r.At[0]-o, r.At[1]-o, r.At[0]+o, r.At[1]+o, func() func(int, int, float64, float64) {
			v := make([]float64, 2)
			return func(px, py int, sx, sy float64) {
				x, y := rotate(sx-r.At[0], sy-r.At[1], -roll)
				z := -y / squash * lift // the upper half of the ring is the far one
				y /= squash
				d := math.Hypot(x, y)
				if d < r.Inner || d > r.Outer {
					return
				}
				v[0], v[1] = (d-r.Inner)/(r.Outer-r.Inner), math.Atan2(y, x)
				a := alpha(v)
				if z < 0 {
					a *= 1 - float64(cv.cover[py*cv.w+px])
				}
				if a <= 0 {
					return
				}
				grit := cv.speck(px, py, 6) * cv.grain
				col := colors.at(tone(v) + grit*0.14)
				for _, b := range cv.bodies {
					dx, dy := sx-b.x, sy-b.y
					along := dx*cv.light[0] + dy*cv.light[1] + z*cv.light[2]
					off := dx*dx + dy*dy + z*z - along*along
					if along < 0 && off < b.r*b.r {
						col = col.scale(0.22 + grit*0.1)
						break
					}
				}
				cv.blend(px, py, col, a)
			}
		})
	}
}

func (c *compiler) shape(cv *canvas, where string, s *Shape) func() {
	if s.Inside == "" {
		c.fail(where+".inside", "is required: a formula that is above 0 where the shape is")
		return nil
	}
	inside := c.formula(where+".inside", s.Inside, flatVars[:2])
	tone := c.formula(where+".tone", s.Tone.or("0.5"), flatVars)
	alpha := c.formula(where+".alpha", s.Alpha.or("1"), flatVars)
	colors := c.ramp(where, s.Ramp)
	roll := radians(s.Roll)
	return func() {
		cv.everywhere(func() func(int, int, float64, float64) {
			v := make([]float64, 3)
			return func(px, py int, sx, sy float64) {
				v[0], v[1] = rotate(sx-s.At[0], sy-s.At[1], -roll)
				if v[2] = inside(v); !(v[2] > 0) {
					return
				}
				a := alpha(v)
				if s.Behind {
					a *= 1 - float64(cv.cover[py*cv.w+px])
				}
				cv.blend(px, py, colors.at(tone(v)+cv.speck(px, py, 7)*cv.grain*0.16), a)
			}
		})
	}
}

type mote struct {
	x, y, z, r, tone, alpha, spin, wide, glow float64
}

func (c *compiler) swarm(cv *canvas, where string, s *Swarm) func() {
	if s.N < 1 || s.N > 20000 {
		c.fail(where+".n", "must be within 1..20000")
	}
	form := s.Form
	switch form {
	case "":
		form = "dot"
	case "dot", "ball", "box", "diamond", "hoop":
	default:
		c.fail(where+".form", "%q is not one of dot, ball, box, diamond, hoop", form)
	}
	get := func(name string, f Formula, fallback string) program {
		return c.formula(where+"."+name, f.or(fallback), swarmVars)
	}
	x, y, z := get("x", s.X, "0"), get("y", s.Y, "0"), get("z", s.Z, "1")
	r, tone, alpha := get("r", s.R, "0.005"), get("tone", s.Tone, "t"), get("alpha", s.Alpha, "1")
	spin, wide, glow := get("spin", s.Spin, "0"), get("wide", s.Wide, "1"), get("glow", s.Glow, "0")
	colors := c.ramp(where, s.Ramp)
	to := get("link.to", "", "-1")
	var thread rgb
	if s.Link != nil {
		to = get("link.to", s.Link.To, "i - 1")
		thread = c.ink(where+".link.ink", s.Link.Ink)
		if s.Link.Width <= 0 {
			c.fail(where+".link.width", "must be positive, 0.002 is a fine line")
		}
	}
	roll := radians(s.Roll)

	return func() {
		motes := make([]mote, s.N)
		targets := make([]int, s.N)
		for i := range motes {
			t := 0.0
			if s.N > 1 {
				t = float64(i) / float64(s.N-1)
			}
			v := []float64{float64(i), t, cv.noise.rand(int64(i), 0, 11), 0, 0, 1}
			v[3] = x(v)
			v[4] = y(v)
			v[5] = z(v)
			m := mote{z: v[5], r: r(v), tone: tone(v), alpha: clamp(alpha(v), 0, 1), spin: spin(v), wide: wide(v), glow: glow(v)}
			m.x, m.y = rotate(v[3], v[4], roll)
			m.x, m.y = m.x+s.At[0], m.y+s.At[1]
			motes[i], targets[i] = m, int(clamp(to(v), -1, float64(s.N)))
		}
		for i, m := range motes {
			if s.Link == nil || targets[i] < 0 || targets[i] >= s.N || targets[i] == i {
				continue
			}
			o := motes[targets[i]]
			w, a := s.Link.Width, s.Link.Alpha
			if a == 0 {
				a = 1
			}
			a *= math.Min(m.alpha, o.alpha)
			bx, by := o.x-m.x, o.y-m.y
			cv.each(math.Min(m.x, o.x)-w, math.Min(m.y, o.y)-w, math.Max(m.x, o.x)+w, math.Max(m.y, o.y)+w, func() func(int, int, float64, float64) {
				return func(px, py int, qx, qy float64) {
					h := clamp(((qx-m.x)*bx+(qy-m.y)*by)/(bx*bx+by*by), 0, 1)
					k := clamp((w/2-math.Hypot(qx-m.x-bx*h, qy-m.y-by*h))*cv.unit+0.5, 0, 1)
					if k > 0 {
						if lerp(m.z, o.z, h) < 0 {
							k *= 1 - float64(cv.cover[py*cv.w+px])
						}
						cv.blend(px, py, thread, k*a)
					}
				}
			})
		}
		for _, m := range motes {
			cv.mote(m, form, colors)
		}
	}
}

func (c *canvas) mote(m mote, form string, colors ramp) {
	if !(m.r > 0) || m.alpha <= 0 {
		return
	}
	col := colors.at(m.tone)
	long := m.r * math.Max(1, math.Abs(m.wide)) * math.Sqrt2
	reach := long + m.r*math.Max(m.glow, 0)
	c.each(m.x-reach, m.y-reach, m.x+reach, m.y+reach, func() func(int, int, float64, float64) {
		return func(px, py int, sx, sy float64) {
			dx, dy := rotate(sx-m.x, sy-m.y, -m.spin)
			d := math.Hypot(dx, dy) - m.r
			switch form {
			case "box":
				ex, ey := math.Abs(dx)-m.r*m.wide, math.Abs(dy)-m.r
				d = math.Hypot(math.Max(ex, 0), math.Max(ey, 0)) + math.Min(math.Max(ex, ey), 0)
			case "diamond":
				d = (math.Abs(dx)/math.Max(m.wide, 1e-6) + math.Abs(dy) - m.r) * 0.707
			case "hoop":
				d = math.Abs(d+m.r*0.12) - m.r*0.12
			}
			show := m.alpha
			if m.z < 0 {
				show *= 1 - float64(c.cover[py*c.w+px])
			}
			if m.glow > 0 && d > 0 {
				k := clamp(1-d/(m.r*m.glow), 0, 1)
				c.blend(px, py, col, k*k*k*0.55*show*(1+c.speck(px, py, 8)*c.grain))
			}
			a := clamp(0.5-d*c.unit, 0, 1)
			if a <= 0 {
				return
			}
			body := col
			if form == "ball" {
				nx, ny := dx/m.r, dy/m.r
				nz := math.Sqrt(math.Max(0, 1-nx*nx-ny*ny))
				nx, ny = rotate(nx, ny, m.spin)
				lit := nx*c.light[0] + ny*c.light[1] + nz*c.light[2]
				body = col.scale(0.1 + 0.9*smoothstep(-0.1, 0.9, lit+c.speck(px, py, 9)*c.grain*0.4))
			}
			c.blend(px, py, body, a*show)
		}
	})
}

// rocket draws the signature: the reader, leaving. Its path is a curve from
// the first point past the second to the third, where the rocket is.
func (c *compiler) rocket(cv *canvas, r *Rocket) func() {
	hull, accent, trail := c.ink("rocket", "ink"), c.ink("rocket", "smoke"), c.ink("rocket", "ink")
	window := c.ink("rocket", "paper")
	size := r.Size
	if size == 0 {
		size = 0.05
	}
	a, b, e := r.Path[0], r.Path[1], r.Path[2]
	tx, ty := e[0]-b[0], e[1]-b[1]
	if math.Hypot(tx, ty) < 1e-6 {
		c.fail("rocket.path", "the last two points must differ, they give the heading")
	}
	heading := math.Atan2(ty, tx) - math.Pi/2

	return func() {
		const steps = 900
		for i := 0; i < steps; i++ {
			t := float64(i) / (steps - 1)
			u := 1 - t
			x := u*u*a[0] + 2*u*t*b[0] + t*t*e[0]
			y := u*u*a[1] + 2*u*t*b[1] + t*t*e[1]
			cv.disc(x, y, size*(0.02+0.10*t*t), trail, 0.02+0.3*t*t)
		}
		cv.each(e[0]-2*size, e[1]-2*size, e[0]+2*size, e[1]+2*size, func() func(int, int, float64, float64) {
			return func(px, py int, sx, sy float64) {
				x, y := rotate(sx-e[0], sy-e[1], -heading)
				x, y = math.Abs(x)/size, y/size
				side := 1.0
				if rx, _ := rotate(sx-e[0], sy-e[1], -heading); rx > 0 {
					side = 0.72
				}
				body := 0.30 + 0.9 - math.Hypot(x+0.9, (y-0.05)*0.85) // two arcs meeting in a nose
				switch {
				case body > 0 && y > -0.62:
					switch d := math.Hypot(x, y-0.22); {
					case d < 0.14:
						cv.blend(px, py, window, 1)
					case y > 0.62 || y < -0.5:
						cv.blend(px, py, accent.scale(side), 1)
					default:
						cv.blend(px, py, hull.scale(side), 1)
					}
				case y > -0.8 && y < -0.15 && x < 0.2+(-0.15-y)*0.6 && y > -0.8+x*0.25:
					cv.blend(px, py, accent.scale(side), 1)
				case y <= -0.62 && y > -1.25 && x < 0.15*(y+1.25)/0.63:
					cv.blend(px, py, trail, 1)
				}
			}
		})
	}
}
