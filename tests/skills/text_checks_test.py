from pathlib import Path
import importlib.util
import sys
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/create-report/scripts/text_checks.py"
sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder

TERMS = [("privateTerms, item 1", "Órg-Alfa"), ("--forbid, item 1", "proyecto azul")]


def load_module():
    spec = importlib.util.spec_from_file_location("text_checks", str(SCRIPT))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


checks = load_module()


def block(text, line=1, place="<p>"):
    return checks.Passage(line, place, text)


def found_in(text, check, terms=()):
    """What one check says of a text."""
    return [finding.found for finding in checks.check_text([block(text)], list(terms)) if finding.check == check]


class CheckTextTest(unittest.TestCase):
    def assert_found(self, check, cases):
        for text, expected in cases:
            with self.subTest(text=text):
                self.assertEqual(found_in(text, check), ["“%s”" % item for item in expected])

    def assert_passes(self, check, texts):
        for text in texts:
            with self.subTest(text=text):
                self.assertEqual(found_in(text, check), [])

    def test_a_space_left_to_fill_is_found(self):
        self.assert_found(checks.PLACEHOLDER, [
            ("Para {{cliente}} y {{ otro dato }}", ["{{cliente}}", "{{ otro dato }}"]),
            ("Para [Nombre del Cliente].", ["[Nombre del Cliente]"]),
            ("For [Client name]", ["[Client name]"]),
            ("El [fecha]", ["[fecha]"]),
            ("[TBD]", ["[TBD]"]),
            ("[Razón social] [client_name] [NOMBRE] [XXX]", ["[Razón social]", "[client_name]", "[NOMBRE]", "[XXX]"]),
            ("[Describe aquí el alcance]", ["[Describe aquí el alcance]"]),
            ("Entrega: TBD", ["TBD"]),
            ("Lorem  ipsum dolor", ["Lorem ipsum"]),
            ("Total $X,XXX.XX MXN", ["$X,XXX.XX"]),
            ("Total X,XXX", ["X,XXX"]),
            ("[Nombre completo] y [El contacto del cliente]", ["[Nombre completo]", "[El contacto del cliente]"]),
            ("[Inserta 3 ejemplos]", ["[Inserta 3 ejemplos]"]),
        ])

    def test_text_that_only_looks_like_a_space_to_fill_passes(self):
        self.assert_passes(checks.PLACEHOLDER, [
            "Según el estudio [1] y [2, 3]", "dijo «haiga» [sic]", "list[Str]", "items[0]", "data[name]", "TODO el equipo",
            "XAXX010101000", "[ABC-123]", "[…]", "[x] hecho", "[ver proyecto]", "[name, setName] = useState()",
            "app/[client]/page.tsx", "[Nombre del documento](https://example.com)", "Siglo XXX", "$1,234 XAF", "{ a }",
            "[RFC 9110]", "[version 2]", "[Contrato 45/2026]", "“[the client's own words]”"])

    def test_a_character_that_turns_or_hides_text(self):
        for text, expected in (("Son $\u202e000,1", ["U+202E RIGHT-TO-LEFT OVERRIDE"]), ("a\u2066b\u2069", ["U+2066 LEFT-TO-RIGHT ISOLATE", "U+2069 POP DIRECTIONAL ISOLATE"]),
                               ("pagado\U000e0041", ["U+E0041 TAG LATIN CAPITAL LETTER A"]), ("co\u00adope\u200bra\ufeff \u200e(a)", [])):
            with self.subTest(text):
                self.assertEqual(found_in(text, checks.HIDDEN), expected)

    def test_a_path_of_this_machine_is_found(self):
        self.assert_found(checks.LOCAL_PATH, [
            ("Abre file:///Users/me/x.pdf ya", ["file:///Users/me/x.pdf"]),
            (r"En C:\Users\ana\x.docx", [r"C:\Users\ana\x.docx"]),
            (r"En d:\datos y E:/datos", [r"d:\datos", "E:/datos"]),
            ("(/Users/me/x.md)", ["/Users/me/x.md"]),
            ("ruta=/home/ana/x", ["/home/ana/x"]),
            ("/tmp/x /private/x /var/folders/ab/x", ["/tmp/x", "/private/x", "/var/folders/ab/x"]),
        ])

    def test_other_paths_pass(self):
        self.assert_passes(checks.LOCAL_PATH, [
            "src/app.ts:12", "Dockerfile:12", "src/private/a.ts:3", "https://example.com/home/ana/x", "/usr/local/bin",
            "./tmp/x", "/usr/tmp/x", "/home y /users/12/", "http://a.b/x", "Opción A: /etc"])

    def test_a_private_term_is_found_however_it_is_written(self):
        for text in ("Órg-Alfa", "org alfa", "ORG\u00a0ALFA", "o\u0301rg\u2011alfa", "org\nalfa", "org_alfa_prod", "2org-alfa3",
                     "el org   -  alfa.", "or\u00adg-al\u200bfa", "https://org-alfa.example.com", "ｏｒｇ alfa",
                     "https://orgalfa.example.com", "org+alfa", "org.alfa", "org/alfa", "org (alfa)", "https://example.com/org%20alfa",
                     "https://example.com/%6Frg%2Dalfa", "https://example.com/%C3%B3rg-alf%61", "https://example.com/%F3rg%20alfa",
                     "OrgAlfaReport.pdf", "PDFOrgAlfa"):
            with self.subTest(text=text):
                self.assertEqual(found_in(text, checks.PRIVATE_TERM, TERMS), ["privateTerms, item 1"])

    def test_a_private_term_inside_a_longer_word_passes(self):
        for text in ("morg-alfa", "org-alfabeto", "orgalfas", "org beta alfa", "org%zz alfa", "org%20beta%20alfa"):
            with self.subTest(text=text):
                self.assertEqual(found_in(text, checks.PRIVATE_TERM, TERMS), [])

    def test_only_the_parts_a_term_shows_may_stand_apart(self):
        for term, text, expected in (("OrgAlfa", "Org Alfa", 1), ("Delfín", "antes del fin de mes", 0), ("ABC61", "ABC-61", 1),
                                     ("55 1234 5678", "+525512345678", 1), ("55 1234 5678", "5512345678", 1),
                                     ("5512345678", "+52 55 1234 5678", 1), ("4471", "44 71", 0), ("12.5 %", "125 horas", 0),
                                     ("12.5 %", "un margen de 12.5%", 1), ("C++", "opción C", 0), ("C++", "en C++", 1)):
            with self.subTest(term=term, text=text):
                self.assertEqual(len(found_in(text, checks.PRIVATE_TERM, [("--forbid, item 1", term)])), expected)

    def test_a_term_of_digits_is_not_found_inside_a_longer_number(self):
        terms = [("--forbid, item 1", "4471")]
        self.assertEqual(found_in("folio 94471 y 44710", checks.PRIVATE_TERM, terms), [])
        self.assertEqual(found_in("folio A4471", checks.PRIVATE_TERM, terms), ["--forbid, item 1"])
        self.assertEqual(found_in("folio 1,447.1 y 14,471 y 4,471,200", checks.PRIVATE_TERM, terms), [])

    def test_an_amount_is_found_with_any_separator_of_thousands(self):
        for term in ("12500", "12,500", "$12 500"):
            for text in ("$12,500.00 MXN", "12.500", "12 500", "12\u00a0500", "12’500", "12500", "costo:12500"):
                with self.subTest(term=term, text=text):
                    self.assertEqual(found_in(text, checks.PRIVATE_TERM, [("--forbid, item 1", term)]), ["--forbid, item 1"])
        self.assertEqual(found_in("Son $12,500.00 MXN", checks.PRIVATE_TERM, [("--forbid, item 1", "12500 MXN")]), ["--forbid, item 1"])
        for text in ("125.00", "112,500", "12,500,000", "1,250", "12,5001"):
            with self.subTest(text=text):
                self.assertEqual(found_in(text, checks.PRIVATE_TERM, [("--forbid, item 1", "12500"), ("--forbid, item 2", "250")]), [])

    def test_a_term_split_between_two_blocks_is_found_where_it_starts(self):
        passages = [block("Proyecto", 3, "<td>"), checks.Passage(3, "attribute alt", "x", False), block("azul, fase 1", 4, "<td>")]
        self.assertEqual(checks.check_text(passages, TERMS), [
            checks.Finding(checks.PRIVATE_TERM, "line 3, <td>", "--forbid, item 1", "no private term")])

    def test_a_block_of_too_many_words_is_found(self):
        limit = checks.LONGEST_BLOCK
        self.assertEqual(found_in("a " * limit + "— · -", checks.LONG_BLOCK), [])
        self.assertEqual(found_in("a " * limit + "5", checks.LONG_BLOCK), ["76 words"])
        key = checks.Passage(1, "the key title", "a " * 200, False)
        self.assertEqual(checks.check_text([key], []), [])

    def test_a_character_no_font_covers_is_found_once(self):
        self.assertEqual(found_in("日 y 日", checks.NO_FONT), ["“日” U+65E5 CJK UNIFIED IDEOGRAPH-65E5"])
        self.assertEqual(found_in("listo 🚀", checks.NO_FONT), ["“🚀” U+1F680 ROCKET"])
        finding = checks.check_text([block("日")], [])[0]
        for family in ("Outfit", "Figtree", "IBM Plex Mono"):
            self.assertIn(family, finding.allowed)

    def test_what_the_fonts_cover_or_nobody_sees_passes(self):
        self.assert_passes(checks.NO_FONT, [
            "¿Año? Ñandú, «50 %» — “x” … €5 · 3 × 4 ≤ 12", "a\u00a0b\u202fc\u2009d\te\nf", "a\u200bb\u00adc\u2060d\ufeff",
            "acio\u0301n =\u0338"])

    def test_findings_name_the_line_and_the_place_in_the_order_of_the_file(self):
        passages = [block("[fecha]", 9, '<p class="note">'), checks.Passage(2, "the key footer", "/tmp/x", False)]
        self.assertEqual([(f.check, f.place) for f in checks.check_text(passages, [])], [
            (checks.LOCAL_PATH, "line 2, the key footer"), (checks.PLACEHOLDER, 'line 9, <p class="note">')])

    def test_a_healthy_document_has_no_finding(self):
        text = "Cotización de 440 horas a $550.00 MXN, vigente hasta el 6 de noviembre de 2026."
        self.assertEqual(checks.check_text([block(text)], TERMS), [])


