"""Compare the two PDFs of a requirement document with its text, and give that text to the checks of text_checks.py.

Standard library only; it reads the markup of prd_layout.py, before a browser prints it, and prints nothing.
"""

import bisect
import html
import importlib.util
import re
import sys
from pathlib import Path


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


layouts = sibling("prd_layout")
reader, text_checks = layouts.reader, layouts.report.text_checks
Passage = text_checks.Passage


# What the two pages leave out.

WORD = re.compile(r"[^\W_]+")
# Where the layout may take a text apart: codes, sentences, cells, and the bold start of an item.
CUTS = re.compile(r"\bR[0-9]+\b|\*\*|[:;|()·,]|[.?!…](?=\W|$)|\n[ \t]*(?:[-*+]|[0-9]{1,9}[.)])\s")
# The language of a block of code, which is no text of the document.
LANGUAGE = re.compile(r"(?m)^([ \t>]*(?:(?:[-*+]|[0-9]{1,9}[.)])[ \t]+)?(?:`{3,}|~{3,}))[^`\n]+$")
# Words the layout writes in its own way: the labels of the format, the joints of a range and an empty verdict.
OWN_WORDS = set("a|al|hasta|to|through|thru|and|y|e|v|source|fuente|verdict|veredicto|rules|rule|reglas|regla|answers|answer|"
                "answered by|responde|responden|holds back|hold back|blocks|detiene|detienen|bloquea|bloquean|"
                "not checked|sin revisar".split("|")) | set(reader.META)


def words(text):
    return " ".join(WORD.findall(text.lower()))


def is_heading_of_format(block):
    """A heading the layout replaces with its own label, or takes apart into the margin of a rule."""
    if block.kind == "text":
        return bool(reader.TERMS.match(block.text))
    level, title = reader.heading_of(block)
    names = {name for _, group in reader.prd_format.EXPECTED_SECTIONS for name in group}
    return bool(level == 2 and reader.normalized(title) in names or reader.rule_heading(block) or reader.TERMS.match(title))


def not_printed(prd, layout, booklets):
    """The blocks of the document with a text that stands in neither page."""
    shown = " %s " % words(html.unescape(re.sub(r"<[^>]*>|\x02[^\x03]*\x03", " ", " ".join(part.markup for book in booklets for part in book.parts))))
    left = []
    for block in prd.pieces:
        if block in prd.empty or block.kind in ("heading", "text") and is_heading_of_format(block):
            continue
        text = "\n" + re.sub(r"\]\((?:https?://|mailto:)[^)\s]*\)", "] ", layouts.drop_unsafe_links(LANGUAGE.sub(r"\1", block.text)), flags=re.I)
        for piece in CUTS.split(text):
            ways = {words(piece), words(layout.dated(piece)), words(layout.dated(piece, "longDate"))}
            if words(piece) not in OWN_WORDS and words(piece) and not any(" %s " % way in shown for way in ways):
                left.append(block)
                break
    return left


# The text the reader of the PDFs gets, piece by piece.

TOKEN = re.compile(r"<(/?)([a-z0-9]+)([^>]*)>")
WITHIN_A_WORD = {"a", "code", "em", "strong"}  # what Markdown puts inside a text; any other element starts a piece of its own
VOID = {"br", "hr", "img"}
LINE, ADDRESS = re.compile(r'data-line="([0-9]+)"'), re.compile(r'href="([^#"][^"]*)"')
HEADING = re.compile(r"(?s)<h[1-4]([^>]*)>(.*?)</h[1-4]>")


def pieces(markup):
    """Of each piece of a markup with lines: its line, 0 when it has none, its text, and whether it is prose, which an address
    and a list of codes that the layout writes are not."""
    within, text, at = [(0, True)], "", 0  # the line of each open element, and whether its text is prose
    for token in TOKEN.finditer(markup):
        line, is_prose = within[-1]
        text += markup[at:token.start()]
        at = token.end()
        closes, tag, attributes = token.groups()
        address = ADDRESS.search(attributes)
        if address:
            yield line, html.unescape(address.group(1)), False
        if tag in WITHIN_A_WORD:
            continue
        if text.strip():
            yield line, " ".join(html.unescape(text).split()), is_prose
        text = ""
        if closes:
            within.pop()
        elif tag not in VOID:
            own = LINE.search(attributes)
            within.append((int(own.group(1)) if own else line, is_prose and 'class="codes"' not in attributes))


def places(prd):
    """The function that names the place of a line: its rule, or the title it stands under."""
    heads = [block for block in prd.pieces if block.kind == "heading"]
    starts = [block.line for block in heads]

    def place(line):
        at = bisect.bisect_right(starts, line) - 1
        if at < 0:
            return "before the first title"
        rule = reader.rule_heading(heads[at])
        return rule[0] if rule else "“%s”" % layouts.plain(reader.heading_of(heads[at])[1])
    return place


def passages(prd, layout, booklets, stem, themes, linked):
    """Every text of the two PDFs, once in each place. `themes` and `linked` are those of their files, or nothing without one."""
    found = [Passage(0, "the name of the file", stem, False)]
    if layout.brand:
        found.append(Passage(0, "the name of the brand", layout.brand.name, False))
    for at, theme in enumerate(themes, 1):
        found.append(Passage(0, "the themes file, theme %d" % at, theme.name, False))
        found += [Passage(0, "the themes file, theme %d, section %d" % (at, spot), section.name, False)
                  for spot, section in enumerate(theme.sections, 1)]
    found += [Passage(0, "the links file, the source of the %s" % kind, one.source, False)
              for kind, one in (("tickets", linked.tickets), ("designs", linked.designs)) if one] if linked else []
    place, title = places(prd), prd.lines["title"]
    for booklet in booklets:
        found.append(Passage(title, place(title) if title else "the title", booklet.title, False))  # of the file and of the foot of its pages
        for part in booklet.parts:
            for line, text, is_block in pieces(layout.resolve(part.markup, with_lines=True)):
                found.append(Passage(line, place(line) if line else "the pages of “%s”" % part.name, text, is_block))
    return list(dict.fromkeys(found))


def text_findings(found, terms):
    """What text_checks finds in the passages, once: a text without a line of its own often repeats one that has it."""
    findings = list(dict.fromkeys(text_checks.check_text(found, terms)))
    is_named = lambda finding: not finding.place.startswith("the pages of ")
    named = {(finding.check, finding.found) for finding in findings if is_named(finding)}
    return [finding for finding in findings if is_named(finding) or (finding.check, finding.found) not in named]


def headings(layout, booklet, numbers):
    """The place and the text of each heading of a PDF, in the order of its bookmarks."""
    found = []
    for part in booklet.parts:
        for attributes, inner in HEADING.findall(layout.resolve(part.markup, numbers, with_lines=True)):
            line = LINE.search(attributes)
            found.append(("%s“%s”" % ("line %s, " % line.group(1) if line else "", part.name),
                          " ".join(html.unescape(re.sub(r"<[^>]*>", "", inner)).split())))
    return [heading for heading in found if heading[1]]
