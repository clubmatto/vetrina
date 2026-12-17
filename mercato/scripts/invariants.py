#!/usr/bin/env python3
"""Check the Marketing board (Lasagna) against mercato/ and report drift.

Run it as `python3 mercato/scripts/invariants.py` (or make it executable). It
fetches the board with the lasagna_api_token secret as a Bearer token
(evaluated from Infisical if not already in the environment — curl is
mandatory, urllib's TLS fingerprint gets blocked), then checks:

  1. every published card references an existing posts/ file, and every posts/
     file inside the tracked era has a published card (the era starts at the
     oldest post that does have one; older history predates the board)
  2. every drafts/ file is referenced by a card that is neither published nor
     still sitting in ideas/drafting
  3. no draft carries a publish_date that has already passed — that means the
     post shipped somewhere but the move-to-posts/ flow never ran
  4. image and images frontmatter (single value or list) pointing at github
     blob URLs resolve to local assets
  5. due-date hygiene: nothing overdue in editing/review/ready, nothing due
     today or earlier still in ideas/drafting
  6. every tweet in a Twitter section fits in 280 chars with links as 23
  7. social copy is not hard-wrapped: each paragraph stays on one physical line

Exits non-zero if anything violates, so it can run unattended.
"""

import json
import os
import re
import subprocess
import sys
from datetime import datetime
from pathlib import Path
from zoneinfo import ZoneInfo

ROOT = Path(__file__).resolve().parents[2]
MERCATO = ROOT / "mercato"
BOARD_URL = "https://lasagna.matto.club/api/cards?board_id=ec783a0b-ba74-484c-8093-2228b830fdda"
INFISICAL = (
    "infisical secrets --projectId=8019187e-4f3c-47fa-a06d-578769e3acf5 "
    "--env=production --path=/lasagna --plain"
)

STAGES = {
    "28acd956-d31b-48f3-a1b2-1105b1d0cdf1": "ideas",
    "cd5d5f73-43fa-47e3-82c6-2b4a21539863": "drafting",
    "1cbae82c-36a1-44cb-81d7-a13144ab4881": "editing",
    "b62963be-a44b-47e5-8731-58bbe2705fe8": "review",
    "206ea33e-9f02-4a46-9ed8-26a13a6bc2e4": "ready",
    "a08c7e7a-48af-4444-81eb-344aab39b386": "published",
}

# Cards parked on purpose (guido content waiting on the video pipeline): their
# due dates are cleared, so no rule fires for them anyway.
PARKED = {"9494acf6"}


def fetch_board():
    env = dict(os.environ)
    if not env.get("lasagna_api_token"):
        out = subprocess.run(INFISICAL, shell=True, capture_output=True, text=True)
        for line in out.stdout.splitlines():
            if "=" in line:
                k, v = line.split("=", 1)
                env[k.strip()] = v.strip()
    for _ in range(3):
        r = subprocess.run(
            ["curl", "-s", "-w", "%{http_code}", BOARD_URL,
             "-H", f"Authorization: Bearer {env.get('lasagna_api_token', '')}"],
            capture_output=True, text=True)
        if r.stdout.endswith("200"):
            return json.loads(r.stdout[:-3], strict=False)["data"]
    sys.exit("could not fetch the board (auth or network)")
    return []


def hard_wrap_violations(text):
    """Find paragraphs and list items in channel sections that span lines.

    Markdown renders a soft wrap as a space, but the newline survives a copy
    and paste into X or LinkedIn. Channel copy uses one physical line per
    paragraph, with blank lines between paragraphs. Thread headings, hashtag
    blocks, and one-item-per-line lists are structure, not wrapping.
    """
    lines = text.splitlines()
    violations = []
    in_channels = False
    block = []
    start = 0

    def check(block, start):
        first = block[0].lstrip()
        if first.startswith("### ") or first == "---":
            return []
        if all(line.lstrip().startswith("#") for line in block):
            return []
        if re.match(r"^\s*[-*+] ", block[0]):
            return [
                f"hard-wrapped list item at line {start + offset}"
                for offset, line in enumerate(block[1:], 1)
                if not re.match(r"^\s*[-*+] ", line)
            ]
        if len(block) > 1:
            return [f"hard-wrapped paragraph at line {start}"]
        return []

    for number, line in enumerate(lines, 1):
        if line.startswith("## "):
            if block:
                violations.extend(check(block, start))
                block = []
            in_channels = True
            continue
        if not in_channels:
            continue
        if not line.strip():
            if block:
                violations.extend(check(block, start))
                block = []
        else:
            if not block:
                start = number
            block.append(line)
    if block:
        violations.extend(check(block, start))

    return violations


