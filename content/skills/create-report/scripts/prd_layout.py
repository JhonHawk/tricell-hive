"""Turn a requirement document read by prd_reader.py into the markup of its two PDFs.

Standard library only; it reads the assets of the skill and prints nothing. Every text of the document goes
through `inline` or `whole`, which escape it. A page number is not known until the browser prints, so the
markup carries a mark that `resolve` replaces: \\x02 and \\x03 around an id, characters the reader removes
from every document.
"""

import html
import json
import re
from collections import Counter
from pathlib import Path
from typing import Callable, List, NamedTuple

import importlib.util
import sys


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


reader = sibling("prd_reader")
report = sibling("print_report")
engine, markdown = report.engine, reader.markdown

FORMAT = "prd-document"
LANGUAGES = json.loads((engine.ASSETS / "labels.json").read_text(encoding="utf-8"))
KINDS = ("decided", "assumption", "to-decide", "unknown")
PRIORITIES = ("P0", "P1", "P2", "")
PRIORITY_STATE = {"P0": " bad", "P1": " warn"}

LONG_RULE, LONG_TEXT = 60, 45  # words: a longer paragraph goes one sentence per line
FEWEST_SENTENCES = 3
CHANGE_WORDS = 45  # of an entry of “What changed”; the annexes hold it whole
LONG_ASIDE = 16  # characters: a longer parenthesis of a source goes to the annexes
FOOTER_TEXT = 60  # characters of a name in the margin of the page

HEIGHTS = {"letter": 279.4, "a4": 297}  # millimeters
TAB_TOP, TAB_HEIGHT, TAB_STEP = 52, 11, 11.4  # millimeters
PAGE_BOTTOM = 16

LINK = re.compile(r"(?<!!)\[([^\]]+)\]\(((?:[^()\s]|\([^()\s]*\))+)\)")
ISO_DATE = re.compile(r"(?<![\w/-])([0-9]{4})-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])(?![\w/-])")
CODE = re.compile(r"\bR([0-9]+)\b")
AS_WRITTEN = re.compile(r"(`[^`]+`|\]\([^)\s]*\)|https?://\S+)")  # code and addresses: a date in them is part of a name
CHANGE_KIND = re.compile(r"^(?:[-*+]\s+)?\*{0,2}([^:*`]{2,42}?)\*{0,2}:\*{0,2}\s+(.+)$", re.DOTALL)
PAGE_MARK = re.compile("\x02([^\x02\x03]*)\x03")


class Part(NamedTuple):
    """A run of pages that starts on a page of its own and has its own spacing."""
    key: str
    name: str
    markup: str
    tab: str = ""  # with a tab, the part is a chapter: a band at its start and its name at the foot
    first_page: str = ""  # the id of what should end on its first page


class Booklet(NamedTuple):
    """One of the two PDFs."""
    title: str
    footer: str
    parts: List[Part]
    targets: List[str]  # the ids whose page the markup or the spacing needs
    page: Callable  # page(levels, numbers): the whole page to print


def drop_unsafe_links(text):
    """A link that points to anything but the web or a mail address becomes its text; code stays as it is."""
    pieces = re.split(r"(`[^`]+`)", text)
    pieces[::2] = [LINK.sub(lambda link: link.group() if markdown.SAFE_LINK.match(link.group(2)) else link.group(1), piece)
                   for piece in pieces[::2]]
    return "".join(pieces)


def runs(numbers, to):
    """Codes in order, three or more in a row as a range."""
    numbers, out, at = sorted(set(numbers)), [], 0
    while at < len(numbers):
        end = at
        while end + 1 < len(numbers) and numbers[end + 1] == numbers[end] + 1:
            end += 1
        out += (["R%d %s R%d" % (numbers[at], to, numbers[end])] if end - at > 1 else ["R%d" % n for n in numbers[at:end + 1]])
        at = end + 1
    return ", ".join(out)


def clipped(text):
    return text if len(text) <= FOOTER_TEXT else text[:FOOTER_TEXT - 1].rstrip() + "…"


def plain(title):
    """A title where nothing but text can stand, such as the margin of a page: its links and marks become their text."""
    return LINK.sub(r"\1", title).replace("**", "").replace("`", "")


def capital(text):
    return text[:1].upper() + text[1:]


