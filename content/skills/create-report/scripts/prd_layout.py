"""Turn a requirement document read by prd_reader.py into the markup of its two PDFs.

prd_annexes.py writes what each annex holds and prd_crossing.py what each area lacks, the page of its counts and the
annex of its codes, with the pieces of the layout here.

Standard library only; it reads the assets of the skill and prints nothing. Every text of the document goes
through `inline` or `whole`, which escape it. A page number is not known until the browser prints, so the
markup carries a mark that `resolve` replaces: \\x02 and \\x03 around an id, characters the reader removes
from every document.
"""

import html
import json
import re
import textwrap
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


links = sibling("prd_links")
reader = links.reader
report = sibling("print_report")
annexes = sibling("prd_annexes")
crossing = sibling("prd_crossing")
tables = sibling("prd_tables")
letters = sibling("letter_widths")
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
CHAPTER_NAME, VERSION = 60, 35  # millimeters that the name of a chapter and the version may take at the foot of a page
EDGE, GAP = 17, 6  # millimeters beside the text of a page, and between two texts of its foot

HEIGHTS = {"letter": 279.4, "a4": 297}  # millimeters
TAB_TOP, TAB_HEIGHT, TAB_STEP = 52, 11, 11.4  # millimeters
PAGE_BOTTOM = 16

ISO_DATE = re.compile(r"(?<![\w/-])([0-9]{4})-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])(?![\w/-])")
CODE = re.compile(r"\bR([0-9]{1,9})\b")
AS_WRITTEN = re.compile(r"(`[^`]+`|\]\([^)\s]*\)|https?://\S+)")  # code and addresses: a date in them is part of a name
CHANGE_KIND = re.compile(r"^(?:[-*+]\s+)?\*{0,2}([^:*`]{2,42}?)\*{0,2}:\*{0,2}\s+(.+)$", re.DOTALL)
PAGE_MARK = re.compile("\x02([^\x02\x03]*)\x03")
ITEM_MARK = re.compile(r"(<li)>(\x02line:[0-9]+\x03)")
FIRST_TAG = re.compile(r"<[a-z0-9]+")
SPELLED_LINK = re.compile(r'<a (href="(?:https?://)?([^"]+?)/?">(?:https?://)?\2/?</a>)')  # its text is its address


class Part(NamedTuple):
    """A run of pages that starts on a page of its own and has its own spacing."""
    key: str
    name: str
    markup: str
    tab: str = ""  # with a tab, the part is a chapter: a band at its start and its name at the foot
    first_page: str = ""  # the id of what should end on its first page
    banded: bool = False  # it starts with a band, as a chapter, and has no tab

    @property
    def is_chapter(self):
        return bool(self.tab) or self.banded


class Booklet(NamedTuple):
    """One of the two PDFs."""
    title: str
    footer: str
    parts: List[Part]
    targets: List[str]  # the ids whose page the markup or the spacing needs
    turns: List[str]  # the ids that end their page when they fall below its middle
    page: Callable  # page(levels, numbers, turned, script): the whole page to print; `turned` are the ids of `turns` that end
    # theirs, and with a script it is the copy that is measured


def drop_unsafe_links(text):
    """A link that points to anything but the web or a mail address becomes its text and its target, which a PDF cannot open.

    The target of a link inside the document, or one its text already says, adds nothing. Code stays as it is.
    """
    code = re.findall(r"`[^`]+`", text)
    with_code = lambda piece: re.sub("\x00([0-9]+)\x00", lambda found: code[int(found.group(1))], piece)

    def spelled(label, target, link):
        if markdown.SAFE_LINK.match(target):
            return link
        if target.startswith("#") or with_code(label).strip("*_`") == target:
            return label
        return "%s (%s)" % (label, target if "`" in target else "`%s`" % target)

    marks = map("\x00%d\x00".__mod__, range(len(code)))
    return with_code(markdown.linked(re.sub(r"`[^`]+`", lambda _: next(marks), text), spelled))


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


def plain(title):
    """A title where nothing but text can stand, such as the margin of a page: its links and marks become their text, those without a pair too."""
    markup = markdown.inline(markdown.linked(title, lambda label, target, link: label))
    return reader.flat(html.unescape(re.sub(r"<[^>]+>", "", markup)).replace("**", "").replace("`", ""))


