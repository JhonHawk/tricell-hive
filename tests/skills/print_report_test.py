from pathlib import Path
import base64
import json
import os
import re
import stat
import subprocess
import sys
import tempfile
import textwrap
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

# Stands in for the browser: it writes a PDF with as many pages as FAKE_PAGES gives to the spacing of the page.
FAKE_BROWSER = textwrap.dedent("""\
    #!/usr/bin/env python3
    import os, re, shutil, sys, urllib.parse, urllib.request
    source = urllib.request.url2pathname(urllib.parse.urlsplit(sys.argv[-1]).path)
    shutil.copyfile(source, os.environ["SEEN_PAGE"])
    if os.environ.get("FAKE_FAILS"):
        sys.exit(int(os.environ["FAKE_FAILS"]))
    level = re.search(r'<body class="[^"]*tight-([0-9])', open(source, encoding="utf-8").read())
    count = int(os.environ.get("FAKE_PAGES", "1").split(",")[int(level.group(1)) if level else 0])
    kids = " ".join("%d 0 R" % (3 + at) for at in range(count))
    objects = ["<</Type /Catalog /Pages 2 0 R>>", "<</Type /Pages /Count %d /Kids [%s]>>" % (count, kids)]
    objects += ["<</Type /Page /MediaBox [0 0 612 792] /Parent 2 0 R>>"] * count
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
    def print_it(cls, text, *args, folder=None, browser=None, **env):
        """Write the content as doc.html in `folder` and run the program on it."""
        folder = folder or cls.new_folder()
        source = folder / "doc.html"
        source.write_text(text, encoding="utf-8")
        result = subprocess.run(
            [sys.executable, "-I", str(SCRIPT), str(source), "--browser", str(browser or cls.fake), *map(str, args)],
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
        self.assertIn("line %d: {{p:term}} names no element" % (BODY_LINE + 1), result.stderr)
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
        self.assertRegex(result.stderr, "takes 3 at the tightest spacing and 6 at the normal one; allowed: 2")
        self.assertEqual((folder / "doc.pdf").read_bytes(), b"older")
        rejected = Path(re.search(r"The rejected PDF is at (.*)\.", result.stderr).group(1))
        self.assertEqual(len(page_sizes(rejected)), 3)

    def test_a_page_number_the_pdf_does_not_give_is_not_delivered(self):
        result = self.print_it(content('<p id="terms">Page {{p:terms}}</p>'))
        self.assertEqual(result.returncode, 5)
        self.assertIn("the page of id “terms”", result.stderr)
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

    def test_the_content_file_is_never_the_destination(self):
        folder = self.new_folder()
        result = self.print_it(content("<p>x</p>"), "--out", folder / "doc.html", folder=folder)
        self.assertEqual(result.returncode, 2)
        self.assertIn("<p>x</p>", (folder / "doc.html").read_text(encoding="utf-8"))


class RealBrowser(Program):
    """Two documents printed once with the installed browser, and what each PDF holds."""

    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        sys.path.insert(0, str(SKILL / "scripts"))
        cls.addClassCleanup(sys.path.remove, str(SKILL / "scripts"))
        cls.addClassCleanup(setattr, sys, "dont_write_bytecode", sys.dont_write_bytecode)
        sys.dont_write_bytecode = True
        import print_engine
        real = print_engine.find_browser()
        if real is None:
            raise unittest.SkipTest("no Chromium-family browser on this machine: the printed PDF was not checked")
        cls.logs = cls.top / "logs"
        cls.logs.mkdir()
        recorded = {"browser": cls.browser_script("recorded-browser", RECORDED_BROWSER),
                    "REAL_BROWSER": real, "NET_LOGS": str(cls.logs)}
        folder = cls.new_folder()
        (folder / "logo.png").write_bytes(PNG)
        (folder / "doc.pdf").write_bytes(b"older")
        cls.letter = cls.print_it(content(
            '<p>Terms on page {{p:terms}}. <a href="https://example.com/terms">Site</a> <img src="logo.png" alt="Logo"></p>\n'
            '<h2 class="new-page">Second part</h2><p>x</p>\n<h2 class="new-page" id="terms">Terms</h2><p>x &lt;script&gt;</p>',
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


del Program  # only its subclasses hold tests


if __name__ == "__main__":
    unittest.main()
