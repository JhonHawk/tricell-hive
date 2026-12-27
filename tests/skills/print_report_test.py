from pathlib import Path
import base64
import concurrent.futures
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import textwrap
import time
import unittest
import zlib

from render_pdf_test import missing_net_log_names, proxy_configs, read_net_log, remote_contacts


ROOT = Path(__file__).resolve().parents[2]
SKILL = ROOT / "content/skills/create-report"
SCRIPT = SKILL / "scripts/print_report.py"

KEYS = {"format": "quote", "lang": "en", "title": "Example quote", "issuer": "Example Company",
        "footer": "Example Company · Example quote"}
COVER = '<header class="cover"><div class="masthead"><p><b>Quote</b></p></div><h1>Example</h1></header>\n'
BODY_LINE = len(KEYS) + 4  # the line of a body written after the comment of keys and the cover
PNG = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

# Stands in for the browser: it writes a PDF with as many pages as FAKE_PAGES gives to the spacing of the page,
# with a bookmark per heading, and answers the run that measures the page with FAKE_MEASURE, by default no finding.
FAKE_BROWSER = textwrap.dedent("""\
    #!/usr/bin/env python3
    import base64, html, os, re, shutil, sys, urllib.parse, urllib.request
    source = urllib.request.url2pathname(urllib.parse.urlsplit(sys.argv[-1]).path)
    if "--dump-dom" in sys.argv:
        fence = re.search("const FENCE = '([0-9a-f]{32})'", open(source, encoding="utf-8").read()).group(1)
        said = os.environ.get("FAKE_MEASURE", '{"findings": []}')
        print("<html>" + fence + base64.b64encode(said.encode()).decode() + fence + "</html>" if said else "<html></html>")
        sys.exit()
    shutil.copyfile(source, os.environ["SEEN_PAGE"])
    if os.environ.get("FAKE_FAILS"):
        sys.exit(int(os.environ["FAKE_FAILS"]))
    page = open(source, encoding="utf-8").read()
    level = re.search(r'<body class="[^"]*tight-([0-9])', page)
    count = int(os.environ.get("FAKE_PAGES", "1").split(",")[int(level.group(1)) if level else 0])
    kids = " ".join("%d 0 R" % (3 + at) for at in range(count))
    objects = ["<</Type /Catalog /Pages 2 0 R>>", "<</Type /Pages /Count %d /Kids [%s]>>" % (count, kids)]
    objects += ["<</Type /Page /MediaBox [0 0 612 792] /Parent 2 0 R>>"] * count
    objects.append("<</Producer (Skia/PDF m%s)>>" % os.environ.get("FAKE_VERSION", "140"))
    ids = re.findall('<a href="#([^"]*)" hidden>', page)
    objects.append("<<%s>>" % " ".join("/%s [3 0 R /XYZ 0 700 0]" % name for name in ids))
    dests = len(objects)
    titles = [html.unescape(re.sub("<[^>]*>", "", text)) for text in re.findall("(?s)<h[1-4][^>]*>(.*?)</h[1-4]>", page)]
    first = len(objects) + 2
    objects[0] = "<</Type /Catalog /Pages 2 0 R /Outlines %d 0 R /Dests %d 0 R>>" % (first - 1, dests if not os.environ.get("FAKE_NO_DESTS") else first - 1)
    objects.append("<</First %d 0 R>>" % first if titles else "<<>>")
    for at, title in enumerate(titles):
        after = " /Next %d 0 R" % (first + at + 1) if at + 1 < len(titles) else ""
        literal = "(%s)" % re.sub(r"([\\\\()])", r"\\\\\\1", title)  # as the browser writes ASCII
        objects.append("<</Title %s%s>>" % (literal if title.isascii() else "<FEFF%s>" % title.encode("utf-16-be").hex(), after))
    data, starts = b"%PDF-1.4\\n", []
    for at, body in enumerate(objects, 1):
        starts.append(len(data))
        data += ("%d 0 obj\\n%s\\nendobj\\n" % (at, body)).encode()
    table = len(data)
    data += ("xref\\n0 %d\\n0000000000 65535 f \\n" % (len(objects) + 1)).encode()
    data += b"".join(b"%010d 00000 n \\n" % start for start in starts)
    data += ("trailer\\n<</Size %d /Root 1 0 R>>\\nstartxref\\n%d\\n%%%%EOF\\n" % (len(objects) + 1, table)).encode()
    out = [a.split("=", 1)[1] for a in sys.argv if a.startswith("--print-to-pdf=")][0]
    open(out, "wb").write(data)
""")

# The real browser, with a record of its network and a copy of the page it printed.
RECORDED_BROWSER = textwrap.dedent("""\
    #!/usr/bin/env python3
    import os, shutil, sys, urllib.parse, urllib.request
    if "--dump-dom" not in sys.argv:
        shutil.copyfile(urllib.request.url2pathname(urllib.parse.urlsplit(sys.argv[-1]).path), os.environ["SEEN_PAGE"])
    real = os.environ["REAL_BROWSER"]
    os.execv(real, [real, *sys.argv[1:], "--log-net-log=%s/net-%d.json" % (os.environ["NET_LOGS"], os.getpid())])
""")


def content(body, cover=COVER, **changes):
    """A content file; a key set to None is left out."""
    keys = dict(KEYS, **changes)
    return "<!--\n%s\n-->\n%s%s\n" % (
        "\n".join("%s: %s" % pair for pair in keys.items() if pair[1] is not None), cover, body)


def whole_pdf(path):
    """The bytes of a PDF with its compressed streams opened."""
    data = Path(path).read_bytes()
    opened = [data]
    for stream in re.findall(rb"stream\r?\n(.*?)\r?\nendstream", data, re.S):
        try:
            opened.append(zlib.decompressobj().decompress(stream))
        except zlib.error:
            pass
    return b"\n".join(opened)


def installed_browser():
    """The browser of this machine; without one the tests that measure or read a real PDF are skipped."""
    code = "import sys; sys.path.insert(0, sys.argv[1]); import print_engine; print(print_engine.find_browser() or '')"
    found = subprocess.run([sys.executable, "-B", "-I", "-c", code, str(SKILL / "scripts")], stdout=subprocess.PIPE, encoding="utf-8", check=True)
    if not found.stdout.strip():
        raise unittest.SkipTest("no Chromium-family browser on this machine: the printed PDF was not checked")
    return found.stdout.strip()


def page_sizes(path):
    return [(round(float(w)), round(float(h))) for w, h in
            re.findall(rb"/MediaBox\s*\[\s*0\s+0\s+([\d.]+)\s+([\d.]+)\s*\]", Path(path).read_bytes())]


