#!/usr/bin/env python3
"""Print a content file as a PDF with the look of assets/print.

    print_report.py <content.html> [--out FILE.pdf] [--paper letter|a4] [--source FILE...]
                    [--forbid TERM...] [--browser PATH]

`references/print-documents.md` documents the content file: its keys, its
markup and its catalog. Standard library only; installs nothing.

The content is untrusted: it may carry text or markup someone else wrote.
Only the elements, attributes, classes and values of the contract are
accepted, and the printed page is written again from the parsed tree, so
nothing the check did not see reaches the browser. The page also carries a
content policy that forbids scripts and network loads.

With the key brand, the colors and logos come from a profile of this machine
(brand_profile.py), and its private terms join those of --forbid.

Before the browser opens, the text is searched for placeholders, paths of this
machine, private terms, long blocks and characters without a font
(text_checks.py). Then the page is measured in the browser at the spacing it
prints with: margins, overlaps, type size, alignment and contrast
(page_checks.mjs); and the PDF is read: typefaces, bookmarks, page numbers and
pages. One run reports every finding, and any of them stops the delivery.
--source only informs.

Exit codes: 0 PDF written · 2 usage, unreadable file or content that is not
allowed · 3 no browser found · 4 the browser failed, while printing or
measuring, or a file could not be written · 5 a check failed. After 3 and 4
the printable page, which already passed the checks of its text, is left
beside the content file, as <name>.print.html. After 5 a PDF that was printed
stays in the temporary folder the message names. Except after 0, a PDF that
was already at the destination stays as it was.
"""

import argparse
import collections
import datetime
import difflib
import html
import importlib.util
import itertools
import re
import shutil
import sys
import tempfile
import unicodedata
from html.parser import HTMLParser
from pathlib import Path
from typing import Callable, NamedTuple, Optional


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


engine = sibling("print_engine")
text_checks = sibling("text_checks")
brand_profile = sibling("brand_profile")
Finding, Passage = text_checks.Finding, text_checks.Passage

FORMATS = ("quote", "status-report", "delivery-report", "audit-report", "architecture-document", "prd-document")
REQUIRED_KEYS = ("format", "lang", "title", "footer")
KEYS = REQUIRED_KEYS + ("issuer", "brand", "paper", "pages")

VOID = set("area base br col embed hr img input link meta param source track wbr".split())
HEADINGS = {"h1", "h2", "h3", "h4"}
INLINE = set("br span b strong em i s small sup sub code a img svg".split())
TAGS = INLINE | HEADINGS | set("header main section div p ul ol li table thead tbody tfoot tr th td figure figcaption".split())
GEOMETRY = {"rect": "x y width height rx ry", "circle": "cx cy r", "ellipse": "cx cy rx ry", "line": "x1 y1 x2 y2",
            "path": "d", "polyline": "points", "polygon": "points", "text": "x y dx dy", "tspan": "x y dx dy"}
DRAWING_TAGS = set(GEOMETRY) | {"g", "title", "desc"}
# A browser moves whatever breaks these out of its place, so the page would not be the one that was checked.
CHILDREN = {"table": {"thead", "tbody", "tfoot", "tr"}, "thead": {"tr"}, "tbody": {"tr"}, "tfoot": {"tr"},
            "tr": {"th", "td"}, "ul": {"li"}, "ol": {"li"}}
PARENTS = {"thead": {"table"}, "tbody": {"table"}, "tfoot": {"table"}, "tr": {"table", "thead", "tbody", "tfoot"},
           "th": {"tr"}, "td": {"tr"}, "li": {"ul", "ol"}, "figcaption": {"figure"}, "tspan": {"text", "tspan"}}
# The tag by which base.css reaches the parts of a component: with another one they print without their look or their place.
PARTS = dict({name: "div" for name in ("units", "share-bar", "column-chart", "compare", "facts", "finding")}, choices="span", requirements="section",
             **{name: "li" for name in ("milestones", "flow-steps", "steps", "checks", "checklist", "phases", "cards", "index")})
# The shapes that take a class of a drawing: page_checks.mjs measures their outline, and a group has none.
SHAPES = {"wire": ("line", "path", "polyline"), "box": ("circle", "ellipse", "path", "polygon", "rect"), "mark": ("circle",)}
DEEPEST = 60

# Classes of base.css that only this program writes.
PROGRAM_CLASS = re.compile(r"cover-art|logo|wordmark|footer-font|unit-blocks|at-start|at-end|alone"
                           r"|label-left|label-right|art-.+|title-[0-9]+|tight-[0-9]+|part-[0-9]+|format-.+")
NEW_PAGE = "new-page"
NEW_PAGE_TAGS = HEADINGS | {"main", "section", "div", "p", "ul", "ol", "table", "figure"}
PROGRAM_ID = re.compile("arrow(-warn|-main|-main-warn|-soft)?|page-start-[0-9]+")
PART, PHASES = "part", 5  # the columns of `phases` in base.css without data-cols

PAGE_NUMBER, BOOKMARK, TYPEFACE, PAGES, SCALE, BROWSER = "page number", "bookmark", "typeface", "pages", "page scale", "browser"  # the checks of this file
PAGE_OF = re.compile(r"\{\{p:([^{}]*)\}\}")


class Kind(NamedTuple):
    """The values an attribute takes: `read` turns its text into the value, or None when it is not allowed."""
    allowed: str
    read: Callable


def matching(pattern, allowed):
    return Kind(allowed, lambda text: text if re.fullmatch(pattern, text) else None)


def one_of(*values):
    return Kind(", ".join(values), lambda text: text if text in values else None)


def numeric(pattern, convert, low, high, allowed):
    def read(text):
        value = convert(text) if re.fullmatch(pattern, text) else None
        return value if value is not None and low <= value and (high is None or value <= high) else None
    return Kind(allowed, read)


def whole(low, high=None):
    return numeric("[0-9]{1,9}", int, low, high,
                   "a whole number, " + ("%d to %d" % (low, high) if high is not None else "%d or more" % low))


def number(low, high=None, unit="", smallest=None):
    allowed = "%d to %d" % (low, high) if high is not None else "%d or more" % low if smallest is None else "more than 0"
    return numeric(r"[0-9]{1,12}(\.[0-9]{1,6})?", float, low if smallest is None else smallest, high,
                   allowed + unit + ", digits with a decimal point only")


def read_date(text):
    try:
        return datetime.date(*map(int, text.split("-"))) if re.fullmatch("[0-9]{4}-[0-9]{2}-[0-9]{2}", text) else None
    except ValueError:
        return None


ANY = Kind("any text", lambda text: text)
FILLED = Kind("text that is not empty", lambda text: text if text.strip() else None)
DATE = Kind("a date, YYYY-MM-DD", read_date)
ID = matching("[A-Za-z][A-Za-z0-9_-]*", "a letter, then letters, digits, - or _, without accents")
LINK = matching(r"#[A-Za-z][A-Za-z0-9_-]*|(?i:https?)://[^\s\x00-\x1f\x7f/?#\\][^\s\x00-\x1f\x7f]*|(?i:mailto):[^\s\x00-\x1f\x7f]+",
                "#id of an element, or an address with http://, https:// or mailto:")
ONE_NUMBER = r"[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?"
COORDINATE = matching(ONE_NUMBER, "a number without unit")
SHAPE = {"d": matching(r"[MmLlHhVvCcSsQqTtAaZzeE0-9\s,.+-]+", "path commands and numbers"),
         "points": matching(r"[0-9eE\s,.+-]+", "numbers"),
         "transform": matching(r"\s*((translate|scale|rotate|skewX|skewY|matrix)\([0-9eE\s,.+-]+\)[\s,]*)+",
                               "translate, scale, rotate, skewX, skewY or matrix with numbers")}
VIEW_BOX = Kind("four numbers, the last two more than 0", lambda text: (
    lambda parts: text if len(parts) == 4 and all(re.fullmatch(ONE_NUMBER, part) for part in parts)
    and float(parts[2]) > 0 and float(parts[3]) > 0 else None)(re.split(r"[\s,]+", text.strip())))
CELL = {"colspan": whole(1, 20), "rowspan": whole(1, 100), "scope": one_of("row", "col", "rowgroup", "colgroup")}
DRAWING = {"transform": SHAPE["transform"], "role": one_of("img", "presentation", "none"), "aria-label": FILLED,
           "aria-hidden": one_of("true", "false")}
