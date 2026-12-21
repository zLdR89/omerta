#!/usr/bin/env python3
"""Regenerate internal/merchants/icons.json from catalog.json and a Simple Icons package.

Usage: npm pack simple-icons && tar xzf simple-icons-*.tgz
       python3 tools/gen_merchant_icons.py package/
"""
import json
import re
import sys
from pathlib import Path

pkg = Path(sys.argv[1])
root = Path(__file__).resolve().parent.parent / "internal" / "merchants"
data = json.loads((pkg / "data" / "simple-icons.json").read_text())
icons = data if isinstance(data, list) else data["icons"]
hexes = {(i.get("slug") or re.sub(r"[^a-z0-9]", "", i["title"].lower())): i["hex"] for i in icons}
out = {}
for entry in json.loads((root / "catalog.json").read_text()):
    slug = entry.get("icon")
    if not slug:
        continue
    svg = (pkg / "icons" / f"{slug}.svg").read_text()
    out[slug] = {"hex": hexes[slug], "path": re.search(r'<path d="([^"]+)"', svg).group(1)}
(root / "icons.json").write_text(json.dumps(out, separators=(",", ":")))
print(f"{len(out)} icons written")
