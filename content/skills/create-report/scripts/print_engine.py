"""Build a printed page, print it to PDF with a Chromium-family browser already installed, and read the result.

Standard library only; installs nothing. The browser runs with a temporary
profile that is removed afterwards, with component updates off and every
request it makes on its own sent to a closed local port, so it reaches no
remote host unless a managed browser policy sets its proxy.
"""

import base64
import difflib
import hashlib
import html
import importlib.util
import json
import os
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import unicodedata
import zlib
from pathlib import Path
from typing import Dict, List, NamedTuple, Optional, Tuple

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


class PrintError(Exception):
    """The browser failed, or wrote something this module cannot read."""


def run_browser(browser, page, stem, work, options):
    """Open the page with a new profile inside `work`; return what the browser wrote and the folder of the run.

    `options(folder)` gives the arguments of a run that writes to that folder. A browser that ends with an error is
    run once more: a loaded computer can make it end itself after it has done its work. Raise PrintError.
    """
    for folder in (work / "run-1", work / "run-2"):  # nothing of a failed run reaches the next one
        profile = folder / "profile"
        profile.mkdir(parents=True)
        source = folder / (stem + ".html")
        source.write_text(page, encoding="utf-8")
        command = [browser, "--headless", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
                   "--disable-extensions", "--disable-background-networking",
                   # The browser's own requests go to a closed local port and fail at once, so no
                   # remote host is reached and shutdown has no network work left to wait on.
                   "--proxy-server=127.0.0.1:9", "--proxy-bypass-list=<-loopback>", "--disable-component-update",
                   "--user-data-dir=%s" % profile, *options(folder), source.as_uri()]
        try:
            result = subprocess.run(command, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=120)
        except (OSError, subprocess.TimeoutExpired) as error:
            raise PrintError(str(error)) from error
        if result.returncode == 0:
            return result.stdout, folder
    said = result.stderr.decode("utf-8", errors="replace").strip().splitlines()
    raise PrintError("the browser exited with code %d%s" % (result.returncode, ": " + said[-1] if said else ""))


def print_pdf(browser, page, stem, pdf, flags=()):
    """Print the page to `pdf` with a temporary browser profile and any extra browser `flags`. Return an error text or None."""
    work = Path(tempfile.mkdtemp(prefix="print-pdf-"))
    try:
        try:
            # Never the destination: an older PDF there must not pass for this run's.
            _, folder = run_browser(browser, page, stem, work, lambda folder: (
                "--no-pdf-header-footer", "--print-to-pdf=%s" % (folder / "printed.pdf"), *flags))
        except PrintError as error:
            return str(error)
        printed = folder / "printed.pdf"
        if not printed.is_file() or printed.stat().st_size == 0:
            return "the browser wrote no PDF"
        try:
            shutil.move(str(printed), str(pdf))
        except OSError as error:
            return "cannot write %s: %s" % (pdf, error.strerror or error)
        return None
    finally:
        shutil.rmtree(str(work), ignore_errors=True)


def measure(browser, render, stem, pages=1):
    """Measure a page in the browser with page_checks.mjs and return its findings, a dictionary each.

    `render(script)` returns the page with that script allowed; `pages` is how many the PDF has. The result comes back between two copies of a
    fence no document can know. Raise PrintError when the browser or the script fails.
    """
    fence = secrets.token_hex(16)
    script = Path(__file__).resolve().with_name("page_checks.mjs").read_text(encoding="utf-8").replace("@FENCE@", fence).replace("@PAGES@", str(pages))
    work = Path(tempfile.mkdtemp(prefix="print-measure-"))
    try:
        said, _ = run_browser(browser, render(script), stem, work,
                              lambda _: ("--window-size=1000,1400", "--virtual-time-budget=20000", "--dump-dom"))
    finally:
        shutil.rmtree(str(work), ignore_errors=True)
    found = re.search("%s([A-Za-z0-9+/=]*)%s" % (fence, fence), said.decode("utf-8", errors="replace"))
    if found is None:
        raise PrintError("the browser did not finish measuring the page")
    result = json.loads(base64.b64decode(found.group(1)).decode("utf-8"))
    if "error" in result:
        raise PrintError("the page could not be measured: %s" % result["error"])
    return result["findings"]