MILLIMETERS = ", millimeters"
PART_NAME = Kind("1 to 30 characters", lambda text: (lambda name: name if 1 <= len(name) <= 30 else None)(" ".join(text.split())))


private_terms = []  # (name, term) pairs no message may repeat; main sets them before it reads the content


def masked(text):
    return text_checks.masked(text, private_terms)


def shown(text, limit=60):
    """A value from the file for a message, without private terms; they go before the cut, which could leave part of one."""
    return engine.shown(masked(" ".join(text.split())), limit)


def element_name(tag, classes):
    """An element as its writer knows it, without the classes the program adds."""
    name = shown(" ".join(word for word in classes if not PROGRAM_CLASS.fullmatch(word)), 40)
    return "<%s%s>" % (shown(tag), ' class="%s"' % name if name else "")


class Node:
    def __init__(self, tag, attrs=(), line=0):
        self.tag, self.attrs, self.line = tag, dict(attrs), line
        self.children, self.parent = [], None
        self.data = {}  # the data-* attributes, already read as numbers and dates

    def add(self, child, at=None):
        if isinstance(child, Node):
            child.parent = self
        self.children.insert(len(self.children) if at is None else at, child)
        return child

    @property
    def classes(self):
        return self.attrs.get("class", "").split()

    def mark(self, name):
        self.attrs["class"] = " ".join(self.classes + [name])

    def set(self, name, value):
        self.attrs["style"] = (self.attrs.get("style", "") + ";--%s:%s" % (name, value)).lstrip(";")

    def nodes(self):
        return [child for child in self.children if isinstance(child, Node)]

    def walk(self):
        for child in self.nodes():
            yield child
            for inner in child.walk():
                yield inner

    def text(self):
        return "".join(child if isinstance(child, str) else child.text() for child in self.children)

    def ancestors(self):
        node = self.parent
        while node is not None and node.tag is not None:
            yield node
            node = node.parent

    def inside(self, name):
        """The nearest ancestor with a class."""
        return next((node for node in self.ancestors() if name in node.classes), None)

    def inside_tag(self, *tags):
        return next((node for node in self.ancestors() if node.tag in tags), None)

    def __str__(self):
        return element_name(self.tag, self.classes)


class TooDeep(Exception):
    pass


class Markup(HTMLParser):
    """The tree of a content file, and what is wrong with how its elements open, close and nest."""

    def __init__(self, text):
        HTMLParser.__init__(self, convert_charrefs=True)
        self.root = self.at = Node(None)
        self.depth, self.problems, self.pages = 0, [], []
        opened = text.rfind("<!--")
        if opened > text.rfind("-->"):
            self.problems.append((text.count("\n", 0, opened) + 1, "a comment that starts with <!-- never closes with -->"))
        # The parser drops declarations and instructions: it hands over the ones it meets, and </> without a word.
        self.lines, self.declared = text.split("\n"), set()
        for found in re.finditer("</>", re.sub(r"(?s)<!--.*?(?:-->|\Z)", lambda comment: re.sub("[^\n]", " ", comment.group()), text)):
            self.declared.add((text.count("\n", 0, found.start()) + 1, "</>"))
        try:
            self.feed(text)
            if re.match("<[A-Za-z/]", self.rawdata):
                self.problem("a tag never closes with >: %s" % shown(self.rawdata))
            self.close()
        except TooDeep:
            self.problem("elements nest more than %d deep; the rest of the file was not read" % DEEPEST)
        else:
            while self.at.tag is not None:
                self.problems.append((self.at.line, "%s is never closed" % self.at))
                self.at = self.at.parent
        self.problems += [(line, "%s is not allowed; write < as &lt; in text" % shown(written)) for line, written in sorted(self.declared)]

    def problem(self, text):
        self.problems.append((self.getpos()[0], text))

    def handle_comment(self, data):
        line, column = self.getpos()
        written = self.lines[line - 1][column:]
        if not written.startswith("<!--"):  # the parser takes what it does not know for a comment
            self.declared.add((line, re.match("[^>]*>?", written).group()))

    handle_decl = unknown_decl = handle_pi = handle_comment

    def handle_starttag(self, tag, attrs):
        if tag == "p" and self.at.tag == "p":
            self.problems.append((self.at.line, "%s is not closed before the next <p>, on line %d" % (self.at, self.getpos()[0])))
            self.at = self.at.parent
        node = self.handle_startendtag(tag, attrs)
        if tag not in VOID:
            self.at = node
            if sum(1 for _ in node.ancestors()) >= DEEPEST:
                raise TooDeep()

    def handle_startendtag(self, tag, attrs):
        attrs = [(name, value or "") for name, value in attrs]
        for name in sorted(name for name, times in collections.Counter(name for name, _ in attrs).items() if times > 1):
            self.problem("<%s> repeats the attribute %s; write it once" % (shown(tag), shown(name)))
        return self.at.add(Node(tag, attrs, self.getpos()[0]))

    def handle_endtag(self, tag):
        if tag in VOID:
            return self.problem("</%s> is not allowed: <%s> has no closing tag" % (tag, tag))
        waiting = [self.at] + list(self.at.ancestors())
        match = next((node for node in waiting if node.tag == tag), None)
        if match is None:
            return self.problem("</%s> closes nothing that is open" % shown(tag))
        for node in waiting[:waiting.index(match)]:
            self.problems.append((node.line, "%s is not closed before the </%s> of line %d" % (node, shown(tag), self.getpos()[0])))
        self.at = match.parent

    def handle_data(self, data):
        line = self.getpos()[0]
        if self.at.tag in CHILDREN and data.strip():
            blank = data[:len(data) - len(data.lstrip())].count("\n")
            self.problems.append((line + blank, "text directly inside %s: “%s”; put it in a %s" % (
                self.at, shown(data, 40), " or ".join("<%s>" % name for name in sorted(CHILDREN[self.at.tag])))))
        self.pages += [(line + data.count("\n", 0, found.start()), found.group(1)) for found in PAGE_OF.finditer(data)]
        self.at.add(data)


class Document(NamedTuple):
    keys: dict
    root: Node
    pages: list  # (line, id): each page number the text asks for
    key_lines: dict  # the line of each key
    brand: Optional[brand_profile.Brand]

    @property
    def issuer(self):
        """The name of who signs, in letters."""
        return self.keys.get("issuer") or self.brand.name

    @property
    def targets(self):
        return sorted({name for _, name in self.pages})

    @property
    def parts(self):
        return [node for node in self.root.nodes() if PART in node.classes]


class Reading(NamedTuple):
    document: Document
    problems: list  # (line, text): what the contract does not allow, code 2
    failed: list  # findings: the checks of the text that need no browser, code 5


def data_rules(node):
    """The data-* attributes this element takes, without their prefix: their kind and whether it needs them."""
    names, parent = set(node.classes), set(node.parent.classes)
    rules = {}
    if names & {"columns", "tiles", "steps", "phases", "checks", "signatures"}:
        rules["cols"] = (whole(1, 6), False)
    if PART in names:
        rules["name"] = (PART_NAME, True)
    if "split" in names:
        rules["side"] = (number(20, 140, MILLIMETERS), False)
    if node.tag in ("th", "td"):
        rules["width"] = (number(5, 150, MILLIMETERS), False)
    if "bar" in names or "column-chart" in parent:
        rules["value"] = (number(0), True)
    if "share-bar" in parent:
        rules["share"] = (number(0, smallest=0.000001), True)
    if "units" in parent:
        rules["count"] = (whole(1, 24), True)
    if "schedule" in names:
        rules["periods"] = (whole(2, 26), True)
    if "milestones" in parent:
        rules["at"] = (number(0, 26), True)
    if "timeline" in names:
        rules.update(start=(DATE, True), end=(DATE, True))
    if "timeline-mark" in names or (node.tag == "span" and node.inside("timeline-head")):
        rules["on"] = (DATE, True)
    if "period" in names:
        rules.update({"from": (DATE, True), "to": (DATE, True)})
        if "open" in names:
            rules["done"] = (number(0, 100), False)
    if "segments" in names:
        rules.update(done=(whole(0), True), partial=(whole(0), False), total=(whole(1), True))
    if "block" in names:
        rules.update({"from": (whole(1, 26), True), "to": (whole(1, 26), True)})
    return rules


