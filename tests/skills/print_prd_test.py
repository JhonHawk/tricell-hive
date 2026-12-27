from pathlib import Path
import html
import importlib.util
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import textwrap
import unittest

from render_pdf_test import missing_net_log_names, proxy_configs, read_net_log, remote_contacts


ROOT = Path(__file__).resolve().parents[2]
SKILL = ROOT / "content/skills/create-report"
EXAMPLE = SKILL / "assets/print/examples/prd.md"


def load(name):
    spec = importlib.util.spec_from_file_location(name, str(SKILL / "scripts" / (name + ".py")))
    module = importlib.util.module_from_spec(spec)
    sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder
    spec.loader.exec_module(module)
    return module


reader, program = load("prd_reader"), load("print_prd")
THEMES = json.loads(EXAMPLE.with_name("prd.themes.json").read_text(encoding="utf-8"))

# Stands in for the browser: each part of the page takes one page of the PDF, and every id is on that of its part.
# The part FAKE_LONG names takes a second page, nearly empty, until its spacing is tighter. Each heading has its bookmark, and
# the one FAKE_REPEATS names has two. The run that measures the main page answers with FAKE_MEASURE, by default no finding.
FAKE_BROWSER = textwrap.dedent("""\
    #!/usr/bin/env python3
    import base64, html, os, re, sys, urllib.parse, urllib.request
    if os.environ.get("FAKE_FAILS"):
        sys.exit(7)
    page = open(urllib.request.url2pathname(urllib.parse.urlsplit(sys.argv[-1]).path), encoding="utf-8").read()
    name = "annexes" if "-annexes" in sys.argv[-1] else "main"
    if "--dump-dom" in sys.argv:
        fence = re.search("const FENCE = '([0-9a-f]{32})'", page).group(1)
        said = os.environ.get("FAKE_MEASURE", '{"findings": []}') if name == "main" else '{"findings": []}'
        open(os.path.join(os.environ["SEEN_PAGES"], name + "-measured.html"), "w", encoding="utf-8").write(page)
        print(fence + base64.b64encode(said.encode()).decode() + fence)
        sys.exit()
    open(os.path.join(os.environ["SEEN_PAGES"], name + ".html"), "w", encoding="utf-8").write(page)
    parts, dests, pages = re.split('(?=<section id=)', page)[1:], [], 0
    for part in parts:
        keys = re.findall(' id="([^"]+)"', part)
        long = keys[0] == os.environ.get("FAKE_LONG") and " tight-" not in part.split(">")[0]
        dests += ["/%s [%d 0 R /XYZ 0 700 0]" % (key, 4 + pages + (long and key.startswith("end-"))) for key in keys
                  if key != os.environ.get("FAKE_LOSES")]
        pages += 1 + long
    objects = ["<< /Pages 2 0 R /Dests 3 0 R >>",
               "<< /Kids [%s] >>" % " ".join("%d 0 R" % (4 + at) for at in range(pages)), "<< %s >>" % " ".join(dests)]
    objects += ["<< /MediaBox [0 0 612 792] >>"] * pages
    titles = [html.unescape(re.sub("<[^>]*>", "", text)) for text in re.findall("(?s)<h[1-4][^>]*>(.*?)</h[1-4]>", page)]
    titles = [title for title in titles for _ in range(1 + (title == os.environ.get("FAKE_REPEATS")))]
    first = len(objects) + 2
    objects[0] = "<< /Pages 2 0 R /Dests 3 0 R /Outlines %d 0 R >>" % (first - 1)
    objects.append("<< /First %d 0 R >>" % first)
    objects += ["<< /Title <FEFF%s> /Next %d 0 R >>" % (title.encode("utf-16-be").hex(), first + at + 1) for at, title in enumerate(titles[:-1])]
    objects.append("<< /Title <FEFF%s> >>" % titles[-1].encode("utf-16-be").hex())
    objects.append("<< /BaseFont /%s >>" % os.environ.get("FAKE_FONT", "Figtree"))
    data, starts = b"%PDF-1.4\\n", []
    for at, one in enumerate(objects):
        starts.append(len(data))
        data += ("%d 0 obj %s endobj\\n" % (at + 1, one)).encode()
    table = len(data)
    data += ("xref\\n0 %d\\n0000000000 65535 f \\n" % (len(objects) + 1)).encode()
    data += b"".join(b"%010d 00000 n \\n" % start for start in starts)
    data += ("trailer << /Root 1 0 R >>\\nstartxref\\n%d\\n%%%%EOF" % table).encode()
    open([a for a in sys.argv if a.startswith("--print-to-pdf=")][0].split("=", 1)[1], "wb").write(data)
""")

# The real browser, with a record of its network.
RECORDED_BROWSER = textwrap.dedent("""\
    #!/usr/bin/env python3
    import os, sys
    real = os.environ["REAL_BROWSER"]
    os.execv(real, [real, *sys.argv[1:], "--log-net-log=%s/net-%d.json" % (os.environ["NET_LOGS"], os.getpid())])
""")

