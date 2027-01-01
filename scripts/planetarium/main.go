// Planetarium turns a blog post into its thumbnail: a planet.
//
// A coding agent reads the post, decides what it argues, and writes that down
// as a world file (worlds/<post>.json). This program paints the world. Run
// "go -C scripts/planetarium run . guide" for the instructions agents follow.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

//go:embed GUIDE.md
var guide string

const usage = `usage: go -C scripts/planetarium run . <command>

  guide            how an agent turns a post into a world file (read this first)
  preview <post>   paint worlds/<post>.json light, dark and card size, to one temporary PNG
  publish <post>   paint both versions full size into content/post/<post>, as
                   featured-image.webp and featured-image-dark.webp`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "guide" {
		fmt.Print(guide)
		return nil
	}
	if len(args) != 2 || args[0] != "preview" && args[0] != "publish" {
		return errors.New(usage)
	}
	post := args[1]
	root, err := findRoot()
	if err != nil {
		return err
	}
	bundle := filepath.Join(root, "content/post", post)
	if _, err := os.Stat(filepath.Join(bundle, "index.md")); err != nil {
		return fmt.Errorf("there is no post %q: %v", post, err)
	}
	world, err := loadWorld(filepath.Join(root, "scripts/planetarium/worlds", post+".json"))
	if err != nil {
		return err
	}
	if world.Post != post {
		return fmt.Errorf("the world file for %q says it belongs to post %q", post, world.Post)
	}

	started := time.Now()
	if args[0] == "preview" {
		out := filepath.Join(os.TempDir(), "planetarium", post+".png")
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		sheet, err := proof(world)
		if err != nil {
			return err
		}
		if err := save(sheet, out); err != nil {
			return err
		}
		fmt.Printf("%s (%.1fs)\n", out, time.Since(started).Seconds())
		return nil
	}

	tmp, err := os.MkdirTemp("", "planetarium-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.Mkdir(filepath.Join(tmp, "assets"), 0o755); err != nil {
		return err
	}
	for i, name := range versions {
		img, err := render(world, 1920, i == 1)
		if err != nil {
			return err
		}
		if err := save(img, filepath.Join(tmp, "assets", name+".png")); err != nil {
			return err
		}
	}
	if err := convertToWebP(tmp); err != nil {
		return err
	}
	for _, name := range versions {
		webp, err := os.ReadFile(filepath.Join(tmp, "public", name+".webp"))
		if err != nil {
			return err
		}
		out := filepath.Join(bundle, name+".webp")
		if err := os.WriteFile(out, webp, 0o644); err != nil {
			return err
		}
		fmt.Printf("%s (%d KB)\n", out, len(webp)/1024)
	}
	return nil
}

// convertToWebP turns every PNG in site/assets into a WebP in site/public. Go
// cannot write WebP, but Hugo can, and this blog needs Hugo anyway. So the
// folder becomes a site of its own whose only page converts the pictures.
func convertToWebP(site string) error {
	files := map[string]string{
		"config.yaml": "disableKinds: [page, section, taxonomy, term, RSS, sitemap, robotsTXT, \"404\"]\n",
		"layouts/index.html": `{{ range resources.Match "*.png" }}
{{ $name := printf "%s.webp" (strings.TrimSuffix ".png" .Name) }}
{{ $webp := .Resize (printf "%dx%d webp q82" .Width .Height) }}
{{ ($webp | resources.Copy $name).Publish }}
{{ end }}`,
	}
	for name, text := range files {
		path := filepath.Join(site, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	if log, err := exec.Command("hugo", "--source", site, "--quiet").CombinedOutput(); err != nil {
		return fmt.Errorf("converting to WebP with hugo failed: %v\n%s", err, log)
	}
	return nil
}

// versions are the published file names, light first.
var versions = [2]string{"featured-image", "featured-image-dark"}

// proof puts everything there is to judge on one sheet: the light and the dark
// version, and below them both at the size of a card, on their page colour.
func proof(w *World) (image.Image, error) {
	const large, card = 960, 350
	sheet := image.NewNRGBA(image.Rect(0, 0, large, 2*large*9/16+card*9/16+40))
	for i := range versions {
		big, err := render(w, large, i == 1)
		if err != nil {
			return nil, err
		}
		small, err := render(w, card, i == 1)
		if err != nil {
			return nil, err
		}
		v := inks["paper"][i]
		page := image.NewUniform(color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
		top, left := i*large*9/16, i*large/2
		foot := 2 * large * 9 / 16
		draw.Draw(sheet, big.Bounds().Add(image.Pt(0, top)), big, image.Point{}, draw.Src)
		draw.Draw(sheet, image.Rect(left, foot, left+large/2, sheet.Rect.Max.Y), page, image.Point{}, draw.Src)
		draw.Draw(sheet, small.Bounds().Add(image.Pt(left+(large/2-card)/2, foot+20)), small, image.Point{}, draw.Src)
	}
	return sheet, nil
}

func save(img image.Image, out string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return err
	}
	return f.Close()
}

// findRoot walks up from the working directory to the Hugo site.
func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "content/post")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("run this from inside the blog repository")
		}
		dir = parent
	}
}