@unittest.skipIf(os.name == "nt", "the stand-in browsers are POSIX scripts")
class Program(unittest.TestCase):
    """Runs the program as a process, in a folder of its own that also holds its temporary files."""

    @classmethod
    def setUpClass(cls):
        holder = tempfile.TemporaryDirectory()
        cls.addClassCleanup(holder.cleanup)
        cls.top = Path(holder.name).resolve()
        cls.temporary = cls.top / "tmp"
        cls.temporary.mkdir()
        cls.seen = cls.top / "seen.html"
        cls.fake = cls.browser_script("fake-browser", FAKE_BROWSER)

    @classmethod
    def browser_script(cls, name, text):
        path = cls.top / name
        path.write_text(text)
        path.chmod(path.stat().st_mode | stat.S_IXUSR)
        return path

    @classmethod
    def new_folder(cls):
        return Path(tempfile.mkdtemp(dir=str(cls.top)))

    @classmethod
    def print_it(cls, text, *args, folder=None, browser=None, script=SCRIPT, **env):
        """Write the content as doc.html in `folder` and run the program on it."""
        folder = folder or cls.new_folder()
        source = folder / "doc.html"
        source.write_text(text, encoding="utf-8")
        result = subprocess.run(
            [sys.executable, "-I", str(script), str(source), "--browser", str(browser or cls.fake), *map(str, args)],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, encoding="utf-8",
            env=dict(os.environ, TMPDIR=str(cls.temporary), SEEN_PAGE=str(cls.seen), **env))
        result.folder = folder
        return result

    def assertRefused(self, text, line, *said, folder=None):
        """The run stops with code 2 before the browser opens, and one line names the place and each text of `said`."""
        self.seen.write_text("not opened")
        result = self.print_it(text, folder=folder)
        self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
        self.assertEqual(self.seen.read_text(), "not opened", "the browser was opened")
        self.assertFalse((result.folder / "doc.pdf").exists())
        named = [found for found in result.stderr.splitlines() if found.startswith("line %d: " % line)]
        self.assertTrue(any(all(part in found for part in said) for found in named),
                        "no line %d says %s:\n%s" % (line, said, result.stderr))