class PrivacyTest(unittest.TestCase):
    def assert_private(self, output):
        for word in ("alfa", "azul"):
            self.assertNotIn(word, output.casefold())

    def test_masked_replaces_each_term(self):
        self.assertEqual(checks.masked("El Proyecto  Azul de O\u0301RG_ALFA\u0301, no orgalfas.", TERMS),
                         "El [private] de [private], no orgalfas.")
        self.assertEqual(checks.masked("Nada", TERMS), "Nada")
        self.assertEqual(checks.masked("De https://a.example/org%20alfa%21 a x", TERMS), "De https://a.example/[private]%21 a x")
        self.assertEqual(checks.masked("uno dos tres", [("a", "uno dos"), ("b", "dos tres")]), "[private]")

    def test_no_finding_holds_a_private_term(self):
        passages = [
            block("[Nombre de Órg Alfa] {{proyecto azul}} /home/org-alfa/x", 1, '<p id="org-alfa">'),
            block("/Users/me/proyecto azul/x"), block("/tmp/proyecto"), block("azul " + "x " * 90), block("[fecha proyecto]"),
            block("azul")]
        output = repr(checks.check_text(passages, TERMS))
        self.assert_private(output)
        for check in (checks.PLACEHOLDER, checks.LOCAL_PATH, checks.PRIVATE_TERM, checks.LONG_BLOCK):
            self.assertIn(check, output)

    def test_an_uncovered_character_of_a_term_is_not_repeated(self):
        findings = checks.check_text([block("de 日 a")], [("--forbid, item 1", "日")])
        self.assertEqual([f.found for f in findings], ["--forbid, item 1"])

    def test_no_fact_holds_a_private_term_nor_a_part_of_one(self):
        lines = ["Horas de Órg-Alfa: 120 en ORG_ALFA-2026"]
        lines += ["proyecto azul %s 340.%02d proyecto azul" % ("x" * size, size) for size in range(1, 80)]  # the cut falls everywhere
        with tempfile.TemporaryDirectory() as folder:
            source, cells = Path(folder, "a.md"), Path(folder, "b.csv")
            source.write_text("\n".join(lines), encoding="utf-8")
            cells.write_text("Órg,Alfa,515\nproyecto,azul,516\n", encoding="utf-8")
            facts = checks.read_sources([source, cells], TERMS)
            named = Path(folder, "horas org alfa.md")
            named.write_text("Son 517 horas", encoding="utf-8")
            self.assertEqual(checks.read_sources([named], TERMS)[0].source, "horas [private].md")
            with self.assertRaises(checks.SourceError) as refused:
                checks.read_sources([Path(folder, "Proyecto-Azul.pdf")], TERMS)
            facts += checks.without_source([block(line, at) for at, line in enumerate(lines, 1)], set(), TERMS)[1]
        cells = checks.without_source([block(text) for text in ("Órg", "Alfa 2026", "5512", "345678 y 519")], set(), TERMS + [("--forbid, item 2", "5512345678")])[1]
        self.assertEqual([fact.written for fact in cells], ["2026", "519"])
        facts += cells
        self.assert_private(str(refused.exception))
        self.assertEqual([fact.written for fact in facts if fact.source == "b.csv"], ["515", "516"])
        self.assertEqual([fact.line for fact in facts if fact.written.startswith("340")], 2 * list(range(2, 81)))
        texts = " ".join(fact.written + " " + fact.context for fact in facts).lower()
        self.assertEqual([word for word in ("alfa", "proyecto", "azul") if word in texts], [])


class SourcesTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)

    def read(self, text, name="source.md"):
        path = self.folder / name
        path.write_bytes(text if isinstance(text, bytes) else text.encode("utf-8"))
        return checks.read_sources([path])

    def written(self, text, name="source.md"):
        return [(fact.kind, fact.written) for fact in self.read(text, name)]

    def missing(self, source, document):
        return [f.written for f in checks.left_out([block(document)], self.read(source))]

    def unsaid(self, source, *texts):
        """The figures and dates of a document that no source says, with the line of each one."""
        self.read(source)
        found = checks.without_source([block(text, line) for line, text in enumerate(texts, 1)], checks.said_by([self.folder / "source.md"]))[1]
        return [(fact.line, fact.written) for fact in found]

    def assert_same(self, *spellings):
        for one in spellings:
            for other in spellings:
                with self.subTest(source=one, document=other):
                    self.assertTrue(self.read(one))
                    self.assertEqual(self.missing(one, "Sale %s, y ya." % other), [])
                    self.assertEqual(self.unsaid(one, "Sale %s, y ya." % other), [])

    def test_facts_are_figures_codes_and_dates(self):
        cases = [
            ("Son $5, 7 %, 28 h, 1,250 y 3 más", [("figure", "$5"), ("figure", "7 %"), ("figure", "28 h"), ("figure", "1,250")]),
            ("ABC-123, R12, AC4 y v2.3.1", [("code", "ABC-123"), ("code", "R12"), ("code", "AC4"), ("code", "v2.3.1")]),
            ("R4-R7", [("code", "R4"), ("code", "R7")]),
            ("MA-2026-000123", [("code", "MA-2026-000123")]),
            ("pago 40/30/30 %", [("figure", "40/30/30 %")]),
            ("28h y 30-day", [("figure", "28h"), ("figure", "30")]),
            ("$1.2 millones de pesos", [("figure", "$1.2 millones de pesos")]),
            ("Tel. (55) 1234-5678 a las 10:30", [("figure", "(55) 1234-5678"), ("figure", "10:30")]),
            ("10,20,30", [("figure", "10"), ("figure", "20"), ("figure", "30")]),
            ("el 7 de octubre de 2026 y el 2026-11-06T10:30:00Z",
             [("date", "7 de octubre de 2026"), ("date", "2026-11-06T10:30:00Z")]),
            ("del 12 al 15 de octubre", [("date", "12 al 15 de octubre")]),
            ("7 de\noctubre", [("date", "7 de octubre")]),
            ("24/7 y 45/45/2026", [("figure", "24/7"), ("figure", "45"), ("figure", "2026")]),
            ("10/12, 1/2 y 12/15 de octubre", [("figure", "10/12"), ("figure", "12"), ("date", "15 de octubre")]),
            ("1/10,000, 5/10.5, 1/20k y 5/12 h", [("figure", "10,000"), ("figure", "10.5"), ("figure", "20k"), ("figure", "12 h")]),
            ("db.internal:5432 y api.example.com:8443", [("figure", "5432"), ("figure", "8443")]),
        ]
        for text, expected in cases:
            with self.subTest(text=text):
                self.assertEqual(self.written(text), expected)

    def test_what_says_too_little_or_nobody_reads_is_no_fact(self):
        for text in ("Hay 3 módulos y 5 h", "10. Alcance", "## 12. Título", "## 2.3 Alcance", "[guía](docs/v2/a10.md)",
                     "https://example.com/a1b2c3?id=555", "ana23@example.com", "a1" * 100, "9" * 100, "",
                     "src/users/service.ts:111-130, main.go:42 y app.py:42:10"):
            with self.subTest(text=text):
                self.assertEqual(self.read(text), [])
                self.assertEqual(self.unsaid("", text), [])

    def test_each_fact_comes_once_with_its_line_and_context(self):
        facts = self.read("# Horas\n\n| **Diseño** | 28 h | $15,400.00 |\n| Pruebas | 28 h | 15400 |\n\nFirma: 7 de octubre de 2026")
        self.assertEqual([(f.kind, f.written, f.source, f.line) for f in facts], [
            ("figure", "28 h", "source.md", 3), ("figure", "$15,400.00", "source.md", 3),
            ("date", "7 de octubre de 2026", "source.md", 6)])
        self.assertEqual(facts[0].context, "Diseño | 28 h | $15,400.00")
        self.assertEqual(self.written("Reparto 40/60 %, 40 h al 7 de octubre de 2026\nPlan 2026"),
                         [("figure", "40/60 %"), ("figure", "40 h"), ("date", "7 de octubre de 2026"), ("figure", "2026")])
        self.assertEqual(self.written("Soporte 24/7, 24/7 para 24 sedes. Van 10/12, otra vez 10/12.\n24 de julio y 12 de octubre"),
                         [("figure", "24/7"), ("figure", "24"), ("figure", "10/12"), ("date", "24 de julio"), ("date", "12 de octubre")])

    def test_a_context_is_short_and_keeps_whole_words(self):
        context = self.read("palabra " * 40 + "120 " + "palabra " * 40)[0].context
        self.assertLess(len(context), 120)
        self.assertEqual(set(context.split()), {"…", "palabra", "120"})

    def test_facts_keep_the_order_of_the_sources_and_come_once_among_them(self):
        paths = [self.folder / "b.txt", self.folder / "a.md"]
        paths[0].write_text("20 y 30", encoding="utf-8")
        paths[1].write_text("30 y 10", encoding="utf-8")
        self.assertEqual([(f.source, f.written) for f in checks.read_sources(paths)],
                         [("b.txt", "20"), ("b.txt", "30"), ("a.md", "10")])

    def test_the_same_value_is_present_in_any_spelling(self):
        self.assert_same("$1,234.50", "1234.5", "1.234,50", "MXN 1,234.50", "1\u00a0234,5 pesos")
        self.assert_same("1,234,567", "1.234.567", "1 234 567", "1'234'567", "1234567.00")
        self.assert_same("$20,000", "$20k", "20 mil pesos", "20 thousand")
        self.assert_same("1,200,000", "1.2 millones", "$1.2M", "1.2 million")
        self.assert_same("16 %", "16%", "16.0 por ciento", "16 percent")
        self.assert_same("+52 55 1234 5678", "(55) 1234-5678")
        self.assert_same("28 h", "28h", "28 horas")
        self.assert_same("ABC-123", "abc-123", "ABC\u2011123", "ABC 123")
        self.assert_same("v2.3", "versión 2.3", "Version 2.3")
        self.assertEqual(self.missing("ABC-123 y v2.3.1", "ABC 123, versión 2.3.1"), [])
        self.assertEqual((self.missing("Van 10/12", "10 de 12"), self.unsaid("10 de 12", "Van 10/12")), ([], []))
        self.assertEqual(self.missing("40 %", "se paga 40/30/30 %"), [])

    def test_the_same_day_is_present_in_any_spelling(self):
        self.assert_same("2026-10-07", "7 de octubre de 2026", "October 7, 2026", "07/10/2026", "7 October 2026", "7-oct-26",
                         "Oct. 7th, 2026", "7 de octubre del 2026", "10/07/2026", "07.10.2026", "7 DE OCTUBRE")
        self.assert_same("7 de octubre", "October 7", "7 oct", "07/10")
        self.assert_same("15 de octubre", "October 15", "15/10", "10/15")
        self.assert_same("octubre de 2026", "October 2026", "2026-10")
        self.assertEqual(self.missing("octubre de 2026", "7 de octubre de 2026"), [])
        self.assertEqual(self.missing("12 al 15 de octubre", "October 12 and October 15"), [])

    def test_an_ambiguous_number_is_present_in_either_reading(self):
        for document in ("1234", "1.234,00", "1.2340"):
            with self.subTest(document=document):
                self.assertEqual(self.missing("1.234", document), [])

    def test_another_value_is_left_out(self):
        for source, document in [
                ("$1,234.50", "1,234.05"), ("1234", "12345"), ("16 %", "16 días"), ("$5", "5 días"), ("12", "12 de octubre"),
                ("123", "ABC-123"), ("ABC-123", "ABC-1234"), ("v2.3.1", "v2.3.2"), ("7 de octubre de 2026", "7 de octubre de 2025"),
                ("7 de octubre", "8 de octubre de 2026"), ("12 al 15 de octubre", "12 de octubre"), ("40/30/30 %", "40 %"),
                ("7 de octubre de 2026", "octubre de 2026"), ("20", "20 mil"), ("15/10", "15 de noviembre"), ("10/12", "10 de 14")]:
            with self.subTest(source=source, document=document):
                self.assertEqual(self.missing(source, document), [source])
        self.assertEqual(self.missing("ABC 123", "ABD-123"), ["123"])

    def test_a_value_no_source_says_is_found_in_the_document(self):
        for source, document, expected in [
                ("$1,234.50", "1,234.05", "1,234.05"), ("16 días", "16 %", "16 %"), ("20 mil", "20", "20"), ("7 de octubre", "8 de octubre", "8 de octubre"),
                ("octubre de 2026", "7 de octubre de 2026", "7 de octubre de 2026"), ("40 %", "40/30/30 %", "40/30/30 %"), ("10. Alcance", "10 h", "10 h"),
                ("https://example.com/555", "555 h", "555 h"), ("", "5 %", "5 %"),
                ("15 de noviembre", "15/10", "15/10"), ("ABD-123", "ABC 123", "123")]:
            with self.subTest(source=source, document=document):
                self.assertEqual(self.unsaid(source, document), [(1, expected)])

    def test_each_value_without_a_source_comes_once_and_a_code_never(self):
        self.assertEqual(self.unsaid("Son 28 h.", "K01: 28 h, 440 h y $15,400", "440 horas al 20 de mayo de 2026 (ABC-9)", "20 de mayo: 15,400 y 12"),
                         [(1, "440 h"), (1, "$15,400"), (2, "20 de mayo de 2026"), (3, "12")])
        self.assertEqual(self.unsaid("", "40/60 % al 20 de mayo de 2026", "40 horas, el 60 % y el 20 de mayo", "Plan 2026 y 40 h"),
                         [(1, "40/60 %"), (1, "20 de mayo de 2026"), (2, "40"), (3, "2026")])
        self.assertEqual(self.unsaid("", "Soporte 24/7 y 10/12", "24/7 en 24 sedes", "24 de julio y 12 de octubre"),
                         [(1, "24/7"), (1, "10/12"), (2, "24"), (3, "24 de julio"), (3, "12 de octubre")])

    def test_only_the_figure_taken_out_is_left_out(self):
        source = "| Diseño | 28 h | $15,400.00 |\n| Total | 440 h | $242,000.00 |\nVence el 6 de noviembre de 2026. Regla R12."
        document = "Diseño, 28 horas por 15,400 pesos. Total: 440 horas. Vence el 06/11/2026 (R12)."
        self.assertEqual(self.missing(source, document), ["$242,000.00"])

    def test_a_fact_may_stand_in_an_attribute(self):
        facts = self.read("Son 440 horas")
        self.assertEqual(checks.left_out([checks.Passage(1, "attribute alt", "440 h", False)], facts), [])

    def test_html_gives_its_text(self):
        html = ("<!-- 11 -->\n<style>p{width:22px}</style><script>var a = '<p>33</p>';</script>\n"
                "<p title=\"44 > 55\">Son <b>1</b>,250\npiezas</p>\n<td>12</td><td>345 &euro;</td><b>Backend</b><span>108</span>\n"
                "<p>3 < 66</p>")
        self.assertEqual([(f.written, f.line) for f in self.read(html, "a.html")],
                         [("1,250", 3), ("12", 5), ("345 €", 5), ("108", 5), ("66", 6)])

    def test_csv_gives_its_cells(self):
        facts = self.read('Módulo,Horas,Costo\n"Diseño\nweb",28,"$15,400.00"\nPruebas,100,200\n', "a.csv")
        self.assertEqual([(f.written, f.line) for f in facts], [("28", 2), ("$15,400.00", 2), ("100", 4), ("200", 4)])
        self.assertEqual(facts[1].context, "Diseño web | 28 | $15,400.00")
        self.assertEqual([f.written for f in self.read("a;b\n1.234,50;20", "b.csv")], ["1.234,50", "20"])

    def test_json_gives_its_values(self):
        facts = self.read('{"horas": [100,200],\n "total": 487432.5, "nota": "7 de octubre \\u2014 R12"}', "a.json")
        self.assertEqual([(f.written, f.line) for f in facts],
                         [("100", 1), ("200", 1), ("487432.5", 2), ("7 de octubre", 2), ("R12", 2)])
        self.assertIn("total: 487432.5", facts[2].context)

    def test_a_file_that_is_not_valid_in_its_format_is_read_as_text(self):
        self.assertEqual(self.written('{"a": 20}\n{"a": 30}', "a.json"), [("figure", "20"), ("figure", "30")])

    def test_txt_and_a_byte_order_mark_are_read(self):
        self.assertEqual(self.written(b"\xef\xbb\xbf20 h\r\n30 h", "A.TXT"), [("figure", "20 h"), ("figure", "30 h")])

    def test_what_is_not_text_is_refused_with_what_is_allowed(self):
        (self.folder / "folder.md").mkdir()
        (self.folder / "a.pdf").write_bytes(b"%PDF")
        (self.folder / "latin.md").write_bytes("año".encode("latin-1"))
        (self.folder / "binary.txt").write_bytes(b"a\0b")
        for name in ("a.pdf", "missing.md", "folder.md", "latin.md", "binary.txt", "without-extension"):
            with self.subTest(name=name), self.assertRaises(checks.SourceError) as caught:
                checks.read_sources([self.folder / name])
            self.assertIn(name, str(caught.exception))
            for kind in (".md", ".txt", ".html", ".csv", ".json", "UTF-8"):
                self.assertIn(kind, str(caught.exception))