SPANISH = textwrap.dedent("""\
    # Avisos · Requisitos

    - **Versión:** 2
    - **Estado:** en iteración
    - **Fecha:** 2026-03-09
    - **Dueño:** Ana Ejemplo
    - **Origen:** el documento de marzo ([origen.md](origen.md)).

    Términos:

    - **Aviso.** Un mensaje que llega al teléfono.

    ---

    ## Problema

    Nadie se entera a tiempo. Eso cuesta 3 horas al día.

    ## Objetivos

    - Que cada aviso llegue el mismo día.

    ## Fuera de alcance

    - Avisos por carta.

    ## Historias de usuario

    - Como socio, quiero un aviso. Reglas: R1, R2.

    ## Requisitos

    Las reglas van por tema.

    ### R1 · P0 · decidida

    El aviso llega en un minuto (LFT art. 5). Nunca de noche.

    - Fuente: Ana, 2026-03-01
    - Veredicto: contradice. Hoy llega al día siguiente

    ### R2 · P1 · por decidir (Luis, con su contador)

    El aviso lleva sonido.

    - Fuente: Ana, 2026-03-01
    - Veredicto: sin revisar

    ### R3 · P1 · cancelado (v2; lo reemplaza R1)

    El aviso llega en una hora.

    - Fuente: Ana, 2026-02-01. Cancelada porque es tarde
    - Veredicto: sin revisar

    ## Criterios de aceptación

    - **CA1 (R1).** El teléfono suena antes de un minuto.
    - El correo llega.

    ## Métricas de éxito

    - Avisos del mismo día. Hoy: 4 de 10.

    ## Preguntas abiertas

    - **P1. ¿Qué sonido lleva?** Lo pidió Luis. Responde: Luis, con su contador. Detiene: R2.
    - **P2. ¿Hay más idiomas?** Responden: Ana y Luis. No detiene ninguna regla (R1).
    - **P3. ¿Y el volumen?** Responde: Ana. Detiene las excepciones de R1 y R2.

    ## Historial de versiones

    - **v2 · 2026-03-09 · en iteración**
      - Canceladas: R3, porque es tarde; la reemplaza R1.
    - **v1 · 2026-02-01 · borrador**
      - Añadidas: R1 a R3.
    """)


def requirements(rules, before="", after=""):
    return "# T\n\n%s\n## Requirements\n\n%s\n%s" % (before, rules, after)


def rule(code, state="decided", text="It does one thing.", priority="P1"):
    return "### %s · %s · %s\n\n%s\n\n- Source: Ana, 2026-01-02\n- Verdict: new\n\n" % (code, priority, state, text)


class Reader(unittest.TestCase):
    """The Markdown of a requirement document, as data."""

    def test_the_example_is_read_whole(self):
        prd = reader.read_prd(EXAMPLE.read_text(encoding="utf-8"), "prd")
        self.assertEqual(("en", "Room Booking", "3", "2026-09-28"),
                         (prd.lang, prd.title, prd.meta["version"], prd.meta["date"]))
        self.assertEqual({"decided": 17, "assumption": 3, "to-decide": 3, "cancelled": 2},
                         {kind: sum(rule.kind == kind for rule in prd.rules)
                          for kind in ("decided", "assumption", "to-decide", "cancelled")})
        self.assertEqual(["Member", "Librarian", "Check-in", "Closing"], [term.head.rstrip(".") for term in prd.terms])
        self.assertEqual([("C14", (16, 17)), ("C15", (19, 21))], [(c.code, c.refs) for c in prd.criteria[13:15]])
        self.assertEqual([("Q1", "Ana", (9,)), ("Q2", "Ana", (22,)), ("Q3", "Ana", ()), ("Q4", "Luis", (18,))],
                         [(q.code, q.who, q.holds) for q in prd.questions])
        self.assertEqual((5, 3, 4, 3), (len(prd.stories), len(prd.goals), len(prd.non_goals), len(prd.versions)))
        self.assertEqual("Goal", prd.metric_table.head[0])
        self.assertEqual([], prd.unplaced)

    def test_spanish_with_codes_and_without_them(self):
        prd = reader.read_prd(SPANISH, "avisos")
        self.assertEqual("es", prd.lang)
        self.assertEqual("Ana Ejemplo", prd.meta["owner"])
        one, two, three = prd.rules
        self.assertEqual(("contradicts", "Hoy llega al día siguiente"), (one.verdict_kind, one.verdict_rest))
        self.assertEqual(("to-decide", "Luis, con su contador"), (two.kind, two.who))
        self.assertEqual(("cancelled", "2", (1,), ""), (three.kind, three.cancelled_in, three.replaced_by, three.state_rest))
        self.assertEqual([("CA1", (1,)), ("", ())], [(c.code, c.refs) for c in prd.criteria])
        self.assertEqual([("", (1, 2))], [(s.code, s.refs) for s in prd.stories])
        self.assertEqual([("Luis, con su contador", (2,)), ("Ana y Luis", ()), ("Ana", (1, 2))],
                         [(q.who, q.holds) for q in prd.questions])
        self.assertEqual("Lo pidió Luis.", prd.questions[0].body)
        self.assertIn("Las reglas van por tema.", "\n".join(block.text for block in prd.notes))
        self.assertIn("Origen", "\n".join(block.text for block in prd.notes))
        self.assertEqual([], prd.unplaced)

    def test_what_the_format_does_not_name_is_kept_whole(self):
        prd = reader.read_prd(requirements(
            rule("R1"), after="A closing paragraph of the rules.\n\n## User stories\n\n- As a member, I pay.\n\nA loose note.\n\n"
            "## Technical review\n\n### Findings\n\nR1 lives in `pay.go`.\n"), "t")
        self.assertEqual([("Technical review", "### Findings\n\nR1 lives in `pay.go`.")],
                         [(section.title, section.text) for section in prd.unknown])
        self.assertIn("A loose note.", [block.text for block in prd.unplaced])
        self.assertIn("A closing paragraph of the rules.", prd.rules[0].text)

    def test_a_rule_with_errors_of_its_owner_still_prints_what_it_says(self):
        prd = reader.read_prd(requirements(
            "### R1 · decided\n\nNo priority.\n\n### R2 · P1 · maybe (Ana)\n\nFirst.\n\n- one\n- two\n\n- Source: Ana,\n  the second line\n\n"
            "Text after the source.\n\n" + rule("R2")), "t")
        one, two, again = prd.rules
        self.assertEqual(("", "decided", "", ""), (one.priority, one.kind, one.source, one.verdict))
        self.assertEqual(("unknown", "maybe (Ana)", "Ana, the second line"), (two.kind, two.state_rest, two.source))
        self.assertEqual("First.\n\n- one\n- two\n\nText after the source.", two.text)
        self.assertNotEqual(two.key, again.key)

    def test_headings_inside_a_fence_are_text(self):
        prd = reader.read_prd(requirements(rule("R1", text="It writes:\n\n```\n### R9 · P0 · decided\n## Goals\n```")), "t")
        self.assertEqual(["R1"], [rule.code for rule in prd.rules])
        self.assertIn("## Goals", prd.rules[0].text)

    def test_headings_between_the_rules_group_them(self):
        prd = reader.read_prd(requirements("### At the door\n\nIts intro.\n\n#### R1 · P0 · decided\n\nOpen.\n\n### Notices\n\n" + rule("R2")), "t")
        self.assertEqual([("At the door", ["R1"]), ("Notices", ["R2"])],
                         [(theme.name, [rule.code for section in theme.sections for rule in section.rules])
                          for theme in reader.headed_themes(prd)])
        self.assertIn("Its intro.", [block.text for block in prd.notes])

    def test_a_paragraph_splits_by_sentence_without_changing_a_word(self):
        text = ("See art. 5 of the law. The firm Example S.A. de C.V. Signs it (one part. Another part). **Bold. Still bold.** "
                "Is it paid? Yes. It costs 3.50 USD. See `a/b.md`. It ends.")
        parts = reader.sentences(text)
        self.assertEqual(text, " ".join(parts))
        self.assertEqual(["See art. 5 of the law.", "The firm Example S.A. de C.V. Signs it (one part. Another part).",
                          "**Bold. Still bold.**", "Is it paid?", "Yes.", "It costs 3.50 USD.",
                          "See `a/b.md`.", "It ends."], parts)

    def test_codes_and_ranges_are_read_from_a_text(self):
        self.assertEqual([1, 4, 5, 6, 9], reader.cited("Checks R1 and (R4 to R6); see R9.", {1, 4, 5, 6, 9, 12}))