class RefusedContent(Program):
    def refuse(self, cases):
        for name, (body, *said) in cases.items():
            with self.subTest(name):
                self.assertRefused(content("<p>Before.</p>\n" + body), BODY_LINE + 1, *said)

    def test_markup_that_runs_or_loads_something(self):
        self.refuse({
            "script": ("<script>document.title = 1</script>", "<script> is not allowed"),
            "event": ('<p onclick="run()">x</p>', "attribute onclick", "allowed: class"),
            "meta": ('<meta http-equiv="refresh" content="0;url=https://example.com">', "<meta> is not allowed"),
            "iframe": ('<iframe src="https://example.com"></iframe>', "<iframe> is not allowed"),
            "foreign content": ('<svg viewBox="0 0 9 9"><foreignobject></foreignobject></svg>', "<foreignobject> is not allowed inside <svg>"),
            "declaration": ('<!ENTITY x SYSTEM "file:///x">', "<!ENTITY", "is not allowed"),
            "instruction": ('<?xml-stylesheet href="x.css"?>', "<?xml-stylesheet", "is not allowed"),
        })

    def test_links_that_are_not_an_address_or_an_id(self):
        self.refuse({name: ('<p><a href="%s">x</a></p>' % link, 'href="', "is not allowed", "https://") for name, link in {
            "script": "javascript:alert(1)", "script in disguise": "java&#10;script:alert(1)", "relative": "docs/internal.md",
            "file": "file:///etc/hosts", "no scheme": "//example.com/x"}.items()})
        self.refuse({"no such id": ('<p><a href="#nowhere">x</a></p>', "#nowhere", "no element has that id")})

    def test_attributes_and_classes_outside_the_contract(self):
        self.refuse({
            "style": ('<p style="color:red">x</p>', "attribute style is not allowed"),
            "color of a shape": ('<svg viewBox="0 0 9 9"><rect fill="url(https://example.com/x)"/></svg>', "attribute fill is not allowed"),
            "address in a path": ('<svg viewBox="0 0 9 9"><path d="url(#x)"/></svg>', 'd="url(#x)"', "path commands"),
            "class": ('<div class="colums">x</div>', "“colums”", "did you mean columns?"),
            "class only the program writes": ('<p class="title-1">x</p>', "“title-1” is not allowed"),
            "id the program uses": ('<p id="arrow">x</p>', 'id="arrow"'),
            "repeated id": ('<p id="one">x</p><p id="one">x</p>', 'id="one" is already on line %d' % (BODY_LINE + 1)),
        })

    def test_a_part_of_a_component_whose_data_was_refused(self):
        timeline = '<div class="timeline" %s>\n<p>x</p><div class="timeline-head"><div><span data-on="2026-12-01">x</span></div></div>' \
                   '<div class="track"><span class="period" data-from="2026-11-01" data-to="2026-12-01"></span></div>' \
                   '<div class="timeline-mark" data-on="2026-12-02"><b>x</b></div></div><p class="wrong">x</p>'
        schedule = '<div class="schedule" %s>\n<p>x</p><span class="block" data-from="1" data-to="2">x</span>' \
                   '<ul class="milestones"><li data-at="0">x</li><li data-at="1">x</li></ul></div><p class="wrong">x</p>'
        cases = {
            "timeline without its start": (timeline % 'data-end="2027-01-08"', "needs data-start"),
            "timeline without its end": (timeline % 'data-start="2026-10-12"', "needs data-end"),
            "timeline with a wrong start": (timeline % 'data-start="soon" data-end="2027-01-08"', 'data-start="soon"'),
            "timeline without dates": (timeline % "", "needs data-start"),
            "schedule without its periods": (schedule % "", "needs data-periods"),
            "schedule with wrong periods": (schedule % 'data-periods="many"', 'data-periods="many"'),
            "segments without their total": ('<div class="segments" data-done="1"></div>\n<p class="wrong">x</p>', "needs data-total"),
            "segments with a wrong count": ('<div class="segments" data-done="x" data-partial="1" data-total="2"></div>\n<p class="wrong">x</p>', 'data-done="x"'),
            "units without a count": ('<div class="units"><div>x</div></div>\n<p class="wrong">x</p>', "needs data-count"),
            "share without its part": ('<div class="share-bar"><div>x</div></div>\n<p class="wrong">x</p>', "needs data-share"),
            "milestone with a wrong place": ('<div class="schedule" data-periods="8"><ul class="milestones"><li data-at="x">x</li><li>x</li></ul></div>\n<p class="wrong">x</p>', 'data-at="x"'),
            "period without its start": ('<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><span class="period" data-to="2026-12-01"></span></div>\n<p class="wrong">x</p>', "needs data-from"),
        }
        self.refuse(cases)
        for name, (body, _) in cases.items():
            with self.subTest(name + ", and the next problem"):
                self.assertRefused(content(body), BODY_LINE + 1, "“wrong” is not allowed")

    def test_a_declaration_hidden_between_attributes_that_look_like_a_comment(self):
        for inside in ("<![CDATA[A paragraph]]>", "<!ENTITY x>", "<?x A paragraph?>"):
            with self.subTest(inside):
                self.assertRefused(content('<p><a href="https://example.com/<!--x">a</a>\n%s\n<a href="https://example.com/x-->y">b</a></p>' % inside),
                                   BODY_LINE + 1, "is not allowed", inside[:3])

    def test_a_message_never_sends_a_control_character_or_a_line_break_of_the_document(self):
        result = self.print_it(content('<div\x1b]0;x\x07>\n<p\x9b31m>x</p>\n<p class="a\x1b[2J" on\x1bx="1" id="\u202e">x</p\x1b>\n<b\x1b', footer="{{p:\x1b}}"))
        self.assertEqual(result.returncode, 2)
        self.assertEqual([c for c in result.stdout + result.stderr if not c.isprintable() and c != "\n"], [])
        self.assertIn("\\x1b", result.stderr)
        self.assertTrue(all(re.match("print_report: |Classes allowed: |line [0-9]+[:,] ", line) for line in result.stderr.splitlines()), result.stderr)

    def test_a_long_value_is_refused_at_once(self):
        digits = "1" * 60000
        shapes = {"number": '<rect x="%sx"/>' % digits, "decimals": '<rect x="1.%sx"/>' % digits, "path": '<path d="%s!"/>' % digits,
                  "transform": '<g transform="%s!"></g>' % ("rotate(1) " * 6000), "spaces": '<g transform="%sx"></g>' % (" " * 60000)}
        cases = {name: '<svg viewBox="0 0 9 9">%s</svg>' % shape for name, shape in shapes.items()}
        cases.update({"viewBox": '<svg viewBox="0 0 9 %sx"></svg>' % digits, "address": '<p><a href="mailto:%s ">x</a></p>' % digits,
                      "attributes": "<p %s>x</p>" % " ".join("a%d" % at for at in range(20000)), "class": '<p class="%s">x</p>' % digits,
                      "page number": "<p>%s</p>" % ("{{p:" * 20000 + "x}}"), "declarations": "<p>%s</p>" % ("<!x>" * 20000)})
        for name, body in cases.items():
            with self.subTest(name):
                start = time.monotonic()
                result = self.print_it(content(body))
                self.assertIn(result.returncode, (2, 5), result.stderr[:500])
                self.assertLess(time.monotonic() - start, 5)

    def test_images_that_are_not_a_file_of_the_folder(self):
        folder = self.new_folder()
        (folder.parent / "outside.png").write_bytes(PNG)
        (folder / "linked.png").symlink_to(folder.parent / "outside.png")
        (folder / "renamed.png").write_text("not an image")
        (folder / "notes.txt").write_text("private")
        for source, why in {"../outside.png": "outside that folder", "linked.png": "outside that folder",
                            str(folder.parent / "outside.png"): "absolute path", "https://example.com/x.png": "address",
                            "data:image/png;base64,AAAA": "address", "renamed.png": "not the kind of image",
                            "notes.txt": "another extension", "absent.png": "does not exist"}.items():
            with self.subTest(source):
                self.assertRefused(content('<p><img src="%s" alt=""></p>' % source), BODY_LINE, "<img src=", why,
                                   "allowed: a PNG, JPEG, WebP or SVG file inside the folder", folder=folder)

    def test_values_outside_their_range(self):
        schedule = '<div class="schedule" data-periods="8">%s</div>'
        timeline = '<div class="timeline" data-start="2026-10-12" data-end="2027-01-08">%s</div>'
        self.refuse({
            "columns": ('<div class="columns" data-cols="7"><p>x</p></div>', 'data-cols="7"', "1 to 6"),
            "attribute of another component": ('<p data-cols="2">x</p>', "attribute data-cols is not allowed here"),
            "missing": ('<table><tbody><tr><td><span class="bar"></span></td></tr></tbody></table>', "needs data-value"),
            "separator": ('<div class="share-bar"><div data-share="6,400">x</div></div>', 'data-share="6,400"', "more than 0"),
            "sum": ('<div class="segments" data-done="5" data-partial="5" data-total="9"></div>', "add up to 10", "9"),
            "period past the schedule": (schedule % '<span class="block" data-from="7" data-to="9">x</span>', "data-to is 9", "1 to 8"),
            "period backwards": (schedule % '<span class="block" data-from="3" data-to="2">x</span>', "is after data-to"),
            "block without its schedule": ('<span class="block" data-from="1" data-to="2">x</span>', "belongs inside", "schedule"),
            "near milestones": (schedule % '<ul class="milestones"><li data-at="4">x</li><li data-at="5">x</li></ul>', "4 and 5", "a quarter"),
            "date that does not exist": (timeline % '<div class="timeline-mark" data-on="2026-11-31"><b>x</b></div>', '"2026-11-31"', "YYYY-MM-DD"),
            "date past the timeline": (timeline % '<div class="timeline-mark" data-on="2027-02-01"><b>x</b></div>', "2027-02-01", "2026-10-12 to 2027-01-08"),
            "narrow drawing": ('<figure><svg viewBox="0 0 300 90" role="img" aria-label="x"></svg></figure>', "300 wide", "700"),
        })

    def test_structure_that_a_browser_would_move(self):
        self.refuse({
            "never closed": ('<div class="callout"><p>x</p>', '<div class="callout"> is never closed'),
            "crossed": ("<div><p>x</div>", "<p> is not closed before the </div>"),
            "closes nothing": ("<p>x</p></div>", "</div> closes nothing"),
            "open tag": ('<p>x</p><p class="note', "never closes with >"),
            "open comment": ("<p>x</p><!-- note", "never closes with -->"),
            "block in a paragraph": ("<p><table></table></p>", "cannot be inside the <p>"),
            "row out of its table": ("<div><tr><td>x</td></tr></div>", "<tr> belongs directly inside"),
            "text in a row": ("<table><tr>loose<td>x</td></tr></table>", "“loose”", "<td>"),
            "new page in a column": ('<div class="columns"><h2 class="new-page">x</h2></div>', "cannot take new-page inside"),
            "too deep": ("<div>" * 5000, "nest more than"),
        })

    def test_keys(self):
        for name, text, line, said in (
                ("unknown", content("", color="red"), 7, ("“color” is not a key", "issuer")),
                ("missing", content("", footer=None), 1, ("the key footer is missing",)),
                ("no issuer", content("", issuer=None), 1, ("the key issuer is missing",)),
                ("format", content("", format="letter"), 2, ("“letter”", "status-report")),
                ("paper", content("", paper="a3"), 7, ("“a3”", "a4")),
                ("pages", content("", pages="0"), 7, ("“0”", "1 or more")),
                ("repeated", content("").replace("lang: en", "lang: en\nlang: es"), 4, ("lang is repeated",)),
                ("no comment", COVER, 1, ("comment of keys",)),
                ("no cover", content("<p>x</p>", cover=""), 8, ("does not start with its cover",))):
            with self.subTest(name):
                self.assertRefused(text, line, *said)

    def test_every_problem_comes_out_in_one_run_and_a_long_list_goes_to_a_file(self):
        body = "\n".join('<p class="wrong-%d" onclick="x">\u00e9</p>' % at for at in range(200))
        result = self.print_it(content(body, pages="none"))
        self.assertEqual(result.returncode, 2)
        self.assertLessEqual(len((result.stdout + result.stderr).encode("utf-8")), 8192)
        self.assertIn("401 problems", result.stderr)
        full = Path(re.search(r"all of them are in (.*)", result.stderr).group(1)).read_text(encoding="utf-8")
        self.assertIn("line 7: pages: “none”", full)
        for at in range(200):
            self.assertIn("line %d: <p class=\"wrong-%d\">: the class" % (BODY_LINE + 1 + at, at), full)

    def test_a_page_number_without_its_element_fails_as_a_check(self):
        self.seen.write_text("not opened")
        result = self.print_it(content("<p id=\"terms\">Page\n{{p:term}}</p>"))
        self.assertEqual(result.returncode, 5)
        self.assertIn("line %d, {{p:term}}: no element has that id" % (BODY_LINE + 1), result.stderr)
        self.assertIn("did you mean terms?", result.stderr)
        self.assertEqual(self.seen.read_text(), "not opened")


