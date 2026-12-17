# Mercato

Public-facing posts authored by the team across social platforms. Stored here so LLMs have
the context they need when helping edit or draft new content.

Everything in this directory is public, **drafts included**. A draft is content we are happy
for anyone to read before it goes out, so nothing here needs to be kept private.

`drafts/` corresponds to the `editing` column on the Marketing board in Lasagna. A post
gets a file there when work starts on it, and the file moves to
`posts/YYYY-MM-DD-<slug>.md` when it publishes — same file, same slug, date prefix
added. **An empty `drafts/` is a normal state**, not a backlog problem. It just means
nothing is in flight.

## Directory Structure

```
mercato/
├── README.md
├── drafts/         # In-progress drafts (legitimately empty sometimes)
├── posts/          # Published record: one file per post
└── scripts/        # Board validation
```

The two post directories hold flat markdown files, one file per post, with no subdirectories
per year, month, or platform. At our volume a flat list is more scannable. The
platforms a post ran on live in its frontmatter and its `## <Platform>` sections, not
in the directory tree — drafts and published posts have the exact same shape.

## File Naming

### Published posts

```
YYYY-MM-DD-descriptive-kebab-slug.md
```

Examples: `posts/2026-07-07-fakedata-pro-announcement.md`,
`posts/2026-06-30-club-matto-origin-story.md`

The date prefix is the day the post shipped, and it is the only difference between a
published file and its draft: the slug carries over unchanged, so `grep`-ing a slug
always finds both the draft and the record. The date prefix keeps the list
chronological; the slug makes each file identifiable at a glance.

### Drafts

Drafts live in `drafts/` and use the same kebab-slug convention **without** the date
prefix:

```
descriptive-kebab-slug.md
```

One file per draft. The frontmatter carries a `platforms` list, plus `publish_date` for
the scheduled date from the board card. A batch leaves several posts in `drafts/` at
once, so without a date in the file there is no telling Monday's post from Sunday's.
The filename stays undated: the slug is the stable identity linking card to file, and a
slipped slot becomes a one-line change instead of a rename. On publish the date moves
into the filename and the field is dropped.

The body carries one `## <Platform>` section per entry in `platforms`, in the same
order. Platform-specific titles and copy live inside their sections; the frontmatter
`title` is the post's working title. Published files keep the sections — they are the
record of what actually ran on each platform.

## Copy-Paste Formatting

Do not hard-wrap paragraphs. Write each paragraph on one physical line and separate
paragraphs with a blank line. Markdown renders either form the same, but a manual
wrap turns into a stray line break when copied into X or LinkedIn.

Keep thread headings (`### n`) separate from the text and leave a blank line before a
standalone URL. Lists keep one item per line.

`scripts/invariants.py` rejects hard-wrapped paragraphs and list items.

## Frontmatter Schema

Every file must start with YAML frontmatter, and the schema is the same for drafts and
published posts:

```yaml
---
title: "Post working title"
platforms:
  - linkedin
  - twitter
topics:
  - fakedata
  - announcement
image: https://github.com/clubmatto/vetrina/blob/main/assets/image.png
---
```

Use `topics` to tag projects, products and themes. This is the primary mechanism for
cross-platform search, for example `grep "fakedata-pro" mercato/**/*.md`.

The only field that distinguishes the two states is `publish_date: YYYY-MM-DD`, present
in `drafts/` and dropped at publish, where the date prefix takes over.

The `image:` field is the GitHub link to the image that ships with the post, the same
form as the card's `Image:` line, for example
`https://github.com/clubmatto/vetrina/blob/main/website/src/assets/writing/how-coding-agents-work.png`.
Text-only posts omit the field, and published files keep it as the record of what
shipped. A post that ships with several images uses an `images:` list instead, same
URL form, one entry per image in attach order.

A post that ships with a video uses `video:` and the same URL form. It is the file to
attach when posting, so the copy does not link to it.

## Post Images

Articles ship with an OG image. The full style — layout, palette, fonts, the prompt
that produces one, and every example shipped so far — lives in
[`docs/brand/og-style.md`](../docs/brand/og-style.md).

Which slot a post filled, and the article it was harvested from, are tracked on the
Marketing board rather than here. The scheduled date is the one exception, and only
while a post is still a draft. Mercato is the published record, not the plan.

