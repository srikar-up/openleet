#!/usr/bin/env python3
"""Generate version.json from the latest OpenLeet GitHub release.

The feed deliberately includes prereleases (``/releases/latest`` hides them),
and pulls the SHA-256 values from the release's ``checksums.txt`` asset.

Usage:
    python scripts/generate-version-json.py
    GITHUB_TOKEN=ghp_... python scripts/generate-version-json.py --tag v0.5.0-beta
"""

from __future__ import annotations

import argparse
import json
import os
import re
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

API_ROOT = "https://api.github.com"
DEFAULT_REPO = "srikar-up/openleet"
DEFAULT_REF = "main"
OS_ORDER = ("windows", "linux", "macos")
ARCH_ORDER = ("x86_64", "arm64")
OS_NAMES = {"Windows": "windows", "Linux": "linux", "Darwin": "macos"}
ASSET_RE = re.compile(r"^openleet_(Windows|Linux|Darwin)_(x86_64|arm64)\.(zip|tar\.gz)$")
SHA256_RE = re.compile(r"^[0-9a-f]{64}$")


def get_api_root(override: str | None = None) -> str:
    if override:
        return override.rstrip("/")
    return (
        os.environ.get("OPENLEET_GITHUB_API_URL")
        or os.environ.get("GITHUB_API_URL")
        or API_ROOT
    ).rstrip("/")


def request(
    url: str,
    token: str | None,
    accept: str,
    attempts: int | None = None,
) -> urllib.request.addinfourl:
    if attempts is None:
        env_attempts = os.environ.get("OPENLEET_HTTP_ATTEMPTS")
        attempts = int(env_attempts) if env_attempts else 4

    headers = {
        "User-Agent": "openleet-version-feed",
        "Accept": accept,
    }
    if token:
        headers["Authorization"] = f"Bearer {token}"

    for attempt in range(1, attempts + 1):
        try:
            return urllib.request.urlopen(urllib.request.Request(url, headers=headers), timeout=60)
        except urllib.error.HTTPError as error:
            if error.code < 500 or attempt == attempts:
                raise
        except (urllib.error.URLError, ConnectionError, TimeoutError):
            if attempt == attempts:
                raise
        time.sleep(0.05 if os.environ.get("OPENLEET_TESTING") else 1.5 * attempt)

    raise SystemExit(f"request failed: {url}")


def get_json(url: str, token: str | None, attempts: int | None = None) -> dict | list:
    with request(url, token, "application/vnd.github+json", attempts=attempts) as response:
        return json.load(response)


def download_asset(asset: dict, token: str | None, attempts: int | None = None) -> bytes:
    with request(asset["url"], token, "application/octet-stream", attempts=attempts) as response:
        return response.read()


def resolve_release(
    repo: str,
    tag: str | None,
    token: str | None,
    api_root: str | None = None,
) -> dict:
    base = get_api_root(api_root)
    if tag:
        encoded = urllib.parse.quote(tag, safe="")
        release = get_json(f"{base}/repos/{repo}/releases/tags/{encoded}", token)
        if not isinstance(release, dict):
            raise SystemExit(f"unexpected release response: {release}")
        return release

    releases = get_json(f"{base}/repos/{repo}/releases?per_page=30", token)
    if not isinstance(releases, list):
        raise SystemExit(f"unexpected releases response from GitHub API: {releases}")

    published = [
        release for release in releases
        if isinstance(release, dict) and not release.get("draft")
    ]
    if not published:
        raise SystemExit("no published release found")

    # GitHub returns newest first, but do not depend on that ordering.
    return max(
        published,
        key=lambda release: release.get("published_at") or release.get("created_at") or "",
    )