class AcceptedContent(Program):
    def test_every_example_of_the_contract_is_accepted(self):
        contract = (SKILL / "references/print-documents.md").read_text(encoding="utf-8")
        examples = [text for text in re.findall(r"(?s)```html\n(.*?)```", contract) if not text.startswith("<!--")]
        self.assertGreater(len(examples), 6)
        for text in examples:
            with self.subTest(text[:60]):
                # The contract shortens the example of `flow-steps`, which takes 3 steps or more.
                text = text.replace("<li><b>Book</b>in two steps</li></ol>", "<li><b>Book</b></li><li><b>Extend</b></li></ol>")
                result = self.print_it(content(text, cover="" if text.startswith("<header") else COVER))
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_the_label_of_a_milestone_makes_room_for_its_neighbor(self):
        for places, wanted in (((0, 6, 8), ["at-start", "at-end", "at-end"]), ((0, 2, 8), ["at-start", "at-start", "at-end"]),
                               ((8, 4, 0), ["at-end", None, "at-start"])):
            with self.subTest(places):
                items = "".join('<li data-at="%d">x</li>' % at for at in places)
                result = self.print_it(content('<div class="schedule" data-periods="8"><ul class="milestones">%s</ul></div>' % items))
                self.assertEqual(result.returncode, 0, result.stderr)
                page = self.seen.read_text(encoding="utf-8")
                self.assertEqual([re.search('class="([^"]*)"', item).group(1) if "class" in item else None
                                  for item in re.findall("<li data-at[^>]*>", page)], wanted)

    def test_bars_that_are_all_zero_print(self):
        result = self.print_it(content('<div class="column-chart"><div data-value="0"><b>0</b>Nov</div></div>'))
        self.assertEqual(result.returncode, 0, result.stderr)


