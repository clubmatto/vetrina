#!/usr/bin/env python3
"""The three Scaling AI diagrams.

Outputs SVGs to .og-drafts; render them at 2x and copy the PNGs into
website/src/assets/writing/:

    python3 tools/og/build-scaling-charts.py
    for f in scaling-ai-pipeline scaling-ai-block scaling-ai-phases; do
      rsvg-convert -w 2400 -h 1260 ".og-drafts/$f.svg" \
        -o "website/src/assets/writing/$f.png"
    done

Same palette and footer as tools/og/build-tools-charts.py: dark wash,
1200x630 viewBox, rendered 2x. Boxes are hand-placed; keep labels short.
"""
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / ".og-drafts"
OUT.mkdir(exist_ok=True)

PATHS = "\n      ".join(
    re.findall(r"<path[^>]*/>", (ROOT / "website/src/assets/header-logo.svg").read_text())
)
SANS = "Helvetica Neue, Arial, sans-serif"
MONO = "Menlo, monospace"

CARD = "#3b4252"
STROKE = "#4c566a"
TEXT = "#eceff4"
MUTED = "#9aa6ba"
ACCENT = "#8338ec"
LABEL = "#ffbe0b"

DEFS = """  <defs>
    <radialGradient id="bgWash" cx="0.5" cy="0.32" r="1">
      <stop offset="0" stop-color="#353c4b"/>
      <stop offset="1" stop-color="#2e3440"/>
    </radialGradient>
  </defs>"""

FOOTER = f"""  <g transform="translate(64 578) scale(0.0300)">
    <g clip-path="url(#clipLogo)">
      {PATHS}
    </g>
    <defs><clipPath id="clipLogo"><rect width="1024" height="1024"/></clipPath></defs>
  </g>
  <text x="106" y="600" font-family="{MONO}" font-size="18" fill="#9aa6ba">matto.club</text>"""


def svg(title, body):
    return f"""<svg width="1200" height="630" viewBox="0 0 1200 630" xmlns="http://www.w3.org/2000/svg">
{DEFS}

  <rect width="1200" height="630" fill="url(#bgWash)"/>

  <text x="62" y="96" font-family="{SANS}" font-weight="700" font-size="58" fill="{TEXT}">{title}</text>

{body}

{FOOTER}
</svg>
"""


def text(x, y, s, size=20, fill=TEXT, font=MONO, anchor="start", weight="400",
         spacing=None, rotate=None):
    ls = f' letter-spacing="{spacing}"' if spacing else ""
    tr = f' transform="rotate({rotate} {x} {y})"' if rotate else ""
    return (
        f'  <text x="{x}" y="{y}" font-family="{font}" font-size="{size}" '
        f'font-weight="{weight}" fill="{fill}" text-anchor="{anchor}"{ls}{tr}>{s}</text>'
    )


def box(x, y, w, h, rx=14, fill=CARD, stroke=STROKE, dash=None):
    d = f' stroke-dasharray="{dash}"' if dash else ""
    return (
        f'  <rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{rx}" '
        f'fill="{fill}" stroke="{stroke}" stroke-width="2"{d}/>'
    )


def h_arrow(x1, x2, y, color=MUTED, dash=None):
    d = f' stroke-dasharray="{dash}"' if dash else ""
    return (
        f'  <line x1="{x1}" y1="{y}" x2="{x2 - 8}" y2="{y}" stroke="{color}" '
        f'stroke-width="2"{d}/>'
        f'  <polygon points="{x2},{y} {x2 - 10},{y - 5} {x2 - 10},{y + 5}" fill="{color}"/>'
    )


def v_arrow(y1, y2, x, color=MUTED, dash=None):
    """Vertical arrow. Points down when y2 > y1, up otherwise."""
    d = f' stroke-dasharray="{dash}"' if dash else ""
    if y2 > y1:
        end, base = y2 - 8, y2 - 10
    else:
        end, base = y2 + 8, y2 + 10
    return (
        f'  <line x1="{x}" y1="{y1}" x2="{x}" y2="{end}" stroke="{color}" '
        f'stroke-width="2"{d}/>'
        f'  <polygon points="{x},{y2} {x - 5},{base} {x + 5},{base}" fill="{color}"/>'
    )


def pipeline_body():
    w, h, y = 170, 150, 230
    xs = [35 + i * (w + 22) for i in range(6)]
    centers = [x + w / 2 for x in xs]
    out = []

    labels = ["TEXT", "TOKENS", "EMBEDDING", "BLOCKS", "LOGITS", "NEXT TOKEN"]
    for x, label in zip(xs, labels):
        out.append(box(x, y, w, h))
        out.append(text(x + 20, y + 30, label, 12, MUTED, MONO, spacing="2"))

    out.append(text(centers[0], y + 84, "The capital of", 16, TEXT, MONO, "middle"))
    out.append(text(centers[0], y + 108, "France is", 16, TEXT, MONO, "middle"))

    out.append(text(centers[1], y + 84, "785 6722 315", 14, TEXT, MONO, "middle"))
    out.append(text(centers[1], y + 108, "9625 374", 14, TEXT, MONO, "middle"))

    out.append(text(centers[2], y + 90, "5 x 1,024", 20, TEXT, MONO, "middle"))
    out.append(text(centers[2], y + 114, "vectors", 12, MUTED, MONO, "middle"))

    out.append(text(centers[3], y + 92, "x 28", 30, LABEL, MONO, "middle"))
    out.append(text(centers[3], y + 120, "attention +", 11, MUTED, MONO, "middle"))
    out.append(text(centers[3], y + 136, "feed-forward", 11, MUTED, MONO, "middle"))

    out.append(text(centers[4], y + 92, "151,936", 22, TEXT, MONO, "middle"))
    out.append(text(centers[4], y + 116, "scores", 12, MUTED, MONO, "middle"))

    out.append(text(centers[5], y + 98, "Paris", 24, LABEL, MONO, "middle"))

    for i in range(5):
        out.append(h_arrow(xs[i] + w, xs[i + 1], y + h / 2))

    # The loop: the sampled token goes back in.
    out.append(
        f'  <path d="M {centers[5]} {y} L {centers[5]} 190 L {centers[3]} 190 '
        f'L {centers[3]} {y - 10}" fill="none" stroke="{ACCENT}" stroke-width="2" '
        f'stroke-dasharray="7 7"/>'
        f'  <polygon points="{centers[3]},{y} {centers[3] - 6},{y - 11} '
        f'{centers[3] + 6},{y - 11}" fill="{ACCENT}"/>'
    )
    out.append(text((centers[3] + centers[5]) / 2, 180, "append and run again",
                    14, ACCENT, MONO, "middle"))

    # The cache sits under the blocks.
    out.append(box(centers[3] - 110, 425, 220, 56, 12, "none", ACCENT, "7 7"))
    out.append(text(centers[3], 450, "KV cache", 15, ACCENT, MONO, "middle"))
    out.append(text(centers[3], 470, "grows with every token", 11, MUTED, MONO, "middle"))
    out.append(v_arrow(425, y + h, centers[3], ACCENT, "7 7"))

    out.append(text(35, 540, "The text never reaches the model. The loop turns one token into the next.",
                    20, "#d8dee9", SANS, weight="700"))
    return "\n".join(out)


