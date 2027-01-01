# Planetarium: turn a post into a planet

Every post on GoodbyePlanet gets a thumbnail that shows a world the reader is
just leaving. You read the post and design the world; the program paints it, in
black and white, once for the light and once for the dark theme of the site.

## How to work

1. **Read the whole post**, `content/post/<post>/index.md`. Not just the title.
2. **Write the thesis**: one sentence with what the post argues. "It is about
   caching" is a topic. "Only what comes after the matching prefix has to be
   computed again" is a thesis.
3. **Find the metaphor**: what would a planet look like if that sentence were a
   law of nature there? Look for the verb in the thesis (freezes, falls back,
   gathers, escapes, splits) and make that the one thing that happens in the
   picture. Use real numbers from the post where you can: 20 requests become 20
   moons.
4. **Look at the neighbours** in `scripts/planetarium/worlds/`. They are working
   examples; `preview` them to see what they look like. Do not repeat their
   composition.
5. **Write** `scripts/planetarium/worlds/<post>.json`.
6. **Preview, look, fix.** Run the command and open the PNG it prints. It shows the
   light version, the dark version, and both at the size of a card. Judge all four with the checklist below. Each preview
   overwrites the last; copy one you want to compare with. Expect two to four rounds.

       go -C scripts/planetarium run . preview <post>

7. **Publish** when it is right. This writes `featured-image.webp` and
   `featured-image-dark.webp` into the post. The post grid and the
   top of the post page pick them up by themselves and swap them with the theme, so
   do not add them to the post's text.

       go -C scripts/planetarium run . publish <post>

If you cannot view images, say so to the user and hand over the preview path
instead of publishing something nobody has looked at.

## Checklist

- At 350px wide, the size of a card, is there one clear subject?
- Could this picture belong to a different post? Then the metaphor is too vague.
- Does it tell the truth? The missing piece fits the hole, the counts match.
- One contrast does the work: solid and hollow, whole and broken, one and many.
- Without colour, kinds differ by form, texture or fill. Dots against rings reads;
  two similar greys do not.
- Does it work in both themes? Nothing important may vanish into either sky.
- No letters, logos or icons. The card already prints the title.
- A white core looks like a hole in the light version. Give it texture.
- Nothing important within 0.04 of an edge, and nothing covers the rocket.

## The world file

Coordinates: the centre is `[0, 0]`, y points up, the height is 1. So y runs from
-0.5 to 0.5 and x from -0.889 to 0.889. Angles in fields are degrees,
counter-clockwise; angles in formulas are radians.

```json
{
  "post": "my-post",
  "thesis": "One sentence.",
  "metaphor": "One sentence on how the picture shows it.",
  "seed": 1,
  "light": [-0.6, 0.5, 0.6],
  "grain": 0.5,
  "sky": { "stars": 120 },
  "layers": [
    { "planet": { "at": [0, 0], "r": 0.35,
                  "shells": [ { "crust": "fbm(x*3, y*3, z*3, 5)", "ramp": ["black", "stone", "bone"] } ] } }
  ],
  "rocket": { "path": [[0.2, 0.1], [0.5, 0.15], [0.7, 0.35]], "size": 0.045 }
}
```

`post`, `thesis`, `metaphor`, `layers` and `rocket` are required. `light` points towards the sun; z is towards the viewer. `seed` changes
all noise at once. `at` is `[0, 0]` when left out. Unknown fields are errors, and all formula and ink errors
are reported together.

### Inks

The palette is fixed, so that all thumbnails belong to the site. A **ramp** is a
list of inks that a tone from 0 to 1 runs through.

| Ink | Light theme | Dark theme | For |
|---|---|---|---|
| `paper` | white | slate, the page itself | sky, see-through gaps |
| `haze` | very light grey | lighter slate | large quiet shapes |
| `smoke` | light grey | mid grey | halos, crowds, faint lines |
| `ink` | black | white | lines, signs, moons: what must stand out from the sky |
| `black` `coal` `stone` `ash` `bone` `white` | dark to light | the same | solid objects, which stay what they are |

On a planet, use the second group, so that it is the same planet day and night. On
the sky, use the first. What crosses both should be `ink` with something pale or
dark under it. `dark` in formulas is 1 in the dark version and 0 in the light one,
for the rare case where the two need to differ.

The sky needs nothing: by default it is the one behind the rocket in the sidebar.
`stars` scatters some, and `ramp` with `tone` replaces it.

Layers are painted in order, the first one furthest back. Each has exactly one of:

### planet

| Field | Meaning |
|---|---|
| `at`, `r` | centre and radius |
| `night` | ink of the unlit side, default `black` |
| `roll` | rotates the planet in the picture plane |
| `tip` | tips the north pole towards the viewer |
| `spin` | turns the crust to the right |
| `halo` | optional atmosphere: `ink`, `size` (0.3 = 30% of the radius), `strength` 0..1 |
| `shells` | concentric spheres, from the outside in |

Each shell has:

| Field | Meaning |
|---|---|
| `r` | share of the planet's radius, default 1; each shell smaller than the last |
| `crust` | formula for the tone of the surface |
| `ramp` | its inks |
| `solid` | formula; the shell exists where this is above 0. Cuts holes, slots, halves |
| `glow` | 0..1, how much it ignores the light. Lava, windows, cores |
| `relief` | 0..1, turns the crust into bumps and grooves |

Formula variables: `x y z` on a unit sphere (z towards the viewer) that
turn along with `roll`, `tip` and `spin`, `lat` from -pi/2 to pi/2, `lon` from -pi to pi, 0 in the middle.

Holes in an outer shell show the next one, lit and shadowed in 3D. To break a
piece off, draw the planet with `solid: "!(region)"` and a second planet
elsewhere with `solid: "region"`.