class HostileInputTest(unittest.TestCase):
    PIECES = ("a", "1", "1.", "1,", "1-", "a-", "a1-", "1 ", "[", "[a", "{{", "{{a", "$X,", "/Users/", "/tmp", "lorem ", "org ", "- ",
              "7 de ", "12 al ", "octubre ", "1/", "(1) ", "100 ", "https://", "](", "@a", "&#9", "<", "<a ", "<a b=\"", "<!--",
              "<script>", "\"", "\\\"", "\n", "\u0301", "# ")

    def test_no_document_takes_more_than_linear_time(self):
        for piece in self.PIECES:
            with self.subTest(piece=piece):
                start = time.process_time()
                checks.check_text([block(piece * (40000 // len(piece)))], TERMS)
                self.assertLess(time.process_time() - start, 2)

    def test_no_source_takes_more_than_linear_time(self):
        with tempfile.TemporaryDirectory() as folder:
            for kind in (".md", ".html", ".csv", ".json"):
                for piece in self.PIECES:
                    with self.subTest(kind=kind, piece=piece):
                        path = Path(folder, "a" + kind)
                        path.write_text(piece * (40000 // len(piece)), encoding="utf-8")
                        start = time.process_time()
                        checks.left_out([block("440")], checks.read_sources([path], TERMS))
                        checks.without_source([block(piece * (40000 // len(piece)))], checks.said_by([path], TERMS), TERMS)
                        self.assertLess(time.process_time() - start, 2)


if __name__ == "__main__":
    unittest.main()
