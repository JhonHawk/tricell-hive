"""Build a printed page, print it to PDF with a Chromium-family browser already installed, and read the result.

Standard library only; installs nothing. The browser runs with a temporary
profile that is removed afterwards, with component updates off and every
request it makes on its own sent to a closed local port, so it reaches no
remote host unless a managed browser policy sets its proxy.
"""

import base64
import html
import json
import os
import re
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Dict, List, NamedTuple, Tuple

ASSETS = Path(__file__).resolve().parents[1] / "assets" / "print"
PAPERS = {"letter": ("Letter", "215.9mm"), "a4": ("A4", "210mm")}  # the size `@page` takes and its width
TIGHTEST = 4  # base.css defines tight-1 to tight-4; 0 is the normal spacing
OUTPUT_LIMIT = 8000  # bytes of a command's default output
IMAGES = {".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg", ".webp": "webp", ".svg": "svg+xml"}
OUTLINE = "--generate-pdf-document-outline"


def find_browser(override=None):
    """Return the path of a Chromium-family browser, or None. `override` skips the search."""
    if override:
        path = Path(override)
        if path.is_file() and os.access(path, os.X_OK):
            return str(path)
        return shutil.which(override)
    for name in ("google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
                 "microsoft-edge", "microsoft-edge-stable", "brave-browser", "chrome", "msedge"):
        found = shutil.which(name)
        if found:
            return found
    candidates = []
    for root in (Path("/Applications"), Path.home() / "Applications"):
        for app, binary in (("Google Chrome", "Google Chrome"), ("Chromium", "Chromium"),
                            ("Microsoft Edge", "Microsoft Edge"), ("Brave Browser", "Brave Browser")):
            candidates.append(root / (app + ".app") / "Contents" / "MacOS" / binary)
    for variable in ("PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"):
        base = os.environ.get(variable)
        if base:
            for parts in (("Google", "Chrome", "Application", "chrome.exe"),
                          ("Microsoft", "Edge", "Application", "msedge.exe"),
                          ("BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
                          ("Chromium", "Application", "chrome.exe")):
                candidates.append(Path(base).joinpath(*parts))
    for path in candidates:
        if path.is_file() and os.access(path, os.X_OK):
            return str(path)
    return None


def print_pdf(browser, page, stem, pdf, flags=()):
    """Print the page to `pdf` with a temporary browser profile and any extra browser `flags`. Return an error text or None."""
    work = Path(tempfile.mkdtemp(prefix="print-pdf-"))
    try:
        source = work / (stem + ".html")
        source.write_text(page, encoding="utf-8")
        profile = work / "profile"
        profile.mkdir()
        printed = work / "printed.pdf"  # never the destination: an older PDF there must not pass for this run's
        command = [browser, "--headless", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
                   "--disable-extensions", "--disable-background-networking", "--no-pdf-header-footer",
                   # The browser's own requests go to a closed local port and fail at once, so no
                   # remote host is reached and shutdown has no network work left to wait on.
                   "--proxy-server=127.0.0.1:9", "--proxy-bypass-list=<-loopback>", "--disable-component-update",
                   "--user-data-dir=%s" % profile, "--print-to-pdf=%s" % printed, *flags, source.as_uri()]
        try:
            result = subprocess.run(command, capture_output=True, timeout=120)
        except (OSError, subprocess.TimeoutExpired) as error:
            return str(error)
        if result.returncode != 0:
            said = result.stderr.decode("utf-8", errors="replace").strip().splitlines()
            return "the browser exited with code %d%s" % (result.returncode, ": " + said[-1] if said else "")
        if not printed.is_file() or printed.stat().st_size == 0:
            return "the browser wrote no PDF"
        try:
            shutil.move(str(printed), str(pdf))
        except OSError as error:
            return "cannot write %s: %s" % (pdf, error.strerror or error)
        return None
    finally:
        shutil.rmtree(work, ignore_errors=True)


class PrintError(Exception):
    """The browser failed, or wrote a PDF this module cannot read."""


class Pdf(NamedTuple):
    sizes: List[Tuple[float, float]]  # width and height of each page, in points
    targets: Dict[str, Tuple[int, float]]  # id of a linked element: its page, from 1, and its height from the bottom


class Printed(NamedTuple):
    pdf: Pdf
    level: int  # the spacing it was printed with, 0 to TIGHTEST
    tried: List[int]  # the pages it took at each level, from 0 to `level`
    unresolved: List[str]  # ids whose page the PDF does not give, or that kept moving


def pdf_objects(data):
    """The dictionaries of a PDF by object number, without their streams, and the number of its root."""
    try:
        table = int(re.findall(rb"startxref\s+([0-9]+)", data)[-1])
        head = re.compile(rb"xref\s+0 ([0-9]+)\s+").match(data, table)
        entries = data[head.end():head.end() + 20 * int(head.group(1))]
        starts = {number: int(entries[20 * number:20 * number + 10])
                  for number in range(1, int(head.group(1))) if entries[20 * number + 17:20 * number + 18] == b"n"}
        ends = dict(zip(sorted(starts.values()), sorted(starts.values())[1:] + [table]))
        objects = {number: data[start:ends[start]].split(b"stream", 1)[0] for number, start in starts.items()}
        return objects, int(re.search(rb"/Root ([0-9]+) 0 R", data[table:]).group(1))
    except (AttributeError, IndexError, ValueError) as error:
        raise PrintError("the browser wrote a PDF that cannot be read") from error


def read_pdf(path):
    """Read the pages and the link targets of a PDF that a Chromium-family browser wrote."""
    objects, root = pdf_objects(Path(path).read_bytes())
    number = rb"(-?[0-9.]+)"
    try:
        catalog = objects[root]
        waiting, pages = [int(re.search(rb"/Pages ([0-9]+) 0 R", catalog).group(1))], []
        while waiting:
            at = waiting.pop(0)
            kids = re.search(rb"/Kids\s*\[([^\]]*)\]", objects[at])
            if kids:
                waiting = [int(kid) for kid in re.findall(rb"([0-9]+) 0 R", kids.group(1))] + waiting
            else:
                pages.append(at)
        boxes = [re.search(rb"/MediaBox\s*\[\s*" + rb"\s+".join([number] * 4), objects[page]).groups() for page in pages]
        sizes = [(float(right) - float(left), float(top) - float(bottom)) for left, bottom, right, top in boxes]
        named = re.search(rb"/Dests ([0-9]+) 0 R", catalog)
        found = re.findall(rb"/([\w-]+)\s*\[([0-9]+) 0 R\s*/XYZ\s+" + number + rb"\s+" + number,
                           objects[int(named.group(1))] if named else b"")
        targets = {name.decode("ascii"): (pages.index(int(page)) + 1, float(top)) for name, page, _, top in found}
    except (AttributeError, KeyError, ValueError) as error:
        raise PrintError("the browser wrote a PDF that cannot be read") from error
    return Pdf(sizes, targets)


def print_fitted(browser, render, stem, pdf, goal=None, targets=()):
    """Print to `pdf` with the loosest spacing that takes `goal` pages or fewer; the tightest one when none does.

    `render(level, numbers)` returns the page for a spacing level and the page number of each id in `targets`;
    it is printed again until the numbers it shows are those of the PDF. Raise PrintError when the browser fails.
    """
    numbers, tried = {}, []
    for level in range(TIGHTEST + 1):
        for _ in range(4):
            error = print_pdf(browser, render(level, numbers), stem, pdf, (OUTLINE,))
            if error:
                raise PrintError(error)
            read = read_pdf(pdf)
            found = {name: read.targets[name][0] for name in targets if name in read.targets}
            unresolved = [name for name in targets if name not in found or found[name] != numbers.get(name)]
            if found == numbers:
                break
            numbers = found
        tried.append(len(read.sizes))
        if goal is None or tried[-1] <= goal:
            break
    return Printed(read, level, tried, unresolved)


def embedded_image(name, folder):
    """The data: address of an image file of `folder`. Raise ValueError with the reason when it is not one."""
    if re.match(r"[A-Za-z][A-Za-z0-9+.-]*:|[\\/]", name):
        raise ValueError("is an address or an absolute path")
    try:
        home, path = folder.resolve(), (folder / name).resolve()
        if home not in path.parents:
            raise ValueError("is outside that folder")
        if path.suffix.lower() not in IMAGES:
            raise ValueError("has another extension")
        if not path.is_file():
            raise ValueError("does not exist")
        data = path.read_bytes()
    except (OSError, RuntimeError) as error:  # RuntimeError: a loop of links, before Python 3.13
        raise ValueError("cannot be read") from error
    kind = IMAGES[path.suffix.lower()]
    known = {"png": data.startswith(b"\x89PNG\r\n\x1a\n"), "jpeg": data.startswith(b"\xff\xd8\xff"),
             "webp": data[:4] == b"RIFF" and data[8:12] == b"WEBP", "svg+xml": b"<svg" in data}
    if not known[kind]:
        raise ValueError("is not the kind of image its extension says")
    return "data:image/%s;base64,%s" % (kind, base64.b64encode(data).decode("ascii"))


def css_string(text):
    """A CSS string that cannot end its string, its rule or the <style> element that holds it."""
    return '"%s"' % re.sub(r"[\"\\<>&\x00-\x1f\x7f]", lambda found: "\\%x " % ord(found.group()), text)


# The arrowheads that `.wire` of base.css names.
MARKERS = '<svg width="0" height="0" style="position:absolute" aria-hidden="true"><defs>%s</defs></svg>' % "".join(
    '<marker id="%s" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" '
    'orient="auto-start-reverse"><path d="M0 .8L9.4 5 0 9.2z" style="fill:%s"/></marker>' % marker
    for marker in (("arrow", "var(--key)"), ("arrow-warn", "#a66a00")))


def page_html(body, lang, title, footer, paper, format_name, level=0, variables=None, targets=()):
    """The whole page around a body that is already safe markup.

    `variables` are CSS custom properties without their dashes. Each id in `targets` gets a hidden link,
    because the browser writes to the PDF only the position of an element that something links to.
    """
    size, width = PAPERS[paper]
    labels = json.loads((ASSETS / "labels.json").read_text(encoding="utf-8"))
    label = labels.get(lang.split("-")[0].lower(), {"page": "{page} / {pages}"})["page"]
    counters = {"{page}": "counter(page)", "{pages}": "counter(pages)"}
    count = " ".join(counters.get(part) or css_string(part) for part in re.split(r"(\{pages?\})", label) if part)
    values = dict({"page-width": width}, **(variables or {}))
    own = "@page{ size:%s; @bottom-left{ content:%s } @bottom-right{ content:%s } } :root{ %s }" % (
        size, css_string(footer), count, " ".join("--%s:%s;" % pair for pair in values.items()))
    styles = [(ASSETS / name).read_text(encoding="utf-8") for name in ("fonts.css", "base.css")] + [own]
    return ("<!doctype html>\n<html lang=\"%s\"><head><meta charset=\"utf-8\"><title>%s</title>"
            "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'; "
            "font-src data:; img-src data:\">%s</head>\n<body class=\"format-%s%s\">"
            "<span class=\"footer-font\">.</span>%s%s%s</body></html>\n") % (
                html.escape(lang), html.escape(title), "".join("<style>%s</style>" % style for style in styles),
                format_name, " tight-%d" % level if level else "",
                "".join('<a href="#%s" hidden></a>' % name for name in targets), MARKERS, body)


def deliver(printed, pdf):
    """Put a finished PDF at `pdf` in one step, so nobody finds half of it there."""
    pdf.parent.mkdir(parents=True, exist_ok=True)
    part = pdf.with_name(".%s.%d.part" % (pdf.name, os.getpid()))
    try:
        shutil.copyfile(str(printed), str(part))
        os.replace(str(part), str(pdf))
    finally:
        if part.exists():
            part.unlink()


def capped(lines, name, limit=OUTPUT_LIMIT):
    """The lines as one text of `limit` bytes or fewer; when they do not fit, a temporary file holds them all."""
    size = lambda text: len(text.encode("utf-8", "backslashreplace")) + 1
    if sum(map(size, lines)) <= limit:
        return "\n".join(lines)
    handle, path = tempfile.mkstemp(prefix=name + "-", suffix=".txt")
    with os.fdopen(handle, "w", encoding="utf-8", errors="backslashreplace") as full:
        full.write("\n".join(lines) + "\n")
    kept, room = [], limit - size(path) - 60
    for line in lines:
        room -= size(line)
        if room < 0:
            break
        kept.append(line)
    return "\n".join(kept + ["%d more lines; all of them are in %s" % (len(lines) - len(kept), path)])