def attribute_kinds(node):
    """Every attribute this element takes but `class` and `src`, which depend on more than their text."""
    kinds = {"id": ID}
    if node.tag in ("th", "td"):
        kinds.update(CELL)
    if node.tag == "a":
        kinds["href"] = LINK
    if node.tag == "img":
        kinds["alt"] = ANY
    if node.tag == "svg":
        kinds.update(DRAWING, viewbox=VIEW_BOX)
    elif node.inside_tag("svg"):
        kinds.update(DRAWING)
        kinds.update({name: SHAPE.get(name, COORDINATE) for name in GEOMETRY.get(node.tag, "").split()})
    kinds.update({"data-" + name: kind for name, (kind, _) in data_rules(node).items()})
    return kinds


def content_classes():
    """The classes a content file may use: those base.css styles, but the ones only this program writes."""
    css = re.sub(r"(?s)/\*.*?\*/", "", (engine.ASSETS / "base.css").read_text(encoding="utf-8"))
    css = re.sub(r'"(?:\\.|[^"\\])*"', '""', css)
    names = {name for selector in re.findall(r"([^{};]*)\{", css) for name in re.findall(r"\.([A-Za-z_][\w-]*)", selector)}
    return {name for name in names if not PROGRAM_CLASS.fullmatch(name)}


def closest(name, names):
    found = difflib.get_close_matches(name, sorted(names), 1)
    return "; did you mean %s?" % shown(found[0]) if found else ""


def read_keys(raw):
    """The keys of the comment at the start of the file, their lines and their problems."""
    keys, lines, problems = {}, {}, []
    head = re.match(r"(?s)\s*<!--(.*?)-->", raw)
    if head is None:
        return keys, lines, [(1, "the file does not start with its comment of keys, <!-- and one “key: value” per line; "
                          "required: %s" % ", ".join(REQUIRED_KEYS))]
    first = raw.count("\n", 0, head.start(1)) + 1
    for line, text in enumerate(head.group(1).split("\n"), first):
        name, colon, value = (part.strip() for part in text.partition(":"))
        if not text.strip():
            continue
        if not colon or name not in KEYS:
            problems.append((line, "“%s” is not a key; allowed: %s" % (shown(name), ", ".join(KEYS))))
        elif name in keys:
            problems.append((line, "the key %s is repeated; write it once" % name))
        else:
            keys[name], lines[name] = value, line
            kind = {"format": one_of(*FORMATS), "paper": one_of(*engine.PAPERS), "pages": whole(1),
                    "lang": matching("[a-z]{2,3}(-[A-Za-z0-9]{2,8})*", "a language code, such as en, es or es-MX")}.get(name, FILLED)
            if kind.read(value) is None:
                problems.append((line, "%s: “%s” is not allowed; allowed: %s" % (name, shown(value), kind.allowed)))
            elif "{{p:" in value:
                problems.append((line, "%s: {{p:ID}} works only in the text of the document" % name))
    problems += [(first, "the key %s is missing" % name) for name in REQUIRED_KEYS if name not in keys]
    if "issuer" not in keys and "brand" not in keys:
        problems.append((first, "the key issuer is missing: the name of who signs the document"))
    return keys, lines, problems


def read_attributes(node, classes, folder, images):
    """Check the attributes of an allowed element; leave its data read and its image embedded. Return the problems.

    `images` is how many bytes of images the elements before it embedded.
    """
    problems, kinds, taken = [], attribute_kinds(node), {"img": ["src"]}.get(node.tag, [])
    for name, value in list(node.attrs.items()):
        if "{{p:" in value:
            problems.append("%s: {{p:ID}} works only in text, not in %s" % (node, shown(name)))
        elif name == "class":
            for word in node.classes:
                if word not in classes:
                    problems.append("%s: the class “%s” is not allowed%s" % (node, shown(word), closest(word, classes)))
        elif name == "src" and node.tag == "img":
            try:
                node.attrs["src"] = engine.embedded_image(value, folder, images)
            except ValueError as error:
                problems.append("<img src=\"%s\"> %s; allowed: a PNG, JPEG, WebP or SVG file inside the folder of the "
                                "content file, %d MB or less in all" % (shown(value), error, engine.IMAGES_LIMIT))
        elif name not in kinds:
            problems.append("%s: the attribute %s is not allowed here; allowed: %s" % (
                node, shown(name), ", ".join(["class"] + taken + sorted(kinds)).replace("viewbox", "viewBox")))
        else:
            read = kinds[name].read(value)
            if read is None:
                problems.append("%s: %s=\"%s\" is not allowed; allowed: %s" % (
                    node, name.replace("viewbox", "viewBox"), shown(value), kinds[name].allowed))
            elif name.startswith("data-"):
                node.data[name[5:]] = read
    needed = [("data-" + name, kind) for name, (kind, must) in data_rules(node).items() if must]
    needed += {"a": [("href", LINK)], "svg": [("viewbox", VIEW_BOX)],
               "img": [("src", Kind("the name of an image file", None))]}.get(node.tag, [])
    problems += ["%s needs %s: %s" % (node, name.replace("viewbox", "viewBox"), kind.allowed)
                 for name, kind in needed if name not in node.attrs]
    return problems


def place_problem(node):
    """Why this allowed element cannot be where it is, or None."""
    parent = node.parent.tag
    if node.tag in PARENTS and parent not in PARENTS[node.tag]:
        return "belongs directly inside %s" % " or ".join("<%s>" % name for name in sorted(PARENTS[node.tag]))
    if parent in CHILDREN and node.tag not in CHILDREN[parent]:
        return "cannot be directly inside <%s>, which takes %s" % (
            parent, " and ".join("<%s>" % name for name in sorted(CHILDREN[parent])))
    if parent in ("title", "desc"):
        return "cannot be inside <%s>, which takes only text" % parent
    paragraph = node.inside_tag("p")
    if paragraph and node.tag in TAGS - INLINE:
        return "cannot be inside the <p> of line %d, which takes only text; close it first or make it a <div>" % paragraph.line
    heading = node.inside_tag(*HEADINGS)
    if heading and node.tag in HEADINGS:
        return "cannot be inside the <%s> of line %d" % (heading.tag, heading.line)
    if node.tag == "a" and node.inside_tag("a"):
        return "cannot be inside another <a>"
    for name, home in (("block", "schedule"), ("milestones", "schedule"), ("period", "timeline"),
                       ("timeline-mark", "timeline"), ("timeline-head", "timeline")):
        if name in node.classes and not node.inside(home):
            return "belongs inside an element of class %s" % home
    if "bar" in node.classes and not node.inside_tag("table"):
        return "belongs in a cell of a table"
    for name, tags in SHAPES.items() if node.tag in DRAWING_TAGS else ():
        if name in node.classes and node.tag not in tags:
            return "cannot take %s, which goes on %s" % (name, " or ".join(", ".join("<%s>" % tag for tag in tags).rsplit(", ", 1)))
    if PART in node.classes and parent is not None:
        return "belongs at the top of the document, inside no other element"
    for name in node.parent.classes:
        if node.tag != PARTS.get(name, node.tag):
            return "cannot be a part of %s, which takes <%s>" % (name, PARTS[name])
    if NEW_PAGE in node.classes:
        if node.tag not in NEW_PAGE_TAGS:
            return "cannot take new-page; put it on a heading or a block"
        holder = next((up for up in node.ancestors() if [name for name in up.classes if not name.startswith("area-")]), None)
        if holder and PART not in holder.classes:
            return "cannot take new-page inside %s; put it on that element or on a block outside it" % holder
        if holder and holder is not node.parent:
            return "cannot take new-page inside <%s>; put it on a block directly inside the part" % parent
    return None


