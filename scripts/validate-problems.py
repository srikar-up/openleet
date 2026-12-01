#!/usr/bin/env python3
"""Offline validation for the complete 79-problem catalog.

Checks:
  * exactly 79 problem folders, 75 Grind75 + 4 extras, extras last
  * immutable legacy IDs and the exact generated 018-079 ID/slug set
  * required statement/content/metadata/fixtures/templates for every problem
  * public and hidden fixtures re-derived from the trusted references
  * generated files match the generator byte-for-byte
  * seed manifest hashes are current
  * every generated starter compiles with each detected host toolchain

Usage:
    python scripts/validate-problems.py
    python scripts/validate-problems.py --no-compile
"""

from __future__ import annotations

import argparse
import hashlib
import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PROBLEMS_DIR = ROOT / "assets" / "problems"
MANIFEST_PATH = ROOT / "tools" / "problemgen" / "manifest.json"
SOURCE_DIR = ROOT / "tools" / "problemgen" / "source" / "leetcode"
SEED_MANIFEST = PROBLEMS_DIR / ".seed-manifest.json"
sys.path.insert(0, str(ROOT / "tools" / "problemgen"))
import generate  # noqa: E402
import reference  # noqa: E402

LEGACY = {
    "001": "two_sum",
    "002": "valid_parentheses",
    "003": "merge_two_sorted_lists",
    "004": "best_time_to_buy_and_sell_stock",
    "005": "binary_search",
    "006": "trapping_rain_water",
    "007": "fast_input_parsing",
    "008": "prime_sieve",
    "009": "climbing_stairs",
    "010": "edit_distance",
    "011": "maximum_subarray",
    "012": "rotate_array",
    "013": "reverse_linked_list",
    "014": "linked_list_cycle",
    "015": "number_of_islands",
    "016": "course_schedule",
    "017": "contains_duplicate",
}
EXTRAS = {"007", "008", "010", "012"}
CATEGORIES = {"dsa", "cp", "dp", "array", "link_list", "graph"}
DRIVERS = {
    "function",
    "operations",
    "linked_list_cycle",
    "tree_lca",
    "graph_clone",
    "tree_codec",
    "bad_version",
}
COMPARES = {"exact", "set", "multiset", "nested_set", "account_set", "epsilon"}
LANGS = ("python", "go", "java", "cpp")

errors: list[str] = []
checks: list[str] = []


def fail(message: str) -> None:
    errors.append(message)


def ok(message: str) -> None:
    checks.append(message)


def load_json(path: Path) -> dict:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        fail(f"{path.relative_to(ROOT)}: cannot read JSON: {exc}")
        return {}


def canonical_bytes(path: Path, data: bytes) -> bytes:
    if path.suffix.lower() in {".json", ".md", ".txt"}:
        return data.replace(b"\r\n", b"\n").replace(b"\r", b"\n")
    return data


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    digest.update(canonical_bytes(path, path.read_bytes()))
    return digest.hexdigest()


def fixture_duplicate_messages(problem: dict, folder: str) -> list[str]:
    messages: list[str] = []
    tests = problem.get("test_cases") or []
    seen_ids: set[str] = set()
    seen_inputs: dict[str, str] = {}
    for test in tests:
        test_id = str(test.get("id", ""))
        if not test_id:
            messages.append(f"{folder}: fixture without id")
            continue
        if test_id in seen_ids:
            messages.append(f"{folder}: duplicate fixture id {test_id}")
        seen_ids.add(test_id)
        key = json.dumps(test.get("input"), sort_keys=True, separators=(",", ":"), ensure_ascii=False)
        if key in seen_inputs:
            messages.append(
                f"{folder}: duplicate fixture input shared by {seen_inputs[key]} and {test_id}"
            )
        else:
            seen_inputs[key] = test_id
    return messages