class Delivery(Program):
    def with_older_pdf(self):
        folder = self.new_folder()
        (folder / "doc.pdf").write_bytes(b"older")
        return folder

    def test_the_loosest_spacing_that_fits_is_the_one_delivered(self):
        before = set(self.temporary.iterdir())
        result = self.print_it(content("<p>x</p>", pages="2"), FAKE_PAGES="4,3,2,2,1")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.splitlines(), ["%s · 2 pages · letter · spacing level 2 of 4" % (result.folder / "doc.pdf")])
        self.assertEqual(len(page_sizes(result.folder / "doc.pdf")), 2)
        self.assertEqual(set(self.temporary.iterdir()), before, "a delivered run leaves a temporary file")

    def test_a_document_that_never_fits_is_not_delivered(self):
        folder = self.with_older_pdf()
        result = self.print_it(content("<p>x</p>", pages="2"), folder=folder, FAKE_PAGES="6,5,4,4,3")
        self.assertEqual(result.returncode, 5)
        self.assertRegex(result.stderr, "pages, allowed: 2\n  the document: 3 at the tightest spacing, 6 at the normal one")
        self.assertEqual((folder / "doc.pdf").read_bytes(), b"older")
        rejected = Path(re.search(r"The rejected PDF is at (.*)", result.stderr).group(1))
        self.assertEqual(len(page_sizes(rejected)), 3)

    def test_a_page_number_the_pdf_does_not_give_is_not_delivered(self):
        result = self.print_it(content('<p id="terms">Page {{p:terms}}</p>'), FAKE_NO_DESTS="1")
        self.assertEqual(result.returncode, 5)
        self.assertIn("line %d, {{p:terms}}: the PDF does not say its page" % BODY_LINE, result.stderr)
        self.assertFalse((result.folder / "doc.pdf").exists())

    def test_without_a_pdf_it_leaves_the_page_and_an_older_pdf_does_not_pass_for_this_run(self):
        for name, code, browser, env in (("no browser", 3, self.top / "absent", {}), ("it fails", 4, None, {"FAKE_FAILS": "7"}),
                                         ("it writes nothing", 4, None, {"FAKE_FAILS": "0 "}), ("no PDF inside", 4, "text", {})):
            with self.subTest(name):
                if browser == "text":
                    browser = self.browser_script("text-browser", FAKE_BROWSER.replace("write(data)", "write(b'text')"))
                folder = self.with_older_pdf()
                result = self.print_it(content('<p id="terms">Page {{p:terms}}</p>'), folder=folder, browser=browser, **env)
                self.assertEqual(result.returncode, code, result.stderr)
                self.assertEqual(result.stdout, "")
                self.assertEqual((folder / "doc.pdf").read_bytes(), b"older")
                self.assertIn("doc.pdf is from an earlier run", result.stderr)
                self.assertIn("not measured", result.stderr)
                page = folder / "doc.print.html"
                self.assertIn(str(page), result.stderr)
                self.assertIn("Page ?", page.read_text(encoding="utf-8"))

    def test_a_destination_that_cannot_be_written_is_reported(self):
        folder = self.new_folder()
        (folder / "file").write_text("x")
        result = self.print_it(content("<p>x</p>"), "--out", folder / "file" / "doc.pdf", folder=folder)
        self.assertEqual(result.returncode, 4)
        self.assertNotIn("Traceback", result.stderr)
        self.assertTrue((folder / "doc.print.html").exists())

    def test_words_of_a_pdf_inside_an_id_or_a_title_change_nothing(self):
        for name in ("event-stream", "endobj", "obj-1-0-obj", "xref"):
            with self.subTest(name):
                result = self.print_it(content('<h2 id="%s">%s (stream) /BaseFont /Courier /First 1 0 R &gt;&gt; endobj</h2><p>Page {{p:%s}}</p>' % (name, name, name)))
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_a_link_at_the_destination_is_replaced_and_never_followed(self):
        for name, browser, code in (("doc.pdf", None, 0), ("doc.print.html", self.top / "absent", 3)):
            with self.subTest(name):
                folder, outside = self.new_folder(), self.new_folder() / "outside.txt"
                outside.write_text("untouched")
                (folder / name).symlink_to(outside)
                result = self.print_it(content("<p>x</p>"), folder=folder, browser=browser)
                self.assertEqual(result.returncode, code, result.stderr)
                self.assertEqual(outside.read_text(), "untouched")
                self.assertFalse((folder / name).is_symlink())
                self.assertGreater((folder / name).stat().st_size, 100)
                self.assertEqual(sorted(path.name for path in folder.iterdir()), ["doc.html", name])

    def test_the_delivered_file_has_the_permissions_of_any_other(self):
        result = self.print_it(content("<p>x</p>"))
        mode = lambda name: stat.S_IMODE((result.folder / name).stat().st_mode)
        self.assertEqual(mode("doc.pdf"), mode("doc.html"))

    def test_the_content_file_is_never_the_destination(self):
        folder = self.new_folder()
        result = self.print_it(content("<p>x</p>"), "--out", folder / "doc.html", folder=folder)
        self.assertEqual(result.returncode, 2)
        self.assertIn("<p>x</p>", (folder / "doc.html").read_text(encoding="utf-8"))


class TextChecks(Program):
    """The checks of the text, which run before the browser, and what the sources add."""

    def test_a_private_term_stops_the_run_without_a_browser_and_is_never_repeated(self):
        places = {"a block": content("<p>By <b>Org</b>-A</p>"), "an address": content('<p><a href="https://org-a.example">Site</a></p>'),
                  "an id": content('<p id="org-a">x</p>'), "a key": content("<p>x</p>", footer="Org-A"),
                  "content that is not allowed": content('<p class="org-a">x</p>')}
        for name, text in places.items():
            with self.subTest(name):
                result = self.print_it(text, "--forbid", "unused", "org-a", browser=self.top / "absent")
                refused = name == "content that is not allowed"
                self.assertEqual(result.returncode, 2 if refused else 5, result.stderr)
                self.assertIn("line %d: " % BODY_LINE if refused else "--forbid, item 2", result.stderr)
                self.assertNotIn("org-a", (result.stdout + result.stderr).lower())
                self.assertEqual([path.name for path in result.folder.iterdir()], ["doc.html"], "a printable page was left")

    def test_two_hundred_findings_fit_the_output_and_the_file_it_names_has_them_all(self):
        body = "\n".join('<p class="note">Example Person wrote line %d of this text.</p>' % at for at in range(200))
        result = self.print_it(content(body), "--forbid", "Example Person")
        self.assertEqual(result.returncode, 5)
        self.assertLessEqual(len((result.stdout + result.stderr).encode("utf-8")), 8000)
        self.assertIn("200 findings in 1 check", result.stderr)
        full = Path(re.search(r"The whole list is in (.*)", result.stderr).group(1)).read_text(encoding="utf-8")
        for at in range(200):
            self.assertIn("line %d, <p class=\"note\">" % (BODY_LINE + at), full)

    def test_sources_inform_and_stop_nothing(self):
        source = self.new_folder() / "notes.md"
        source.write_text("Kept: ABC-61.\n\nThe task ABC-77 is open.\n", encoding="utf-8")
        result = self.print_it(content("<p>Task ABC-61</p>"), "--source", source)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertRegex(result.stdout, r"Sources: 2 facts read, 1 not in the document")
        self.assertRegex(result.stdout, r"notes\.md:3 “ABC-77”")
        self.assertNotIn("“ABC-61”", result.stdout)
        missing = self.print_it(content("<p>x</p>"), "--source", source.with_name("absent.md"))
        self.assertEqual(missing.returncode, 2)


class Measuring(Program):
    """What the program does with the answer of the browser that measured the page."""

    def test_every_failed_check_comes_out_in_one_run(self):
        measured = {"check": "type size", "allowed": "8 pt or more", "found": "7 pt", "text": "Small", "line": BODY_LINE,
                    "tag": "p", "classes": "note title-1"}
        result = self.print_it(content('<p class="note" id="a">Small, page {{p:a}}</p>', pages="1"), FAKE_PAGES="2,2,2,2,2", FAKE_NO_DESTS="1",
                               FAKE_MEASURE=json.dumps({"findings": [measured]}))
        self.assertEqual(result.returncode, 5)
        for said in ("3 findings in 3 checks", 'line %d, <p class="note">: 7 pt, “Small”' % BODY_LINE, "pages, allowed: 1", "{{p:a}}"):
            self.assertIn(said, result.stderr)

    def test_a_page_that_could_not_be_measured_is_not_delivered(self):
        for name, said in (("no answer", ""), ("the script failed", '{"error": "TypeError: x"}')):
            with self.subTest(name):
                result = self.print_it(content("<p>x</p>"), FAKE_MEASURE=said)
                self.assertEqual(result.returncode, 4, result.stderr)
                self.assertFalse((result.folder / "doc.pdf").exists())
                self.assertTrue((result.folder / "doc.print.html").exists())

    def test_a_browser_that_prints_no_footer_is_a_warning(self):
        for version, warned in (("130", True), ("131", False)):
            with self.subTest(version):
                result = self.print_it(content("<p>x</p>"), FAKE_VERSION=version)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual("prints no footer" in result.stdout, warned)