class Pdf(NamedTuple):
    sizes: List[Tuple[float, float]]  # width and height of each page, in points
    targets: Dict[str, Tuple[int, float]]  # id of a linked element: its page, from 1, and its height from the bottom
    outline: List[str]  # the titles of the bookmarks, in their order
    fonts: List[str]  # the names of the typefaces, without the prefix of a subset
    browser: Optional[int]  # the version of the browser that wrote it, when it says so
    scale: float = 1.0  # the size its smallest page prints at; the browser reduces them all when something is too wide


class Printed(NamedTuple):
    pdf: Pdf
    level: int  # the spacing it was printed with, 0 to TIGHTEST
    tried: List[int]  # the pages it took at each level, from 0 to `level`
    unresolved: List[str]  # ids whose page the PDF does not give, or that kept moving
    numbers: Dict[str, int]  # the page of each id, as printed


def pdf_objects(data):
    """The dictionaries of a PDF by object number, their streams apart, and the number of its root."""
    try:
        table = int(re.findall(rb"startxref\s+([0-9]+)", data)[-1])
        head = re.compile(rb"xref\s+0 ([0-9]+)\s+").match(data, table)
        entries = data[head.end():head.end() + 20 * int(head.group(1))]
        starts = {number: int(entries[20 * number:20 * number + 10])
                  for number in range(1, int(head.group(1))) if entries[20 * number + 17:20 * number + 18] == b"n"}
        ends = dict(zip(sorted(starts.values()), sorted(starts.values())[1:] + [table]))
        parts = {number: re.split(rb">>\s*stream\r?\n", data[start:ends[start]], 1) for number, start in starts.items()}
        streams = {number: part[1] for number, part in parts.items() if len(part) == 2}
        return {number: part[0] for number, part in parts.items()}, streams, int(re.search(rb"/Root ([0-9]+) 0 R", data[table:]).group(1))
    except (AttributeError, IndexError, ValueError) as error:
        raise PrintError("the browser wrote a PDF that cannot be read") from error


def pdf_text(written):
    """A string of a PDF as text: <FEFF…> in UTF-16, or (…) with its escapes."""
    if written.startswith(b"<"):
        data = bytes.fromhex(written[1:-1].decode("ascii"))
        return data[2:].decode("utf-16-be", "replace") if data.startswith(b"\xfe\xff") else data.decode("latin-1")
    escapes = {b"n": b"\n", b"r": b"\r", b"t": b"\t", b"b": b"\b", b"f": b"\f"}
    return re.sub(rb"\\([0-7]{1,3}|.)", lambda found: bytes([int(found.group(1), 8) & 255]) if found.group(1).isdigit()
                  else escapes.get(found.group(1), found.group(1)), written[1:-1], flags=re.S).decode("latin-1")


PIXEL = 0.75  # points


def drawing_scale(stream, compressed):
    """The size a page prints at, 1 for 100 %. Chromium places the whole body with one matrix that starts at the left
    edge of the paper; the first matrix of the page turns its units into points."""
    text = zlib.decompressobj().decompress(stream, 1 << 20) if compressed else stream
    unit, *placed = [float(across) for across, down in re.findall(rb"(?m)^([0-9.]+) 0 0 (-?[0-9.]+) 0 -?[0-9.]+ cm$", text)
                     if float(across) == abs(float(down))] or [PIXEL]
    return min([1.0] + [size * unit / PIXEL for size in placed])


def without_strings(item):
    """An object of a PDF without its (…) strings, whose text can look like any other part of it."""
    return re.sub(rb"\((?:\\.|[^\\)])*\)", b"()", item, flags=re.S)