def read_checksums(assets: dict[str, dict], token: str | None) -> dict[str, str]:
    checksum_asset = assets.get("checksums.txt")
    if not checksum_asset:
        raise SystemExit("release has no checksums.txt asset")

    text = download_asset(checksum_asset, token).decode("utf-8")
    checksums: dict[str, str] = {}
    for line in text.splitlines():
        parts = line.split()
        if len(parts) < 2:
            continue
        digest = parts[0].lower()
        name = parts[-1].lstrip("*")
        if SHA256_RE.fullmatch(digest):
            checksums[name] = digest
    return checksums


def channel_for(tag: str, prerelease: bool) -> str:
    if not prerelease:
        return "stable"
    lowered = tag.lower()
    for channel in ("alpha", "beta", "rc"):
        if f"-{channel}" in lowered or f".{channel}" in lowered:
            return channel
    return "prerelease"


def human_size(size: int) -> str:
    return f"{size / (1024 * 1024):.1f} MB"


def build_downloads(release: dict, checksums: dict[str, str]) -> dict:
    assets = {
        asset["name"]: asset
        for asset in release.get("assets", [])
        if isinstance(asset, dict) and "name" in asset
    }
    found: dict[str, dict[str, dict]] = {os_name: {} for os_name in OS_ORDER}

    for name, asset in assets.items():
        match = ASSET_RE.match(name)
        if not match:
            continue

        os_name = OS_NAMES[match.group(1)]
        arch = match.group(2)
        digest = checksums.get(name)
        if not digest:
            raise SystemExit(f"checksums.txt has no SHA-256 for {name}")

        found[os_name][arch] = {
            "url": asset["browser_download_url"],
            "apiUrl": asset["url"],
            "name": name,
            "size": asset["size"],
            "sizeHuman": human_size(asset["size"]),
            "sha256": digest,
            "archive": "zip" if name.endswith(".zip") else "tar.gz",
            "binary": "openleet.exe" if os_name == "windows" else "openleet",
        }

    # Keep the published order stable and put the common x86_64 target first.
    downloads = {
        os_name: {arch: found[os_name][arch] for arch in ARCH_ORDER if arch in found[os_name]}
        for os_name in OS_ORDER
    }

    missing = [
        f"{os_name}/{arch}"
        for os_name in OS_ORDER
        for arch in ARCH_ORDER
        if arch not in downloads[os_name]
    ]
    if missing:
        raise SystemExit(f"release is missing assets: {', '.join(missing)}")

    return downloads


def build_install(downloads: dict, repo: str, ref: str) -> dict:
    raw_base = f"https://raw.githubusercontent.com/{repo}/{ref}"
    install = {
        "windows": {
            "url": f"{raw_base}/install.ps1",
            "powershell": f"irm {raw_base}/install.ps1 | iex",
        },
        "linux": {
            "installer": {
                "url": f"{raw_base}/install.sh",
                "curl": f"curl -fsSL {raw_base}/install.sh | bash",
                "wget": f"wget -qO- {raw_base}/install.sh | bash",
            },
        },
        "macos": {
            "installer": {
                "url": f"{raw_base}/install.sh",
                "curl": f"curl -fsSL {raw_base}/install.sh | bash",
                "wget": f"wget -qO- {raw_base}/install.sh | bash",
            },
        },
    }

    for os_name in OS_ORDER:
        for arch in ARCH_ORDER:
            entry = downloads[os_name][arch]
            if os_name == "windows":
                install[os_name][arch] = {
                    "curl": f"curl.exe -fsSL {entry['url']} -o openleet.zip && tar -xf openleet.zip",
                }
            else:
                install[os_name][arch] = {
                    "curl": f"curl -fsSL {entry['url']} -o openleet.tar.gz && tar -xzf openleet.tar.gz",
                    "wget": f"wget -q {entry['url']} -O openleet.tar.gz && tar -xzf openleet.tar.gz",
                }

    return install


