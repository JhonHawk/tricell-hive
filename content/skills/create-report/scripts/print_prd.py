#!/usr/bin/env python3
"""Print a requirement document in PRD format, written in Markdown, as two PDFs.

    print_prd.py <prd.md> [--themes FILE] [--links FILE] [--brand NAME] [--out FOLDER]
                 [--paper letter|a4] [--forbid TERM…] [--browser PATH]

It writes <name>.pdf, with the live rules by theme, and <name>-annexes.pdf, with the cancelled rules, where
each rule comes from, the version history and every text the format does not name. The themes come from
<name>.themes.json, beside the Markdown, unless --themes names another file. With --links, the JSON file of the
tickets and designs that cite the rules, <name>.pdf gains a page that counts what each area lacks, and the
annexes the codes behind each count. Standard library only; installs nothing.

prd_reader.py turns the Markdown into data and prd_links.py the links; prd_layout.py, prd_annexes.py and
prd_crossing.py turn the data into markup, and this file prints it. The Markdown and the texts of the links are
untrusted: every character of them is escaped, and the page carries a content policy that forbids scripts and
network loads.

prd_checks.py looks for each text of the Markdown in the two pages, and one that is in neither goes whole to the
last annex. A private term, a path of this machine or a character that hides or turns text stops the run before the
browser opens. Then both pages are measured in the browser (page_checks.mjs) and the PDFs are read: typefaces,
bookmarks and page numbers; any of these findings stops the delivery. Long blocks, spaces left to fill and
characters without a typeface belong to the owner of the document: they print, and are only listed.

Exit codes: 0 both PDFs written · 2 usage, unreadable file, or themes, links or brand that cannot be used · 3 no
browser found · 4 the browser failed, while printing or measuring, or a file could not be written · 5 a check
failed. After 3 and 4 the printable pages are left beside the Markdown, as <name>.print.html and
<name>-annexes.print.html. After 5, PDFs that were printed stay in the temporary folder the message names. Except
after 0, PDFs that were already at the destination stay as they were.
"""

import argparse
import importlib.util
import os
import shutil
import sys
import tempfile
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


checks, brands = sibling("prd_checks"), sibling("brand_profile")
layouts, reader, text_checks = checks.layouts, checks.reader, checks.text_checks
links = layouts.links
report, engine = layouts.report, layouts.engine

LEAST_USED = 0.25  # of the height of its last page, for a part that takes more than one
MARGINS = (15 * 72 / 25.4, 16 * 72 / 25.4)  # points above and below the text, as in base.css
MOST_PASSES = 4  # to settle the page numbers
# Any other finding of the text depends on its owner and is only listed.
STOPPING = {text_checks.PRIVATE_TERM, text_checks.LOCAL_PATH, text_checks.HIDDEN}
PAST_FIRST_PAGE = {"cover": "what is left to decide goes past the first page", "crossing": "what each area lacks takes more than one page"}
LISTED_LIMIT = 2500  # bytes of the default output for what is only listed
SIZE_LIMIT = 2000000  # bytes of the document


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
    pdf: engine.Pdf
    numbers: Dict[str, int]
    levels: Dict[str, int]
    turned: List[str]  # the ids of `turns` that end their page
    unhelped: List[str]
    unresolved: List[str]


def print_booklet(browser, booklet, stem, pdf):
    """Print one PDF with the spacing each part needs. Raise PrintError when the browser fails.

    A part starts on a page of its own, so what it takes at a level does not depend on the others: one print
    per level tells the level of every part.
    """
    turned = []

    def once(levels, numbers):
        error = engine.print_pdf(browser, booklet.page(levels, numbers, turned), stem, pdf, (engine.OUTLINE,))
        if error:
            raise engine.PrintError(error)
        read = engine.read_pdf(pdf)
        return read, {name: read.targets[name][0] for name in booklet.targets if name in read.targets}

    read, numbers = once({}, {})
    turned += [name for name in booklet.turns if name in read.targets and read.targets[name][1] < read.sizes[0][1] / 2]
    read, found = once({}, numbers)
    table = {key: [room] for key, room in rooms(booklet, read).items()}
    printed = {}  # the spacing of the PDF that is in place
    for level in range(1, engine.TIGHTEST + 1):
        if not choose_levels(table)[1]:
            break
        printed = {key: level for key in table}
        for key, room in rooms(booklet, once(printed, found)[0]).items():
            table.setdefault(key, []).append(room)
    levels, unhelped = choose_levels(table)
    settled = found == numbers and not printed
    for _ in range(MOST_PASSES):
        if settled:
            break
        numbers = found
        read, found = once(levels, numbers)
        settled = found == numbers
    return Printed(read, numbers, levels, turned, unhelped,
                   [name for name in booklet.targets if name not in found or found[name] != numbers.get(name)])


