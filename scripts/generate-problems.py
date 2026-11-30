#!/usr/bin/env python3
"""Offline generator wrapper for the Grind75 catalog.

Usage:
    python scripts/generate-problems.py
    python scripts/generate-problems.py --check
"""

from __future__ import annotations

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tools" / "problemgen"))

from generate import main  # noqa: E402

if __name__ == "__main__":
    raise SystemExit(main())