def bookmarks(objects, catalog):
    """The titles of the outline from first to last, each before the ones under it."""
    first = lambda key, text: re.search(rb"/" + key + rb" ([0-9]+) 0 R", without_strings(text))
    start = first(b"Outlines", catalog)
    start = first(b"First", objects[int(start.group(1))]) if start else None
    titles, waiting = [], [int(start.group(1))] if start else []
    while waiting and len(titles) < len(objects):
        item = objects[waiting.pop()]
        title = re.search(rb"/Title\s*(\((?:\\.|[^\\)])*\)|<[0-9A-Fa-f]*>)", item, re.S)
        titles.append(pdf_text(title.group(1)) if title else "")
        waiting += [int(found.group(1)) for found in (first(b"Next", item), first(b"First", item)) if found]
    return titles


def read_pdf(path):
    """Read what the checks need of a PDF that a Chromium-family browser wrote."""
    data = Path(path).read_bytes()
    objects, streams, root = pdf_objects(data)
    number = rb"(-?[0-9.]+)"
    try:
        catalog = without_strings(objects[root])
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
        drawn = [int(found.group(1)) for found in (re.search(rb"/Contents ([0-9]+) 0 R", objects[page]) for page in pages) if found]
        scale = min([1.0] + [drawing_scale(streams[at], b"/FlateDecode" in objects[at]) for at in drawn])
        named = re.search(rb"/Dests ([0-9]+) 0 R", catalog)
        found = re.findall(rb"/([\w-]+)\s*\[([0-9]+) 0 R\s*/XYZ\s+" + number + rb"\s+" + number,
                           objects[int(named.group(1))] if named else b"")
        targets = {name.decode("ascii"): (pages.index(int(page)) + 1, float(top)) for name, page, _, top in found}
        outline = bookmarks(objects, catalog)
    except (AttributeError, KeyError, ValueError, zlib.error) as error:
        raise PrintError("the browser wrote a PDF that cannot be read") from error
    fonts = {name.decode("latin-1") for item in objects.values()
             for name in re.findall(rb"/BaseFont\s*/(?:[A-Z]{6}\+)?([^\s/<>\[\]()]+)", without_strings(item))}
    version = re.search(rb"/Producer \(Skia/PDF m([0-9]+)", data)
    return Pdf(sizes, targets, outline, sorted(fonts), int(version.group(1)) if version else None, scale)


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
    return Printed(read, level, tried, unresolved, numbers)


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


def page_html(body, lang, title, footer, paper, format_name, level=0, variables=None, targets=(), script="", styles=()):
    """The whole page around a body that is already safe markup.

    `variables` are CSS custom properties without their dashes. Each id in `targets` gets a hidden link,
    because the browser writes to the PDF only the position of an element that something links to.
    `script` is the one the content policy allows, by its hash; only the copy that is measured carries it.
    `styles` are the style sheets a program adds after those of every document.
    """
    size, width = PAPERS[paper]
    labels = json.loads((ASSETS / "labels.json").read_text(encoding="utf-8"))
    # The copy that is measured carries the texts of the page margins, which no script can read there.
    label = labels.get(lang.split("-")[0].lower(), {"page": "{page} / {pages}"})["page"]
    counters = {"{page}": "counter(page)", "{pages}": "counter(pages)"}
    count = " ".join(counters.get(part) or css_string(part) for part in re.split(r"(\{pages?\})", label) if part)
    values = dict({"page-width": width}, **(variables or {}))
    own = "@page{ size:%s; @bottom-left{ content:%s } @bottom-right{ content:%s } } :root{ %s }" % (
        size, css_string(footer), count, " ".join("--%s:%s;" % pair for pair in values.items()))
    styles = [(ASSETS / name).read_text(encoding="utf-8") for name in ("fonts.css", "base.css")] + [own, *styles]
    policy = "; script-src 'sha256-%s'" % base64.b64encode(hashlib.sha256(script.encode("utf-8")).digest()).decode("ascii") if script else ""
    return ("<!doctype html>\n<html lang=\"%s\"><head><meta charset=\"utf-8\"><title>%s</title>"
            "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'; "
            "font-src data:; img-src data:%s\">%s</head>\n<body class=\"format-%s%s\">"
            "<span class=\"footer-font\"%s>.</span>%s%s%s%s</body></html>\n") % (
                html.escape(lang), html.escape(title), policy, "".join("<style>%s</style>" % style for style in styles),
                format_name, " tight-%d" % level if level else "",
                ' data-footer="%s" data-number="%s"' % (html.escape(footer), html.escape(label)) if script else "",
                "".join('<a href="#%s" hidden></a>' % name for name in targets), MARKERS, body,
                "<script type=\"module\">%s</script>" % script if script else "")