class Themes(unittest.TestCase):
    """The file that groups the rules."""

    def setUp(self):
        self.prd = reader.read_prd(requirements("".join(map(rule, ("R1", "R2", "R3"))) + rule("R4", "cancelled in version 2, replaced by R1")
                                                + rule("R6")), "t")

    def read(self, data):
        return reader.read_themes(data if isinstance(data, str) else json.dumps(data), "t.themes.json", self.prd.rules)

    def test_rules_follow_the_file_and_a_range_skips_the_cancelled(self):
        themes, loose = self.read({"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R3-R6"}, {"name": "b", "rules": "R1"}]}]})
        self.assertEqual([("a", ["R3", "R6"]), ("b", ["R1"])],
                         [(section.name, [rule.code for rule in section.rules]) for section in themes[0].sections])
        self.assertEqual(["R2"], [rule.code for rule in loose])

    def test_each_error_is_named(self):
        section = lambda rules, **more: {"themes": [{"name": "A", "sections": [dict({"name": "a", "rules": rules}, **more)]}]}
        for data, named in (
                (section("R1, R2-R3, R1"), "R1"), (section("R1-R3, R2"), "R2"), (section("R9"), "R9"), (section("R1 and more"), "more"),
                (section(["R1"]), "rules"), (section("R1", color="red"), "color"), ({"theme": []}, "theme"), ({"themes": {}}, "themes"),
                ({"themes": [{"name": "", "sections": []}]}, "name"), ({"themes": [{"name": "A", "sections": ["a"]}]}, "section 1: must be"),
                ([], "themes"), ("{", "JSON"), ('{"themes": [], "themes": []}', "repeated")):
            with self.subTest(data=data), self.assertRaisesRegex(reader.ThemesError, named):
                self.read(data)


class Levels(unittest.TestCase):
    """The spacing of each part, from what it takes at each level."""

    def test_the_first_level_that_fills_the_last_page_wins(self):
        room = program.Room
        table = {"one page": [room(1, .1)], "full": [room(3, .25)], "shrinks": [room(3, .1), room(3, .02), room(2, .9), room(2, .8), room(2, .7)],
                 "to one page": [room(2, .1), room(1, .2)], "never": [room(2, .2), room(2, .1), room(2, .05)],
                 "fits later": [room(2, .5, False), room(2, .4, False), room(2, .3)], "never fits": [room(3, .1, False), room(2, .5, False)]}
        self.assertEqual(({"one page": 0, "full": 0, "shrinks": 2, "to one page": 1, "never": 0, "fits later": 2, "never fits": 1},
                          ["never", "never fits"]), program.choose_levels(table))