def rejections(layout, booklet, printed, measures, name):
    """What the measured page and the PDF show; any of it stops the delivery."""
    pages = [("%s, the page of “%s”" % (name, target), target) for target in booklet.targets]
    return engine.measured_findings(measures, report.shown, report.element_name, printed.pdf.scale) + engine.printed_findings(
        printed.pdf, checks.headings(layout, booklet, printed.numbers), pages, printed.unresolved, report.shown, True)


def deliver_all(pairs):
    """Put every finished PDF at its place, or none: what was already there comes back when a later one fails or the run is stopped.

    A link at a destination is replaced, and comes back as the link it was.
    """
    done = []
    try:
        for made, pdf in pairs:
            before = made.with_name(made.name + ".before")
            if os.path.lexists(str(pdf)):
                shutil.copy2(str(pdf), str(before), follow_symlinks=False)
            engine.put(made.read_bytes(), pdf)
            done.append((before, pdf))
    except BaseException:
        for before, pdf in done:
            pdf.unlink()
            if os.path.lexists(str(before)):
                shutil.copy2(str(before), str(pdf), follow_symlinks=False)
        raise


# The command.

def fail(*lines):
    print(engine.capped(report.masked("\n".join(("print_prd: " + lines[0],) + lines[1:])).split("\n"), "print-prd"), file=sys.stderr)


def refuse(head, findings):
    print(engine.findings_text(["print_prd: " + head[0]] + head[1:], findings, "print-prd"), file=sys.stderr)
    return 5


def read_text(path, limit=None):
    """The text of a file of the user, of `limit` bytes or fewer. Raise ValueError."""
    try:
        with path.open("rb") as file:
            content = file.read(-1 if limit is None else limit + 1)
        if limit is not None and len(content) > limit:
            raise ValueError("cannot read %s: it has more than %d bytes" % (path, limit))
        return content.decode("utf-8-sig")
    except (OSError, UnicodeDecodeError) as error:
        raise ValueError("cannot read %s: %s" % (path, getattr(error, "strerror", None) or "it is not UTF-8 text")) from error


def ignored_links(layout):
    """What the tickets and designs cite and does not count, a line for each one."""
    by_item = {}
    for name, text in layout.links.ignored if layout.links else ():
        by_item.setdefault(name, []).append(text)
    if not by_item:
        return []
    return ["what the links cite and was not counted:"] + ["  %s: %s" % (report.shown(name), "; ".join(report.shown(text, 90) for text in texts))
                                                         for name, texts in by_item.items()]


