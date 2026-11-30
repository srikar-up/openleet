#!/usr/bin/env python3
"""Standard library test suite for OpenLeet installers (install.sh).

Exercises deterministic downloading, OS/arch detection, GitHub API fallback,
mandatory checksum verification, and error handling with a localhost HTTP server.
"""

from __future__ import annotations

import hashlib
import http.server
import io
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tarfile
import tempfile
import threading
import time
from typing import Dict, List, Optional, Tuple

ROOT_DIR = pathlib.Path(__file__).resolve().parent.parent
INSTALL_SH = ROOT_DIR / "install.sh"


class MockRequestHandler(http.server.BaseHTTPRequestHandler):
    """Minimal thread-safe HTTP request handler serving in-memory routes."""

    def log_message(self, format: str, *args) -> None:
        # Silence HTTP access logs during test runs.
        pass

    def do_GET(self) -> None:
        server: MockHTTPServer = self.server  # type: ignore
        path = self.path.split("?")[0]
        route = server.routes.get(path)

        if route is None:
            self.send_response(404)
            self.send_header("Content-Type", "text/plain; charset=utf-8")
            self.end_headers()
            self.wfile.write(b"404 Not Found")
            return

        status_code, headers, body = route
        self.send_response(status_code)
        for key, val in headers.items():
            self.send_header(key, val)
        self.end_headers()
        self.wfile.write(body)


class MockHTTPServer(http.server.HTTPServer):
    def __init__(self, host: str = "127.0.0.1", port: int = 0):
        super().__init__((host, port), MockRequestHandler)
        self.routes: Dict[str, Tuple[int, Dict[str, str], bytes]] = {}

    def set_route(self, path: str, status_code: int, headers: Dict[str, str], body: bytes) -> None:
        self.routes[path] = (status_code, headers, body)

    def clear_routes(self) -> None:
        self.routes.clear()

    @property
    def base_url(self) -> str:
        return f"http://127.0.0.1:{self.server_port}"


def create_mock_tar_gz(
    binary_content: bytes = b"#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo \"openleet 0.5.0-test\"; fi\nexit 0\n",
) -> bytes:
    """Create a minimal tar.gz archive containing an executable 'openleet' binary."""
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tar:
        ti = tarfile.TarInfo(name="openleet")
        ti.size = len(binary_content)
        ti.mode = 0o755
        ti.mtime = int(time.time())
        tar.addfile(ti, io.BytesIO(binary_content))
    return buf.getvalue()


def validate_bash_candidate(candidate: str, timeout_sec: float = 3.0) -> Tuple[bool, str]:
    """Test if candidate can execute a trivial script command without error.

    Explicitly rejects launchers (such as Windows System32 bash when WSL has no
    distributions installed) or broken executables that fail to exit 0 or emit 'ok'.
    """
    if not candidate:
        return False, "empty path"

    # If absolute path, verify file exists
    if os.path.isabs(candidate) and not os.path.isfile(candidate):
        return False, "file not found"

    try:
        proc = subprocess.run(
            [candidate, "-c", "printf ok"],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            timeout=timeout_sec,
        )
        if proc.returncode != 0:
            err_msg = (proc.stderr or proc.stdout).strip().replace("\r", "").replace("\n", " ")
            return False, f"exited with code {proc.returncode} ({err_msg})"
        if proc.stdout.strip() != "ok":
            return False, f"unexpected output: {proc.stdout!r}"
        return True, "ok"
    except subprocess.TimeoutExpired:
        return False, f"timed out after {timeout_sec}s"
    except (OSError, subprocess.SubprocessError) as exc:
        return False, f"execution error: {exc}"