def capital(text):
    return text[:1].upper() + text[1:]


def letter(at):
    """A, B … Z, AA, AB …"""
    return (letter(at // 26 - 1) if at > 25 else "") + chr(65 + at % 26)


class Layout:
    """The two PDFs of one document. `files` are their names, the main one first, and `linked_to` its links, when they were given."""

    def __init__(self, prd, themes, loose, brand, files, paper, linked_to=None):
        self.prd, self.brand, self.files, self.paper, self.links = prd, brand, files, paper, linked_to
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
        """Link the code of each rule that stands in the same PDF, and keep each figure on the line of its unit; code spans and other
        links stay as they are."""
        inside, out = 0, []
        for piece in re.split(r"(<[^>]+>)", markup):
            if re.match(r"</?(?:a|code)\b", piece):
                inside += -1 if piece.startswith("</") else 1
            elif not inside and not piece.startswith("<"):
                piece = CODE.sub(lambda found: '<a href="#%s">%s</a>' % (self.keys[int(found.group(1))], found.group())
                                 if int(found.group(1)) in self.linked else found.group(), report.UNIT.sub("\\1\u00a0", piece))
            out.append(piece)
        return SPELLED_LINK.sub(r'<a class="spelled" \1', "".join(out))

    def inline(self, text):
        return self.link_codes(markdown.inline(drop_unsafe_links(reader.flat(text))))

    @staticmethod
    def at(line):
        """The mark of the line of the document an element comes from; only the copy that is measured shows it."""
        return "\x02line:%d\x03" % line if line else ""

    def convert(self, text, line=0):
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
        markup = tables.fitted(markup, letters.ems)
        markup = self.link_codes(ITEM_MARK.sub(r"\1\2>", markup))
        return FIRST_TAG.sub(lambda tag: tag.group() + self.at(line), markup, count=1)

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

    def whole(self, source, longest=LONG_TEXT, lead=False, listed=True, line=0):
        """A text of the document: what is long goes one sentence per line, without changing a word.

        `source` is a list of blocks, or a text whose blocks all come from `line`.
        """
        out, items = [], []
        found = source if isinstance(source, list) else [block._replace(line=line) for block in reader.blocks(source.split("\n"), 1)]
        for block in found + [None]:
            if block and block.kind == "item":
                block = self.item_apart(block, longest)
                first, *others = block.text.split("\n")
                first = markdown.ITEM.sub(lambda item: "%s%s %s%s" % (item.group(1), item.group(2), self.at(block.line), item.group(3)), first)
                items.append(block._replace(text="\n".join([first] + others)))
                continue
            if items:
                out.append(self.convert(reader.join(items)))
                items = []
            if block is None:
                break
            parts = self.apart(reader.flat(block.text), longest) if block.kind == "text" else []
            if parts and not listed:
                out += ["<p%s>%s</p>" % (self.at(block.line), self.inline(part)) for part in parts]
            elif parts:
                if lead:
                    out.append("<p%s>%s</p>" % (self.at(block.line), self.inline(parts.pop(0))))
                out.append("<ul%s>%s</ul>" % (self.at(block.line), "".join("<li>%s</li>" % self.inline(part) for part in parts)))
            else:
                out.append(self.convert(block.text, block.line))
        return "".join(out)

    def rule_text(self, rule, lead=False):
        return self.whole(rule.body, LONG_RULE, lead)

    def item_text(self, item):
        """The text of an item, its bold start included."""
        body = "**%s** %s" % (item.head, item.body) if item.head else item.body
        return "\n\n".join(part for part in (body.strip(), item.nested) if part)

    def codes(self, numbers):
        return self.link_codes(html.escape(runs(numbers, self.labels["to"])))

    # Pieces.

    def heading(self, name, key="", count=None, level=2, line=0):
        return "<h%d%s%s>%s%s</h%d>" % (level, ' id="%s"' % key if key else "", self.at(line), html.escape(name),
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

    def entry(self, margin, body, key="", classes="", line=0):
        """A code in the margin and its text."""
        return '<div class="entry %s"%s%s><div class="entry-margin">%s</div><div class="entry-text">%s</div></div>' % (
            classes, ' id="%s"' % key if key else "", self.at(line), margin, body)

    def band(self, tab, name, line, side=""):
        return ('<header class="chapter-band%s"><b class="chapter-number">%s</b><div><h1>%s</h1><p>%s</p></div>%s</header>' % (
            "" if side else " wide", html.escape(tab), html.escape(name), line, side))

    def section_head(self, name, key="", side="", count=None, line=0):
        if not name and not side:
            return ""
        return '<div class="section-head"%s>%s%s</div>' % (
            ' id="%s"' % key if key else "", self.heading(name, count=count) if name else "", "<span%s>%s</span>" % (self.at(line), side) if side else "")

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
        line = next((self.prd.lines[key] for key in ("version", "state", "date", "owner", "issuer") if key in self.prd.lines), 0)
        return '<div class="masthead">%s<p%s>%s</p></div>' % (logo, self.at(line), "<br>".join(line for line in lines if line))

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
        title, problem = self.cover_title(), self.prd.problem
        first = reader.sentences(reader.flat(problem[0].text))[0] if problem and problem[0].kind == "text" else ""
        out = ['<header class="cover">', self.art(), self.masthead(),
               '<h1 class="%s"%s>%s</h1>' % (report.title_class(len(title), False), self.at(self.prd.lines["title"]), self.inline(title)),
               '<p class="cover-text"%s>%s</p>' % (self.at(problem[0].line), self.inline(first)) if first else ""]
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
            holds = set(question.holds)
            held = [rule for rule in self.live if rule.number in holds]
            if held:
                covered.update(rule.number for rule in held)
                waits = any(rule.kind == "to-decide" for rule in held)
                rows.append(((min(PRIORITIES.index(rule.priority) for rule in held), not waits), question.head, question.who,
                             [rule.number for rule in held], self.question_key(question), question.line))
        rows += [((PRIORITIES.index(rule.priority), False), reader.flat(rule.text), rule.who, [rule.number], "", rule.line)
                 for rule in self.live if rule.kind == "to-decide" and rule.number not in covered]
        if not rows:
            return ""
        out = []
        for (order, _), text, who, numbers, key, line in sorted(rows, key=lambda row: row[0]):
            priority = PRIORITIES[order]
            where = ' <span class="where">%s</span>' % " · ".join(
                part for part in (key.split("-", 1)[1] if key and not key.startswith("question-n") else "", self.page_of(key))
                if part) if key else ""
            out.append('<tr%s><td class="status"><span class="state%s">%s</span></td><td>%s%s</td><td>%s</td><td>%s</td></tr>' % (
                self.at(line), PRIORITY_STATE.get(priority, ""), priority or "—", self.inline(reader.sentences(text)[0]), where,
                self.inline(capital(who)) if who else '<span class="state warn">%s</span>' % self.labels["noOwner"], self.places(numbers)))
        labels = self.labels
        return ('%s<table class="pending"><thead><tr><th>%s</th><th>%s</th><th>%s</th><th><span class="places"><span>%s</span><span>%s</span>'
                '</span></th></tr></thead><tbody>%s</tbody></table><p class="note">%s</p><i class="part-end" id="end-pending"></i>' % (
                    self.heading(labels["pending"], "pending", self.count("decisions", len(rows))), labels["priority"], labels["decision"], labels["whoAnswers"],
                    labels["rules"], labels["pageColumn"], "".join(out),
                    " ".join("<b>%s:</b> %s" % tuple(pair) for pair in labels["priorities"])))

    def latest(self):
        """The entry of the latest version, or None: with fewer than two versions there is nothing to compare. Entries without a number go by their date."""
        versions = [version for version in self.prd.versions if version.changes]
        order = lambda version: ([int(part) for part in version.number.split(".") if part] or [0], version.date)
        return max(versions, key=order) if len(self.prd.versions) > 1 and versions else None

    @staticmethod
    def first_words(texts, words):
        """The first texts that fit in the room of a change after `words` of them; the first one of all always does."""
        kept = []
        for text in texts:
            words += len(text.split())
            if words > CHANGE_WORDS and (kept or words > len(text.split())):
                break
            kept.append(text)
        return kept

    def changes(self):
        latest = self.latest()
        if latest is None:
            return ""
        rows = []
        for change in latest.changes:
            found = CHANGE_KIND.match(change)
            kind, text = found.groups() if found else ("", re.sub(r"^[-*+]\s+", "", change))
            own, _, nested = text.partition("\n") if change.startswith(tuple("-*+")) else (reader.flat(text), "", "")
            parts, under = reader.sentences(reader.flat(own)), reader.blocks(textwrap.dedent(nested).split("\n"), 1)
            kept = self.first_words(parts, 0)
            below = self.first_words([block.text for block in under], len(" ".join(kept).split())) if len(kept) == len(parts) else []
            rows.append("<li%s>%s%s%s</li>" % (self.at(latest.line), "<b>%s:</b> " % self.inline(self.dated(kind)) if kind else "",
                                               self.inline(self.dated(" ".join(kept))), self.convert(self.dated(reader.join(under[:len(below)])))))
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
        if rest:
            groups.append(self.contents_group('<p class="contents-theme plain"><span>%s</span></p>' % self.labels["restOfDocument"],
                                              [line(name, "\x02%s\x03" % key, key) for key, name in rest]))
        if annexes:
            groups.append(self.contents_group('<p class="contents-theme plain"><span>%s</span></p>' % html.escape(
                self.label("inAnnexes", file=self.files[1])), [line(name, page) for name, page in annexes]))
        if not groups:
            return ""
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
        """Goals beside their measures when both carry the same codes; otherwise a list of each. The place of a measure in a list is no code."""
        prd, labels = self.prd, self.labels
        codes = [goal.code for goal in prd.goals]
        table = prd.metric_table
        measured = [(metric.code, [self.whole(self.item_text(metric), 1000, line=metric.line)]) for metric in prd.metrics]
        if table:
            measured += [(row[0].strip("*` ."), [self.inline(cell) for cell in row[1:]]) for row in table.rows if row]
        paired = measured and all(codes) and len(set(codes)) == len(codes) and all(code in codes for code, _ in measured) and not (
            table and prd.metrics) and not any(metric.code.isdigit() for metric in prd.metrics)
        if not paired:
            out = self.plain_list(prd.goals, labels["goalsAlone"], "goals", prd.lines.get("goals", 0))
            metrics = self.plain_list(prd.metrics, labels["metrics"], "metrics", prd.lines.get("success metrics", 0))
            if table:
                metrics = (metrics or self.heading(labels["metrics"], "metrics", line=prd.lines["success metrics"])) + self.grid(table)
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
                rows.append("<tr%s>%s%s</tr>" % (self.at(goal.line), start, "".join("<td>%s</td>" % cell for cell in cells)))
        return '%s<table class="goals columns-%d"><thead><tr><th></th><th>%s</th>%s</tr></thead><tbody>%s</tbody></table>' % (
            self.heading(labels["goals"], "goals", line=prd.lines["goals"]), len(heads), labels["goal"],
            "".join("<th>%s</th>" % self.inline(head) for head in heads), "".join(rows))

    def grid(self, table):
        width = max([len(table.head)] + [len(row) for row in table.rows])
        line = lambda tag, row: "<tr>%s</tr>" % "".join("<%s>%s</%s>" % (tag, self.inline(cell), tag) for cell in row + [""] * (width - len(row)))
        return "<table%s><thead>%s</thead><tbody>%s</tbody></table>" % (self.at(table.line), line("th", table.head), "".join(line("td", row) for row in table.rows))

    def plain_list(self, items, name, key, line):
        """A list of the document with its count, its codes in the margin when it has them."""
        if not items:
            return ""
        out = self.heading(name, key, len(items), line=line)
        if any(item.code for item in items):
            return out + "".join(self.entry('<span class="code">%s</span>' % html.escape(item.code), self.whole(self.item_text(item)), classes="short", line=item.line)
                                 for item in items)
        return out + '<div class="two-columns"><ul>%s</ul></div>' % "".join(
            "<li%s>%s</li>" % (self.at(item.line), self.whole(self.item_text(item), 1000)) for item in items)

    def stories(self):
        items = self.prd.stories
        if not items:
            return ""
        coded = any(item.code for item in items)
        return self.heading(self.labels["stories"], "stories", len(items), line=self.prd.lines["user stories"]) + "".join(self.entry(
            '<span class="code">%s</span>' % html.escape(item.code), self.whole(self.item_text(item)) + (
                '<p class="beside">%s</p>' % self.codes(item.refs) if item.refs else ""), classes="short" if coded else "short no-code", line=item.line)
            for item in items) + '<i class="part-end" id="end-stories"></i>'

    def reading(self):
        """How to read the rules of this PDF. What the document says about its own order goes to the annexes."""
        chip = lambda name, extra: '<span class="state%s">%s</span>' % (extra, self.labels[name])
        return self.heading(self.labels["reading"], "reading") + "<p>%s</p>" % self.label(
            "readingText", assumption=chip("stateAssumption", ""), toDecide=chip("stateToDecide", " warn"))

    def terms(self):
        if not self.prd.terms:
            return ""
        return '%s<div class="two-columns terms-list">%s</div>' % (self.heading(self.labels["terms"], "terms"), "".join(
            '<div class="term"%s>%s</div>' % (self.at(term.line), self.whole(self.item_text(term), 1000)) for term in self.prd.terms))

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
            beside.append(self.inline(self.dated(rule.state_rest)))
        if rule.verdict_kind == "contradicts":
            beside.append("<b>%s</b> %s" % (self.labels["contradicts"], self.inline(self.dated(rule.verdict_rest))))
        text = self.rule_text(rule, lead=True)
        if source != shared:
            own = '<span class="source%s">%s</span>' % (" long" if len(source) > 60 else "", self.inline(self.dated(source)) or self.labels["noSource"])
            last = re.search(r"</p>$|</li></ul>$|</li>\n</ul>$", text)
            text = text[:last.start()] + '<span class="gap"> </span>' + own + last.group() if last else text + "<p>%s</p>" % own
        state = self.state(rule)
        margin = '<span class="code">%s</span><span class="priority">%s</span>%s' % (
            rule.code, rule.priority, '<span class="state-line">%s</span>' % state if state else "")
        return self.entry(margin, text + ('<p class="beside">%s</p>' % " · ".join(beside) if beside else ""), rule.key, line=rule.line)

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
            out.append(self.section_head(name, self.section_key(at, spot), self.inline(self.dated(shared)),
                                         line=next((rule.line for rule in section.rules if self.short_source(rule) == shared), 0)))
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
                classes="" if coded else "no-code", line=item.line) for item in groups[at]]
        return "".join(out) + self.untested()

    def tested(self):
        """The rules a criterion cites, in its parenthesis or in its text."""
        return {number for item in self.prd.criteria for number in list(item.refs) + reader.cited(self.item_text(item), self.numbers)}

    def by_theme(self):
        """What each area has and lacks of each theme."""
        deciders = {}
        for question in self.prd.questions:
            for number in question.holds if question.who else ():
                deciders.setdefault(number, []).append(question.who)
        deciders.update((rule.number, [rule.who]) for rule in self.live if rule.who)
        return links.rows(self.themes, self.links, self.tested(), deciders)

    def crossing(self, listed_annexes):
        """What each area lacks, by theme."""
        rows = self.by_theme()
        silent = [(plain(theme), number) for theme, number in self.links.tickets.silent] if self.links.tickets else []
        return crossing.page(self, rows, links.total(rows), silent, [name for name, _ in listed_annexes])

    def gaps(self):
        """The codes behind each count of what the areas lack."""
        rows = self.by_theme()
        return crossing.gaps(self, rows, links.total(rows))

    def untested(self):
        missing = sorted(self.numbers - self.tested())
        if not missing:
            return ""
        rows = []
        for at, theme in enumerate(self.themes):
            own = [number for number in missing if self.theme_of[number] == at]
            if own:
                rows.append("<tr><td>%s</td><td>%s</td></tr>" % (html.escape(theme.name), self.places(own)))
        return '%s<p class="note">%s</p><table class="untested"><thead><tr><th>%s</th><th><span class="places"><span>%s</span><span>%s</span></span></th></tr></thead><tbody>%s</tbody></table>' % (
            self.section_head(self.labels["untested"], "untested", count=sum(rule.number in missing for rule in self.live)), self.labels["untestedNote"], self.labels["theme"],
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
                    "question" if coded else "question no-code", item.line))
        return "".join(out)

    def main(self, listed_annexes):
        """The main PDF. `listed_annexes` are the names of the annexes and their pages in the other one."""
        labels, prd = self.labels, self.prd
        self.linked = self.numbers
        areas = [Part("crossing", labels["crossing"], self.crossing(listed_annexes), first_page="end-crossing", banded=True)] if self.links and self.themes else []
        chapters = [Part("theme-%d" % (at + 1), theme.name, self.theme(at, theme), str(at + 1)) for at, theme in enumerate(self.themes)]
        rest = []
        if prd.criteria:
            rest.append(Part("criteria", labels["criteria"], self.criteria(), self.tab(prd.criteria, "criteriaTab")))
        if prd.questions:
            rest.append(Part("questions", labels["questions"], self.questions(), self.tab(prd.questions, "questionsTab")))
        opening = [("problem", labels["problem"], self.heading(labels["problem"], "problem", line=prd.lines["problem"]) + self.whole(prd.problem, listed=False) if prd.problem else ""),
                   ("goals", "", self.goals()), ("non-goals", labels["nonGoals"], self.plain_list(prd.non_goals, labels["nonGoals"], "non-goals", prd.lines.get("non-goals", 0))),
                   ("stories", labels["stories"], self.stories()),
                   ("reading", labels["reading"], self.reading() if self.live else ""), ("terms", labels["terms"], self.terms())]
        listed = []
        for key, name, markup in opening:
            for found in re.findall(r'<h2 id="(goals|metrics)"[^>]*>(.*?)(?: <span|</h2>)', markup) if key == "goals" else [(key, name)] * bool(markup):
                listed.append((found[0], html.unescape(found[1])))
        listed += [(part.key, part.name) for part in areas + rest if part.key != "questions"]
        listed += [("untested", labels["untested"])] if rest and 'id="untested"' in rest[0].markup else []
        listed += [(part.key, part.name) for part in rest if part.key == "questions"]
        pending = self.pending()
        parts = [Part("cover", prd.title, self.cover() + pending + self.changes(), first_page="end-pending" if pending else ""),
                 Part("opening", labels["contents"], self.contents([part.key for part in chapters], listed, listed_annexes)
                      + ('<i class="part-end\x02turn:end-contents\x03" id="end-contents"></i>' if any(markup for _, _, markup in opening) else "")
                      + "".join(markup for _, _, markup in opening))]
        return self.booklet(plain(prd.title), [part for part in parts if part.markup] + areas + chapters + rest)

    # The annexes. prd_annexes.py writes what each one holds.

    def annexes(self, unplaced):
        """The PDF of the annexes and the name of each one. `unplaced` is the text that stands nowhere else."""
        labels = self.labels
        self.linked = {rule.number for rule in self.cancelled} - self.numbers
        parts, listed = [], []
        for at, (name, line, markup) in enumerate(annexes.contents(self, unplaced)):
            key = "annex-" + letter(at).lower()
            full = self.label("annex", letter=letter(at), name=plain(name))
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
        targets, turns = set(), []
        for name in PAGE_MARK.findall(markup):
            if name.startswith("turn:"):
                turns.append(name[5:])
            elif name.startswith("line:"):
                continue
            elif name.startswith("pages:"):
                targets.update(name[6:].split(","))
            elif not name.startswith("places:"):
                targets.add(name)
            else:
                targets.update(self.keys[int(number)] for number in name[7:].split(","))
        targets.update(turns + [part.key for part in parts])
        targets.update("end-" + part.key for part in parts)
        targets.update(part.first_page for part in parts if part.first_page)
        version = self.prd.meta.get("version")
        footer = self.footer(plain(self.prd.title), " · " + self.label("version", number=version) if version else "", parts)
        styles = [(engine.ASSETS / "prd.css").read_text(encoding="utf-8"), self.chapter_pages(parts)]
        variables = dict(self.brand.variables if self.brand else {}, code=max(
            [len(rule.code) for rule in self.prd.rules] + [len(item.code) for item in self.prd.criteria + self.prd.questions] + [3]))

        def page(levels, numbers, turned=(), script=""):
            body = "".join('<section id="%s" class="prd-part %s%s">%s<i class="part-end" id="end-%s"></i></section>' % (
                part.key, "chapter " + part.key if part.is_chapter else part.key + "-part",
                " tight-%d" % levels[part.key] if levels.get(part.key) else "", part.markup, part.key) for part in parts)
            return engine.page_html(self.resolve(body, numbers, turned, bool(script)), self.prd.lang, title, footer, self.paper, FORMAT, 0,
                                    variables, sorted(targets), script, styles=styles)
        return Booklet(title, footer, parts, sorted(targets), turns, page)

    @staticmethod
    def chapter_name(part):
        return letters.cut(part.name, CHAPTER_NAME, 600, 8)

    def footer(self, title, version, parts):
        """The title and the version in the room that the name of a chapter leaves, in the middle of the foot, on one line."""
        middle = max([letters.width(self.chapter_name(part), 600, 8) for part in parts if part.is_chapter] + [0])
        version = letters.cut(version, VERSION, 500, 8)
        room = float(engine.PAPERS[self.paper][1][:-2]) / 2 - EDGE - middle / 2 - GAP
        return letters.cut(title, room - letters.width(version, 500, 8), 500, 8) + version

    def chapter_pages(self, parts):
        """The tab and the foot of each chapter. The tabs go down the edge, nearer to each other when they are many."""
        chapters, tabs = [part for part in parts if part.is_chapter], [part for part in parts if part.tab]
        room = HEIGHTS[self.paper] - PAGE_BOTTOM - TAB_HEIGHT - TAB_TOP
        step = min(TAB_STEP, room / max(len(tabs) - 1, 1))
        colors = dict(sibling("brand_profile").base_colors(), **(self.brand.variables if self.brand else {}))
        rules = []
        for part in chapters:
            rules.append("@page %s{ margin-top:0; @bottom-center{ content:%s; font:600 8pt Figtree,Arial,sans-serif; color:%s; } } .%s{ page:%s; }" % (
                part.key, engine.css_string(self.chapter_name(part)), colors["deep"], part.key, part.key))
        for at, part in enumerate(tabs):
            size = {1: 13, 2: 13, 3: 10}.get(len(part.tab), 8)
            rules.append("@page %s{ @right-top{ content:%s; background:%s; color:%s; font:600 %dpt Outfit,Arial,sans-serif; width:8.5mm; height:%dmm; "
                         "margin-left:-8.5mm; margin-top:%.1fmm; text-align:center; vertical-align:middle; } }" % (
                             part.key, engine.css_string(part.tab), colors["hi"], colors["deep"], size, TAB_HEIGHT, TAB_TOP + at * step))
        return "\n".join(rules)

    def resolve(self, markup, numbers=(), turned=(), with_lines=False):
        """The markup with its page numbers, “?” while they are not known, and the lines of the document when asked for."""
        numbers = dict(numbers)

        def fill(found):
            name = found.group(1)
            if name.startswith("line:"):
                return ' data-line="%s"' % name[5:] if with_lines else ""
            if name.startswith("turn:"):
                return " page-turn" if name[5:] in turned else ""
            if name.startswith("pages:"):
                first, last = (str(numbers.get(key, "?")) for key in name[6:].split(","))
                pages = self.label("pageShort", page=first) if first == last else self.label("pagesShort", first=first, last=last)
                return html.escape(pages).replace(" ", "\u00a0")
            if not name.startswith("places:"):
                return str(numbers.get(name, "?"))
            by_page = {}
            for number in map(int, name[7:].split(",")):
                by_page.setdefault(numbers.get(self.keys[number], "?"), []).append(number)
            return '<span class="places">%s</span>' % "".join("<span>%s</span><span>%s</span>" % (
                self.codes(group), page) for page, group in by_page.items())
        return PAGE_MARK.sub(fill, markup)
