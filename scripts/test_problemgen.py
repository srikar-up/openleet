#!/usr/bin/env python3
"""Standard-library tests for the offline problem generator and validator.

The tests never write into the real repository assets. Negative generator tests
use temporary manifests/source directories; validator tests use in-memory copies
of a real generated problem and pass description text directly.
"""

from __future__ import annotations

import copy
import importlib.util
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TOOLS = ROOT / "tools" / "problemgen"
sys.path.insert(0, str(TOOLS))
import generate  # noqa: E402
import reference  # noqa: E402

SPEC = importlib.util.spec_from_file_location("openleet_validate_problems", ROOT / "scripts" / "validate-problems.py")
assert SPEC and SPEC.loader
validator = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(validator)

SEED_SPEC = importlib.util.spec_from_file_location("openleet_seed_manifest", ROOT / "scripts" / "update-seed-manifest.py")
assert SEED_SPEC and SEED_SPEC.loader
seed_manifest = importlib.util.module_from_spec(SEED_SPEC)
SEED_SPEC.loader.exec_module(seed_manifest)

REAL_MANIFEST = TOOLS / "manifest.json"
SAMPLE_FOLDER = "018_valid_palindrome"
SAMPLE_DESCRIPTION = "# Valid Palindrome\n"


def load_sample() -> dict:
    path = ROOT / "assets" / "problems" / SAMPLE_FOLDER / "problem.json"
    return json.loads(path.read_text(encoding="utf-8"))


def run_script(name: str, *arguments: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(ROOT / "scripts" / name), *arguments],
        cwd=ROOT,
        capture_output=True,
        text=True,
        timeout=300,
    )


class CatalogCheckpointTests(unittest.TestCase):
    def test_valid_79_catalog(self) -> None:
        result = run_script("validate-problems.py", "--no-compile", "--no-generate-check")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("catalog valid: 79 folders, 75 Grind75, 4 extras", result.stdout)

    def test_generate_check_is_idempotent(self) -> None:
        first = run_script("generate-problems.py", "--check")
        second = run_script("generate-problems.py", "--check")
        self.assertEqual(first.returncode, 0, first.stderr)
        self.assertEqual(second.returncode, 0, second.stderr)
        self.assertIn("generated problems are current (62 folders)", first.stdout)

    def test_every_generated_problem_has_required_schema(self) -> None:
        manifest = json.loads(REAL_MANIFEST.read_text(encoding="utf-8"))
        for entry in manifest["problems"]:
            folder = f"{entry['id']}_{entry['slug']}"
            problem = json.loads((ROOT / "assets" / "problems" / folder / "problem.json").read_text(encoding="utf-8"))
            validator.errors.clear()
            description = (ROOT / "assets" / "problems" / folder / "description.md").read_text(encoding="utf-8")
            validator.validate_problem(problem, folder, True, description_text=description)
            self.assertEqual(validator.errors, [], f"{folder}: {validator.errors}")
            self.assertGreaterEqual(len(problem["templates"]), 4)
            self.assertGreaterEqual(len(problem["examples"]), 1)
            self.assertGreaterEqual(len(problem["constraints"]), 1)
            self.assertGreaterEqual(len([t for t in problem["test_cases"] if t["is_hidden"]]), 2)
            for language in ("python", "go", "java", "cpp"):
                self.assertTrue(problem["templates"][language].strip())
                self.assertTrue(problem["entrypoints"][language].strip())


    def test_grind75_difficulty_counts(self) -> None:
        problems = {}
        for folder in (ROOT / "assets" / "problems").iterdir():
            path = folder / "problem.json"
            if folder.is_dir() and path.exists():
                problems[folder.name] = json.loads(path.read_text(encoding="utf-8"))
        self.assertEqual(validator.grind_difficulty_errors(problems), [])
        grind_counts = {"Easy": 0, "Medium": 0, "Hard": 0}
        for problem in problems.values():
            problem_id = str(problem["id"])
            collection = problem.get("collection") or ("extra" if problem_id.lstrip("0") in {"7", "8", "10", "12"} else "grind75")
            if collection == "grind75":
                grind_counts[problem["difficulty"]] += 1
        self.assertEqual(grind_counts, {"Easy": 24, "Medium": 42, "Hard": 9})

    def test_grind_difficulty_error_names_offending_ids(self) -> None:
        problems = {}
        for folder in (ROOT / "assets" / "problems").iterdir():
            path = folder / "problem.json"
            if folder.is_dir() and path.exists():
                problems[folder.name] = json.loads(path.read_text(encoding="utf-8"))
        problems["022_lowest_common_ancestor_of_a_binary_search_tree"]["difficulty"] = "Medium"
        messages = "\n".join(validator.grind_difficulty_errors(problems))
        self.assertIn("23 Easy / 43 Medium / 9 Hard", messages)
        self.assertIn("022", messages)


