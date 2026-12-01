#!/usr/bin/env python3
"""Refresh assets/problems/.seed-manifest.json after changing seed assets.

The manifest records the canonical SHA-256 of every embedded seed file. The old
canonical hash is retained under "previous" so startup extraction can safely
upgrade an untouched user copy while preserving a file the user edited.

Run this whenever files under assets/problems change. The offline validator
fails when the manifest is stale.
"""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PROBLEMS = ROOT / "assets" / "problems"
MANIFEST = PROBLEMS / ".seed-manifest.json"
MANIFEST_REL = "problems/.seed-manifest.json"


def canonical_bytes(path: Path, data: bytes) -> bytes:
    """Normalize line endings for text seed files; keep binary bytes untouched."""
    if path.suffix.lower() in {".json", ".md", ".txt"}:
        return data.replace(b"\r\n", b"\n").replace(b"\r", b"\n")
    return data


def seed_hash(path: Path, data: bytes) -> str:
    digest = hashlib.sha256()
    digest.update(canonical_bytes(path, data))
    return digest.hexdigest()


def sha256(path: Path) -> str:
    return seed_hash(path, path.read_bytes())


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="fail if the manifest is stale")
    args = parser.parse_args()

    previous: dict[str, dict] = {}
    if MANIFEST.exists():
        try:
            previous = json.loads(MANIFEST.read_text(encoding="utf-8")).get("files", {})
        except (OSError, ValueError):
            previous = {}

    files: dict[str, dict] = {}
    for path in sorted(PROBLEMS.rglob("*")):
        if not path.is_file():
            continue
        rel = path.relative_to(ROOT).as_posix()
        if rel == MANIFEST_REL or ".seed-manifest.json" in rel:
            continue
        current = sha256(path)
        old = previous.get(rel, {})
        history = list(old.get("previous", []))
        old_current = old.get("sha256")
        if old_current and old_current != current and old_current not in history:
            history.append(old_current)
        history = sorted({value for value in history if value and value != current})
        entry: dict[str, object] = {"sha256": current}
        if history:
            entry["previous"] = history
        files[rel] = entry

    document = {
        "version": 1,
        "description": "Canonical seed hashes. Regenerate with scripts/update-seed-manifest.py.",
        "files": files,
    }
    rendered = json.dumps(document, indent=2, sort_keys=True) + "\n"

    if args.check:
        existing = MANIFEST.read_text(encoding="utf-8") if MANIFEST.exists() else ""
        if existing != rendered:
            print("assets/problems/.seed-manifest.json is stale; run scripts/update-seed-manifest.py")
            return 1
        print(f"seed manifest is current ({len(files)} files)")
        return 0

    MANIFEST.write_text(rendered, encoding="utf-8")
    print(f"wrote {MANIFEST.relative_to(ROOT)} ({len(files)} files)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