class Program(unittest.TestCase):
    """The program, run as a person runs it."""

    @classmethod
    def setUpClass(cls):
        folder = tempfile.TemporaryDirectory(prefix="print-prd-test-")
        cls.addClassCleanup(folder.cleanup)
        cls.top = Path(folder.name).resolve()
        cls.temporary = cls.top / "tmp"
        cls.temporary.mkdir()
        cls.fake = cls.browser_script("fake-browser", FAKE_BROWSER)

    @classmethod
    def browser_script(cls, name, text):
        path = cls.top / name
        path.write_text(text, encoding="utf-8")
        path.chmod(path.stat().st_mode | stat.S_IXUSR)
        return path

    @classmethod
    def new_folder(cls):
        return Path(tempfile.mkdtemp(dir=str(cls.top)))

    @classmethod
    def print_it(cls, text, *args, folder=None, browser=None, themes=None, skill=SKILL, **env):
        """Run the program on doc.md of a folder; the result carries the folder and the pages the browser received."""
        folder = folder or cls.new_folder()
        (folder / "doc.md").write_bytes(text if isinstance(text, bytes) else text.encode("utf-8"))
        if themes is not None:
            (folder / "doc.themes.json").write_text(json.dumps(themes), encoding="utf-8")
        seen = cls.new_folder()
        result = subprocess.run([sys.executable, "-I", str(skill / "scripts/print_prd.py"), str(folder / "doc.md"),
                                 "--browser", str(browser or cls.fake), *map(str, args)], capture_output=True, text=True,
                                env=dict(dict(os.environ, SEEN_PAGES=str(seen), XDG_CONFIG_HOME=str(cls.top / "config"), TMPDIR=str(cls.temporary)), **env))
        result.folder = folder
        result.pages = {path.stem: path.read_text(encoding="utf-8") for path in seen.iterdir()}
        return result

    def pdfs(self, folder):
        return sorted(path.name for path in folder.iterdir() if path.suffix == ".pdf")