def data_problems(node):
    """What the values of an element say wrong together; values that were not allowed on their own are skipped."""
    names, data = node.classes, node.data
    held = [child for child in node.children if isinstance(child, Node) or child.strip()]
    if "segments" in names and {"done", "total"} <= set(data) and data["done"] + data.get("partial", 0) > data["total"]:
        yield "data-done and data-partial add up to %d, more than data-total, %d" % (data["done"] + data.get("partial", 0), data["total"])
    if "segments" in names and held:
        yield "the program draws its pieces from its data; leave it empty"
    for tag in {PARTS[name] for name in names if name in PARTS and node.tag not in CHILDREN}:
        for text in [child for child in held if isinstance(child, str)]:
            yield "holds “%s” outside its parts; put it in a <%s>" % (shown(text, 40), tag)
    if "timeline-head" in names:
        dates, *titles = [getattr(child, "tag", None) for child in held] or [None]
        if dates != "div" or len(titles) > 2 or {None, "div", "span"} & set(titles):
            yield "starts with one <div>, which holds all its dates; after it, a <p> can name each of the two columns at the right"
    schedule, timeline = node.inside("schedule"), node.inside("timeline")
    periods = schedule.data.get("periods") if schedule else None
    if "schedule-head" in names and periods and len(boxes_of(node)) != periods:
        yield "has %d labels for the %d periods of its schedule; write one <span> per period, empty when it needs no label" % (len(boxes_of(node)), periods)
    if "schedule-row" in names:
        yield from shared_time(node, "block", lambda start, end: start <= end)
    if "track" in names:
        yield from shared_time(node, "period", lambda start, end: start < end)  # one may start the day the other ends
    if "block" in names:
        yield from order_problems(data, (1, periods) if periods else None, "the periods of its schedule, %s to %s")
    if "at" in data and periods and data["at"] > periods:
        yield "data-at is %s; allowed: 0 to %d, the periods of its schedule" % (plain(data["at"]), periods)
    if "timeline" in names and {"start", "end"} <= set(data) and data["start"] >= data["end"]:
        yield "data-end, %s, must be after data-start, %s" % (data["end"], data["start"])
    if timeline:
        dates = (timeline.data["start"], timeline.data["end"]) if {"start", "end"} <= set(timeline.data) else None
        yield from order_problems(data, dates, "the dates of its timeline, %s to %s")
    if "item" in names:
        if not held or not isinstance(held[0], Node) or "code" not in held[0].classes:
            yield 'does not start with its code; write <span class="code"></span> when it has none'
    counts = {"flow-steps": (3, 5, "steps"), "milestones": (0, 3, "milestones"), "panel-columns": (1, 3, "columns"),
              "track": (0, 2, "periods"), "tile": (1, 4, "blocks besides its tile-foot")}
    if node.inside("strip"):
        counts["facts"] = (3, 4, "columns")
    pieces = [child for child in node.nodes() if "tile-foot" not in child.classes]
    for name, (low, high, what) in counts.items():
        if name in names and not low <= len(pieces) <= high:
            yield "has %d %s; allowed: %d to %d" % (len(pieces), what, low, high)
    if "schedule-row" in names and node.inside("lanes"):
        if [child for child in node.children if (child.strip() if isinstance(child, str) else "block" not in child.classes)]:
            yield "a row of lanes has no name; it holds only blocks"
    if "phases" in names:
        before = node.parent.nodes()[:node.parent.nodes().index(node)][-1:]
        count = data.get("cols", PHASES)
        if before and "lanes" in before[0].classes and before[0].data.get("periods", 2 * count) != 2 * count:
            yield "data-periods of the schedule before it is %d; allowed: %d, twice its %d phases" % (before[0].data["periods"], 2 * count, count)
    if "milestones" in names and periods:
        spots = sorted(item.data["at"] for item in pieces if "at" in item.data)
        for left, right in zip(spots, spots[1:]):
            if (right - left) / periods < .25:
                yield ("data-at %s and %s are nearer than a quarter of the schedule, %s of its %d periods; "
                       "show the payments as a share-bar" % (plain(left), plain(right), plain(periods / 4), periods))
    if node.tag == "svg" and node.inside_tag("figure"):
        box = re.split(r"[\s,]+", node.attrs.get("viewbox", "").strip())
        if len(box) == 4 and box[2] != "700":
            yield "viewBox is %s wide; a drawing in a <figure> is 700 wide" % shown(box[2])
        if node.attrs.get("role") != "img" or "aria-label" not in node.attrs:
            yield 'needs role="img" and an aria-label that says what connects with what'


def shared_time(row, part, is_inside):
    """The parts of a row that start before an earlier one ends, where one would hide the other."""
    before = None
    for start, end in sorted((piece.data["from"], piece.data["to"]) for piece in row.nodes()
                             if part in piece.classes and {"from", "to"} <= set(piece.data)):
        if before and is_inside(start, before[1]):
            yield "data-from %s is inside the %s before it, %s to %s" % (start, part, before[0], before[1])
        before = max(before or (start, end), (start, end), key=lambda span: span[1])


def table_rows(table):
    """Each row of a table and the columns it fills, with those that a cell of a row above still fills."""
    span = lambda cell, name: CELL[name].read(cell.attrs.get(name, "1")) or 1
    for group in [table] + [node for node in table.nodes() if node.tag != "tr"]:
        held = []  # for each cell of the rows above: the rows it still fills, and its columns
        for row in [node for node in group.nodes() if node.tag == "tr"]:
            yield row, sum(across for down, across in held) + sum(span(cell, "colspan") for cell in row.nodes())
            held = [(down - 1, across) for down, across in held + [(span(cell, "rowspan"), span(cell, "colspan")) for cell in row.nodes()] if down > 1]


# What the look gives a box to each child of: an element by its class, or by its tag inside a component.
BOXES = {"item", "timeline-row", "track", "block", "tile", "tile-foot", "heading-row", "masthead"}
BOXES_IN = {"li": ("cards", "index"), "h3": ("scope", "requirements")}
PHRASE = INLINE - {"span", "img", "svg"}


def boxes_of(node):
    """The children of such a component by box. A text and the inline elements beside it are one, and so is all that follows the code of an item."""
    if "item" in node.classes:
        code = next(at for at, child in enumerate(node.children, 1) if isinstance(child, Node))
        groups = [node.children[:code], node.children[code:]]
    else:
        in_text = lambda child: isinstance(child, str) or (
            child.tag in PHRASE and not child.classes and not (child.tag == "small" and any(map(child.inside, SECOND_LINE))))
        groups = []
        for joined, run in itertools.groupby(node.children, in_text):
            run = list(run)
            whole = joined and any(isinstance(child, str) and child.strip() for child in run)
            groups += [run] if whole else [[child] for child in run]
    return [group for group in groups if any(isinstance(child, Node) or child.strip() for child in group)]


def gives_boxes(node):
    return bool(BOXES & set(node.classes)) or any(node.inside(name) for name in BOXES_IN.get(node.tag, ()))


def uneven_rows(node):
    """The rows of a table or a list that leave out a cell, which moves the ones after it to another column."""
    groups = [(list(table_rows(node)), "fills %s and another row of its table fills %d", "column")] if node.tag == "table" else []
    groups.append(([(row, len(boxes_of(row))) for row in node.nodes() if "timeline-row" in row.classes], "has %s and another row of its list has %d", "cell"))
    for rows, said, what in groups:
        most = max([count for _, count in rows] or [0])
        for row, count in rows:
            if count < most:
                yield row.line, "%s: %s; leave the cell empty instead of leaving it out" % (
                    row, said % ("%d %s%s" % (count, what, "" if count == 1 else "s"), most))


def order_problems(data, limits, allowed):
    """What is wrong with the start and the end of a part; `limits` is None when those of its component were refused."""
    for name in ("from", "to", "on"):
        if limits and isinstance(data.get(name), type(limits[0])) and not limits[0] <= data[name] <= limits[1]:
            yield "data-%s is %s; allowed: %s" % (name, data[name], allowed % limits)
    if "from" in data and "to" in data and data["from"] > data["to"]:
        yield "data-from, %s, is after data-to, %s" % (data["from"], data["to"])


def part_problems(root, parts):
    """What stands before the parts of a document or between them; only the end matter goes outside, after the last one."""
    for at, child in enumerate(root.children[:root.children.index(parts[-1])]):
        if child not in parts and (isinstance(child, Node) or child.strip()):
            line = child.line if isinstance(child, Node) else next(node.line for node in root.children[at:] if isinstance(node, Node))
            yield line, "%s is outside the parts; only what follows the last one goes there" % (
                child if isinstance(child, Node) else "a text before this line")


