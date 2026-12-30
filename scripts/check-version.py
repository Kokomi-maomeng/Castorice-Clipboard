"""Fail on stale version references in the current download and release sections."""
from pathlib import Path
import re
import sys

root = Path(__file__).resolve().parents[1]
version = (root / "VERSION").read_text(encoding="utf-8").strip()
if not re.fullmatch(r"[0-9]+\.[0-9]+(?:\.[0-9]+)?", version):
    sys.exit("Invalid VERSION")
tag = "v" + version
readme = (root / "README.md").read_text(encoding="utf-8")
changes = (root / "CHANGELOG.md").read_text(encoding="utf-8")
url = "https://github.com/Kokomi-maomeng/Castorice-Clipboard/releases/"
first = re.search(r"^## (.*)$", changes, re.M)
if not first or first.group(1) != f"[{tag}]({url}tag/{tag})":
    sys.exit("First CHANGELOG entry does not match VERSION")
expected = {url + "tag/" + tag}
for suffix in ("windows-x64.zip", "debian-amd64.deb", "macos-arm64.zip"):
    expected.add(f"{url}download/{tag}/Castorice-Clipboard-{version}-{suffix}")
actual = set(re.findall(re.escape(url) + r"(?:download|tag)/[^)\s]+", readme))
if expected != actual or f"[下载 {tag}]" not in readme:
    sys.exit(f"Check README release links: {expected ^ actual}")
for name in re.findall(r"Castorice-Clipboard-([0-9]+\.[0-9.]+)-", readme):
    if name != version:
        sys.exit("Old package name found in README")
print(f"VERSION, current release and all three download links match {tag}")
