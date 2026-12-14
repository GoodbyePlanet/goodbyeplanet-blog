{{- /* Markdown version of a post, shared by single.markdown.md (/post/<slug>/index.md)
       and index.llmsfull.txt. Layout follows flaviocopes.com: no front matter, an H1,
       a blockquote summary and one metadata line. */ -}}
{{- $base := strings.TrimSuffix "/" site.BaseURL -}}
{{- $body := .RenderShortcodes -}}
{{- /* Make links work out of context (and from /post/<slug>.md):
       root-relative "](/x)" gets the site URL, bundle-relative "](x.png)" gets the
       post URL. Only plain paths match (letters, digits, _ . / % -), so absolute URLs,
       anchors, mailto: and code that happens to contain "](" (e.g. the JSFuck post)
       are left alone. */ -}}
{{- $body = replaceRE `\]\(/([A-Za-z0-9_][A-Za-z0-9_./%-]*)\)` (printf "](%s/$1)" $base) $body -}}
{{- $body = replaceRE `\]\(([A-Za-z0-9_][A-Za-z0-9_./%-]*)\)` (printf "](%s$1)" .Permalink) $body -}}
# {{ .Title }}

> {{ partial "post-summary.txt" (dict "page" . "len" 300) }}

{{ with .Params.authors }}Author: {{ delimit . ", " }} | {{ end }}Published: {{ .PublishDate.Format "2006-01-02" }}{{ if gt .Lastmod .PublishDate }} | Updated: {{ .Lastmod.Format "2006-01-02" }}{{ end }}{{ with .Params.tags }} | Tags: {{ delimit . ", " }}{{ end }} | Canonical: {{ .Permalink }}

{{ $body | strings.TrimSpace }}