def put(data, path):
    """Write a file in one step, so nobody finds half of it there. A link at `path` is replaced, never followed."""
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        handle, part = tempfile.mkstemp(prefix=".%s-" % path.name[:40], suffix=".part", dir=str(path.parent))
        try:
            with os.fdopen(handle, "wb") as whole:
                whole.write(data)
            mask = os.umask(0)  # the only way to read it
            os.umask(mask)
            os.chmod(part, 0o666 & ~mask)  # a temporary file is private; this one is a file like any other
            os.replace(part, str(path))
        except BaseException:
            os.unlink(part)
            raise
    except OSError as error:
        raise OSError(error.errno, error.strerror, str(path)) from error


def visible(text):
    """The text on one line, with its control and invisible characters written as escapes."""
    return "".join(c if c.isprintable() else ("\\x%02x" if ord(c) < 256 else "\\u%04x") % ord(c) for c in text)


def shown(text, limit=60):
    """A text from a file or the caller for a message: on one line, short, without control characters."""
    flat = visible(" ".join(text.split()))
    return flat if len(flat) <= limit else flat[:limit] + "…"


def quoted(text, limit=60):
    return "“%s”" % shown(text, limit)


def text_size(lines):
    """The bytes the lines take when printed."""
    return sum(len(line.encode("utf-8", "backslashreplace")) + 1 for line in lines)


def full_list(lines, name):
    """Write the lines to a temporary file and return its path."""
    handle, path = tempfile.mkstemp(prefix=name + "-", suffix=".txt")
    with os.fdopen(handle, "w", encoding="utf-8", errors="backslashreplace") as full:
        full.write("\n".join(lines) + "\n")
    return path


def capped(lines, name, limit=OUTPUT_LIMIT):
    """The lines as one text of `limit` bytes or fewer; when they do not fit, a temporary file holds them all."""
    lines = [visible(line) for line in lines]
    if text_size(lines) <= limit:
        return "\n".join(lines)
    path = full_list(lines, name)
    kept, room = [], limit - text_size([path]) - 60
    for line in lines:
        room -= text_size([line])
        if room < 0:
            break
        kept.append(line)
    return "\n".join(kept + ["%d more lines; all of them are in %s" % (len(lines) - len(kept), path)])


def findings_text(head, findings, name, limit=OUTPUT_LIMIT):
    """The findings by check under the lines of `head`, in `limit` bytes or fewer.

    When they do not fit, every check keeps its first ones and a temporary file holds the whole list.
    """
    head, groups = [visible(line) for line in head], {}
    for finding in findings:
        groups.setdefault((finding.check, finding.allowed), []).append(visible("  %s: %s" % (finding.place, finding.found)))

    def written(most):
        lines = []
        for (check, allowed), places in groups.items():
            lines += ["%s, allowed: %s" % (check, allowed)] + places[:most]
            if len(places) > most:
                lines.append("  and %d more" % (len(places) - most))
        return lines

    longest = max(map(len, groups.values()))
    if text_size(head + written(longest)) <= limit:
        return "\n".join(head + written(longest))
    head = head + ["The whole list is in %s" % full_list(head + written(longest), name)]
    most = next((most for most in range(min(longest, 100), 0, -1) if text_size(head + written(most)) <= limit), 1)
    return capped(head + written(most), name, limit)


