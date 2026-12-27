#!/usr/bin/env python3
"""Render a PRD Markdown file to PDF with a browser already installed.

    render_pdf.py <prd.md> [--out FILE.pdf] [--browser PATH]

Converts the Markdown subset the PRD format uses (headings, paragraphs,
lists, tables, block quotes, code, emphasis, links) to a printable A4 page
and prints it with a Chromium-family browser in headless mode. Standard
library only; installs nothing.

The Markdown is untrusted text: it may come from a document someone else
wrote. Every character of it is HTML-escaped, so markup it carries shows as
text; the page emits no image or other remote resource and carries a content
policy that forbids scripts and network loads; the browser runs with a
temporary profile that is removed afterwards, with component updates off and
every request it makes on its own sent to a closed local port, so it reaches
no remote host unless a managed browser policy sets its proxy.

Exit codes: 0 PDF written (its path on stdout) · 2 usage or unreadable
input · 3 no browser found (the printable page is left beside the Markdown
file, as <name>.print.html) · 4 the browser failed (same page left) or a
file could not be written.
"""

import argparse
import html
import importlib.util
import re
import sys
from pathlib import Path


def shared_module(name):
    """Load a module of create-report by path: `python3 -I` puts no script folder on the import path."""
    source = Path(__file__).resolve().parents[2] / "create-report" / "scripts" / (name + ".py")
    spec = importlib.util.spec_from_file_location("hive_" + name, str(source))
    module = importlib.util.module_from_spec(spec)
    previous = sys.dont_write_bytecode
    try:
        sys.dont_write_bytecode = True  # an installed skill folder gains no __pycache__
        spec.loader.exec_module(module)
    finally:
        sys.dont_write_bytecode = previous
    return module


convert = shared_module("markdown_subset").convert
print_engine = shared_module("print_engine")
find_browser, print_pdf = print_engine.find_browser, print_engine.print_pdf

STYLE = """
@page { size: A4; margin: 18mm 16mm; }
html { font: 10.5pt/1.5 -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif; color: #111; }
body { margin: 0 auto; max-width: 178mm; }
h1 { font-size: 20pt; margin: 0 0 6mm; }
h2 { font-size: 14pt; margin: 8mm 0 3mm; border-bottom: 0.3mm solid #999; padding-bottom: 1mm; }
h3 { font-size: 12pt; margin: 6mm 0 2mm; }
h4, h5, h6 { font-size: 10.5pt; margin: 4mm 0 2mm; }
h1, h2, h3, h4, h5, h6 { break-after: avoid; }
p, ul, ol, table, pre, blockquote { margin: 0 0 3mm; }
ul, ol { padding-left: 6mm; }
table { border-collapse: collapse; width: 100%; }
th, td { border: 0.2mm solid #888; padding: 1.2mm 1.8mm; text-align: left; vertical-align: top; }
th { background: #eee; }
.short { white-space: nowrap; }
tr { break-inside: avoid; }
code, pre { font: 9.5pt/1.4 ui-monospace, "SF Mono", Menlo, Consolas, monospace; }
pre { background: #f3f3f3; padding: 2mm; white-space: pre-wrap; }
blockquote { border-left: 1mm solid #bbb; margin-left: 0; padding-left: 4mm; color: #333; }
hr { border: 0; border-top: 0.3mm solid #999; margin: 5mm 0; }
a { color: inherit; }
@media print { a[href^="http"]::after { content: " (" attr(href) ")"; font-size: 0.85em; } }
"""


def build_page(markdown, fallback_title):
    """Return the whole printable page for a Markdown document."""
    body = convert(markdown)
    first = re.search(r"<h1>(.*?)</h1>", body)
    title = re.sub(r"<[^>]+>", "", first.group(1)) if first else html.escape(fallback_title, quote=True)
    return ("<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n"
            "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'\">\n"
            "<title>%s</title>\n<style>%s</style>\n</head>\n<body>\n%s\n</body>\n</html>\n" % (title, STYLE, body))


def main(argv=None):
    parser = argparse.ArgumentParser(description="Render a PRD Markdown file to PDF with an installed browser.")
    parser.add_argument("markdown", help="the PRD Markdown file")
    parser.add_argument("--out", help="the PDF to write, or the folder to write it in (default: beside the Markdown file)")
    parser.add_argument("--browser", help="browser executable or command to use; skips the search")
    args = parser.parse_args(argv)
    print_engine.clean_up_when_stopped()

    source = Path(args.markdown)
    try:
        markdown = source.read_text(encoding="utf-8-sig", errors="replace")
    except OSError as error:
        print("render_pdf: cannot read %s: %s" % (source, error.strerror or error), file=sys.stderr)
        return 2
    pdf = Path(args.out) if args.out else source.with_suffix(".pdf")
    if pdf.is_dir():
        pdf = pdf / (source.stem + ".pdf")
    page = build_page(markdown, source.stem)
    # Its own name: the page never replaces the Markdown file or a page that was already there.
    fallback = source.with_name(source.stem + ".print.html")
    how = ("The printable page is at %s: open it in any browser and print it to PDF "
           "(Cmd+P or Ctrl+P, then Save as PDF)." % fallback)

    try:
        browser = find_browser(args.browser)
        if browser is None:
            fallback.write_text(page, encoding="utf-8")
            missing = ("the browser given with --browser was not found: %s" % args.browser if args.browser
                       else "no Chromium-family browser found (Chrome, Edge, Chromium or Brave)")
            print("render_pdf: %s. %s" % (missing, how), file=sys.stderr)
            return 3
        pdf.parent.mkdir(parents=True, exist_ok=True)
        error = print_pdf(browser, page, source.stem, pdf.resolve())
        if error:
            fallback.write_text(page, encoding="utf-8")
            print("render_pdf: %s. %s" % (error, how), file=sys.stderr)
            return 4
    except OSError as error:
        print("render_pdf: cannot write %s: %s" % (error.filename or fallback, error.strerror or error),
              file=sys.stderr)
        return 4
    print(pdf)
    return 0


if __name__ == "__main__":
    sys.exit(main())
