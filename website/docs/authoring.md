# Authoring

The site is Eleventy with Liquid templates. Pages live in `src/`, writing posts
in `src/writing/`.

## Writing posts

Create a markdown file:

- `src/writing/<slug>.md` for a standalone post
- `src/writing/<series>/<slug>.md` for a post in a series

The URL follows the path: `/writing/<slug>/` or
`/writing/<series>/<slug>/`. The writing directory applies
`layout: post.liquid` through `src/writing/writing.11tydata.js`, so the
frontmatter does not set a layout.

### Frontmatter

| Field                         | Required     | Notes                                                      |
| ----------------------------- | ------------ | ---------------------------------------------------------- |
| `title`                       | yes          | The headline                                               |
| `description`                 | yes          | One or two sentences, used in cards and meta               |
| `date`                        | yes          | `YYYY-MM-DD`                                               |
| `tags`                        | yes          | List; each tag gets a page at `/writing/tags/<tag>/`       |
| `image`                       | recommended  | `/assets/writing/<file>.png`                               |
| `image_width`, `image_height` | with `image` | Pixel size of the file                                     |
| `series`                      | no           | Series name, shared by every post in the series            |
| `series_index`                | no           | `true` on the one post that is the series landing page     |
| `draft`                       | no           | `true` renders in dev and is excluded from `npm run build` |

### Series

Posts with the same `series` value are collected by `collections.seriesPosts`
and sorted by date. One post carries `series_index: true` and acts as the
landing page. `_includes/series-nav.liquid` renders the table of contents on the
index and previous and next links on the other posts.

## Shortcodes

Paths are relative to `src/`.

| Tag                                             | Result                                                     |
| ----------------------------------------------- | ---------------------------------------------------------- |
| `{% codefile "writing/pinocchio/v1/main.go" %}` | Embed a file, language inferred from the extension         |
| `{% codefile "path.go" "slice" %}`              | Embed a slice marked with `snip: slice` / `endsnip: slice` |
| `{% diff "old.go" "new.go" %}`                  | Render a diff between two files                            |
| `{% asset "path" %}`                            | Inline a file as-is                                        |
| `{% svg "icons/github.svg" %}`                  | Inline an SVG from `assets/` or `src/assets/`              |
| `{{ "sun" \| lucide }}`                         | Render a Lucide icon                                       |

Fenced blocks in `bash`, `sh`, `shell`, `zsh`, `console`, and `text` get the
terminal chrome. A fenced block in any other language gets syntax highlighting.

Admonitions use the Docusaurus and VitePress container syntax:

```markdown
:::note[On timing]
The finding, in a sentence or three.
:::
```

`note`, `tip`, and `warning` are supported. An unknown type fails the build.

Footnotes use `[^1]` in the text and `[^1]: the source` at the end.

Liquid tags must stay on one line. A preprocessor joins a wrapped `{% ... %}`
tag, but do not rely on it.

## Images

Put post images in `src/assets/writing/` and reference them as
`/assets/writing/<file>.png`. The directory is copied to the build, and the
image transform plugin emits avif, webp, jpeg, and gif versions at build time.

For social cards, follow [the OG image style](../../docs/brand/og-style.md).

## Generator data

`src/_data/generators.json` powers the fakedata generator browser. Regenerate it
after fakedata adds or renames a generator:

```bash
npm run catalog:generators
```

The script builds fakedata if `../fakedata/bin/fakedata` is missing, and keeps
the existing samples when a generator's description has not changed. Commit the
JSON with the fakedata change that caused it.

## Redirects

Add a line to `src/_redirects`:

```
/old-path /new-path 302
```

The file is copied to `_site/_redirects`, which is where Cloudflare Pages reads
it. Both spellings are usually worth adding, with and without the trailing
slash.

## Product pages

Product pages live in `src/products/<name>/index.liquid` and use
`layout: page.liquid` plus their own Liquid, not the post layout. Navigation
links are in `src/_includes/navigation.liquid`.

## Before you ship

```bash
npm run lint && npm run build
```

CI runs the same two commands on every push that touches the site.