class Delivery(Program):
    def older(self, *names):
        folder = self.new_folder()
        for name in names or ("doc.pdf", "doc-annexes.pdf"):
            (folder / name).write_bytes(b"older")
        return folder

    def test_both_pdfs_replace_the_older_ones(self):
        folder = self.older()
        result = self.print_it(EXAMPLE.read_text(encoding="utf-8"), folder=folder, themes=THEMES)
        self.assertEqual((0, ""), (result.returncode, result.stderr))
        self.assertIn("23 live and 2 cancelled", result.stdout)
        for name in ("doc.pdf", "doc-annexes.pdf"):
            self.assertTrue((folder / name).read_bytes().startswith(b"%PDF"), name)
        self.assertEqual(["doc-annexes.pdf", "doc.md", "doc.pdf", "doc.themes.json"], sorted(path.name for path in folder.iterdir()))

    def test_what_cannot_be_used_is_refused(self):
        text = requirements(rule("R1"))
        for name, args, content, themes, named in (
                ("themes", (), text, {"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R7"}]}]}, "R7"),
                ("themes file", ("--themes", "absent.json"), text, None, "absent.json"), ("brand", ("--brand", "absent"), text, None, "absent"),
                ("encoding", (), b"# \xff\xfe", None, "UTF-8")):
            with self.subTest(name):
                result = self.print_it(content, *args, folder=self.older(), themes=themes)
                self.assertEqual(2, result.returncode, result.stderr)
                self.assertIn(named, result.stderr)
                self.assertEqual({}, result.pages)
                self.assertEqual(b"older", (result.folder / "doc.pdf").read_bytes())

    def test_without_a_pdf_it_leaves_both_pages_and_names_the_older_pdfs(self):
        for name, code, browser, env in (("no browser", 3, self.top / "absent", {}), ("it fails", 4, None, {"FAKE_FAILS": "1"})):
            with self.subTest(name):
                result = self.print_it(requirements(rule("R1")), folder=self.older(), browser=browser, **env)
                self.assertEqual(code, result.returncode, result.stderr)
                self.assertIn("From an earlier run", result.stderr)
                self.assertEqual("", result.stdout)
                self.assertEqual(b"older", (result.folder / "doc.pdf").read_bytes())
                for page in ("doc.print.html", "doc-annexes.print.html"):
                    self.assertIn("It does one thing." if page == "doc.print.html" else "Ana", (result.folder / page).read_text(encoding="utf-8"))

    def test_when_one_pdf_cannot_be_written_neither_is(self):
        linked = self.new_folder()
        (linked / "other").write_bytes(b"of someone else")
        (linked / "doc.pdf").symlink_to("other")
        for name, folder in (("over an older one", self.older("doc.pdf")), ("over a link", linked), ("in an empty folder", self.new_folder())):
            with self.subTest(name):
                (folder / "doc-annexes.pdf").mkdir()
                first = folder / "doc.pdf"
                before = (first.is_symlink(), first.exists() and first.read_bytes())
                result = self.print_it(requirements(rule("R1")), folder=folder)
                self.assertEqual(4, result.returncode, result.stderr)
                self.assertEqual(before, (first.is_symlink(), first.exists() and first.read_bytes()))

    def test_a_link_at_a_destination_is_replaced_and_never_followed(self):
        for names, browser in ((("doc.pdf", "doc-annexes.pdf"), None), (("doc.print.html", "doc-annexes.print.html"), self.top / "absent")):
            folder = self.new_folder()
            (folder / "other").write_bytes(b"of someone else")
            for name in names:
                (folder / name).symlink_to("other")
            self.print_it(requirements(rule("R1")), folder=folder, browser=browser)
            for name in names:
                with self.subTest(name):
                    self.assertFalse((folder / name).is_symlink())
                    self.assertGreater((folder / name).stat().st_size, 500)
            self.assertEqual(b"of someone else", (folder / "other").read_bytes())

    def test_a_page_number_the_pdf_does_not_give_is_not_delivered(self):
        result = self.print_it(EXAMPLE.read_text(encoding="utf-8"), themes=THEMES, FAKE_LOSES="R9")
        self.assertEqual(5, result.returncode, result.stderr)
        self.assertIn("R9", result.stderr)
        self.assertEqual([], self.pdfs(result.folder))

    def test_the_page_numbers_are_those_of_the_spacing_delivered(self):
        result = self.print_it(EXAMPLE.read_text(encoding="utf-8"), themes=THEMES, FAKE_LONG="theme-1")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn("tighter spacing, 1 to 4: Booking a room 1", result.stdout)
        page = program.engine.read_pdf(result.folder / "doc.pdf").targets["theme-2"][0]
        self.assertEqual([str(page)], re.findall(r'<a href="#theme-2">.*?<span>(\d+)</span></a>', result.pages["main"]))

    def test_a_private_text_stops_the_run_without_a_browser_and_is_never_repeated(self):
        profile = self.top / "config/hive/brands/example/brand.json"
        profile.parent.mkdir(parents=True)
        profile.write_text(json.dumps({"name": "Example Company", "colors": {"deep": "#1f2a37"}, "privateTerms": ["Acme Labs"]}), encoding="utf-8")
        named = {"themes": [{"name": "Acme Labs", "sections": [{"name": "a", "rules": "R1"}]}]}
        plain, forbid = requirements(rule("R1")), ("--forbid", "other", "acme labs")
        for name, text, themes, args, said in (
                ("a rule", requirements(rule("R1", text="It calls  Ac**me**\nLabs every day.")), None, forbid, "line 6, R1: --forbid, item 2"),
                ("the title", plain.replace("# T", "# Acme Labs"), None, forbid, "line 1, “[private]”: --forbid, item 2"),
                ("an address", requirements(rule("R1", text="[Site](https://acme-labs.example)")), None, forbid, "line 6, R1: --forbid, item 2"),
                ("the themes file", plain, named, forbid, "the themes file, theme 1: --forbid, item 2"),
                ("a term of the brand", plain, named, ("--brand", "example"), "the themes file, theme 1: privateTerms, item 1"),
                ("a path", requirements(rule("R1", text="See `/Users/me/notes.md`.")), None, (), "line 6, R1: “/Users/me/notes.md")):
            with self.subTest(name):
                result = self.print_it(text, *args, browser=self.top / "absent", themes=themes)
                self.assertEqual(5, result.returncode, result.stderr)
                self.assertIn(said, result.stderr)
                self.assertIn("1 finding in 1 check", result.stderr)
                self.assertNotRegex((result.stderr + result.stdout).lower(), "acme|labs")
                self.assertEqual([], [path.name for path in result.folder.iterdir() if path.name not in ("doc.md", "doc.themes.json")])
        refused = self.print_it(plain, *forbid, themes={"themes": [{"name": "Acme Labs", "sections": [{"name": "a", "rules": "R7"}]}]})
        self.assertEqual(2, refused.returncode)
        self.assertNotIn("acme", refused.stderr.lower())

    def test_what_the_checks_find_is_not_delivered(self):
        measured = {"check": "type size", "allowed": "8 pt or more", "found": "7 pt", "text": "Small", "line": 7, "tag": "p", "classes": "note"}
        for name, env, said in (("the measured page", {"FAKE_MEASURE": json.dumps({"findings": [measured]})}, 'line 7, <p class="note">: 7 pt, “Small”'),
                                ("a repeated bookmark", {"FAKE_REPEATS": "Booking a room"}, "“Booking a room”, one more than the headings"),
                                ("another typeface", {"FAKE_FONT": "Arial"}, "the PDF: Arial")):
            with self.subTest(name):
                result = self.print_it(EXAMPLE.read_text(encoding="utf-8"), folder=self.older(), themes=THEMES, **env)
                self.assertEqual(5, result.returncode, result.stderr)
                self.assertRegex(result.stderr, r"nothing was delivered: \d findings? in 1 check\.")
                self.assertIn(said, result.stderr)
                self.assertEqual([b"older"] * 2, [(result.folder / pdf).read_bytes() for pdf in ("doc.pdf", "doc-annexes.pdf")])
                for rejected in re.search("The rejected PDFs are (.*) and (.*)", result.stderr).groups():
                    self.assertTrue(Path(rejected).read_bytes().startswith(b"%PDF"), rejected)

    def test_a_page_that_could_not_be_measured_is_not_delivered(self):
        result = self.print_it(requirements(rule("R1")), FAKE_MEASURE='{"error": "TypeError: x"}')
        self.assertEqual((4, []), (result.returncode, self.pdfs(result.folder)))
        self.assertTrue((result.folder / "doc.print.html").exists())

    def test_only_the_measured_copy_names_the_lines_of_the_document(self):
        result = self.print_it(EXAMPLE.read_text(encoding="utf-8"), themes=THEMES)
        text = EXAMPLE.read_text(encoding="utf-8").split("\n")
        self.assertNotIn("data-line", result.pages["main"] + result.pages["annexes"])
        rules = re.findall(r'<div class="entry " id="(R[0-9]+)" data-line="([0-9]+)"', result.pages["main-measured"])
        self.assertEqual(23, len(rules))
        for code, line in rules:
            self.assertRegex(text[int(line) - 1], "^### %s " % code)

    def test_what_depends_on_the_owner_is_delivered_and_listed(self):
        long = " ".join(["word"] * 90) + "."
        split = " ".join("Sentence number %d has some more words to read." % at for at in range(12))
        result = self.print_it(requirements(rule("R1", text=long) + rule("R2", text="It calls [Name].") + rule("R3", text="It shows \U0001F984.") + rule("R4", text=split)), FAKE_FONT="Arial")
        self.assertEqual((0, ""), (result.returncode, result.stderr))
        self.assertEqual(["doc-annexes.pdf", "doc.pdf"], self.pdfs(result.folder))
        for said in ("5 findings in 4 checks. It was printed as it is.", "line 6, R1: 90 words", "line 13, R2: “[Name]”", "line 20, R3: “\U0001F984” U+1F984", "the PDF: Arial"):
            self.assertIn(said, result.stdout)

    def test_a_large_document_says_little(self):
        rules = "".join(rule("R%d" % number, text="Rule %d of [Name]. " % number + "It says more. " * 9) for number in range(1, 801))
        result = self.print_it(requirements(rules, before="## Non-goals\n\n%s" % "".join(
            "Loose paragraph %d, with some words.\n\n" % at for at in range(300))),
                               themes={"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R2-R9"}]}]})
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertLessEqual(len(result.stdout.encode("utf-8")), 8000)
        self.assertRegex(result.stdout, r"792 live rules in no theme, in the last chapter: R1, R10 to R800")
        full = Path(re.search("The whole list is in (.*)", result.stdout).group(1)).read_text(encoding="utf-8")
        self.assertEqual(800, full.count("“[Name]”"))


