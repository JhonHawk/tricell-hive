#!/usr/bin/env python3
"""Print a requirement document in PRD format, written in Markdown, as two PDFs.

    print_prd.py <prd.md> [--themes FILE] [--brand NAME] [--out FOLDER] [--paper letter|a4]
                 [--forbid TERM…] [--browser PATH]

It writes <name>.pdf, with the live rules by theme, and <name>-annexes.pdf, with the cancelled rules, where
each rule comes from, the version history and every text the format does not name. The themes come from
<name>.themes.json, beside the Markdown, unless --themes names another file. Standard library only; installs
nothing.

prd_reader.py turns the Markdown into data, prd_layout.py and prd_annexes.py the data into markup, and this file prints it. The
Markdown is untrusted: every character of it is escaped, and the page carries a content policy that forbids
scripts and network loads. Before printing, each text of the Markdown is looked for in the two pages, and one
that is in neither goes whole to the last annex.

Exit codes: 0 both PDFs written · 2 usage, unreadable file, or themes or brand that cannot be used · 3 no
browser found · 4 the browser failed or a file could not be written · 5 a check failed. After 3 and 4 the
printable pages are left beside the Markdown, as <name>.print.html and <name>-annexes.print.html. Except
after 0, PDFs that were already at the destination stay as they were.
"""

import argparse
import html
import importlib.util
import os
import re
import shutil
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from typing import Dict, List, NamedTuple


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


layouts, brands = sibling("prd_layout"), sibling("brand_profile")
reader, engine, coverage = layouts.reader, layouts.engine, layouts.reader.coverage

LEAST_USED = 0.25  # of the height of its last page, for a part that takes more than one
MARGINS = (15 * 72 / 25.4, 16 * 72 / 25.4)  # points above and below the text, as in base.css
MOST_PASSES = 4  # to settle the page numbers


# What the two pages leave out.

WORD = re.compile(r"[^\W_]+")
# Where the layout may take a text apart: codes, sentences, cells, and the bold start of an item.
CUTS = re.compile(r"\bR[0-9]+\b|\*\*|[:;|()·,]|[.?!…](?=\W|$)|\n\s*(?:[-*+]|[0-9]{1,9}[.)])\s")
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
        if block.kind in ("heading", "text") and is_heading_of_format(block):
            continue
        text = "\n" + re.sub(r"\]\((?:https?://|mailto:)[^)\s]*\)", "] ", layouts.drop_unsafe_links(block.text), flags=re.I)
        for piece in CUTS.split(text):
            ways = {words(piece), words(layout.dated(piece)), words(layout.dated(piece, "longDate"))}
            if words(piece) not in OWN_WORDS and words(piece) and not any(" %s " % way in shown for way in ways):
                left.append(block)
                break
    return left


# Findings: the one place that decides whether the document is delivered.

class Finding(NamedTuple):
    """What a check found. Every field is printed as it is, so none holds a private term."""
    check: str
    place: str
    found: str
    allowed: str


PRIVATE_TERM = "private term"
PAGE_NUMBER = "page number"
STOPPING = {PRIVATE_TERM, PAGE_NUMBER}  # any other finding depends on the owner's text and is only reported


def private_terms(prd, stem, terms):
    """The places of the document that hold a term nobody may read. `terms` are pairs of a printable name and the term."""
    passages = [("line %d" % block.line, block.text) for block in prd.pieces] + [("the name of the file", stem)]
    for name, term in terms:
        letters = r"\s+".join(map(re.escape, term.split()))
        pattern = re.compile(r"(?i)(?<!\w)%s(?!\w)" % letters)
        for place, text in passages:
            if pattern.search(text):
                yield Finding(PRIVATE_TERM, place, name, "none")


def refusal(findings):
    """The lines of the findings that stop the delivery."""
    return ["%s: %s: %s; allowed: %s" % (one.place, one.check, one.found, one.allowed) for one in findings if one.check in STOPPING]


# Printing.

class Room(NamedTuple):
    """What a part takes at one spacing level."""
    pages: int
    used: float  # the share of the height of its last page
    fits: bool = True  # whether what should end on its first page does


def choose_levels(table: Dict[str, List[Room]]):
    """The spacing level of each part from what it takes at each level, and the parts no level helps.

    A part goes up while it takes more than one page and its last one is nearly empty, or while what should
    end on its first page does not. When no level does both, filling the last page is enough.
    """
    levels, unhelped = {}, []
    for key, taken in table.items():
        full = [level for level, room in enumerate(taken) if room.pages == 1 or room.used >= LEAST_USED]
        levels[key] = next((level for level in full if taken[level].fits), full[0] if full else 0)
        if not full or not taken[levels[key]].fits:
            unhelped.append(key)
    return levels, unhelped