### ring

`at`, `inner`, `outer`, `tilt` (0 faces us, 75 is Saturn, below 90), `roll`,
`tone`, `ramp`, `alpha`. Variables: `d` from 0 at the inner to 1 at the outer
edge, `a` the angle from -pi to pi; `a > 0` is the far half. Comes after its
planet: the far half then hides behind it and the planet's shadow falls on it.

### swarm

`n` things (up to 20000) placed by formulas. Moons, orbits, streams, clusters,
networks, token sequences.

| Field | Meaning | Default |
|---|---|---|
| `x`, `y` | position, relative to `at` and turned by `roll` | 0 |
| `z` | below 0 hides it behind the planets painted so far | 1 |
| `r` | radius; 0 leaves the thing out | 0.005 |
| `tone`, `ramp` | colour | `t` |
| `alpha` | 0..1 | 1 |
| `form` | `dot`, `ball` (shaded), `box`, `diamond`, `hoop` (line a quarter of `r` thick) | `dot` |
| `wide` | width relative to height, for `box` and `diamond` | 1 |
| `spin` | its own rotation in radians | 0 |
| `glow` | size of a light around it, in radii | 0 |
| `link` | optional line from each to another: `to` (a formula for the index, below 0 for none, default `i - 1`), `width` (required, 0.002 is fine, 0.006 is bold), `ink`, `alpha` (default 1). Runs from centre to centre, under the things of its own swarm and over earlier layers | |

Variables: `i` the index, `t` from 0 to 1 along the swarm, `h` a random number
per thing. `y` can also read `x`, `z` can read `x y`, and the rest can read `x y z`,
all before `roll` and `at`.
More random numbers: `rand(i, 1)`, `rand(i, 2)`, and so on.

### shape

Anything flat: horizons, beams, discs, doors. `inside` is a formula that is above
0 where the shape is. Also `at`, `roll`, `tone`, `alpha`, `ramp`, and `behind:
true` to pass behind planets. Variables: `x y`, and in `tone` and `alpha` also
`d`, the value of `inside`.

### rocket

The signature, in every world: the reader, leaving. `path` is a curve from its
first point, bent by the second, to the third, where the rocket is. Let it leave
from the part of the picture that matters. `size` is around 0.045.

## Formulas

Operators: `+ - * /`, `< > <= >= == !=`, `&& || !`. Comparisons give 1 or 0.
Constants: `pi`, `tau`, and `dark` (see Inks).

| Function | Result |
|---|---|
| `sin cos tan asin acos abs sqrt exp log floor ceil round fract sign` | the usual, of one number |
| `min max pow atan2 hypot mod` | the usual, of two numbers |
| `clamp(x, lo, hi)`, `mix(a, b, t)`, `smoothstep(a, b, x)` | as in shaders |
| `pick(condition, yes, no)` | if / else |
| `choose(k, a, b, c, ...)` | a for k = 0, b for 1, and so on; up to 15 values |
| `noise(x, y, z)` | soft noise, 0..1, around 0.5 |
| `fbm(x, y, z, octaves)` | layered noise, 0..1. Land, clouds, rock |
| `cell(x, y, z)` | distance to the nearest of scattered points. Scales, bubbles |
| `crack(x, y, z)` | 0 on the borders between cells. Lava cracks, plates |
| `cellid(x, y, z)` | one random number per cell. Mosaics, clusters |
| `rand(a, b)` | fixed random number for two whole numbers |
| `box(x, y, w, h)` | distance to a box with half sizes w and h, below 0 inside |
| `segment(x, y, x1, y1, x2, y2)` | distance to a line |

Name what you would otherwise repeat. `let` at the top level of the world holds
formulas, with or without parameters, that all other formulas can use:

```json
"let": { "best": "choose(floor(i/160), 46, 24, 49)", "wave(a)": "0.1*sin(a*3)" }
```

They see the variables of the formula that uses them. `worlds/rag-reranking.json`
shows this at work.

Multiply coordinates to make a pattern smaller: `fbm(x*8, y*8, z*8, 5)`.

## Starting points

| Effect | Formula |
|---|---|
| Strata | `floor((lat/pi + 0.5)*6)/5` |
| Gas giant | `fbm(x, lat*6 + 0.6*fbm(x*2, y*2, z*2, 4), z, 4)` |
| Oceans and land | `smoothstep(0.47, 0.53, fbm(x*2, y*2, z*2, 6))` |
| Lava cracks | `1 - smoothstep(0, 0.3, crack(x*4, y*4, z*4))` |
| Meridian grid | `(fract(lon*3) < 0.05 \|\| fract(lat*4) < 0.05)` |
| Half missing (`solid`) | `x < 0.2` |
| Crumbling edge (`solid`) | `x < 0.2 + 0.3*(noise(x*6, y*6, z*6) - 0.5)` |
| Orbit (`x`, `y`, `z`) | `0.6*cos(t*tau)`, `0.12*sin(t*tau)`, `-sin(t*tau)` |
| Points on a sphere (`x`, `y`, `z`) | `0.4*sqrt(1-pow(1-2*t,2))*cos(i*2.399963)`, `0.4*(1-2*t)`, `0.4*sqrt(1-pow(1-2*t,2))*sin(i*2.399963)` |
| Curves, 160 steps each (`n` = 160 × curves) | `mod(i, 160)/159` is the progress, `floor(i/160)` the curve, and `link.to` is `pick(mod(i, 160) == 0, -1, i - 1)` |
| Binary tree (`link.to`) | `pick(i == 0, -1, floor((i - 1)/2))` |
| Horizon (`inside`) | `-0.3 + 0.1*fbm(x*3, 0, 0, 5) - y` |
| Beam of light (`alpha`) | `0.5*smoothstep(0, 0.03, d)` |