def document_problems(root):
    """What the whole document needs: a cover first in it or in each part, one panel, ids that exist once."""
    problems, everything = [], list(root.walk())
    parts = [node for node in root.nodes() if PART in node.classes]
    problems += part_problems(root, parts) if parts else []
    covers = []
    for holder in parts or [root]:
        first = holder.nodes()[0] if holder.nodes() else None
        if first and first.tag == "header" and "cover" in first.classes:
            covers.append(first)
        else:
            problems.append((holder.line if parts else first.line if first else 1,
                             "%s does not start with its cover, <header class=\"cover\">" % (holder if parts else "the document")))
    problems += [(node.line, "%s: a document has one cover, first in it, or one first in each part" % node)
                 for node in everything if "cover" in node.classes and node not in covers]
    for at, cover in enumerate(covers):
        inner = list(cover.walk())
        mastheads = len([node for node in inner if "masthead" in node.classes])
        if at and mastheads:
            problems.append((cover.line, "only the first cover has a masthead"))
        elif not at and mastheads != 1:
            problems.append((cover.line, "the cover needs one <div class=\"masthead\">, where the issuer's name goes"))
        if not any(node.tag == "h1" for node in inner):
            problems.append((cover.line, "the cover needs its <h1>"))
    problems += [(node.line, "%s: a document has one panel" % node)
                 for node in [node for node in everything if "panel" in node.classes][1:]]
    ids = {}
    for node in everything:
        name = node.attrs.get("id")
        if name is not None and PROGRAM_ID.fullmatch(name):
            problems.append((node.line, "id=\"%s\" is one the program uses; choose another" % name))
        elif name in ids:
            problems.append((node.line, "id=\"%s\" is already on line %d; an id is used once" % (shown(name), ids[name])))
        elif name is not None:
            ids[name] = node.line
    for node in everything:
        link = node.attrs.get("href", "")
        if node.tag == "a" and link.startswith("#") and link[1:] not in ids:
            problems.append((node.line, "<a href=\"%s\">: no element has that id" % shown(link)))
    return problems, ids


def read_brand(raw):
    """The Brand that the keys of the file name, or None, and the ProfileError of one that cannot be used, or None."""
    name = read_keys(raw)[0].get("brand")
    try:
        return (brand_profile.read_profile(name) if name else None), None
    except brand_profile.ProfileError as error:
        return None, error


def read_document(raw, folder, brand=None, brand_error=None):
    """Read a content file whole: its document and everything wrong with it, by line."""
    keys, key_lines, problems = read_keys(raw)
    problems += [(key_lines["brand"], text) for text in str(brand_error or "").splitlines()]
    markup = Markup(raw)
    classes, images = content_classes(), 0
    problems += markup.problems
    for node in markup.root.walk():
        svg, parent = node.inside_tag("svg"), node.parent.tag
        allowed = DRAWING_TAGS if svg else TAGS
        if node.tag not in allowed:
            where = " inside <svg>" if svg else " outside <svg>" if node.tag in DRAWING_TAGS else ""
            problems.append((node.line, "<%s> is not allowed%s; allowed: %s" % (shown(node.tag), where, " ".join(sorted(allowed)))))
            continue
        problems += [(node.line, text) for text in read_attributes(node, classes, folder, images)]
        images += 3 * len(node.attrs.get("src", "")) // 4  # three bytes of a file take four letters of its address
        misplaced = place_problem(node) if parent is None or parent in TAGS | DRAWING_TAGS else None
        if misplaced:
            problems.append((node.line, "%s %s" % (node, misplaced)))
    for node in markup.root.walk():
        problems += [(node.line, "%s: %s" % (node, text)) for text in data_problems(node)]
        problems += uneven_rows(node)
    found, ids = document_problems(markup.root)
    failed = [Finding(PAGE_NUMBER, "line %d, {{p:%s}}" % (line, shown(name)), "no element has that id" + closest(name, ids), "the id of an element")
              for line, name in sorted(markup.pages) if name not in ids]
    document = Document(keys, markup.root, markup.pages, key_lines, brand)
    failed += text_checks.check_text(passages(document) + id_passages(document), private_terms)
    return Reading(document, sorted(problems + found, key=lambda problem: problem[0]), failed)


# Inline elements that base.css prints as blocks of their own, by the class of their parent.
OWN_LINE = {"choices", "schedule-head", "schedule-row"}
# Components each of whose parts opens with a <b> on a line of its own, and those whose <small> is on one.
FIRST_LINE = {"flow-steps", "share-bar", "units", "column-chart", "milestones", "phases"}
SECOND_LINE = ("item", "timeline-name", "requirements")


def is_apart(node):
    """Whether an element holds text of its own, instead of being part of the block around it."""
    return (node.tag not in INLINE and node.tag != "tspan") or bool({"state", "block"} & set(node.classes)) or (
        bool(OWN_LINE & set(node.parent.classes)) or (node.tag == "span" and node.inside("timeline-head") is not None))


def is_first_line(node):
    """Whether it is the <b> that base.css prints as the first line of a part of a component. Another one stays inside its text."""
    part = node.parent
    opens = part.tag is not None and (bool(FIRST_LINE & set(part.parent.classes)) or ("label" in part.classes and part.inside("severity") is not None))
    return node.tag == "b" and opens and next(child for child in part.nodes() if child.tag == "b") is node


def is_spaced(node):
    """Whether base.css prints an inline element away from the text beside it, on its own line or in its own box."""
    within = lambda names: any(node.inside(name) for name in names)
    return (gives_boxes(node.parent) and any(group == [node] for group in boxes_of(node.parent))) or "count" in node.classes or is_first_line(node) or (
        node.tag in ("b", "i") and within(("legend",))) or (
        node.tag == "small" and (within(SECOND_LINE) or node.inside_tag("td") is not None)) or (
        node.tag == "em" and node.inside("value") is not None and within(("compare",))) or (
        "key" in node.classes and within(("finding",))) or "evidence" in node.classes


def own_text(node):
    """The text of a block with its inline elements joined, as a reader sees it: only what prints apart gets a space."""
    text = ""
    for child in node.children:
        if isinstance(child, str):
            text += child
        elif child.tag in ("br", "img", "svg") or is_apart(child):
            text += " "
        else:
            text += " %s " % own_text(child) if is_spaced(child) else own_text(child)
    return text


def passages(document):
    """Every text the reader gets, in the order of the file."""
    clean = lambda text: " ".join(PAGE_OF.sub("?", text).split())
    found = [Passage(document.key_lines[name], "the key " + name, clean(document.keys[name]), False)
             for name in ("lang", "title", "issuer", "footer") if name in document.keys]
    if document.brand:
        found.insert(0, Passage(document.key_lines["brand"], "the name in the brand profile", document.brand.name, False))
    if clean(own_text(document.root)):
        found.append(Passage(1, "text outside every element", clean(own_text(document.root))))
    for node in document.root.walk():
        if is_apart(node) and clean(own_text(node)):
            found.append(Passage(node.line, str(node), clean(own_text(node)), node.tag not in ("title", "desc")))
        for name in ("alt", "aria-label", "href", "data-name"):
            in_page = name == "href" and node.attrs.get(name, "").startswith("#")  # it goes to an id, which id_passages gives
            if node.attrs.get(name, "").strip() and not in_page:
                found.append(Passage(node.line, "%s of %s" % (name, node), clean(node.attrs[name]), False))
    return found


def file_name_findings(source, pdf):
    """The private terms in the names of the files the run leaves: the PDF, and the printable page beside the content."""
    names = [Passage(0, "the name of the PDF", pdf.stem, False), Passage(0, "the name of the content file", source.stem, False)]
    return [finding._replace(place=name.place) for name in names for finding in text_checks.check_text([name], private_terms)
            if finding.check == text_checks.PRIVATE_TERM]


def id_passages(document):
    """The ids, which a PDF keeps as the names of its targets: a private term cannot hide there."""
    return [Passage(node.line, "id of %s" % node, node.attrs["id"], False) for node in document.root.walk() if node.attrs.get("id")]


def plain(value):
    """A number for a message or a style, without the zeros a float adds."""
    return ("%.3f" % value).rstrip("0").rstrip(".")


def title_class(length, narrow):
    """The size of the cover's title by its length; `narrow` is a cover with a score beside it."""
    steps = ((28, 3), (45, 4)) if narrow else ((14, 1), (18, 2), (38, 3), (60, 4))
    return "title-%d" % next((size for most, size in steps if length <= most), 5)


# A figure and its unit stay on one line.
UNIT = re.compile(r"([0-9]) (?=(?:%|h|hrs?|min|s|ms|KB|MB|GB|TB|mm|cm|m|km|MXN|USD|EUR|pt|px)(?!\w))")
AS_WRITTEN = ("cols", "side", "width", "count", "periods")