class RealBrowser(Program):
    """Two documents printed once with the installed browser, and what each PDF holds."""

    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        real = installed_browser()
        cls.logs = cls.top / "logs"
        cls.logs.mkdir()
        recorded = {"browser": cls.browser_script("recorded-browser", RECORDED_BROWSER),
                    "REAL_BROWSER": real, "NET_LOGS": str(cls.logs)}
        folder = cls.new_folder()
        (folder / "logo.png").write_bytes(PNG)
        (folder / "doc.pdf").write_bytes(b"older")
        cls.letter = cls.print_it(content(
            '<p>Terms on page {{p:terms}}. <a href="https://example.com/terms">Site</a> <img src="logo.png" alt="Logo"></p>\n'
            '<h2 class="new-page">Second part</h2><div class="scope"><section class="area-1"><h3>Web app <span>120</span></h3></section></div>\n<h2 class="new-page" id="terms">Terms</h2><p>x &lt;script&gt;</p>',
            footer='A "footer" </style><script>document.title = 1</script> \\'), folder=folder, **recorded)
        cls.letter_page = cls.seen.read_text(encoding="utf-8")
        cls.a4 = cls.print_it(content("<p>A line of text.</p>\n" * 34, pages="1", paper="a4"), **recorded)

    def test_a_document_prints_on_letter_over_an_older_pdf(self):
        self.assertEqual(self.letter.returncode, 0, self.letter.stderr)
        self.assertEqual(page_sizes(self.letter.folder / "doc.pdf"), [(612, 792)] * 3)

    def test_a_page_number_is_that_of_its_element(self):
        self.assertIn("Terms on page 3.", self.letter_page)

    def test_a_heading_that_starts_a_page_has_one_bookmark(self):
        data = (self.letter.folder / "doc.pdf").read_bytes()
        self.assertEqual(data.count(b"/Title (Second part)"), 1)

    def test_the_footer_prints_in_the_typeface_of_the_skill_and_stays_text(self):
        fonts = set(re.findall(rb"/BaseFont\s*/(?:[A-Z]{6}\+)?([\w-]+)", whole_pdf(self.letter.folder / "doc.pdf")))
        self.assertTrue(fonts)
        self.assertEqual([font for font in fonts if not font.startswith((b"Figtree", b"Outfit", b"IBMPlex"))], [])
        self.assertNotIn("<script", self.letter_page)

    def test_a_bookmark_keeps_the_spaces_between_the_parts_of_a_heading(self):
        data = (self.letter.folder / "doc.pdf").read_bytes()
        self.assertIn(b"/Title (Web app 120)", data)

    def test_the_image_travels_inside_the_page(self):
        self.assertIn('src="data:image/png;base64,', self.letter_page)
        self.assertIn(b"/Subtype /Image", (self.letter.folder / "doc.pdf").read_bytes())

    def test_a4_and_tighter_spacing_reach_the_page_target(self):
        self.assertEqual(self.a4.returncode, 0, self.a4.stderr)
        self.assertEqual(page_sizes(self.a4.folder / "doc.pdf"), [(595, 842)])
        self.assertRegex(self.a4.stdout, r"1 page · a4 · spacing level [1-4] of 4")

    def test_the_browser_reaches_no_remote_host(self):
        logs = [read_net_log(path) for path in self.logs.glob("net-*.json")]
        self.assertGreater(len(logs), 2)
        for log in logs:
            self.assertEqual(missing_net_log_names(log), [], "the net-log lacks names this test reads")
            self.assertEqual(remote_contacts(log), [])
            self.assertEqual({json.dumps(proxy) for proxy in proxy_configs(log)},
                             {json.dumps({"bypass_list": ["<-loopback>"], "single_proxy": ["[127.0.0.1:9]"]})})