def validate_fixtures(problem: dict, folder: str) -> None:
    tests = problem.get("test_cases") or []
    for message in fixture_duplicate_messages(problem, folder):
        fail(message)
    public = [test for test in tests if not test.get("is_hidden")]
    hidden = [test for test in tests if test.get("is_hidden")]
    if not public:
        fail(f"{folder}: no public fixtures")
    if not hidden:
        fail(f"{folder}: no hidden fixtures")
    signature = problem.get("signature") or {}
    compare = problem.get("compare", "exact")
    if compare not in COMPARES:
        fail(f"{folder}: cannot validate fixtures with invalid compare {compare!r}")
        return
    names = [p.get("name") for p in signature.get("parameters", [])] if signature.get("function") else None
    for test in tests:
        test_id = test.get("id")
        if not test_id:
            fail(f"{folder}: fixture without id")
            continue
        try:
            expected = reference.solve(
                problem.get("slug", ""),
                problem.get("driver", ""),
                test.get("input"),
                param_names=names,
            )
        except Exception as exc:  # noqa: BLE001 - report the exact fixture
            fail(f"{folder}/{test_id}: reference failed: {exc}")
            continue
        if not generate.values_equal(expected, test.get("expected"), compare):
            fail(
                f"{folder}/{test_id}: expected drift: stored={test.get('expected')!r} reference={expected!r}"
            )
    ok(f"{folder}: {len(public)} public + {len(hidden)} hidden fixtures validated")


def grind_difficulty_errors(problems: dict[str, dict]) -> list[str]:
    expected = {"Easy": 24, "Medium": 42, "Hard": 9}
    counts = {"Easy": 0, "Medium": 0, "Hard": 0}
    ids: dict[str, list[str]] = {"Easy": [], "Medium": [], "Hard": []}
    for folder, problem in problems.items():
        problem_id = str(problem.get("id", ""))
        collection = problem.get("collection")
        if not collection:
            collection = "extra" if problem_id.lstrip("0") in {"7", "8", "10", "12"} else "grind75"
        if collection != "grind75":
            continue
        difficulty = str(problem.get("difficulty", ""))
        if difficulty not in counts:
            continue
        counts[difficulty] += 1
        ids[difficulty].append(problem_id)
    if counts == expected:
        return []
    messages = [
        "Grind75 difficulty counts = %d Easy / %d Medium / %d Hard; want %d / %d / %d"
        % (counts["Easy"], counts["Medium"], counts["Hard"], expected["Easy"], expected["Medium"], expected["Hard"])
    ]
    for difficulty in ("Easy", "Medium", "Hard"):
        if counts[difficulty] != expected[difficulty]:
            messages.append(
                "  %s IDs (%d): %s"
                % (difficulty, counts[difficulty], ", ".join(sorted(ids[difficulty])))
            )
    return messages


def check_identity(problems: dict[str, dict]) -> list[str]:
    """Return duplicate-id/slug and folder mismatch diagnostics."""
    problems_found: list[str] = []
    by_id: dict[str, str] = {}
    by_slug: dict[str, str] = {}
    for folder, problem in sorted(problems.items()):
        problem_id = str(problem.get("id", ""))
        slug = str(problem.get("slug", ""))
        if problem_id in by_id:
            problems_found.append(f"{folder}: duplicate id {problem_id} also used by {by_id[problem_id]}")
        else:
            by_id[problem_id] = folder
        if slug in by_slug:
            problems_found.append(f"{folder}: duplicate slug {slug} also used by {by_slug[slug]}")
        else:
            by_slug[slug] = folder
        if problem_id and slug and folder != f"{problem_id}_{slug}":
            problems_found.append(f"{folder}: folder does not match id_slug ({problem_id}_{slug})")
    return problems_found


