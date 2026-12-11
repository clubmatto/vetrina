# Deployment

The site builds to `_site/` and is served by Cloudflare Pages. The Pages project
configuration lives outside this repository: there is no `wrangler.toml` or
Pages config file in the repo.

## Build settings

In the Pages project:

- Root directory: `website`
- Build command: `npm run build`
- Output directory: `_site`
- Node 22, matching `.nvmrc`. Set `NODE_VERSION=22` if the build image picks a
  different default.

`npm run build` cleans `_site/`, builds the CSS, JavaScript, and asset manifest,
then runs Eleventy.

## Environment

`API_URL` is optional. It defaults to `https://api.matto.club` in
`eleventy.config.ts`. Set it in the Pages project to point the site at a
different API.

## Redirects

`src/_redirects` is copied to `_site/_redirects`, and Pages reads it there. Add
redirects to that file rather than the Pages dashboard, so they are reviewed
with the change that needs them.

## Checks

[website-ci.yml](../../.github/workflows/website-ci.yml) runs `npm run lint` and
`npm run build` on pushes and pull requests. It does not deploy. The Pages
project handles the deployment.