class Pages(Program):
    """What the two pages hold."""

    def shown(self, result):
        self.assertEqual(0, result.returncode, result.stderr)
        body = lambda page: re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", page.split("<body", 1)[1])))
        return {name: body(page) for name, page in result.pages.items()}

    def test_markup_of_the_document_comes_out_as_text(self):
        hostile = '<script>alert(1)</script> <img src=x onerror=alert(2)> [bad](javascript:alert(3)) [file](../other.md) [site](https://example.com/2026-01-02/a)'
        result = self.print_it(requirements(rule("R1", text=hostile), before="## Problem\n\n%s\n" % hostile,
                                            after="## Notes %s\n\n%s\n" % (hostile, hostile)).replace("# T", "# T " + hostile, 1))
        shown = self.shown(result)
        self.assertIn("<script>alert(1)</script>", shown["main"])
        self.assertIn("bad file site", shown["main"])
        self.assertNotRegex(shown["main"] + shown["annexes"], r"javascript:|other\.md")
        for page in (result.pages["main"], result.pages["annexes"]):
            self.assertNotRegex(page, r"<script|<img src=x|href=\"(?!#|https://example\.com/2026-01-02/a)")
        self.assertIn('href="https://example.com/2026-01-02/a"', result.pages["main"])

    def test_text_without_a_place_goes_to_the_last_annex_and_is_named(self):
        text = requirements(rule("R1"), before="## Non-goals\n\nA loose paragraph.\n\n- One thing.\n", after="## Risks\n\nIt may rain.\n")
        result = self.print_it(text)
        annexes = self.shown(result)["annexes"]
        self.assertIn("It may rain.", annexes)
        self.assertIn("A loose paragraph.", annexes.split("Risks")[-1])
        self.assertRegex(result.stdout, r"line [0-9]+: .*A loose paragraph")

    def test_a_text_the_layout_drops_is_noticed(self):
        prd = reader.read_prd(EXAMPLE.read_text(encoding="utf-8"), "prd")
        themes, loose = reader.read_themes(json.dumps(THEMES), "t", prd.rules)
        whole = program.layouts.Layout(prd, themes, loose, None, ["a.pdf", "b.pdf"], "letter")
        self.assertEqual([], program.checks.not_printed(prd, whole, (whole.main([]), whole.annexes([])[0])))
        whole.stories = lambda: ""
        self.assertEqual([story.line for story in prd.stories],
                         [block.line for block in program.checks.not_printed(prd, whole, (whole.main([]), whole.annexes([])[0]))])

    def test_a_row_for_each_thing_to_decide(self):
        text = requirements(rule("R1", "to decide (Ana answers)", priority="P2") + rule("R2", "to decide (Luis answers)", priority="P0") + rule("R3"),
                            after="## Open questions\n\n- Q1. **Which one? And when?** Holds back: R1. Answers: Ana.\n- Q2. **Why?** Answers: Ana.\n")
        main = self.print_it(text).pages["main"]
        table = main.split('<table class="pending">')[1].split("</table>")[0]
        self.assertEqual(["P0", "P2"], re.findall(r'class="state[^"]*">(P\d)<', table))
        self.assertIn("Which one?", table)
        self.assertNotIn("And when?", table)
        self.assertNotIn("Why?", table)

    def test_the_title_of_what_is_left_counts_decisions(self):
        for text, said in ((requirements(rule("R1", "to decide (Ana answers)")), "1 decision"),
                           (requirements(rule("R1", "to decide (Ana answers)") + rule("R2", "to decide (Ana answers)")), "2 decisions")):
            self.assertRegex(self.shown(self.print_it(text))["main"], r"What is left to decide %s\b(?!s)" % said)

    def test_in_a_priority_what_waits_for_a_decision_goes_first(self):
        text = requirements(rule("R1", priority="P0") + rule("R2", "to decide (the lawyer answers)", priority="P0") + rule("R3", "to decide (Ana answers)"),
                            after="## Open questions\n\n- **Q1. Which paper?** Holds back: R1. Answers: Luis.\n")
        table = self.print_it(text).pages["main"].split('<table class="pending">')[1].split("</table>")[0]
        self.assertEqual(["2", "1", "3"], re.findall(r'href="#R(\d)"', table))
        self.assertIn("<td>The lawyer</td>", table)

    def test_the_short_source_says_who_decided(self):
        for source, short in (("the writer, from R1; decided by Ana, 2026-01-02 (D13); updated by Luis, 2026-02-03", "Ana, Jan 2, 2026 (D13)"),
                              ("the writer, from R1; Luis, 2026-02-03", "the writer, from R1"),
                              ("PRD 2; decided by Ana, 2026-01-02 (D41: R1 stays; no screen)", "Ana, Jan 2, 2026"),
                              ("Ana (D1: a; b), 2026-01-02; Luis", "Ana, Jan 2, 2026"),
                              ("PRD 2; priority decided by Ana, 2026-01-02", "PRD 2"),
                              ("PRD 2; priority decided by Luis, 2026-01-01; decided by Ana, 2026-01-02 (D9; the tax waits (Q1))", "Ana, Jan 2, 2026"),
                              ("Notes. Decided by Ana, 2026-01-02. Then more.", "Ana, Jan 2, 2026")):
            with self.subTest(source):
                pages = self.print_it(requirements(rule("R1").replace("Ana, 2026-01-02", source))).pages
                self.assertEqual([short], re.findall(r'<span class="source">(.*?)</span>', re.sub(r"</?a[^>]*>", "", pages["main"])))
                self.assertIn("Where each rule comes from", pages["annexes"])

    def test_what_changed_is_a_list_cut_at_a_sentence(self):
        long = "It says one thing. " + "This sentence is long enough to go past the limit " * 5 + "and ends."
        text = requirements(rule("R1"), after="## Version history\n\n- **v2 · 2026-02-01 · draft**\n  - Added: R1.\n  - %s\n- **v1 · 2026-01-02 · draft**\n  - Added: R1.\n" % long)
        changes = self.print_it(text).pages["main"].split('id="changes"')[1].split('<p class="note">')[0]
        self.assertEqual(["<b>Added:</b> R1.", "It says one thing."],
                         [re.sub(r"</?a[^>]*>", "", item) for item in re.findall(r"<li>(.*?)</li>", changes)])
        self.assertNotRegex(changes, r"<td|…")

    def test_the_notes_of_the_document_go_to_an_annex_of_their_own(self):
        text = requirements("Rules 5 and later go last.\n\n" + rule("R1"),
                            before="- **Version:** 2\n- **Origin:** the paper of March.\n\nHow to read the rules:\n\n- **Priority.** P0 goes first.\n\n"
                                   "Terms:\n\n- **Paper.** A sheet.\n")
        shown = self.shown(self.print_it(text))
        self.assertIn("Notes of the document", shown["annexes"])
        for note in ("the paper of March.", "P0 goes first.", "Rules 5 and later go last."):
            self.assertNotIn(note, shown["main"])
            self.assertIn(note, shown["annexes"].split("Notes of the document")[-1])
        self.assertIn("A sheet.", shown["main"])
        self.assertNotIn("Markdown", shown["main"] + shown["annexes"])  # its reader does not know the word

    def test_the_states_of_a_chapter_have_no_loose_separator(self):
        page = self.print_it(EXAMPLE.read_text(encoding="utf-8"), themes=THEMES).pages["main"]
        captions = re.findall(r'<div class="chapter-states">.*?<p>(.*?)</p>', page)
        self.assertEqual("<span>6 decided</span> <span>1 assumption</span> <b>1 to decide</b>", captions[0])

    def test_dates_and_units_change_only_outside_code(self):
        text = requirements(rule("R1"), after="## Version history\n\n- **v1 · 2026-01-02 · draft**\n  - Added: R1, see `notes/2026-01-02-a.md` and `2026-01-02`, from 46 h to `48 h`.\n")
        result = self.print_it(text)
        annexes = self.shown(result)["annexes"]
        self.assertIn("Jan 2, 2026", annexes)
        self.assertIn("notes/2026-01-02-a.md and 2026-01-02", annexes)
        self.assertIn("from 46\u00a0h to <code>48 h</code>", result.pages["annexes"])

    def test_the_tabs_fit_whatever_the_number_of_themes(self):
        themes = {"themes": [{"name": "Theme %d" % at, "sections": [{"name": "a", "rules": "R%d" % at}]} for at in range(1, 61)]}
        page = self.print_it(requirements("".join(rule("R%d" % at) for at in range(1, 61))), themes=themes).pages["main"]
        tops = [float(top) for top in re.findall(r"margin-top:([0-9.]+)mm; text-align", page)]
        self.assertEqual((60, sorted(set(tops))), (len(tops), tops))
        self.assertLessEqual(tops[-1] + program.layouts.TAB_HEIGHT, 279.4 - 16)

    def test_a_document_with_few_parts_shows_no_empty_title(self):
        shown = self.shown(self.print_it(requirements(rule("R1"))))
        for title in ("Goals", "Non-goals", "User stories", "Terms", "Acceptance criteria", "Rules without a test", "Open questions",
                      "What changed", "What is left to decide"):
            self.assertNotIn(title, shown["main"])


