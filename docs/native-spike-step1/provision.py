#!/usr/bin/env python3
"""Prepare a verified user-owned dependency tree. Run only after the core tag.

No package manager installation, maintainer scripts, system writes, or app launch.
"""

from __future__ import annotations

import concurrent.futures
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import urllib.parse
import urllib.request


BASE = Path(__file__).resolve().parent
ARCHIVES = BASE / "archives"
ROOT = BASE / "sysroot"


def digest(path: Path) -> str:
    result = hashlib.sha256()
    with path.open("rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            result.update(chunk)
    return result.hexdigest()


def download(package: dict[str, str]) -> Path:
    url = package["URL"]
    parsed = urllib.parse.urlparse(url)
    if parsed.scheme != "https" or parsed.netloc != "snapshot.debian.org":
        raise ValueError(f"Unexpected archive origin for {package['Package']}")
    if "/20261123T173250Z/pool/" not in parsed.path:
        raise ValueError(f"Unexpected snapshot for {package['Package']}")
    path = ARCHIVES / Path(package["Filename"]).name
    expected_size = int(package["Size"])
    if path.exists() and path.stat().st_size == expected_size:
        if digest(path) == package["SHA256"]:
            return path
    partial = path.with_name(path.name + ".partial")
    hasher = hashlib.sha256()
    count = 0
    with urllib.request.urlopen(url, timeout=45) as response, partial.open("wb") as output:
        while chunk := response.read(1024 * 1024):
            output.write(chunk)
            hasher.update(chunk)
            count += len(chunk)
    if count != expected_size or hasher.hexdigest() != package["SHA256"]:
        partial.unlink(missing_ok=True)
        raise RuntimeError(f"Archive verification failed: {package['Package']}")
    partial.replace(path)
    return path


def main() -> None:
    if sys.argv[1:] != ["--after-core-tag"]:
        raise SystemExit("Preparation only. After the core tag, run: provision.py --after-core-tag")
    manifest = json.loads((BASE / "package-manifest.json").read_text())
    packages = manifest["packages"]
    assert manifest["snapshot"] == "20261123T173250Z"
    assert len(packages) == 488
    ARCHIVES.mkdir(exist_ok=True)
    print(f"Verifying {len(packages)} archives ({manifest['archive_bytes']:,} bytes)", flush=True)
    with concurrent.futures.ThreadPoolExecutor(max_workers=6) as pool:
        futures = [pool.submit(download, package) for package in packages]
        for count, future in enumerate(concurrent.futures.as_completed(futures), 1):
            future.result()
            if count % 20 == 0 or count == len(packages):
                print(f"Verified {count}/{len(packages)}", flush=True)
    # No extraction begins until the whole authenticated archive set is present.
    ROOT.mkdir(exist_ok=True)
    for count, package in enumerate(packages, 1):
        archive = ARCHIVES / Path(package["Filename"]).name
        subprocess.run(["/usr/bin/dpkg-deb", "-x", str(archive), str(ROOT)], check=True)
        if count % 50 == 0 or count == len(packages):
            print(f"Extracted {count}/{len(packages)} into {ROOT}", flush=True)
    for name in ["tmp", "run", "cache", "config", "data", "frames", "bin"]:
        path = BASE / "runtime" / name
        path.mkdir(parents=True, exist_ok=True)
        if name == "run":
            path.chmod(0o700)
        elif name == "tmp":
            path.chmod(0o1777)
    (BASE / "runtime" / "provisioned.json").write_text(json.dumps({
        "manifest_sha256": digest(BASE / "package-manifest.json"),
        "package_count": len(packages),
        "archive_bytes": manifest["archive_bytes"],
        "sysroot": str(ROOT),
    }, indent=2) + "\n")
    print("Dependencies extracted. Native app and services have not been started.", flush=True)


if __name__ == "__main__":
    main()