def summary(prd, layout, loose, cancelled, unplaced, booklets, results, pdfs, paper):
    """What the run did: a line per PDF, then only what the reader of the output must know."""
    lines = []
    for booklet, result, pdf in zip(booklets, results, pdfs):
        names = {part.key: part.name for part in booklet.parts}
        first_pages = {part.key for part in booklet.parts if part.first_page}
        lines.append("%s · %d page%s · %s" % (report.named(pdf), len(result.pdf.sizes), "" if len(result.pdf.sizes) == 1 else "s", paper))
        tight = ["%s %d" % (names[key], level) for key, level in result.levels.items() if level]
        if tight:
            lines.append("  tighter spacing, 1 to %d: %s" % (engine.TIGHTEST, "; ".join(tight)))
        lines += ["  %s at any spacing" % PAST_FIRST_PAGE[key] for key in result.unhelped if key in first_pages]
        nearly_empty = [names[key] for key in result.unhelped if key not in first_pages]
        if nearly_empty:
            lines.append("  the last page stays nearly empty at any spacing: %s" % "; ".join(nearly_empty))
    lines += engine.footer_warning(results[0].pdf)
    lines.append("%d rule%s: %d live and %d cancelled" % (len(prd.rules), "" if len(prd.rules) == 1 else "s", len(layout.live), len(layout.cancelled)))
    repeated = sorted({rule.code for rule in prd.rules if rule.key != rule.code})
    if repeated:
        lines.append("codes the document repeats: %s" % ", ".join(repeated))
    if loose:
        lines.append("%d live rule%s in no theme, in the last chapter: %s" % (
            len(loose), "" if len(loose) == 1 else "s", layouts.runs([rule.number for rule in loose], "to")))
    if cancelled:
        lines.append("cancelled rules that the themes name, only in the annexes: %s" % layouts.runs(cancelled, "to"))
    outside = {named[1] for named in map(reader.rule_heading, prd.pieces) if named} - {rule.number for rule in prd.rules}
    if outside:
        lines.append("outside the requirements, so they are text of the annexes and count as no rule: %s" % layouts.runs(outside, "to"))
    if layout.links and not layout.themes:
        lines.append("the links add no page: the document has no live rule")
    lines += ignored_links(layout)
    if prd.empty:
        lines.append("not printed, for they have nothing under them: %s" % "; ".join(
            "line %d “%s”" % (block.line, report.shown(reader.heading_of(block)[1])) for block in prd.empty))
    if unplaced:
        lines.append("%d text%s without a place in the format, whole in the last annex:" % (len(unplaced), "" if len(unplaced) == 1 else "s"))
        lines += ["  line %d: %s" % (block.line, report.shown(block.text)) for block in unplaced]
    return lines


def owners_text(findings):
    """What the text of the document leaves to its owner, by check; it stops nothing."""
    if not findings:
        return ""
    return engine.findings_text(["The text below is for the owner of the document to settle: %s. It was printed as it is." % report.counted(findings)],
                                findings, "print-prd-text", LISTED_LIMIT)