def rooms(booklet, pdf):
    """What each part takes in a printed PDF."""
    found = {}
    for part in booklet.parts:
        if part.key in pdf.targets and "end-" + part.key in pdf.targets:
            (first, _), (last, bottom) = pdf.targets[part.key], pdf.targets["end-" + part.key]
            top = pdf.sizes[last - 1][1] - MARGINS[0]
            fits = not part.first_page or part.first_page in pdf.targets and pdf.targets[part.first_page][0] == first
            found[part.key] = Room(last - first + 1, (top - bottom) / (top - MARGINS[1]), fits)
    return found


class Printed(NamedTuple):
    pages: int
    numbers: Dict[str, int]
    levels: Dict[str, int]
    unhelped: List[str]
    unresolved: List[str]


def print_booklet(browser, booklet, stem, pdf):
    """Print one PDF with the spacing each part needs. Raise PrintError when the browser fails.

    A part starts on a page of its own, so what it takes at a level does not depend on the others: one print
    per level tells the level of every part.
    """
    turned = []

    def once(path, levels, numbers):
        error = engine.print_pdf(browser, booklet.page(levels, numbers, turned), stem, path, (engine.OUTLINE,))
        if error:
            raise engine.PrintError(error)
        read = engine.read_pdf(path)
        return read, {name: read.targets[name][0] for name in booklet.targets if name in read.targets}

    read, numbers = once(pdf, {}, {})
    turned += [name for name in booklet.turns if name in read.targets and read.targets[name][1] < read.sizes[0][1] / 2]
    read, found = once(pdf, {}, numbers)
    table = {key: [room] for key, room in rooms(booklet, read).items()}
    if choose_levels(table)[1]:
        with ThreadPoolExecutor(engine.TIGHTEST) as pool:
            tried = list(pool.map(lambda level: once(pdf.with_name("%s-%d.pdf" % (pdf.stem, level)), {key: level for key in table}, found)[0],
                                  range(1, engine.TIGHTEST + 1)))
        for one in tried:
            for key, room in rooms(booklet, one).items():
                table.setdefault(key, []).append(room)
    levels, unhelped = choose_levels(table)
    settled = found == numbers and not any(levels.values())
    for _ in range(MOST_PASSES):
        if settled:
            break
        numbers = found
        read, found = once(pdf, levels, numbers)
        settled = found == numbers
    return Printed(len(read.sizes), numbers, levels, unhelped,
                   [name for name in booklet.targets if name not in found] + ([] if settled else ["(they kept moving)"]))


def deliver_all(pairs):
    """Put every finished PDF at its place, or none: the ones already there come back when a later one fails."""
    done = []
    try:
        for made, pdf in pairs:
            pdf.parent.mkdir(parents=True, exist_ok=True)
            before = made.with_name(made.name + ".before")
            if pdf.exists():
                shutil.copyfile(str(pdf), str(before))
            engine.deliver(made, pdf)
            done.append((before, pdf))
    except OSError:
        for before, pdf in done:
            if before.exists():
                engine.deliver(before, pdf)
            else:
                pdf.unlink()
        raise


# The command.

def say(lines, stream):
    print(engine.capped(lines, "print-prd"), file=stream)


def fail(*lines):
    say(["print_prd: " + lines[0]] + list(lines[1:]), sys.stderr)


def read_text(path):
    try:
        return path.read_bytes().decode("utf-8-sig")
    except (OSError, UnicodeDecodeError) as error:
        raise ValueError("cannot read %s: %s" % (path, getattr(error, "strerror", None) or "it is not UTF-8 text")) from error


def summary(prd, layout, loose, unplaced, booklets, results, pdfs, paper):
    """What the run did: a line per PDF, then only what the reader of the output must know."""
    lines = []
    for booklet, result, pdf in zip(booklets, results, pdfs):
        names = {part.key: part.name for part in booklet.parts}
        first_pages = {part.key for part in booklet.parts if part.first_page}
        lines.append("%s · %d page%s · %s" % (pdf, result.pages, "" if result.pages == 1 else "s", paper))
        tight = ["%s %d" % (names[key], level) for key, level in result.levels.items() if level]
        if tight:
            lines.append("  tighter spacing, 1 to %d: %s" % (engine.TIGHTEST, "; ".join(tight)))
        if first_pages & set(result.unhelped):
            lines.append("  what is left to decide goes past the first page at any spacing")
        nearly_empty = [names[key] for key in result.unhelped if key not in first_pages]
        if nearly_empty:
            lines.append("  the last page stays nearly empty at any spacing: %s" % "; ".join(nearly_empty))
    lines.append("%d rules: %d live and %d cancelled" % (len(prd.rules), len(layout.live), len(layout.cancelled)))
    repeated = sorted({rule.code for rule in prd.rules if rule.key != rule.code})
    if repeated:
        lines.append("codes the document repeats: %s" % ", ".join(repeated))
    if loose:
        lines.append("%d live rule%s in no theme, in the last chapter: %s" % (
            len(loose), "" if len(loose) == 1 else "s", layouts.runs([rule.number for rule in loose], "to")))
    if unplaced:
        lines.append("%d text%s without a place in the format, whole in the last annex:" % (len(unplaced), "" if len(unplaced) == 1 else "s"))
        lines += ["  line %d: %s" % (block.line, layouts.report.shown(block.text)) for block in unplaced]
    return lines