def cover_art(format_name):
    """The drawing of a format, or None."""
    drawings = Markup((engine.ASSETS / "cover-art.html").read_text(encoding="utf-8")).root.nodes()
    return next((drawing for drawing in drawings if drawing.attrs["data-format"] == format_name), None)


def lay_out(document):
    """Add to the tree the pieces the program owns and turn its data into the properties base.css reads.

    Return the CSS custom properties of the whole document.
    """
    root, keys = document.root, document.keys
    logos = document.brand.logos if document.brand else {}
    opening = next(node for node in root.walk() if "cover" in node.classes)  # of its parts, only the first has the drawing
    for at, part in enumerate(document.parts, 1):
        part.mark("part-%d" % at)
    measure_codes(root)
    for node in list(root.walk()):
        if gives_boxes(node):
            join_sentences(node)
    for node in root.walk():
        names, data = node.classes, node.data
        for name in AS_WRITTEN:
            if name in data:
                node.set(name, plain(data[name]))
        if node.tag in HEADINGS:
            settle_spaces(node)
        if node is opening and "mark" in logos:
            node.add(Node("img", {"class": "cover-art", "src": logos["mark"], "alt": ""}), 0)
        elif node is opening and not any("cover-split" in inner.classes for inner in node.walk()):
            art = cover_art(keys["format"])
            if art:
                node.add(art, 0)
        if "masthead" in names:
            if "onDark" in logos:
                node.add(Node("img", {"class": "logo", "src": logos["onDark"], "alt": document.brand.name}), 0)
            else:
                node.add(Node("span", {"class": "wordmark"}), 0).add(document.issuer)
        if node.tag == "h1" and node.inside("cover"):
            node.mark(title_class(len(node.text().strip()), node.inside("cover-split")))
        if "segments" in names:
            add_segments(node)
        if "bar" in names:
            values = [bar.data["value"] for bar in node.inside_tag("table").walk() if "bar" in bar.classes]
            node.set("share", percent(data["value"], max(values)))
        if "state" in names and "number" in node.parent.classes and node.parent.text().strip() == node.text().strip():
            node.mark("alone")
        if "share-bar" in names:
            shares = [part.data["share"] for part in node.nodes()]
            node.set("tracks", " ".join("minmax(0,%sfr)" % percent(share, sum(shares)) for share in shares))
        if "column-chart" in names:
            top = max([column.data["value"] for column in node.nodes()] or [0])
            for column in node.nodes():
                column.set("share", percent(column.data["value"], top))
                figure = next((at for at, child in enumerate(column.children) if isinstance(child, Node) and child.tag == "b"), -1)
                column.add(Node("i"), figure + 1)
        if "units" in names:
            node.set("total", sum(part.data["count"] for part in node.nodes()))
            for part in node.nodes():
                blocks = part.add(Node("div", {"class": "unit-blocks"}), 0)
                for _ in range(part.data["count"]):
                    blocks.add(Node("i"))
        if "block" in names:
            node.set("from", data["from"])
            node.set("to", data["to"])
        if "milestones" in names:
            label_milestones(node.nodes(), node.inside("schedule").data["periods"])
        if node.inside("timeline"):
            place_dates(node, node.inside("timeline").data)
        if "timeline" in names:
            part_labels(node)
        node.children = [UNIT.sub("\\1\u00a0", child) if isinstance(child, str) else child for child in node.children]
    keep_codes_whole(root)
    return dict(document.brand.variables) if document.brand else {}


def join_sentences(node):
    """Put each box of a component that holds more than one part in one element, or the look would spread its words."""
    boxes = boxes_of(node)
    node.children = []
    for box in boxes:
        home = node.add(Node("data")) if len([child for child in box if isinstance(child, Node) or child.strip()]) > 1 else node
        for child in box:
            home.add(child)


def measure_codes(root):
    """Give each list the length of its longest code. The lists of one group of columns share it, and so do all the findings and the
    cards that list them, so their texts align and their codes print alike."""
    groups = {}
    for node in root.walk():
        for name, code in (("items", "code"), ("index", "key"), ("requirements", "key"), ("cards", "key"), ("finding", "key")):
            if name in node.classes:
                groups.setdefault((root if name in ("cards", "finding") else node.inside("columns") or node, code), []).append(node)
    for (_, code), lists in groups.items():
        codes = [len(node.text().strip()) for items in lists for node in items.walk() if code in node.classes]
        for items in lists if codes else ():
            items.set("code", max(codes))


LONGEST_CODE = 24  # characters


def is_code(word):
    """Whether a word such as ABC-61 or 2026-12-26 stays on one line; a longer one, such as a path, breaks."""
    return "-" in word and re.search("[0-9]", word) and len(re.sub(r"^\W+|\W+$", "", word)) <= LONGEST_CODE


def keep_codes_whole(root):
    """Keep on one line, without another character in the text, the codes a browser would break after their hyphen."""
    for node in [root] + list(root.walk()):
        if node.tag == "svg" or node.inside_tag("svg"):
            continue
        for at, child in enumerate(node.children):
            if isinstance(child, str) and any(map(is_code, child.split())):
                # One element for the whole text, because a flexible box lays out each of its parts on its own.
                node.children[at] = text = Node("data")
                text.parent = node
                for piece in re.split(r"(\s+)", child):
                    if is_code(piece):
                        text.add(Node("data", {"style": "white-space:nowrap"})).add(piece)
                    else:
                        text.add(piece)


def settle_spaces(heading):
    """Keep one space between the parts of a heading, painted even where a line or a part ends.

    A browser drops those spaces, and a bookmark would join the words around them.
    """
    def settle(node, after_space):
        for at, child in enumerate(node.children):
            if isinstance(child, str):
                text = re.sub(r"[ \t\n\r\f]+", " ", child)
                node.children[at] = text[1:] if after_space and text.startswith(" ") else text
                after_space = node.children[at].endswith(" ") if node.children[at] else after_space
            elif child.tag == "br":
                after_space = True
            else:
                after_space = settle(child, after_space)
        return after_space

    if gives_boxes(heading):  # each part is a box, and the content file may leave no space between them
        groups = boxes_of(heading)
        for group in groups[:-1]:
            if isinstance(group[-1], str):
                group[-1] += " "
            else:
                group[-1].add(" ")
        heading.children = [child for group in groups for child in group]
    settle(heading, True)
    heading.attrs["style"] = ";".join(filter(None, [heading.attrs.get("style", ""), "white-space:pre-wrap"]))


def percent(value, top):
    return plain(100 * value / top) if top else "0"


def add_segments(node):
    """A piece per unit up to 20 units; above that, a piece per state as wide as its count."""
    done, partial, total = node.data["done"], node.data.get("partial", 0), node.data["total"]
    for name, count in (("done", done), ("partial", partial), ("open", total - done - partial)):
        if total <= 20:
            for _ in range(count):
                node.add(Node("i", {"class": name}))
        elif count:
            node.add(Node("i", {"class": name})).set("n", count)


def place_dates(node, line):
    """Place an element of a timeline by its dates."""
    place = lambda date: percent((date - line["start"]).days, (line["end"] - line["start"]).days)
    for name, variable in (("on", "at"), ("from", "from"), ("to", "to")):
        if isinstance(node.data.get(name), datetime.date):
            node.set(variable, place(node.data[name]))
    if "period" in node.classes and "done" in node.data:
        node.set("done", plain(node.data["done"]))


# Where the label of a milestone can stand: its class, and how much of its width goes to the left and to the right of the dot.
SIDES = (("at-start", 0, 1), (None, .5, .5), ("at-end", 1, 0))
WHOLE_LABEL = 33  # % of a schedule on A4 that the widest label of base.css takes with its gap