def block_body():
    out = []
    out.append(box(180, 200, 840, 240, 20, "none", STROKE))
    out.append(text(200, 228, "one transformer block", 13, MUTED, MONO))

    out.append(box(230, 250, 230, 90))
    out.append(text(250, 288, "attention", 20, TEXT, MONO))
    out.append(text(250, 312, "every token looks backwards", 11, MUTED, MONO))

    out.append(box(590, 250, 230, 90))
    out.append(text(610, 288, "feed-forward", 20, TEXT, MONO))
    out.append(text(610, 312, "each position on its own", 11, MUTED, MONO))

    out.append(h_arrow(190, 230, 295))
    out.append(h_arrow(460, 590, 295))
    out.append(h_arrow(820, 980, 295))

    # The depth badge.
    out.append(box(870, 212, 130, 44, 10, ACCENT, ACCENT))
    out.append(text(935, 241, "x 28", 20, TEXT, MONO, "middle"))

    # The cache the attention reads.
    out.append(box(230, 470, 230, 50, 10, "none", ACCENT, "7 7"))
    out.append(text(250, 501, "KV cache", 15, ACCENT, MONO))
    out.append(v_arrow(470, 340, 345, ACCENT, "7 7"))

    out.append(text(180, 560, "28 is this model's depth. Every block has its own weights.",
                    20, "#d8dee9", SANS, weight="700"))
    return "\n".join(out)


def phases_body():
    out = []
    out.append(text(60, 188, "PREFILL", 13, LABEL, MONO, spacing="2"))

    chips = ["The", "capital", "of", "France", "is"]
    cw, ch, cy = 62, 54, 205
    for i, word in enumerate(chips):
        x = 60 + i * (cw + 8)
        out.append(box(x, cy, cw, ch, 8))
        out.append(text(x + cw / 2, cy + 33, word, 13, TEXT, MONO, "middle"))

    out.append(h_arrow(60 + 5 * (cw + 8) - 8, 470, cy + ch / 2))
    out.append(box(470, cy, 180, ch, 10))
    out.append(text(560, cy + 33, "one pass", 16, TEXT, MONO, "middle"))
    out.append(h_arrow(650, 700, cy + ch / 2))
    out.append(box(700, cy, 120, ch, 10, "none", LABEL, "2"))
    out.append(text(760, cy + 34, "Paris", 18, LABEL, MONO, "middle"))

    out.append(text(60, 348, "DECODE", 13, LABEL, MONO, spacing="2"))

    dy = 365
    out.append(box(60, dy, 120, ch, 10, "none", LABEL, "2"))
    out.append(text(120, dy + 34, "Paris", 18, LABEL, MONO, "middle"))
    out.append(h_arrow(180, 230, dy + ch / 2))
    out.append(box(230, dy, 180, ch, 10))
    out.append(text(320, dy + 33, "one pass", 16, TEXT, MONO, "middle"))
    out.append(h_arrow(410, 460, dy + ch / 2))
    out.append(box(460, dy, 90, ch, 10))
    out.append(text(505, dy + 34, ".", 18, TEXT, MONO, "middle"))

    # The loop back to the model, one token at a time.
    out.append(
        f'  <path d="M 550 {dy + ch} L 550 470 L 320 470 L 320 {dy + ch + 10}" '
        f'fill="none" stroke="{STROKE}" stroke-width="2" stroke-dasharray="7 7"/>'
        f'  <polygon points="320,{dy + ch} 314,{dy + ch + 11} 326,{dy + ch + 11}" '
        f'fill="{STROKE}"/>'
    )
    out.append(text(435, 494, "one pass per token", 13, MUTED, MONO, "middle"))

    out.append(text(60, 560, "The prompt goes through once. After that, every token is its own pass.",
                    20, "#d8dee9", SANS, weight="700"))
    return "\n".join(out)


CHARTS = [
    ("scaling-ai-pipeline", "From a sentence to a token", pipeline_body()),
    ("scaling-ai-block", "One block, repeated 28 times", block_body()),
    ("scaling-ai-phases", "Prefill and decode", phases_body()),
]

for name, title, body in CHARTS:
    (OUT / f"{name}.svg").write_text(svg(title, body))
    print("wrote", OUT / f"{name}.svg")
