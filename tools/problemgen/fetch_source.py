#!/usr/bin/env python3
"""One-time acquisition of LeetCode question metadata for the offline problem generator.

This script is the *only* component that needs the network. It writes one JSON
document per problem under tools/problemgen/source/leetcode/<leetcode-slug>.json.
Normal generation and CI read that cache and never touch the network.

Usage:
    python tools/problemgen/fetch_source.py [--force]
"""

from __future__ import annotations

import argparse
import json
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MANIFEST = ROOT / "tools" / "problemgen" / "manifest.json"
CACHE_DIR = ROOT / "tools" / "problemgen" / "source" / "leetcode"

GRAPHQL_URL = "https://leetcode.com/graphql"
QUERY = """
query questionData($titleSlug: String!) {
  question(titleSlug: $titleSlug) {
    questionFrontendId
    title
    titleSlug
    difficulty
    content
    exampleTestcases
    metaData
    codeSnippets { lang langSlug code }
    topicTags { name slug }
    hints
    isPaidOnly
  }
}
"""
FIELDS = (
    "questionFrontendId",
    "title",
    "titleSlug",
    "difficulty",
    "content",
    "exampleTestcases",
    "metaData",
    "codeSnippets",
    "topicTags",
    "hints",
    "isPaidOnly",
)


def fetch(slug: str) -> dict:
    payload = json.dumps({"query": QUERY, "variables": {"titleSlug": slug}}).encode()
    request = urllib.request.Request(
        GRAPHQL_URL,
        data=payload,
        headers={
            "Content-Type": "application/json",
            "User-Agent": "Mozilla/5.0 (compatible; openleet-problemgen/1.0)",
            "Referer": "https://leetcode.com/problems/" + slug + "/",
        },
    )
    with urllib.request.urlopen(request, timeout=45) as response:
        body = json.load(response)
    if body.get("errors"):
        raise RuntimeError(f"{slug}: LeetCode GraphQL error: {body['errors']}")
    question = (body.get("data") or {}).get("question")
    if not question:
        raise RuntimeError(f"{slug}: LeetCode returned no question (paid or removed?)")
    if question.get("isPaidOnly"):
        raise RuntimeError(f"{slug}: problem is premium-only; refusing to cache")
    missing = [field for field in FIELDS if question.get(field) in (None, "")]
    if missing:
        raise RuntimeError(f"{slug}: missing fields {missing}")
    return {field: question[field] for field in FIELDS}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--force", action="store_true", help="refetch cached entries")
    parser.add_argument("--only", action="append", default=[], help="only these LeetCode slugs")
    args = parser.parse_args()

    manifest = json.loads(MANIFEST.read_text(encoding="utf-8"))
    entries = manifest["problems"]
    if args.only:
        wanted = set(args.only)
        entries = [e for e in entries if e["leetcode_slug"] in wanted]
        if len(entries) != len(wanted):
            print("unknown slugs in --only", file=sys.stderr)
            return 2

    CACHE_DIR.mkdir(parents=True, exist_ok=True)
    failures: list[str] = []
    for index, entry in enumerate(entries, 1):
        slug = entry["leetcode_slug"]
        target = CACHE_DIR / f"{slug}.json"
        if target.exists() and not args.force:
            print(f"[{index:02d}/{len(entries)}] cached {slug}")
            continue
        try:
            question = fetch(slug)
        except (urllib.error.URLError, urllib.error.HTTPError, RuntimeError, TimeoutError) as exc:
            failures.append(f"{slug}: {exc}")
            print(f"[{index:02d}/{len(entries)}] FAILED {slug}: {exc}", file=sys.stderr)
            time.sleep(2.0)
            continue
        target.write_text(
            json.dumps(question, indent=2, ensure_ascii=False, sort_keys=True) + "\n",
            encoding="utf-8",
        )
        print(f"[{index:02d}/{len(entries)}] cached {slug} ({question['questionFrontendId']} {question['difficulty']})")
        time.sleep(0.4)

    if failures:
        print("\nSource acquisition failed for:", file=sys.stderr)
        for failure in failures:
            print("  " + failure, file=sys.stderr)
        return 1
    print(f"\n{len(entries)} cached source documents in {CACHE_DIR}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