class RealBrowser(Program):
    """The example printed with the installed browser."""

    def test_the_example_prints_on_both_papers_and_reaches_no_remote_host(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the printed PDFs were not checked")
        logs = self.new_folder()
        browser = self.browser_script("recorded-browser", RECORDED_BROWSER)
        for paper, size in (("letter", (612, 792)), ("a4", (595, 842))):
            with self.subTest(paper):
                result = self.print_it(EXAMPLE.read_text(encoding="utf-8"), "--paper", paper, browser=browser, themes=THEMES,
                                       REAL_BROWSER=real, NET_LOGS=str(logs))
                self.assertEqual(0, result.returncode, result.stderr)
                for name in ("doc.pdf", "doc-annexes.pdf"):
                    pdf = program.engine.read_pdf(result.folder / name)
                    self.assertEqual({size}, {(round(width), round(height)) for width, height in pdf.sizes})
        records = [read_net_log(path) for path in logs.glob("net-*.json")]
        self.assertGreater(len(records), 3)
        for log in records:
            self.assertEqual([], missing_net_log_names(log), "the net-log lacks names this test reads")
            self.assertEqual([], remote_contacts(log))
            self.assertEqual({json.dumps({"bypass_list": ["<-loopback>"], "single_proxy": ["[127.0.0.1:9]"]})},
                             {json.dumps(proxy) for proxy in proxy_configs(log)})


    def test_the_problem_starts_a_page_when_the_contents_fill_most_of_theirs(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the pages were not checked")
        for sections, pages in ((2, 0), (100, 1)):
            with self.subTest(sections=sections):
                text = requirements("".join(rule("R%d" % at) for at in range(1, sections + 1)), before="## Problem\n\nIt is slow.\n")
                themes = {"themes": [{"name": "A", "sections": [{"name": "Section %d" % at, "rules": "R%d" % at} for at in range(1, sections + 1)]}]}
                result = self.print_it(text, browser=real, themes=themes)
                self.assertEqual(0, result.returncode, result.stderr)
                targets = program.engine.read_pdf(result.folder / "doc.pdf").targets
                self.assertEqual(pages, targets["problem"][0] - targets["opening"][0])

    def changed_skill(self, style):
        """A copy of the skill whose style sheet of this document ends with one more rule."""
        skill = self.new_folder() / "create-report"
        shutil.copytree(str(SKILL), str(skill))
        for other in ("create-prd", "create-issue"):
            (skill.parent / other).symlink_to(SKILL.parent / other)
        with (skill / "assets/print/prd.css").open("a", encoding="utf-8") as sheet:
            sheet.write(style)
        return skill

    def test_a_defect_of_the_look_stops_the_delivery(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the page was not measured")
        name = "A theme with a name so long that it needs more than one line of its band"
        text = requirements(rule("R1", text="One.") + rule("R2", text="- a\n- b") + rule("R3", text="Three."))
        themes = {"themes": [{"name": name, "sections": [{"name": "a", "rules": "R1-R3"}]}]}
        for case, style, said in (
                ("a theme name that does not fit", ".chapter-band h1{ white-space:nowrap; }", ("text past the page margin", "<h1>: ", "“A theme with a name")),
                ("a text out of its column", "#R1 .entry-text{ padding-left:6px; }", ("alignment of a column", "line 6, ")),
                ("a list out of its column", "#R2 ul{ margin-left:6px; }", ("alignment of a column", "in column 2 of its rows"))):
            with self.subTest(case):
                result = self.print_it(text, browser=real, themes=themes, skill=self.changed_skill(style))
                self.assertEqual(5, result.returncode, result.stdout + result.stderr)
                for part in said:
                    self.assertIn(part, result.stderr)
                self.assertEqual([], self.pdfs(result.folder))

    def test_what_an_owner_may_write_never_stops_the_delivery(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the page was not measured")
        word = "Incomprehensibilities" * 4
        texts = ("- one\n- two", "1. one\n2. two", "> quoted", "```\ncode\n```", "| a | b |\n|---|---|\n| 1 | 2 |", "#### A heading\n\nText.", word + " 漢.", "One.", "One.", "A longer text.")
        sources = {7: word * 2, 8: word * 2, 9: "Luis", 10: "Eva"}
        text = requirements("".join(rule("R%d" % at, "assumption" if at % 2 else "to decide", text=one).replace("Ana", sources.get(at, "Ana"))
                                    for at, one in enumerate(texts, 1)),
                            before="## Goals\n\n- %s\n" % word, after="## Acceptance criteria\n\n- **C1 (R1).** One.\n- **C2 (R2).**\n  - only nested\n\n"
                                   "## Open questions\n\n- **Q1. %s?** Holds back: R1. Answers: %s.\n" % (word, word)).replace("# T", "# T " + word, 1)
        themes = {"themes": [{"name": word, "sections": [{"name": word, "rules": "R1-R6"}, {"name": "b", "rules": "R7, R8"}, {"name": "c", "rules": "R9, R10"}]}]}
        for paper in ("letter", "a4"):
            with self.subTest(paper):
                result = self.print_it(text, "--paper", paper, browser=real, themes=themes)
                self.assertEqual((0, ""), (result.returncode, result.stderr))
                self.assertIn("U+6F22", result.stdout)

    def test_tables_share_their_edges_and_no_text_is_too_small(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the page was not measured")
        text = EXAMPLE.read_text(encoding="utf-8")
        text = re.sub(r"(?ms)^\|.*?\n\n", "- **O1.** Bookings without a call.\n- **O2.** Empty rooms.\n\n", text, count=1)
        page = self.print_it(text, themes=THEMES).pages["main"]
        script = """<script>
            const right = one => Math.round(one.getBoundingClientRect().right), size = one => parseFloat(getComputedStyle(one).fontSize) * .75;
            const words = [...document.querySelectorAll("body *")].filter(one => [...one.childNodes].some(node => node.nodeType === 3 && node.data.trim())
                && !["SCRIPT", "STYLE"].includes(one.tagName));
            const cells = document.querySelector(".goals tbody tr").cells;
            document.documentElement.textContent = "MEASURED" + JSON.stringify({
                edges: [...document.querySelectorAll("table")].map(right), smallest: Math.min(...words.map(size)),
                goal: size(cells[1].querySelector("p") || cells[1]), measure: size(cells[2].querySelector("p") || cells[2])}) + "MEASURED";
            </script></body>"""
        page = re.sub(r"<meta[^>]*Content-Security-Policy[^>]*>", "", page, flags=re.I).replace("</body>", script)
        folder = self.new_folder()
        (folder / "page.html").write_text(page, encoding="utf-8")
        result = subprocess.run([real, "--headless", "--disable-gpu", "--no-first-run", "--disable-extensions", "--disable-background-networking",
                                 "--proxy-server=127.0.0.1:9", "--proxy-bypass-list=<-loopback>", "--disable-component-update", "--window-size=1000,1000",
                                 "--user-data-dir=%s" % (folder / "profile"), "--dump-dom", (folder / "page.html").as_uri()], capture_output=True, text=True)
        measured = json.loads(html.unescape(result.stdout.split("MEASURED")[1]))
        self.assertGreater(len(measured["edges"]), 2)
        self.assertEqual(1, len(set(measured["edges"])), measured["edges"])
        self.assertGreaterEqual(round(measured["smallest"], 2), 8)
        self.assertLess(measured["measure"], measured["goal"])


del Program  # only its subclasses hold tests


if __name__ == "__main__":
    unittest.main()