## Searching and Filtering

| Query                     | Command                                    |
| ------------------------- | ------------------------------------------ |
| All posts about a topic   | `grep "fakedata-pro" mercato/**/*.md`      |
| All LinkedIn posts        | `grep -l "## LinkedIn" mercato/posts/*.md` |
| Recent posts (last 10)    | `ls -t mercato/posts/ \| head -10`         |
| A post's draft and record | `ls mercato/{drafts,posts}/*the-slug*`     |

## Adding a New Post

### Draft-first, recommended

1. Create the file in `drafts/` with a descriptive kebab slug and no date prefix.
2. List the target platforms in `platforms`, write one `## <Platform>` section per
   platform, and set `publish_date` to the card's due date.
3. Link the file from the Marketing board card's description.
4. When it publishes, drop `publish_date`, move the file into `posts/` with the date
   prefix added — `git mv drafts/<slug>.md posts/YYYY-MM-DD-<slug>.md` — and repoint
   the card's description link. Nothing gets split: the sections stay as they are.

Moving the card on the Marketing board is part of the same step.

### Direct publish

1. Create the file at `mercato/posts/YYYY-MM-DD-descriptive-slug.md`.
2. Add the frontmatter described above.
3. Write the body as one `## <Platform>` section per platform.

For thread-based platforms such as Twitter and Reddit, use markdown headings or blockquotes
to separate thread parts.

## Platform Rules

Voice, tone, punctuation, and structure come from `.agents/rules/writing.md` and
`.agents/rules/writing-marketing.md`. Club Matto specifics live in
[`docs/brand/voice.md`](../docs/brand/voice.md). Follow them; do not restate them here.

Mercato adds these mechanics:

- **Instagram image:** 1080x1440 (3:4), because anything else gets cropped by the feed. No inline links; the URL lives in the bio, so close with `link in bio`.
- **Attached terminal GIF:** omit the command from the text. The GIF shows it.
- **Mention the topic, not the innards:** leave out numbers, timings, and implementation details unless they are the point of the post.

The shared channel lengths, hooks, and CTA formats live in
`.agents/rules/writing-marketing.md`.

### Example style anchors

When editing a post, start from a real example from the same platform instead of rewriting
from scratch:

- LinkedIn: `posts/2026-07-13-ai-kit-announcement.md`,
  `posts/2026-07-31-fakedata-v0-2-0-clickhouse.md`
- Twitter: `posts/2026-07-23-pro-custom-columns.md`

## Media Assets

Posts can include terminal recordings produced with
[VHS](https://github.com/charmbracelet/vhs).

For social clips, record a one-off GIF. Do **not** add the demo to the project's `gifs.txt`
or generate MP4s. Project demos serve the website and READMEs, while social clips are
throwaway.

1. Create a self-contained tape at `assets/vhs/<clip>.tape` with all settings embedded. See
   One-Off Recordings in [docs/demos.md](../docs/demos.md).
2. Keep it short, roughly half of a project demo, so about 10 seconds.
3. Generate it with an absolute path:
   `assets/vhs/generate.sh --tape /Users/.../assets/vhs/<clip>.tape`
4. Reference the resulting GIF in the post.

See [docs/demos.md](../docs/demos.md) for the full VHS workflow.

## Validation

`scripts/invariants.py` checks the Marketing board against this directory. It compares
published cards with post files, drafts with their cards, slot dates, local image
assets, tweet length, and hard-wrapped social copy.

```bash
python3 mercato/scripts/invariants.py
```

It needs `lasagna_api_token` in the environment, or the Infisical CLI to fetch it,
and network access to `lasagna.matto.club`. Run it before publishing a batch and
after moving files between `drafts/` and `posts/`. It lists every violation and
exits non-zero if any exist.

Mercato has no CI workflow. These checks are manual, and the copy rules above are
enforced by review.

## LLM Usage

When asking an LLM to edit a specific post, provide that single file. When asking for help
with style or tone, pass all files filtered by platform or topic, plus
`.agents/rules/writing.md`, `.agents/rules/writing-marketing.md`, and
`../docs/brand/voice.md`.

Always pass at least one example post from the target platform alongside the request. The
style is learned by example, not description. State the target length explicitly.