NOTE = '<p>Before the note.</p>\n<p class="note">A small text under a block.</p>'
ROWS = "<table><tbody>\n<tr><td>One</td><td>x</td></tr>\n<tr><td>Two</td><td>x</td></tr>\n<tr><td>Three</td><td>x</td></tr>\n</tbody></table>"
DRAWING = '<figure><svg viewBox="0 0 %d 100" role="img" aria-label="x">\n<rect class="%s" x="20" y="20" width="%d" height="60"/>\n<text class="name" x="40" y="55">%s</text>\n</svg></figure>'
# Each document with one defect: the body, the rule it needs in a copy of base.css, the line and the element that the
# message names, its check with the limit, and the measure.
DEFECTS = {
    "a long word past the margin": ("<p>%s</p>" % ("W" * 90), "", 0, "<p>", "text past the page margin, allowed: inside the margins", r"\d+(\.\d)? px past the margin"),
    "text past a cell": (ROWS, "table{ table-layout:fixed; } td:first-child{ width:7mm; } td:last-child{ text-align:right; }", 3, "<td>", "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its cell"),
    "text past a cell without a border": (ROWS.replace("<table>", '<table class="terms">'), "table{ table-layout:fixed; } td:first-child{ width:7mm; } td:last-child{ text-align:right; }", 3, "<td>",
                                          "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its cell"),
    "text past a box with a background": ('<div class="tiles" data-cols="6">\n<div class="tile"><p>Unbreakableword</p></div>\n</div>', "", 1, "<p>",
                                          "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its box"),
    "text that its container clips": (NOTE, ".note{ overflow:hidden; width:20mm; white-space:nowrap; }", 1, '<p class="note">',
                                      "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its box"),
    "text past a drawn box": (DRAWING % (700, "box", 80, "Reservations and rules"), "", 2, '<text class="name">',
                              "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its box"),
    "text over text": (NOTE, ".note{ margin-top:-14pt; }", 1, '<p class="note">', "text over text, allowed: no overlap", r"[\d.]+ by [\d.]+ px over “Before the note.”"),
    "turned text past its drawn box": ('<p><svg viewBox="0 0 700 200">\n<rect class="box" x="20" y="20" width="60" height="120"/>\n<text class="name" x="55" y="160" transform="rotate(-90 55 160)">Reservations</text>\n</svg></p>', "", 2, '<text class="name">',
                                       "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its box"),
    "text over the drawing of the cover": ("<p>x</p>", ".cover h1{ position:relative; left:100mm; } .cover-art *{ fill:var(--deep); stroke:var(--deep); }", -1, "<h1>", "text over the drawing of the cover, allowed: no overlap", "it reaches the drawing"),
    "text over a wire of the cover": ("<p>x</p>", ".cover{ min-height:70mm; } .cover h1{ position:absolute; top:37mm; right:17mm; margin:0; } .cover-art :not(.art-wire, g){ display:none; }", -1, "<h1>",
                                      "text over the drawing of the cover, allowed: no overlap", "it reaches the drawing"),
    "small type": (NOTE, ".note{ font-size:7pt; }", 1, '<p class="note">', "type size, allowed: 8 pt or more", "7 pt"),
    "small type in a drawing": (DRAWING.replace("figure>", "div>") % (1400, "box", 600, "Rules"), "", 2, '<text class="name">', "type size, allowed: 8 pt or more", r"[4-6](\.\d)? pt"),
    "a crooked column": (ROWS, "tr:nth-child(2) > td:first-child{ padding-left:3pt; }", 2, "<td>", "alignment of a column, allowed: 1.5 px or less",
                         r"4 px apart by the left edge in column 1 of its table"),
    "blocks that start at different heights": ('<div class="columns" data-cols="2">\n<p>One</p>\n<p>Two</p>\n</div>', ".columns > :last-child{ margin-top:3pt; }", 2, "<p>",
                                               "start of sibling blocks, allowed: 1.5 px or less", "4 px between the tops"),
    "a crooked item of a grid": ('<ul class="checks" data-cols="2">\n<li class="done">One</li><li class="done">Two</li>\n<li class="done">Three</li><li class="done">Four</li>\n</ul>',
                                 ".checks > :nth-child(3){ padding-left:18pt; }", 2, '<li class="done">', "alignment of a column, allowed: 1.5 px or less", "4 px apart by the left edge in column 1 of its grid"),
    "a crooked cell in a list of rows": ('<ul class="items">\n%s</ul>' % ('<li class="item"><span class="code">ABC-61</span>\n<div><b>Load</b></div></li>\n' * 3), ".item:nth-child(2) > div{ padding-left:3pt; }", 4, "<div>",
                                         "alignment of a column, allowed: 1.5 px or less", "4 px apart by the left edge in column 2 of its rows"),
    "a crooked name in a schedule of two areas": (
        '<div class="schedule" data-periods="2">\n<div class="schedule-row area-1"><b>Web app</b><span class="block" data-from="1" data-to="1">x</span></div>\n'
        '<div class="schedule-row area-2"><b>Notices</b><span class="block" data-from="2" data-to="2">x</span></div>\n</div>', ".area-2 > b{ padding-left:6pt; }", 2, "<b>",
        "alignment of a column, allowed: 1.5 px or less", r"\d(\.\d)? px apart by the \w+( edge)? in column 1 of its rows"),
    "columns whose first blocks are uneven": ('<div class="columns" data-cols="2">\n<div><p>One</p></div>\n<div><p>Two</p></div>\n</div>', ".columns > :last-child > p{ padding-top:0; margin-top:3pt; } .columns > div{ display:flow-root; }", 2, "<p>",
                                              "start of sibling blocks, allowed: 1.5 px or less", "4 px between the tops of their first blocks"),
    "tiles whose texts are uneven": ('<div class="tiles" data-cols="2">\n<div class="tile"><h3>One</h3>\n<p>x</p></div>\n<div class="tile"><h3>Two</h3>\n<p>x</p></div>\n</div>', ".tile:last-child > p{ margin-top:3pt; }", 4, "<p>",
                                     "start of sibling blocks, allowed: 1.5 px or less", "4 px between the tops of the same part of each block"),
    "faint text": (NOTE, ".note{ color:#999; }", 1, '<p class="note">', "contrast, allowed: 4.5:1 or more", r"2\.8\d:1, #999999 on #ffffff"),
    "dark text on a dark box": (DRAWING % (700, "box main", 400, "Rules"), "", 2, '<text class="name">', "contrast, allowed: 4.5:1 or more", r"[1-3](\.\d+)?:1, #\w+ on #\w+"),
    "text whose end is on a dark shape": ('<p><svg viewBox="0 0 700 100">\n<circle class="box main" cx="220" cy="50" r="45"/>\n<text class="name" x="40" y="55">Reservations and rules</text>\n</svg></p>', "", 2, '<text class="name">',
                                          "contrast, allowed: 4.5:1 or more", r"[1-3](\.\d+)?:1, #\w+ on #\w+"),
    "parts of a bar with one gray": ('<div class="units">\n<div class="area-1" data-count="2"></div>\n<div class="area-1" data-count="1"></div>\n</div>', "", 2, '<div class="area-1">',
                                     "contrast in gray, allowed: 1.2:1 or more, or a label on each", "1:1 between parts 1 and 2 of the bar"),
    "shares with one gray": ('<div class="share-bar">\n<div data-share="50"></div>\n<div data-share="50"></div>\n</div>', "", 2, "<div>",
                             "contrast in gray, allowed: 1.2:1 or more, or a label on each", "1:1 between parts 1 and 2 of the bar"),
    "segments with one gray": ('<div class="segments" data-done="1" data-total="2"></div>', ".segments i.open{ background:var(--key); box-shadow:none; }", 0, '<div class="segments">',
                               "contrast in gray, allowed: 1.2:1 or more, or a label on each", "1:1 between parts 1 and 2 of the bar"),
    "a typeface of the machine": (NOTE, ".note{ font-family:monospace; }", None, "the PDF", "typeface, allowed: Figtree, IBM Plex Mono, Outfit", r"[A-Z]\w+"),
    "a title that comes out twice": ('<h2 class="new-page">Second part</h2><p>x</p>', "tall headings", 0, '<h2 class="new-page">',
                                     "bookmark, allowed: one per heading, with its text once", "“Second part ?Second part”|“Second part”, one more"),
}