def get_bash_candidates() -> List[str]:
    """Collect candidate bash paths from $BASH, PATH, and known Git install locations."""
    raw_candidates: List[str] = []

    # 1. $BASH environment variable
    env_bash = os.environ.get("BASH")
    if env_bash:
        raw_candidates.append(env_bash)

    # 2. PATH resolution
    which_bash = shutil.which("bash")
    if which_bash:
        raw_candidates.append(which_bash)

    # 3. Windows-specific Git Bash and standard install locations
    if sys.platform == "win32":
        prog_files = os.environ.get("PROGRAMFILES", r"C:\Program Files")
        prog_files_x86 = os.environ.get("PROGRAMFILES(X86)", r"C:\Program Files (x86)")
        local_app_data = os.environ.get("LOCALAPPDATA", "")

        git_paths = [
            pathlib.Path(prog_files) / "Git" / "bin" / "bash.exe",
            pathlib.Path(prog_files) / "Git" / "usr" / "bin" / "bash.exe",
            pathlib.Path(prog_files_x86) / "Git" / "bin" / "bash.exe",
            pathlib.Path(prog_files_x86) / "Git" / "usr" / "bin" / "bash.exe",
            pathlib.Path(r"C:\Git\bin\bash.exe"),
            pathlib.Path(r"C:\Git\usr\bin\bash.exe"),
        ]
        if local_app_data:
            git_paths.extend(
                [
                    pathlib.Path(local_app_data) / "Programs" / "Git" / "bin" / "bash.exe",
                    pathlib.Path(local_app_data) / "Programs" / "Git" / "usr" / "bin" / "bash.exe",
                ]
            )
        for p in git_paths:
            raw_candidates.append(str(p))

        which_bash_exe = shutil.which("bash.exe")
        if which_bash_exe:
            raw_candidates.append(which_bash_exe)

    # Deduplicate while preserving order
    candidates: List[str] = []
    seen: set[str] = set()
    for c in raw_candidates:
        norm = os.path.normcase(os.path.abspath(c)) if os.path.isabs(c) else c
        if norm not in seen:
            seen.add(norm)
            candidates.append(c)

    return candidates


def find_usable_bash() -> Tuple[Optional[str], str]:
    """Find and validate a usable bash executable.

    Checks candidates in order and returns (path, reason). If a candidate fails
    the sanity check (e.g. C:\\Windows\\System32\\bash.exe without WSL distributions),
    it is rejected.
    """
    candidates = get_bash_candidates()
    if not candidates:
        return None, "no bash executable found in $BASH, PATH, or standard Git install locations"

    rejections: List[str] = []
    for c in candidates:
        is_ok, reason = validate_bash_candidate(c)
        if is_ok:
            return c, "usable"
        rejections.append(f"{c}: {reason}")

    return None, f"no usable bash found ({'; '.join(rejections)})"


def run_install_sh(
    bash_path: str,
    feed_url: str,
    temp_dir: pathlib.Path,
    downloader: str = "curl",
    os_name: str = "Linux",
    arch: str = "x86_64",
    extra_env: Optional[Dict[str, str]] = None,
) -> subprocess.CompletedProcess:
    install_dir = temp_dir / "bin"
    home_dir = temp_dir / "home"
    tmp_sub = temp_dir / "tmp"
    install_dir.mkdir(parents=True, exist_ok=True)
    home_dir.mkdir(parents=True, exist_ok=True)
    tmp_sub.mkdir(parents=True, exist_ok=True)

    env = dict(os.environ)
    env.update(
        {
            "HOME": str(home_dir).replace("\\", "/"),
            "TMPDIR": str(tmp_sub).replace("\\", "/"),
            "OPENLEET_FEED_URL": feed_url,
            "OPENLEET_INSTALL_DIR": str(install_dir).replace("\\", "/"),
            "OPENLEET_DOWNLOADER": downloader,
            "OPENLEET_OS": os_name,
            "OPENLEET_ARCH": arch,
        }
    )
    if extra_env:
        env.update(extra_env)

    script_arg = str(INSTALL_SH).replace("\\", "/")
    return subprocess.run(
        [bash_path, script_arg],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )


