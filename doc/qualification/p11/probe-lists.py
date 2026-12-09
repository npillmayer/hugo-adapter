"""Disposable consumer reductions for P11's visible-list pagination finding."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("bundle", type=Path)
parser.add_argument("tyse", type=Path)
parser.add_argument("output", type=Path)
args = parser.parse_args()
source = args.bundle.resolve() / "project"
tyse = args.tyse.resolve()
output = args.output.resolve()
output.mkdir()  # Deliberately refuse an existing destination.
html = (Path(__file__).parent / "list-failure.html").read_text()
variants = {
    "original-list": html,
    "no-authored-list": re.sub(r"<ul>.*?</ul>", "", html, flags=re.S),
    "no-control-pre": re.sub(
        r'<pre><code class="language-text">first.*?</pre>',
        "<p>First column.</p>", html, flags=re.S),
    "no-toc": re.sub(r"<nav.*?</nav>", "", html, flags=re.S),
    "control-only": re.sub(
        r'<section[^>]*data-tyse-source="/book/02-structure".*?</section>',
        "", html, flags=re.S),
}
results = []
for name, text in variants.items():
    project = output / name
    shutil.copytree(source, project)
    (project / "document.html").write_text(text)
    data = (project / "document.html").read_bytes()
    descriptor = json.loads((project / "tyse-project.json").read_text())
    for entry in descriptor["files"]:
        if entry["path"] == "document.html":
            entry.update(size=len(data), sha256=hashlib.sha256(data).hexdigest())
    (project / "tyse-project.json").write_text(json.dumps(descriptor))
    design = json.loads((project / "design/resolved.json").read_text())
    command = [str(tyse), "--publication", str(project),
               "--template", str(project / "design" / design["template"]),
               "--template-css", str(project / "design" / design["template_css"]),
               "--output", str(output / (name + ".pdf"))]
    result = subprocess.run(command, env={}, capture_output=True, timeout=45)
    results.append({"name": name, "exit": result.returncode,
                    "stderr": result.stderr.decode()})
(output / "report.json").write_text(json.dumps(results, indent=2) + "\n")
print(json.dumps(results, indent=2))
