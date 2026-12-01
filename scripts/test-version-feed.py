#!/usr/bin/env python3
"""Deterministic offline tests for OpenLeet version feed generation and validation.

All tests run strictly offline using Python stdlib and localhost HTTP server.
External network calls to hosts other than 127.0.0.1/localhost are strictly blocked.
"""

from __future__ import annotations

import http.server
import importlib.util
import json
import os
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

# Strict offline guard: fail immediately if anything attempts an external network call.
_orig_urlopen = urllib.request.urlopen


def guarded_urlopen(req: urllib.request.Request | str, *args, **kwargs):
    url = req.full_url if isinstance(req, urllib.request.Request) else str(req)
    parsed = urllib.parse.urlparse(url)
    if parsed.hostname not in ("127.0.0.1", "localhost"):
        raise AssertionError(f"EXTERNAL NETWORK CALL BLOCKED during offline tests: {url}")
    return _orig_urlopen(req, *args, **kwargs)


urllib.request.urlopen = guarded_urlopen

# Set testing flags before modules read env
os.environ["OPENLEET_TESTING"] = "1"
os.environ["OPENLEET_HTTP_ATTEMPTS"] = "1"

SCRIPTS_DIR = Path(__file__).resolve().parent
REPO_ROOT = SCRIPTS_DIR.parent