class SeedHashTests(unittest.TestCase):
    def test_text_line_endings_hash_identically(self) -> None:
        lf = b'{"id":"001","title":"Two Sum"}\n'
        crlf = lf.replace(b"\n", b"\r\n")
        self.assertEqual(
            seed_manifest.seed_hash(Path("problem.json"), lf),
            seed_manifest.seed_hash(Path("problem.json"), crlf),
        )
        self.assertEqual(
            seed_manifest.seed_hash(Path("description.md"), lf),
            seed_manifest.seed_hash(Path("description.md"), lf.replace(b"\n", b"\r")),
        )

    def test_binary_hash_is_raw(self) -> None:
        raw = bytes([0, 13, 10, 255])
        self.assertNotEqual(
            seed_manifest.seed_hash(Path("logo.png"), raw),
            seed_manifest.seed_hash(Path("logo.png"), raw.replace(b"\r\n", b"\n")),
        )


class ValidatorFailureTests(unittest.TestCase):
    def assert_fails(self, problem: dict, expected: str, folder: str = SAMPLE_FOLDER) -> None:
        validator.errors.clear()
        validator.validate_problem(problem, folder, True, description_text=SAMPLE_DESCRIPTION)
        joined = "\n".join(validator.errors)
        self.assertIn(expected, joined)

    def test_duplicate_public_hidden_input_rejected(self) -> None:
        problem = load_sample()
        public = next(t for t in problem["test_cases"] if not t["is_hidden"])
        hidden = copy.deepcopy(public)
        hidden["id"] = "hidden_duplicate"
        hidden["is_hidden"] = True
        problem["test_cases"] = [public, hidden]
        self.assert_fails(problem, "duplicate fixture input")

    def test_duplicate_hidden_hidden_input_rejected(self) -> None:
        problem = load_sample()
        hidden = next(t for t in problem["test_cases"] if t["is_hidden"])
        second = copy.deepcopy(hidden)
        second["id"] = "hidden_duplicate"
        problem["test_cases"] = [hidden, second]
        self.assert_fails(problem, "duplicate fixture input")

    def test_duplicate_test_id_rejected(self) -> None:
        problem = load_sample()
        hidden = next(t for t in problem["test_cases"] if t["is_hidden"])
        second = copy.deepcopy(hidden)
        second["input"] = {"s": "another-input"}
        problem["test_cases"] = [hidden, second]
        self.assert_fails(problem, "duplicate fixture id")

    def test_duplicate_problem_id_and_slug_rejected(self) -> None:
        first = load_sample()
        second = copy.deepcopy(first)
        messages = validator.check_identity({"018_valid_palindrome": first, "018_other": second})
        joined = "\n".join(messages)
        self.assertIn("duplicate id", joined)
        self.assertIn("duplicate slug", joined)

    def test_folder_slug_mismatch_rejected(self) -> None:
        problem = load_sample()
        validator.errors.clear()
        validator.validate_problem(problem, "018_wrong_slug", True, description_text=SAMPLE_DESCRIPTION)
        self.assertIn("folder does not match id_slug", "\n".join(validator.errors))

    def test_missing_public_fixture_rejected(self) -> None:
        problem = load_sample()
        problem["test_cases"] = [t for t in problem["test_cases"] if t["is_hidden"]]
        self.assert_fails(problem, "no public fixtures")

    def test_missing_hidden_fixture_rejected(self) -> None:
        problem = load_sample()
        problem["test_cases"] = [t for t in problem["test_cases"] if not t["is_hidden"]]
        self.assert_fails(problem, "no hidden fixtures")

    def test_invalid_driver_rejected(self) -> None:
        problem = load_sample()
        problem["driver"] = "telepathy"
        self.assert_fails(problem, "invalid driver")

    def test_invalid_compare_rejected(self) -> None:
        problem = load_sample()
        problem["compare"] = "vibes"
        self.assert_fails(problem, "invalid compare")

    def test_missing_template_rejected(self) -> None:
        problem = load_sample()
        del problem["templates"]["java"]
        self.assert_fails(problem, "missing java template")

    def test_missing_examples_or_constraints_rejected(self) -> None:
        problem = load_sample()
        problem["examples"] = []
        problem["constraints"] = []
        validator.errors.clear()
        validator.validate_problem(problem, SAMPLE_FOLDER, True, description_text=SAMPLE_DESCRIPTION)
        joined = "\n".join(validator.errors)
        self.assertIn("examples are empty", joined)
        self.assertIn("constraints are empty", joined)