def label_milestones(items, periods):
    """Place each milestone at its period, and its label where the narrowest of them gets the most room."""
    items = sorted(items, key=lambda item: item.data["at"])
    places = [100 * item.data["at"] / periods for item in items]

    def rooms(sides):
        """The width each label can take, in % of the schedule, without passing its ends or the label beside it."""
        edges = [0] + places + [100]
        # Two labels that grow toward each other share what is between their dots.
        toward = [right + left for (_, _, right), (_, left, _) in zip([(None, 0, 0)] + list(sides), list(sides) + [(None, 0, 0)])]
        gaps = [(end - start) / (parts or 1) for start, end, parts in zip(edges, edges[1:], toward)]
        return [min(gap for gap, part in zip(gaps[at:], (left, right)) if part) for at, (_, left, right) in enumerate(sides)]

    def worth(sides):
        names, widths = [name for name, _, _ in sides], sorted([WHOLE_LABEL] + [round(min(room, WHOLE_LABEL), 3) for room in rooms(sides)])
        # Labels that have to be narrower stand alike; with room for all, each stands under its dot when it can.
        return widths[0], len(set(names)) == 1 or widths[0] == WHOLE_LABEL, widths, names.count(None)

    sides = max(itertools.product(SIDES, repeat=len(items)), key=worth)
    for item, (name, _, _), room in zip(items, sides, rooms(sides)):
        item.set("at", plain(item.data["at"]))
        item.set("room", plain(room))
        if name:
            item.mark(name)


def part_labels(line):
    """Send the labels of two near marks to opposite sides."""
    marks = sorted((node for node in line.nodes() if "timeline-mark" in node.classes), key=lambda mark: mark.data["on"])
    for left, right in zip(marks, marks[1:]):
        if (right.data["on"] - left.data["on"]).days < .24 * (line.data["end"] - line.data["start"]).days:
            left.mark("label-left")
            right.mark("label-right")


def markup_of(node, numbers, with_lines=False):
    """Write the tree as HTML, every character of its text escaped and each {{p:ID}} replaced; “?” while unknown.

    `with_lines` adds the source line of each element, for the copy that is measured.
    """
    if isinstance(node, str):
        return html.escape(PAGE_OF.sub(lambda found: str(numbers.get(found.group(1), "?")), node), quote=False)
    inner = "".join(markup_of(child, numbers, with_lines) for child in node.children)
    if node.tag is None:
        return inner
    line = ' data-line="%d"' % node.line if with_lines and node.line else ""
    head = "<%s%s%s>" % (node.tag, line, "".join(' %s="%s"' % (name, html.escape(value)) for name, value in node.attrs.items()))
    return head if node.tag in VOID else "%s%s</%s>" % (head, inner, node.tag)


def sections(root):
    """The blocks of each section, from one page start to the next: a new-page, a part, or what follows a part."""
    starts_page = lambda node: NEW_PAGE in node.classes
    found = [[]]

    def visit(holder):
        after = None
        for node in holder.nodes():
            if found[-1] and (starts_page(node) or (after and PART in after.classes)):
                found.append([])
            if any(map(starts_page, node.walk())):
                visit(node)
            else:
                found[-1].append(node)
            after = node

    visit(root)
    return found


def renderer(document, paper):
    """The function that writes the document's page, and the ids where its sections start, but the first.

    It takes the spacing level of each section and the page number of each target. With a script it writes the copy
    that is measured.
    """
    variables = lay_out(document)
    keys, blocks = document.keys, sections(document.root)
    starts = [section[0].attrs.setdefault("id", "page-start-%d" % at) for at, section in enumerate(blocks[1:], 2)]
    targets = sorted(set(document.targets + starts))

    def render(levels, numbers, script=""):
        same = len(set(levels)) == 1
        for section, level in zip(blocks, levels):
            for node in section:
                node.attrs.pop("data-tight", None)
                if level and not same:
                    node.attrs["data-tight"] = str(level)
        return engine.page_html(markup_of(document.root, numbers, bool(script)), keys["lang"], keys["title"], keys["footer"], paper,
                                keys["format"], levels[0] if same else 0, variables, targets, script, [part.data["name"] for part in document.parts])
    return render, starts


def lowest_levels(goal):
    """How engine.print_fitted chooses: the lowest levels that bring the document down to `goal` pages.

    No section is tighter than one level for the whole document would make it. Among the choices with the same
    highest level, the one that tightens fewer sections wins, and then the one whose levels add up to less.
    """
    def choose(tried):
        highest, count = len(tried) - 1, len(tried[0])
        if goal is None:
            return [0] * count
        best = {0: (0, 0, [])}  # by the pages so far: how many sections are tightened, the sum of the levels, the levels
        for section in range(count):
            step = {}
            for pages, (tight, total, levels) in best.items():
                for level in range(highest + 1):
                    choice, taken = (tight + bool(level), total + level, levels + [level]), pages + tried[level][section]
                    step[taken] = min(step.get(taken, choice), choice)
            best = step
        found = [choice for pages, choice in best.items() if pages <= goal]
        if found:
            return min(found)[-1]
        return [highest] * count if highest == engine.TIGHTEST else None
    return choose


def measured_findings(document, measures):
    """What page_checks.mjs measured, as findings."""
    found = []
    for item in measures:
        if "key" in item:
            found.append(Finding(item["check"], "line %d, the key %s" % (document.key_lines[item["key"]], item["key"]), item["found"], item["allowed"]))
            continue
        name = element_name(item["tag"], item["classes"].split())
        quoted = ", “%s”" % shown(item["text"], 40) if item["text"] else ""
        # The measure of an overlap quotes the other text between these marks.
        measure = re.sub("“(.*)”", lambda other: "“%s”" % shown(other.group(1), 40), item["found"])
        found.append(Finding(item["check"], "line %d, %s" % (item["line"], name) if item["line"] else name, measure + quoted, item["allowed"]))
    return found


def heading_texts(document, numbers):
    """Each heading that prints a text: its place and the text."""
    return [("line %d, %s" % (node.line, node), " ".join(PAGE_OF.sub(lambda found: str(numbers.get(found.group(1), "?")), node.text()).split()))
            for node in document.root.walk() if node.tag in HEADINGS and node.text().strip()]


def bookmark_findings(headings, outline):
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


def pdf_findings(document, printed, goal):
    """What the PDF itself shows: its typefaces, bookmarks, page numbers and pages."""
    css = (engine.ASSETS / "fonts.css").read_text(encoding="utf-8")
    families = sorted(set(re.findall(r'font-family:"([^"]+)"', css)))
    bare = lambda name: re.sub("[^a-z0-9]", "", name.lower())
    found = [Finding(TYPEFACE, "the PDF", "%s, for a character those lack" % shown(font), ", ".join(families)) for font in printed.pdf.fonts
             if not bare(font).startswith(tuple(map(bare, families)))]
    found += bookmark_findings(heading_texts(document, printed.numbers), printed.pdf.outline)
    found += [Finding(PAGE_NUMBER, "line %d, {{p:%s}}" % (line, name), "the PDF does not say its page", "an id on a heading or a block")
              for line, name in sorted(document.pages) if name in printed.unresolved]
    if document.parts and printed.pdf.browser is not None and printed.pdf.browser < PART_MARGIN_SINCE:
        found.append(Finding(BROWSER, "the PDF", "version %d, which leaves the pages of a part after its first without a top margin" % printed.pdf.browser,
                             "version %d or later for a document with parts" % PART_MARGIN_SINCE))
    pages = len(printed.pdf.sizes)
    if goal is not None and pages > goal:
        found.append(Finding(PAGES, "the document", "%d (%s), %d with the normal spacing; shorten the text or raise the key pages" % (
            pages, spacing(printed), printed.tried[0]), "%d" % goal))
    return found


PART_MARGIN_SINCE = 130  # the first Chromium that repeats the padding of a block on each of its pages
FOOTER_SINCE = 131  # the first Chromium that prints the text of the page margins
SOURCES_LIMIT = 2500  # bytes of the default output for what the sources say


def source_text(facts, missing):
    """What the sources say that the document leaves out, by kind; it informs and stops nothing."""
    if not facts:
        return "Sources: no figure, code or date was found in them."
    lines = ["Sources: %d facts read, %d not in the document. This only informs; say why each one is left out." % (len(facts), len(missing))]
    for kind in sorted({fact.kind for fact in missing}):
        those = [fact for fact in missing if fact.kind == kind]
        lines += ["%s, %d:" % (kind, len(those))] + ["  %s:%d “%s” in “%s”" % (fact.source, fact.line, shown(fact.written), shown(fact.context, 160)) for fact in those]
    return engine.capped([masked(line) for line in lines], "print-report-sources", SOURCES_LIMIT)


def say(*lines):
    print(engine.capped([masked(line) for line in ("print_report: " + lines[0],) + lines[1:]], "print-report"), file=sys.stderr)


