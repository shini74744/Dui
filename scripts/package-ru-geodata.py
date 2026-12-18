"""Download a matching, SHA-256 verified RU rule pair for Linux and Docker packages."""
import hashlib
import json
from pathlib import Path
import re
import shutil
import sys
import tempfile
from urllib.request import urlopen

REPO = "runetfreedom/russia-v2ray-rules-dat"
# Last verified complete pair if the upstream release has no assets yet.
FALLBACK = ("202612180054", {
    "geoip.dat": "3684766ecd83b36feec0ec31726c96fa9187ed7170e94c5859d561b35b485487",
    "geosite.dat": "70d6f8a30b8f73307b799c0380c46c6faa077bd9d7260d3986239b352f845b5b",
})


def latest_pair():
    with urlopen(f"https://api.github.com/repos/{REPO}/releases/latest", timeout=25) as response:
        release = json.load(response)
    tag = release["tag_name"]
    hashes = {}
    for asset in release["assets"]:
        name = asset["name"]
        digest = asset.get("digest") or ""
        if (name in FALLBACK[1] and asset["state"] == "uploaded" and asset["size"] > 0
                and re.fullmatch(r"sha256:[0-9a-f]{64}", digest)):
            hashes[name] = digest[7:]
    if not re.fullmatch(r"[0-9]{12}", tag) or hashes.keys() != FALLBACK[1].keys():
        raise ValueError("incomplete RU release")
    return tag, hashes


def download(pair, dest):
    tag, hashes = pair
    with tempfile.TemporaryDirectory(dir=dest) as tmp:
        for name, expected in hashes.items():
            url = f"https://github.com/{REPO}/releases/download/{tag}/{name}"
            path = Path(tmp) / name
            with urlopen(url, timeout=90) as response, path.open("wb") as out:
                shutil.copyfileobj(response, out, 1024 * 1024)
            with path.open("rb") as data:
                if hashlib.file_digest(data, "sha256").hexdigest() != expected:
                    raise RuntimeError(f"SHA-256 mismatch for {name}")
        for name in hashes:
            (Path(tmp) / name).replace(dest / name.replace(".dat", "_RU.dat"))
    print(f"Verified RU geodata {tag}")


def main(dest):
    try:
        pair = latest_pair()
    except (OSError, ValueError, KeyError, TypeError):
        print("RU release metadata unavailable or incomplete, using pinned pair")
        pair = FALLBACK
    try:
        download(pair, dest)
    except OSError:
        if pair == FALLBACK:
            raise
        print("RU release unavailable, retrying with pinned pair")
        download(FALLBACK, dest)


if __name__ == "__main__":
    main(Path(sys.argv[1]))
