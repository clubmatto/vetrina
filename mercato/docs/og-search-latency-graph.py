#!/usr/bin/env python3
"""Search latency chart, built on the shared brand in og_template.py.

Reads the top half of og_template.py (palette, defs, headline, footer) and
draws a grouped bar chart instead of the placeholder body.
"""
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
src = (HERE / "og_template.py").read_text()
head = src.split("# ---- content: replace with the post-specific middle")[0]
ns: dict = {"__file__": str(HERE / "og_template.py")}
exec(head, ns)

SLUG = "search-latency-graph"
TITLE = "Search latency over N bookmarks"
SUBTITLE = "The same query, one warm Postgres 17 connection, median of 10s of runs."

LOCALS = {k: ns[k] for k in ("ACCENTS", "INK", "BODY_COL", "MUTED", "DIM", "MONO", "SANS",
                            "DEFS", "HEADLINE", "FOOTER", "svg", "OUT")}
ACCENTS, INK, BODY_COL, MUTED, DIM, MONO, SANS = (
    LOCALS["ACCENTS"], LOCALS["INK"], LOCALS["BODY_COL"], LOCALS["MUTED"],
    LOCALS["DIM"], LOCALS["MONO"], LOCALS["SANS"])
GREEN = "#a6e3a1"

LEFT, RIGHT, BASE, TOP = 100, 1120, 500, 200
MAX_MS = 110.0
GROUPS = [(300, "1,000", 1.4, 1.9), (610, "10,000", 3.2, 11.0), (920, "100,000", 23.0, 105.0)]


def y(ms: float) -> float:
    return BASE - (ms / MAX_MS) * (BASE - TOP)


def bar(cx: float, ms: float, color: str, label: str, dx: float) -> str:
    x = cx + dx
    h = max((ms / MAX_MS) * (BASE - TOP), 2)
    return (
        f'  <rect x="{x}" y="{BASE - h:.1f}" width="72" height="{h:.1f}" rx="5" fill="{color}"/>\n'
        f'  <text x="{x + 36}" y="{y(ms) - 12:.1f}" text-anchor="middle" font-family="{MONO}" font-size="21" fill="{INK}">{label}</text>\n'
    )


grid = ""
for tick in (0, 25, 50, 75, 100):
    gy = y(tick)
    grid += f'  <line x1="{LEFT}" y1="{gy:.1f}" x2="{RIGHT}" y2="{gy:.1f}" stroke="{INK}" stroke-opacity="0.08"/>\n'
    grid += f'  <text x="{LEFT - 16}" y="{gy + 6:.1f}" text-anchor="end" font-family="{MONO}" font-size="16" fill="{DIM}">{tick}</text>\n'

bars = "\n".join(
    bar(cx, match, GREEN, f"{match:g}ms", -79) + bar(cx, none, ACCENTS[0], f"{none:g}ms", 7)
    for cx, _, match, none in GROUPS)
labels = "\n".join(
    f'  <text x="{cx}" y="534" text-anchor="middle" font-family="{MONO}" font-size="19" fill="{BODY_COL}">{label}</text>'
    for cx, label, _, _ in GROUPS)

BODY = f"""
{grid}  <line x1="{LEFT}" y1="{BASE}" x2="{RIGHT}" y2="{BASE}" stroke="{INK}" stroke-opacity="0.28" stroke-width="1.5"/>
  <text x="{LEFT - 16}" y="{TOP - 14}" text-anchor="end" font-family="{MONO}" font-size="15" fill="{MUTED}">ms</text>
{bars}
{labels}
  <text x="{RIGHT}" y="534" text-anchor="end" font-family="{MONO}" font-size="17" fill="{MUTED}">bookmarks</text>
  <rect x="810" y="146" width="14" height="14" rx="3" fill="{GREEN}"/>
  <text x="834" y="159" font-family="{MONO}" font-size="16" fill="{BODY_COL}">a term that matches</text>
  <rect x="810" y="170" width="14" height="14" rx="3" fill="{ACCENTS[0]}"/>
  <text x="834" y="183" font-family="{MONO}" font-size="16" fill="{BODY_COL}">a term that matches nothing</text>
  <text x="{LEFT}" y="572" font-family="{MONO}" font-size="15" fill="{DIM}">generated library. read the curve, not the digits.</text>
"""

card = LOCALS["svg"](
    LOCALS["HEADLINE"].replace("{TITLE}", TITLE).replace("{SUBTITLE}", SUBTITLE)
    + "\n" + BODY + "\n" + LOCALS["FOOTER"])

out = LOCALS["OUT"]
out.mkdir(exist_ok=True)
(out / f"{SLUG}.svg").write_text(card)
for w, h, suffix in ((1200, 630, ""), (2400, 1260, "@2x")):
    subprocess.run(["rsvg-convert", "-w", str(w), "-h", str(h), str(out / f"{SLUG}.svg"),
                    "-o", str(out / f"{SLUG}{suffix}.png")], check=True)
print(f"wrote {out / SLUG}.png and {out / SLUG}@2x.png")
