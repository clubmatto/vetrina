# Club Matto Website

A static website built with [Eleventy](https://www.11ty.dev/) using Liquid templating, TypeScript configuration, and a modern build pipeline with PostCSS and ESBuild.

## 🚀 Quick Start

### Install Dependencies

```bash
npm install
```

Node.js 22 is pinned in `.nvmrc`.

### Build Static Site

```bash
npm run build
```

### Develop with Live Reload

```bash
npm run dev
```

The development server will be available at http://localhost:8080/

## Docs

| Doc                              | What it covers                                    |
| -------------------------------- | ------------------------------------------------- |
| [Authoring](docs/authoring.md)   | Posts, frontmatter, shortcodes, images, redirects |
| [Deployment](docs/deployment.md) | Cloudflare Pages build and environment            |
| [Consulting](docs/consulting.md) | Copy for the consulting page                      |

## 📁 Project Structure

```
website/
├── src/                    # Source files
│   ├── _includes/         # Reusable partials (navigation, footer, theme toggle, etc.)
│   ├── _layouts/          # Page layout templates
│   ├── _collections/      # Custom collection definitions
│   ├── _filters/          # Custom Liquid filters
│   ├── _shortcodes/       # Custom shortcodes (Lucide icons, SVG)
│   ├── assets/            # Static assets (CSS, JS, images, SVGs)
│   └── *.liquid           # Page templates (index, writing, products, contact)
├── scripts/               # Build pipeline (CSS, JS, manifest)
├── _site/                 # Built site (generated, ignored in git)
├── eleventy.config.ts     # Eleventy configuration (TypeScript)
├── package.json           # Dependencies and npm scripts
└── README.md              # This file
```

### Key Files

| Path                       | Purpose                                            |
| -------------------------- | -------------------------------------------------- |
| `src/_layouts/base.liquid` | Main layout template                               |
| `src/index.liquid`         | Home page                                          |
| `src/writing.liquid`       | Writing page                                       |
| `src/products.liquid`      | Products page                                      |
| `src/contact.liquid`       | Contact page                                       |
| `src/assets/css/main.css`  | Global styles (processed with PostCSS + imports)   |
| `src/assets/js/main.ts`    | TypeScript entry point (bundled to `js/main.js`)   |
| `eleventy.config.ts`       | Build configuration with custom filters/shortcodes |
| `scripts/build.ts`         | CSS, JavaScript, and manifest build pipeline       |

### Conventions

- **Templating**: Liquid (`.liquid`) with Eleventy.
- **Styling**: CSS with PostCSS and `postcss-import` for modular imports.
- **JavaScript**: ES modules bundled and minified with ESBuild.
- **Configuration**: TypeScript (`eleventy.config.ts`) with type safety.
- **Static assets**: Selective passthrough copy for images and specific SVG files.
- **Icons**: Lucide icons via custom shortcode using `lucide-static`.
- **Module system**: ES modules (`"type": "module"` in package.json).
- **Copy and voice**: marketing and blog copy follows the writing profiles in
  `.agents/rules/` and the Club Matto voice guide in `../docs/brand/voice.md`.

### Useful Commands

| Command             | Description                                |
| ------------------- | ------------------------------------------ |
| `npm install`       | Install dependencies                       |
| `npm run build`     | Build production site (clean + full build) |
| `npm run dev`       | Start dev server with live reload          |
| `npm run clean`     | Remove `_site` directory                   |
| `npm run lint`      | Run type checking and prettier validation  |
| `npm run typecheck` | Run TypeScript type checking               |

## 🔧 Configuration

### Eleventy (`eleventy.config.ts`)

- Uses TypeScript configuration with proper typing.
- Custom filters: `eq` (equality), `formatDate`, `safe`.
- Custom shortcodes: `lucide` (for Lucide icons), `svg` (for inline SVGs).
- Collections: `posts`, `postsByYear` for blog post organization.
- Global data: `today` (current date).
- Passthrough copies: specific image directory and logo SVG files.
- Liquid as the primary template engine for both pages and markdown.

### Package.json (`package.json`)

- **Scripts**: `build`, `dev`, `clean`, `lint`, `typecheck`, `prettier:*`.
- **Dependencies**: Eleventy v3, `@11ty/eleventy-img`, `@11ty/eleventy-plugin-syntaxhighlight`, `lucide-static`, `esbuild`, `postcss`, `postcss-import`, `tsx`.
- **Type**: `module` (ES modules).
- **Main**: `src/assets/js/main.ts` (the source entry point; the build emits `js/main.js`).

### Build Pipeline

The build process involves multiple steps:

1. **Catalog**: `scripts/catalog.ts` fetches `https://hub.matto.club/v1/catalog`
   and writes the checked-in snapshot at `src/_data/catalog.json` (override the
   source with `HUB_CATALOG_URL`). Product pages render prices, trials, and
   account links from that snapshot. If Hub is unreachable, the build keeps
   the existing snapshot.
2. **CSS**: Processed through PostCSS with `postcss-import` for modular CSS architecture
3. **JavaScript**: Bundled and minified using ESBuild for production
4. **Manifest**: Generated dynamically for asset tracking
5. **Eleventy**: Processes Liquid templates with custom filters and shortcodes
6. **Assets**: Images and specific SVG files are copied directly to output

## 📝 Notes

- The built site is output to `_site/` (ignored by git).
- CI runs in `.github/workflows/website-ci.yml`: `npm run lint` and
  `npm run build` on every push or pull request that touches the site or the
  shared `assets/` directory.
- This is a static site – no database, API, or server-side logic.
- Development uses incremental builds for faster iteration.
- Code formatting enforced with Prettier and `@shopify/prettier-plugin-liquid`.

---

## 🎬 VHS Demo Videos

Terminal demo videos are generated with [VHS](https://github.com/charmbracelet/vhs) and stored in `../assets/vhs/<project>/` as MP4 files. They're passthrough-copied during build and rendered as `<video autoplay loop muted playsinline>` in Liquid pages.

Each project directory holds its own tapes, a `gifs.txt` for demos that also need a GIF, and a
`requirements.sh` for setup and cleanup. See [docs/demos.md](../docs/demos.md) for the generator, the
lifecycle hooks, and the per-project demo list.

### OG Image / Link Previews

`og:image` doesn't support MP4, so a static PNG thumbnail is extracted from the demo video:

```bash
ffmpeg -y -sseof -2 -i basic-postgres-light.mp4 -vframes 1 -update 1 basic-postgres-light.png
```

`-sseof -2` seeks two seconds from the end, because the first frame of a demo is a cleared
terminal. It is an input option, so it goes before `-i`; after `-i` ffmpeg reads it as an output
option and refuses the command. The PNG lives alongside the MP4 and is passthrough-copied, so the
page front matter can point at it with a site path:

```yaml
image: /assets/vhs/db-diff/basic-postgres-light.png
image_width: 1300
image_height: 650
```

This is a manual step after regenerating the recordings.

_Last updated: 2026-12-15_