def main(argv=None):
    parser = argparse.ArgumentParser(description="Print a requirement document in PRD format as two PDFs with an installed browser.")
    parser.add_argument("markdown", help="the requirement document, in Markdown")
    parser.add_argument("--themes", help="the JSON file that groups the rules (default: <name>.themes.json beside the Markdown, when it exists)")
    parser.add_argument("--brand", help="the name of a brand profile")
    parser.add_argument("--out", help="the folder to write both PDFs in (default: beside the Markdown)")
    parser.add_argument("--paper", choices=sorted(engine.PAPERS), default="letter", help="paper size (default: letter)")
    parser.add_argument("--forbid", action="append", default=[], metavar="TERM", help="a term that stops the delivery when the document holds it; repeat it for more")
    parser.add_argument("--browser", help="browser executable or command to use; skips the search")
    args = parser.parse_args(argv)
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(errors="backslashreplace")

    source = Path(args.markdown)
    folder = Path(args.out) if args.out else source.parent
    beside = source.with_name(source.stem + ".themes.json")
    themes_file = Path(args.themes) if args.themes else beside if beside.exists() else None
    if folder.exists() and not folder.is_dir():
        fail("--out %s is not a folder." % folder)
        return 2
    try:
        prd = reader.read_prd(read_text(source), source.stem)
        themes, loose = (reader.read_themes(read_text(themes_file), str(themes_file), prd.rules) if themes_file
                         else (reader.headed_themes(prd), []))
        brand = brands.read_profile(args.brand) if args.brand is not None else None
    except (ValueError, reader.ThemesError, brands.ProfileError) as error:
        fail(*str(error).split("\n"))
        return 2

    pdfs = [folder / (source.stem + ending) for ending in (".pdf", "-annexes.pdf")]
    layout = layouts.Layout(prd, themes, loose, brand, [pdf.name for pdf in pdfs], args.paper)
    terms = [("--forbid, item %d" % at, term) for at, term in enumerate(args.forbid, 1) if term.strip()]
    terms += [("privateTerms, item %d" % at, term) for at, term in enumerate(brand.private_terms if brand else [], 1)]
    stopped = refusal(private_terms(prd, source.stem, terms))
    if stopped:
        fail("nothing was printed.", *stopped)
        return 5

    annexes, listed = layout.annexes(prd.unplaced)
    missing = [block for block in not_printed(prd, layout, (layout.main([]), annexes)) if block not in prd.unplaced]
    unplaced = sorted(prd.unplaced + missing)
    if missing:
        annexes, listed = layout.annexes(unplaced)
    main_with = lambda numbers: layout.main([(name, str(numbers.get(key, "?"))) for name, key in listed])

    fallbacks = [source.with_name(source.stem + ending) for ending in (".print.html", "-annexes.print.html")]

    def leave_pages(reason, code):
        for path, booklet in zip(fallbacks, (main_with({}), annexes)):
            path.write_text(booklet.page({}, {}), encoding="utf-8")
        old = [str(pdf) for pdf in pdfs if pdf.exists()]
        fail("%s. No PDF was written." % reason,
             "The printable pages are at %s and %s: open each one in any browser and print it to PDF (Cmd+P or Ctrl+P, then Save as PDF)." % tuple(fallbacks),
             "They were not measured, and their page numbers read “?”.",
             *(["From an earlier run: %s." % " and ".join(old)] if old else []))
        return code

    work = Path(tempfile.mkdtemp(prefix="print-prd-"))
    rejected = False
    try:
        browser = engine.find_browser(args.browser)
        if browser is None:
            return leave_pages("the browser given with --browser was not found: %s" % args.browser if args.browser
                               else "no Chromium-family browser found (Chrome, Edge, Chromium or Brave)", 3)
        made = [work / pdf.name for pdf in pdfs]
        try:
            second = print_booklet(browser, annexes, made[1].stem, made[1])
            book = main_with(second.numbers)
            first = print_booklet(browser, book, made[0].stem, made[0])
        except engine.PrintError as error:
            return leave_pages(str(error), 4)
        stopped = refusal(Finding(PAGE_NUMBER, pdf.name, "the page of “%s” cannot be read from the PDF" % name, "every one resolved")
                          for pdf, result in zip(pdfs, (first, second)) for name in result.unresolved)
        if stopped:
            rejected = True
            fail("nothing was delivered.", *stopped + ["The rejected PDFs are in %s." % work])
            return 5
        try:
            deliver_all([(path, pdf.resolve()) for path, pdf in zip(made, pdfs)])
        except OSError as error:
            return leave_pages("cannot write %s: %s" % (error.filename or folder, error.strerror or error), 4)
        say(summary(prd, layout, loose, unplaced, (book, annexes), (first, second), pdfs, args.paper), sys.stdout)
        return 0
    except OSError as error:
        fail("cannot write %s: %s" % (error.filename or fallbacks[0], error.strerror or error))
        return 4
    finally:
        if not rejected:
            shutil.rmtree(str(work), ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