# What the checks of the measured page and of the PDF found, for every program that prints. `shown` is the function of the
# program that quotes a text of the document, so no message holds a private term.

def sibling(name):
    """Load a module of this folder by path: `python3 -I` puts no script folder on the import path."""
    spec = importlib.util.spec_from_file_location("hive_" + name, str(Path(__file__).resolve().with_name(name + ".py")))
    module = importlib.util.module_from_spec(spec)
    previous = sys.dont_write_bytecode
    try:
        sys.dont_write_bytecode = True  # an installed skill folder gains no __pycache__
        spec.loader.exec_module(module)
    finally:
        sys.dont_write_bytecode = previous
    return module


Finding = sibling("text_checks").Finding
PAGE_NUMBER, BOOKMARK, TYPEFACE, SCALE = "page number", "bookmark", "typeface", "page scale"


def measured_findings(measures, shown, element_name, scale, key_lines=None):
    """What page_checks.mjs measured, as findings, and pages that print smaller when none of them says why.

    `element_name(tag, classes)` names an element as its writer knows it, `scale` is that of the PDF, and `key_lines`
    gives the line of each key of the document.
    """
    found = []
    for item in measures:
        if "key" in item:
            line = (key_lines or {}).get(item["key"])
            place = "line %d, the key %s" % (line, item["key"]) if line else "the " + item["key"]
            found.append(Finding(item["check"], place, item["found"], item["allowed"]))
            continue
        name = element_name(item["tag"], item["classes"].split())
        quoted = ", “%s”" % shown(item["text"], 40) if item["text"] else ""
        # The measure of an overlap quotes the other text between these marks.
        measure = re.sub("“(.*)”", lambda other: "“%s”" % shown(other.group(1), 40), item["found"])
        found.append(Finding(item["check"], "line %d, %s" % (item["line"], name) if item["line"] else name, measure + quoted, item["allowed"]))
    if scale < .995 and not any("past the page margin" in finding.check for finding in found):  # one of those is its cause
        found.append(Finding(SCALE, "the PDF", "every page prints at %d %% because something passes the page" % (100 * scale), "100 %"))
    return found


def bookmark_findings(headings, outline, shown):
    """Where the bookmarks stop following the headings one by one, such as a title that comes out twice."""
    bare = lambda text: "".join(unicodedata.normalize("NFKC", text).split())
    titles, found = [bare(text) for _, text in headings], []
    steps = difflib.SequenceMatcher(None, titles, [bare(title) for title in outline], False).get_opcodes()
    for step, first, last, start, end in steps:
        if step == "equal":
            continue
        for at in range(max(last - first, end - start)):
            place, text = headings[min(first + at, len(headings) - 1)] if headings else ("the document", "")
            title = "“%s”" % shown(outline[start + at]) if start + at < end else "no bookmark"
            wanted = " for “%s”" % shown(text) if first + at < last else ", one more than the headings"
            found.append(Finding(BOOKMARK, place, title + wanted, "one per heading, with its text once"))
    return found


def printed_findings(pdf, headings, pages, unresolved, shown):
    """What a PDF shows of its typefaces, bookmarks and page numbers.

    `headings` are the place and the text of each heading, `pages` the place and the id of each page number the
    document prints, and `unresolved` the ids whose page the PDF does not give.
    """
    css = (ASSETS / "fonts.css").read_text(encoding="utf-8")
    families = sorted(set(re.findall(r'font-family:"([^"]+)"', css)))
    bare = lambda name: re.sub("[^a-z0-9]", "", name.lower())
    found = [Finding(TYPEFACE, "the PDF", shown(font), ", ".join(families)) for font in pdf.fonts
             if not bare(font).startswith(tuple(map(bare, families)))]
    found += bookmark_findings(headings, pdf.outline, shown)
    return found + [Finding(PAGE_NUMBER, place, "the PDF does not say its page", "an id on a heading or a block")
                    for place, name in pages if name in unresolved]
