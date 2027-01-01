#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.10"
# dependencies = ["pillow>=11"]
# ///
"""Turn heavy PNG/JPG originals into small WebP masters that belong in git.

    uv run scripts/optimize-images.py                  # everything in content/post
    uv run scripts/optimize-images.py content/post/rag # one post

For each original it writes <name>.webp next to it (at most 2400px wide) and
points the post's index.md at the new file. Originals are never deleted: they
are gitignored, so they stay on your machine and out of the repository.
"""
import sys
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path

from PIL import Image

MAX_WIDTH = 2400  # smallest text in the widest diagrams is still readable here
QUALITY = 82
ROOT = Path(__file__).resolve().parent.parent
Image.MAX_IMAGE_PIXELS = None  # Excalidraw exports exceed Pillow's default limit


def convert(src: Path) -> tuple[Path, int, int] | None:
    dst = src.with_suffix(".webp")
    if dst.exists() and dst.stat().st_mtime >= src.stat().st_mtime:
        return None
    with Image.open(src) as im:
        has_alpha = "A" in im.getbands() or "transparency" in im.info
        im = im.convert("RGBA" if has_alpha else "RGB")
        if im.width > MAX_WIDTH:
            height = round(im.height * MAX_WIDTH / im.width)
            im = im.resize((MAX_WIDTH, height), Image.LANCZOS)
        im.save(dst, "WEBP", quality=QUALITY, method=6)
    return src, src.stat().st_size, dst.stat().st_size


def update_references(src: Path) -> None:
    """Rewrite references to src in the index.md of the bundle that holds it."""
    for folder in src.parents:
        post = folder / "index.md"
        if post.exists():
            old = src.relative_to(folder).as_posix()
            new = src.with_suffix(".webp").relative_to(folder).as_posix()
            text = post.read_text()
            updated = text.replace(f"]({old})", f"]({new})").replace(f'"{old}"', f'"{new}"')
            if updated != text:
                post.write_text(updated)
            return
        if folder == ROOT:
            return


def main() -> None:
    targets = [Path(a).resolve() for a in sys.argv[1:]] or [ROOT / "content/post"]
    originals = sorted(
        f
        for t in targets
        for f in ([t] if t.is_file() else t.rglob("*"))
        if f.suffix.lower() in {".png", ".jpg", ".jpeg"}
    )
    before = after = 0
    with ProcessPoolExecutor(max_workers=6) as pool:
        for src, result in zip(originals, pool.map(convert, originals)):
            update_references(src)
            if result:
                _, old, new = result
                before, after = before + old, after + new
                print(f"{old / 1024:8.0f} KB -> {new / 1024:5.0f} KB  {src.name}")
    print(f"{len(originals)} originals, {before / 1e6:.1f} MB -> {after / 1e6:.1f} MB converted")


if __name__ == "__main__":
    main()
