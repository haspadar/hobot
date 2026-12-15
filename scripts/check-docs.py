"""Check public Markdown and machine-readable examples from the repository root."""

import json
import re
import subprocess
from pathlib import Path
from urllib.parse import unquote, urlsplit

ROOT = Path.cwd()
files = subprocess.check_output(
    ["git", "ls-files", "-co", "--exclude-standard", "-z"]
).decode().split("\0")
paths = {Path(name) for name in files if name and Path(name).is_file()}
errors = []
anchors = {}


def headings(path):
    if path not in anchors:
        found = set()
        for title in re.findall(r"^#+ +(.+)$", path.read_text(), re.M):
            slug = re.sub(r"[^\w -]", "", title.lower()).replace(" ", "-")
            found.add(slug)
        anchors[path] = found
    return anchors[path]


def check_link(page, target):
    url = urlsplit(target)
    if url.scheme or url.netloc:
        return
    path = page if not url.path else page.parent / unquote(url.path)
    path = path.resolve()
    if not path.is_relative_to(ROOT):
        errors.append(f"{page}: outside repository: {target}")
        return
    path = path.relative_to(ROOT)
    if path.is_dir() and (path / "README.md") in paths:
        path /= "README.md"
    if path not in paths:
        if not url.fragment and any(item.is_relative_to(path) for item in paths):
            return
        errors.append(f"{page}: missing target: {target}")
    elif url.fragment and unquote(url.fragment) not in headings(path):
        errors.append(f"{page}: missing heading: {target}")


for page in sorted(paths):
    if page.suffix == ".json" and page.parts[0] in {"examples", "skills"}:
        json.loads(page.read_bytes())
    if page.suffix != ".md":
        continue
    text = page.read_text()
    if re.search("[А-Яа-яЁё]", text):
        errors.append(f"{page}: use English in public documentation")
    if len(re.findall(r"^```", text, re.M)) % 2:
        errors.append(f"{page}: unclosed code block")
    prose = re.sub(r"^```.*?^```", "", text, flags=re.M | re.S)
    for link in re.findall(r"\]\(([^)\s]+)\)", prose):
        check_link(page, link)

for required in ("AGENTS.md", "skills/hobot/SKILL.md", "skills/hobot/references/plan.json"):
    if Path(required) not in paths:
        errors.append(f"Missing {required}")
for recipe in Path("examples").glob("*/README.md"):
    if recipe.parent.name + "/" not in Path("examples/README.md").read_text():
        errors.append(f"Unlisted recipe: {recipe}")

if errors:
    raise SystemExit("\n".join(errors))
print("Public documentation links, recipes and skill files checked")