class GeneratorFailureTests(unittest.TestCase):
    def test_missing_cached_source_fails_closed(self) -> None:
        original = (generate.MANIFEST_PATH, generate.SOURCE_DIR, generate.PROBLEMS_DIR)
        try:
            with tempfile.TemporaryDirectory() as directory:
                temp = Path(directory)
                manifest = json.loads(REAL_MANIFEST.read_text(encoding="utf-8"))
                manifest_path = temp / "manifest.json"
                manifest_path.write_text(json.dumps(manifest), encoding="utf-8")
                source_dir = temp / "source"
                source_dir.mkdir()
                generate.MANIFEST_PATH = manifest_path
                generate.SOURCE_DIR = source_dir
                generate.PROBLEMS_DIR = temp / "problems"
                with self.assertRaises(generate.GenerationError) as caught:
                    generate.generate_all(check=False)
                self.assertIn("missing cached source", str(caught.exception))
        finally:
            generate.MANIFEST_PATH, generate.SOURCE_DIR, generate.PROBLEMS_DIR = original

    def test_missing_official_template_fails_closed(self) -> None:
        manifest = json.loads(REAL_MANIFEST.read_text(encoding="utf-8"))
        entry = next(e for e in manifest["problems"] if e["id"] == "018")
        question = json.loads((TOOLS / "source" / "leetcode" / f"{entry['leetcode_slug']}.json").read_text(encoding="utf-8"))
        question["codeSnippets"] = [s for s in question["codeSnippets"] if s["langSlug"] != "java"]
        with self.assertRaises(generate.GenerationError) as caught:
            generate.build_problem(entry, question)
        self.assertIn("missing the official java code snippet", str(caught.exception))

    def test_missing_hidden_tests_fails_closed(self) -> None:
        manifest = json.loads(REAL_MANIFEST.read_text(encoding="utf-8"))
        entry = copy.deepcopy(next(e for e in manifest["problems"] if e["id"] == "018"))
        entry["hidden_tests"] = []
        question = json.loads((TOOLS / "source" / "leetcode" / f"{entry['leetcode_slug']}.json").read_text(encoding="utf-8"))
        with self.assertRaises(generate.GenerationError) as caught:
            generate.build_problem(entry, question)
        self.assertIn("has no hidden fixtures", str(caught.exception))

    def test_unknown_signature_type_fails_closed(self) -> None:
        with self.assertRaises(generate.GenerationError):
            generate.norm_type("BogusTree")

    def test_reference_rejects_unknown_slug(self) -> None:
        with self.assertRaises(KeyError):
            reference.solve("not_a_problem", "function", {}, param_names=[])


if __name__ == "__main__":
    unittest.main(verbosity=2)