def refuse(head, findings, extra):
    """Say what the checks found, by check, and then what the sources say."""
    room = engine.OUTPUT_LIMIT - (engine.text_size([extra]) if extra else 0)
    findings = [finding._replace(place=masked(finding.place), found=masked(finding.found)) for finding in findings]
    print(engine.findings_text([masked(line) for line in ["print_report: " + head[0]] + head[1:]], findings, "print-report", room), file=sys.stderr)
    if extra:
        print(extra, file=sys.stderr)
    return 5


def named(path):
    """A path for a message; only its name when a folder of it holds a private term, since half a path opens nothing."""
    return path if masked(str(path)) == str(path) else path.name


def spacing(printed):
    """The spacing of a printed document, by the pages of its sections when they differ."""
    levels = printed.levels
    if len(set(levels)) == 1:
        return "spacing level %d of %d%s" % (levels[0], engine.TIGHTEST, "" if levels[0] else " (normal)")
    pages = lambda first, last: "page %d" % first if first == last else "pages %d %s %d" % (first, "and" if last == first + 1 else "to", last)
    said = ["%s at level %d of %d" % (pages(first, after - 1), level, engine.TIGHTEST)
            for first, after, level in zip(printed.starts, printed.starts[1:], levels) if level]
    return "spacing: %s" % ", ".join(said + (["the rest normal"] if 0 in levels else []))


def refusal(reading, source):
    """The lines that name everything to correct in a content file."""
    total = len(reading.problems) + len(reading.failed)
    lines = ["%d problem%s in %s; nothing was printed. Correct them all and run it again." % (total, "" if total == 1 else "s", source)]
    if any("the class “" in text for _, text in reading.problems):
        lines.append("Classes allowed: %s" % " ".join(sorted(content_classes())))
    return lines + ["line %d: %s" % problem for problem in reading.problems] + [
        "%s: %s, %s; allowed: %s" % (finding.place, finding.check, finding.found, finding.allowed) for finding in reading.failed]


def main(argv=None):
    parser = argparse.ArgumentParser(
        description="Print a content file as a PDF with an installed browser, and deliver it only when every check passes.",
        epilog="Exit codes: 0 delivered, 2 usage or content that is not allowed, 3 no browser, 4 the browser failed or a "
               "file could not be written, 5 a check failed.")
    parser.add_argument("content", help="the content file, as references/print-documents.md describes it")
    parser.add_argument("--out", help="the PDF to write, or the folder to write it in (default: beside the content file)")
    parser.add_argument("--paper", choices=sorted(engine.PAPERS), help="paper size; replaces the paper key of the file")
    parser.add_argument("--source", nargs="+", action="append", default=[], metavar="FILE",
                        help="text files the document comes from; lists their figures, codes and dates that it leaves out")
    parser.add_argument("--forbid", nargs="+", action="append", default=[], metavar="TERM",
                        help="words that must not be in the document; messages name them by number and never repeat them")
    parser.add_argument("--browser", help="browser executable or command to use; skips the search")
    args = parser.parse_args(argv)
    engine.clean_up_when_stopped()
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(errors="backslashreplace")

    source = Path(args.content)
    pdf = Path(args.out) if args.out else source.with_suffix(".pdf")
    if args.out and pdf.is_dir():
        pdf = pdf / (source.stem + ".pdf")
    if pdf.suffix.lower() != ".pdf":
        say("--out %s is neither a .pdf file nor a folder that exists." % pdf)
        return 2
    if pdf.resolve() == source.resolve():
        say("%s is the content file; name another PDF with --out." % pdf)
        return 2
    forbidden = [term for terms in args.forbid for term in terms]
    if not all(term.strip() for term in forbidden):
        say("--forbid has an empty term.")
        return 2
    private_terms[:] = [("--forbid, item %d" % at, term) for at, term in enumerate(forbidden, 1)]
    try:
        raw = source.read_bytes().decode("utf-8-sig").replace("\r\n", "\n")
    except (OSError, UnicodeDecodeError) as error:
        say("cannot read %s: %s" % (source, getattr(error, "strerror", None) or "it is not UTF-8 text"))
        return 2
    # Before any message or source: none may repeat a private term of the profile.
    brand, brand_error = read_brand(raw)
    if brand_error and brand_error.private_terms is None:
        problems = [(read_keys(raw)[1]["brand"], text) for text in str(brand_error).splitlines()]
        say(*refusal(Reading(None, problems, []), source), "The content was not checked: a message could repeat a private term that this profile holds.")
        return 2
    private_terms.extend(("privateTerms, item %d" % at, term) for at, term in enumerate((brand or brand_error).private_terms if brand or brand_error else [], 1))
    try:
        facts = text_checks.read_sources([path for paths in args.source for path in paths], private_terms) if args.source else []
    except text_checks.SourceError as error:
        say(str(error))
        return 2
    reading = read_document(raw, source.parent, brand, brand_error)
    if reading.problems:
        say(*refusal(reading, source))
        return 2
    document = reading.document
    sources = source_text(facts, text_checks.left_out(passages(document), facts)) if args.source else ""
    failed = file_name_findings(source, pdf) + reading.failed
    if failed:
        return refuse(["%s: %s; nothing was printed." % (source, counted(failed))], failed, sources)
    paper = args.paper or document.keys.get("paper", "letter")
    goal = int(document.keys["pages"]) if "pages" in document.keys else None
    render, starts = renderer(document, paper)

    # Its own name: the page never replaces the content file.
    fallback = source.with_name(source.stem + ".print.html")

    def leave_page(reason, code):
        engine.put(render([0], {}).encode("utf-8"), fallback)
        say("%s. No PDF was written." % reason,
            "The printable page is at %s: open it in any browser and print it to PDF (Cmd+P or Ctrl+P, then Save as PDF)." % named(fallback),
            "It was not measured: check its pages%s%s." % (
                ", %d allowed" % goal if goal else "", ", and the page numbers that read “?”" if document.targets else ""),
            *(["%s is from an earlier run." % named(pdf)] if pdf.exists() else []))
        return code

    work = Path(tempfile.mkdtemp(prefix="print-report-"))
    rejected = False
    try:
        browser = engine.find_browser(args.browser)
        if browser is None:
            return leave_page("the browser given with --browser was not found: %s" % args.browser if args.browser
                              else "no Chromium-family browser found (Chrome, Edge, Chromium or Brave)", 3)
        made = work / (source.stem + ".pdf")
        try:
            printed = engine.print_fitted(browser, render, source.stem, made, lowest_levels(goal), starts, document.targets, goal)
            measures = engine.measure(browser, lambda script: render(printed.levels, printed.numbers, script), source.stem, len(printed.pdf.sizes))
        except engine.PrintError as error:
            return leave_page("%s. Run it again, since a loaded computer can stop the browser too soon" % error, 4)
        failed = measured_findings(document, measures) + pdf_findings(document, printed, goal)
        if printed.pdf.scale < .995 and not any("past the page margin" in finding.check for finding in failed):  # one of those is its cause
            failed.append(Finding(SCALE, "the PDF", "every page prints at %d %% because something passes the page" % (100 * printed.pdf.scale), "100 %"))
        if failed:
            rejected = True
            return refuse(["%s was not delivered: %s." % (named(pdf), counted(failed)), "The rejected PDF is at %s" % made], failed, sources)
        try:
            engine.put(made.read_bytes(), pdf)
        except OSError as error:
            return leave_page("cannot write %s: %s" % (named(pdf), error.strerror or error), 4)
        count = len(printed.pdf.sizes)
        lines = ["%s · %d page%s · %s · %s" % (named(pdf), count, "" if count == 1 else "s", paper, spacing(printed))]
        if printed.pdf.browser is not None and printed.pdf.browser < FOOTER_SINCE:
            lines.append("Warning: this browser is version %d and prints no footer; %d or later does." % (printed.pdf.browser, FOOTER_SINCE))
        print(engine.capped([masked(line) for line in lines], "print-report"))
        if sources:
            print(sources)
        return 0
    except OSError as error:
        say("cannot write %s: %s" % (error.filename or fallback, error.strerror or error))
        return 4
    finally:
        if not rejected:
            shutil.rmtree(str(work), ignore_errors=True)


def counted(findings):
    checks = len({finding.check for finding in findings})
    return "%d finding%s in %d check%s" % (len(findings), "" if len(findings) == 1 else "s", checks, "" if checks == 1 else "s")


if __name__ == "__main__":
    sys.exit(main())