def main(argv=None):
    parser = argparse.ArgumentParser(description="Print a requirement document in PRD format as two PDFs with an installed browser.")
    parser.add_argument("markdown", help="the requirement document, in Markdown")
    parser.add_argument("--themes", help="the JSON file that groups the rules (default: <name>.themes.json beside the Markdown, when it exists)")
    parser.add_argument("--links", help="the JSON file of the tickets and designs that cite the rules; adds the page of what each area lacks and the annex with its codes")
    parser.add_argument("--brand", help="the name of a brand profile")
    parser.add_argument("--out", help="the folder to write both PDFs in (default: beside the Markdown)")
    parser.add_argument("--paper", choices=sorted(engine.PAPERS), default="letter", help="paper size (default: letter)")
    parser.add_argument("--forbid", nargs="+", action="append", default=[], metavar="TERM",
                        help="words that must not be in the document; messages name them by number and never repeat them")
    parser.add_argument("--browser", help="browser executable or command to use; skips the search")
    args = parser.parse_args(argv)
    engine.clean_up_when_stopped()
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(errors="backslashreplace")

    source = Path(args.markdown)
    folder = Path(args.out) if args.out else source.parent
    beside = source.with_name(source.stem + ".themes.json")
    themes_file = Path(args.themes) if args.themes else beside if beside.exists() else None
    forbidden = [term for terms in args.forbid for term in terms]
    if not all(term.strip() for term in forbidden):
        fail("--forbid has an empty term.")
        return 2
    terms = report.private_terms  # the ones no message repeats
    terms[:] = [("--forbid, item %d" % at, term) for at, term in enumerate(forbidden, 1)]
    if not folder.is_dir() and (folder.exists() or folder.suffix.lower() == ".pdf"):
        fail("--out %s is not a folder, and two PDFs go in it." % folder)
        return 2
    add_private = lambda private: terms.extend(("privateTerms, item %d" % at, term) for at, term in enumerate(private, 1))
    try:
        brand = brands.read_profile(args.brand) if args.brand is not None else None
        add_private(brand.private_terms if brand else [])
        prd = reader.read_prd(read_text(source, SIZE_LIMIT), source.stem)
        themes, loose, cancelled = (reader.read_themes(read_text(themes_file, links.SIZE_LIMIT), str(themes_file), prd.rules, report.shown) if themes_file
                                    else reader.Themes(reader.headed_themes(prd), [], []))
        linked = links.read_links(read_text(Path(args.links), links.SIZE_LIMIT), args.links, prd.rules, themes if themes_file else None,
                                  report.shown) if args.links is not None else None
    except brands.ProfileError as error:
        add_private(error.private_terms or [])
        fail(str(error))
        return 2
    except (ValueError, reader.InputError) as error:
        fail(str(error))
        return 2

    pdfs = [folder / (source.stem + ending) for ending in (".pdf", "-annexes.pdf")]
    layout = layouts.Layout(prd, themes, loose, brand, [pdf.name for pdf in pdfs], args.paper, linked)
    annexes, listed = layout.annexes(prd.unplaced)
    missing = [block for block in checks.not_printed(prd, layout, (layout.main([]), annexes)) if block not in prd.unplaced]
    unplaced = sorted(prd.unplaced + missing)
    if missing:
        annexes, listed = layout.annexes(unplaced)
    main_with = lambda numbers: layout.main([(name, str(numbers.get(key, "?"))) for name, key in listed])
    texts = checks.passages(prd, layout, (main_with({}), annexes), source.stem, themes if themes_file else [], linked)
    text_findings = checks.text_findings(texts, terms)
    stopped = [finding for finding in text_findings if finding.check in STOPPING]
    if stopped:
        return refuse(["nothing was printed: %s." % report.counted(stopped)], stopped)

    fallbacks = [source.with_name(source.stem + ending) for ending in (".print.html", "-annexes.print.html")]

    def leave_pages(reason, code):
        for path, booklet in zip(fallbacks, (main_with({}), annexes)):
            engine.put(booklet.page({}, {}).encode("utf-8"), path)
        old = [str(report.named(pdf)) for pdf in pdfs if pdf.exists()]
        fail("%s. No PDF was written." % reason,
             "The printable pages are at %s and %s: open each one in any browser and print it to PDF (Cmd+P or Ctrl+P, then Save as PDF)." % tuple(map(report.named, fallbacks)),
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
            failed = []
            for booklet, printed, pdf in zip((book, annexes), (first, second), pdfs):
                measures = engine.measure(browser, lambda script: booklet.page(printed.levels, printed.numbers, printed.turned, script), pdf.stem,
                                          len(printed.pdf.sizes))
                failed += rejections(layout, booklet, printed, measures, pdf.name)
        except engine.PrintError as error:
            return leave_pages("%s. Run it again, since a loaded computer can stop the browser too soon" % error, 4)
        listed_only = [finding for finding in text_findings if finding.check not in STOPPING]
        if any(finding.check == text_checks.NO_FONT for finding in listed_only):  # the browser takes them from another typeface
            listed_only += [finding for finding in failed if finding.check == engine.TYPEFACE]
            failed = [finding for finding in failed if finding.check != engine.TYPEFACE]
        if failed:
            rejected = True
            return refuse(["nothing was delivered: %s." % report.counted(failed), "The rejected PDFs are %s and %s" % tuple(made)], failed)
        try:
            deliver_all(list(zip(made, pdfs)))
        except OSError as error:
            return leave_pages("cannot write %s: %s" % (error.filename or folder, error.strerror or error), 4)
        note = owners_text(listed_only)
        old = [str(report.named(path)) for path in fallbacks if path.exists()]
        print(engine.capped(summary(prd, layout, loose, cancelled, unplaced, (book, annexes), (first, second), pdfs, args.paper) + (
            ["still there from an earlier run: %s" % " and ".join(old)] if old else []), "print-prd",
                            engine.OUTPUT_LIMIT - (engine.text_size([note]) if note else 0)))
        if note:
            print(note)
        return 0
    except OSError as error:
        fail("cannot write %s: %s" % (error.filename or fallbacks[0], error.strerror or error))
        return 4
    finally:
        if not rejected:
            shutil.rmtree(str(work), ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