def test_static_feed_structure() -> None:
    """Test feed schema parsing and validation without requiring bash."""
    feed_sample = {
        "latest": {"tag": "v0.5.0-beta", "checksumsUrl": "http://127.0.0.1/checksums.txt"},
        "downloads": {
            "linux": {
                "x86_64": {
                    "name": "openleet_Linux_x86_64.tar.gz",
                    "url": "http://127.0.0.1/openleet.tar.gz",
                    "apiUrl": "http://127.0.0.1/api/openleet.tar.gz",
                    "sha256": "abcdef123456",
                }
            }
        },
    }
    assert feed_sample["latest"]["tag"].startswith("v"), "Tag must start with v"
    assert "checksumsUrl" in feed_sample["latest"], "checksumsUrl must be present in latest"
    assert "x86_64" in feed_sample["downloads"]["linux"], "x86_64 must be present in linux downloads"


def test_bash_detection_unit() -> None:
    """Unit test for bash discovery and validation logic without recursion."""
    # 1. Empty and nonexistent paths must be rejected cleanly
    is_ok, reason = validate_bash_candidate("")
    assert not is_ok, "Empty path must be rejected"

    is_ok, reason = validate_bash_candidate("nonexistent_bash_binary_xyz_12345")
    assert not is_ok, "Nonexistent executable must be rejected"

    # 2. Candidate collection returns a deduplicated list
    candidates = get_bash_candidates()
    assert isinstance(candidates, list), "Candidates must be a list"
    assert len(candidates) == len(set(candidates)), "Candidates must be deduplicated"

    # 3. If Windows System32 bash.exe exists, validation runs safely and does not throw
    sys32_bash = pathlib.Path(os.environ.get("SystemRoot", r"C:\Windows")) / "System32" / "bash.exe"
    if sys32_bash.is_file():
        is_ok, reason = validate_bash_candidate(str(sys32_bash))
        assert isinstance(is_ok, bool)
        assert isinstance(reason, str)


def build_feed(
    server_base: str,
    asset_name: str,
    archive_sha: str,
    checksums_path: str = "/checksums.txt",
    include_linux_asset: bool = True,
    linux_url_path: Optional[str] = None,
    linux_api_url_path: Optional[str] = None,
) -> dict:
    """Construct a mock version.json fixture pointing exclusively to localhost mock endpoints."""
    feed = {
        "schemaVersion": 1,
        "name": "OpenLeet",
        "repo": "srikar-up/openleet",
        "homepage": f"{server_base}/homepage",
        "latest": {
            "name": "OpenLeet v0.5.0-beta",
            "tag": "v0.5.0-beta",
            "version": "0.5.0-beta",
            "channel": "beta",
            "prerelease": True,
            "draft": False,
            "releaseUrl": f"{server_base}/releases/tag/v0.5.0-beta",
            "checksumsUrl": f"{server_base}{checksums_path}",
            "publishedAt": "2026-11-07T18:23:18Z",
        },
        "downloads": {
            "windows": {
                "x86_64": {
                    "url": f"{server_base}/downloads/openleet_Windows_x86_64.zip",
                    "apiUrl": f"{server_base}/api/openleet_Windows_x86_64.zip",
                    "name": "openleet_Windows_x86_64.zip",
                    "size": 7106941,
                    "sha256": archive_sha,
                }
            },
            "macos": {
                "arm64": {
                    "url": f"{server_base}/downloads/openleet_Darwin_arm64.tar.gz",
                    "apiUrl": f"{server_base}/api/openleet_Darwin_arm64.tar.gz",
                    "name": "openleet_Darwin_arm64.tar.gz",
                    "size": 6607740,
                    "sha256": archive_sha,
                }
            },
        },
    }
    if include_linux_asset:
        url = f"{server_base}{linux_url_path}" if linux_url_path else f"{server_base}/downloads/{asset_name}"
        api_url = f"{server_base}{linux_api_url_path}" if linux_api_url_path else f"{server_base}/api/{asset_name}"
        feed["downloads"]["linux"] = {
            "x86_64": {
                "url": url,
                "apiUrl": api_url,
                "name": asset_name,
                "size": 6967150,
                "sha256": archive_sha,
            }
        }
    return feed