class MeasuredDefects(Program):
    """Documents printed and measured with the installed browser, six at a time."""

    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        cls.real = installed_browser()

    def side_by_side(self, documents):
        """Print each (text, script) of `documents` and return the results by name."""
        with concurrent.futures.ThreadPoolExecutor(6) as pool:
            runs = {name: pool.submit(self.print_it, text, script=script, browser=self.real) for name, (text, script) in documents.items()}
            return {name: run.result() for name, run in runs.items()}

    def seeded(self, rule):
        """The program in a copy of the skill whose look has one more rule, or headings taller than their line."""
        if not rule:
            return SCRIPT
        copy = self.new_folder()
        shutil.copytree(str(SKILL / "scripts"), str(copy / "scripts"), ignore=shutil.ignore_patterns("__pycache__"))
        shutil.copytree(str(SKILL / "assets/print"), str(copy / "assets/print"))
        if rule == "tall headings":
            path = copy / "assets/print/fonts.css"
            css, changed = re.subn("(ascent|descent|line-gap)-override:[^;}]*;?", "", path.read_text(encoding="utf-8"))
            self.assertGreater(changed, 0)
        else:
            path = copy / "assets/print/base.css"
            css = path.read_text(encoding="utf-8") + "\n" + rule
        path.write_text(css, encoding="utf-8")
        return copy / "scripts/print_report.py"

    def test_each_defect_stops_the_delivery_with_its_measure(self):
        results = self.side_by_side({
            name: (content(case[0], format="architecture-document" if "wire" in name else "quote"), self.seeded(case[1]))  # only its drawing has wires
            for name, case in DEFECTS.items()})
        for name, (_, _, line, element, check, measure) in DEFECTS.items():
            with self.subTest(name):
                result = results[name]
                place = element if line is None else "line %d, %s" % (BODY_LINE + line, element)
                self.assertEqual(result.returncode, 5, result.stdout + result.stderr)
                self.assertRegex(result.stderr, "(?m)^%s\n(  .*\n)*  %s: (%s)" % (re.escape(check), re.escape(place), measure))
                self.assertIn("in 1 check.", result.stderr)
                self.assertFalse((result.folder / "doc.pdf").exists())

    def test_what_only_looks_like_a_defect_is_delivered(self):
        bodies = {
            "marks and periods placed by their data": (
                '<div class="schedule" data-periods="4"><div class="schedule-head"><span>1</span><span>2</span><span>3</span><span>4</span></div>'
                '<div class="schedule-row area-1"><b>Web app</b><span class="block" data-from="1" data-to="2">Search</span></div>'
                '<div class="schedule-row area-2"><b>Tablets</b><span class="block" data-from="3" data-to="4">Doors</span></div>'
                '<ul class="milestones"><li data-at="0"><b>One</b>x</li><li data-at="3"><b>Two</b>x</li></ul></div>'
                '<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><div class="timeline-head"><div><span data-on="2026-10-12">Oct 12</span></div></div>'
                '<div class="timeline-row"><p class="timeline-name">Design</p><div class="track"><span class="period" data-from="2026-10-12" data-to="2026-10-19"></span></div><p class="figure">4 of 4</p><span class="state good">Done</span></div>'
                '<div class="timeline-row"><p class="timeline-name">Notices</p><div class="track"><span class="period open" data-from="2026-11-23" data-to="2026-12-24" data-done="50"></span></div><p class="figure">2 of 4</p><span class="state warn">Waiting</span></div>'
                '<div class="timeline-mark" data-on="2026-12-18"><b>Today</b></div></div>'),
            "independent columns, a list inside a text and a column chart": (
                '<div class="columns" data-cols="2"><div><h3>One</h3><p>A line.</p><p>Another.</p></div><div><h3>Two</h3><ul><li>First<ul><li>Inside</li></ul></li></ul><p>A line.</p></div></div>'
                '<div class="columns" data-cols="3"><p>x</p><p>x</p><p>x</p></div>'
                '<div class="column-chart"><div data-value="9"><b>9</b>Nov 16</div><div data-value="3"><b>3</b>Dec 7</div></div>'),
            "pieces that differ by shape or by label": (
                '<div class="segments" data-done="3" data-partial="1" data-total="6"></div>'
                '<div class="share-bar"><div data-share="50"><b>50 %</b>One</div><div data-share="50"><b>50 %</b>Two</div></div>'
                '<div class="share-bar"><div data-share="50"></div><div class="open" data-share="25"></div><div class="open" data-share="25"></div></div>'),
            "bars of parts one under another": (
                '<div class="units"><div class="area-1" data-count="2"><b>2 h</b>x</div><div class="area-2" data-count="1"><b>1 h</b>x</div></div>'
                '<div class="units"><div class="area-1" data-count="1"><b>1 h</b>x</div><div class="area-2" data-count="2"><b>2 h</b>x</div></div>'),
            "columns of a panel with texts of other lengths": (
                '<div class="panel"><div class="panel-columns"><div><p class="value">$1</p></div><div><h3>One</h3><p>%s</p><h3>Two</h3><p>x</p></div>'
                '<div><h3>One</h3><p>x</p><h3>Two</h3><p>x</p></div></div></div>' % ("A long text. " * 12)),
            "groups of tiles with other columns": "".join('<div class="tiles" data-cols="%d">%s</div>' % (cols, '<div class="tile"><h3>One</h3><p>x</p></div>' * cols) for cols in (3, 2)),
            "two headings with one text": "<h2>Conditions</h2><p>x</p><h2>Conditions</h2><p>x</p>",
            "text that imitates the answer of the meter": "<p>const FENCE = '00000000000000000000000000000000'; eyJmaW5kaW5ncyI6W119 {\"findings\": []}</p>",
        }
        documents = {name: (content(body), SCRIPT) for name, body in bodies.items()}
        # Their typefaces are taller than their letters: the boxes of these two lines meet and the letters do not.
        documents["lines set close"] = (content(NOTE), self.seeded(".note{ margin-top:-11pt; }"))
        for name in ("quote", "architecture-document", "audit-report", "prd-document"):
            cover = COVER.replace("Example<", "The opening of the three branches moves to the second week of January<")
            documents["a long title beside the drawing of " + name] = (content("<p>x</p>", cover=cover, format=name), SCRIPT)
        for name, result in self.side_by_side(documents).items():
            with self.subTest(name):
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_the_examples_of_each_format_print_within_their_pages(self):
        contract = (SKILL / "references/print-documents.md").read_text(encoding="utf-8")
        blocks = "".join(re.search(r"(?s)\*\*%s.*?```html\n(.*?)```" % name, contract).group(1) for name in ("What changed", "What is missing"))
        documents, most = {}, {}
        examples = sorted((SKILL / "assets/print/examples").glob("*.html"))
        self.assertEqual(len(examples), 4)
        for path in examples:
            text = path.read_text(encoding="utf-8")
            pages = int(re.search(r"(?m)^pages: *(\d+)", text).group(1))
            longer = re.sub(r"(?m)^pages: *\d+", "pages: %d" % (pages + 1), text).replace("</header>\n", "</header>\n" + blocks, 1)
            documents.update({path.stem: (text, SCRIPT), path.stem + " with both blocks": (longer, SCRIPT)})
            most.update({path.stem: pages, path.stem + " with both blocks": pages + 1})
            self.assertIn(blocks, longer)
        for name, result in self.side_by_side(documents).items():
            with self.subTest(name):
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertLessEqual(len(page_sizes(result.folder / "doc.pdf")), most[name])


del Program  # only its subclasses hold tests


if __name__ == "__main__":
    unittest.main()
