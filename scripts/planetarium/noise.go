package main

import "math"

// noiseField is seeded, lattice-based noise. Everything it returns is in 0..1.
type noiseField struct{ seed uint64 }

func (n noiseField) hash(x, y, z int64) uint64 {
	h := n.seed*0x9E3779B97F4A7C15 ^ uint64(x)*0xBF58476D1CE4E5B9 ^ uint64(y)*0x94D049BB133111EB ^ uint64(z)*0xD6E8FEB86659FD93
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	return h ^ h>>31
}

func (n noiseField) rand(x, y, z int64) float64 {
	return float64(n.hash(x, y, z)>>11) / (1 << 53)
}

func fade(t float64) float64       { return t * t * t * (t*(t*6-15) + 10) }
func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func clamp(x, lo, hi float64) float64 {
	if x != x { // NaN: a formula divided by zero; treat it as the low end
		return lo
	}
	return math.Min(math.Max(x, lo), hi)
}

func smoothstep(a, b, x float64) float64 {
	t := clamp((x-a)/(b-a), 0, 1)
	return t * t * (3 - 2*t)
}

func (n noiseField) noise(x, y, z float64) float64 {
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	dx, dy, dz := x-fx, y-fy, z-fz
	grad := func(a, b, c int64) float64 {
		h := n.hash(ix+a, iy+b, iz+c)
		u, v, w := dx-float64(a), dy-float64(b), dz-float64(c)
		if h&1 != 0 {
			u = -u
		}
		if h&2 != 0 {
			v = -v
		}
		if h&4 != 0 {
			w = -w
		}
		switch (h >> 3) % 3 {
		case 0:
			return u + v
		case 1:
			return v + w
		}
		return u + w
	}
	u, v, w := fade(dx), fade(dy), fade(dz)
	near := lerp(lerp(grad(0, 0, 0), grad(1, 0, 0), u), lerp(grad(0, 1, 0), grad(1, 1, 0), u), v)
	far := lerp(lerp(grad(0, 0, 1), grad(1, 0, 1), u), lerp(grad(0, 1, 1), grad(1, 1, 1), u), v)
	return clamp(0.5+0.62*lerp(near, far, w), 0, 1)
}

func (n noiseField) fbm(x, y, z, octaves float64) float64 {
	sum, amp, total := 0.0, 1.0, 0.0
	for o := 0; o < int(clamp(octaves, 1, 8)); o++ {
		sum += amp * n.noise(x, y, z)
		total += amp
		x, y, z, amp = x*2+17.3, y*2-9.1, z*2+4.7, amp*0.5
	}
	return sum / total
}

// cells returns the distance to the nearest feature point, the gap between the
// nearest two (0 on a cell border), and a random id for the nearest cell.
func (n noiseField) cells(x, y, z float64) (near, border, id float64) {
	ix, iy, iz := int64(math.Floor(x)), int64(math.Floor(y)), int64(math.Floor(z))
	f1, f2 := math.Inf(1), math.Inf(1)
	for a := int64(-1); a <= 1; a++ {
		for b := int64(-1); b <= 1; b++ {
			for c := int64(-1); c <= 1; c++ {
				h := n.hash(ix+a, iy+b, iz+c)
				px := float64(ix+a) + float64(h&0xFFFF)/65535
				py := float64(iy+b) + float64(h>>16&0xFFFF)/65535
				pz := float64(iz+c) + float64(h>>32&0xFFFF)/65535
				d := math.Sqrt((px-x)*(px-x) + (py-y)*(py-y) + (pz-z)*(pz-z))
				if d < f1 {
					f1, f2, id = d, f1, float64(h>>48)/65535
				} else if d < f2 {
					f2 = d
				}
			}
		}
	}
	return f1, f2 - f1, id
}
