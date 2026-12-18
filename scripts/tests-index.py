"""Write index.html for a folder of JUnit XML files (reports/tests/)."""

import html
import pathlib
import sys
import xml.etree.ElementTree as ET

STYLE = (
    "body{font-family:system-ui,sans-serif;margin:1rem;overflow-wrap:anywhere}"
    "table{border-collapse:collapse;width:100%}"
    "td,th{border:1px solid #8888;padding:.25rem .5rem;text-align:left}"
    "td:first-child{width:5rem}:root{color-scheme:light dark}"
)


def status(case):
    if case.find("failure") is not None or case.find("error") is not None:
        return "failed"
    return "skipped" if case.find("skipped") is not None else "passed"


def render(folder):
    files = sorted(pathlib.Path(folder).glob("*.xml"))
    if not files:
        sys.exit(f"no JUnit XML in {folder}")
    totals = {"passed": 0, "failed": 0, "skipped": 0}
    sections = []
    for file in files:
        rows = []
        for case in ET.parse(file).getroot().iter("testcase"):
            result = status(case)
            totals[result] += 1
            name = " ".join(filter(None, (case.get("classname"), case.get("name"))))
            rows.append(f"<tr><td>{result}</td><td>{html.escape(name)}</td></tr>")
        link = html.escape(file.name)
        sections.append(
            f'<h2><a href="{link}">{link}</a></h2>\n<table><tr><th>Status</th>'
            f"<th>Test</th></tr>\n" + "\n".join(rows) + "</table>"
        )
    total = sum(totals.values())
    if not total:
        sys.exit(f"no test cases in {folder}")
    counts = ", ".join(f"{n} {word}" for word, n in totals.items())
    return (
        '<!doctype html>\n<html lang="en"><head><meta charset="utf-8">\n'
        '<meta name="viewport" content="width=device-width, initial-scale=1">\n'
        f"<title>Test results</title><style>{STYLE}</style></head>\n"
        '<body><main>\n<p><a href="../">All reports</a></p>\n<h1>Test results</h1>\n'
        f"<p><strong>{total} tests</strong>: {counts}</p>\n"
        + "\n".join(sections)
        + "\n</main></body></html>\n"
    )


if __name__ == "__main__":
    folder = pathlib.Path(sys.argv[1])
    (folder / "index.html").write_text(render(folder), encoding="utf-8")
