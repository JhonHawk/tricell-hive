from pathlib import Path
import base64
import concurrent.futures
import html
import itertools
import json
import os
import re
import shutil
import signal
import stat
import struct
import subprocess
import sys
import tempfile
import textwrap
import time
import unittest
import zlib

from net_log import missing_net_log_names, proxy_configs, read_net_log, remote_contacts
from shared_browser import installed_browser, open_browser


ROOT = Path(__file__).resolve().parents[2]
SKILL = ROOT / "content/skills/create-report"
SCRIPT = SKILL / "scripts/print_report.py"

KEYS = {"format": "quote", "lang": "en", "title": "Example quote", "issuer": "Example Company",
        "footer": "Example Company · Example quote"}
COVER = '<header class="cover"><div class="masthead"><p><b>Quote</b></p></div><h1>Example</h1></header>\n'
BODY_LINE = len(KEYS) + 4  # the line of a body written after the comment of keys and the cover
SVG = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s">%s</svg>'
WIDE = '<svg xmlns="http://www.w3.org/2000/svg" width="1280" height="300" viewBox="0 0 1280 300"><rect width="1280" height="300" fill="#345"/></svg>'
PROFILE = {"name": "Example Company", "colors": {"deep": "#1f2a37"}}
PNG = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")


def png(rows):
    """A PNG of some rows, each the bytes of its RGB pixels."""
    part = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    return (b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", len(rows[0]) // 3, len(rows), 8, 2, 0, 0, 0))
            + part(b"IDAT", zlib.compress(b"".join(b"\0" + row for row in rows), 9)) + part(b"IEND", b""))


def flat_png(width, height, color=(96, 128, 160)):
    """A PNG of one color."""
    return png([bytes(color) * width] * height)


def jpeg(*segments, after=b""):
    """A gray JPEG of 8 px a side with more segments, each (marker, bytes), before its image, and `after` past its end."""
    part = lambda kind, data: bytes([255, kind]) + struct.pack(">H", len(data) + 2) + data
    codes = b"\1" + b"\0" * 16  # one code of one bit, for the value 0
    image = (0xDB, b"\0" + b"\1" * 64), (0xC0, b"\x08\0\x08\0\x08\1\1\x11\0"), (0xC4, b"\x00" + codes), (0xC4, b"\x10" + codes), (0xDA, b"\1\1\0\0\x3f\0")
    return b"\xff\xd8" + b"".join(part(*segment) for segment in segments + image) + b"\x3f\xff\xd9" + after


LARGE_PNG = flat_png(3000, 3000)

