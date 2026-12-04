#!/usr/bin/env python3
"""The Bookmarks stack card, drawn as the product page itself.

The frame, sidebar and rows imitate the app's dark layout so the stack reads
as three results in the list. Logos come from Simple Icons (CC0) in logos/.
"""
import re
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
src = (HERE / "og_template.py").read_text()
head = src.split("# ---- content: replace with the post-specific middle")[0]
ns: dict = {"__file__": str(HERE / "og_template.py")}
exec(head, ns)

SLUG = "stack-bookmarks"
ACCENTS, INK, BODY_COL, MUTED, DIM, MONO, SANS = (
    ns["ACCENTS"], ns["INK"], ns["BODY_COL"], ns["MUTED"], ns["DIM"], ns["MONO"], ns["SANS"])

BG, PANEL, BORDER = "#2e3440", "#3a404d", "#4c566a"
ACCENT = "#88c0d0"

LOGOS = {"go": "#3a86ff", "htmx": "#ffbe0b", "postgres": "#8338ec"}
ROWS = [
    ("go", "Go + templ", "renders the HTML", "server"),
    ("htmx", "htmx", "swaps it into place", "frontend"),
    ("postgres", "Postgres + pgx", "one query, about 3ms", "data"),
]
TAGS = [("dev", 0, False), ("databases", 1, True), ("go", 1, True), ("web", 1, True), ("reading", 0, False)]


def logo_path(name: str) -> str:
    return re.search(r'<path d="([^"]+)"', (HERE / "logos" / f"{name}.svg").read_text()).group(1)


def tag_row(name: str, depth: int, chevron: bool, y: int) -> str:
    x = 60 + depth * 18
    mark = ("<path d=\"M0 0 l5 5 l-5 5\" stroke=\"" + DIM + "\" stroke-width=\"1.6\" fill=\"none\"/>") if chevron else ""
    return (
        f'  <g transform="translate({x} {y - 5})">{mark}</g>\n'
        f'  <text x="{x + 14}" y="{y}" font-family="{MONO}" font-size="15" fill="{BODY_COL}">{name}</text>')


def row(name: str, title: str, note: str, pill: str, y: int) -> str:
    color = LOGOS[name]
    d = logo_path(name)
    return f"""
  <rect x="332" y="{y}" width="808" height="120" rx="12" fill="{PANEL}" stroke="{BORDER}" stroke-width="1"/>
  <g transform="translate(356 {y + 35}) scale(2.1)" fill="{color}"><path d="{d}"/></g>
  <text x="416" y="{y + 57}" font-family="{MONO}" font-weight="700" font-size="26" fill="{INK}">{title}</text>
  <text x="416" y="{y + 90}" font-family="{MONO}" font-size="17" fill="{MUTED}">{note}</text>
  <rect x="1010" y="{y + 44}" width="106" height="34" rx="17" fill="#434c5e"/>
  <text x="1063" y="{y + 66}" text-anchor="middle" font-family="{MONO}" font-size="14" fill="{BODY_COL}">{pill}</text>"""


rows = "".join(row(*r, 176 + i * 136) for i, r in enumerate(ROWS))
tags = "\n".join(tag_row(*t, 158 + i * 32) for i, t in enumerate(TAGS))

BODY = f"""
  <rect x="28" y="28" width="1144" height="574" rx="18" fill="{BG}" stroke="{BORDER}" stroke-width="1.5"/>
  <text x="56" y="68" font-family="{SANS}" font-weight="700" font-size="21" fill="{INK}">Bookmarks</text>
  <text x="1144" y="68" text-anchor="end" font-family="{MONO}" font-size="14" fill="{DIM}">bookmarks.matto.club</text>
  <line x1="28" y1="88" x2="1172" y2="88" stroke="{BORDER}" stroke-width="1"/>
  <line x1="300" y1="88" x2="300" y2="602" stroke="{BORDER}" stroke-width="1"/>

  <text x="56" y="122" font-family="{MONO}" font-size="12" fill="{DIM}">TAGS</text>
{tags}

  <rect x="332" y="108" width="808" height="46" rx="10" fill="{PANEL}" stroke="{ACCENT}" stroke-opacity="0.55" stroke-width="1.5"/>
  <circle cx="360" cy="131" r="5" fill="{ACCENT}"/>
  <text x="380" y="137" font-family="{MONO}" font-size="17" fill="{INK}">Nothing to wait on</text>
  <text x="1010" y="137" font-family="{MONO}" font-size="13" fill="{DIM}">3 results</text>
{rows}
"""

card = ns["svg"](BODY)
out = ns["OUT"]
out.mkdir(exist_ok=True)
(out / f"{SLUG}.svg").write_text(card)
for w, h, suffix in ((1200, 630, ""), (2400, 1260, "@2x")):
    subprocess.run(["rsvg-convert", "-w", str(w), "-h", str(h), str(out / f"{SLUG}.svg"),
                    "-o", str(out / f"{SLUG}{suffix}.png")], check=True)
print(f"wrote {out / SLUG}.png and {out / SLUG}@2x.png")
