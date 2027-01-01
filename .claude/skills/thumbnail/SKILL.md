---
name: thumbnail
description: Create the thumbnail (featured image, cover) for a blog post. Use when the user asks for a thumbnail or cover for a post in content/post, or has finished writing a new post that has none.
---

Thumbnails are painted by `scripts/planetarium` from a world file that you design
after reading the post.

Run this from the repository root and follow what it prints:

```shell
go -C scripts/planetarium run . guide
```

If the user did not name a post, use the newest one in `content/post` that has no
`featured-image.webp`, and say which one you picked.