def letter(at):
    """A, B … Z, AA, AB …"""
    return (letter(at // 26 - 1) if at > 25 else "") + chr(65 + at % 26)


class Layout:
    """The two PDFs of one document. `files` are their names, the main one first."""

    def __init__(self, prd, themes, loose, brand, files, paper):
        self.prd, self.brand, self.files, self.paper = prd, brand, files, paper
        self.labels = LANGUAGES[prd.lang]["prd"]
        self.live = [rule for rule in prd.rules if rule.kind != "cancelled"]
        self.cancelled = [rule for rule in prd.rules if rule.kind == "cancelled"]
        self.numbers = {rule.number for rule in self.live}
        filled = lambda theme: reader.Theme(plain(theme.name), [
            section._replace(name=plain(section.name)) for section in theme.sections if section.rules])
        self.themes = [theme for theme in map(filled, themes) if theme.sections]
        if loose:
            self.themes.append(reader.Theme(self.labels["noTheme"], [reader.Section("", loose)]))
        self.themes = [theme if theme.name else theme._replace(name=self.labels["rulesChapter"]) for theme in self.themes]
        self.theme_of = {rule.number: at for at, theme in enumerate(self.themes) for section in theme.sections for rule in section.rules}
        # Where a link to a code goes, in the PDF that holds its rule; the first one when the document repeats the code.
        self.keys = {rule.number: rule.key for rule in self.cancelled[::-1] + self.live[::-1]}
        self.linked = self.numbers

    # Text.

    def label(self, key, **values):
        return self.labels[key].format(**values)

    def count(self, name, number):
        return self.labels[name]["one" if number == 1 else "other"].format(n=number)

    def dated(self, text, form="shortDate"):
        """The text with each 2026-10-07 as people write it, except in code and addresses."""
        months = self.labels["months" if form == "longDate" else "shortMonths"]
        pieces = AS_WRITTEN.split(text)
        pieces[::2] = [ISO_DATE.sub(lambda found: self.labels[form].format(
            year=found.group(1), month=months[int(found.group(2)) - 1], day=int(found.group(3))), piece) for piece in pieces[::2]]
        return "".join(pieces)

    def link_codes(self, markup):
        """Link the code of each rule that stands in the same PDF; code spans and other links stay as they are."""
        inside, out = 0, []
        for piece in re.split(r"(<[^>]+>)", markup):
            if re.match(r"</?(?:a|code)\b", piece):
                inside += -1 if piece.startswith("</") else 1
            elif not inside and not piece.startswith("<"):
                piece = CODE.sub(lambda found: '<a href="#%s">%s</a>' % (self.keys[int(found.group(1))], found.group())
                                 if int(found.group(1)) in self.linked else found.group(), piece)
            out.append(piece)
        return "".join(out)

    def inline(self, text):
        return self.link_codes(markdown.inline(drop_unsafe_links(reader.flat(text))))

    def convert(self, text):
        """Blocks of Markdown as they are; their headings go under those of the page."""
        lines, out, at = text.split("\n"), [], 0
        while at < len(lines):
            if markdown.opens_fence(lines[at]):
                _, end = markdown.take_fence(lines, at)
                out += lines[at:end]
                at = end
            else:
                out.append(drop_unsafe_links(lines[at]))
                at += 1
        markup = re.sub(r"<(/?)h([1-6])>", lambda tag: "<%sh%d>" % (tag.group(1), min(max(int(tag.group(2)), 3), 4)),
                        markdown.convert("\n".join(out)))
        return self.link_codes(markup)

    @staticmethod
    def apart(text, longest):
        """The sentences of a text that is too long to read in one piece, otherwise nothing."""
        parts = reader.sentences(text) if len(text.split()) > longest else []
        return parts if len(parts) >= FEWEST_SENTENCES else []

    def item_apart(self, block, longest):
        """An item with the sentences after its first one nested under it, when it is long."""
        marker, own, nested = reader.open_item(block)
        parts = self.apart(own, longest)
        if not parts:
            return block
        inner = "\n".join(["- " + part for part in parts[1:]] + [nested] * bool(nested)).split("\n")
        return block._replace(text="\n".join(["%s %s" % (marker, parts[0])] + ["    " + line for line in inner]))

    def whole(self, text, longest=LONG_TEXT, lead=False, listed=True):
        """A text of the document: what is long goes one sentence per line, without changing a word."""
        out, items = [], []
        for block in reader.blocks(text.split("\n"), 1) + [None]:
            if block and block.kind == "item":
                items.append(self.item_apart(block, longest))
                continue
            if items:
                out.append(self.convert(reader.join(items)))
                items = []
            if block is None:
                break
            parts = self.apart(reader.flat(block.text), longest) if block.kind == "text" else []
            if parts and not listed:
                out += ["<p>%s</p>" % self.inline(part) for part in parts]
            elif parts:
                if lead:
                    out.append("<p>%s</p>" % self.inline(parts.pop(0)))
                out.append("<ul>%s</ul>" % "".join("<li>%s</li>" % self.inline(part) for part in parts))
            else:
                out.append(self.convert(block.text))
        return "".join(out)

    def item_text(self, item):
        """The text of an item, its bold start included."""
        body = "**%s** %s" % (item.head, item.body) if item.head else item.body
        return "\n\n".join(part for part in (body.strip(), item.nested) if part)

    def codes(self, numbers):
        return self.link_codes(html.escape(runs(numbers, self.labels["to"])))

    # Pieces.

    def heading(self, name, key="", count=None, level=2):
        return "<h%d%s>%s%s</h%d>" % (level, ' id="%s"' % key if key else "", html.escape(name),
                                      ' <span class="count">%s</span>' % count if count is not None else "", level)

    def split_bar(self, counts, classes=""):
        """A rectangle in as many pieces as kinds have a count, each as wide as its count."""
        return '<span class="split-bar %s">%s</span>' % (classes, "".join(
            '<i class="%s" style="flex-grow:%d"></i>' % (kind, count) for kind, count in counts if count))

    def kinds(self, rules):
        found = Counter(rule.kind for rule in rules)
        return [(kind, found[kind]) for kind in KINDS if found[kind]]

    def state(self, rule):
        name = {"assumption": "stateAssumption", "to-decide": "stateToDecide"}.get(rule.kind)
        return '<span class="state%s">%s</span>' % (" warn" if rule.kind == "to-decide" else "", self.labels[name]) if name else ""

    def places(self, numbers):
        """Codes and the page where they are, a row per page. Its pages settle in `resolve`."""
        return "\x02places:%s\x03" % ",".join(str(number) for number in sorted(numbers))

    def entry(self, margin, body, key="", classes=""):
        """A code in the margin and its text."""
        return '<div class="entry %s"%s><div class="entry-margin">%s</div><div class="entry-text">%s</div></div>' % (
            classes, ' id="%s"' % key if key else "", margin, body)

    def band(self, tab, name, line, side=""):
        return ('<header class="chapter-band%s"><b class="chapter-number">%s</b><div><h1>%s</h1><p>%s</p></div>%s</header>' % (
            "" if side else " wide", html.escape(tab), html.escape(name), line, side))

    def section_head(self, name, key="", side="", count=None):
        if not name and not side:
            return ""
        return '<div class="section-head"%s>%s%s</div>' % (
            ' id="%s"' % key if key else "", self.heading(name, count=count) if name else "", "<span>%s</span>" % side if side else "")

    # The main PDF.

    def masthead(self):
        meta, labels = self.prd.meta, self.labels
        issuer = self.brand.name if self.brand else meta.get("issuer", "")
        version = self.label("version", number=meta["version"]) if "version" in meta else ""
        first = " · ".join(part for part in (
            "<b>%s</b>" % labels["kind"] if issuer else "",
            html.escape(", ".join(part for part in (version, meta.get("state", "")) if part))) if part)
        lines = [first, html.escape(self.dated(meta.get("date", ""), "longDate")),
                 html.escape(self.label("owner", name=meta["owner"])) if "owner" in meta else ""]
        logo = ('<img class="logo" src="%s" alt="%s">' % (self.brand.logos["onDark"], html.escape(issuer))
                if self.brand and "onDark" in self.brand.logos else '<span class="wordmark">%s</span>' % html.escape(issuer or labels["kind"]))
        return '<div class="masthead">%s<p>%s</p></div>' % (logo, "<br>".join(line for line in lines if line))

    def art(self):
        if self.brand and "mark" in self.brand.logos:
            return '<img class="cover-art" src="%s" alt="">' % self.brand.logos["mark"]
        drawing = report.cover_art(FORMAT)
        return report.markup_of(drawing, {}) if drawing else ""

    def cover_title(self):
        """The title of the document, without the name its logo already says."""
        title = self.prd.title
        if self.brand and "onDark" in self.brand.logos:
            title = re.sub(r"(?i)^%s\s*[·:–—-]\s*(?=\S)" % re.escape(self.brand.name), "", title)
        return title

    def cover(self):
        title, problem = self.cover_title(), reader.blocks(self.prd.problem.split("\n"), 1)
        first = reader.sentences(reader.flat(problem[0].text))[0] if problem and problem[0].kind == "text" else ""
        out = ['<header class="cover">', self.art(), self.masthead(),
               '<h1 class="%s">%s</h1>' % (report.title_class(len(title), False), self.inline(title)),
               '<p class="cover-text">%s</p>' % self.inline(first) if first else ""]
        if self.live:
            kinds = self.kinds(self.live)
            urgent = sum(rule.kind == "to-decide" and rule.priority == "P0" for rule in self.live)
            note = lambda kind: self.count("firstToDecide", urgent) if kind == "to-decide" and urgent else self.labels[kind + "Note"]
            out.append('<div class="strip"><p class="rule-total"><b>%d</b><span><b>%s</b>%s</span></p>%s<div class="state-legend">%s</div></div>' % (
                len(self.live), self.labels["liveRules"]["one" if len(self.live) == 1 else "other"],
                ", " + self.count("cancelledToo", len(self.cancelled)) if self.cancelled else "", self.split_bar(kinds, "states"),
                "".join('<div><i class="%s"></i><b>%s</b>%s</div>' % (kind, self.count(kind, number), note(kind)) for kind, number in kinds)))
        return "".join(out) + "</header>"

    def pending(self):
        """A row per open question that holds back live rules, and one per rule to decide that no such row covers.

        In a priority, the rows with a rule that waits for its own decision go first.
        """
        rows, covered = [], set()
        for question in self.prd.questions:
            held = [rule for rule in self.live if rule.number in question.holds]
            if held:
                covered.update(rule.number for rule in held)
                waits = any(rule.kind == "to-decide" for rule in held)
                rows.append(((min(PRIORITIES.index(rule.priority) for rule in held), not waits), question.head, question.who,
                             [rule.number for rule in held], self.question_key(question)))
        rows += [((PRIORITIES.index(rule.priority), False), reader.flat(rule.text), rule.who, [rule.number], "")
                 for rule in self.live if rule.kind == "to-decide" and rule.number not in covered]
        if not rows:
            return ""
        out = []
        for (order, _), text, who, numbers, key in sorted(rows, key=lambda row: row[0]):
            priority = PRIORITIES[order]
            where = ' <span class="where">%s</span>' % " · ".join(
                part for part in (key.split("-", 1)[1] if key and not key.startswith("question-n") else "", self.page_of(key))
                if part) if key else ""
            out.append('<tr><td class="status"><span class="state%s">%s</span></td><td>%s%s</td><td>%s</td><td>%s</td></tr>' % (
                PRIORITY_STATE.get(priority, ""), priority or "—", self.inline(reader.sentences(text)[0]), where,
                self.inline(capital(who)) if who else '<span class="state warn">%s</span>' % self.labels["noOwner"], self.places(numbers)))
        labels = self.labels
        return ('%s<table class="pending"><thead><tr><th>%s</th><th>%s</th><th>%s</th><th><span class="places"><span>%s</span><span>%s</span>'
                '</span></th></tr></thead><tbody>%s</tbody></table><p class="note">%s</p><i class="part-end" id="end-pending"></i>' % (
                    self.heading(labels["pending"], "pending", self.count("decisions", len(rows))), labels["priority"], labels["decision"], labels["whoAnswers"],
                    labels["rules"], labels["pageColumn"], "".join(out),
                    " ".join("<b>%s:</b> %s" % tuple(pair) for pair in labels["priorities"])))

    def latest(self):
        """The entry of the latest version, or None: with fewer than two versions there is nothing to compare."""
        versions = [version for version in self.prd.versions if version.changes]
        order = lambda version: [int(part) for part in version.number.split(".") if part] or [0]
        return max(versions, key=order) if len(self.prd.versions) > 1 and versions else None

    def changes(self):
        latest = self.latest()
        if latest is None:
            return ""
        rows = []
        for change in latest.changes:
            found = CHANGE_KIND.match(change)
            kind, text = found.groups() if found else ("", re.sub(r"^[-*+]\s+", "", change))
            parts, kept = reader.sentences(reader.flat(text)), []
            while parts and (not kept or len(" ".join(kept + parts[:1]).split()) <= CHANGE_WORDS):
                kept.append(parts.pop(0))
            rows.append("<li>%s%s</li>" % ("<b>%s:</b> " % self.inline(self.dated(kind)) if kind else "", self.inline(self.dated(" ".join(kept)))))
        name = self.label("changed", number=latest.number) if latest.number else self.labels["changedLatest"]
        return '%s<ul>%s</ul><p class="note">%s</p>' % (
            self.heading(name, "changes"), "".join(rows),
            self.label("changedNote", name=self.labels["history"]))

    def page_of(self, key):
        return html.escape(self.labels["pageShort"]).replace("{page}", "\x02%s\x03" % key)

    def contents(self, chapters, rest, annexes):
        most = max((sum(len(section.rules) for section in theme.sections) for theme in self.themes), default=1)
        line = lambda name, page, key="": '<p class="contents-line">%s<span>%s</span><span>%s</span>%s</p>' % (
            '<a href="#%s">' % key if key else "", html.escape(name), page, "</a>" if key else "")
        groups = []
        for at, theme in enumerate(self.themes):
            rules = [rule for section in theme.sections for rule in section.rules]
            found = Counter(rule.priority or "none" for rule in rules)
            bar = self.split_bar([(name, found[name]) for name in ("P0", "P1", "P2", "none")], "priorities")
            head = ('<p class="contents-theme"><a href="#%s"><b>%d</b><span>%s</span><span>\x02%s\x03</span></a></p>'
                    '<p class="contents-bar"><span style="width:%.1f%%">%s</span>%s</p>') % (
                        chapters[at], at + 1, html.escape(theme.name), chapters[at], 72 * len(rules) / most, bar, self.count("ruleCount", len(rules)))
            lines = [line(section.name, "\x02%s\x03" % self.section_key(at, spot), self.section_key(at, spot))
                     for spot, section in enumerate(theme.sections) if section.name] if len(theme.sections) > 1 else []
            groups.append(self.contents_group(head, lines))
        groups.append(self.contents_group('<p class="contents-theme plain"><span>%s</span></p>' % self.labels["restOfDocument"],
                                          [line(name, "\x02%s\x03" % key, key) for key, name in rest]))
        if annexes:
            groups.append(self.contents_group('<p class="contents-theme plain"><span>%s</span></p>' % html.escape(
                self.label("inAnnexes", file=self.files[1])), [line(name, page) for name, page in annexes]))
        legend = "".join('<i class="%s"></i> %s' % (name, name) for name in ("P0", "P1", "P2") if any(rule.priority == name for rule in self.live))
        return self.heading(self.labels["contents"], "contents") + (
            '<p class="note bar-legend">%s %s</p>' % (self.labels["contentsNote"], legend) if self.live else "") + (
                '<div class="contents">%s</div>' % "".join(groups))

    @staticmethod
    def contents_group(head, lines):
        """A group keeps its head with its first lines when a column ends."""
        return '<div class="contents-group"><div class="keep">%s%s</div>%s</div>' % (head, "".join(lines[:3]), "".join(lines[3:]))

    @staticmethod
    def section_key(theme, section):
        return "section-%d-%d" % (theme + 1, section + 1)

    def question_key(self, question):
        at = self.prd.questions.index(question)
        repeated = [other.code for other in self.prd.questions].count(question.code) > 1
        return "question-" + question.code if question.code and not repeated and not question.code.isdigit() else "question-n%d" % (at + 1)

    def goals(self):
        """Goals beside their measures when both carry the same codes; otherwise a list of each."""
        prd, labels = self.prd, self.labels
        codes = [goal.code for goal in prd.goals]
        table = prd.metric_table
        measured = [(metric.code, [self.whole(self.item_text(metric), 1000)]) for metric in prd.metrics]
        if table:
            measured += [(row[0].strip("*` ."), [self.inline(cell) for cell in row[1:]]) for row in table.rows if row]
        paired = measured and all(codes) and len(set(codes)) == len(codes) and all(code in codes for code, _ in measured) and not (
            table and prd.metrics)
        if not paired:
            out = self.plain_list(prd.goals, labels["goalsAlone"], "goals")
            metrics = self.plain_list(prd.metrics, labels["metrics"], "metrics")
            if table:
                metrics = (metrics or self.heading(labels["metrics"], "metrics")) + self.grid(table.head, table.rows)
            return out + metrics
        heads = table.head[1:] if table else [labels["measure"]]
        rows = []
        for goal in prd.goals:
            own = [cells for code, cells in measured if code == goal.code] or [
                ['<span class="state warn">%s</span>' % labels["noMeasure"]] + [""] * (len(heads) - 1)]
            for at, cells in enumerate(own):
                start = ('<td class="code-cell" rowspan="%d"><b>%s</b></td><td rowspan="%d">%s</td>' % (
                    len(own), goal.code, len(own), self.whole(self.item_text(goal), 1000)) if at == 0 else "")
                cells = (cells + [""] * len(heads))[:len(heads) - 1] + [" · ".join(cell for cell in cells[len(heads) - 1:] if cell)]
                rows.append("<tr>%s%s</tr>" % (start, "".join("<td>%s</td>" % cell for cell in cells)))
        return '%s<table class="goals columns-%d"><thead><tr><th></th><th>%s</th>%s</tr></thead><tbody>%s</tbody></table>' % (
            self.heading(labels["goals"], "goals"), len(heads), labels["goal"],
            "".join("<th>%s</th>" % self.inline(head) for head in heads), "".join(rows))

    def grid(self, head, rows):
        width = max([len(head)] + [len(row) for row in rows])
        line = lambda tag, row: "<tr>%s</tr>" % "".join("<%s>%s</%s>" % (tag, self.inline(cell), tag) for cell in row + [""] * (width - len(row)))
        return "<table><thead>%s</thead><tbody>%s</tbody></table>" % (line("th", head), "".join(line("td", row) for row in rows))

    def plain_list(self, items, name, key, classes=""):
        """A list of the document with its count, its codes in the margin when it has them."""
        if not items:
            return ""
        out = self.heading(name, key, len(items))
        if any(item.code for item in items):
            return out + "".join(self.entry('<span class="code">%s</span>' % html.escape(item.code), self.whole(self.item_text(item)), classes="short")
                                 for item in items)
        return out + '<div class="two-columns"><ul>%s</ul></div>' % "".join(
            "<li>%s</li>" % self.whole(self.item_text(item), 1000) for item in items)

    def stories(self):
        items = self.prd.stories
        if not items:
            return ""
        coded = any(item.code for item in items)
        return self.heading(self.labels["stories"], "stories", len(items)) + "".join(self.entry(
            '<span class="code">%s</span>' % html.escape(item.code), self.whole(self.item_text(item)) + (
                '<p class="beside">%s</p>' % self.codes(item.refs) if item.refs else ""), classes="short" if coded else "short no-code")
            for item in items)

    def reading(self):
        """How to read the rules of this PDF. What the document says about its own order goes to the annexes."""
        chip = lambda name, extra: '<span class="state%s">%s</span>' % (extra, self.labels[name])
        return self.heading(self.labels["reading"], "reading") + "<p>%s</p>" % self.label(
            "readingText", assumption=chip("stateAssumption", ""), toDecide=chip("stateToDecide", " warn"))

    def notes(self):
        """What the document says before its first section and before its first rule, except its terms."""
        out, notes = [], []
        for block in self.prd.notes:
            name = block.text[:-1] if block.kind == "text" and re.fullmatch(r"[^\n.]{1,60}:", block.text) else None
            if name is None:
                notes.append(block)
                continue
            out.append(self.whole(reader.join(notes)))
            notes = []
            out.append(self.heading(name, level=3))
        out.append(self.whole(reader.join(notes)))
        return "".join(out)

    def terms(self):
        if not self.prd.terms:
            return ""
        return '%s<div class="two-columns terms-list">%s</div>' % (self.heading(self.labels["terms"], "terms"), "".join(
            '<div class="term">%s</div>' % self.whole(self.item_text(term), 1000) for term in self.prd.terms))

    @staticmethod
    def source(rule):
        """The whole source of a rule, without its last period."""
        return reader.flat(drop_unsafe_links(rule.source)).rstrip(".")

    def source_parts(self, rule):
        """The sentences of a source and what its semicolons separate, except those inside a parenthesis."""
        parts = [""]
        for sentence in reader.sentences(self.source(rule)):
            for piece in re.split(r"(?<=;) ", sentence):
                parts[-1] = (parts[-1] + " " + piece).strip()
                if reader.is_whole(parts[-1]):
                    parts.append("")
        return [part for part in parts if part] or [""]

    def short_source(self, rule):
        """Who and when: the part that says who decided, otherwise the first one, without its long asides.

        The words must open the part: “priority decided by” tells of the priority, not of the rule. The annexes
        hold the rest.
        """
        parts = self.source_parts(rule)
        decided = re.compile(r"(?i)(?:%s)\s+(.+)" % "|".join(map(re.escape, self.labels["decidedBy"])))
        kept = next((found.group(1) for found in map(decided.match, parts) if found), parts[0])
        kept = re.sub(r"\s\(((?:[^()]|\([^()]*\))*)\)", lambda aside: aside.group() if len(aside.group(1)) <= LONG_ASIDE and ";" not in aside.group(1) else "", kept)
        return kept.rstrip(".;, ") or self.source(rule)

    def shared_source(self, rules):
        """The short source at least two rules and half of the section have, or an empty text."""
        source, times = Counter(self.short_source(rule) for rule in rules).most_common(1)[0]
        return source if times > 1 and times * 2 >= len(rules) else ""

    def rule(self, rule, shared):
        source, beside = self.short_source(rule), []
        if rule.kind == "to-decide":
            beside.append("<b>%s</b>" % self.inline(self.label("decides", name=rule.who)) if rule.who
                          else '<span class="state warn">%s</span>' % self.labels["noOwner"])
        if rule.state_rest:
            beside.append(self.inline(rule.state_rest))
        if rule.verdict_kind == "contradicts":
            beside.append("<b>%s</b> %s" % (self.labels["contradicts"], self.inline(self.dated(rule.verdict_rest))))
        text = self.whole(rule.text, LONG_RULE, lead=True)
        if source != shared:
            own = '<span class="source%s">%s</span>' % (" long" if len(source) > 60 else "", self.inline(self.dated(source)) or self.labels["noSource"])
            last = re.search(r"</p>$|</li></ul>$|</li>\n</ul>$", text)
            text = text[:last.start()] + '<span class="gap"> </span>' + own + last.group() if last else text + "<p>%s</p>" % own
        margin = '<span class="code">%s</span><span class="priority">%s</span>%s' % (rule.code, rule.priority, self.state(rule))
        return self.entry(margin, text + ('<p class="beside">%s</p>' % " · ".join(beside) if beside else ""), rule.key)

    def theme(self, at, theme):
        rules = [rule for section in theme.sections for rule in section.rules]
        priorities, kinds = Counter(rule.priority for rule in rules), self.kinds(rules)
        line = " · ".join([self.count("liveCount", len(rules))] + ["%s: %d" % (name, priorities[name]) for name in PRIORITIES[:3] if priorities[name]])
        side = '<div class="chapter-states">%s<p>%s</p></div>' % (self.split_bar(kinds, "states"), " ".join(
            "<%s>%s</%s>" % (tag, self.count(kind, number), tag) for kind, number in kinds for tag in ["b" if kind == "to-decide" else "span"]))
        out = [self.band(str(at + 1), theme.name, line, side)]
        for spot, section in enumerate(theme.sections):
            shared = self.shared_source(section.rules)
            name = section.name if len(theme.sections) > 1 or section.name != theme.name else ""
            out.append(self.section_head(name, self.section_key(at, spot), self.inline(self.dated(shared))))
            out += [self.rule(rule, shared) for rule in section.rules]
        return "".join(out)

    def first_theme(self, criterion):
        """The theme of the first live rule a criterion names, or None."""
        named = list(criterion.refs) + reader.cited(self.item_text(criterion), self.numbers)
        return next((self.theme_of[number] for number in named if number in self.theme_of), None)

    def criteria(self):
        groups = {}
        for item in self.prd.criteria:
            groups.setdefault(self.first_theme(item), []).append(item)
        order = sorted((at for at in groups if at is not None)) + [None] * (None in groups)
        out = [self.band(self.tab(self.prd.criteria, "criteriaTab"), self.labels["criteria"], self.count("criteriaLine", len(self.prd.criteria)))]
        coded = any(item.code for item in self.prd.criteria)
        for at in order:
            name = self.labels["criteriaOther"] if at is None else self.themes[at].name
            if len(order) > 1:
                out.append(self.section_head(name, count=len(groups[at])))
            out += [self.entry('<span class="code">%s</span>' % html.escape(item.code), self.whole(self.item_text(item)) + (
                '<p class="beside">%s</p>' % self.label("checks", codes=self.codes(item.refs)) if item.refs else ""),
                classes="" if coded else "no-code") for item in groups[at]]
        return "".join(out) + self.untested()

    def untested(self):
        tested = {number for item in self.prd.criteria
                  for number in list(item.refs) + reader.cited(self.item_text(item), self.numbers)}
        missing = sorted(self.numbers - tested)
        if not missing:
            return ""
        rows = []
        for at, theme in enumerate(self.themes):
            own = [number for number in missing if self.theme_of[number] == at]
            if own:
                rows.append("<tr><td>%s</td><td>%s</td></tr>" % (html.escape(theme.name), self.places(own)))
        return '%s<p class="note">%s</p><table class="untested"><thead><tr><th>%s</th><th><span class="places"><span>%s</span><span>%s</span></span></th></tr></thead><tbody>%s</tbody></table>' % (
            self.section_head(self.labels["untested"], "untested", count=len(missing)), self.labels["untestedNote"], self.labels["theme"],
            self.labels["rules"], self.labels["pageColumn"], "".join(rows))

    def tab(self, items, label):
        """The letters the document puts before the codes of a list, or those of the labels."""
        codes = [re.match("[A-Z]+", item.code) for item in items if item.code]
        return Counter(code.group() if code else self.labels[label] for code in codes).most_common(1)[0][0] if codes else self.labels[label]

    def questions(self):
        held = [question for question in self.prd.questions if self.numbers & set(question.holds)]
        free = [question for question in self.prd.questions if question not in held]
        out = [self.band(self.tab(self.prd.questions, "questionsTab"), self.labels["questions"], self.count("questionsLine", len(self.prd.questions)))]
        coded = any(item.code for item in self.prd.questions)
        for name, questions in ((self.labels["holding"], held), (self.labels["notHolding"], free)):
            if held and free:
                out.append(self.section_head(name, count=len(questions)))
            for item in questions:
                beside = [html.escape(self.labels["answers"]).replace("{name}", self.inline(item.who)) if item.who
                          else '<span class="state warn">%s</span>' % self.labels["noOwner"]]
                if item.holds:
                    beside.append(self.label("holdsBack", codes=self.codes(item.holds)))
                rest = "\n\n".join(part for part in (item.body, item.nested) if part)
                out.append(self.entry('<span class="code">%s</span>' % html.escape(item.code), "<p><b>%s</b></p>%s<p class=\"beside\">%s</p>" % (
                    self.inline(item.head), self.whole(rest) if rest else "", " · ".join(beside)), self.question_key(item),
                    "question" if coded else "question no-code"))
        return "".join(out)

    def main(self, annexes):
        """The main PDF. `annexes` are the names of the annexes and their pages in the other one."""
        labels, prd = self.labels, self.prd
        self.linked = self.numbers
        chapters = [Part("theme-%d" % (at + 1), theme.name, self.theme(at, theme), str(at + 1)) for at, theme in enumerate(self.themes)]
        rest = []
        if prd.criteria:
            rest.append(Part("criteria", labels["criteria"], self.criteria(), self.tab(prd.criteria, "criteriaTab")))
        if prd.questions:
            rest.append(Part("questions", labels["questions"], self.questions(), self.tab(prd.questions, "questionsTab")))
        opening = [("problem", labels["problem"], self.heading(labels["problem"], "problem") + self.whole(prd.problem, listed=False) if prd.problem else ""),
                   ("goals", "", self.goals()), ("non-goals", labels["nonGoals"], self.plain_list(prd.non_goals, labels["nonGoals"], "non-goals")),
                   ("stories", labels["stories"], self.stories()),
                   ("reading", labels["reading"], self.reading() if self.live else ""), ("terms", labels["terms"], self.terms())]
        listed = []
        for key, name, markup in opening:
            for found in re.findall(r'<h2 id="(goals|metrics)">(.*?)(?: <span|</h2>)', markup) if key == "goals" else [(key, name)] * bool(markup):
                listed.append((found[0], html.unescape(found[1])))
        listed += [(part.key, part.name) for part in rest if part.key == "criteria"]
        listed += [("untested", labels["untested"])] if rest and 'id="untested"' in rest[0].markup else []
        listed += [(part.key, part.name) for part in rest if part.key == "questions"]
        pending = self.pending()
        parts = [Part("cover", prd.title, self.cover() + pending + self.changes(), first_page="end-pending" if pending else ""),
                 Part("opening", labels["contents"], self.contents([part.key for part in chapters], listed, annexes)
                      + "".join(markup for _, _, markup in opening))]
        return self.booklet(plain(prd.title), parts + chapters + rest)

    # The annexes.

    def cancelled_rules(self):
        rows = []
        for rule in self.cancelled:
            beside = [self.inline(self.dated(self.source(rule)))] if rule.source else []
            if rule.verdict and rule.verdict_kind != "not-checked":
                beside.append(self.inline(self.dated(rule.verdict[0].upper() + rule.verdict[1:])))
            if rule.state_rest:
                beside.append(self.inline(rule.state_rest))
            rows.append('<tr id="%s"><td class="code">%s</td><td>%s%s</td><td>%s</td><td>%s</td></tr>' % (
                rule.key, rule.code, self.whole(rule.text, LONG_RULE), '<p class="beside">%s</p>' % " · ".join(beside) if beside else "",
                html.escape(rule.cancelled_in), self.codes(rule.replaced_by) if rule.replaced_by else self.labels["noReplacement"]))
        labels = self.labels
        return '<table class="cancelled-rules"><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>%s</tbody></table>' % (
            labels["rule"], labels["itSaid"], labels["versionColumn"], labels["replacedBy"], "".join(rows))

    def provenance(self):
        """The rules whose theme does not hold their whole source or their verdict."""
        rows = []
        for theme in self.themes:
            for rule in (rule for section in theme.sections for rule in section.rules):
                compared = rule.verdict if rule.verdict_kind != "not-checked" else rule.verdict_rest
                if compared or self.source(rule) != self.short_source(rule):
                    rows.append('<tr><td class="code">%s</td><td>%s</td><td>%s</td></tr>' % (
                        rule.code, self.inline(self.dated(self.source(rule))),
                        self.inline(self.dated(compared[:1].upper() + compared[1:]))))
        labels = self.labels
        note = '<p class="note">%s</p>' % labels["provenanceNote"] if len(rows) < len(self.live) else ""
        return len(rows), '%s<table class="provenance"><thead><tr><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>%s</tbody></table>' % (
            note, labels["rule"], labels["source"], labels["comparison"], "".join(rows))

    def history(self):
        return '<div class="two-columns history">%s</div>' % "".join(
            self.heading_text(version.title) + self.whole(self.dated(version.raw)) for version in self.prd.versions)

    def heading_text(self, text):
        return "<h3>%s</h3>" % self.inline(self.dated(text))

    def outside(self, blocks):
        return "".join(self.entry('<span class="line">%s</span>' % self.label("line", line=block.line), self.convert(block.text)) for block in blocks)

    def annexes(self, unplaced):
        """The PDF of the annexes and the name of each one. `unplaced` is the text that stands nowhere else."""
        labels, found = self.labels, []
        self.linked = {rule.number for rule in self.cancelled} - self.numbers
        if self.cancelled:
            found.append((labels["cancelledRules"], self.count("cancelledLine", len(self.cancelled)), self.cancelled_rules()))
        number, provenance = self.provenance()
        if number:
            found.append((labels["provenance"], self.count("provenanceLine", number), provenance))
        if self.prd.versions:
            found.append((labels["history"], self.count("historyLine", len(self.prd.versions)), self.history()))
        if self.prd.notes:
            found.append((labels["notes"], labels["notesLine"], self.notes()))
        found += [(plain(section.title), labels["unknownLine"], self.whole(section.text)) for section in self.prd.unknown]
        if unplaced:
            found.append((labels["outside"], labels["outsideLine"], self.outside(sorted(unplaced))))
        parts, listed = [], []
        for at, (name, line, markup) in enumerate(found):
            key = "annex-" + letter(at).lower()
            full = self.label("annex", letter=letter(at), name=name)
            parts.append(Part(key, full, self.band(letter(at), full, line) + markup, letter(at)))
            listed.append((key, full, line))
        title = "%s · %s" % (labels["annexes"], plain(self.prd.title))
        lines = "".join('<tr><td><a href="#%s"><b>%s</b></a><small>%s</small></td><td class="number">\x02%s\x03</td></tr>' % (
            key, html.escape(name), line, key) for key, name, line in listed)
        cover = '<header class="cover">%s%s<h1 class="title-3">%s</h1><p class="subtitle">%s</p><p class="cover-text">%s</p></header>%s' % (
            self.art(), self.masthead(), labels["annexes"], self.inline(self.cover_title()),
            html.escape(self.label("annexesOf", file=self.files[0])),
            '%s<table class="annex-list"><tbody>%s</tbody></table>' % (self.heading(labels["contents"], "contents"), lines) if listed
            else "<p>%s</p>" % labels["noAnnexes"])
        return self.booklet(title, [Part("cover", title, cover)] + parts), [(name, key) for key, name, _ in listed]

    # The page.

    def booklet(self, title, parts):
        markup = "".join(part.markup for part in parts)
        targets = {name for name in PAGE_MARK.findall(markup) if not name.startswith("places:")}
        for name in PAGE_MARK.findall(markup):
            if name.startswith("places:"):
                targets.update(self.keys[int(number)] for number in name[7:].split(","))
        targets.update(part.key for part in parts)
        targets.update("end-" + part.key for part in parts)
        targets.update(part.first_page for part in parts if part.first_page)
        version = self.prd.meta.get("version")
        footer = clipped(plain(self.prd.title)) + (" · " + self.label("version", number=clipped(version)) if version else "")
        own = "<style>%s\n%s</style></head>" % ((engine.ASSETS / "prd.css").read_text(encoding="utf-8"), self.chapter_pages(parts))
        variables = dict(self.brand.variables if self.brand else {}, code=max(
            [len(rule.code) for rule in self.prd.rules] + [len(item.code) for item in self.prd.criteria + self.prd.questions] + [3]))

        def page(levels, numbers):
            body = "".join('<section id="%s" class="part %s%s">%s<i class="part-end" id="end-%s"></i></section>' % (
                part.key, "chapter " + part.key if part.tab else part.key + "-part",
                " tight-%d" % levels[part.key] if levels.get(part.key) else "", part.markup, part.key) for part in parts)
            whole = engine.page_html(self.resolve(body, numbers), self.prd.lang, title, footer, self.paper, FORMAT, 0, variables, sorted(targets))
            return whole.replace("</head>", own, 1)
        return Booklet(title, footer, parts, sorted(targets), page)

    def chapter_pages(self, parts):
        """The tab and the foot of each chapter. The tabs go down the edge, nearer to each other when they are many."""
        chapters = [part for part in parts if part.tab]
        room = HEIGHTS[self.paper] - PAGE_BOTTOM - TAB_HEIGHT - TAB_TOP
        step = min(TAB_STEP, room / max(len(chapters) - 1, 1))
        colors = dict(sibling("brand_profile").base_colors(), **(self.brand.variables if self.brand else {}))
        rules = []
        for at, part in enumerate(chapters):
            size = {1: 13, 2: 13, 3: 10}.get(len(part.tab), 8)
            rules.append("@page %s{ margin-top:0; @bottom-center{ content:%s; font:600 8pt Figtree,Arial,sans-serif; color:%s; } "
                         "@right-top{ content:%s; background:%s; color:%s; font:600 %dpt Outfit,Arial,sans-serif; width:8.5mm; height:%dmm; "
                         "margin-left:-8.5mm; margin-top:%.1fmm; text-align:center; vertical-align:middle; } } .%s{ page:%s; }" % (
                             part.key, engine.css_string(clipped(part.name)), colors["deep"], engine.css_string(part.tab), colors["hi"],
                             colors["deep"], size, TAB_HEIGHT, TAB_TOP + at * step, part.key, part.key))
        return "\n".join(rules)

    def resolve(self, markup, numbers):
        """The markup with its page numbers; “?” while they are not known."""
        def fill(found):
            name = found.group(1)
            if not name.startswith("places:"):
                return str(numbers.get(name, "?"))
            by_page = {}
            for number in map(int, name[7:].split(",")):
                by_page.setdefault(numbers.get(self.keys[number], "?"), []).append(number)
            return '<span class="places">%s</span>' % "".join("<span>%s</span><span>%s</span>" % (
                self.codes(group), page) for page, group in by_page.items())
        return PAGE_MARK.sub(fill, markup)
