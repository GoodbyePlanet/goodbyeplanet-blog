{{- /* Light image only, as a plain image link. The src stays relative;
       partials/post-markdown.md makes it absolute. */ -}}
![{{ .Get "alt" | default "Click to zoom" }}]({{ .Get "src" }})
