package main

import "math"

// rgb is linear light. Mixing happens in linear light, ramps in OKLab.
type rgb struct{ r, g, b float64 }

func (a rgb) mix(b rgb, t float64) rgb {
	return rgb{lerp(a.r, b.r, t), lerp(a.g, b.g, t), lerp(a.b, b.b, t)}
}

func (a rgb) scale(k float64) rgb { return rgb{a.r * k, a.g * k, a.b * k} }
func (a rgb) add(b rgb) rgb       { return rgb{a.r + b.r, a.g + b.g, a.b + b.b} }

func toLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func toSRGB(c float64) float64 {
	c = clamp(c, 0, 1)
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

func toLab(c rgb) [3]float64 {
	l := math.Cbrt(0.4122214708*c.r + 0.5363325363*c.g + 0.0514459929*c.b)
	m := math.Cbrt(0.2119034982*c.r + 0.6806995451*c.g + 0.1073969566*c.b)
	s := math.Cbrt(0.0883024619*c.r + 0.2817188376*c.g + 0.6299787005*c.b)
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

func fromLab(c [3]float64) rgb {
	l := c[0] + 0.3963377774*c[1] + 0.2158037573*c[2]
	m := c[0] - 0.1055613458*c[1] - 0.0638541728*c[2]
	s := c[0] - 0.0894841775*c[1] - 1.2914855480*c[2]
	l, m, s = l*l*l, m*m*m, s*s*s
	return rgb{
		math.Max(0, 4.0767416621*l-3.3077115913*m+0.2309699292*s),
		math.Max(0, -1.2684380046*l+2.6097574011*m-0.3413193965*s),
		math.Max(0, -0.0041960863*l-0.7034186147*m+1.7076147010*s),
	}
}

// ramp is a precomputed gradient through evenly spaced inks.
type ramp []rgb

func newRamp(stops []rgb) ramp {
	const size = 1024
	r := make(ramp, size)
	for i := range r {
		p := float64(i) / (size - 1) * float64(len(stops)-1)
		k := int(p)
		if k >= len(stops)-1 {
			r[i] = stops[len(stops)-1]
			continue
		}
		a, b, t := toLab(stops[k]), toLab(stops[k+1]), p-float64(k)
		r[i] = fromLab([3]float64{lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)})
	}
	return r
}

func (r ramp) at(t float64) rgb { return r[int(clamp(t, 0, 1)*float64(len(r)-1))] }
