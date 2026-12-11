# Image tools

Python scripts that produce the OG cards and charts for the website and the
posts. SVGs land in `.og-drafts/` at the repo root (gitignored); rendered PNGs
go to `website/src/assets/writing/` unless a post needs them elsewhere.

| Script                       | What it does                                                                  |
| ---------------------------- | ----------------------------------------------------------------------------- |
| `og_template.py`             | Reusable card template. Copy it, edit the constants, run it.                   |
| `build-comparative-v2.py`    | One-off: the comparative analysis cards.                                       |
| `build-tools-charts.py`      | One-off: the three tools deep dive charts, from `website/src/writing/how-coding-agents-work/tools/results/summary.tsv`. |
| `build-scaling-charts.py`    | One-off: the three Scaling AI diagrams.                                        |
| `logos/`                     | Simple Icons marks (CC0) used inside cards.                                    |

Start new cards from `og_template.py`. The build scripts are kept so the
shipped charts can be regenerated, not as a foundation for new work.

## Requirements

Python 3 and `rsvg-convert` for PNG output:

```bash
brew install librsvg
```

## Rendering

`og_template.py` writes both the SVG and the PNGs. The chart scripts write SVGs
only; render them at 2x:

```bash
python3 tools/og/build-tools-charts.py
for f in tools-tokens tools-calls tools-clock; do
  rsvg-convert -w 2400 -h 1260 ".og-drafts/$f.svg" -o "website/src/assets/writing/$f.png"
done
```

`build-scaling-charts.py` lists its three output names in its docstring.