def build_feed(repo: str, ref: str, release: dict, checksums: dict[str, str]) -> dict:
    tag = release["tag_name"]
    downloads = build_downloads(release, checksums)
    raw_base = f"https://raw.githubusercontent.com/{repo}/{ref}"

    checksums_url = next(
        (asset["browser_download_url"] for asset in release.get("assets", []) if asset.get("name") == "checksums.txt"),
        f"https://github.com/{repo}/releases/download/{tag}/checksums.txt",
    )

    return {
        "schemaVersion": 1,
        "name": "OpenLeet",
        "repo": repo,
        "homepage": f"https://github.com/{repo}",
        "latest": {
            "name": release.get("name") or tag,
            "tag": tag,
            "version": tag[1:] if tag.startswith("v") else tag,
            "channel": channel_for(tag, bool(release.get("prerelease"))),
            "prerelease": bool(release.get("prerelease")),
            "draft": bool(release.get("draft")),
            "publishedAt": release.get("published_at"),
            "releaseUrl": release.get("html_url") or f"https://github.com/{repo}/releases/tag/{tag}",
            "checksumsUrl": checksums_url,
        },
        "downloads": downloads,
        "install": build_install(downloads, repo, ref),
        "links": {
            "repository": f"https://github.com/{repo}",
            "releases": f"https://github.com/{repo}/releases",
            "readme": f"https://github.com/{repo}#readme",
            "documentation": f"https://github.com/{repo}/tree/{ref}/readme",
            "issues": f"https://github.com/{repo}/issues",
            "license": f"https://github.com/{repo}/blob/{ref}/LICENSE",
            "installer": f"{raw_base}/install.ps1",
            "unixInstaller": f"{raw_base}/install.sh",
            "versionFeed": f"{raw_base}/version.json",
        },
    }


def generate(
    repo: str | None = None,
    ref: str = DEFAULT_REF,
    tag: str | None = None,
    output: str | Path | None = None,
    token: str | None = None,
    api_root: str | None = None,
) -> dict:
    if repo is None:
        repo = os.environ.get("OPENLEET_REPO") or os.environ.get("GITHUB_REPOSITORY") or DEFAULT_REPO
    if token is None:
        token = os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")
    if api_root is None:
        api_root = get_api_root()

    release = resolve_release(repo, tag, token, api_root=api_root)
    assets = {
        asset["name"]: asset
        for asset in release.get("assets", [])
        if isinstance(asset, dict) and "name" in asset
    }
    checksums = read_checksums(assets, token)
    feed = build_feed(repo, ref, release, checksums)

    if output is not None:
        output_path = Path(output)
        output_path.parent.mkdir(parents=True, exist_ok=True)
        output_path.write_text(
            json.dumps(feed, indent=2, ensure_ascii=False) + "\n",
            encoding="utf-8",
            newline="\n",
        )
        print(f"wrote {output_path} for {feed['latest']['tag']} ({len(checksums)} checksums)")

    return feed


def main(argv: list[str] | None = None) -> int:
    default_api_root = (
        os.environ.get("OPENLEET_GITHUB_API_URL")
        or os.environ.get("GITHUB_API_URL")
        or API_ROOT
    )
    default_output = os.environ.get("OPENLEET_VERSION_JSON") or os.environ.get("VERSION_JSON_PATH") or "version.json"
    default_repo = os.environ.get("OPENLEET_REPO") or os.environ.get("GITHUB_REPOSITORY") or DEFAULT_REPO
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", default=default_repo, help="GitHub repository (owner/name)")
    parser.add_argument("--ref", default=DEFAULT_REF, help="branch used in raw/documentation links")
    parser.add_argument("--tag", help="release tag to encode (default: latest published release)")
    parser.add_argument("--output", default=default_output, help="output path")
    parser.add_argument("--api-root", default=default_api_root, help="GitHub API base URL (default: https://api.github.com)")
    args = parser.parse_args(argv)

    token = os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")
    generate(
        repo=args.repo,
        ref=args.ref,
        tag=args.tag,
        output=args.output,
        token=token,
        api_root=args.api_root,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