def import_script(name: str, path: Path):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ImportError(f"Cannot load spec from {path}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


gen_mod = import_script("generate_version_json", SCRIPTS_DIR / "generate-version-json.py")
val_mod = import_script("validate_version_json", SCRIPTS_DIR / "validate-version-json.py")


def make_release_assets(base_url: str, repo: str, tag: str, exclude_asset: str | None = None) -> list[dict]:
    names = [
        "openleet_Windows_x86_64.zip",
        "openleet_Windows_arm64.zip",
        "openleet_Linux_x86_64.tar.gz",
        "openleet_Linux_arm64.tar.gz",
        "openleet_Darwin_x86_64.tar.gz",
        "openleet_Darwin_arm64.tar.gz",
        "checksums.txt",
    ]
    assets = []
    for i, name in enumerate(names, 100):
        if exclude_asset and name == exclude_asset:
            continue
        assets.append({
            "id": i,
            "name": name,
            "size": 1024 * 1024 * 5,
            "url": f"{base_url}/repos/{repo}/releases/assets/{i}",
            "browser_download_url": f"https://github.com/{repo}/releases/download/{tag}/{name}",
        })
    return assets


def make_checksums_content(exclude_name: str | None = None) -> bytes:
    digests = {
        "openleet_Windows_x86_64.zip": "3a1da0b89f7aff68f91ae756919ad3dcad71861a00997ff14975f98a5ff0940f",
        "openleet_Windows_arm64.zip": "100ea5aca31ed046ec6f13885b9aa81775afb81b5f339d05ba04c38886ad6bce",
        "openleet_Linux_x86_64.tar.gz": "12ad37b477040db8d1f2c77ed5d960ce08adabb6afb1beaf027ff33d6aafdd5a",
        "openleet_Linux_arm64.tar.gz": "e8fd07087e91a9a58ec6ae60d3813179a8b757783cb000c25233cda6fee06bfe",
        "openleet_Darwin_x86_64.tar.gz": "c14e3eb6e8292447612cdc3ce6028aa2ea243ab084fd0b5d4d09637125c30b30",
        "openleet_Darwin_arm64.tar.gz": "133d2fff98149e151cc30a9e79ef7d3e27b0282b0434f9874d303b1a72497582",
    }
    lines = []
    for name, sha in digests.items():
        if exclude_name and name == exclude_name:
            continue
        lines.append(f"{sha}  {name}")
    return "\n".join(lines).encode("utf-8")


class MockGitHubHandler(http.server.BaseHTTPRequestHandler):
    def log_message(self, format: str, *args: object) -> None:
        # Suppress request logging in test stdout
        pass

    def do_GET(self) -> None:
        routes: dict[str, tuple[int, str, bytes]] = getattr(self.server, "routes", {})
        parsed = urllib.parse.urlparse(self.path)
        path = parsed.path

        response_tuple = routes.get(self.path) or routes.get(path)
        if response_tuple is None:
            self.send_response(404)
            self.send_header("Content-Type", "application/json")
            body = b'{"message": "Not Found"}'
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return

        status, content_type, body = response_tuple
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


class TestVersionFeed(unittest.TestCase):
    server: http.server.HTTPServer
    server_thread: threading.Thread
    base_url: str

    @classmethod
    def setUpClass(cls) -> None:
        cls.server = http.server.HTTPServer(("127.0.0.1", 0), MockGitHubHandler)
        cls.server.routes = {}
        cls.server_thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.server_thread.start()
        port = cls.server.server_address[1]
        cls.base_url = f"http://127.0.0.1:{port}"
        # Set default test environment URL so any unparameterized fallback routes locally
        os.environ["OPENLEET_GITHUB_API_URL"] = cls.base_url

    @classmethod
    def tearDownClass(cls) -> None:
        os.environ.pop("OPENLEET_GITHUB_API_URL", None)
        cls.server.shutdown()
        cls.server.server_close()

    def setUp(self) -> None:
        self.server.routes = {}

    def test_newest_nondraft_prerelease_selection(self) -> None:
        repo = "srikar-up/openleet"
        tag_stable = "v0.4.0"
        tag_prerelease = "v0.5.0-beta"

        assets_stable = make_release_assets(self.base_url, repo, tag_stable)
        assets_prerelease = make_release_assets(self.base_url, repo, tag_prerelease)

        rel_stable = {
            "name": f"OpenLeet {tag_stable}",
            "tag_name": tag_stable,
            "draft": False,
            "prerelease": False,
            "published_at": "2026-01-01T00:00:00Z",
            "assets": assets_stable,
        }
        rel_prerelease = {
            "name": f"OpenLeet {tag_prerelease}",
            "tag_name": tag_prerelease,
            "draft": False,
            "prerelease": True,
            "published_at": "2026-11-01T00:00:00Z",
            "assets": assets_prerelease,
        }

        self.server.routes = {
            f"/repos/{repo}/releases": (200, "application/json", json.dumps([rel_stable, rel_prerelease]).encode()),
            f"/repos/{repo}/releases/assets/106": (200, "application/octet-stream", make_checksums_content()),
        }

        feed = gen_mod.generate(repo=repo, api_root=self.base_url)
        self.assertEqual(feed["latest"]["tag"], tag_prerelease)
        self.assertEqual(feed["latest"]["channel"], "beta")
        self.assertTrue(feed["latest"]["prerelease"])
        self.assertFalse(feed["latest"]["draft"])

    def test_exclusive_newer_draft(self) -> None:
        repo = "srikar-up/openleet"
        tag_stable = "v0.4.0"
        tag_draft = "v0.6.0-draft"

        rel_stable = {
            "name": f"OpenLeet {tag_stable}",
            "tag_name": tag_stable,
            "draft": False,
            "prerelease": False,
            "published_at": "2026-01-01T00:00:00Z",
            "assets": make_release_assets(self.base_url, repo, tag_stable),
        }
        rel_draft = {
            "name": f"OpenLeet {tag_draft}",
            "tag_name": tag_draft,
            "draft": True,
            "prerelease": False,
            "published_at": "2026-12-01T00:00:00Z",
            "assets": make_release_assets(self.base_url, repo, tag_draft),
        }

        self.server.routes = {
            f"/repos/{repo}/releases": (200, "application/json", json.dumps([rel_draft, rel_stable]).encode()),
            f"/repos/{repo}/releases/assets/106": (200, "application/octet-stream", make_checksums_content()),
        }

        # Newer draft must be skipped in favor of older published release
        feed = gen_mod.generate(repo=repo, api_root=self.base_url)
        self.assertEqual(feed["latest"]["tag"], tag_stable)

        # When only draft releases exist, must exit with "no published release found"
        self.server.routes[f"/repos/{repo}/releases"] = (200, "application/json", json.dumps([rel_draft]).encode())
        with self.assertRaises(SystemExit) as ctx:
            gen_mod.generate(repo=repo, api_root=self.base_url)
        self.assertIn("no published release found", str(ctx.exception))

    def test_missing_required_asset_failure(self) -> None:
        repo = "srikar-up/openleet"
        tag = "v1.0.0"
        # Omit macos arm64 asset
        assets = make_release_assets(self.base_url, repo, tag, exclude_asset="openleet_Darwin_arm64.tar.gz")
        release = {
            "name": f"OpenLeet {tag}",
            "tag_name": tag,
            "draft": False,
            "prerelease": False,
            "published_at": "2026-01-01T00:00:00Z",
            "assets": assets,
        }
        self.server.routes = {
            f"/repos/{repo}/releases": (200, "application/json", json.dumps([release]).encode()),
            f"/repos/{repo}/releases/assets/106": (200, "application/octet-stream", make_checksums_content()),
        }
        with self.assertRaises(SystemExit) as ctx:
            gen_mod.generate(repo=repo, api_root=self.base_url)
        self.assertIn("release is missing assets", str(ctx.exception))
        self.assertIn("macos/arm64", str(ctx.exception))

    def test_missing_checksums_asset_failure(self) -> None:
        repo = "srikar-up/openleet"
        tag = "v1.0.0"
        # Omit checksums.txt asset
        assets = make_release_assets(self.base_url, repo, tag, exclude_asset="checksums.txt")
        release = {
            "name": f"OpenLeet {tag}",
            "tag_name": tag,
            "draft": False,
            "prerelease": False,
            "published_at": "2026-01-01T00:00:00Z",
            "assets": assets,
        }
        self.server.routes = {
            f"/repos/{repo}/releases": (200, "application/json", json.dumps([release]).encode()),
        }
        with self.assertRaises(SystemExit) as ctx:
            gen_mod.generate(repo=repo, api_root=self.base_url)
        self.assertIn("release has no checksums.txt asset", str(ctx.exception))

    def test_missing_sha256_in_checksums_failure(self) -> None:
        repo = "srikar-up/openleet"
        tag = "v1.0.0"
        assets = make_release_assets(self.base_url, repo, tag)
        release = {
            "name": f"OpenLeet {tag}",
            "tag_name": tag,
            "draft": False,
            "prerelease": False,
            "published_at": "2026-01-01T00:00:00Z",
            "assets": assets,
        }
        # checksums file missing SHA-256 for openleet_Windows_x86_64.zip
        incomplete_checksums = make_checksums_content(exclude_name="openleet_Windows_x86_64.zip")
        self.server.routes = {
            f"/repos/{repo}/releases": (200, "application/json", json.dumps([release]).encode()),
            f"/repos/{repo}/releases/assets/106": (200, "application/octet-stream", incomplete_checksums),
        }
        with self.assertRaises(SystemExit) as ctx:
            gen_mod.generate(repo=repo, api_root=self.base_url)
        self.assertIn("checksums.txt has no SHA-256 for openleet_Windows_x86_64.zip", str(ctx.exception))

    def test_stable_raw_feed_shape(self) -> None:
        repo = "srikar-up/openleet"
        tag = "v1.0.0"
        assets = make_release_assets(self.base_url, repo, tag)
        release = {
            "name": f"OpenLeet {tag}",
            "tag_name": tag,
            "draft": False,
            "prerelease": False,
            "published_at": "2026-05-01T12:00:00Z",
            "assets": assets,
            "html_url": f"https://github.com/{repo}/releases/tag/{tag}",
        }
        self.server.routes = {
            f"/repos/{repo}/releases": (200, "application/json", json.dumps([release]).encode()),
            f"/repos/{repo}/releases/assets/106": (200, "application/octet-stream", make_checksums_content()),
        }

        with tempfile.TemporaryDirectory() as tmpdir:
            feed_file = Path(tmpdir) / "version.json"
            feed = gen_mod.generate(repo=repo, output=feed_file, api_root=self.base_url)

            # Check schema structure
            self.assertEqual(feed["schemaVersion"], 1)
            self.assertEqual(feed["name"], "OpenLeet")
            self.assertEqual(feed["repo"], repo)
            self.assertEqual(feed["homepage"], f"https://github.com/{repo}")

            # Check latest
            self.assertEqual(feed["latest"]["tag"], "v1.0.0")
            self.assertEqual(feed["latest"]["version"], "1.0.0")
            self.assertEqual(feed["latest"]["channel"], "stable")
            self.assertFalse(feed["latest"]["prerelease"])
            self.assertFalse(feed["latest"]["draft"])

            # Check downloads keys
            self.assertIn("windows", feed["downloads"])
            self.assertIn("linux", feed["downloads"])
            self.assertIn("macos", feed["downloads"])
            for os_name in ("windows", "linux", "macos"):
                for arch in ("x86_64", "arm64"):
                    self.assertIn(arch, feed["downloads"][os_name])
                    d = feed["downloads"][os_name][arch]
                    self.assertTrue(d["sha256"])
                    self.assertTrue(d["apiUrl"])
                    self.assertTrue(d["url"])
                    self.assertGreater(d["size"], 0)

            # Check install commands
            self.assertIn("irm ", feed["install"]["windows"]["powershell"])
            self.assertIn("curl", feed["install"]["linux"]["installer"])
            self.assertIn("wget", feed["install"]["linux"]["installer"])

            # Verify with validator
            validated_data = val_mod.validate_feed(feed_file, repo=repo, api_root=self.base_url)
            self.assertEqual(validated_data["latest"]["tag"], "v1.0.0")

    def test_malformed_release_and_api_responses(self) -> None:
        repo = "srikar-up/openleet"

        # 404 response
        self.server.routes = {
            f"/repos/{repo}/releases": (404, "application/json", b'{"message": "Not Found"}'),
        }
        with self.assertRaises((urllib.error.HTTPError, SystemExit)):
            gen_mod.generate(repo=repo, api_root=self.base_url)

        # Malformed non-JSON response
        self.server.routes = {
            f"/repos/{repo}/releases": (200, "text/plain", b"this is not json at all!"),
        }
        with self.assertRaises(json.JSONDecodeError):
            gen_mod.generate(repo=repo, api_root=self.base_url)

        # Unexpected JSON structure (dict instead of list)
        self.server.routes = {
            f"/repos/{repo}/releases": (200, "application/json", b'{"message": "Rate limit reached"}'),
        }
        with self.assertRaises(SystemExit) as ctx:
            gen_mod.generate(repo=repo, api_root=self.base_url)
        self.assertIn("unexpected releases response", str(ctx.exception))

        # Test validator against malformed feed JSON
        with tempfile.TemporaryDirectory() as tmpdir:
            bad_feed_file = Path(tmpdir) / "bad.json"

            # Bad JSON syntax
            bad_feed_file.write_text("invalid json", encoding="utf-8")
            with self.assertRaises(SystemExit) as ctx:
                val_mod.validate_feed(bad_feed_file)
            self.assertIn("not valid JSON", str(ctx.exception))

            # Non-semver version
            bad_feed_file.write_text(json.dumps({
                "schemaVersion": 1,
                "repo": repo,
                "latest": {"tag": "v1.invalid", "version": "1.invalid"},
            }), encoding="utf-8")
            with self.assertRaises(SystemExit) as ctx:
                val_mod.validate_feed(bad_feed_file, repo=repo)
            self.assertIn("not semver", str(ctx.exception))

            # Missing required platform download
            bad_feed_file.write_text(json.dumps({
                "schemaVersion": 1,
                "repo": repo,
                "latest": {
                    "tag": "v1.0.0",
                    "version": "1.0.0",
                    "channel": "stable",
                    "prerelease": False,
                    "releaseUrl": f"https://github.com/{repo}/releases/tag/v1.0.0",
                    "checksumsUrl": f"https://github.com/{repo}/releases/download/v1.0.0/checksums.txt",
                },
                "downloads": {"windows": {}},
            }), encoding="utf-8")
            with self.assertRaises(SystemExit) as ctx:
                val_mod.validate_feed(bad_feed_file, repo=repo)
            self.assertIn("downloads.windows.x86_64 is missing", str(ctx.exception))

    def test_output_path_behavior(self) -> None:
        repo = "srikar-up/openleet"
        tag = "v1.0.0"
        assets = make_release_assets(self.base_url, repo, tag)
        release = {
            "name": f"OpenLeet {tag}",
            "tag_name": tag,
            "draft": False,
            "prerelease": False,
            "published_at": "2026-05-01T12:00:00Z",
            "assets": assets,
            "html_url": f"https://github.com/{repo}/releases/tag/{tag}",
        }
        self.server.routes = {
            f"/repos/{repo}/releases": (200, "application/json", json.dumps([release]).encode()),
            f"/repos/{repo}/releases/assets/106": (200, "application/octet-stream", make_checksums_content()),
        }

        with tempfile.TemporaryDirectory() as tmpdir:
            custom_out = Path(tmpdir) / "sub" / "custom-feed.json"
            # Test passing CLI arguments --output and --api-root to main
            gen_mod.main([
                "--repo", repo,
                "--api-root", self.base_url,
                "--output", str(custom_out),
            ])
            self.assertTrue(custom_out.exists())
            data = json.loads(custom_out.read_text(encoding="utf-8"))
            self.assertEqual(data["latest"]["tag"], "v1.0.0")

            # Test env var override for output path and API URL
            env_out = Path(tmpdir) / "env-feed.json"
            old_feed_env = os.environ.get("OPENLEET_VERSION_JSON")
            old_api_env = os.environ.get("OPENLEET_GITHUB_API_URL")
            try:
                os.environ["OPENLEET_VERSION_JSON"] = str(env_out)
                os.environ["OPENLEET_GITHUB_API_URL"] = self.base_url
                gen_mod.main(["--repo", repo])
                self.assertTrue(env_out.exists())
                env_data = json.loads(env_out.read_text(encoding="utf-8"))
                self.assertEqual(env_data["latest"]["tag"], "v1.0.0")
            finally:
                if old_feed_env is not None:
                    os.environ["OPENLEET_VERSION_JSON"] = old_feed_env
                else:
                    os.environ.pop("OPENLEET_VERSION_JSON", None)
                if old_api_env is not None:
                    os.environ["OPENLEET_GITHUB_API_URL"] = old_api_env
                else:
                    os.environ.pop("OPENLEET_GITHUB_API_URL", None)

    def test_workflow_yamls_structure(self) -> None:
        release_yml_path = REPO_ROOT / ".github" / "workflows" / "release.yml"
        self.assertTrue(release_yml_path.exists(), "release.yml must exist")
        release_yml = release_yml_path.read_text(encoding="utf-8")

        self.assertIn("v*", release_yml)
        self.assertIn("contents: write", release_yml)
        self.assertIn("actions/checkout@v4", release_yml)
        self.assertIn("fetch-depth: 0", release_yml)
        self.assertIn("actions/setup-go@v5", release_yml)
        self.assertIn("go-version-file: go.mod", release_yml)
        self.assertIn("go test ./...", release_yml)
        self.assertIn("goreleaser/goreleaser-action@v6", release_yml)
        self.assertIn('version: "~> v2"', release_yml)
        self.assertIn("release --clean", release_yml)
        self.assertIn("secrets.GITHUB_TOKEN", release_yml)

        ci_yml_path = REPO_ROOT / ".github" / "workflows" / "ci.yml"
        self.assertTrue(ci_yml_path.exists(), "ci.yml must exist")
        ci_yml = ci_yml_path.read_text(encoding="utf-8")

        self.assertIn("python3 scripts/test-version-feed.py", ci_yml)
        self.assertIn("python3 scripts/validate-version-json.py", ci_yml)
        self.assertIn("python3 scripts/generate-problems.py --check", ci_yml)
        self.assertIn("python3 scripts/validate-problems.py --no-compile", ci_yml)
        self.assertIn("python3 scripts/test_problemgen.py", ci_yml)
        self.assertIn("python3 scripts/update-seed-manifest.py --check", ci_yml)
        self.assertIn("contents: read", ci_yml)

    def test_validate_existing_version_json(self) -> None:
        # Validate that the actual repository version.json passes validation
        data = val_mod.validate_feed()
        self.assertEqual(data["schemaVersion"], 1)
        self.assertTrue(data["latest"]["tag"].startswith("v"))


if __name__ == "__main__":
    unittest.main()
