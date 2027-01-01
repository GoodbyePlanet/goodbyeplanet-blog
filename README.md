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
| Sketchnote, screenshot, photo | WebP master | `![What it shows](cover.webp)` |
| Raster with a dark variant | `x.webp` + `x-dark.webp` | `{{< themeimg src="x.webp" alt="What it shows" >}}` |

Drop the PNG/JPG original into the post folder and convert it:

```shell
uv run scripts/optimize-images.py content/post/my-post
```

Commit the `.webp`. The original is gitignored and stays on your machine. Hugo
creates the responsive sizes at build time, and the build fails if a post uses
a PNG or JPG directly.

SVG diagrams take their colours from the `--sk-*` variables in
`assets/css/custom.css`, so one file covers the light and dark themes. See
`content/post/input-vs-output-token-costs/assets/vram-to-chip.svg` for a template.

### Built with

[Hugo](https://gohugo.io/)

### Deployed to

[Vercel](https://vercel.com/)

### Licence & copyright

All rights to the **Mother Earth**