# Stands in for the browser: it writes a PDF with as many pages as FAKE_PAGES gives to the spacing of the page,
# with a bookmark per heading, and answers the run that measures the page with FAKE_MEASURE, by default no finding.
# FAKE_SECTIONS gives instead the pages of each section at each spacing, 2,2,1,1,1;3,3,3,3,3, and FAKE_LOG names a file
# that receives, for each run, whether it measures, the spacing of each section and the page numbers of the text.
FAKE_BROWSER = textwrap.dedent("""\
    #!/usr/bin/env python3
    import base64, html, json, os, re, shutil, sys, urllib.parse, urllib.request
    source = urllib.request.url2pathname(urllib.parse.urlsplit(sys.argv[-1]).path)
    profile = [a.split("=", 1)[1] for a in sys.argv if a.startswith("--user-data-dir=")][0]
    if os.listdir(profile):
        sys.exit("the profile is not empty")
    open(os.path.join(profile, "used"), "w").close()
    if os.environ.get("FAKE_RUNS"):
        with open(os.environ["FAKE_RUNS"], "a+") as runs:
            runs.write("run\\n")
            runs.seek(0)
            count = len(runs.readlines())
            if "--dump-dom" in sys.argv and count == int(os.environ.get("FAKE_SILENT_RUN", "0")):
                sys.exit(print("<html></html>"))
            if count == int(os.environ.get("FAKE_FAILED_RUN", "0")):
                for out in [a.split("=", 1)[1] for a in sys.argv if a.startswith("--print-to-pdf=")]:
                    open(out, "w").write("of the run that failed")
                print("of the run that failed")
                sys.exit("Teardown watchdog expired")
    page = open(source, encoding="utf-8").read()
    level = re.search(r'<body class="[^"]*tight-([0-9])', page)
    level = int(level.group(1)) if level else 0
    links = re.findall('<a href="#([^"]*)" hidden>', page)
    at = {name: page.index(' id="%s"' % name) for name in links}
    cuts = [page.index("<body")] + [page.rfind("<", 0, at[name]) for name in links if name.startswith("page-start-")]
    levels = [int((re.findall('data-tight="([0-9])"', page[cut:after]) or [level])[0]) for cut, after in zip(cuts, cuts[1:] + [len(page)])]
    if os.environ.get("FAKE_LOG"):
        with open(os.environ["FAKE_LOG"], "a") as log:
            log.write(json.dumps(["--dump-dom" in sys.argv, levels, re.findall(r"on page ([0-9?]+)", page)]) + "\\n")
    if "--dump-dom" in sys.argv:
        fence = re.search("const FENCE = '([0-9a-f]{32})'", open(source, encoding="utf-8").read()).group(1)
        said = os.environ.get("FAKE_MEASURE", '{"findings": []}')
        print("<html>" + fence + base64.b64encode(said.encode()).decode() + fence + "</html>" if said else "<html></html>")
        sys.exit()
    shutil.copyfile(source, os.environ["SEEN_PAGE"])
    if os.environ.get("FAKE_FAILS"):
        sys.exit(int(os.environ["FAKE_FAILS"]))
    firsts = [1]
    if not os.environ.get("FAKE_SECTIONS"):
        count = int(os.environ.get("FAKE_PAGES", "1").split(",")[level])
    else:
        for own, pages in zip(levels, os.environ["FAKE_SECTIONS"].split(";")):
            firsts.append(firsts[-1] + int(pages.split(",")[own]))
        count = firsts.pop() - 1
    kids = " ".join("%d 0 R" % (3 + at) for at in range(count))
    objects = ["<</Type /Catalog /Pages 2 0 R>>", "<</Type /Pages /Count %d /Kids [%s]>>" % (count, kids)]
    objects += ["<</Type /Page /MediaBox [0 0 612 792] /Contents %d 0 R /Parent 2 0 R>>" % (3 + count)] * count
    drawn = ".24 0 0 -.24 0 792 cm\\n3.125 0 0 3.125 0 0 cm\\n%s 0 0 %s 0 0 cm\\n" % ((os.environ.get("FAKE_SCALE", "3.125"),) * 2)
    objects.append("<</Length %d>> stream\\n%s\\nendstream" % (len(drawn), drawn))
    objects.append("<</Producer (Skia/PDF m%s)>>" % os.environ.get("FAKE_VERSION", "140"))
    on = {name: max(first for first, cut in zip(firsts, cuts) if cut <= at[name]) if len(firsts) > 1 else 1 for name in links}
    if os.environ.get("FAKE_RESTLESS"):  # each number the text shows moves its element to another page
        on = dict.fromkeys(links, 1 if "on page 2" in page else 2)
    objects.append("<<%s>>" % " ".join("/%s [%d 0 R /XYZ 0 700 0]" % (name, 2 + on[name]) for name in links))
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


def processor_time():
    """The seconds the finished programs of this test took of the processor: other work of the machine does not count."""
    used = os.times()
    return used.children_user + used.children_system


def page_text(page):
    """What a reader gets of a page, without its styles."""
    return " ".join(html.unescape(re.sub("(?s)<style>.*?</style>|<[^>]*>", " ", page)).split())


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
        for name, drawing in (("wide.svg", WIDE), ("broken.svg", WIDE.replace("/>", ">"))):
            if name in text:
                (folder / name).write_text(drawing, encoding="utf-8")
        source = folder / "doc.html"
        source.write_text(text, encoding="utf-8")
        result = subprocess.run(
            [sys.executable, "-I", str(script), str(source), "--browser", str(browser or cls.fake), *map(str, args)],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, encoding="utf-8",
            env=dict(os.environ, TMPDIR=str(cls.temporary), SEEN_PAGE=str(cls.seen), **env))
        result.folder = folder
        return result

    @classmethod
    def config(cls, brand="org-a", files=(), **changes):
        """An XDG_CONFIG_HOME with one brand profile, the neutral one with `changes`."""
        home = cls.new_folder()
        folder = home / "hive/brands" / brand
        folder.mkdir(parents=True)
        (folder / "brand.json").write_text(json.dumps(dict(PROFILE, **changes)), encoding="utf-8")
        for name, data in dict(files).items():
            (folder / name).write_bytes(data if isinstance(data, bytes) else data.encode("utf-8"))
        return str(home)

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
            "repeated id": ('<p id="one">x</p><p id="one">x</p>', 'id="one" is already on line %d' % (BODY_LINE + 1)),
        })

    def test_the_ids_the_program_uses(self):
        self.refuse({name: ('<p id="%s">x</p>' % name, 'id="%s" is one the program uses' % name)
                     for name in ("arrow", "arrow-warn", "arrow-main", "arrow-soft", "page-start-2")})

    def test_a_document_of_parts(self):
        inner = COVER.replace('<div class="masthead"><p><b>Quote</b></p></div>', "")
        part = lambda name, cover=inner, body="<p>x</p>": '<section class="part" data-name="%s">\n%s%s\n</section>\n' % (name, cover, body)
        first, loose = part("Production", COVER), "outside the parts"
        for name, body, line, said in (
                ("without a name", first + '<section class="part">\n%s</section>' % inner, 5, ('<section class="part"> needs data-name', "1 to 30 characters")),
                ("an empty name", first + part("  "), 5, ('data-name="', "1 to 30 characters")),
                ("a long name", first + part("P" * 31), 5, ('data-name="', "1 to 30 characters")),
                ("something before", "<p>x</p>\n" + first, 1, ("<p>", loose)),
                ("something between", first + "<h2>x</h2>\n" + part("Test"), 5, ("<h2>", loose)),
                ("a text between", first + "loose\n" + part("Test"), 6, ("a text", loose)),
                ("inside something", "<div>\n%s</div>" % first, 2, ("belongs at the top of the document",)),
                ("without its cover", first + part("Test", "<p>x</p>\n" + inner), 5, ('<section class="part"> does not start with its cover',)),
                ("a cover that is not its first element", first + part("Test", "<p>x</p>\n" + inner), 7, ("one first in each part",)),
                ("another masthead", first + part("Test", COVER), 6, ("only the first cover has a masthead",)),
                ("the first without masthead", part("Test"), 2, ('needs one <div class="masthead">',)),
                ("the second without its title", first + part("Test", '<header class="cover"></header>\n'), 6, ("the cover needs its <h1>",)),
                ("a new page deep in a part", part("Test", COVER, '<div><h2 class="new-page">x</h2></div>'), 3, ("cannot take new-page inside", "directly inside the part"))):
            with self.subTest(name):
                self.assertRefused(content(body, cover=""), BODY_LINE - 2 + line, *said)
        self.assertEqual(self.print_it(content(first + part("Test") + '<h2 class="new-page">x</h2>', cover="")).returncode, 0)

    def test_the_lanes_of_a_change_and_its_phases(self):
        lanes = '<div class="schedule lanes" data-periods="%d">\n<div class="schedule-row">%s<span class="block" data-from="1" data-to="2">A</span></div>\n</div>\n'
        phases = '<ol class="phases"%s><li><b>Raise</b>x</li></ol>'
        self.refuse({"too many": (phases % ' data-cols="7"', 'data-cols="7"', "1 to 6")})
        for name, body, line, said in (
                ("periods that are not twice the phases", lanes % (8, "") + phases % ' data-cols="5"', 4, ("data-periods", "is 8", "allowed: 10, twice its 5 phases")),
                ("the phases the look takes", lanes % (8, "") + phases % "", 4, ("allowed: 10, twice its 5 phases",)),
                ("a row with a name", lanes % (10, "<b>Web app</b>"), 2, ('<div class="schedule-row">', "holds only blocks")),
                ("a row with a text", lanes % (10, "Web app"), 2, ("holds only blocks",))):
            with self.subTest(name):
                self.assertRefused(content(body), BODY_LINE - 1 + line, *said)
        for name, body in (("both agree", lanes % (8, "") + phases % ' data-cols="4"'), ("phases on their own", phases % ' data-cols="3"'),
                           ("another schedule", '<div class="schedule" data-periods="8"><div class="schedule-row"><b>x</b><span class="block" data-from="1" data-to="2">A</span></div></div>' + phases % ' data-cols="3"')):
            with self.subTest(name):
                result = self.print_it(content(body))
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_the_facts_of_a_cover(self):
        facts = lambda count: '<div class="facts">%s</div>' % ('<div><p class="value">1</p></div>' * count)
        for count, code in ((2, 2), (3, 0), (4, 0), (5, 2)):
            with self.subTest(count):
                result = self.print_it(content(facts(2), cover=COVER.replace("</header>", '<div class="strip">%s</div></header>' % facts(count))))
                self.assertEqual(result.returncode, code, result.stderr)
                if code:
                    self.assertIn('<div class="facts">: has %d columns; allowed: 3 to 4' % count, result.stderr)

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
                start = processor_time()
                result = self.print_it(content(body))
                self.assertIn(result.returncode, (2, 5), result.stderr[:500])
                self.assertLess(processor_time() - start, 5)

    def test_images_that_are_not_a_file_of_the_folder(self):
        folder = self.new_folder()
        (folder.parent / "outside.png").write_bytes(PNG)
        (folder / "linked.png").symlink_to(folder.parent / "outside.png")
        (folder / "renamed.png").write_text("not an image")
        (folder / "notes.txt").write_text("private")
        whole = {"half.png": LARGE_PNG, "half.jpg": jpeg(), "half.webp": b"RIFF\x5c\0\0\0WEBP" + b"x" * 88}
        for name, data in whole.items():
            (folder / name).write_bytes(data[:len(data) // 2])
        (folder / "bare.svg").write_text("<svg viewBox='0 0 9 9'><path d='M0 0h9v9z'/></svg>")
        live = {"text.svg": "<g><text\n y='9'>Org</text></g>", "prefix.svg": "<x:text xmlns:x='http://www.w3.org/2000/svg'>Org</x:text>",
                "page.svg": "<foreignObject><p xmlns='http://www.w3.org/1999/xhtml'>Org</p></foreignObject>", "inner.svg": "<image href='data:image/svg+xml;base64,AAAA'/>"}
        for name, shape in live.items():
            (folder / name).write_text(SVG % ("9 9", shape))
        for source, why in {"../outside.png": "outside that folder", "linked.png": "outside that folder",
                            **dict.fromkeys(whole, "cut short"), "bare.svg": "xmlns", **dict.fromkeys(live, "outlines"),
                            str(folder.parent / "outside.png"): "absolute path", "https://example.com/x.png": "address",
                            "data:image/png;base64,AAAA": "address", "renamed.png": "not the kind of image",
                            "notes.txt": "another extension", "absent.png": "does not exist"}.items():
            with self.subTest(source):
                self.assertRefused(content('<p><img src="%s" alt=""></p>' % source), BODY_LINE, "<img src=", why,
                                   "allowed: a PNG, JPEG, WebP or SVG file inside the folder", folder=folder)

    def test_images_that_add_up_to_more_than_a_document_can_send(self):
        folder = self.new_folder()
        for name, size in (("photo.png", 15), ("scan.png", 41)):
            (folder / name).write_bytes(PNG[:8] + b"\0" * size * 10 ** 6 + b"IEND")
        photo = '<img src="photo.png" alt="">'
        self.assertRefused(content("<p>%s</p>\n<p>%s</p>" % (photo * 2, photo)), BODY_LINE + 1, "photo.png", "add up to 45 MB", "40 MB", folder=folder)
        self.assertRefused(content('<p><img src="scan.png" alt=""></p>'), BODY_LINE, "scan.png", "41 MB", "40 MB", folder=folder)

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
            "fewer labels than periods": (schedule % '<div class="schedule-head"><span>1</span><span>2</span></div>', '<div class="schedule-head">: has 2 labels', "8 periods"),
            "a label outside its element": (schedule % ('<div class="schedule-head">1%s</div>' % ("<span></span>" * 8)), '<div class="schedule-head">: has 9 labels', "8 periods"),
            "blocks that share a period": (schedule % '<div class="schedule-row"><span class="block" data-from="3" data-to="6">x</span><span class="block" data-from="1" data-to="3">x</span></div>',
                                           '<div class="schedule-row">: ', "data-from 3 is inside the block before it, 1 to 3"),
            "periods over one another": (timeline % '<div class="track"><span class="period" data-from="2026-10-12" data-to="2026-11-20"></span><span class="period open" data-from="2026-11-01" data-to="2026-12-20"></span></div>',
                                         '<div class="track">: ', "data-from 2026-11-01 is inside the period before it, 2026-10-12 to 2026-11-20"),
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

    def test_parts_that_the_look_would_leave_without_their_place(self):
        self.refuse({
            "a group of wires": ('<figure><svg viewBox="0 0 700 90" role="img" aria-label="x"><g class="wire"><path d="M160 40H300"/></g></svg></figure>',
                                 '<g class="wire"> cannot take wire, which goes on <line>, <path> or <polyline>'),
            "a mark that is not a circle": ('<figure><svg viewBox="0 0 700 90" role="img" aria-label="x"><rect class="mark" width="9" height="9"/></svg></figure>',
                                            '<rect class="mark"> cannot take mark, which goes on <circle>'),
            "units in a paragraph": ('<p class="units"><span data-count="2"><b>2 h</b>x</span></p>', "<span> cannot be a part of units", "<div>"),
            "shares in a list": ('<ul class="share-bar"><li data-share="1">x</li></ul>', "<li> cannot be a part of share-bar", "<div>"),
            "payments that are not a list": ('<div class="schedule" data-periods="8"><div class="milestones"><p data-at="1">x</p></div></div>', "<p> cannot be a part of milestones", "<li>"),
            "a piece that is not a section": ('<div class="requirements"><div><h3>x</h3></div></div>', "<div> cannot be a part of requirements", "<section>"),
            "cards that are not a list": ('<div class="cards"><p>x</p></div>', "<p> cannot be a part of cards", "<li>"),
            "content of segments": ('<div class="segments" data-done="1" data-total="2"><i>x</i></div>', '<div class="segments">: ', "draws its pieces"),
            "dates out of the box of their timeline": ('<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><div class="timeline-head"><span data-on="2026-10-12">Oct 12</span></div></div>',
                                                       '<div class="timeline-head">: ', "one <div>"),
            "a timeline whose head says nothing": ('<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><div class="timeline-head"></div></div>', '<div class="timeline-head">: ', "one <div>"),
            "dates in two boxes": ('<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><div class="timeline-head"><div><span data-on="2026-10-12">x</span></div><div><span data-on="2026-11-12">x</span></div></div></div>',
                                   '<div class="timeline-head">: ', "one <div>"),
        })

    def test_a_row_without_one_of_its_cells(self):
        row = '<div class="timeline-row"><p class="timeline-name">x</p><div class="track">x</div>%s<span class="state">x</span></div>\n'
        line = '<div class="timeline" data-start="2026-10-12" data-end="2027-01-08">\n%s</div>'
        item = '<li class="item">%s<div>x</div></li>\n'
        table = "<table><tbody>\n<tr><td>x</td><td>x</td><td>x</td></tr>\n%s</tbody></table>"
        for name, wrong, right, at, said in (
                ("timeline", line % (row % '<p class="figure">1</p>' + row % ""), line % (row % '<p class="figure">1</p>' + row % '<p class="figure"></p>'), 2,
                 '<div class="timeline-row">: has 3 cells and another row of its list has 4'),
                ("table", table % "<tr><td>x</td><td>x</td></tr>\n", table % '<tr><td>x</td><td colspan="2">x</td></tr>\n', 2, "<tr>: fills 2 columns and another row of its table fills 3"),
                ("table with a cell of two rows", table % '<tr><td rowspan="2">x</td><td>x</td><td>x</td></tr>\n<tr><td>x</td></tr>\n',
                 table % '<tr><td rowspan="2">x</td><td>x</td><td>x</td></tr>\n<tr><td>x</td><td>x</td></tr>\n<tr><td>x</td><td>x</td><td>x</td></tr>\n', 3, "<tr>: fills 2 columns")):
            with self.subTest(name):
                self.assertRefused(content(wrong), BODY_LINE + at, said, "leave the cell empty instead of leaving it out")
                result = self.print_it(content(right))
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_an_item_starts_with_its_code(self):
        wrong = {"no code": "<div>x</div>", "a text first": 'Load <span class="code">ABC-61</span>', "only text": "Two <b>bold</b> words", "nothing": ""}
        self.refuse({name: ('<ul class="items"><li class="item">%s</li></ul>' % inner, '<li class="item">: does not start with its code', '<span class="code"></span>')
                     for name, inner in wrong.items()})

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

    def test_a_part_starts_where_the_one_before_it_ends(self):
        row = '<div class="schedule" data-periods="8"><div class="schedule-row"><b>x</b><span class="block" data-from="1" data-to="3">x</span><span class="block" data-from="4" data-to="6">x</span></div></div>'
        track = '<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><div class="track"><span class="period" data-from="2026-10-12" data-to="2026-11-20"></span>' \
                '<span class="period open" data-from="2026-11-20" data-to="2026-12-20"></span></div></div>'
        titles = '<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><div class="timeline-head"><div><span data-on="2026-10-12">x</span></div><p class="label">Closes</p><p class="label">Reviewed</p></div></div>'
        result = self.print_it(content(row + track + titles))
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_a_photo_keeps_its_turn_and_nothing_else_its_camera_wrote(self):
        turned = b"MM\0*\0\0\0\x08\0\2" + struct.pack(">HHIHH", 0x112, 3, 1, 6, 0) + struct.pack(">HHII", 0x10E, 2, 7, 38) + b"\0\0\0\0PRIVATE"
        photo = jpeg((0xE0, b"JFIF\0\1\1\0\0\1\0\1\1\1RGB"), (0xE1, b"Exif\0\0" + turned), (0xE1, b"http://ns.adobe.com/xap/1.0/\0PRIVATE"), (0xE2, b"MPF\0PRIVATE"),
                     (0xE2, b"ICC_PROFILE\0\1\1kept"), (0xED, b"Photoshop 3.0\0PRIVATE"), (0xFE, b"PRIVATE"), after=jpeg() + b"ftypmp42 PRIVATE" * 99)
        folder = self.new_folder()
        (folder / "photo.jpg").write_bytes(photo)
        result = self.print_it(content('<p><img src="photo.jpg" alt="Room"></p>'), folder=folder)
        self.assertEqual(result.returncode, 0, result.stderr)
        printed = base64.b64decode(re.search("data:image/jpeg;base64,([^\"]*)", self.seen.read_text(encoding="utf-8")).group(1))
        self.assertNotRegex(printed, b"PRIVATE|RGB")
        self.assertIn(b"ICC_PROFILE\0\1\1kept", printed)
        self.assertIn(b"Exif\0\0MM\0*\0\0\0\x08\0\1" + struct.pack(">HHIHH", 0x112, 3, 1, 6, 0), printed)
        image = jpeg()[2:]
        self.assertTrue(printed.endswith(image), "the image itself changed")
        self.assertEqual(printed.count(b"\xff\xd9"), 1)

    def test_a_payment_stands_under_its_dot_and_narrower_ones_stand_alike(self):
        cases = {(8, 4, 0): ["at-end", None, "at-start"], (0, 4): ["at-start", None], (6,): [None], (): [],
                 (2, 4, 6): [None] * 3, (0, 2, 4): ["at-start"] * 3, (4, 6, 8): ["at-end"] * 3}
        for places, sides in cases.items():
            with self.subTest(places):
                result = self.print_it(content('<div class="schedule" data-periods="8"><ul class="milestones">%s</ul></div>' % "".join('<li data-at="%d">x</li>' % at for at in places)))
                self.assertEqual(result.returncode, 0, result.stderr)
                items = re.findall("<li data-at[^>]*>", self.seen.read_text(encoding="utf-8"))
                self.assertEqual([re.search('class="([^"]*)"', item).group(1) if "class" in item else None for item in items], sides)

    def test_bars_that_are_all_zero_print(self):
        result = self.print_it(content('<div class="column-chart"><div data-value="0"><b>0</b>Nov</div></div>'))
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_a_text_with_a_code_stays_one_part_of_a_flexible_box(self):
        result = self.print_it(content('<div class="schedule" data-periods="2"><div class="schedule-row"><b>x</b>'
                                       '<span class="block" data-from="1" data-to="2">Search ABC-61 now</span></div></div>'))
        self.assertEqual(result.returncode, 0, result.stderr)
        block = re.search('(?s)<span class="block"[^>]*>(.*?)</span>', self.seen.read_text(encoding="utf-8")).group(1)
        self.assertRegex(block, r"^<(\w+)>Search <[^>]+>ABC-61</\w+> now</\1>$")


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
        self.assertRegex(result.stderr, "pages, allowed: 2\n  the document: 3 [(]spacing level 4 of 4[)], 6 with the normal spacing")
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

    def test_a_browser_that_fails_once_is_run_again(self):
        for name, failed in (("printing", {"FAKE_FAILED_RUN": "1"}), ("measuring", {"FAKE_FAILED_RUN": "2"}), ("no measure", {"FAKE_SILENT_RUN": "2"})):
            with self.subTest(name):
                before, runs = set(self.temporary.iterdir()), self.new_folder() / "runs"
                result = self.print_it(content("<p>x</p>"), FAKE_RUNS=str(runs), **failed)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(len(runs.read_text().splitlines()), 3)
                self.assertEqual(len(page_sizes(result.folder / "doc.pdf")), 1)
                self.assertEqual(set(self.temporary.iterdir()), before)

    def test_a_browser_that_always_fails_is_run_twice(self):
        runs = self.new_folder() / "runs"
        result = self.print_it(content("<p>x</p>"), FAKE_RUNS=str(runs), FAKE_FAILS="7")
        self.assertEqual(result.returncode, 4)
        self.assertIn("the browser exited with code 7", result.stderr)
        self.assertEqual(len(runs.read_text().splitlines()), 2)

    def test_a_run_that_is_stopped_leaves_no_browser_and_no_temporary_file(self):
        requirements = SKILL / "scripts/print_prd.py"
        for name, script, sent, code, ignored in (("stopped", SCRIPT, signal.SIGTERM, 143, False), ("its terminal closed", SCRIPT, signal.SIGHUP, 129, False),
                                                  ("two PDFs", requirements, signal.SIGTERM, 143, False),
                                                  ("kept after its terminal", SCRIPT, signal.SIGHUP, 143, True)):
            with self.subTest(name):
                folder, before = self.new_folder(), set(self.temporary.iterdir())
                source, started = folder / "doc.html", folder / "started"
                source.write_text(content("<p>x</p>"), encoding="utf-8")
                slow = self.browser_script("slow-browser", "#!/bin/sh\necho $$ > '%s'\nexec sleep 30\n" % started)
                run = subprocess.Popen([sys.executable, "-I", str(script), str(source), "--browser", str(slow)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                       env=dict(os.environ, TMPDIR=str(self.temporary)), preexec_fn=(lambda: signal.signal(signal.SIGHUP, signal.SIG_IGN)) if ignored else None)
                for _ in range(600):
                    if started.exists() and started.read_text().strip():
                        break
                    time.sleep(.05)
                run.send_signal(sent)
                if ignored:
                    time.sleep(.5)
                    self.assertIsNone(run.poll(), "nohup keeps a program running")
                    run.terminate()
                self.assertEqual(run.wait(timeout=30), code)
                with self.assertRaises(ProcessLookupError):
                    os.kill(int(started.read_text()), 0)
                self.assertEqual(set(self.temporary.iterdir()), before)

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
                  "the id nearest to a wrong one": content('<p id="org-a-plan">x {{p:org-b-plan}}</p>'),
                  "a label that starts as an address of the page": content('<p><svg viewBox="0 0 9 9" aria-label="#Org-A"></svg></p>'),
                  "content that is not allowed": content('<p class="org-a">x</p>')}
        self.assertEqual(self.print_it(content("<p>x</p>", lang="en-secret"), "--forbid", "secret", browser=self.top / "absent").returncode, 5)
        for name, text in places.items():
            with self.subTest(name):
                result = self.print_it(text, "--forbid", "unused", "org-a", browser=self.top / "absent")
                refused = name == "content that is not allowed"
                self.assertEqual(result.returncode, 2 if refused else 5, result.stderr)
                self.assertIn("line %d: " % BODY_LINE if refused else "--forbid, item 2", result.stderr)
                self.assertNotIn("org-a", (result.stdout + result.stderr).lower())
                self.assertEqual([path.name for path in result.folder.iterdir()], ["doc.html"], "a printable page was left")

    def test_a_private_term_in_the_name_of_a_part_stops_the_run(self):
        for name in ("Org-A", "# Org-A"):
            with self.subTest(name):
                part = '<section class="part" data-name="%s">%s</section>' % (name, COVER)
                result = self.print_it(content(part, cover=""), "--forbid", "org-a", browser=self.top / "absent")
                self.assertEqual(result.returncode, 5, result.stderr)
                self.assertRegex(result.stderr, r'line %d, data-name of <section class="part">' % (BODY_LINE - 1))
                self.assertNotIn("org-a", (result.stdout + result.stderr).lower())

    def test_two_hundred_findings_fit_the_output_and_the_file_it_names_has_them_all(self):
        body = "\n".join('<p class="note">Example Person wrote line %d of this text.</p>' % at for at in range(200))
        result = self.print_it(content(body), "--forbid", "Example Person")
        self.assertEqual(result.returncode, 5)
        self.assertLessEqual(len((result.stdout + result.stderr).encode("utf-8")), 8000)
        self.assertIn("200 findings in 1 check", result.stderr)
        full = Path(re.search(r"The whole list is in (.*)", result.stderr).group(1)).read_text(encoding="utf-8")
        for at in range(200):
            self.assertIn("line %d, <p class=\"note\">" % (BODY_LINE + at), full)

    def test_a_success_names_the_page_an_earlier_run_left(self):
        folder = self.new_folder()
        self.assertEqual(3, self.print_it(content("<p>x</p>"), folder=folder, browser=self.top / "absent").returncode)
        self.assertIn("still there from an earlier run: %s" % (folder / "doc.print.html"), self.print_it(content("<p>x</p>"), folder=folder).stdout)
        self.assertNotIn("earlier run", self.print_it(content("<p>x</p>")).stdout)

    def test_the_figures_no_source_says_inform_and_stop_nothing(self):
        source = self.new_folder() / "notes.md"
        source.write_text("It takes 40 hours, until 2026-10-07.\n", encoding="utf-8")
        body = '<p>It takes 40 h, or 75 h with <a href="mailto:team@example.com?subject=ticket%20120">help</a>.</p>\n<p>81</p>\n<p>Until Oct 9, 2026. Paid 40 h.</p>'
        said = ("Document: 4 figures and dates read, 3 in no source. This only informs; say where each one comes from, such as a sum, and correct any that has no origin.\n"
                "date, 1:\n  line %d, <p>: “Oct 9, 2026” in “Until Oct 9, 2026. Paid 40 h.”\nfigure, 2:\n  line %d, <p>: “75 h” in “It takes 40 h, or 75 h with help.”\n"
                "  line %d, <p>: “81”\nSources: 2 facts read, 1 not" % (BODY_LINE + 2, BODY_LINE, BODY_LINE + 1))
        for name, result, code in (("a PDF", self.print_it(content(body), "--source", source), 0),
                                   ("no browser", self.print_it(content(body), "--source", source, browser=self.top / "absent"), 3),
                                   ("a refusal", self.print_it(content(body + "<p>[Name]</p>"), "--source", source), 5)):
            with self.subTest(name):
                self.assertEqual(code, result.returncode)
                self.assertIn(said, result.stderr if code else result.stdout)
        for body, said in (("<p>40 hours</p>", "Document: 1 figures and dates read, all of them in the sources.\n"), ("<p>x</p>", "Document: no figure or date was found in it.\n")):
            with self.subTest(body):
                self.assertIn(said, self.print_it(content(body), "--source", source).stdout)
        self.assertNotIn("Document:", self.print_it(content(body)).stdout)

    def test_a_figure_or_a_date_ends_where_the_look_sets_a_text_apart(self):
        """The column prints 5 over its label, Nov 16, and the mark of the note prints above the line."""
        source = self.new_folder() / "notes.md"
        source.write_text("Nov 16: 5 tasks. It takes 45 hours.", encoding="utf-8")
        result = self.print_it(content('<div class="column-chart"><div data-value="5"><b>5</b>Nov 16</div></div><p>It takes 45<sup>12</sup> hours.</p>'), "--source", source)
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn("Document: 2 figures and dates read, all of them in the sources.\nSources: 2 facts read, 0 not in the document.", result.stdout)

    def test_a_long_list_of_figures_fits_the_output_and_its_file_has_them_all(self):
        source = self.new_folder() / "notes.md"
        source.write_text("\n".join("The task ABC-%d is still open, and nobody has said when it ends." % at for at in range(100, 400)), encoding="utf-8")
        body = "\n".join("<p>In that month the branch received %d visits, more than the year before.</p>" % at for at in range(1000, 1300))
        for name, more, code in (("delivered", "", 0), ("refused", "<p>[Name]</p>\n" * 200, 5)):
            with self.subTest(name):
                result = self.print_it(content(body + more), "--source", source)
                self.assertEqual(code, result.returncode)
                said = result.stderr if code else result.stdout
                self.assertLessEqual(len(said.encode("utf-8")), 8000)
                self.assertIn("Document: 300 figures and dates read, 300 in no source.", said)
                self.assertIn("Sources: 300 facts read, 300 not in the document.", said)
                full = Path(re.search(r"more lines; all of them are in (.*figures.*)", said).group(1)).read_text(encoding="utf-8")
                self.assertEqual([str(at) for at in range(1000, 1300)], re.findall("“([0-9]{4})” in", full))

    def test_sources_inform_and_stop_nothing(self):
        source = self.new_folder() / "notes.md"
        source.write_text("Kept: ABC-61.\n\nThe task ABC-77 is open.\n", encoding="utf-8")
        result = self.print_it(content("<p>Task ABC-61</p>"), "--source", source)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertRegex(result.stdout, r"Sources: 2 facts read, 1 not in the document")
        without_a_pdf = self.print_it(content("<p>Task ABC-61</p>"), "--source", source, browser=self.top / "absent")
        self.assertEqual(3, without_a_pdf.returncode)
        self.assertRegex(without_a_pdf.stderr, r"Sources: 2 facts read, 1 not in the document")
        self.assertRegex(result.stdout, r"notes\.md:3 “ABC-77”")
        self.assertNotIn("“ABC-61”", result.stdout)
        source.write_text("%s 26 de septiembre de 2026 is the date.\n" % ("word " * 24), encoding="utf-8")
        result = self.print_it(content("<p>x</p>"), "--source", source)
        self.assertRegex(result.stdout, "“26 de septiembre de 2026” in “.*26 de septiembre de 2026.*”")
        missing = self.print_it(content("<p>x</p>"), "--source", source.with_name("absent.md"))
        self.assertEqual(missing.returncode, 2)


class Rules(Program):
    """The codes of a requirement document that the content cites."""
    PRD = "# T\n\n## Requirements\n\n" + "".join("### R%d · P1 · %s\n\nText.\n\n- Source: Ana\n- Verdict: new\n\n" % one for one in (
        (1, "decided"), (2, "cancelled in version 3, replaced by R1 and R4"), (3, "cancelled"), (4, "decided"), (12, "decided")))

    def cited(self, body, *args, prd=PRD, **options):
        path = self.new_folder() / "prd.md"
        path.write_text(prd, encoding="utf-8")
        return self.print_it(content(body), "--rules", path, *args, **options)

    def test_a_missing_and_a_cancelled_code_are_named_with_their_line(self):
        result = self.cited("<p>It follows R1, R2 and R12.</p>\n<p>And R99, <b>R3</b> and R2-R4.</p>")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn("Rules: 6 codes read, 1 not in the requirement document and 2 cancelled. This only informs.", result.stdout)
        for said in ("line %d, <p>: R2, cancelled in version 3, replaced by R1, R4" % BODY_LINE, "line %d, <p>: R99, which it does not have" % (BODY_LINE + 1),
                     "line %d, <p>: R3, cancelled\n" % (BODY_LINE + 1), "line %d, <p>: R2, cancelled" % (BODY_LINE + 1)):
            self.assertIn(said, result.stdout)
        self.assertNotRegex(result.stdout, r": R(1|4|12)\b")

    def test_what_only_looks_like_a_code_is_none(self):
        for body in ("<p>R2-D2, PR99, R2D2, R99a, R099, r99, R 99, docs/R99.md, R99.pdf, R99.5, #R99, AR-R99, R99-A, R1-99-A and R1 - 99 rooms.</p>",
                     '<p><a href="https://a.example/R99?x=R98">the page</a> and https://a.example/R99/R98, a.example/R99</p>'):
            with self.subTest(body):
                self.assertNotIn("R99, which", self.cited(body).stdout)

    def test_codes_in_every_text_of_the_reader_count(self):
        for body in ("<p>(R99)</p>", "<p>R1/R99</p>", "<p>R1–R99</p>", "<p>R1-99</p>", "<p>R1–99</p>", "<p>R99—the old one</p>", "<p>R99–the old one</p>", "<p>R99.</p>", "<p>«R99»: x</p>", "<ul><li>R99, x</li></ul>", '<p><a href="https://a.example/x">R99</a></p>'):
            with self.subTest(body):
                self.assertIn("R99, which it does not have", self.cited(body).stdout)

    def test_a_document_without_problems_says_so(self):
        self.assertIn("Rules: 2 codes read, all in force.", self.cited("<p>R1 and R4, R1 again</p>").stdout)

    def test_it_shares_the_limit_of_the_sources_and_goes_with_a_refusal(self):
        source = self.new_folder() / "notes.md"
        source.write_text("\n".join("ABC-%d is open." % at for at in range(100, 400)), encoding="utf-8")
        body = "".join("<p>See R%d.</p>\n" % at for at in range(100, 140))
        result = self.cited(body, "--source", source)
        self.assertLess(len(result.stdout.encode("utf-8")), 3000)
        self.assertIn("R100, which it does not have", result.stdout)
        self.assertRegex(result.stdout, "[0-9]+ more lines; all of them are in ")
        refused = self.cited("<p>R99 and [Name]</p>")
        self.assertEqual(5, refused.returncode)
        self.assertIn("R99, which it does not have", refused.stderr)

    def test_a_document_that_cannot_be_read_is_a_wrong_use(self):
        strange = self.cited("<p>R1</p>", prd=self.PRD + "### \n\n## \n\nIt cites R%s.\n\n### R%s · P1 · decided\n\nText.\n" % ("1" * 5000, "1" * 5000))
        self.assertIn("Rules: 1 code read, all in force.", strange.stdout, strange.stderr)
        for prd, said in (("# T\n\nNo rules.\n", "has no rule"), (None, "cannot read")):
            with self.subTest(said):
                result = self.cited("<p>x</p>", prd=prd) if prd else self.print_it(content("<p>x</p>"), "--rules", self.new_folder() / "absent.md")
                self.assertEqual(2, result.returncode)
                self.assertIn(said, result.stderr)

    def test_a_private_term_of_the_requirement_document_is_not_repeated(self):
        result = self.cited("<p>R2</p>", "--forbid", "zeta", prd=self.PRD.replace("version 3", "version zeta"))
        self.assertIn("R2, cancelled", result.stdout)
        self.assertNotIn("zeta", result.stdout)


# A part of each component whose first <b> is a line of its own, with another one that cuts a code of its text.
TWO_BOLDS = {
    "steps of a cycle": '<ul class="flow-steps">%s</ul>' % ("<li><b>x</b>AB<b>C-90</b></li>" * 3),
    "shares": '<div class="share-bar"><div data-share="9"><b>x</b>AB<b>C-90</b></div></div>',
    "units": '<div class="units"><div data-count="2"><b>x</b>AB<b>C-90</b></div></div>',
    "column chart": '<div class="column-chart"><div data-value="9"><b>x</b>AB<b>C-90</b></div></div>',
    "milestones": '<div class="schedule" data-periods="4"><ul class="milestones"><li data-at="0"><b>x</b>AB<b>C-90</b></li></ul></div>',
    "phases": '<ol class="phases"><li><b>x</b>AB<b>C-90</b></li></ol>',
    "severity": '<div class="severity"><div><p class="label"><b>x</b>AB<b>C-90</b></p></div><ul class="cards"><li><span class="key">F1</span><span class="page">1</span></li></ul></div>',
}


class GluedTexts(Program):
    def test_a_part_the_look_sets_apart_is_a_word_of_its_own(self):
        """Each code touches in the file a text that prints away from it; AB and C-90 print as one word."""
        places = {
            "item": '<ul class="items"><li class="item"><span class="code">ABC-10</span>Two tutors</li><li class="item"><span class="code">x</span><div>Load<small>ABC-11</small></div></li></ul>',
            "timeline": ('<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><div class="timeline-row"><p class="timeline-name">Design<small>ABC-12</small></p>'
                         '<div class="track"><b>ABC-13</b><b>ABC-14</b></div><b>ABC-33</b><span>ABC-15</span></div></div>'),
            "column chart": '<div class="column-chart"><div data-value="9"><b>ABC-16</b>Nov 16</div></div>',
            "parts": '<div class="share-bar"><div data-share="9"><b>ABC-17</b>One</div></div><div class="units"><div data-count="2"><b>ABC-18</b>One</div></div>',
            "steps of a cycle": '<ul class="flow-steps">%s</ul>' % ("<li><b>ABC-19</b>One</li>" * 3),
            "schedule": '<div class="schedule" data-periods="4"><div class="schedule-row"><b>ABC-20</b><span class="block" data-from="1" data-to="4">One</span></div><ul class="milestones"><li data-at="0"><b>ABC-21</b>One</li></ul></div>',
            "comparison": '<div class="compare"><div><p class="value"><s>ABC-22</s><em>to</em>ABC-23</p></div></div>',
            "heading of an area": '<div class="scope"><section><h3>Web app<span>ABC-24</span></h3><p>x</p></section></div>',
            "count of a heading": '<h2>Scope<span class="count">ABC-25</span></h2>',
            "legend": '<p class="legend"><i class="done"></i>ABC-26<i class="open"></i>open<b>ABC-27</b></p>',
            "table": '<table><tbody><tr><td>Load<small>ABC-28</small></td></tr></tbody></table>',
            "choices": '<div class="choices"><span>ABC-29</span><span>One</span></div>',
            "feet and rows": '<div class="tiles"><div class="tile"><h3>x</h3><div class="tile-foot"><b>ABC-30</b><span>One</span></div></div></div><div class="heading-row"><span>ABC-31</span><b>One</b></div>',
            "requirements": '<div class="requirements"><section><h3><span class="key">ABC-34</span>Load<small>ABC-35</small></h3></section></div>',
            "phases": '<ol class="phases"><li><b>ABC-36</b>One</li></ol>',
            "severity": '<div class="severity"><div><p class="label"><b>ABC-37</b>one</p></div><ul class="cards"><li><span class="key">ABC-38</span><span class="page">1</span></li></ul></div>',
            "index": '<ul class="index"><li><span class="key">ABC-39</span><span>One</span><span class="page">1</span></li></ul>',
            "finding": '<section class="finding"><div><span class="key">ABC-40</span>One</div><div><p>One<span class="evidence">ABC-41</span></p></div></section>',
            "evidence": '<table><tbody><tr><td>One<span class="evidence">ABC-42</span></td></tr></tbody></table>',
            "masthead": "", "one word": "<p>AB<b>C-90</b></p>"}
        source = self.new_folder() / "notes.md"
        cover = COVER.replace("<p><b>Quote</b></p>", "<b>ABC-32</b><span>Quote</span>")
        for name, body in places.items():
            with self.subTest(name):
                codes = re.findall("ABC-[0-9]+", body if body else cover) or ["ABC-90"]
                source.write_text("\n".join(sorted(set(codes))), encoding="utf-8")
                result = self.print_it(content(body or "<p>x</p>", cover=cover), "--source", source)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn("%d facts read, 0 not in the document" % len(set(codes)), result.stdout)

    def test_a_bold_word_inside_the_text_of_a_part_does_not_cut_a_code(self):
        source = self.new_folder() / "notes.md"
        source.write_text("ABC-90", encoding="utf-8")
        for name, body in TWO_BOLDS.items():
            with self.subTest(name):
                result = self.print_it(content(body), "--source", source)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn("1 facts read, 0 not in the document", result.stdout)


class Brands(Program):
    """The brand key: what the profile changes of the page, and how its problems and its private terms come out."""

    LOGO, MARK = {"onDark": "logo.svg"}, {"mark": "mark.svg"}
    FILES = {"logo.svg": SVG % ("9 3", "<path d='M0 0h9v3z'/>"), "mark.svg": SVG % ("9 9", "<path d='M8 0h1v1z'/>")}

    def page(self, text, **env):
        result = self.print_it(text, **env)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        return self.seen.read_text(encoding="utf-8")

    def test_only_the_colors_change_without_a_logo(self):
        plain = self.page(content("<p>x</p>"))
        branded = self.page(content("<p>x</p>", issuer=None, brand="org-a"),
                            XDG_CONFIG_HOME=self.config(colors={"deep": "#123456"}, areas=["#5a2d82"]))
        self.assertIn("--deep:#123456", branded)
        self.assertIn("--area-1:#5a2d82", branded)
        self.assertNotIn("#5a2d82", plain)
        self.assertEqual(page_text(branded), page_text(plain))
        self.assertEqual(branded[branded.index("<header"):], plain[plain.index("<header"):])

    def test_each_logo_takes_the_place_of_the_name_or_of_the_drawing(self):
        for name, logos in {"none": {}, "mark": self.MARK, "both": dict(self.LOGO, **self.MARK)}.items():
            with self.subTest(name):
                page = self.page(content("<p>x</p>", issuer="Other name", brand="org-a"), XDG_CONFIG_HOME=self.config(logos=logos, files=self.FILES))
                logo = re.search('<img class="logo"[^>]*>', page)
                self.assertEqual(bool(logo), "onDark" in logos)
                self.assertEqual("Other name" in page_text(page), "onDark" not in logos, "issuer replaces the name in letters")
                if logo:
                    self.assertIn('alt="Example Company"', logo.group())
                    self.assertIn('src="data:image/svg+xml;base64,', logo.group())
                self.assertEqual(bool(re.search('<img class="cover-art"[^>]* alt=""', page)), "mark" in logos)
                self.assertEqual('<svg class="cover-art"' in page, "mark" not in logos)

    def test_a_profile_that_cannot_be_used_comes_out_with_the_other_problems(self):
        cases = {"missing": ("org-b", {}, "there is no brand profile in"), "a path": ("../x", {}, "“../x” is not the name of a profile"),
                 "wrong color": ("org-a", {"colors": {"deep": "#1f2a37", "hi": "red"}}, "colors.hi: “red” is not valid"),
                 "two problems": ("org-a", {"colors": {"deep": "blue"}, "areas": 7}, "areas: is not valid")}
        for name, (brand, changes, said) in cases.items():
            with self.subTest(name):
                self.seen.write_text("not opened")
                result = self.print_it(content('<p class="wrong">x</p>', issuer=None, brand=brand), browser=self.top / "absent", XDG_CONFIG_HOME=self.config(**changes))
                self.assertEqual(result.returncode, 2, result.stderr)
                self.assertRegex(result.stderr, r"(?m)^line 6: .*%s" % re.escape(said))
                self.assertIn("“wrong” is not allowed", result.stderr)
                self.assertEqual(sorted(path.name for path in result.folder.iterdir()), ["doc.html"])

    def test_a_private_term_of_the_profile_stops_the_run_and_never_comes_out(self):
        source = self.new_folder() / "zeta-corp-notes.md"
        source.write_text("Zeta-Corp pays $4,321.00 for ABC-77 and ABC-99.\n", encoding="utf-8")
        long = "x" * 56 + " zeta-corp"  # a cut at 60 characters would leave “zet”
        good = {"privateTerms": ["ABC-99", "zeta-corp"]}
        cases = {
            "text": (content("<p>For Zeta-Corp.</p>"), 5, good), "attribute": (content('<p><a href="https://zeta-corp.example">Site</a></p>'), 5, good),
            "footer": (content("<p>x</p>", footer="Zeta-Corp"), 5, good), "class": (content('<p class="zeta-corp">x</p>'), 2, good),
            "key": (content("<p>x</p>", **{long: "x"}), 2, good),
            "the profile has another problem": (content('<p class="zeta-corp">x</p>'), 2, dict(good, areas=7)),
        }
        cases.update({"the profile: " + key: (content("<p>x</p>"), 2, dict(good, **{key: value})) for key, value in {
            "logos": {"mark": long + ".svg"}, "colors": {"deep": long}, "areas": [long], long: "x"}.items()})
        for name, (text, code, changes) in cases.items():
            with self.subTest(name):
                text = text.replace("issuer: Example Company", "brand: org-a")
                result = self.print_it(text, "--source", source, browser=self.top / "absent", XDG_CONFIG_HOME=self.config(**changes))
                self.assertEqual(result.returncode, code, result.stderr)
                said = result.stdout + result.stderr + "".join(path.read_text(encoding="utf-8") for path in self.temporary.glob("print-report*.txt"))
                self.assertNotRegex(said.lower(), "zet")
                if code == 5:
                    self.assertIn("privateTerms, item 2", result.stderr)
                    self.assertRegex(result.stderr, "Sources: 2 facts read(?s:.*)ABC-77")  # a private code is no fact
                self.assertEqual([path.name for path in result.folder.iterdir()], ["doc.html"])

    def test_a_profile_whose_private_terms_cannot_be_read_stops_the_run_before_the_content(self):
        home = Path(self.config())
        for name, profile in {"not a list": '{"name": "x", "privateTerms": "zeta-corp", "logos": {"mark": "Zeta-Corp.svg"}, "signer": {"zeta-corp": 1}, "zeta-corp": 1}',
                              "not a text": '{"name": "x", "privateTerms": [["zeta-corp"]]}',
                              "not JSON": '{"privateTerms": ["zeta-corp"],}'}.items():
            with self.subTest(name):
                (home / "hive/brands/org-a/brand.json").write_text(profile, encoding="utf-8")
                result = self.print_it(content('<p class="zeta-corp">x</p>', issuer=None, brand="org-a"), "--source", self.top / "zeta-corp.md", XDG_CONFIG_HOME=str(home))
                self.assertEqual(result.returncode, 2)
                self.assertRegex(result.stderr, r"(?m)^line 6: .*brand\.json")
                self.assertIn("The content was not checked", result.stderr)
                self.assertNotIn("zeta", result.stderr.lower())

    def test_a_private_term_in_the_name_of_a_file_never_comes_out(self):
        env = {"XDG_CONFIG_HOME": self.config(privateTerms=["zeta-corp"])}
        text = content("<p>x</p>", issuer=None, brand="org-a")
        inside = self.new_folder() / "zeta-corp"
        inside.mkdir()
        named = self.print_it(text, "--out", self.new_folder() / "quote-zeta-corp.pdf", folder=inside, **env)
        self.assertEqual(named.returncode, 5, named.stderr)
        self.assertRegex(named.stderr, "the name of the PDF: privateTerms, item 1")
        missing = self.print_it(text, "--source", self.top / "zeta-corp.md", **env)
        self.assertEqual(missing.returncode, 2)
        delivered = self.print_it(text, "--out", inside, **env)
        self.assertEqual(delivered.returncode, 0, delivered.stderr)
        self.assertRegex(delivered.stdout, r"(?m)^doc\.pdf · 1 page")
        for result in (named, missing, delivered):
            self.assertNotIn("zeta-corp", (result.stdout + result.stderr).lower())


class Lists(Program):
    def test_each_list_measures_its_own_codes_and_those_of_one_group_of_columns_share(self):
        items = lambda code: '<ul class="items"><li class="item"><span class="code">%s</span><div>x</div></li></ul>' % code
        body = items("A-1") + items("ABCDEF-123") + '<p><span class="code">ABCDEFGHIJ-12345</span></p>'
        body += '<div class="columns"><div>%s</div><div>%s</div></div>' % (items("AB-12"), items("ABC-1234"))
        result = self.print_it(content(body))
        self.assertEqual(result.returncode, 0, result.stderr)
        page = self.seen.read_text(encoding="utf-8")
        self.assertEqual(re.findall('<ul class="items" style="--code:([0-9]+)">', page), ["3", "10", "8", "8"])
        self.assertNotIn("--code", re.search("(?s)<html.*?<header", page).group().split("</style>")[-1])

    def test_an_index_measures_its_longest_key(self):
        index = lambda *keys: '<ul class="index">%s</ul>' % "".join('<li><span class="key">%s</span><span>x</span><span class="page">1</span></li>' % key for key in keys)
        result = self.print_it(content(index("F9", "F10") + index("P003", "P12")))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(re.findall('<ul class="index" style="--code:([0-9]+)">', self.seen.read_text(encoding="utf-8")), ["3", "4"])

    def test_a_sentence_is_one_cell_where_the_look_gives_a_box_to_each_part(self):
        sentence = "Two <b>bold</b> words, <code>ABC-1</code>"
        whole = "Two <b>bold</b> words, <code>[^/]*ABC-1.*?</code>"
        places = {
            "item": ('<ul class="items"><li class="item"><span class="code"></span>%s</li></ul>', '<span class="code"></span><(\\w+)>%s</\\1></li>'),
            "item with a detail": ('<ul class="items"><li class="item"><span class="code"></span>%s<small>x</small></li></ul>', '<span class="code"></span><(\\w+)>%s<small>x</small></\\1></li>'),
            "track": ('<div class="timeline" data-start="2026-10-12" data-end="2027-01-08"><div class="timeline-row"><div class="track">%s</div></div></div>', '<div class="track"><(\\w+)>%s</\\1></div>'),
            "block": ('<div class="schedule" data-periods="4"><div class="schedule-row"><span class="block" data-from="1" data-to="4">%s</span></div></div>', '<span class="block"[^>]*><(\\w+)>%s</\\1></span>'),
            "tile": ('<div class="tiles"><div class="tile"><h3>x</h3>%s</div></div>', '<h3[^>]*>x</h3><(\\w+)>%s</\\1></div>'),
            "heading of an area": ('<div class="scope"><section><h3>%s <span>9 h</span></h3></section></div>', '<h3[^>]*><(\\w+)>%s ?</\\1><span>9\\sh</span></h3>'),
        }
        for name, (body, wanted) in places.items():
            with self.subTest(name):
                result = self.print_it(content(body % sentence))
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertRegex(self.seen.read_text(encoding="utf-8"), wanted % whole)
        self.print_it(content("<p>x</p>", cover=COVER.replace("<p><b>Quote</b></p>", "<b>Quote</b> of October<br>Valid")))
        self.assertRegex(self.seen.read_text(encoding="utf-8"), r"</span><(\w+)><b>Quote</b> of October<br>Valid</\1></div>")


class Parts(Program):
    """A document with a part per environment, and what the program adds to each one."""

    FIRST = '<section class="part" data-name="%s">' + COVER + "<p>x</p></section>"
    SECOND = '<section class="part" data-name="Test"><header class="cover"><h1>Example</h1></header><p>x</p></section>'

    def test_each_part_has_its_pages_and_its_name_beside_the_page_number(self):
        name = 'A "b" </style> c'
        result = self.print_it(content(self.FIRST % name.replace('"', "&quot;").replace("<", "&lt;") + self.SECOND + "<p>End.</p>", cover=""))
        self.assertEqual(result.returncode, 0, result.stderr)
        page = self.seen.read_text(encoding="utf-8")
        self.assertEqual(re.findall('<section class="(part part-[0-9])"', page), ["part part-1", "part part-2"])
        for at, said in ((1, r'"A \22 b\22  \3c /style\3e  c · "'), (2, '"Test · "')):
            own = re.search(r"(?s)@page part-%d\s*\{(.*?)(?=@page|</style>)" % at, page).group(1)
            self.assertRegex(page, r"\.part-%d\s*\{[^}]*\bpage:\s*part-%d\b" % (at, at))
            self.assertRegex(own, r"\bmargin-top:\s*0\s*;")
            self.assertRegex(own, r"@bottom-right\s*\{\s*content:\s*%s[^}]*counter\(page\)" % re.escape(said))
        self.assertEqual(page.count("</style>"), 3)

    def test_only_the_first_cover_has_the_name_and_the_drawing(self):
        mark = {"XDG_CONFIG_HOME": self.config(logos={"mark": "mark.svg"}, files={"mark.svg": SVG % ("9 9", "<path d='M8 0h1v1z'/>")})}
        for name, keys, env in (("neutral", {}, {}), ("with a mark", {"issuer": None, "brand": "org-a"}, mark)):
            with self.subTest(name):
                result = self.print_it(content(self.FIRST % "Production" + self.SECOND, cover="", format="architecture-document", **keys), **env)
                self.assertEqual(result.returncode, 0, result.stderr)
                body = self.seen.read_text(encoding="utf-8").split("<header")
                self.assertEqual([len(re.findall('class="cover-art', cover)) for cover in body[1:]], [1, 0])
                self.assertEqual([cover.count('class="wordmark"') for cover in body[1:]], [1, 0])


class Sections(Program):
    """The spacing of each section, from one page start to the next, and how many times the browser prints."""

    BODY = '<p>The end, on page {{p:end}}.</p><h2 class="new-page">Two</h2><p>x</p><h2 class="new-page">Three</h2><p id="end">x</p>'

    def run_it(self, body, sections, pages, cover=COVER, **env):
        """The result, the runs that print and the ones that measure."""
        log = self.new_folder() / "log"
        result = self.print_it(content(body, cover=cover, pages=pages), FAKE_SECTIONS=sections, FAKE_LOG=str(log), **env)
        runs = [json.loads(line) for line in log.read_text().splitlines()]
        return result, [run for run in runs if not run[0]], [run for run in runs if run[0]]

    def test_only_the_sections_that_need_it_are_tightened(self):
        for name, sections, pages, levels, said in (
                ("the first page", "2,2,2,1,1;3,3,3,3,3;1,1,1,1,1", 5, [3, 0, 0], "5 pages · letter · spacing: page 1 at level 3 of 4, the rest normal"),
                ("no tighter than one level for all", "2,2,2,1,1;8,8,7,7,6;1,1,1,1,1", 9, [3, 2, 0], "9 pages · letter · spacing: page 1 at level 3 of 4, pages 2 to 8 at level 2 of 4, the rest normal"),
                ("the tightest, in six prints", "1,1,1,1,1;4,4,4,4,2;1,1,1,1,1", 4, [0, 4, 0], "4 pages · letter · spacing: pages 2 and 3 at level 4 of 4, the rest normal"),
                ("one section instead of two", "2,2,1,1,1;4,4,2,2,2;2,2,1,1,1", 6, [0, 2, 0], "6 pages · letter · spacing: pages 3 and 4 at level 2 of 4, the rest normal"),
                ("one section although its level is higher", "3,3,3,1,1;4,3,3,2,2;2,1,1,1,1", 5, [3, 3, 0], "5 pages · letter · spacing: page 1 at level 3 of 4, pages 2 and 3 at level 3 of 4, the rest normal"),
                ("levels that add up to less", "4,3,2,2,2;4,3,3,2,2;3,3,3,1,1", 6, [2, 1, 3], "6 pages · letter · spacing: pages 1 and 2 at level 2 of 4, pages 3 to 5 at level 1 of 4, page 6 at level 3 of 4"),
                ("the lowest level", "2,2,2,1,1;2,2,2,2,2;2,1,1,1,1", 5, [0, 0, 1], "5 pages · letter · spacing: page 5 at level 1 of 4, the rest normal"),
                ("all of them", "2,2,1,1,1;2,2,1,1,1;2,2,1,1,1", 3, [2, 2, 2], "3 pages · letter · spacing level 2 of 4")):
            with self.subTest(name):
                result, printed, measured = self.run_it(self.BODY, sections, str(pages))
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.stdout.splitlines(), ["%s · %s" % (result.folder / "doc.pdf", said)])
                self.assertEqual([printed[-1][1], measured[0][1]], [levels, levels])
                self.assertEqual(len(printed), max(levels) + 2)
                end = sum(int(taken.split(",")[level]) for taken, level in list(zip(sections.split(";"), levels))[:2]) + 1
                self.assertEqual([printed[-1][2], measured[0][2]], [[str(end)]] * 2)

    def test_a_document_that_fits_prints_until_its_page_numbers_settle(self):
        result, printed, _ = self.run_it(self.BODY, "1,1,1,1,1;2,2,2,2,2;1,1,1,1,1", "4")
        self.assertIn("spacing level 0 of 4 (normal)", result.stdout)
        # The first print holds the widest number the document can have, so the true ones never take more room.
        self.assertEqual(printed, [[False, [0, 0, 0], ["4"]]])
        result, printed, _ = self.run_it(self.BODY, "1,1,1,1,1;1,1,1,1,1;1,1,1,1,1", "12")
        self.assertEqual([run[2] for run in printed], [["12"], ["3"]])
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_a_document_of_one_section_stops_at_the_first_level_that_fits(self):
        result, printed, _ = self.run_it("<p>x</p>", "3,3,2,2,1", "2")
        self.assertEqual([run[1] for run in printed], [[0], [1], [2]])
        self.assertIn("spacing level 2 of 4", result.stdout)
        self.assertNotIn(' data-tight="', self.seen.read_text(encoding="utf-8").split("</style>")[-1])

    def test_a_document_that_never_fits_is_printed_six_times_at_most(self):
        result, printed, _ = self.run_it(self.BODY, "3,3,3,3,2;2,2,2,2,2;2,2,2,2,2", "5")
        self.assertEqual(result.returncode, 5)
        self.assertIn("in 1 check.", result.stderr)
        self.assertRegex(result.stderr, "the document: 6 [(]spacing level 4 of 4[)], 7 with the normal spacing", result.stderr)
        self.assertLessEqual(len(printed), 6)

    def test_page_numbers_that_never_settle_stop_the_delivery(self):
        log = self.new_folder() / "log"
        result = self.print_it(content('<p id="end">The end, on page {{p:end}}.</p>'), FAKE_PAGES="2", FAKE_RESTLESS="1", FAKE_LOG=str(log))
        self.assertEqual(result.returncode, 5, result.stderr)
        self.assertIn("{{p:end}}: the PDF does not say its page", result.stderr)
        self.assertEqual(len(log.read_text().splitlines()), 7)  # six that print and one that measures

    def test_without_the_places_of_its_sections_one_level_holds_for_all(self):
        result, printed, _ = self.run_it(self.BODY.replace(", on page {{p:end}}", ""), "2,2,1,1,1;1,1,1,1,1;1,1,1,1,1", "3", FAKE_NO_DESTS="1")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(printed[-1][1], [2, 2, 2])

    def test_where_a_section_starts(self):
        parts = Parts.FIRST % "Production" + Parts.SECOND
        for name, cover, body, count in (("parts and what follows them", "", parts + "<p>End.</p><p>x</p>", 3), ("a new page inside a part", "", parts.replace("<p>x</p>", '<p>x</p><h2 class="new-page">x</h2>', 1), 3),
                                         ("inside a block without a class", COVER, '<div><p>x</p><h2 class="new-page">x</h2><p>x</p></div><p>x</p>', 2)):
            with self.subTest(name):
                sections = ";".join(["2,1,1,1,1"] + ["1,1,1,1,1"] * (count - 1))
                result, printed, _ = self.run_it(body, sections, str(count), cover=cover)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(printed[-1][1], [1] + [0] * (count - 1))

    def test_every_block_of_a_tight_section_and_no_other_carries_its_level(self):
        self.run_it('<ul><li>x</li></ul><div><p>x</p><h2 class="new-page">x</h2><p>x</p></div><p>x</p>', "2,1,1,1,1;1,1,1,1,1", "2")
        page = self.seen.read_text(encoding="utf-8")
        self.assertEqual(re.findall('<([a-z0-9]+)[^>]* data-tight="1"', page.split("</style>")[-1]), ["header", "ul", "p"])
        self.assertIn('[data-tight="1"]{ --gap:.86; }', page)


class Measuring(Program):
    """What the program does with the answer of the browser that measured the page."""

    def test_every_failed_check_comes_out_in_one_run(self):
        measured = {"check": "type size", "allowed": "8 pt or more", "found": "7 pt", "text": "Small", "line": BODY_LINE,
                    "tag": "p", "classes": "note title-1 part-1"}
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

    def test_a_pdf_whose_pages_were_made_smaller_is_not_delivered(self):
        past = {"check": "block past the page margin", "allowed": "inside the margins", "found": "200 px past the margin", "text": "", "line": BODY_LINE, "tag": "table", "classes": ""}
        for name, measured, said, unsaid in (("nothing measured", [], "page scale, allowed: 100 %", "margin"), ("its cause measured", [past], "block past the page margin", "page scale")):
            with self.subTest(name):
                result = self.print_it(content("<p>x</p>"), FAKE_SCALE="2.0833335", FAKE_MEASURE=json.dumps({"findings": measured}))
                self.assertEqual(result.returncode, 5, result.stderr)
                self.assertIn("in 1 check.", result.stderr)
                self.assertIn(said, result.stderr)
                self.assertNotIn(unsaid, result.stderr)

    def test_a_browser_that_prints_no_footer_is_a_warning(self):
        for version, warned in (("130", True), ("131", False)):
            with self.subTest(version):
                result = self.print_it(content("<p>x</p>"), FAKE_VERSION=version)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual("prints no footer" in result.stdout, warned)

    def test_a_browser_that_leaves_the_pages_of_a_part_without_margin_is_refused(self):
        parts = Parts.FIRST % "Production" + Parts.SECOND
        for version, body, code in (("129", parts, 5), ("130", parts, 0), ("129", "", 0)):
            with self.subTest(version, parts=bool(body)):
                result = self.print_it(content(body or "<p>x</p>", cover="" if body else COVER), FAKE_VERSION=version)
                self.assertEqual(result.returncode, code, result.stderr)
                if code:
                    self.assertIn("browser, allowed: version 130 or later for a document with parts", result.stderr)
                    self.assertIn("version 129", result.stderr)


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
            '<h2 class="new-page">Second part</h2><div class="scope"><section class="area-1"><h3>Web app <span>120</span></h3></section></div>\n'
            '<div class="requirements"><section><h3><span class="key">P03</span>Load balancer<small>T3, T6</small></h3><p>x</p></section></div>\n<h2 class="new-page" id="terms">Terms</h2><p>x &lt;script&gt;</p>',
            footer='A "footer" </style><script>document.title = 1</script> \\'), folder=folder, **recorded)
        cls.starts = cls.print_it(content(
            Parts.FIRST % "Test" + '<h2 id="after">One</h2><p>{{p:after}} {{p:own}} {{p:inside}}</p><h2 class="new-page" id="own">Two</h2><p>x</p>'
            '<section class="new-page"><h2 id="inside">Three</h2><p>x</p></section>', cover=""), browser=real)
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
        self.assertIn(b"/Title (P03 Load balancer T3, T6)", data)

    def test_a_page_starts_at_one_height_whatever_opens_it(self):
        self.assertEqual(self.starts.returncode, 0, self.starts.stderr)
        tops = {name: float(top) for name, top in re.findall(
            rb"/(own|inside|after)\s*\[[0-9]+ 0 R\s*/XYZ\s+\S+\s+([0-9.]+)", (self.starts.folder / "doc.pdf").read_bytes())}
        self.assertEqual(set(tops), {b"own", b"inside", b"after"})
        self.assertAlmostEqual(tops[b"own"], tops[b"inside"], delta=.5)
        self.assertAlmostEqual(tops[b"own"], tops[b"after"], delta=.5)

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


EDGE = 251  # letters of a footer that fits beside “Page 1 of 1” and not beside “Page 10 of 10”
NOTE = '<p>Before the note.</p>\n<p class="note">A small text under a block.</p>'
ROWS = "<table><tbody>\n<tr><td>One</td><td>x</td></tr>\n<tr><td>Two</td><td>x</td></tr>\n<tr><td>Three</td><td>x</td></tr>\n</tbody></table>"
DRAWING = '<figure><svg viewBox="0 0 %d 100" role="img" aria-label="x">\n<rect class="%s" x="20" y="20" width="%d" height="60"/>\n<text class="name" x="40" y="55">%s</text>\n</svg></figure>'
# Two boxes at the ends of a drawing and one in the middle, over the wires.
WIRES = ('<figure><svg viewBox="0 0 700 130" role="img" aria-label="x">\n%s\n<rect class="box" x="20" y="20" width="100" height="60"/><text class="name" x="40" y="55">Web</text>'
         '<rect class="box" x="250" y="10" width="110" height="80"/><text class="name" x="270" y="55">%s</text><rect class="box" x="600" y="20" width="90" height="60"/><text class="name" x="%d" y="126">Mail</text></svg></figure>')
SEVERITY = "".join('<div class="severity"><div><p class="value">1</p><p class="label"><b>High</b>x</p></div>\n<ul class="%s">%s</ul></div>\n' % (kind, items) for kind, items in (
    ("cards", '<li><span class="key">F1</span><span class="page">1</span><p>One</p></li>' * 3), ("cards", '<li><span class="key">F4</span><span class="page">1</span><p>A longer text</p></li>' * 4),
    ("index", '<li><span class="key">F9</span><span>One of the texts</span><span class="page">2</span></li>' * 3)))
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
    "a drawing taller than a page": ('<figure><svg viewBox="0 0 700 1400" role="img" aria-label="x">\n<text class="name" x="40" y="1380">Rules</text>\n</svg></figure>', "", 1, '<text class="name">',
                                     "type size, allowed: 8 pt or more", r"[4-6](\.\d)? pt"),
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
    "a text without color": ('<div class="compare"><div>\n<p class="label">Before <em>signing</em></p></div></div>', ".compare em{ color:transparent; }", 1, "<em>",
                             "contrast, allowed: 4.5:1 or more", "1:1, #ffffff on #ffffff"),
    "dark text on a dark box": (DRAWING % (700, "box main", 400, "Rules"), "", 2, '<text class="name">', "contrast, allowed: 4.5:1 or more", r"[1-3](\.\d+)?:1, #\w+ on #\w+"),
    "text whose end is on a dark shape": ('<p><svg viewBox="0 0 700 100">\n<circle cx="220" cy="50" r="45"/>\n<text class="name" x="40" y="55">Reservations and rules</text>\n</svg></p>', "", 2, '<text class="name">',
                                          "contrast, allowed: 4.5:1 or more", r"[1-3](\.\d+)?:1, #\w+ on #\w+"),
    "parts of a bar with one gray": ('<div class="units">\n<div class="area-1" data-count="2"></div>\n<div class="area-1" data-count="1"></div>\n</div>', "", 2, '<div class="area-1">',
                                     "contrast in gray, allowed: 1.2:1 or more, or a label on each", "1:1 between parts 1 and 2 of the bar"),
    "shares with one gray": ('<div class="share-bar">\n<div data-share="50"></div>\n<div data-share="50"></div>\n</div>', "", 2, "<div>",
                             "contrast in gray, allowed: 1.2:1 or more, or a label on each", "1:1 between parts 1 and 2 of the bar"),
    "segments with one gray": ('<div class="segments" data-done="1" data-total="2"></div>', ".segments i.open{ background:var(--key); box-shadow:none; }", 0, '<div class="segments">',
                               "contrast in gray, allowed: 1.2:1 or more, or a label on each", "1:1 between parts 1 and 2 of the bar"),
    "a table past the margin": ("<table><tbody><tr><td>x</td></tr></tbody></table>", "table{ width:300mm; }", 0, "<table>", "block past the page margin, allowed: inside the margins", r"[\d.]+ px past the margin"),
    "a box past the margin": ('<div class="callout"><table><tbody><tr><td>x</td></tr></tbody></table></div>', ".callout{ width:300mm; }", 0, '<div class="callout">', "block past the page margin, allowed: inside the margins", r"[\d.]+ px past the margin"),
    "a drawing past the margin": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x">\n<rect class="box" x="600" y="20" width="300" height="60"/>\n</svg></figure>', "", 1, '<rect class="box">',
                                  "block past the page margin, allowed: inside the margins", r"[\d.]+ px past the margin"),
    "a block over another": ('<div class="schedule" data-periods="6"><div class="schedule-row"><b>x</b>\n<span class="block" data-from="1" data-to="3">Search and booking of rooms</span>\n'
                             '<span class="block" data-from="4" data-to="6">x</span></div></div>', ".block + .block{ margin-left:-40mm; }", 1, '<span class="block">', "text under something else, allowed: nothing painted over it", '<span class="block"> covers it'),
    "a figure under a state": ('<div class="timeline" data-start="2026-10-12" data-end="2027-01-08">\n<div class="timeline-row"><p class="timeline-name">x</p><div class="track"></div>\n'
                               '<p class="figure">1,204 of 3,404</p><span class="state good">Done</span></div></div>', "", 2, '<p class="figure">', "text under something else, allowed: nothing painted over it", '<span class="state good"> covers it'),
    "a shape over a text": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x">\n<text class="name" x="40" y="55">Reservations</text>\n<rect class="box" x="20" y="20" width="400" height="60"/>\n</svg></figure>', "", 1, '<text class="name">',
                            "text under something else, allowed: nothing painted over it", '<rect class="box"> covers it'),
    "a shape over the foot of a text": ('<figure><svg viewBox="0 0 700 120" role="img" aria-label="x">\n<text class="name" x="40" y="55">Reservations</text>\n<circle cx="75" cy="80" r="28.5"/>\n</svg></figure>', "", 1, '<text class="name">',
                                        "text under something else, allowed: nothing painted over it", "<circle> covers it"),
    "an image over a text, far down the page": ("<p>x</p>" * 150 + '\n<p class="note">Rooms</p>\n<figure><img src="wide.svg" alt=""></figure>', "figure{ margin-top:-20mm; }", 1, '<p class="note">',
                                                 "text under something else, allowed: nothing painted over it", "<img> covers it"),
    "an amount away from its column": ('<table><tbody>\n<tr><td>x</td><td>x</td><td class="number">$10.00</td></tr>\n<tr><td>x</td><td>x</td><td class="number">$20.00</td></tr>\n'
                                       '<tr><td colspan="2">Total</td><td>$30.00</td></tr>\n</tbody></table>', "", 3, "<td>", "alignment of a column, allowed: 1.5 px or less", r"[\d.]+ px apart by the \w+ edge in column 3 of its table"),
    "a total under the column of the names": ('<table><tbody>\n<tr><td>One</td><td>x</td><td class="number">$10.00</td></tr>\n<tr><td>Two</td><td>x</td><td class="number">$20.00</td></tr>\n'
                                             '<tr><td>Total</td><td colspan="2">MXN 30.00</td></tr>\n</tbody></table>', "", 3, "<td>", "alignment of a column, allowed: 1.5 px or less", r"[\d.]+ px apart by the \w+ edge in column 3 of its table"),
    "a text longer than its circle": ('<figure><svg viewBox="0 0 700 200" role="img" aria-label="x">\n<circle class="box" cx="100" cy="100" r="60"/>\n<text class="name middle" x="100" y="105">Reservations and rules</text>\n</svg></figure>', "", 2, '<text class="name middle">',
                                      "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its box"),
    "a text past the sides of a diamond and not its corners": ('<figure><svg viewBox="0 0 700 200" role="img" aria-label="x">\n<polygon class="box" points="200,20 380,100 200,180 20,100"/>\n<text class="name middle" x="200" y="60">Reservations and rules</text>\n</svg></figure>', "", 2, '<text class="name middle">',
                                                               "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its box"),
    "an image that draws nothing": ('<figure>\n<img src="broken.svg" alt="x"></figure>', "", 1, "<img>", "image, allowed: one the browser can draw", "it draws nothing"),
    "a text across the edge of a box": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x">\n<rect class="box" x="200" y="20" width="200" height="60"/>\n<text class="name" x="220" y="23">Reservations</text>\n</svg></figure>', "", 2, '<text class="name">',
                                 "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its box"),
    "a text that leaves an inner box": ('<figure><svg viewBox="0 0 700 200" role="img" aria-label="x">\n<rect class="box zone" x="20" y="20" width="600" height="160"/><rect class="box" x="100" y="50" width="100" height="60"/>\n'
                                        '<text class="name" x="110" y="85">Reservations and rules of use</text>\n</svg></figure>', "", 2, '<text class="name">', "text past its box, allowed: inside its box", r"[\d.]+ px past the edge of its box"),
    "a crooked list beside a count": (SEVERITY, ".severity:nth-of-type(3) > .index{ padding-left:3pt; }", None, 'line %d, <ul class="index">' % (BODY_LINE + 5), "alignment of a column, allowed: 1.5 px or less",
                                       r"4 px apart by the \w+( edge)? in column 2 of its rows"),
    "a crooked state in a flexible box of one block": ('<ul class="items">\n%s</ul>' % ('<li class="item"><span class="code">ABC-61</span>\n<div><p><b>Load</b> <span class="state">Open</span></p></div></li>\n' * 3),
                                                       ".item > div{ display:flex; } .item:nth-child(2) .state{ margin-left:9pt; }", 4, "<div>", "alignment of a column, allowed: 1.5 px or less",
                                                       r"8 px apart by the \w+( edge)? in column 2 of its rows, piece 2 of its cell"),
    "a wire across a box": (WIRES % ('<path class="wire" d="M120 50H600"/>', "Rules", 200), "", 1, '<path class="wire">', "wire across a box, allowed: around every box but its start and its end", "crosses the box of “Rules”"),
    "a wire across a box of a drawing without a figure": (WIRES.replace("figure>", "div>") % ('<path class="wire" d="M120 50H600"/>', "Rules", 200), "", 1, '<path class="wire">',
                                                           "wire across a box, allowed: around every box but its start and its end", "crosses the box of “Rules”"),
    "a wire of lines across a round box": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x">\n<polyline class="wire plain" points="20,50 600,50"/>\n<circle class="box" cx="300" cy="50" r="30"/></svg></figure>', "", 1, '<polyline class="wire plain">',
                                            "wire across a box, allowed: around every box but its start and its end", "crosses a box without a name"),
    "a wire that leaves its box through another": (WIRES % ('<path class="wire" d="M70 50V95H300V20H600V50"/>', "Rules", 200), "", 1, '<path class="wire">', "wire across a box, allowed: around every box but its start and its end", "crosses the box of “Rules”"),
    "a text on a wire": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x">\n<path class="wire" d="M112 10V90"/>\n<text class="detail" x="100" y="54">every hour</text></svg></figure>', "", 2, '<text class="detail">',
                         "text on a wire, allowed: beside it", "a wire passes through it"),
    "a wire over its own box and under its text": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x">\n<rect class="box" x="20" y="20" width="100" height="60"/><path class="wire" d="M30 46.5H600"/>\n<text class="name" x="40" y="55">Web</text></svg></figure>', "", 2, '<text class="name">',
                                                   "text on a wire, allowed: beside it", "a wire passes through it"),
    "a text that a thick wire grazes": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x">\n<path class="wire main" d="M20 50H600"/>\n<text class="detail" x="100" y="48.7">HTTPS</text></svg></figure>', "", 2, '<text class="detail">',
                                        "text on a wire, allowed: beside it", "a wire passes through it"),
    "a mark outside the margin": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x">\n<circle class="mark" cx="712" cy="50" r="10"/></svg></figure>', "", 1, '<circle class="mark">',
                                  "block past the page margin, allowed: inside the margins", r"[\d.]+ px past the margin"),
    "a typeface of the machine": (NOTE, ".note{ font-family:monospace; }", None, "the PDF", "typeface, allowed: Figtree, IBM Plex Mono, Outfit", r"[A-Z]\w+"),
    "a title that comes out twice": ('<h2 class="new-page">Second part</h2><p>x</p>', "tall headings", 0, '<h2 class="new-page">',
                                     "bookmark, allowed: one per heading, with its text once", "“Second part ?Second part”|“Second part”, one more"),
}


class MeasuredDefects(Program):
    """Documents printed and measured with the installed browser, opened once for all of them, six at a time."""

    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        cls.installed = installed_browser()
        cls.real, close = open_browser(cls.installed, cls.top)
        cls.addClassCleanup(close)

    def side_by_side(self, documents):
        """Print each (text, script, variables of the environment) of `documents` and return the results by name."""
        with concurrent.futures.ThreadPoolExecutor(6) as pool:
            runs = {name: pool.submit(self.print_it, text, script=script, browser=self.real, **(env[0] if env else {}))
                    for name, (text, script, *env) in documents.items()}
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

    def test_the_open_browser_answers_as_the_installed_one(self):
        """shared_browser.py makes the calls of Chrome's own command, which a new version can change."""
        far = "<p>x</p>" * 150 + DEFECTS["a figure under a state"][0]  # measuring it moves the window
        answers = []
        for browser in (self.installed, self.real):
            result = self.print_it(content(ROWS + '<p>On page {{p:two}}.</p><h2 class="new-page" id="two">Two</h2>' + far, paper="a4"), browser=browser)
            self.assertEqual(result.returncode, 5, result.stderr)
            rejected = Path(re.search(r"The rejected PDF is at (.*)", result.stderr).group(1))
            answers.append((result.stderr.replace(str(rejected.parent), "").replace(str(result.folder), ""),
                            re.sub(rb"\(D:[0-9+'Z-]*\)", b"", rejected.read_bytes())))  # without its dates
        self.assertEqual(answers[0][0], answers[1][0])
        self.assertTrue(answers[0][1] == answers[1][1], "the PDFs differ")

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
                if check.startswith("block past"):
                    self.assertIn("1 finding in", result.stderr)  # and none for what the block holds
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
            "shares of other sizes one under another": "".join(
                '<div class="share-bar"><div data-share="%d"><b>One</b>x</div><div data-share="%d"><b>Two</b>x</div></div>' % shares for shares in ((40, 60), (70, 30))),
            "small letters in small text": "".join(
                "<%s>120 m<sup>2</sup>, H<sub>2</sub>O and <small>USD</small></%s>" % (tag, tag.split()[0]) for tag in ('p class="note"', 'p class="label"', "figcaption")).replace("<figcaption>", '<figure><img src="wide.svg" alt="x"><figcaption>').replace("</figcaption>", "</figcaption></figure>")
                + "<table><tbody><tr><td>120 m<sup>2</sup>, H<sub>2</sub>O</td></tr></tbody></table>",
            "every place of three payments": "".join(
                '<div class="schedule" data-periods="8"><ul class="milestones">%s</ul></div>' % "".join('<li data-at="%d"><b>$420,200.00 <small>USD</small></b>30 %% when the client accepts the rules</li>' % at for at in places)
                for places in itertools.combinations(range(9), 3) if places[0] + 1 < places[1] < places[2] - 1),
            "bars of parts one under another": (
                '<div class="units"><div class="area-1" data-count="2"><b>2 h</b>x</div><div class="area-2" data-count="1"><b>1 h</b>x</div></div>'
                '<div class="units"><div class="area-1" data-count="1"><b>1 h</b>x</div><div class="area-2" data-count="2"><b>2 h</b>x</div></div>'),
            "columns of a panel with texts of other lengths": (
                '<div class="panel"><div class="panel-columns"><div><p class="value">$1</p></div><div><h3>One</h3><p>%s</p><h3>Two</h3><p>x</p></div>'
                '<div><h3>One</h3><p>x</p><h3>Two</h3><p>x</p></div></div></div>' % ("A long text. " * 12)),
            "steps with a bold word on other lines": '<ol class="steps" data-cols="2"><li><b>Book.</b> In <b>two</b> steps</li><li><b>Pay.</b> %s <b>two</b> steps</li></ol>' % ("Later " * 20),
            "groups of tiles with other columns": "".join('<div class="tiles" data-cols="%d">%s</div>' % (cols, '<div class="tile"><h3>One</h3><p>x</p></div>' * cols) for cols in (3, 2)),
            "an image wider than the page": '<figure><img src="wide.svg" alt="x"></figure>',
            "a drawing that cuts what is outside": '<p><svg viewBox="0 0 700 100"><rect class="box" x="600" y="20" width="300" height="60"/></svg></p>',
            "a table with a cell of two rows": ('<table><tbody><tr><td rowspan="2">Rooms</td><td>x</td><td class="number">$10.00</td></tr><tr><td>x</td><td class="number">$2.00</td></tr>'
                                                 '<tr><td colspan="2">Total</td><td class="number">$12.00</td></tr></tbody></table>'),
            "cells over several columns": (
                '<table><thead><tr><th>x</th><th>x</th><th colspan="2">2026</th></tr></thead><tbody><tr><td colspan="4"><b>2025</b></td></tr><tr><td>One</td><td>x</td><td>x</td><td class="number">$10.00</td></tr>'
                '<tr><td>Note</td><td colspan="3">12 days and 3 visits are agreed with the client</td></tr><tr><td>Note</td><td colspan="2">12 days</td><td class="number">$2.00</td></tr>'
                '<tr><td colspan="3" class="number">Total</td><td class="number">$12.00</td></tr><tr><td>Total</td><td colspan="3" class="number">$12.00 MXN</td></tr></tbody></table>'),
            "labels inside round pieces and beside them": (
                '<figure><svg viewBox="0 0 700 200" role="img" aria-label="x"><circle class="box" cx="100" cy="100" r="60"/><text class="name middle" x="100" y="105">Rooms</text>'
                '<ellipse class="box" cx="300" cy="100" rx="90" ry="50"/><text class="name middle" x="300" y="105">Reservations</text><text class="detail" x="372" y="62">rules</text>'
                '<polygon class="box" points="500,20 590,100 500,180 410,100"/><text class="name middle" x="500" y="105">Rooms</text>'
                '<path class="box" d="M610 60a40 12 0 0 1 80 0v80a40 12 0 0 1 -80 0z"/><text class="name middle" x="650" y="110">Mail</text></svg></figure>'),
            "labels beside a wire and on the edge of a zone": (
                '<figure><svg viewBox="0 0 700 200" role="img" aria-label="x"><rect class="box zone" x="20" y="60" width="600" height="120"/><rect class="box" x="60" y="45" width="200" height="30"/><text class="name" x="70" y="65">Reservations</text>'
                '<rect class="box" x="60" y="100" width="100" height="50"/><text class="name" x="70" y="130">Web</text><path class="wire" d="M160 125 H400"/><text class="detail" x="200" y="118">every hour</text>'
                '<rect class="box" x="400" y="100" width="100" height="50"/><text class="name" x="410" y="130">Mail</text></svg></figure>'),
            "a list of cards and an index of two columns": SEVERITY,
            "wires that draw nothing": '<figure><svg viewBox="0 0 700 100" role="img" aria-label="x"><path class="wire" d="M160 40H160"/><path class="wire"/><polyline class="wire" points=" "/></svg></figure>',
            "wires that share a stretch, cross a zone, start inside a box and pass by a circle": (
                '<figure><svg viewBox="0 0 700 220" role="img" aria-label="x"><rect class="box zone" x="150" y="5" width="300" height="200"/><path class="wire" d="M70 50H597"/><path class="wire" d="M120 50H140V170H597"/>'
                '<path class="wire plain" d="M382 60V82H410"/><circle class="box" cx="350" cy="110" r="40"/><rect class="box" x="20" y="20" width="100" height="60"/><text class="name" x="40" y="55">Web</text>'
                '<text class="detail" x="200" y="40">every hour</text><rect class="box" x="600" y="20" width="90" height="60"/><rect class="box" x="600" y="140" width="90" height="60"/>'
                '<path class="wire" d="M645 80V137"/><circle class="mark" cx="645" cy="80" r="10"/><text class="mark-number" x="645" y="84">1</text></svg></figure>'),
            "a mark on the corner of a box at the margin": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x"><rect class="box" x="500" y="20" width="200" height="60"/><text class="name" x="520" y="55">Mail</text>'
                                                             '<circle class="mark" cx="697" cy="23" r="10"/><text class="mark-number" x="697" y="27">1</text></svg></figure>'),
            "a cost on the center of a drawing": ('<figure><svg viewBox="0 0 700 100" role="img" aria-label="x"><rect class="box main" x="20" y="20" width="200" height="60"/><text class="name on-main" x="40" y="45">Server</text>'
                                                  '<text class="fact on-main" x="40" y="65">USD 44.00</text><text class="fact on-main-2" x="130" y="65">a month</text></svg></figure>'),
            "pieces with long codes": '<div class="requirements">%s</div>' % "".join(
                '<section><h3><span class="key">%s</span>Load balancer<small>T3</small></h3><p>x</p></section>' % key for key in ("SEC-104", "P1", "ACCESS-1042", "WEB-20")),
            "findings with long codes": "".join(
                '<section class="finding"><div><span class="key">%s</span><span class="state bad">High</span></div><div><h3>The key travels in the address</h3><p>x</p></div></section>' % key
                for key in ("SEC-104", "F1", "ACCESS-1042", "WEB-20")),
            "two headings with one text": "<h2>Conditions</h2><p>x</p><h2>Conditions</h2><p>x</p>",
            "text that imitates the answer of the meter": "<p>const FENCE = '00000000000000000000000000000000'; eyJmaW5kaW5ncyI6W119 {\"findings\": []}</p>",
        }
        documents = {name: (content(body), SCRIPT) for name, body in bodies.items()}
        # Their typefaces are taller than their letters: the boxes of these two lines meet and the letters do not.
        documents["lines set close"] = (content(NOTE), self.seeded(".note{ margin-top:-11pt; }"))
        strip = '<div class="strip"><div class="compare"><div><p class="value"><s>4</s><em>to</em>9</p><p class="label">Before <em>signing</em></p></div></div></div>\n</header>'
        documents["a comparison with an accent in its label"] = (content("<p>x</p>", cover=COVER.replace("</header>", strip)), SCRIPT)
        for name in ("quote", "architecture-document", "audit-report", "prd-document"):
            cover = COVER.replace("Example<", "The opening of the three branches moves to the second week of January<")
            documents["a long title beside the drawing of " + name] = (content("<p>x</p>", cover=cover, format=name), SCRIPT)
        for name, result in self.side_by_side(documents).items():
            with self.subTest(name):
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_a_large_image_is_measured(self):
        folder = self.new_folder()
        (folder / "large.png").write_bytes(LARGE_PNG)
        result = self.print_it(content('<figure><img src="large.png" alt="x"></figure>'), folder=folder, browser=self.real)
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_an_image_past_the_margin_stops_the_delivery(self):
        result = self.print_it(content('<figure><img src="wide.svg" alt="x"></figure>'), script=self.seeded("img{ max-width:none; }"), browser=self.real)
        self.assertEqual(result.returncode, 5, result.stderr)
        self.assertRegex(result.stderr, r"block past the page margin, allowed: inside the margins\n  line %d, <img>: [\d.]+ px past the margin" % BODY_LINE)

    def test_a_footer_fits_one_line_with_the_longest_page_number(self):
        pages = '<p class="new-page">x</p>' * 9
        cases = {"fits": ("Example quote " * 7, "", 0), "too long": ("Example quote " * 100, "", 5), "a long word": ("W" * 160, "", 5),
                 "fits with one page": ("l" * EDGE, "", 0), "too long with ten": ("l" * EDGE, pages, 5)}
        cases["too long with the name of its part"] = ("l" * EDGE, "part", 5)
        results = self.side_by_side({name: (content(Parts.FIRST % "Test", cover="", footer=footer) if more == "part" else content("<p>x</p>" + more, footer=footer.strip()), SCRIPT)
                                     for name, (footer, more, _) in cases.items()})
        for name, (_, _, code) in cases.items():
            with self.subTest(name):
                self.assertEqual(results[name].returncode, code, results[name].stderr)
                if code:
                    self.assertRegex(results[name].stderr, r"footer, allowed: 181\.9 mm or less, one line\n  line 6, the key footer: [\d.]+ mm with the page number and 6 mm between them")

    def test_a_brand_is_measured_with_its_own_colors_and_symbol(self):
        text = re.sub("(?m)^issuer: .*", "brand: org-a", (SKILL / "assets/print/examples/quote-project.html").read_text(encoding="utf-8"))
        parts = content('<div class="units">\n<div class="area-1" data-count="2"></div>\n<div class="area-2" data-count="1"></div>\n</div>', issuer=None, brand="org-a")
        near, symbol = self.seeded(".cover h1{ position:relative; left:100mm; }"), content("<p>x</p>", issuer=None, brand="org-a")
        corner = self.seeded(".cover h1{ position:absolute; top:14mm; right:3mm; }")
        mark = lambda shape, size="9 9": {"XDG_CONFIG_HOME": self.config(logos={"mark": "mark.svg"}, files={"mark.svg": SVG % (size, shape)})}
        colors = lambda deep, **more: {"XDG_CONFIG_HOME": self.config(colors={"deep": deep}, **more)}
        fade = "<linearGradient id='fade'><stop stop-color='#10131c'/><stop offset='1' stop-color='#3b1d5e'/></linearGradient>"
        drawn = lambda key, *shapes: {"XDG_CONFIG_HOME": self.config(colors={"deep": "#1f2a37"}, logos={key: "logo.svg"}, files={
            "logo.svg": SVG % ("9 3", fade + "".join("<path fill='%s' d='%s'/>" % shape for shape in shapes))})}
        logo, whole = lambda *shapes: drawn("onDark", *shapes), "M0 0h9v3H0z"
        icon, name, inside = "M0 0h3v3H0z", "M4 0h1v3H4z M6 0h1v3H6z M8 0h1v3H8z", "M1 1h1v1H1z"
        down = "<linearGradient id='down' gradientTransform='rotate(90)'><stop stop-color='#0a0a1a'/><stop offset='1' stop-color='#1c1c80'/></linearGradient>"
        back = "<linearGradient id='back' x2='.25' spreadMethod='reflect'><stop/><stop offset='1' stop-color='#404040'/></linearGradient>"
        # A white square and six strokes in dark gray on a tile. The browser draws it smaller, which softens the edges.
        named = lambda tile: png([b"".join(bytes(3 * [tile(x) if not 50 <= y < 150 else 255 if 40 <= x < 160 else 17 if x >= 240 and x % 88 < 20 else tile(x)]) for x in range(800)) for y in range(200)])
        file = lambda name, data: {"XDG_CONFIG_HOME": self.config(colors={"deep": "#1f2a37"}, logos={"onDark": name}, files={name: data})}
        results = self.side_by_side({
            "neutral": (text, SCRIPT, colors("#1f2a37")), "red": (text, SCRIPT, colors("#8a1f1f")), "amber": (text, SCRIPT, colors("#7a4a00")),
            "areas with one gray": (parts, SCRIPT, colors("#1f2a37", areas=["#5a2d82", "#5a2d82"])),
            "symbol under the title": (symbol, near, mark("<path fill='#345' d='M0 0h9v9H0z'/>")),
            "symbol beside the title": (symbol, near, mark("<path fill='#345' d='M8 0h1v1H8z'/>")),
            "narrow symbol": (symbol, corner, mark("<path fill='#345' d='M0 0h1v6H0z'/>", "1 6")),
            "flat symbol": (symbol, corner, mark("<path fill='#345' d='M0 0h6v1H0z'/>", "6 1")),
            "light logo": (symbol, SCRIPT, logo(("#dddddd", whole))), "dark logo": (symbol, SCRIPT, logo(("#111111", whole))),
            "white letter on a black tile": (symbol, SCRIPT, logo(("#000000", icon), ("#ffffff", inside))),
            "tile of the color of the cover": (symbol, SCRIPT, logo(("#1f2a37", whole), ("#ffffff", inside))),
            "tile that fades": (symbol, SCRIPT, logo(("url(#fade)", whole), ("#ffffff", inside))),
            "tile that fades down": (symbol, SCRIPT, file("logo.svg", SVG % ("9 3", "%s<path fill='url(#down)' d='%s'/><path fill='#ffffff' d='%s'/>" % (down, whole, inside)))),
            "tile that fades and back": (symbol, SCRIPT, file("logo.svg", SVG % ("9 3", "%s<path fill='url(#back)' d='%s'/><path fill='#ffffff' d='%s'/>" % (back, whole, inside)))),
            "soft name on a black tile": (symbol, SCRIPT, file("logo.png", named(lambda x: 0))),
            "soft name on a tile that fades and back": (symbol, SCRIPT, file("logo.png", named(lambda x: round(64 * (1 - abs(x % 400 / 200 - 1)))))),
            "black name on a tile": (symbol, SCRIPT, logo(("#1f2a37", whole), ("#ffffff", inside), ("#111111", name.replace("0h1v3", "1h1v1")))),
            "violet icon beside a white name": (symbol, SCRIPT, logo(("#6d28d9", icon), ("#ffffff", name))),
            "name of the color of the cover": (symbol, SCRIPT, logo(("#f28c28", icon), ("#1f2a37", name))),
            "black name": (symbol, SCRIPT, logo(("#f28c28", icon), ("#111111", name))),
            "symbol of the color of the cover": (symbol, SCRIPT, drawn("mark", ("#1f2a37", icon)))})
        pages = int(re.search(r"(?m)^pages: *(\d+)", text).group(1))
        for name in ("neutral", "red", "amber", "symbol beside the title", "light logo", "white letter on a black tile", "tile of the color of the cover", "tile that fades",
                     "tile that fades down", "tile that fades and back", "violet icon beside a white name"):
            with self.subTest(name):
                self.assertEqual(results[name].returncode, 0, results[name].stderr)
                self.assertEqual(len(page_sizes(results[name].folder / "doc.pdf")), pages if name in ("neutral", "red", "amber") else 1)
        for name, said in (("areas with one gray", "contrast in gray"), ("symbol under the title", "text over the drawing of the cover"),
                           ("narrow symbol", "text over the drawing of the cover"), ("flat symbol", "text over the drawing of the cover"),
                           ("dark logo", "logo, allowed: every part of it at 2:1 or more against the cover, or on one that is"), ("name of the color of the cover", "50 % of its width cannot be seen on the cover"),
                           ("black name", "50 % of its width cannot be seen on the cover"), ("black name on a tile", "35 % of its width cannot be seen on the cover"),
                           ("soft name on a black tile", "of its width cannot be seen on the cover"),
                           ("soft name on a tile that fades and back", "of its width cannot be seen on the cover"),
                           ("symbol of the color of the cover", "100 % of its width cannot be seen on the cover")):
            with self.subTest(name):
                self.assertEqual(results[name].returncode, 5, results[name].stderr)
                self.assertIn(said, results[name].stderr)

    def answer(self, body, value):
        """What a script answers about the page of a document, laid out by the installed browser."""
        result = self.print_it(content(body))
        self.assertEqual(result.returncode, 0, result.stderr)
        page, folder = self.seen.read_text(encoding="utf-8"), self.new_folder()
        script = "<script>document.documentElement.textContent = 'ANSWER' + JSON.stringify((() => { %s })()) + 'END';</script>" % value
        (folder / "page.html").write_text(re.sub("<meta http-equiv[^>]*>", "", page) + script, encoding="utf-8")
        said = subprocess.run([self.real, "--headless", "--disable-gpu", "--no-first-run", "--proxy-server=127.0.0.1:9", "--user-data-dir=%s" % (folder / "profile"),
                               "--dump-dom", (folder / "page.html").as_uri()], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, encoding="utf-8", timeout=60).stdout
        return page, json.loads(html.unescape(re.search("ANSWER(.*?)END", said).group(1)))

    def test_a_share_is_as_wide_as_its_part_of_the_whole(self):
        shares = (30, 30, 39, 1), (0.2, 0.6)
        body = "".join('<div class="share-bar">%s</div>' % "".join('<div data-share="%s">%s</div>' % (share, "<b>x</b>" if share != 1 else "") for share in bar) for bar in shares)
        _, bars = self.answer(body, "return [...document.querySelectorAll('.share-bar')].map((bar) => [...bar.children].map((part) => parseFloat(getComputedStyle(part, '::before').width)));")
        for bar, widths in zip(shares, bars):
            for share, width in zip(bar, widths):
                self.assertAlmostEqual(width / sum(widths), share / sum(bar), delta=.002)
            self.assertGreater(sum(widths), 600)  # of the 688 px of the page

    def test_a_second_bold_word_and_a_state_beside_a_figure_stay_on_their_line(self):
        body = "".join(TWO_BOLDS.values()) + '<table><tbody><tr><td>x</td><td class="number">96.50 <span class="state">Estimated</span></td></tr></tbody></table>'
        _, apart = self.answer(body, """return [...document.querySelectorAll('b ~ b, .number > .state')].map((node) => {
            const line = document.createRange(), own = node.getBoundingClientRect(); line.selectNode(node.previousSibling); const text = line.getBoundingClientRect();
            return Math.round(Math.abs((own.top + own.bottom) - (text.top + text.bottom)) / 2); });""")
        self.assertEqual(len(apart), len(TWO_BOLDS) + 3)  # the cycle has three steps
        self.assertLessEqual(max(apart), 2)

    def test_a_state_alone_in_a_column_of_figures_is_as_wide_as_the_others(self):
        body = "<table><tbody>%s</tbody></table>" % "".join('<tr><td>x</td><td class="number"><span class="state">%s</span></td></tr>' % name for name in ("To confirm", "To quote"))
        _, widths = self.answer(body, "return [...document.querySelectorAll('.number > .state')].map((state) => Math.round(state.getBoundingClientRect().width));")
        self.assertEqual(widths[0], widths[1])

    def test_the_classes_of_a_drawing_combine(self):
        """A wire keeps one color from its line to its arrows, and what is in doubt keeps its color on every kind of box."""
        kinds, boxes = ("", "main", "soft", "warn", "main warn", "soft warn", "warn later"), ("", "outside", "active", "main", "zone")
        body = '<figure><svg viewBox="0 0 700 900" role="img" aria-label="x">%s</svg></figure>' % "".join(
            ['<path class="wire %s" d="M20 %dH600"/>' % (kind + more, 10 * at) for at, (kind, more) in enumerate(itertools.product(kinds, ("", " both", " plain")), 1)]
            + ['<rect class="box %s %s" x="20" y="%d" width="80" height="20"/>' % (kind, state, 300 + 25 * at) for at, (kind, state) in enumerate(itertools.product(boxes, ("warn", "bad")))])
        _, (wires, painted) = self.answer(body, """const look = (node) => getComputedStyle(node), tip = (value) => {
              const name = value.match(/#([\\w-]+)/); if (!name) return null; const shape = document.querySelector('#' + name[1] + ' path'); return [name[1], look(shape).fill]; };
            return [[...document.querySelectorAll('.wire')].map((wire) => [wire.getAttribute('class'), look(wire).stroke, tip(look(wire).markerStart), tip(look(wire).markerEnd)]),
                    [...document.querySelectorAll('.box')].map((box) => [box.getAttribute('class').split(' ').pop(), look(box).fill, look(box).stroke])];""")
        doubt = next(color for name, color, _, _ in wires if name.split() == ["wire", "warn"])
        for name, color, start, end in wires:
            with self.subTest(name):
                self.assertEqual(color == doubt, "warn" in name)
                self.assertEqual(end and end[1], None if "plain" in name else color)
                self.assertEqual(start, end if "both" in name else None)
        for state in ("warn", "bad"):
            self.assertEqual(len({(fill, line) for name, fill, line in painted if name == state}), 1, state)

    def test_a_code_stays_on_one_line_and_a_path_does_not(self):
        codes, path = ("ABC-61", "L13-34", "2026-12-26"), "src/app-2/components/example/booking-7.ts"
        places = '<p>%s</p><p><b>%s</b></p><ul><li>%s</li></ul><table><tbody><tr><td>%s</td></tr></tbody></table><h3>%s</h3><p>(%s)</p>'
        body = "".join('<div class="columns" data-cols="6">%s</div>' % "".join(
            "<div>%s</div>" % (places % (("%s %s" % ("x" * at, code),) * 6)) for at in range(1, 13)) for code in codes)
        body += '<div class="columns" data-cols="6"><p>%s</p><p><a href="https://example.com/a-1">x</a></p></div>' % path
        page, lines = self.answer(body, """const lines = {}, walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
            while (walk.nextNode()) for (const word of walk.currentNode.data.matchAll(/ABC-61|L13-34|2026-12-26|src\\/\\S+/g)) {
              const range = document.createRange(); range.setStart(walk.currentNode, word.index); range.setEnd(walk.currentNode, word.index + word[0].length);
              lines[word[0]] = Math.max(lines[word[0]] || 0, new Set([...range.getClientRects()].map((box) => Math.round(box.top))).size); }
            return lines;""")
        self.assertEqual(page_text(page).count("ABC-61"), 72, "the characters of a code change")
        self.assertIn('href="https://example.com/a-1"', page)
        self.assertEqual({code: lines[code] for code in codes}, dict.fromkeys(codes, 1))
        self.assertGreater(lines[path], 1)

    def test_the_examples_of_each_format_print_within_their_pages(self):
        contract = (SKILL / "references/print-documents.md").read_text(encoding="utf-8")
        blocks = "".join(re.search(r"(?s)\*\*%s.*?```html\n(.*?)```" % name, contract).group(1) for name in ("What changed", "What is missing"))
        documents, most = {}, {}
        examples = sorted((SKILL / "assets/print/examples").glob("*.html"))
        self.assertEqual(len(examples), 6)
        for path in examples:
            text = path.read_text(encoding="utf-8")
            pages = int(re.search(r"(?m)^pages: *(\d+)", text).group(1))
            longer = re.sub(r"(?m)^pages: *\d+", "pages: %d" % (pages + 1), text).replace("</header>\n", "</header>\n" + blocks, 1)
            documents.update({path.stem: (text, SCRIPT), path.stem + " with both blocks": (longer, SCRIPT)})
            most.update({path.stem: pages, path.stem + " with both blocks": pages + 1})
            self.assertIn(blocks, longer)
        # A finding without its state and effort, and a system without the sections that follow its environments.
        audit, system = documents["audit-report"][0], documents["architecture-document"][0]
        bare = re.sub('<p class="label">[0-9]+ hours</p>', "", re.sub('<div class="heading-row">(<h3>.*?</h3>)<span.*?</span></div>', r"\1", audit))
        self.assertGreater(audit.count("heading-row"), bare.count("heading-row") + 7)
        documents["findings without state and effort"] = (bare, SCRIPT)
        documents["one system without its last sections"] = (re.sub('(?s)<h2 class="new-page">What it is built with.*?(?=<p class="sources">)', "", system), SCRIPT)
        most.update({"findings without state and effort": most["audit-report"], "one system without its last sections": most["architecture-document"]})
        for name, result in self.side_by_side(documents).items():
            with self.subTest(name):
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertLessEqual(len(page_sizes(result.folder / "doc.pdf")), most[name])


del Program  # only its subclasses hold tests


if __name__ == "__main__":
    unittest.main()
