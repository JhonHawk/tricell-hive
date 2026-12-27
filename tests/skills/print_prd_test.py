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
import time
import unittest

from net_log import missing_net_log_names, proxy_configs, read_net_log, remote_contacts


ROOT = Path(__file__).resolve().parents[2]
SKILL = ROOT / "content/skills/create-report"
EXAMPLE = SKILL / "assets/print/examples/prd.md"


def load(name):
    spec = importlib.util.spec_from_file_location(name, str(SKILL / "scripts" / (name + ".py")))
    module = importlib.util.module_from_spec(spec)
    sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder
    spec.loader.exec_module(module)
    return module


reader, linked, program = load("prd_reader"), load("prd_links"), load("print_prd")
THEMES = json.loads(EXAMPLE.with_name("prd.themes.json").read_text(encoding="utf-8"))
LINKS = json.loads(EXAMPLE.with_name("prd.links.json").read_text(encoding="utf-8"))

# Stands in for the browser: each part of the page takes one page of the PDF, and every id is on that of its part.
# The part FAKE_LONG names takes a second page, nearly empty, until its spacing is tighter, and the id FAKE_LATER names stands a
# page after its part. The part FAKE_STUCK names takes a page more at any spacing, and even one more when it is tighter. Each heading
# has its bookmark, and the one FAKE_REPEATS names has two. The run that measures the main page answers with FAKE_MEASURE, by default
# no finding.
FAKE_BROWSER = textwrap.dedent("""\
    #!/usr/bin/env python3
    import base64, html, os, re, sys, urllib.parse, urllib.request
    if os.environ.get("FAKE_FAILS"):
        sys.exit(int(os.environ["FAKE_FAILS"]))
    page = open(urllib.request.url2pathname(urllib.parse.urlsplit(sys.argv[-1]).path), encoding="utf-8").read()
    name = "annexes" if "-annexes" in sys.argv[-1] else "main"
    if "--dump-dom" in sys.argv:
        fence = re.search("const FENCE = '([0-9a-f]{32})'", page).group(1)
        said = os.environ.get("FAKE_MEASURE", '{"findings": []}') if name == "main" else '{"findings": []}'
        open(os.path.join(os.environ["SEEN_PAGES"], name + "-measured.html"), "w", encoding="utf-8").write(page)
        print(fence + base64.b64encode(said.encode()).decode() + fence + "</html>")
        sys.exit()
    open(os.path.join(os.environ["SEEN_PAGES"], name + ".html"), "w", encoding="utf-8").write(page)
    parts, dests, pages = re.split('(?=<section id=)', page)[1:], [], 0
    for part in parts:
        keys = re.findall(' id="([^"]+)"', part)
        tight = " tight-" in part.split(">")[0]
        long = (keys[0] == os.environ.get("FAKE_LONG") and not tight) + (keys[0] == os.environ.get("FAKE_STUCK")) * (1 + tight)
        dests += ["/%s [%d 0 R /XYZ 0 700 0]" % (key, 4 + pages + (long * key.startswith("end-") or key == os.environ.get("FAKE_LATER"))) for key in keys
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
    objects += ["<< /BaseFont /%s >>" % os.environ.get("FAKE_FONT", "Figtree"), "<< /Producer (Skia/PDF m%s) >>" % os.environ.get("FAKE_VERSION", "140")]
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


# One of each construct of Markdown that the converter knows, and two it does not.
SAMPLE = textwrap.dedent("""\
    # PRD: Returns

    Version 2 · iterating

    ## Problem

    Customers **cannot** return an order from the *app*; they call `support`.
    See [the policy](https://example.com/policy).

    ## Requirements

    ### R3 · P0 · decided

    A returned order cannot be returned again.

    - Source: Ana, 2026-11-10
    - Verdict: exists

    ## Summary

    | Code | Priority | Rule | State | Source | Verdict |
    | --- | --- | --- | --- | --- | --- |
    | R1 | P0 | A customer returns an order within 30 days | decided | Ana, 2026-11-10 | not checked |
    | R2 | P1 | A refund over $500 needs a supervisor | to decide | Ana, 2026-11-12 | not checked |

    ## User stories

    - As a customer I return an order
      - from the order list
    - As a supervisor I approve a refund

    1. Open the order
    2. Tap return

    > Quoted note from the author.

    ```
    status = "returned"
    ```

    ---

    ## Version history

    - **Version 1** · 2026-11-10 · iterating
      - Added: R1 to R3.

    Closing paragraph with a footnote[^1] and an image ![logo](http://tracker.example/logo.png).
""")


def requirements(rules, before="", after=""):
    return "# T\n\n%s\n## Requirements\n\n%s\n%s" % (before, rules, after)


def rule(code, state="decided", text="It does one thing.", priority="P1"):
    return "### %s · %s · %s\n\n%s\n\n- Source: Ana, 2026-01-02\n- Verdict: new\n\n" % (code, priority, state, text)


class Conversion(unittest.TestCase):
    """The Markdown of a document, as markup."""

    def body(self, markdown):
        return reader.markdown.convert(textwrap.dedent(markdown))

    def test_each_construct_of_the_prd_format_becomes_its_element(self):
        page = reader.markdown.convert(SAMPLE)
        self.assertIn("<h1>PRD: Returns</h1>", page)
        self.assertIn("<h2>Requirements</h2>", page)
        self.assertRegex(page, r"(?s)<h3>R3 · P0 · decided</h3>\s*<p>A returned order cannot be returned again\.</p>"
                               r"\s*<ul>\s*<li>Source: Ana, 2026-11-10</li>\s*<li>Verdict: exists</li>")
        self.assertRegex(page, r"(?s)<li><strong>Version 1</strong> · 2026-11-10 · iterating\s*<ul>\s*<li>Added: R1 to R3\.</li>")
        self.assertIn("<strong>cannot</strong>", page)
        self.assertIn("<em>app</em>", page)
        self.assertIn("<code>support</code>", page)
        self.assertIn('<a href="https://example.com/policy">the policy</a>', page)
        self.assertRegex(page, r"<th[^>]*>Priority</th>")
        self.assertIn("<td>A refund over $500 needs a supervisor</td>", page)
        self.assertRegex(page, r"(?s)<ul>\s*<li>As a customer I return an order\s*<ul>\s*<li>from the order list</li>")
        self.assertRegex(page, r"(?s)<ol>\s*<li>Open the order</li>\s*<li>Tap return</li>\s*</ol>")
        self.assertRegex(page, r"(?s)<blockquote>\s*<p>Quoted note from the author\.</p>")
        self.assertIn("<pre><code>status = &quot;returned&quot;\n</code></pre>", page)
        self.assertIn("<hr>", page)

    def test_a_construct_outside_the_subset_stays_as_literal_text(self):
        markup = reader.markdown.convert(SAMPLE)
        self.assertIn("footnote[^1]", markup)
        self.assertIn("![logo](http://tracker.example/logo.png)", markup)

    def test_a_heading_keeps_a_trailing_hash_that_belongs_to_its_text(self):
        self.assertIn("<h2>Support for C#</h2>", self.body("## Support for C#\n"))
        self.assertIn("<h2>Title</h2>", self.body("## Title ##\n"))

    def test_a_paragraph_line_that_starts_with_a_number_stays_in_the_paragraph(self):
        self.assertIn("<p>Released in 2026. It was good.</p>", self.body("Released in\n2026. It was good.\n"))

    def test_an_ordered_list_keeps_the_number_it_starts_at(self):
        body = self.body("""\
            Before.

            3. third
            4. fourth
        """)
        self.assertRegex(body, r'(?s)<ol start="3">\s*<li>third</li>\s*<li>fourth</li>')

    def test_a_line_with_a_pipe_above_a_rule_is_not_a_table(self):
        body = self.body("a | b\n---\nnext\n")
        self.assertNotIn("<table>", body)
        self.assertIn("a | b", body)
        self.assertIn("<hr>", body)

    def test_a_longer_fence_holds_a_shorter_one(self):
        body = self.body("````\n```\ninner\n```\n````\n")
        self.assertEqual(body.count("<pre>"), 1)
        self.assertIn("```\ninner\n```\n</code></pre>", body)

    def test_a_fenced_block_under_a_list_item_keeps_its_lines(self):
        body = self.body("""\
            - step

              ```
              a | b
              # not a heading
              ```
            - next
        """)
        self.assertIn("<pre><code>a | b\n# not a heading\n</code></pre>", body)
        self.assertEqual(body.count("<ul>"), 1)
        self.assertNotIn("<h1>", body)

    def test_an_unindented_continuation_line_stays_in_its_item(self):
        body = self.body("- item one that wraps\nonto the next line\n- item two\n")
        self.assertEqual(body.count("<ul>"), 1)
        self.assertIn("<li>item one that wraps onto the next line</li>", body)

    def test_a_table_with_a_short_separator_row_is_a_table(self):
        body = self.body("| a | b |\n|--|:-:|\n| 1 | 2 |\n")
        self.assertRegex(body, r"<th[^>]*>a</th>")
        self.assertRegex(body, r"<td[^>]*>2</td>")

    def test_code_in_three_backticks_inside_a_line_does_not_open_a_fence(self):
        body = self.body("```inline``` is code\n\nNext paragraph.\n\n## Heading\n")
        self.assertNotIn("<pre>", body)
        self.assertIn("is code", body)
        self.assertIn("<p>Next paragraph.</p>", body)
        self.assertIn("<h2>Heading</h2>", body)

    def test_a_wrapped_item_line_that_starts_with_a_number_stays_in_the_item(self):
        body = self.body("- released in\n  2024. Then more\n- next\n")
        self.assertIn("<li>released in 2024. Then more</li>", body)
        self.assertNotIn("<ol", body)

    def test_a_table_under_a_list_item_is_a_table(self):
        body = self.body("""\
            - item

              | a | b |
              | --- | --- |
              | 1 | 2 |
        """)
        self.assertRegex(body, r"(?s)<li>item\s*<table>")

    def test_a_link_target_keeps_its_parentheses_and_never_holds_a_code_span(self):
        body = self.body("[a](http://a.b/c_(d)) and [b](https://x/`y`)\n")
        self.assertIn('<a href="http://a.b/c_(d)">a</a>', body)
        self.assertNotIn("\x00", body)
        self.assertIn("<code>y</code>", body)

    def test_short_columns_are_marked_and_the_long_one_is_not(self):
        markup = reader.markdown.convert(SAMPLE)
        for short in ("R1", "P0", "to decide", "Ana, 2026-11-10", "not checked"):
            self.assertIn('<td class="short">%s</td>' % short, markup)
        self.assertIn("<td>A customer returns an order within 30 days</td>", markup)

    def test_a_table_of_many_short_columns_is_left_free_to_wrap(self):
        row = "| " + " | ".join(["eighteen chars txt"] * 8) + " |"
        self.assertNotIn('class="short"', reader.markdown.convert("\n".join([row, "|" + " --- |" * 8, row])))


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

    def test_the_state_of_a_rule_is_found_among_what_its_owner_adds(self):
        for heading, code, priority, kind, version, by, rest in (
                ("R2 · P3 · cancelled in version 2, replaced by R1", "R2", "", "cancelled", "2", (1,), "P3"),
                ("R2: Refund limit · P1 · cancelled (v2; replaced by R1)", "R2", "P1", "cancelled", "2", (1,), "Refund limit"),
                ("R2 · P1 · canceled in version 2; R1 replaces it", "R2", "P1", "cancelled", "2", (1,), "in version 2; R1 replaces it"),
                ("R2: Cancelled orders · P1 · decided", "R2", "P1", "decided", "", (), "Cancelled orders"),
                ("R2: Cancelled orders · decided", "R2", "", "decided", "", (), "Cancelled orders"),
                ("R2 · decided · P1 (was P0)", "R2", "P1", "decided", "", (), "(was P0)"),
                ("r2 · p1 · decided", "R2", "P1", "decided", "", (), ""),
                ("R2 · P1 · cancelled 2026-09-16, replaced by R1", "R2", "P1", "cancelled", "", (1,), "2026-09-16, replaced by R1"),
                ("R2 · P1 · cancelled in 2, replaced by R1", "R2", "P1", "cancelled", "", (1,), "in 2, replaced by R1"),
                ("R2 · P1 · cancelled in version 2 and version 3, by R1", "R2", "P1", "cancelled", "2", (1,), "in version 2 and version 3, by R1"),
                ("R2 · P1 · Cancelled · version 2 · replaced by R1", "R2", "P1", "cancelled", "2", (1,), ""),
                ("R2 · P1 · decided (Ana) · Refund limit", "R2", "P1", "decided", "", (), "(Ana) · Refund limit")):
            with self.subTest(heading):
                two = reader.read_prd(requirements(rule("R1") + "### %s\n\nIt closes.\n" % heading), "t").rules[1]
                self.assertEqual((code, priority, kind, version, by, rest),
                                 (two.code, two.priority, two.kind, two.cancelled_in, two.replaced_by, two.state_rest))
        for heading, rest in (("High · to decide (Ana answers)", "High"), ("P1 · to decide · (Ana)", ""), ("P1 · To decide · Ana answers · Refund limit", "Refund limit"),
                              ("P1 · to decide (Ana answers) · Refund limit", "Refund limit")):
            with self.subTest(heading):
                three = reader.read_prd(requirements("### R3 · %s\n\nIt closes.\n" % heading), "t").rules[0]
                self.assertEqual(("to-decide", "Ana", rest), (three.kind, three.who, three.state_rest))

    def test_the_codes_at_the_start_of_an_item_stay_with_it(self):
        prd = reader.read_prd(requirements(
            rule("R1") + rule("R2") + rule("R3"),
            before="## Goals\n\n- **G1 (R1, R2).** Members book.\n\n## Non-goals\n\n- R2: exports to a sheet.\n\n## User stories\n\n- **S1 (R1).** I book. Rules: R3.\n",
            after="## Success metrics\n\n- **G1 (R1).** Ten calls.\n\n## Open questions\n\n- **Q1 (R2).** Can a school book? Holds back: R3.\n- R1: at night too?\n"), "t")
        self.assertEqual([("G1", "(R1, R2) Members book."), ("R2", "exports to a sheet."), ("G1", "(R1) Ten calls.")],
                         [(item.code, " ".join(part for part in (item.head, item.body) if part)) for item in prd.goals + prd.non_goals + prd.metrics])
        self.assertEqual([("S1", (1, 3))], [(story.code, story.refs) for story in prd.stories])
        self.assertEqual([("Q1", "Can a school book?", (2, 3)), ("", "at night too?", (1,))], [(q.code, q.head, q.holds) for q in prd.questions])

    def test_who_answers_and_what_waits_are_read_wherever_the_question_says_them(self):
        for question, who, holds, nested in (
                ("- **Q1. Which paper?**\n  - Answers: Ana.\n  - Holds back: R1.\n  - It came from Luis.", "Ana", (1,), "- It came from Luis."),
                ("- **Q1. Which paper?** Answers: Ana; holds back: R2.", "Ana", (2,), ""),
                ("- **Q1. Which paper?** Holds back: R1, R2 · Answers: Ana, with her lawyer.", "Ana, with her lawyer", (1, 2), ""),
                ("- **Q1. Which pen?** Blocks R1 until R2 is settled. Answers: Luis.", "Luis", (1,), ""),
                ("- **Q1. Which pen?** It blocks the exceptions of R1 and R2. Answers: Luis.", "Luis", (1, 2), "")):
            with self.subTest(question):
                found, = reader.read_prd(requirements(rule("R1") + rule("R2"), after="## Open questions\n\n%s\n" % question), "t").questions
                self.assertEqual((who, holds, nested), (found.who, found.holds, found.nested))

    def test_a_term_keeps_a_name_that_looks_like_a_code(self):
        prd = reader.read_prd(requirements(rule("R1"), before="## Terms\n\n- **S3.** Where the files stay.\n- **R1 unit:** a box.\n").replace("## Terms", "Terms:"), "t")
        self.assertEqual([("", (), "S3.", "Where the files stay."), ("", (), "R1 unit:", "a box.")], [(term.code, term.refs, term.head, term.body) for term in prd.terms])

    def test_a_heading_without_text_names_nothing_and_drops_nothing(self):
        for heading in ("## ", "### ", "#### "):
            with self.subTest(heading):
                prd = reader.read_prd(requirements(rule("R1"), after="%s\n\nLoose text.\n" % heading), "t")
                self.assertEqual((["R1"], [], []), ([one.code for one in prd.rules], prd.unknown, prd.empty))
                self.assertIn("Loose text.", [block.text for block in prd.unplaced + prd.notes + prd.rules[0].body])
        self.assertEqual("doc", reader.read_prd("# \n\nLoose text.\n", "doc").title)

    def test_a_number_of_thousands_of_digits_is_no_code(self):
        long = "R" + "1" * 5000
        self.assertEqual(([1], None), (reader.cited("R1 and %s." % long, {1}), reader.known_codes("R1, " + long, {1})))
        prd = reader.read_prd(requirements(rule("R1", text="It cites %s." % long) + rule(long), after="## Open questions\n\n- **Q1 (%s).** Which? Holds back: %s.\n" % (long, long)), "t")
        self.assertEqual((["R1"], ()), ([one.code for one in prd.rules], prd.questions[0].holds))

    def test_an_item_without_text_is_no_data_and_no_loose_marker(self):
        prd = reader.read_prd(requirements(
            rule("R1", text="First:\n\n- one\n- \n- two") + "- \n\n", before="- Owner: Ana\n- \n\n## Goals\n\n- One goal.\n- \n",
            after="## Open questions\n\n1. Which?\n2. \n\n## Notes\n\n- One note.\n  - Its detail.\n  - \n- \n"), "t")
        self.assertEqual("First:\n\n- one\n- two", prd.rules[0].text)
        self.assertEqual((["One goal."], ["Which?"], []), ([item.body for item in prd.goals], [item.head for item in prd.questions], prd.notes))
        self.assertEqual("<ul>\n<li>One note.\n<ul>\n<li>Its detail.</li>\n<li></li>\n</ul>\n</li>\n<li></li>\n</ul>",
                         reader.markdown.convert(prd.unknown[0].text))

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
        for text, codes in (("Checks R1 and (R4 to R6); see R9.", [1, 4, 5, 6, 9]), ("It checks:\n\n- R1\n  - R5\n- R9 at night", [1, 5, 9]),
                            ("**Refused, as R1/R4.**", [1, 4]), ("R1. R4.", [1, 4]), ("_R1 or R4_", [1, 4]), ("From R6 to R4.", [4, 6])):
            with self.subTest(text):
                self.assertEqual(codes, reader.cited(text, {1, 4, 5, 6, 9, 12}))

    def test_a_section_with_nothing_under_it_is_named_and_not_kept(self):
        text = requirements(rule("R1"), before="## Goals\n\n", after="## Risks\n\n## Notes\n\nText.\n")
        prd = reader.read_prd(text, "t")
        self.assertEqual([(text.split("\n").index(line) + 1, line) for line in ("## Goals", "## Risks")], [(block.line, block.text) for block in prd.empty])
        self.assertEqual(["Notes"], [section.title for section in prd.unknown])

    def test_a_long_text_takes_time_in_proportion_to_its_length(self):
        in_a_heading = lambda text: reader.markdown.HEADING.match("# a%sb" % text)
        in_a_fence = lambda text: program.checks.CUTS.split(program.checks.LANGUAGE.sub(r"\1", "```\n%sb\n```" % text))
        in_a_table = lambda text: reader.markdown.TABLE_SEPARATOR.match(text + "b")
        for name, read, piece in (("spaces of a heading", in_a_heading, " "), ("blank lines of a fence", in_a_fence, "\n"), ("spaces of a table", in_a_table, " "),
                                  ("one word", lambda text: reader.sentences(text + "? Bb."), "a"),
                                  ("sentences", reader.sentences, "A. "), ("emphasis", reader.markdown.inline, "*a "), ("bold", reader.markdown.inline, "**a "),
                                  ("underscores", reader.markdown.inline, "_a "), ("brackets", reader.markdown.inline, "["), ("closed brackets", reader.markdown.inline, "[a]")):
            with self.subTest(name):
                start = time.process_time()
                read(piece * (80000 // len(piece)))
                self.assertLess(time.process_time() - start, 5)

    def test_quotes_deeper_than_the_page_print_as_text_of_the_last_one(self):
        markup = reader.markdown.convert("> " * 2000 + "deep\n")
        self.assertEqual(reader.markdown.DEEPEST, markup.count("<blockquote>"))
        self.assertRegex(markup, r"<p>deep</p>")


class Themes(unittest.TestCase):
    """The file that groups the rules."""

    def setUp(self):
        self.prd = reader.read_prd(requirements("".join(map(rule, ("R1", "R2", "R3"))) + rule("R4", "cancelled in version 2, replaced by R1")
                                                + rule("R6")), "t")

    def read(self, data):
        return reader.read_themes(data if isinstance(data, str) else json.dumps(data), "t.themes.json", self.prd.rules)

    def test_rules_follow_the_file_and_a_range_skips_the_cancelled(self):
        themes, loose, cancelled = self.read({"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R3-R6"}, {"name": "b", "rules": "R1"}]}]})
        self.assertEqual([], cancelled)
        self.assertEqual([("a", ["R3", "R6"]), ("b", ["R1"])],
                         [(section.name, [rule.code for rule in section.rules]) for section in themes[0].sections])
        self.assertEqual(["R2"], [rule.code for rule in loose])
        self.assertEqual([4], self.read({"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R1, R4"}]}]}).cancelled)

    def test_each_error_is_named(self):
        section = lambda rules, **more: {"themes": [{"name": "A", "sections": [dict({"name": "a", "rules": rules}, **more)]}]}
        for data, named in (
                (section("R1, R2-R3, R1"), "R1"), (section("R1-R3, R2"), "R2"), (section("R9"), "R9"), (section("R1 and more"), "more"),
                (section(["R1"]), "rules"), (section("R1", color="red"), "color"), ({"theme": []}, "theme"), ({"themes": {}}, "themes"),
                ({"themes": [{"name": "", "sections": []}]}, "name"), ({"themes": [{"name": "A", "sections": ["a"]}]}, "section 1: must be"),
                ([], "themes"), ("{", "JSON"), ({"themes": [{"name": "A\u0002", "sections": []}]}, r"themes, item 1, name: .*U\+0002"),
                (section("R1", **{"na\ud800me": "x"}), r"themes, item 1, sections, item 1: .*U\+D800"), ({"themes": [{"name": "A", "sections": ["\ud800"]}]}, r"sections, item 1: .*U\+D800"), ('{"themes": [], "themes": []}', "repeated")):
            with self.subTest(data=data), self.assertRaisesRegex(reader.InputError, named):
                self.read(data)


def tickets(*items):
    """A links file with only tickets. An item is its id, whether it is done, and its other keys."""
    return {"tickets": {"source": "Tracker", "read": "2026-01-02", "items": [dict({"id": name, "done": done}, **more) for name, done, more in items]}}


def designs(*items):
    return {"designs": {"source": "Drawings", "read": "2026-01-02",
                        "items": [{"id": name, "approved": approved, "rules": rules} for name, approved, rules in items]}}


class Links(unittest.TestCase):
    """The file of the tickets and designs that cite the rules, and what each area lacks."""

    def setUp(self):
        self.prd = linked.reader.read_prd(requirements(
            rule("R1") + rule("R2", priority="P2") + rule("R3", "to decide (Ana answers)") + rule("R4", "cancelled in version 2, replaced by R1")
            + rule("R5").replace("Verdict: new", "Verdict: contradicts; it does another") + rule("R6").replace("Verdict: new", "Verdict: not checked; later")
            + rule("R7").replace("- Verdict: new\n", "")), "t")
        self.themes, *_ = linked.reader.read_themes(json.dumps({"themes": [
            {"name": "A", "sections": [{"name": "a", "rules": "R1-R3"}]}, {"name": "B", "sections": [{"name": "b", "rules": "R5-R7"}]}]}), "t", self.prd.rules)

    def read(self, data, themes=True):
        return linked.read_links(data if isinstance(data, str) else json.dumps(data), "t.links.json", self.prd.rules, self.themes if themes else None)

    def rows(self, data, tested=(), themes=True):
        return linked.rows(self.themes, self.read(data, themes), set(tested), {3: ["Ana"]})

    def test_what_the_document_says_of_each_theme(self):
        one, two = self.rows({}, tested=(1, 5, 6))
        self.assertEqual(("A", 3, 1, ("Ana",), 3, 1, 0, 1), (one.name, one.rules, one.to_decide, one.who, one.compared, one.tested, one.contradicts, one.urgent))
        self.assertEqual(("B", 3, 0, (), 1, 2, 1, 1), (two.name, two.rules, two.to_decide, two.who, two.compared, two.tested, two.contradicts, two.urgent))

    def test_a_verdict_that_says_nobody_compared_is_not_counted_as_compared(self):
        for verdict, compared in (("*not checked*", 0), ("Not yet checked", 0), ("pending", 0), ("n/a", 0), ("—", 0), ("sin comparar", 0), ("pendiente de revisar", 0),
                                  ("not yet compared with the code", 0), ("pending: Luis does it", 0), ("pending orders are checked by the service", 1),
                                  ("unchecked boxes are saved as false", 1), ("not verified accounts cannot enter", 1),
                                  ("**new**", 1), ("exists since May", 1), ("the code confirms it", 1), ("blocked", 1)):
            with self.subTest(verdict):
                rules = linked.reader.read_prd(requirements(rule("R1").replace("Verdict: new", "Verdict: " + verdict)), "t").rules
                theme = linked.reader.Theme("A", [linked.reader.Section("a", rules)])
                self.assertEqual(compared, linked.rows([theme], linked.Links(None, None, []), set(), {})[0].compared)

    def test_a_source_that_was_not_read_is_no_zero(self):
        for data, screens, closed in (({}, None, None), (tickets(), None, 0), (designs(), 0, None)):
            with self.subTest(data=data):
                self.assertEqual([(screens, closed)] * 2, [(row.screens, row.closed) for row in self.rows(data)])

    def test_an_approved_screen_counts_and_another_does_not(self):
        self.assertEqual([2, 0], [row.screens for row in self.rows(designs(("one", True, "R1-R2"), ("two", True, "R2"), ("three", False, "R3, R5")))])

    def test_a_rule_with_a_closed_ticket_is_closed_and_one_only_in_open_ones_is_open(self):
        one, two = self.rows(tickets(("T-1", True, {"covers": "Covers: R1"}), ("T-2", False, {"covers": "**Cubre:** R1, R2"}), ("T-3", False, {"covers": "Covers: none"})))
        self.assertEqual(((1, 1, 0), (0, 0, 0)), ((one.closed, one.open, one.unknown), (two.closed, two.open, two.unknown)))

    def test_a_ticket_that_cites_no_rule_leaves_no_data_where_no_other_cites(self):
        said, silent = ("T-1", True, {"covers": "Covers: R5"}), lambda **more: ("T-2", True, more)
        for name, item, themes, unknown, note in (
                ("with its theme", silent(theme="B"), True, [0, 2], [("B", 1)]), ("without a theme", silent(), True, [3, 2], [("", 1)]),
                ("without a file of themes", silent(theme="B"), False, [3, 2], [("", 1)]),
                ("its line is prose", silent(covers="Covers: the whole flow", theme="B"), True, [0, 2], [("B", 1)])):
            with self.subTest(name):
                self.assertEqual(unknown, [row.unknown for row in self.rows(tickets(said, item), themes=themes)])
                self.assertEqual(note, self.read(tickets(said, item), themes).tickets.silent)

    def test_a_code_the_document_repeats_counts_the_same_in_every_column(self):
        rules = linked.reader.read_prd(requirements(rule("R1") + rule("R1") + rule("R2")), "t").rules
        themes = linked.reader.read_themes(json.dumps({"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R1-R2"}]}]}), "t", rules).themes
        links = linked.read_links(json.dumps(dict(tickets(("T-1", True, {"covers": "Covers: R1"})), **designs(("one", True, "R1")))), "t", rules, themes)
        row, = linked.rows(themes, links, {1}, {})
        self.assertEqual((3, 2, 2, 2, 1), (row.rules, row.screens, row.closed, row.tested, row.urgent))

    def test_a_ticket_reaches_the_two_themes_of_one_name(self):
        themes = [self.themes[0], self.themes[1]._replace(name="A")]
        links = linked.read_links(json.dumps(tickets(("T-1", True, {"theme": "A"}))), "t", self.prd.rules, themes)
        self.assertEqual([3, 3], [row.unknown for row in linked.rows(themes, links, set(), {})])

    def test_a_code_that_does_not_count_is_reported_with_where_it_stands(self):
        found = self.read(dict(tickets(("T-1", True, {"covers": "Covers: R1, R4, R99"}), ("T-2", True, {"covers": "Covers: R3-R5"}), ("T-3", True, {"covers": "Covers:\n- R2 and the rest"})),
                               **designs(("one", True, "R4"), ("two", False, "R98"))))
        self.assertEqual([("T-1", "R4 is cancelled"), ("T-1", "R99 is not in the document"), ("T-3", "part of its line is no code: “- R2 and the rest”"),
                          ("one", "R4 is cancelled"), ("two", "R98 is not in the document")], found.ignored)
        self.assertEqual(({1, 2, 3, 5}, set()), (found.tickets.closed, found.designs.shown))

    def test_each_error_of_shape_is_named(self):
        with_source = lambda **more: {"tickets": dict({"source": "Tracker", "read": "2026-01-02", "items": []}, **more)}
        for data, named in (
                ([], "the file: must be an object"), ({"ticket": {}}, '"ticket" is not a key'), ({"tickets": None}, "tickets: must be an object"),
                ("{", "JSON"), ('{"designs": {}, "designs": {}}', "repeated"), ("[" * 100000, "JSON"),
                (with_source(source=" "), "tickets: source must be"), (with_source(items={}), "tickets: items must be a list"),
                (with_source(read="2026-02-30"), "tickets: read must be a day such as"), (with_source(read="20260102"), "read must be a day"),
                (with_source(read=20260102), "read must be a day"), (with_source(url="x"), '"url" is not a key'),
                (with_source(items=["T-1"]), "tickets, item 1: must be an object"), (tickets(("T-1", "yes", {})), "tickets, item 1: done must be true or false"),
                (tickets((7, True, {})), "tickets, item 1: id must be"), (tickets(("T-1", True, {"covers": ""})), "item 1: covers must be"),
                (tickets(("T-1", True, {}), ("T-2", True, {"covers": "R1, R2"})), "item 2, “T-2”: covers must be the line"),
                (tickets(("T-1", True, {"theme": "C"})), "item 1, “T-1”: “C” is not a theme"),
                (tickets(("T-1", True, {"covers": "Covers: R" + "1" * 5000})), "item 1, “T-1”: .*code"),
                (designs(("one", 1, "R1")), "designs, item 1: approved must be"), (designs(("one", True, "R1 and more")), "item 1, “one”: rules holds .*more"),
                ({"tickets": {"source": "Tra\u0002cker", "read": "2026-01-02", "items": []}}, r"tickets, source: .*U\+0002"),
                (tickets(("T-1", True, {}), ("T\ud800", True, {})), r"tickets, items, item 2, id: .*U\+D800"),
                ({"designs": {"source": "D", "read": "2026-01-02", "items": [{"id": "one", "approved": True}]}}, "item 1: rules must be")):
            with self.subTest(data=str(data)[:90]), self.assertRaisesRegex(linked.reader.InputError, named):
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
        text, big = requirements(rule("R1")), self.new_folder() / "big.json"
        big.write_text(" " * program.links.SIZE_LIMIT + json.dumps(THEMES), encoding="utf-8")
        for name, args, content, themes, named in (
                ("a document of megabytes", (), text + "\n" * program.SIZE_LIMIT, None, "has more than 2000000 bytes"),
                ("themes of megabytes", ("--themes", big), text, None, "has more than 1000000 bytes"),
                ("themes", (), text, {"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R7"}]}]}, "R7"),
                ("themes file", ("--themes", "absent.json"), text, None, "absent.json"), ("brand", ("--brand", "absent"), text, None, "absent"),
                ("a file as destination", ("--out", self.new_folder() / "march.pdf"), text, None, "march.pdf is not a folder"),
                ("encoding", (), b"# \xff\xfe", None, "UTF-8")):
            with self.subTest(name):
                result = self.print_it(content, *args, folder=self.older(), themes=themes)
                self.assertEqual(2, result.returncode, result.stderr)
                self.assertIn(named, result.stderr)
                self.assertEqual({}, result.pages)
                self.assertEqual(b"older", (result.folder / "doc.pdf").read_bytes())

    def test_without_a_pdf_it_leaves_both_pages_and_names_the_older_pdfs(self):
        for name, code, browser, env in (("no browser", 3, self.top / "absent", {}), ("it fails", 4, None, {"FAKE_FAILS": "7"}),
                                         ("it writes nothing", 4, None, {"FAKE_FAILS": "0"})):
            with self.subTest(name):
                folder = self.older()
                (folder / "doc.html").write_bytes(b"of the user")
                result = self.print_it(requirements(rule("R1")), folder=folder, browser=browser, **env)
                self.assertEqual(code, result.returncode, result.stderr)
                self.assertIn("From an earlier run", result.stderr)
                self.assertEqual("", result.stdout)
                self.assertEqual((b"older", b"of the user"), tuple((folder / name).read_bytes() for name in ("doc.pdf", "doc.html")))
                for page in ("doc.print.html", "doc-annexes.print.html"):
                    self.assertIn("It does one thing." if page == "doc.print.html" else "Ana", (result.folder / page).read_text(encoding="utf-8"))
                    self.assertIn(str(folder / page), result.stderr)
                self.assertIn("print it to PDF", result.stderr)

    def test_the_browser_runs_without_a_window_and_with_a_profile_of_its_own(self):
        log = self.new_folder() / "runs"
        recorded = self.browser_script("logged-browser", textwrap.dedent("""\
            #!/usr/bin/env python3
            import json, os, sys
            profile = [a.split("=", 1)[1] for a in sys.argv if a.startswith("--user-data-dir=")]
            with open(os.environ["RUNS"], "a") as log:
                log.write(json.dumps([sys.argv[1:], profile, [os.listdir(one) for one in profile]]) + "\\n")
            os.execv(os.environ["FAKE"], [os.environ["FAKE"], *sys.argv[1:]])
            """))
        before = set(self.temporary.iterdir())
        result = self.print_it(requirements(rule("R1")), browser=recorded, RUNS=str(log), FAKE=str(self.fake))
        self.assertEqual(0, result.returncode, result.stderr)
        runs = [json.loads(line) for line in log.read_text().splitlines()]
        self.assertGreater(len(runs), 3)
        for args, profile, held in runs:
            self.assertIn("--headless", args)
            self.assertEqual([[]], held, "the profile is new")
            self.assertIn(self.temporary, Path(profile[0]).resolve().parents)
            self.assertTrue(args[-1].startswith("file://"))
        self.assertEqual(before, set(self.temporary.iterdir()), "a delivered run leaves a temporary file")

    def test_the_browser_may_be_a_command_on_the_path(self):
        result = self.print_it(requirements(rule("R1")), browser=self.fake.name, PATH=str(self.top) + os.pathsep + os.environ["PATH"])
        self.assertEqual(0, result.returncode, result.stderr)

    def test_out_names_the_folder_of_both_pdfs(self):
        there = self.new_folder()
        for name, out in (("one that exists", there), ("a new one", there / "shared/march")):
            with self.subTest(name):
                result = self.print_it(requirements(rule("R1")), "--out", out)
                self.assertEqual(0, result.returncode, result.stderr)
                self.assertEqual(["doc-annexes.pdf", "doc.pdf"], self.pdfs(out))
                self.assertEqual([], self.pdfs(result.folder))
                self.assertIn(str(out / "doc.pdf"), result.stdout)

    @unittest.skipIf(os.name == "nt" or os.geteuid() == 0, "this user writes in any folder")
    def test_a_folder_that_cannot_be_written_is_reported_without_a_traceback(self):
        for name, browser in (("no browser", self.top / "absent"), ("printed", None)):
            with self.subTest(name):
                folder = self.new_folder()
                (folder / "doc.md").write_text("")
                self.addCleanup(folder.chmod, 0o700)
                folder.chmod(0o500)
                result = self.print_it(requirements(rule("R1")), folder=folder, browser=browser)
                self.assertEqual(4, result.returncode, result.stderr)
                self.assertRegex(result.stderr, r"\Aprint_prd: cannot write .*doc")
                self.assertNotIn("Traceback", result.stderr)

    def test_a_success_names_the_pages_an_earlier_run_left(self):
        text, folder = requirements(rule("R1")), self.new_folder()
        self.assertEqual(3, self.print_it(text, folder=folder, browser=self.top / "absent").returncode)
        said = self.print_it(text, folder=folder).stdout
        self.assertIn("still there from an earlier run: %s and %s" % (folder / "doc.print.html", folder / "doc-annexes.print.html"), said)
        self.assertNotIn("earlier run", self.print_it(text).stdout)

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

    def test_a_run_stopped_between_the_two_pdfs_keeps_the_older_ones(self):
        made, folder = self.new_folder(), self.older()
        for name in ("doc.pdf", "doc-annexes.pdf"):
            (made / name).write_bytes(b"new")

        def pairs():
            yield made / "doc.pdf", folder / "doc.pdf"
            raise SystemExit(143)

        with self.assertRaises(SystemExit):
            program.deliver_all(pairs())
        self.assertEqual([b"older", b"older"], [(folder / name).read_bytes() for name in ("doc.pdf", "doc-annexes.pdf")])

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

    def test_a_part_that_no_spacing_helps_is_delivered_with_the_normal_one(self):
        result = self.print_it(EXAMPLE.read_text(encoding="utf-8"), themes=THEMES, FAKE_STUCK="theme-1")
        self.assertEqual((0, ""), (result.returncode, result.stderr))
        self.assertNotIn("tighter spacing", result.stdout)
        self.assertNotIn(" tight-", result.pages["main"].split("<body", 1)[1])
        pdf = program.engine.read_pdf(result.folder / "doc.pdf")
        self.assertEqual([str(pdf.targets["theme-2"][0])], re.findall(r'<a href="#theme-2">.*?<span>(\d+)</span></a>', result.pages["main"]))

    def test_a_private_text_stops_the_run_without_a_browser_and_is_never_repeated(self):
        profile = self.top / "config/hive/brands/example/brand.json"
        profile.parent.mkdir(parents=True)
        profile.write_text(json.dumps({"name": "Example Company", "colors": {"deep": "#1f2a37"}, "privateTerms": ["Acme Labs"]}), encoding="utf-8")
        named = {"themes": [{"name": "Acme Labs", "sections": [{"name": "a", "rules": "R1"}]}]}
        plain, forbid = requirements(rule("R1")), ("--forbid", "other", "acme labs")
        for name, text, themes, args, said in (
                ("a rule", requirements(rule("R1", text="It calls  Ac**me**\nLabs every day.")), None, forbid, "line 8, R1: --forbid, item 2"),
                ("the title", plain.replace("# T", "# Acme Labs"), None, forbid, "line 1, “[private]”: --forbid, item 2"),
                ("a title with a loose mark", plain.replace("# T", "# Orders of Ac**me Labs"), None, forbid, "line 1, “Orders of [private]”: --forbid, item 2"),
                ("a heading with marks", plain + "## Orders of Ac**me** Labs\n\nText.\n", None, forbid, "“Orders of [private]”: --forbid, item 2"),
                ("an address", requirements(rule("R1", text="[Site](https://acme-labs.example)")), None, forbid, "line 8, R1: --forbid, item 2"),
                ("the themes file", plain, named, forbid, "the themes file, theme 1: --forbid, item 2"),
                ("a term of the brand", plain, named, ("--brand", "example"), "the themes file, theme 1: privateTerms, item 1"),
                ("a path", requirements(rule("R1", text="See `/Users/me/notes.md`.")), None, (), "line 8, R1: “/Users/me/notes.md"),
                ("a text written backwards", requirements(rule("R1", text="It calls \u202esbal emca.")), None, (), "line 8, R1: U+202E RIGHT-TO-LEFT OVERRIDE")):
            with self.subTest(name):
                result = self.print_it(text, *args, browser=self.top / "absent", themes=themes)
                self.assertEqual(5, result.returncode, result.stderr)
                self.assertIn(said, result.stderr)
                self.assertIn("1 finding in 1 check", result.stderr)
                self.assertNotRegex((result.stderr + result.stdout).lower(), "acme|labs")
                self.assertEqual([], [path.name for path in result.folder.iterdir() if path.name not in ("doc.md", "doc.themes.json")])
        data, folder, cut = json.loads(profile.read_text(encoding="utf-8")), self.new_folder(), "x" * 52 + " Acme Labs"  # a message cuts a text at 60 characters
        (folder / "links.json").write_text(json.dumps(designs((cut, True, cut))), encoding="utf-8")
        (folder / "repeated.json").write_text('{"Acme Ñandú": 1, "Acme Ñandú": 2}', encoding="utf-8")
        for name, change, themes, args in (
                ("the themes file", {}, {"themes": [{"name": "Acme Labs", "sections": [{"name": "a", "rules": "R7"}]}]}, forbid),
                ("a text of the themes file that a message cuts", {}, {"themes": [{"name": "A", "sections": [{"name": "a", "rules": cut}]}]}, forbid),
                ("a text of the links file that a message cuts", {}, None, forbid + ("--links", folder / "links.json")),
                ("a repeated key", {}, None, ("--forbid", "acme ñandú", "--themes", folder / "repeated.json")),
                ("a profile with its terms", {"logos": {"onDark": "acme-labs.png"}}, None, ("--brand", "example")),
                ("a profile whose terms cannot be read", {"logos": {"onDark": "acme-labs.png"}, "privateTerms": "Acme Labs"}, None, ("--brand", "example"))):
            with self.subTest(name):
                profile.write_text(json.dumps(dict(data, **change)), encoding="utf-8")
                refused = self.print_it(plain, *args, themes=themes)
                self.assertEqual(2, refused.returncode)
                self.assertNotRegex(refused.stderr.lower(), "acme|labs")

    def test_a_private_term_in_the_name_of_a_folder_never_comes_out(self):
        text = requirements(rule("R1"))
        for name, code, said, args, env in (
                ("delivered", 0, "doc.pdf · ", (), {}), ("no browser", 3, "doc.print.html and doc-annexes.print.html", (), {"browser": self.top / "absent"}),
                ("a failed check", 5, "nothing was delivered", (), {"FAKE_FONT": "Arial"}), ("an absent file", 2, "cannot read ", ("--links", "links.json"), {})):
            with self.subTest(name):
                folder = self.new_folder() / "acme-labs"
                folder.mkdir()
                result = self.print_it(text, "--forbid", "acme labs", *[folder / one if one == "links.json" else one for one in args], folder=folder, **env)
                self.assertEqual(code, result.returncode, result.stderr)
                self.assertIn(said, result.stdout + result.stderr)
                self.assertNotIn("acme", (result.stdout + result.stderr).lower())

    def test_what_the_checks_find_is_not_delivered(self):
        measured = {"check": "type size", "allowed": "8 pt or more", "found": "7 pt", "text": "Small", "line": 7, "tag": "p", "classes": "note"}
        for name, env, said in (("the measured page", {"FAKE_MEASURE": json.dumps({"findings": [measured]})}, 'line 7, <p class="note">: 7 pt, “Small”'),
                                ("a repeated bookmark", {"FAKE_REPEATS": "Booking a room"}, "“Booking a room”, one more than the headings"),
                                ("another typeface", {"FAKE_FONT": "Arial"}, "the PDF: Arial"),
                                ("chapters without a top margin", {"FAKE_VERSION": "129"}, "browser, allowed: version 130 or later")):
            with self.subTest(name):
                result = self.print_it(EXAMPLE.read_text(encoding="utf-8"), folder=self.older(), themes=THEMES, **env)
                self.assertEqual(5, result.returncode, result.stderr)
                self.assertRegex(result.stderr, r"nothing was delivered: \d findings? in 1 check\.")
                self.assertIn(said, result.stderr)
                self.assertEqual([b"older"] * 2, [(result.folder / pdf).read_bytes() for pdf in ("doc.pdf", "doc-annexes.pdf")])
                for rejected in re.search("The rejected PDFs are (.*) and (.*)", result.stderr).groups():
                    self.assertTrue(Path(rejected).read_bytes().startswith(b"%PDF"), rejected)

    def test_a_browser_that_prints_no_footer_is_a_warning(self):
        for version, warned in (("130", True), ("131", False)):
            with self.subTest(version):
                result = self.print_it(requirements(rule("R1")), FAKE_VERSION=version)
                self.assertEqual((0, ""), (result.returncode, result.stderr))
                self.assertEqual("this browser is version 130 and prints no footer" in result.stdout, warned)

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
        for said in ("5 findings in 4 checks. It was printed as it is.", "line 8, R1: 90 words", "line 15, R2: “[Name]”", "line 22, R3: “\U0001F984” U+1F984", "the PDF: Arial"):
            self.assertIn(said, result.stdout)

    def test_a_list_of_codes_the_program_writes_is_no_text_of_the_owner(self):
        rules = "".join(rule("R%d" % number, priority="P0" if number % 2 else "P2") for number in range(1, 201))
        links = self.new_folder() / "links.json"
        links.write_text(json.dumps(tickets(("T-1", True, {"covers": "Covers: " + ", ".join("R%d" % number for number in range(2, 201, 2))}))), encoding="utf-8")
        result = self.print_it(requirements(rules), "--links", links)
        self.assertEqual((0, ""), (result.returncode, result.stderr))
        annexes = re.sub("<[^>]*>", "", result.pages["annexes"])
        self.assertIn("of 200R1, R3, R5", annexes)
        self.assertIn("Of these, P0 or P1: R1, R3, R5", annexes)
        self.assertNotIn("for the owner", result.stdout)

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
        cell = '| Name | Page |\n| --- | --- |\n| One | <iframe src="https://example.com"></iframe> [disk](ftp://example.com/a) |'
        data = "".join("- %s: 2 <img src=x onerror=alert(4)>\n" % name for name in ("Version", "State", "Date", "Owner", "Issuer"))
        result = self.print_it(requirements(rule("R1", text=hostile) + rule("R2", text=cell), before="%s\n## Problem\n\n%s\n" % (data, hostile),
                                            after="## Notes %s\n\n%s\n" % (hostile, hostile)).replace("# T", "# T " + hostile, 1))
        shown = self.shown(result)
        self.assertIn("<script>alert(1)</script>", shown["main"])
        self.assertIn("Owner: 2 <img src=x onerror=alert(4)>", shown["main"])
        self.assertIn("bad ( javascript:alert(3) ) file ( ../other.md ) site", shown["main"])
        self.assertIn('<iframe src="https://example.com"></iframe> disk ( ftp://example.com/a )', shown["main"])
        for page in (result.pages["main"], result.pages["annexes"]):
            self.assertEqual(["default-src 'none'; style-src 'unsafe-inline'; font-src data:; img-src data:"],
                             re.findall('<meta http-equiv="Content-Security-Policy" content="([^"]*)">', page))
            self.assertNotRegex(page, r"<script|<iframe|<img src=x|href=\"(?!#|https://example\.com/2026-01-02/a)")
        self.assertIn('href="https://example.com/2026-01-02/a"', result.pages["main"])

    def test_every_word_of_the_document_is_in_one_of_the_two_pages(self):
        result = self.print_it(SAMPLE)
        text = " ".join(self.shown(result)[name] for name in ("main", "annexes")).lower()
        address = "https://example.com/policy"
        self.assertIn('<a href="%s">the policy</a>' % address, result.pages["main"])
        self.assertEqual([], [word for word in sorted(set(re.findall(r"[a-z0-9$]{2,}", SAMPLE.replace(address, "").lower()))) if word not in text])

    def test_a_link_the_pdf_cannot_open_prints_its_address(self):
        source = "[minutes](notes/2026-03-01.md), [notes.md](notes.md), [R2](#r2) and [the law](https://example.com/law)"
        result = self.print_it(requirements(rule("R1").replace("Ana, 2026-01-02", source) + rule("R2")))
        self.assertIn('minutes (<code>notes/2026-03-01.md</code>), notes.md, R2 and <a href="https://example.com/law">the law</a>', result.pages["annexes"])
        self.assertNotIn("without a place in the format", result.stdout)

    def test_an_address_of_the_web_has_a_place_on_paper(self):
        source = "[the law](https://example.com/law)"
        pages = self.print_it(requirements(rule("R1").replace("Ana, 2026-01-02", source) + rule("R2")).replace("Verdict: new", "Verdict: not checked")).pages
        self.assertRegex(pages["annexes"], r"R1</span></td><td><a href=\"https://example\.com/law\">the law</a></td>")
        self.assertNotRegex(pages["annexes"], r'<span class="code">R2</span>')

    def test_a_rule_outside_the_requirements_is_named(self):
        result = self.print_it(requirements(rule("R1"), after="## Billing requirements\n\n" + rule("R3") + "## Technical review\n\n### R1 · contradicts\n\nIn `pay.go`.\n"))
        self.assertIn("1 rule: 1 live", result.stdout)
        self.assertRegex(result.stdout, r"outside the requirements.*: R3\n")
        self.assertIn("It does one thing.", self.shown(result)["annexes"].split("Billing requirements")[-1])

    def test_a_byte_order_mark_does_not_hide_the_title(self):
        result = self.print_it(b"\xef\xbb\xbf" + requirements(rule("R1")).replace("# T", "# Returns", 1).encode("utf-8"))
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn("<title>Returns", result.pages["main"])

    def test_text_without_a_place_goes_to_the_last_annex_and_is_named(self):
        text = requirements(rule("R1"), before="## Non-goals\n\nA loose paragraph.\n\n- One thing.\n", after="## Risks\n\nIt may rain.\n")
        result = self.print_it(text)
        annexes = self.shown(result)["annexes"]
        self.assertIn("It may rain.", annexes)
        self.assertIn("A loose paragraph.", annexes.split("Risks")[-1])
        self.assertRegex(result.stdout, r"line [0-9]+: .*A loose paragraph")

    def test_a_text_the_layout_drops_is_noticed(self):
        prd = reader.read_prd(EXAMPLE.read_text(encoding="utf-8"), "prd")
        themes, loose, _ = reader.read_themes(json.dumps(THEMES), "t", prd.rules)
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

    def test_what_changed_is_that_of_the_latest_version_however_the_document_names_it(self):
        for first, last, said in (("Version 1 · 2026-01-02", "Version 2 · 2026-02-01", "What changed in version 2"), ("1 · 2026-01-02", "2 · 2026-02-01", "What changed in version 2"),
                                  ("9. 2026-01-02", "10. 2026-02-01", "What changed in version 10"), ("2026-01-02", "2026-02-01", "What changed in the latest version")):
            for order in ((first, last), (last, first)):
                with self.subTest(order):
                    history = "".join("- **%s · draft**\n  - Added: %s.\n" % (title, "the door" if title == last else "the bell") for title in order)
                    changes = self.shown(self.print_it(requirements(rule("R1"), after="## Version history\n\n" + history)))["main"].split(said + " ")[1]
                    self.assertTrue(changes.strip().startswith("Added: the door."), changes[:80])

    def test_what_changed_keeps_the_level_of_its_bullets(self):
        text = requirements(rule("R1"), after="## Version history\n\n- **v2 · 2026-02-01 · draft**\n  - Added: R1.\n    - the second screen\n      - its title\n    - the third\n"
                                              "  - Moved.\n    - %s\n- **v1 · 2026-01-02 · draft**\n  - Added: R1.\n" % ("long " * 60))
        changes = self.print_it(text).pages["main"].split('id="changes"')[1].split('<p class="note">')[0].split("</h2>")[1]
        self.assertEqual("<ul><li><b>Added:</b> R1.<ul><li>the second screen<ul><li>its title</li></ul></li><li>the third</li></ul></li><li>Moved.</li></ul>",
                         re.sub(r"</?a[^>]*>|\n", "", changes))

    def test_a_block_of_code_with_a_language_prints_once(self):
        text = requirements(rule("R1", text='It answers:\n\n```json\n{"zebra": 1}\n```\n\n- One:\n\n  ```sh\n  giraffe\n  ```'))
        result = self.print_it(text)
        shown = self.shown(result)
        self.assertEqual([1, 1], [(shown["main"] + shown["annexes"]).count(word) for word in ("zebra", "giraffe")])
        self.assertNotIn("without a place", result.stdout)

    def test_a_section_with_nothing_under_it_takes_no_page(self):
        result = self.print_it(requirements(rule("R1"), after="## Risks\n\n"))
        self.assertNotIn("Risks", self.shown(result)["annexes"] + self.shown(result)["main"])
        self.assertIn("nothing under them: line 14 “Risks”", result.stdout)
        shown = self.shown(self.print_it("# Only a title\n"))
        self.assertNotRegex(shown["main"], "The rest of the document|Contents")

    def test_a_cancelled_code_named_in_a_theme_is_said(self):
        text = requirements(rule("R1") + rule("R2", "cancelled in version 2, replaced by R1") + rule("R3"))
        said = lambda rules: self.print_it(text, themes={"themes": [{"name": "A", "sections": [{"name": "a", "rules": rules}]}]}).stdout
        self.assertIn("cancelled rules that the themes name, only in the annexes: R2", said("R1, R2, R3"))
        self.assertNotIn("themes name", said("R1-R3"))

    def test_the_footer_takes_one_line_and_keeps_its_version(self):
        widths = program.layouts.letters
        for title, themes in (("W" * 55, "A"), ("The requirements of the booking of rooms, tables and lockers", "A theme with a name so long that it needs more than one line of its band"),
                              ("i" * 90, "A"), ("Room Booking", "A")):
            for paper, page in (("letter", 215.9), ("a4", 210)):
                with self.subTest(title=title, paper=paper):
                    main = self.print_it(requirements(rule("R1"), before="- **Version:** 3\n").replace("# T", "# " + title, 1), "--paper", paper,
                                         themes={"themes": [{"name": themes, "sections": [{"name": "a", "rules": "R1"}]}]}).pages["main"]
                    footer = re.search(r'@bottom-left\{ content:"([^"]*)"', main).group(1)
                    names = re.findall(r'@bottom-center\{ content:"([^"]*)"', main)
                    left, center = widths.width(footer, 500, 8), max(widths.width(name, 600, 8) for name in names)
                    self.assertLess(center / 2 + left + 17, page / 2)
                    self.assertTrue(footer.endswith(" · Version 3"), footer)
                    self.assertEqual(title[0] in "WT", "…" in footer)  # the narrow letters fit whole

    def test_two_numbered_lists_make_no_table_of_goals_and_measures(self):
        page = lambda goals, metrics: self.print_it(requirements(rule("R1"), before="## Goals\n\n%s\n" % goals, after="## Success metrics\n\n%s\n" % metrics)).pages["main"]
        self.assertNotIn('<table class="goals', page("1. Sell more.\n2. Fewer calls.", "1. Calls: 10.\n2. Sales: 50."))
        for goals, metrics in (("- **G1.** Sell more.", "- **G1.** Sales: 50."), ("1. Sell more.", "| Goal | Measure |\n| --- | --- |\n| 1 | Sales: 50 |")):
            self.assertIn('<table class="goals', page(goals, metrics))

    def test_a_cancelled_rule_keeps_its_priority(self):
        pages = self.print_it(requirements(rule("R1") + rule("R2", "cancelled in version 2, replaced by R1", priority="P0"))).pages
        self.assertRegex(pages["annexes"], r'<span class="code">R2</span><span class="priority">P0</span>')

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


class Crossing(Program):
    """The page of what each area lacks, and the annex with the codes behind its figures."""

    def run_it(self, text, links, *args, **more):
        folder = self.new_folder()
        (folder / "links.json").write_text(links if isinstance(links, str) else json.dumps(links), encoding="utf-8")
        return self.print_it(text, "--links", folder / "links.json", *args, **more)

    def page(self, result):
        self.assertEqual((0, ""), (result.returncode, result.stderr))
        return re.search(r'(?s)<section id="crossing".*?</section>', result.pages["main"]).group()

    def cells(self, markup, name):
        """The text of each element of a class, without its marks."""
        found = re.findall(r'<(\w+) class="%s">(.*?)</\1>' % name, markup)
        return [" ".join(html.unescape(re.sub("<[^>]*>", " ", text)).replace("\u00a0", " ").split()) for _, text in found]

    def table(self, markup):
        """The text of each row by theme."""
        body = markup.split("<tbody>")[1].split("</tbody>")[0]
        return [[" ".join(html.unescape(re.sub("<[^>]*>", " ", cell)).split()) for cell in re.findall("(?s)<td[^>]*>(.*?)</td>", row)]
                for row in body.split("</tr>")[:-1]]

    def notes(self, page):
        return [" ".join(re.sub("<[^>]*>", "", note).split()) for note in re.findall("<div><b>.*?</div>", page.split('class="crossing-notes"')[1])]

    def lists(self, result):
        """The lists of the annex, each as its name, its count, what stands beside them, its note, and a row per theme."""
        text = lambda markup: " ".join(html.unescape(re.sub("<[^>]*>", " ", markup)).split())
        annex = re.search(r'(?s)<section id="annex-a".*?</section>', result.pages["annexes"]).group()
        found = []
        for one in annex.split('<div class="section-head">')[1:]:
            name, count, side = re.match('<h2>(.*?) <span class="count">(.*?)</span></h2>(.*?)</div>', one).groups()
            note = re.search('<p class="note">(.*?)</p>', one)
            found.append((text(name), count, text(side), re.sub("<[^>]*>", "", note.group(1)) if note else "", self.table(one) if "<tbody>" in one else []))
        return found

    def test_the_example_with_its_links(self):
        text = EXAMPLE.read_text(encoding="utf-8")
        result = self.run_it(text, LINKS, themes=THEMES)
        page = self.page(result)
        self.assertEqual(["3", "16", "5", "5", "4"], self.cells(page, "area-figure"))
        self.assertEqual(["rules to decide", "rules without an approved screen", "rules not compared with the code", "rules without a ticket; another 6 n/d", "rules without a written test"],
                         self.cells(page, "area-lacks"))
        lines = self.cells(page, "area-line")
        self.assertEqual(["Read from This document", "Read from Design file, Oct 2, 2026", "Read from This document", "Read from Tracker, Oct 2, 2026", "Read from This document"], lines[:5])
        self.assertEqual(["Reads To decide, p. 1", "Reads Stories, p. 2; themes, p. 4 to 6", "Reads Themes, p. 4 to 6; annex C", "Reads Themes, p. 4 to 6", "Reads Criteria, p. 7"], lines[5:10])
        self.assertEqual([["Booking a room", "8", "1", "Ana", "7", "", "7", "", "7", "", "7"], ["At the door", "9", "1", "Luis", "0", "", "7", "", "5", "", "8"],
                          ["Notices and reports", "6", "1", "Ana", "0", "", "4", "", "n/d", "", "4"]], self.table(page))
        self.assertIn('<i class="covered" style="flex-grow:4"></i><i class="open" style="flex-grow:3"></i><i class="missing" style="flex-grow:1"></i>', page)
        self.assertEqual(["cover", "opening", "crossing", "theme-1"], re.findall('<section id="([^"]+)"', result.pages["main"])[:4])
        self.assertRegex(result.pages["main"], '<a href="#crossing"><span>What each area lacks</span><span>3</span></a>')
        self.assertIn("What each area lacks", program.engine.read_pdf(result.folder / "doc.pdf").outline)
        self.assertIn("The codes of the missing ones are in annex\u00a0A.", page)

    def test_the_annex_has_the_codes_behind_each_figure(self):
        result = self.run_it(EXAMPLE.read_text(encoding="utf-8"), LINKS, themes=THEMES)
        self.assertRegex(result.pages["annexes"], '<section id="annex-a"[^>]*>.*Annex A. Pending rules by area')
        booking, door, notices = ("1", "Booking a room"), ("2", "At the door"), ("3", "Notices and reports")
        row = lambda theme, count, rules, codes: [*theme, str(count), "of %d" % rules, codes]
        tracker = "Tracker, Oct 2, 2026"
        self.assertEqual([
            ("Product: rules to decide", "3", "", "", [row(booking, 1, 8, "R9"), row(door, 1, 9, "R18"), row(notices, 1, 6, "R22")]),
            ("Design: rules without an approved screen", "16", "Design file, Oct 2, 2026", "",
             [row(booking, 1, 8, "R9"), row(door, 9, 9, "R10 to R18"), row(notices, 6, 6, "R19 to R24")]),
            ("Architecture: rules not compared with the code", "5", "", "",
             [row(booking, 1, 8, "R9"), row(door, 2, 9, "R14, R18"), row(notices, 2, 6, "R21, R22")]),
            ("Architecture: rules that contradict the code", "2", "", "", [row(booking, 1, 8, "R4"), row(door, 1, 9, "R17")]),
            ("Development: rules without a ticket", "5", tracker, "", [row(booking, 1, 8, "R9"), row(door, 4, 9, "R14, R15, R17, R18")]),
            ("Development: rules with no data", "6", tracker, "Some tickets cite no rule, and they may hold these.", [row(notices, 6, 6, "R19 to R24")]),
            ("Testing: rules without a written test", "4", "", "", [row(booking, 1, 8, "R9"), row(door, 1, 9, "R18"), row(notices, 2, 6, "R23, R24")]),
        ], self.lists(result))
        self.assertIn("R10\u00a0to\u00a0R18", result.pages["annexes"])  # a range stays on one line

    def test_the_stories_say_their_last_page_too(self):
        page = self.page(self.run_it(EXAMPLE.read_text(encoding="utf-8"), LINKS, themes=THEMES, FAKE_LATER="end-stories"))
        self.assertIn("Reads Stories, p. 2 to 3; themes, p. 4 to 6", self.cells(page, "area-line"))

    def test_links_of_a_document_without_live_rules_say_why_there_is_no_page(self):
        result = self.run_it(requirements(rule("R1", "cancelled in version 2")), tickets())
        self.assertEqual((0, ""), (result.returncode, result.stderr))
        self.assertNotIn('id="crossing"', result.pages["main"])
        self.assertNotIn("Pending rules by area", result.pages["annexes"])
        self.assertIn("the links add no page: the document has no live rule", result.stdout)

    def test_without_links_nothing_of_the_page_prints(self):
        pages = self.print_it(EXAMPLE.read_text(encoding="utf-8"), themes=THEMES).pages
        self.assertNotRegex(pages["main"].split("<body", 1)[1], "crossing|What each area lacks|n/d")
        self.assertNotIn("Pending rules by area", pages["annexes"])

    def test_the_band_is_written_row_by_row(self):
        page = self.page(self.run_it(EXAMPLE.read_text(encoding="utf-8"), LINKS, themes=THEMES))
        band = page.split('<div class="areas">')[1].split("</header>")[0]
        self.assertEqual([name for name in ("name", "figure", "lacks", "line", "line", "line") for _ in range(5)], re.findall('class="area-([a-z]+)"', band))

    def test_no_data_is_no_zero(self):
        text = requirements(rule("R1") + rule("R2"))
        design, development, unread = "Design: rules without an approved screen", "Development: rules without a ticket", ("n/d", "No source was read.", "")
        for name, links, figures, row, listed in (
                ("no source", {}, ["0", "n/d", "0", "n/d", "2"], ["n/d", "", "2", "", "n/d", "", "0"], {design: unread, development: unread}),
                ("no designs", tickets(("T-1", True, {"covers": "Covers: R1"})), ["0", "n/d", "0", "1", "2"], ["n/d", "", "2", "", "1", "", "0"],
                 {design: unread, development: ("1", "", "R2")}),
                ("no tickets", designs(("one", True, "R1")), ["0", "1", "0", "n/d", "2"], ["1", "", "2", "", "n/d", "", "0"],
                 {design: ("1", "", "R2"), development: unread}),
                ("a source with nothing in it", dict(tickets(), **designs()), ["0", "2", "0", "2", "2"], ["0", "", "2", "", "0", "", "0"],
                 {design: ("2", "", "R1, R2"), development: ("2", "", "R1, R2")}),
                ("all of its tickets cite no rule", tickets(("T-1", True, {})), ["0", "n/d", "0", "n/d", "2"], ["n/d", "", "2", "", "n/d", "", "0"],
                 {design: unread, "Development: rules with no data": ("2", "Some tickets cite no rule, and they may hold these.", "R1, R2")})):
            with self.subTest(name):
                result = self.run_it(text, links)
                page = self.page(result)
                self.assertEqual(figures, self.cells(page, "area-figure"))
                self.assertEqual(row, self.table(page)[0][4:])
                self.assertNotIn("another", page)
                always = {"Product: rules to decide": ("0", "None.", ""), "Architecture: rules not compared with the code": ("0", "None.", ""),
                          "Testing: rules without a written test": ("2", "Of these, P0 or P1: R1, R2.", "R1, R2")}
                self.assertEqual(dict(always, **listed), {name: (count, note, "; ".join(codes for *_, codes in rows)) for name, count, _, note, rows in self.lists(result)})

    def test_a_theme_partly_without_data_shows_both_counts(self):
        page = self.page(self.run_it(requirements(rule("R1") + rule("R2") + rule("R3")), tickets(("T-1", True, {"covers": "Covers: R1"}), ("T-2", True, {}))))
        self.assertEqual("1 2 n/d", self.table(page)[0][8])
        self.assertIn('<i class="covered" style="flex-grow:1"></i><i class="unknown" style="flex-grow:2"></i>', page)

    def test_each_note_comes_from_the_data_and_only_when_it_has_any(self):
        covered = requirements(rule("R1"), after="## Acceptance criteria\n\n- **C1.** It checks R1.\n")
        self.assertNotIn("crossing-notes", self.page(self.run_it(covered, {})))
        text = requirements(rule("R1", priority="P0").replace("Verdict: new", "Verdict: contradicts; it does another") + rule("R2", priority="P2")
                            + rule("R3").replace("Verdict: new", "Verdict: contradicts") + rule("R4", priority="P2").replace("Verdict: new", "Verdict: contradicts"))
        result = self.run_it(text, tickets(("T-1", True, {"theme": "A"}), ("T-2", False, {"theme": "A"}), ("T-3", True, {"covers": "Covers: R2"})),
                             themes={"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R1-R2"}]}, {"name": "B", "sections": [{"name": "b", "rules": "R3-R4"}]}]})
        self.assertEqual(["2 tickets cite no rule: A.", "3 rules contradict the code: 1 in A; 2 in B.", "2 rules P0 or P1 have no test: 1 in A; 1 in B."],
                         self.notes(self.page(result)))
        self.assertEqual("Of these, P0 or P1: R1, R3.", self.lists(result)[-1][3])

    def test_a_note_says_how_many_tickets_name_no_theme(self):
        text, themes = requirements(rule("R1", priority="P2")), {"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R1"}]}]}
        for name, items, said in (("only them", ({},), "1 ticket cites no rule: no theme named."), ("beside others", ({}, {"theme": "A"}), "2 tickets cite no rule: 1 with no theme named; 1 in A.")):
            with self.subTest(name):
                self.assertEqual([said], self.notes(self.page(self.run_it(text, tickets(*(("T-%d" % at, True, more) for at, more in enumerate(items))), themes=themes))))

    def test_a_question_names_who_decides_when_the_rule_does_not(self):
        text = requirements(rule("R1", "to decide"), after="## Open questions\n\n- **Q1. Which?** Holds back: R1. Answers: the lawyer.\n")
        self.assertEqual("The lawyer", self.table(self.page(self.run_it(text, {})))[0][3])
        both = text + "- **Q2. When?** Holds back: R1.\n- **Q3. How?** Holds back: R1. Answers: Ana.\n"
        self.assertEqual("The lawyer; Ana", self.table(self.page(self.run_it(both, {})))[0][3])
        self.assertEqual("No owner", self.table(self.page(self.run_it(requirements(rule("R1", "to decide")), {})))[0][3])

    def test_a_document_without_criteria_says_so(self):
        page = self.page(self.run_it(requirements(rule("R1")), {}))
        self.assertIn("Reads The document has no criteria", self.cells(page, "area-line"))

    def test_text_of_other_tools_comes_out_as_text(self):
        hostile = "<img src=x onerror=alert(1)>"
        links = dict(tickets((hostile, True, {"covers": "Covers: R9"}), ("T-2", True, {"theme": "A" + hostile})))
        links["tickets"]["source"] = hostile
        result = self.run_it(requirements(rule("R1", "to decide (%s answers)" % "<b onclick=x>Ana</b>")), links, themes={"themes": [{"name": "A" + hostile, "sections": [{"name": "a", "rules": "R1"}]}]})
        page = self.page(result)
        self.assertIn("&lt;img src=x onerror=alert(1)&gt;", page)
        for markup in (result.pages["main"], result.pages["annexes"]):
            self.assertNotRegex(markup, "<img src=x|<b onclick")
        self.assertIn("<img src=x onerror=alert(1)>: R9 is not in the document", result.stdout)

    def test_a_code_that_does_not_count_is_said_and_stops_nothing(self):
        text = requirements(rule("R1") + rule("R2", "cancelled in version 2, replaced by R1") + rule("R3"))
        result = self.run_it(text, tickets(("T-1", True, {"covers": "Covers: R2, R77"}), ("T-2", True, {"covers": "Covers: R1-R3"})))
        self.assertEqual("2", self.table(self.page(result))[0][8])
        self.assertIn("  T-1: R2 is cancelled; R77 is not in the document\n", result.stdout)
        self.assertNotIn("T-2", result.stdout)

    def test_a_file_that_cannot_be_used_is_refused_with_its_place(self):
        text, themes = requirements(rule("R1")), {"themes": [{"name": "A", "sections": [{"name": "a", "rules": "R1"}]}]}
        for name, links, named in (("shape", tickets(("T-1", "yes", {})), "tickets, item 1: done"), ("theme", tickets(("T-1", True, {"theme": "Acme"})), r"“T-1”: “\[private\]” is not a theme"),
                                   ("size", " " * (linked.SIZE_LIMIT + 1), "links.json: it has more than 1000000 bytes")):
            with self.subTest(name):
                result = self.run_it(text, links, "--forbid", "acme", themes=themes)
                self.assertEqual((2, {}, []), (result.returncode, result.pages, self.pdfs(result.folder)))
                self.assertRegex(result.stderr, named)
        self.assertEqual(2, self.print_it(text, "--links", self.top / "absent.json").returncode)

    def test_a_private_or_hidden_text_in_the_name_of_a_source_stops_the_run(self):
        for source, said in (("Acme board", "--forbid, item 1"), ("\u202edraob emca", "U+202E RIGHT-TO-LEFT OVERRIDE")):
            with self.subTest(said):
                links = designs()
                links["designs"]["source"] = source
                result = self.run_it(requirements(rule("R1")), links, "--forbid", "acme")
                self.assertEqual((5, {}), (result.returncode, result.pages))
                self.assertIn("the links file, the source of the designs: " + said, result.stderr)

    def test_a_long_list_of_codes_that_do_not_count_says_little(self):
        links = tickets(*(("T-%d" % at, True, {"covers": "Covers: R1, R%d" % (900 + at)}) for at in range(800)))
        result = self.run_it(requirements(rule("R1")), links)
        self.page(result)
        self.assertLessEqual(len(result.stdout.encode("utf-8")), 8000)
        self.assertIn("T-0: R900 is not in the document", result.stdout)


class RealBrowser(Program):
    """The example printed with the installed browser."""

    def test_the_example_prints_on_both_papers_and_reaches_no_remote_host(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the printed PDFs were not checked")
        logs = self.new_folder()
        browser = self.browser_script("recorded-browser", RECORDED_BROWSER)
        text = EXAMPLE.read_text(encoding="utf-8") + (
            "\n## Notes\n\n![logo](http://tracker.example/logo.png) <img src=\"http://tracker.example/pixel.png\"> [site](https://example.com/a)\n")
        for paper, size in (("letter", (612, 792)), ("a4", (595, 842))):
            with self.subTest(paper):
                result = self.print_it(text, "--paper", paper, browser=browser, themes=THEMES,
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

    def test_the_pdfs_carry_the_whole_text_and_keep_a_short_cell_on_one_line(self):
        real = program.engine.find_browser(None)
        if real is None or not shutil.which("pdftotext"):
            self.skipTest("no Chromium-family browser or no pdftotext on this machine: the text of the PDFs was not checked")
        days = "returns an order within 30 days"
        long = SAMPLE.replace(days, days + ", with its receipt and in the box it came in" * 6)  # it takes room from the short cells
        result = self.print_it(long, browser=real)
        self.assertEqual(0, result.returncode, result.stderr)
        said = lambda *options: [subprocess.run(["pdftotext", *options, str(result.folder / name), "-"], capture_output=True, text=True).stdout
                                 for name in ("doc.pdf", "doc-annexes.pdf")]
        text = " ".join(" ".join(said()).split())
        for words in ("A returned order cannot be returned again.", "A customer returns an order within 30 days", "A refund over $500 needs a supervisor",
                      "Added: R1 to R3.", "Quoted note from the author."):
            self.assertIn(words, text)
        # With -layout, a value that breaks in two lines reads apart.
        for value in ("Ana, 2026-11-10", "to decide", "not checked"):
            self.assertIn(value, said("-layout")[1])

    def test_the_address_of_a_link_prints_once_where_its_text_is_whole(self):
        real = program.engine.find_browser(None)
        if real is None or not shutil.which("pdftotext"):
            self.skipTest("no Chromium-family browser or no pdftotext on this machine: the addresses were not looked for")
        text = "See [the law](https://example.com/law) and [example.com/fee](https://example.com/fee)."
        result = self.print_it(requirements(rule("R1", text=text).replace("Ana, 2026-01-02", "[the minutes](https://example.com/minutes)")), browser=real)
        self.assertEqual("", result.stderr)
        main, annexes = ["".join(subprocess.run(["pdftotext", str(result.folder / name), "-"], capture_output=True, text=True).stdout.split())
                         for name in ("doc.pdf", "doc-annexes.pdf")]
        self.assertIn("Seethelaw(https://example.com/law)andexample.com/fee.", main)
        self.assertNotIn("example.com/minutes", main)
        self.assertIn("theminutes(https://example.com/minutes)", annexes)

    def test_the_page_of_each_area_prints_whatever_its_texts(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the page was not measured")
        word = "Incomprehensibilities" * 3
        texts = requirements("".join(rule("R%d" % at, "to decide (%s answers)" % (word if at % 2 else "the lawyer, with the board"), priority="P0") for at in range(1, 14)))
        themes = {"themes": [{"name": word if at == 1 else "Theme number %d of the document" % at, "sections": [{"name": "a", "rules": "R%d" % at}]} for at in range(1, 14)]}
        long = dict(tickets(("T-1", True, {"theme": word}), ("T-2", True, {"covers": "Covers: R2"})), **designs(("one", True, "R3")))
        long["tickets"]["source"] = long["designs"]["source"] = word
        for name, text, links, groups in (("the example", EXAMPLE.read_text(encoding="utf-8"), LINKS, THEMES), ("long texts", texts, long, themes)):
            for paper in ("letter", "a4"):
                with self.subTest(name, paper=paper):
                    folder = self.new_folder()
                    (folder / "links.json").write_text(json.dumps(links), encoding="utf-8")
                    result = self.print_it(text, "--links", folder / "links.json", "--paper", paper, browser=real, themes=groups)
                    self.assertEqual([], result.stderr.split("\n")[:-1])
                    printed = program.engine.read_pdf(result.folder / "doc.pdf")
                    targets = printed.targets
                    self.assertIn("Theme number 2 of the document" if name == "long texts" else "Notices and reports", printed.outline)
                    self.assertEqual(name == "the example", targets["crossing"][0] == targets["end-crossing"][0])
                    self.assertEqual(name != "the example", "what each area lacks takes more than one page" in result.stdout)

    def test_a_wide_table_always_fits_and_breaks_words_only_when_it_must(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the page was not measured")
        words = "infrastructure authentication administration configuration documentation notifications approximately synchronization".split()
        table = lambda cells: "| %s |\n|%s\n| %s |" % (" | ".join(cells), "---|" * len(cells), " | ".join(cells))
        long = lambda count: ["Incomprehensibilities" * 2] * count
        cases = [table(words[:4]), table(words[:6]), table(words), "- One:\n\n  " + table(words).replace("\n", "\n  "), table(long(8)), table(["`%s`" % word for word in words] + words)]
        text = requirements("".join(rule("R%d" % at, text=one) for at, one in enumerate(cases, 1)), before="## Problem\n\n%s\n" % table(words))
        # Twice in each table: those of 4 and 6 columns, that of the whole width and, on the wider paper, that of 8 columns.
        for paper, whole in (("letter", 8), ("a4", 6)):
            with self.subTest(paper):
                result = self.print_it(text, "--paper", paper, browser=real)
                self.assertEqual("", result.stderr)
                if shutil.which("pdftotext"):
                    printed = subprocess.run(["pdftotext", str(result.folder / "doc.pdf"), "-"], capture_output=True, text=True).stdout
                    self.assertGreaterEqual(len(re.findall(r"\binfrastructure\b", printed)), whole)

    def test_the_codes_of_the_annexes_stand_on_the_line_of_their_text(self):
        real = program.engine.find_browser(None)
        if real is None or not shutil.which("pdftotext"):
            self.skipTest("no Chromium-family browser or no pdftotext on this machine: the lines were not measured")
        text = requirements(rule("R1").replace("Source: ", "Source: Zoe (a long remark that goes to the annex); ") + rule("R2", "cancelled in version 2, replaced by R1", text="Gone."))
        result = self.print_it(text, browser=real)
        self.assertEqual("", result.stderr)
        boxes = subprocess.run(["pdftotext", "-bbox", str(result.folder / "doc-annexes.pdf"), "-"], capture_output=True, text=True).stdout
        lines = {}
        for left, top, bottom, word in re.findall(r'xMin="([0-9.]+)" yMin="([0-9.]+)" xMax="[0-9.]+" yMax="([0-9.]+)">([^<]*)', boxes):
            # The letters of both typefaces rise .79 of the height of their line.
            lines.setdefault(word, []).append((float(left), float(top) + .79 * (float(bottom) - float(top))))
        for code, word in (("R2", "Gone."), ("R1", "Zoe")):
            with self.subTest(code):
                line = lines[word][0][1]
                self.assertLess(min(abs(at - line) for left, at in lines[code] if left < 60), .2)

    def test_the_message_of_a_defect_names_the_line_of_its_block(self):
        real = program.engine.find_browser(None)
        if real is None:
            self.skipTest("no Chromium-family browser on this machine: the page was not measured")
        text = requirements(rule("R1", text="First.\n\n| a | b |\n|---|---|\n| 1 | 2 |"))
        result = self.print_it(text, browser=real, skill=self.changed_skill(".entry-text table{ width:400mm; }"))
        self.assertEqual(5, result.returncode)
        self.assertRegex(result.stderr, "line 10, ")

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