def main():
    today = datetime.now(ZoneInfo("Europe/Rome")).strftime("%Y-%m-%d")
    cards = fetch_board()
    stage = lambda c: STAGES.get(c.get("stage_id"), c.get("stage_id"))

    posts = sorted(MERCATO.glob("posts/*.md"))
    drafts = sorted(MERCATO.glob("drafts/*.md"))

    def references(c, name):
        """A card references a file when a description token ends with that exact filename.
        Matches full URLs and repo-relative paths alike (Draft:/Post:/Announcement: lines)."""
        for tok in (c.get("description") or "").split():
            tok = tok.strip("()<>,.;:\"'")
            if tok == name or tok.endswith("/" + name):
                return True
        return False

    matched = [p for p in posts if any(
        stage(c) == "published" and references(c, p.name)
        for c in cards)]
    era = min(p.name[:10] for p in matched)

    viol = []
    print(f"today {today} | cards {len(cards)} | posts {len(posts)} | drafts {len(drafts)} | era {era}")

    for c in cards:
        if stage(c) == "published" and not [p for p in posts if references(c, p.name)]:
            viol.append(f"published card without post file: {c['title'][:60]}")
    for p in posts:
        if p.name >= era and not [c for c in cards if stage(c) == "published" and references(c, p.name)]:
            viol.append(f"orphan post, no published card: {p.name}")

    for d in drafts:
        ref = [c for c in cards if references(c, d.name)]
        if not ref:
            viol.append(f"orphan draft, no card references it: {d.name}")
        for c in ref:
            if stage(c) == "published":
                viol.append(f"illegitimate draft, card published: {d.name}")
            elif stage(c) in ("ideas", "drafting"):
                viol.append(f"draft exists but card in {stage(c)}: {d.name}")
        m = re.search(r"^publish_date: (\S+)", d.read_text(), re.M)
        if m and m.group(1) < today:
            viol.append(f"publish_date {m.group(1)} passed but still in drafts/: {d.name}")

    for f in posts + drafts:
        urls, in_list = [], False
        for line in f.read_text().splitlines():
            m = re.match(r"^(images?):(.*)$", line)
            if m:
                rest = m.group(2).strip()
                if rest:
                    urls.append(rest)
                in_list = not rest
            elif in_list and re.match(r"^\s*- ", line):
                urls.append(re.sub(r"^\s*- ", "", line).strip())
            elif line.strip() and not line.startswith((" ", "-", "\t")):
                in_list = False
        for url in urls:
            if "github.com/clubmatto/vetrina/blob/main/" in url:
                if not (ROOT / url.split("/blob/main/")[1]).exists():
                    viol.append(f"image asset missing: {f.name}")

    for c in cards:
        d = (c.get("due_date") or "")[:10]
        if not d or c["id"][:8] in PARKED:
            continue
        s = stage(c)
        if d < today and s in ("editing", "review", "ready"):
            viol.append(f"overdue in {s}: {c['title'][:55]} (due {d})")
        if d <= today and s in ("ideas", "drafting"):
            viol.append(f"due {d} but still in {s}: {c['title'][:55]}")
        if d == today and s != "published":
            has_draft = any(d_.stem in (c.get("description") or "") for d_ in drafts)
            print(f"due today: [{s}] {c['title'][:55]}" + ("" if has_draft else " — NO DRAFT"))

    for f in posts + drafts:
        txt = f.read_text()
        if "## Twitter" not in txt:
            continue
        tw = txt.split("## Twitter")[1].split("## LinkedIn")[0]
        parts = re.split(r"\n### ", tw)[1:]
        if parts:
            blocks = [p.strip() for p in parts]
        else:
            blocks = [b.strip() for b in re.split(r"\n\s*\n", tw) if b.strip()]
        for i, tweet in enumerate(blocks, 1):
            n = len(re.sub(r"https?://\S+", "x" * 23, tweet))
            if n > 280:
                viol.append(f"tweet over 280 ({n}): {f.name} #{i}")

    for f in posts + drafts:
        for v in hard_wrap_violations(f.read_text()):
            viol.append(f"{v}: {f.name}")

    if viol:
        print("\n".join("VIOLATION: " + v for v in viol))
        sys.exit(1)
    print("ALL INVARIANTS HOLD")


if __name__ == "__main__":
    main()
