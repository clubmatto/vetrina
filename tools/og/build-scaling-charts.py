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
        out.append(text(x + 20, y + 30, label, 18, MUTED, MONO, spacing="2"))

    out.append(text(centers[0], y + 86, "The capital of", 18, TEXT, MONO, "middle"))
    out.append(text(centers[0], y + 110, "France is", 18, TEXT, MONO, "middle"))

    out.append(text(centers[1], y + 86, "785 6722 315", 18, TEXT, MONO, "middle"))
    out.append(text(centers[1], y + 110, "9625 374", 18, TEXT, MONO, "middle"))

    out.append(text(centers[2], y + 92, "5 x 1,024", 24, TEXT, MONO, "middle"))
    out.append(text(centers[2], y + 118, "vectors", 18, "#d8dee9", MONO, "middle"))

    out.append(text(centers[3], y + 92, "x 28", 34, LABEL, MONO, "middle"))
    out.append(text(centers[3], y + 124, "attention +", 18, "#d8dee9", MONO, "middle"))
    out.append(text(centers[3], y + 144, "feed-forward", 18, "#d8dee9", MONO, "middle"))

    out.append(text(centers[4], y + 92, "151,936", 24, TEXT, MONO, "middle"))
    out.append(text(centers[4], y + 118, "scores", 18, "#d8dee9", MONO, "middle"))

    out.append(text(centers[5], y + 100, "Paris", 28, LABEL, MONO, "middle"))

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
                    18, ACCENT, MONO, "middle"))

    # The cache sits under the blocks.
    out.append(box(centers[3] - 110, 425, 220, 56, 12, "none", ACCENT, "7 7"))
    out.append(text(centers[3], 450, "KV cache", 18, ACCENT, MONO, "middle"))
    out.append(text(centers[3], 474, "grows with every token", 16, "#d8dee9", MONO, "middle"))
    out.append(v_arrow(425, y + h, centers[3], ACCENT, "7 7"))

    out.append(text(35, 540, "The text never reaches the model. The loop turns one token into the next.",
                    20, "#d8dee9", SANS, weight="700"))
    return "\n".join(out)


def block_body():
    out = []
    out.append(box(180, 200, 840, 240, 20, "none", STROKE))
    out.append(text(200, 228, "one transformer block", 18, MUTED, MONO))

    out.append(box(220, 250, 270, 90))
    out.append(text(240, 290, "attention", 26, TEXT, MONO))
    out.append(text(240, 316, "reads earlier tokens", 18, "#d8dee9", MONO))

    out.append(box(560, 250, 270, 90))
    out.append(text(580, 290, "feed-forward", 26, TEXT, MONO))
    out.append(text(580, 316, "each position alone", 18, "#d8dee9", MONO))

    out.append(h_arrow(190, 220, 295))
    out.append(h_arrow(490, 560, 295))
    out.append(h_arrow(830, 980, 295))

    # The depth badge.
    out.append(box(870, 210, 130, 48, 10, ACCENT, ACCENT))
    out.append(text(935, 243, "x 28", 24, TEXT, MONO, "middle"))

    # The cache the attention reads.
    out.append(box(220, 470, 270, 50, 10, "none", ACCENT, "7 7"))
    out.append(text(240, 502, "KV cache", 20, ACCENT, MONO))
    out.append(v_arrow(470, 340, 355, ACCENT, "7 7"))

    out.append(text(180, 560, "28 is this model's depth. Every block has its own weights.",
                    20, "#d8dee9", SANS, weight="700"))
    return "\n".join(out)


def phases_body():
    out = []
    out.append(text(60, 188, "PREFILL", 18, LABEL, MONO, spacing="2"))

    chips = ["The", "capital", "of", "France", "is"]
    cw, ch, cy = 78, 54, 205
    for i, word in enumerate(chips):
        x = 60 + i * (cw + 6)
        out.append(box(x, cy, cw, ch, 8))
        out.append(text(x + cw / 2, cy + 33, word, 17, TEXT, MONO, "middle"))

    out.append(h_arrow(474, 520, cy + ch / 2))
    out.append(box(520, cy, 180, ch, 10))
    out.append(text(610, cy + 33, "one pass", 20, TEXT, MONO, "middle"))
    out.append(h_arrow(700, 745, cy + ch / 2))
    out.append(box(745, cy, 120, ch, 10, "none", LABEL, "2"))
    out.append(text(805, cy + 34, "Paris", 24, LABEL, MONO, "middle"))

    out.append(text(60, 348, "DECODE", 18, LABEL, MONO, spacing="2"))

    dy = 365
    out.append(box(60, dy, 120, ch, 10, "none", LABEL, "2"))
    out.append(text(120, dy + 34, "Paris", 24, LABEL, MONO, "middle"))
    out.append(h_arrow(180, 225, dy + ch / 2))
    out.append(box(225, dy, 180, ch, 10))
    out.append(text(315, dy + 33, "one pass", 20, TEXT, MONO, "middle"))
    out.append(h_arrow(405, 450, dy + ch / 2))
    out.append(box(450, dy, 90, ch, 10))
    out.append(text(495, dy + 34, ".", 24, TEXT, MONO, "middle"))

    # The loop back to the model, one token at a time.
    out.append(
        f'  <path d="M 540 {dy + ch} L 540 470 L 315 470 L 315 {dy + ch + 10}" '
        f'fill="none" stroke="{STROKE}" stroke-width="2" stroke-dasharray="7 7"/>'
        f'  <polygon points="315,{dy + ch} 309,{dy + ch + 11} 321,{dy + ch + 11}" '
        f'fill="{STROKE}"/>'
    )
    out.append(text(428, 496, "one pass per token", 18, "#d8dee9", MONO, "middle"))

    out.append(text(60, 560, "The prompt goes through once. After that, every token is its own pass.",
                    20, "#d8dee9", SANS, weight="700"))
    return "\n".join(out)


CHARTS = [
    ("scaling-ai-pipeline", "From a sentence to a token", pipeline_body()),
    ("scaling-ai-block", "Inside a transformer block", block_body()),
    ("scaling-ai-phases", "Prefill and decode", phases_body()),
]

for name, title, body in CHARTS:
    (OUT / f"{name}.svg").write_text(svg(title, body))
    print("wrote", OUT / f"{name}.svg")
