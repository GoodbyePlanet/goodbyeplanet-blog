# GoodbyePlanet blog

### GoodbyePlanet blog is here => [Blog](https://blog.goodbyeplanet.dev/)

### Installing

Download and install hugo. [Installation](https://gohugo.io/getting-started/quick-start/#step-1-install-hugo)

### To build hugo website
```shell
hugo
```
#### This will create `public` folder

### To start hugo server

```shell
hugo server
```

### Images

Pick the format by what the image is:

| Image | Format | In the post |
|---|---|---|
| Diagram (boxes, arrows, labels) | Hand-written SVG | `{{< sketch src="assets/flow.svg" alt="What it shows" >}}` |
| Screenshot, photo | WebP master | `![What it shows](screenshot.webp)` |
| Raster with a dark variant | `x.webp` + `x-dark.webp` | `{{< themeimg src="x.webp" alt="What it shows" >}}` |

Convert a PNG or JPG to WebP, at most 2400px wide, with any tool you like. With
`cwebp` (`brew install webp`):

```shell
cwebp -q 82 -resize 2400 0 screenshot.png -o screenshot.webp
```

Leave out `-resize` for images that are narrower than that. Commit the `.webp`. The
original is gitignored and stays on your machine. Hugo
creates the responsive sizes at build time, and the build fails if a post uses
a PNG or JPG directly.

SVG diagrams take their colours from the `--sk-*` variables in
`assets/css/custom.css`, so one file covers the light and dark themes. See
`content/post/input-vs-output-token-costs/assets/vram-to-chip.svg` for a template.

### Thumbnails

Each post can have a planet as its thumbnail, shown in the post grid and at the
top of the post. It is black and white, with a light and a dark version that
follow the theme. Ask your coding agent for one, for example "make a thumbnail for
prompt-caching" (in Claude Code: `/thumbnail prompt-caching`). The agent reads the
post, writes what it argues as a world file in `scripts/planetarium/worlds`, and a
small Go program paints it. It needs Go and Hugo.

```shell
go -C scripts/planetarium run . guide                   # the agent's instructions
go -C scripts/planetarium run . preview prompt-caching  # paint both to a temporary PNG
go -C scripts/planetarium run . publish prompt-caching  # write them into the post
```

The post grid prefers `featured-image.webp` over the other images in a post, and
shows `<name>-dark.webp` in the dark theme when there is one.

### Built with

[Hugo](https://gohugo.io/)

### Deployed to

[Vercel](https://vercel.com/)

### Licence & copyright

All rights to the **Mother Earth**