def validate_problem(problem: dict, folder: str, generated: bool, description_text: str | None = None) -> None:
    if problem.get("id") is None or problem.get("slug") is None:
        fail(f"{folder}: missing id or slug")
        return
    expected_folder = f"{problem['id']}_{problem['slug']}"
    if folder != expected_folder:
        fail(f"{folder}: folder does not match id_slug ({expected_folder})")
    for field in ("id", "slug", "title", "difficulty", "topics"):
        if not problem.get(field):
            fail(f"{folder}: missing {field}")
    if problem.get("difficulty") not in {"Easy", "Medium", "Hard"}:
        fail(f"{folder}: invalid difficulty {problem.get('difficulty')!r}")
    if not problem.get("topics"):
        fail(f"{folder}: topics must not be empty")
    if description_text is None:
        description_text = (PROBLEMS_DIR / folder / "description.md").read_text(encoding="utf-8")
    if not description_text.strip():
        fail(f"{folder}: description.md is empty")
    templates = problem.get("templates") or {}
    if generated:
        for language in LANGS:
            if not str(templates.get(language, "")).strip():
                fail(f"{folder}: missing {language} template")
    else:
        for language in ("python", "go"):
            if not str(templates.get(language, "")).strip():
                fail(f"{folder}: missing {language} legacy template")
    if generated:
        if problem.get("schema_version") != 2:
            fail(f"{folder}: schema_version must be 2")
        if problem.get("collection") != "grind75":
            fail(f"{folder}: collection must be grind75")
        if problem.get("category") not in CATEGORIES:
            fail(f"{folder}: category {problem.get('category')!r} is not in the roadmap taxonomy")
        if not problem.get("description", "").strip():
            fail(f"{folder}: description field is empty")
        if not problem.get("examples"):
            fail(f"{folder}: examples are empty")
        if not problem.get("constraints"):
            fail(f"{folder}: constraints are empty")
        if not problem.get("source_url"):
            fail(f"{folder}: source_url is empty")
        if problem.get("driver") not in DRIVERS:
            fail(f"{folder}: invalid driver {problem.get('driver')!r}")
        if problem.get("compare") not in COMPARES:
            fail(f"{folder}: invalid compare {problem.get('compare')!r}")
        if problem.get("compare") == "epsilon" and not (problem.get("epsilon") or 0) > 0:
            fail(f"{folder}: epsilon comparator requires a positive epsilon")
        entrypoints = problem.get("entrypoints") or {}
        for language in LANGS:
            if not entrypoints.get(language):
                fail(f"{folder}: missing {language} entrypoint")
        signature = problem.get("signature") or {}
        if problem.get("driver") in ("operations", "tree_codec"):
            if not signature.get("class_name") or not signature.get("methods"):
                fail(f"{folder}: class driver requires class_name and methods")
        elif not signature.get("function"):
            fail(f"{folder}: function driver requires signature.function")
        for parameter in signature.get("parameters", []) + [
            item for method in signature.get("methods", []) for item in method.get("parameters", [])
        ]:
            if not parameter.get("name") or not parameter.get("type"):
                fail(f"{folder}: untyped signature parameter")
        validate_fixtures(problem, folder)
    elif not problem.get("test_cases"):
        fail(f"{folder}: no test cases")