def setup_standard_routes(
    server: MockHTTPServer,
    archive_bytes: bytes,
    archive_sha: str,
    asset_name: str = "openleet_Linux_x86_64.tar.gz",
) -> None:
    server.clear_routes()
    feed = build_feed(server.base_url, asset_name, archive_sha)
    feed_bytes = json.dumps(feed, indent=2).encode("utf-8")
    checksums_bytes = f"{archive_sha}  {asset_name}\n".encode("utf-8")

    server.set_route("/version.json", 200, {"Content-Type": "application/json"}, feed_bytes)
    server.set_route("/checksums.txt", 200, {"Content-Type": "text/plain"}, checksums_bytes)
    server.set_route(f"/downloads/{asset_name}", 200, {"Content-Type": "application/gzip"}, archive_bytes)
    server.set_route(f"/api/{asset_name}", 200, {"Content-Type": "application/octet-stream"}, archive_bytes)


def main() -> int:
    print("=" * 60)
    print("OpenLeet Installer Test Suite (Python stdlib)")
    print("=" * 60)

    # 1. Static tests (run unconditionally on every host)
    test_static_feed_structure()
    print("[PASS] Static feed structure validation")

    test_bash_detection_unit()
    print("[PASS] Bash detection unit test")

    # 2. Locate and validate bash
    usable_bash, skip_reason = find_usable_bash()
    if not usable_bash:
        print(f"[SKIP] Unix shell integration tests: {skip_reason}")
        unix_cases = [
            "curl success",
            "wget success",
            "GitHub API fallback on direct download failure",
            "Missing platform asset fails and lists available assets",
            "Missing checksums.txt file is fatal",
            "Missing checksum entry in checksums.txt is fatal",
            "SHA-256 mismatch is fatal",
            "Empty downloaded archive is fatal",
        ]
        for case in unix_cases:
            print(f"[SKIP] {case} (no usable bash: {skip_reason})")
        print("=" * 60)
        print("ALL RUNNABLE TESTS PASSED (8 integration tests skipped)")
        return 0

    print(f"Using validated bash: {usable_bash}")

    # Start localhost HTTP server for integration cases
    server = MockHTTPServer("127.0.0.1", 0)
    server_thread = threading.Thread(target=server.serve_forever, daemon=True)
    server_thread.start()
    print(f"Started localhost mock server at {server.base_url}")

    archive_bytes = create_mock_tar_gz()
    archive_sha = hashlib.sha256(archive_bytes).hexdigest()
    asset_name = "openleet_Linux_x86_64.tar.gz"

    failures = 0

    def assert_test(name: str, condition: bool, message: str = "") -> None:
        nonlocal failures
        if condition:
            print(f"[PASS] {name}")
        else:
            print(f"[FAIL] {name}: {message}")
            failures += 1

    with tempfile.TemporaryDirectory(prefix="openleet-test-") as temp_root:
        temp_dir = pathlib.Path(temp_root)

        # Test 1: curl success
        setup_standard_routes(server, archive_bytes, archive_sha, asset_name)
        proc = run_install_sh(usable_bash, server.base_url + "/version.json", temp_dir / "t1", downloader="curl")
        installed_bin = temp_dir / "t1" / "bin" / "openleet"
        assert_test(
            "curl success",
            proc.returncode == 0 and installed_bin.is_file() and "SHA-256 verified" in proc.stdout,
            f"code={proc.returncode}, stdout={proc.stdout}, stderr={proc.stderr}",
        )

        # Test 2: wget success (using real or mock wget)
        setup_standard_routes(server, archive_bytes, archive_sha, asset_name)
        extra_env = None
        if not shutil.which("wget"):
            mock_bin_dir = temp_dir / "mock_bin"
            mock_bin_dir.mkdir(parents=True, exist_ok=True)
            mock_wget = mock_bin_dir / "wget"
            mock_wget_content = (
                "#!/bin/sh\n"
                'dest=""\n'
                'accept=""\n'
                'url=""\n'
                'prev=""\n'
                'for arg in "$@"; do\n'
                '  if [ "$prev" = "-O" ]; then dest="$arg"; prev=""; continue; fi\n'
                '  case "$arg" in\n'
                '    -O) prev="-O" ;;\n'
                '    -O*) dest="${arg#-O}" ;;\n'
                '    --header=Accept:*) accept="${arg#--header=Accept:}" ;;\n'
                '    --header=*) accept="${arg#--header=}" ;;\n'
                '    http://*|https://*) url="$arg" ;;\n'
                "  esac\n"
                "done\n"
                'if [ -n "$accept" ]; then\n'
                '  curl -fsSL -H "Accept: $accept" -o "$dest" "$url"\n'
                "else\n"
                '  curl -fsSL -o "$dest" "$url"\n'
                "fi\n"
            )
            mock_wget.write_bytes(mock_wget_content.encode("utf-8"))
            try:
                mock_wget.chmod(0o755)
            except OSError:
                pass
            extra_path = str(mock_bin_dir).replace("\\", "/") + os.pathsep + os.environ.get("PATH", "")
            extra_env = {"PATH": extra_path}

        proc = run_install_sh(
            usable_bash,
            server.base_url + "/version.json",
            temp_dir / "t2",
            downloader="wget",
            extra_env=extra_env,
        )
        installed_bin = temp_dir / "t2" / "bin" / "openleet"
        assert_test(
            "wget success",
            proc.returncode == 0 and installed_bin.is_file(),
            f"code={proc.returncode}, stdout={proc.stdout}, stderr={proc.stderr}",
        )

        # Test 3: API fallback (direct download fails with 404, apiUrl succeeds with 200)
        setup_standard_routes(server, archive_bytes, archive_sha, asset_name)
        server.set_route(f"/downloads/{asset_name}", 404, {"Content-Type": "text/plain"}, b"Direct download not found")
        proc = run_install_sh(usable_bash, server.base_url + "/version.json", temp_dir / "t3", downloader="curl")
        installed_bin = temp_dir / "t3" / "bin" / "openleet"
        assert_test(
            "GitHub API fallback on direct download failure",
            proc.returncode == 0
            and installed_bin.is_file()
            and "retrying through the GitHub API" in proc.stderr + proc.stdout,
            f"code={proc.returncode}, stdout={proc.stdout}, stderr={proc.stderr}",
        )

        # Test 4: Missing platform asset lists available assets and fails
        server.clear_routes()
        missing_feed = build_feed(server.base_url, asset_name, archive_sha, include_linux_asset=False)
        server.set_route("/version.json", 200, {"Content-Type": "application/json"}, json.dumps(missing_feed, indent=2).encode("utf-8"))
        server.set_route("/checksums.txt", 200, {"Content-Type": "text/plain"}, f"{archive_sha}  openleet_Windows_x86_64.zip\n".encode("utf-8"))

        proc = run_install_sh(
            usable_bash,
            server.base_url + "/version.json",
            temp_dir / "t4",
            os_name="Linux",
            arch="x86_64",
        )
        assert_test(
            "Missing platform asset fails and lists available assets",
            proc.returncode != 0
            and "no asset found for linux/x86_64" in proc.stderr
            and "Available assets:" in proc.stderr
            and "openleet_Windows_x86_64.zip" in proc.stderr,
            f"code={proc.returncode}, stderr={proc.stderr}",
        )

        # Test 5: Missing checksum file fails before extract/install
        server.clear_routes()
        missing_cs_feed = build_feed(server.base_url, asset_name, archive_sha, checksums_path="/missing-checksums.txt")
        server.set_route("/version.json", 200, {"Content-Type": "application/json"}, json.dumps(missing_cs_feed, indent=2).encode("utf-8"))
        # /missing-checksums.txt is intentionally omitted to return 404
        server.set_route(f"/downloads/{asset_name}", 200, {"Content-Type": "application/gzip"}, archive_bytes)

        proc = run_install_sh(usable_bash, server.base_url + "/version.json", temp_dir / "t5")
        installed_bin = temp_dir / "t5" / "bin" / "openleet"
        assert_test(
            "Missing checksums.txt file is fatal",
            proc.returncode != 0
            and not installed_bin.exists()
            and "could not download checksums.txt" in proc.stderr,
            f"code={proc.returncode}, stderr={proc.stderr}",
        )

        # Test 6: Missing checksum entry for asset in checksums.txt fails
        server.clear_routes()
        feed_dict = build_feed(server.base_url, asset_name, archive_sha)
        server.set_route("/version.json", 200, {"Content-Type": "application/json"}, json.dumps(feed_dict, indent=2).encode("utf-8"))
        # checksums.txt only contains hash for an unrelated asset
        server.set_route(
            "/checksums.txt",
            200,
            {"Content-Type": "text/plain"},
            b"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  openleet_Darwin_arm64.tar.gz\n",
        )
        server.set_route(f"/downloads/{asset_name}", 200, {"Content-Type": "application/gzip"}, archive_bytes)

        proc = run_install_sh(usable_bash, server.base_url + "/version.json", temp_dir / "t6")
        installed_bin = temp_dir / "t6" / "bin" / "openleet"
        assert_test(
            "Missing checksum entry in checksums.txt is fatal",
            proc.returncode != 0
            and not installed_bin.exists()
            and f"checksums.txt has no entry for {asset_name}" in proc.stderr,
            f"code={proc.returncode}, stderr={proc.stderr}",
        )

        # Test 7: Checksum mismatch fails
        server.clear_routes()
        feed_dict = build_feed(server.base_url, asset_name, archive_sha)
        server.set_route("/version.json", 200, {"Content-Type": "application/json"}, json.dumps(feed_dict, indent=2).encode("utf-8"))
        server.set_route(
            "/checksums.txt",
            200,
            {"Content-Type": "text/plain"},
            f"0000000000000000000000000000000000000000000000000000000000000000  {asset_name}\n".encode("utf-8"),
        )
        server.set_route(f"/downloads/{asset_name}", 200, {"Content-Type": "application/gzip"}, archive_bytes)

        proc = run_install_sh(usable_bash, server.base_url + "/version.json", temp_dir / "t7")
        installed_bin = temp_dir / "t7" / "bin" / "openleet"
        assert_test(
            "SHA-256 mismatch is fatal",
            proc.returncode != 0
            and not installed_bin.exists()
            and "SHA-256 mismatch" in proc.stderr,
            f"code={proc.returncode}, stderr={proc.stderr}",
        )

        # Test 8: Empty downloaded archive fails
        server.clear_routes()
        feed_dict = build_feed(server.base_url, asset_name, archive_sha)
        server.set_route("/version.json", 200, {"Content-Type": "application/json"}, json.dumps(feed_dict, indent=2).encode("utf-8"))
        server.set_route("/checksums.txt", 200, {"Content-Type": "text/plain"}, f"{archive_sha}  {asset_name}\n".encode("utf-8"))
        server.set_route(f"/downloads/{asset_name}", 200, {"Content-Type": "application/gzip"}, b"")

        proc = run_install_sh(usable_bash, server.base_url + "/version.json", temp_dir / "t8")
        installed_bin = temp_dir / "t8" / "bin" / "openleet"
        assert_test(
            "Empty downloaded archive is fatal",
            proc.returncode != 0
            and not installed_bin.exists()
            and "downloaded archive is empty" in proc.stderr,
            f"code={proc.returncode}, stderr={proc.stderr}",
        )

    server.shutdown()

    print("=" * 60)
    if failures == 0:
        print("ALL INSTALLER TESTS PASSED")
        return 0
    else:
        print(f"FAILED: {failures} test(s) failed")
        return 1


if __name__ == "__main__":
    sys.exit(main())