def validate_compile(problem: dict, folder: str) -> None:
    templates = problem["templates"]
    try:
        compile(templates["python"], f"{folder}.py", "exec")
    except SyntaxError as exc:
        fail(f"{folder}: python starter does not compile: {exc}")

    go = shutil.which("go")
    if go:
        with tempfile.TemporaryDirectory() as directory:
            target = Path(directory)
            (target / "main.go").write_text(templates["go"] + "\nfunc main() {}\n", encoding="utf-8")
            (target / "go.mod").write_text("module openleetcheck\n\ngo 1.21\n", encoding="utf-8")
            result = subprocess.run([go, "build", "./..."], cwd=directory, capture_output=True, text=True)
            if result.returncode:
                fail(f"{folder}: go starter does not compile: {result.stderr.strip()[:500]}")
    else:
        ok(f"{folder}: go starter compile skipped (no go toolchain)")

    javac = shutil.which("javac")
    if javac:
        with tempfile.TemporaryDirectory() as directory:
            (Path(directory) / "Main.java").write_text(templates["java"] + "\nclass Main {}\n", encoding="utf-8")
            result = subprocess.run([javac, "Main.java"], cwd=directory, capture_output=True, text=True)
            if result.returncode:
                fail(f"{folder}: java starter does not compile: {result.stderr.strip()[:500]}")
    else:
        ok(f"{folder}: java starter compile skipped (no javac)")

    compiler = shutil.which("g++") or shutil.which("clang++")
    if compiler:
        with tempfile.TemporaryDirectory() as directory:
            (Path(directory) / "main.cpp").write_text(
                templates["cpp"] + "\nint main() { return 0; }\n", encoding="utf-8"
            )
            result = subprocess.run(
                [compiler, "-std=c++17", "-fsyntax-only", "main.cpp"],
                cwd=directory,
                capture_output=True,
                text=True,
            )
            if result.returncode:
                fail(f"{folder}: cpp starter does not compile: {result.stderr.strip()[:500]}")
    else:
        ok(f"{folder}: cpp starter compile skipped (no g++/clang++)")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--no-compile", action="store_true", help="skip starter compilation")
    parser.add_argument("--no-generate-check", action="store_true", help="skip byte-for-byte generator check")
    args = parser.parse_args()

    manifest = load_json(MANIFEST_PATH)
    entries = manifest.get("problems") or []
    if len(entries) != 62:
        fail(f"manifest: expected 62 generated entries, got {len(entries)}")
    expected_generated = {f"{entry['id']}_{entry['slug']}" for entry in entries}
    if len(expected_generated) != 62:
        fail("manifest: duplicate generated folder names")

    folders = sorted(path.name for path in PROBLEMS_DIR.iterdir() if path.is_dir())
    if len(folders) != 79:
        fail(f"catalog: expected 79 problem folders, found {len(folders)}")
    for folder in sorted(LEGACY):
        matches = [name for name in folders if name.split("_", 1)[0] and name.startswith(folder + "_")]
        if not matches:
            fail(f"legacy: missing {folder}_{LEGACY[folder]}")
    missing_generated = sorted(expected_generated - set(folders))
    if missing_generated:
        fail("generated: missing folders " + ", ".join(missing_generated))
    unexpected = sorted(set(folders) - expected_generated - {f"{key}_{slug}" for key, slug in LEGACY.items()})
    if unexpected:
        fail("catalog: unexpected folders " + ", ".join(unexpected))

    by_id: dict[str, str] = {}
    all_problems: dict[str, dict] = {}
    extra_count = 0
    grind_count = 0
    for folder in folders:
        problem = load_json(PROBLEMS_DIR / folder / "problem.json")
        if not problem:
            continue
        generated = folder in expected_generated
        validate_problem(problem, folder, generated)
        problem_id = str(problem.get("id", ""))
        if problem_id in by_id:
            fail(f"{folder}: duplicate id {problem_id} also used by {by_id[problem_id]}")
        by_id[problem_id] = folder
        all_problems[folder] = problem
        collection = problem.get("collection")
        if not collection:
            collection = "extra" if problem_id.lstrip("0") in {"7", "8", "10", "12"} else "grind75"
        if collection == "extra":
            extra_count += 1
        else:
            grind_count += 1
    if grind_count != 75:
        fail(f"catalog: expected 75 Grind75 problems, found {grind_count}")
    if extra_count != 4:
        fail(f"catalog: expected 4 extras, found {extra_count}")
    for message in grind_difficulty_errors(all_problems):
        fail(message)
    for message in check_identity(all_problems):
        fail(message)

    def sort_key(problem: dict) -> tuple[int, int, str]:
        problem_id = str(problem["id"])
        collection = problem.get("collection") or (
            "extra" if problem_id.lstrip("0") in {"7", "8", "10", "12"} else "grind75"
        )
        try:
            number = int(problem_id)
        except ValueError:
            number = 10**9
        return (0 if collection == "grind75" else 1, number, problem["slug"])

    ordered = sorted(all_problems.values(), key=sort_key)
    last_four = [problem["id"] for problem in ordered[-4:]]
    if set(last_four) != EXTRAS:
        fail(f"catalog: extras must sort last, got {last_four}")

    if not args.no_generate_check:
        if generate.check_generated() != 0:
            fail("generated files are stale; run python scripts/generate-problems.py")

    if SEED_MANIFEST.exists():
        manifest_doc = load_json(SEED_MANIFEST)
        recorded = manifest_doc.get("files") or {}
        actual_files = {
            path.relative_to(ROOT).as_posix(): path
            for path in PROBLEMS_DIR.rglob("*")
            if path.is_file() and path.name != ".seed-manifest.json"
        }
        for rel, path in sorted(actual_files.items()):
            entry = recorded.get(rel)
            if not entry:
                fail(f"seed manifest: missing {rel}")
            elif entry.get("sha256") != sha256(path):
                fail(f"seed manifest: stale hash for {rel}")
        for rel in sorted(set(recorded) - set(actual_files)):
            fail(f"seed manifest: records missing file {rel}")
        ok(f"seed manifest: {len(actual_files)} files hashed")
    else:
        fail("seed manifest: assets/problems/.seed-manifest.json is missing")

    course = all_problems.get("016_course_schedule")
    if not course:
        fail("legacy: 016_course_schedule is missing")
    else:
        fixtures = course.get("test_cases") or []
        if not fixtures or fixtures[0].get("input", {}).get("prerequisites") != [[1, 0]]:
            fail("016_course_schedule: first fixture prerequisites must be [[1, 0]]")

    if not args.no_compile:
        for entry in entries:
            folder = f"{entry['id']}_{entry['slug']}"
            problem = all_problems.get(folder)
            if problem:
                validate_compile(problem, folder)

    if errors:
        print(f"validation failed with {len(errors)} error(s):", file=sys.stderr)
        for message in errors:
            print("  - " + message, file=sys.stderr)
        return 1
    print(f"catalog valid: {len(folders)} folders, {grind_count} Grind75, {extra_count} extras")
    print("grind difficulty: 24 Easy / 42 Medium / 9 Hard")
    print(f"fixtures: {sum(len(p.get('test_cases', [])) for p in all_problems.values())} total")
    print(f"checks: {len(checks)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
