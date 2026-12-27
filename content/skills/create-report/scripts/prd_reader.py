"""Read a requirement document in PRD format, and the file that groups its rules, as data.

Standard library only; it reads text and prints nothing. The document belongs to its owner, who may have
left errors in it, so no error stops the reading: what the format does not name comes back in `notes`,
`unknown` or `unplaced`, and every text is the Markdown as it was written. A JSON file, such as that of the
themes, is written for the program, so any error in it raises InputError.
"""

import importlib.util
import json
import re
import sys
from collections import Counter
from pathlib import Path
from typing import Dict, List, NamedTuple, Optional, Tuple

SKILLS = Path(__file__).resolve().parents[2]


def load(path):
    """Load a module by path: `python3 -I` puts no script folder on the import path."""
    spec = importlib.util.spec_from_file_location("hive_" + path.stem, str(path))
    module = importlib.util.module_from_spec(spec)
    previous = sys.dont_write_bytecode
    try:
        sys.dont_write_bytecode = True  # an installed skill folder gains no __pycache__
        spec.loader.exec_module(module)
    finally:
        sys.dont_write_bytecode = previous
    return module


markdown = load(Path(__file__).resolve().with_name("markdown_subset.py"))
prd_format = load(SKILLS / "create-prd/scripts/check_prd.py")  # the names of the sections
coverage = load(SKILLS / "create-issue/scripts/check_coverage.py")  # how codes and ranges are written


class Block(NamedTuple):
    line: int
    kind: str  # heading, fence, quote, table, item or text
    text: str


class Item(NamedTuple):
    """An item of a list: `head` is its bold start and `body` the rest, both without its code and references."""
    line: int
    code: str
    refs: Tuple[int, ...]  # the rules it names as its own
    head: str
    body: str
    nested: str
    who: str = ""  # of a question: who answers it
    holds: Tuple[int, ...] = ()  # of a question: the rules it holds back


class Rule(NamedTuple):
    line: int
    code: str
    number: int
    key: str  # the code, or one of its own when the document repeats the code
    priority: str
    kind: str  # decided, assumption, to-decide, cancelled or unknown
    who: str
    cancelled_in: str
    replaced_by: Tuple[int, ...]
    state_rest: str  # what the state says and no other field holds
    text: str
    body: List[Block]  # the same text, with the line of each block
    source: str
    verdict: str
    verdict_kind: str  # contradicts, not-checked or other
    verdict_rest: str
    group: Tuple[str, str]  # the headings it stands under, when the document groups its rules


class Table(NamedTuple):
    line: int
    head: List[str]
    rows: List[List[str]]


class Version(NamedTuple):
    line: int
    title: str
    number: str
    date: str
    changes: List[str]
    raw: str


class Unknown(NamedTuple):
    line: int
    title: str
    text: str
    body: List[Block]  # the same text, with the line of each block


class Section(NamedTuple):
    name: str
    rules: List[Rule]


class Theme(NamedTuple):
    name: str
    sections: List[Section]


class Themes(NamedTuple):
    """What the file of themes says of the rules."""
    themes: List[Theme]  # with their live rules, in the order of the document
    loose: List[Rule]  # the live rules in none
    cancelled: List[int]  # the cancelled rules that a theme names


class Prd(NamedTuple):
    lang: str
    title: str
    meta: Dict[str, str]  # version, state, date, owner and issuer, those it has
    notes: List[Block]  # the text before the first section and before the first rule
    terms: List[Item]
    problem: List[Block]
    goals: List[Item]
    metrics: List[Item]
    metric_table: Optional[Table]
    non_goals: List[Item]
    stories: List[Item]
    rules: List[Rule]
    criteria: List[Item]
    questions: List[Item]
    versions: List[Version]
    unknown: List[Unknown]
    empty: List[Block]  # the titles of the sections with nothing under them
    unplaced: List[Block]
    pieces: List[Block]  # every block of the document, to check that each one was printed
    lines: Dict[str, int]  # where the title, each key of `meta` and each section of the format start


class InputError(Exception):
    """What is wrong in a file written for the program, as one message for the user."""


META = {"version": "version", "versión": "version", "state": "state", "status": "state", "estado": "state",
        "date": "date", "fecha": "date", "owner": "owner", "dueño": "owner", "dueña": "owner", "responsable": "owner",
        "issuer": "issuer", "company": "issuer", "emisor": "issuer", "empresa": "issuer"}
META_LINE = re.compile(r"^\*{0,2}([^\W\d_]+)\s*\*{0,2}:\*{0,2}\s*(.+)$", re.DOTALL)
TERMS = re.compile(r"(?i)^\W*(terms|glossary|definitions|términos|glosario|definiciones)\W*$")

STATES = (("decided", ("decided", "decidida", "decidido")), ("assumption", ("assumption", "supuesto")),
          ("to-decide", ("to decide", "por decidir")), ("cancelled", ("cancelled", "cancelada", "cancelado")))
RULE = re.compile(r"^[*_`]*(R([0-9]+))[*_`]*\s*(?:[·:.|–—-]\s*(.*))?$")
PRIORITY = re.compile(r"(?i)^(P[0-2])\b\s*(.*)$")
VERSION_OF = re.compile(r"(?i)\b(?:versi[oó]n\s*|v)([0-9][0-9.]*)")
# The words of “cancelled in version 2, replaced by R5” besides its version and its codes.
CANCEL_WORDS = re.compile(r"(?i)\b(?:in|en|versi[oó]n|by|por|is|and|y|e|replaced|replaces?|reemplazad[ao]|reemplazan?|l[ao]s?"
                          r"|v?[0-9][0-9.]*|R[0-9]+)\b|[\s.,;:()–—-]")
ANSWERS = re.compile(r"(?i)^(?:(.+?)\s+(?:answers?|decides?|responden?|deciden?)|(?:answers?|decides?|responden?|deciden?):?\s+(.+))$")
LABEL = r"(?i)^[*_]*(?:%s)[*_]*\s*:[*_]*\s*"
SOURCE, VERDICT = re.compile(LABEL % "source|fuente"), re.compile(LABEL % "verdict|veredicto")
WHO = re.compile(LABEL % "answers?|answered by|responden?")
HOLDS = re.compile(LABEL % "holds? back|blocks|detienen?|bloquean?")
RULES_OF = re.compile(r"(?i)(?:^|\s)[*_]*(?:rules?|reglas?)[*_]*\s*:[*_]*\s*(.+)$")
HOLDING = re.compile(r"(?i)\b(?:holds? back|blocks|detienen?|bloquean?)\b(?! no\b| none\b| nothing\b)")
NOT_HOLDING = re.compile(r"(?i)\b(?:no|not|never|nunca)\s+(?:longer\s+)?(?:holds? back|blocks?|detienen?|bloquean?)\b")
VERDICTS = (("contradicts", re.compile(r"(?i)^(?:contradicts|contradice)\b[\s.,;:–—-]*")),
            ("not-checked", re.compile(r"(?i)^(?:not checked|sin revisar)\b[\s.,;:–—-]*")))

OWN_CODE = re.compile(r"^([A-Z]{1,4}-?[0-9]+[a-z]?)(?:\s*\(([^()]*)\))?\s*(?:[.:·–—]|-\s|$)\s*")
LAST_CODES = re.compile(r"\s*\(([^()]*)\)\s*(\.?)\s*$")

SENTENCE_END = re.compile(r"(?<=[.?!…])([\"'”’»)*_]*)\s+(?=[\"'“‘«(*_`\[]*[A-ZÁÉÍÓÚÑÜ¿¡])")
ABBREVIATIONS = set("art arts no nos núm núms num fig figs vs mr mrs ms dr dra sr sra ing lic etc min max máx mín approx aprox "
                    "ej fr frac pág págs pp inc ltd st".split())
LAST_WORD = re.compile(r"([^\s(\[«“\"'*]*)\.$")  # of a sentence that ends in a period
INITIALS = re.compile(r"[A-Z]|[^\W\d_]{1,2}(?:\.[^\W\d_]{1,2})+")  # C.V., e.g., a.m.


# Markdown into blocks.

def blocks(lines, first):
    """The blocks of some lines, each one whole; an item of a list is a block. `first` is the number of the first line."""
    out, i = [], 0
    while i < len(lines):
        line, start = lines[i], i
        if not line.strip() or (markdown.RULE.match(line) and not markdown.opens_fence(line)):
            i += 1
            continue
        if markdown.opens_fence(line):
            kind, (_, i) = "fence", markdown.take_fence(lines, i)
        elif markdown.HEADING.match(line):
            kind, i = "heading", i + 1
        elif markdown.QUOTE.match(line):
            kind = "quote"
            while i < len(lines) and markdown.QUOTE.match(lines[i]):
                i += 1
        elif markdown.starts_table(lines, i):
            kind, i = "table", i + 2
            while i < len(lines) and lines[i].strip() and "|" in lines[i]:
                i += 1
        elif markdown.ITEM.match(line):
            _, i = markdown.take_list(lines, i)
            out += items_of(lines[start:i], first + start)
            continue
        else:
            kind, i = "text", i + 1
            while i < len(lines) and lines[i].strip() and not markdown.interrupts_paragraph(lines, i):
                i += 1
        out.append(Block(first + start, kind, "\n".join(lines[start:i]).strip()))
    return out


def items_of(lines, first):
    """One block per item of the list these lines hold, but for the ones with nothing after their marker."""
    indent = len(markdown.ITEM.match(lines[0]).group(1))
    starts = [at for at, line in enumerate(lines)
              if markdown.ITEM.match(line) and len(markdown.ITEM.match(line).group(1)) <= indent + 1]
    return [Block(first + start, "item", "\n".join(line[indent:] if not line[:indent].strip() else line
                                                   for line in lines[start:end]).rstrip())
            for start, end in zip(starts, starts[1:] + [len(lines)]) if len("\n".join(lines[start:end]).split(None, 1)) > 1]


def join(parts):
    """Blocks as one Markdown text: the items of a list stay together."""
    out = ""
    for before, block in zip([None] + parts, parts):
        out += ("" if before is None else "\n" if before.kind == block.kind == "item" else "\n\n") + block.text
    return out


def trimmed(lines):
    """Lines as one text without the blank ones at its end. The space that ends the last one stays: it makes a marker an item."""
    lines = list(lines)
    while lines and not lines[-1].strip():
        lines.pop()
    return "\n".join(lines).lstrip()


def flat(text):
    return " ".join(text.split())


def open_item(block):
    """The marker of an item, its own text on one line, and what nests under it."""
    lines = block.text.split("\n")
    _, marker, start = markdown.ITEM.match(lines[0]).groups()
    own, rest = [start], lines[1:]
    while rest and rest[0].strip() and not markdown.interrupts_paragraph([line.lstrip() for line in rest], 0):
        own.append(rest.pop(0))
    depth = min((len(line) - len(line.lstrip()) for line in rest if line.strip()), default=0)
    return marker, flat(" ".join(own)), trimmed(line[depth:] for line in rest)


# Codes and sentences.

def known_codes(text, known):
    """The rules a text names when it is nothing but codes and ranges, otherwise None."""
    numbers, ranges, rest, open_list = coverage.scan_citation(text)
    return within(numbers, ranges, known) if numbers and not rest and not open_list else None


def within(numbers, ranges, known):
    """The numbers named, and those of `known` inside the ranges."""
    return tuple(sorted(set(numbers) | {number for low, high in ranges for number in known if low < number < high}))


def cited(text, known):
    """Every rule a text names, by its code or inside a range."""
    found, at = set(), 0
    for code in coverage.ANY_CODE_RE.finditer(text):
        if code.start() >= at:
            numbers, ranges, rest, _ = coverage.scan_citation(text[code.start():])
            found.update(within(numbers, ranges, known))
            at = len(text) - len(rest) if rest else len(text)
    return sorted(found)


def is_whole(text):
    """Whether no bold, code, parenthesis or quotation is left open."""
    pairs = ("()", "[]", "«»", "“”")
    return text.count("**") % 2 == 0 and text.count("`") % 2 == 0 and all(text.count(a) == text.count(b) for a, b in pairs)


def sentences(text):
    """The sentences of a paragraph. Joined with a space they are the same text."""
    out, start = [], 0
    for end in SENTENCE_END.finditer(text):
        word = LAST_WORD.search(text, max(start, text.rfind(" ", 0, end.start())), end.start())
        short = word and end.start(1) == end.end(1) and (word.group(1).lower() in ABBREVIATIONS or INITIALS.fullmatch(word.group(1)))
        if not short and is_whole(text[start:end.end(1)]):
            out.append(text[start:end.end(1)].strip())
            start = end.end()
    return out + [text[start:].strip()]


# Items.

def read_item(block, known):
    marker, own, nested = open_item(block)
    bold = re.match(r"\*\*(.+?)\*\*\s*", own)
    head, body = (bold.group(1), own[bold.end():]) if bold else ("", own)
    found, code, refs = OWN_CODE.match(head or body), "", ()
    if found:
        lead, code = (head or body)[found.end():], found.group(1)
        refs = known_codes(found.group(2) or "", known) or ()
        if found.group(2) and not refs:
            lead = "(%s) %s" % (found.group(2), lead)
        if re.fullmatch("R[0-9]+", code):  # a criterion that carries the code of its rule has none of its own
            refs, code = tuple(sorted(set(refs) | {int(code[1:])})), ""
        late = None if bold else re.match(r"\*\*(.+?)\*\*\s*", lead)  # Q1. **Which one?**
        head, body = (lead, body) if bold else (late.group(1), lead[late.end():]) if late else ("", lead)
    elif marker[0].isdigit():
        code = marker[:-1]
    return Item(block.line, code, refs, head.strip(), body, nested)


def read_story(block, known):
    item = read_item(block, known)
    label = RULES_OF.search(item.body)
    refs = known_codes(label.group(1), known) if label else None
    return item._replace(refs=refs, body=item.body[:label.start()].strip()) if refs else item


def read_criterion(block, known):
    item = read_item(block, known)
    last = LAST_CODES.search(item.body)
    refs = known_codes(last.group(1), known) if last and last.start() else None
    if not refs:
        return item
    return item._replace(refs=tuple(sorted(set(item.refs) | set(refs))), body=item.body[:last.start()] + last.group(2))


def read_question(block, known):
    item = read_item(block, known)
    kept, who, holds = [], [], set()
    for sentence in sentences(item.body):
        label = HOLDS.match(sentence)
        codes = known_codes(sentence[label.end():], known) if label else None
        if WHO.match(sentence):
            who.append(WHO.sub("", sentence).rstrip(". "))
        elif codes:
            holds.update(codes)
        else:
            kept.append(sentence)
            verb = HOLDING.search(sentence)
            if verb and not NOT_HOLDING.search(sentence):
                holds.update(cited(sentence[verb.start():], known))
    head = item.head or (kept.pop(0) if kept else "")
    return item._replace(head=head, body=" ".join(kept).strip(), who="; ".join(who), holds=tuple(sorted(holds)))


# Rules.

def read_state(text, known):
    """The fields of a rule that its state gives."""
    kind, words = next(((kind, word) for kind, words in STATES for word in words if text.lower().startswith(word)), ("unknown", ""))
    rest = text[len(words):].strip(" .,;:")
    fields = {"kind": kind, "who": "", "cancelled_in": "", "replaced_by": (), "state_rest": rest}
    if kind == "to-decide":
        inner = re.fullmatch(r"\((.*)\)", rest)
        who = inner.group(1) if inner else rest
        answers = ANSWERS.match(who)
        fields.update(who=(answers.group(1) or answers.group(2)) if answers else who, state_rest="")
    elif kind == "cancelled":
        version = VERSION_OF.search(rest)
        fields.update(cancelled_in=version.group(1).rstrip(".") if version else "", replaced_by=tuple(cited(rest, known)),
                      state_rest=rest if CANCEL_WORDS.sub("", rest) else "")
    return fields


def read_rule(heading, found, body, key, group, known):
    code, number, rest = found.groups()
    parts = [part.strip() for part in (rest or "").split("·")]
    at = next((at for at, part in enumerate(parts) if PRIORITY.match(part)), None)
    priority, beside = PRIORITY.match(parts.pop(at)).groups() if at is not None else ("", "")
    state = read_state(" · ".join(part for part in parts if part), known)
    if beside:
        state["state_rest"] = " ".join(part for part in (beside, state["state_rest"]) if part)
    text, own = [], {}
    for block in body:
        words = open_item(block)[1:] if block.kind == "item" else ("", "")
        label = next((name for name, pattern in (("source", SOURCE), ("verdict", VERDICT)) if pattern.match(words[0])), None)
        if label and label not in own:
            own[label] = flat({"source": SOURCE, "verdict": VERDICT}[label].sub("", words[0]) + " " + words[1])
        else:
            text.append(block)
    verdict = own.get("verdict", "")
    kind, pattern = next(((kind, pattern) for kind, pattern in VERDICTS if pattern.match(verdict)), ("other", None))
    return Rule(line=heading.line, code=code, number=int(number), key=key, priority=priority.upper(), text=join(text), body=text,
                source=own.get("source", ""), verdict=verdict, verdict_kind=kind,
                verdict_rest=pattern.sub("", verdict) if pattern else verdict, group=group, **state)


def heading_of(block):
    level, text = markdown.HEADING.match(block.text).groups()
    return len(level), text


def rule_heading(block):
    found = RULE.match(heading_of(block)[1]) if block.kind == "heading" else None
    return found if found and heading_of(block)[0] > 2 else None


def read_rules(body):
    """The rules of a section, and the text that stands before the first rule of the section or of a heading."""
    known = {int(rule_heading(block).group(2)) for block in body if rule_heading(block)}
    groups = [heading_of(block)[0] for block in groupings(body)]
    top = min(groups, default=0)
    rules, notes, group, keys, at = [], [], ("", ""), {}, 0
    while at < len(body):
        block, found, at = body[at], rule_heading(body[at]), at + 1
        if found:
            start, level = at, heading_of(block)[0]
            while at < len(body) and (body[at].kind != "heading" or heading_of(body[at])[0] > level and not rule_heading(body[at])):
                at += 1
            keys[found.group(1)] = keys.get(found.group(1), 0) + 1
            key = found.group(1) + ("-%d" % keys[found.group(1)] if keys[found.group(1)] > 1 else "")
            rules.append(read_rule(block, found, body[start:at], key, group, known))
        elif block.kind == "heading":
            level, name = heading_of(block)
            group = (name, "") if level == top else (group[0], name)
        else:
            notes.append(block)
    return rules, notes, known


def groupings(body):
    """The headings among the rules that are no rule and stand in none."""
    level = 0
    for block in body:
        if rule_heading(block):
            level = heading_of(block)[0]
        elif block.kind == "heading" and (not level or heading_of(block)[0] <= level):
            level = 0
            yield block


def headed_themes(prd):
    """The live rules under the headings of the document; one theme without a name when it has none."""
    themes = {}
    for rule in prd.rules:
        if rule.kind != "cancelled":
            themes.setdefault(rule.group[0], {}).setdefault(rule.group[1], []).append(rule)
    return [Theme(name, [Section(*pair) for pair in sections.items()]) for name, sections in themes.items()]


# The whole document.

def read_version(block, known):
    _, own, nested = open_item(block)
    bold = re.match(r"\*\*(.+?)\*\*\s*(.*)$", own)
    title, rest = bold.groups() if bold else (own, "")
    number, date = VERSION_OF.search(title), re.search(r"\b[0-9]{4}-[0-9]{2}-[0-9]{2}\b", title + " " + rest)
    changes = [rest] if rest else []
    changes += [piece.text for piece in blocks(nested.split("\n"), 1)]
    return Version(block.line, title, number.group(1).rstrip(".") if number else "", date.group() if date else "", changes,
                   "\n\n".join(part for part in (rest, nested) if part))


def read_preamble(body, meta, notes, terms, places):
    """Fill the data of the document and their lines, its terms and its notes from the text before the first section."""
    in_terms = False
    for block in body:
        if block.kind in ("text", "heading") and TERMS.match(block.text):
            in_terms = True
            continue
        in_terms = in_terms and block.kind == "item"
        own = open_item(block)[1] if block.kind == "item" else ""
        found = META_LINE.match(own)
        name = META.get(found.group(1).lower()) if found else None
        if in_terms:
            terms.append(read_item(block, ()))
        elif name and name not in meta:
            meta[name], places[name] = found.group(2).strip(), block.line
        else:
            notes.append(block)


def language(titles):
    """Spanish when most known sections are named in it, otherwise English, the language of the keys of the format."""
    known = [title.replace("-", " ") == key.replace("-", " ") for title in titles
             for key, names in prd_format.EXPECTED_SECTIONS if title in names]
    return "es" if known.count(False) > known.count(True) else "en"


def normalized(title):
    return re.sub(r"\s+", " ", title.strip().lower().strip(":*"))


def read_prd(text, stem):
    """Read a whole document; `stem` is its title when it has none."""
    text = re.sub(r"[\x00-\x08\x0b-\x1f\x7f]", "", text.replace("\r\n", "\n").replace("\r", "\n"))
    lines = text.expandtabs(4).split("\n")
    pieces = blocks(lines, 1)
    starts = [block for block in pieces if block.kind == "heading" and heading_of(block)[0] == 2]
    parts = [([block for block in pieces if start.line < block.line < end], start, end) for start, end in
             zip(starts, [block.line for block in starts[1:]] + [len(lines) + 1])]
    known_names = {name: key for key, names in prd_format.EXPECTED_SECTIONS for name in names}
    known, unknown, places = {}, [], {}
    empty = [start for body, start, _ in parts if not body]
    for body, start, end in parts:
        if not body:
            continue
        key = known_names.get(normalized(heading_of(start)[1]))
        if key is None or key in known:
            unknown.append((Unknown(start.line, heading_of(start)[1], trimmed(lines[start.line:end - 1]), body), body))
        else:
            known[key], places[key] = body, start.line
    if "requirements" not in known:  # the rules under another name
        named = next((pair for pair in unknown if any(map(rule_heading, pair[1]))), None)
        if named:
            unknown.remove(named)
            known["requirements"], places["requirements"] = named[1], named[0].line

    first = [block for block in pieces if not starts or block.line < starts[0].line]
    title = next((block for block in first if block.kind == "heading" and heading_of(block)[0] == 1), None)
    places["title"] = title.line if title else 0
    meta, notes, terms = {}, [], []
    read_preamble([block for block in first if block is not title], meta, notes, terms, places)
    rules, intro, codes = read_rules(known.get("requirements", []))
    unplaced = []

    def items(key, read):
        """The items of a section; its other blocks have no place in the print."""
        unplaced.extend(block for block in known.get(key, []) if block.kind != "item")
        return [read(block, codes) for block in known.get(key, []) if block.kind == "item"]

    table = next((block for block in known.get("success metrics", []) if block.kind == "table"), None)
    metrics = items("success metrics", read_item)
    if table:
        unplaced.remove(table)
        rows = table.text.split("\n")
        table = Table(table.line, markdown.cells(rows[0]), [markdown.cells(row) for row in rows[2:]])
    return Prd(
        lang=language([normalized(heading_of(start)[1]) for start in starts]),
        title=heading_of(title)[1] if title else stem, meta=meta, notes=notes + intro, terms=terms,
        problem=known.get("problem", []), goals=items("goals", read_item), metrics=metrics, metric_table=table,
        non_goals=items("non-goals", read_item), stories=items("user stories", read_story), rules=rules,
        criteria=items("acceptance criteria", read_criterion), questions=items("open questions", read_question),
        versions=items("version history", read_version), unknown=[section for section, _ in unknown], empty=empty,
        unplaced=sorted(unplaced), pieces=pieces, lines=places)


# The files written for the program.

TEXT = ("text that is not empty", lambda value: isinstance(value, str) and bool(value.strip()))
YES_OR_NO = ("true or false", lambda value: isinstance(value, bool))
LIST = ("a list", lambda value: isinstance(value, list))
FILLED_LIST = ("a list that is not empty", lambda value: isinstance(value, list) and bool(value))


UNPRINTABLE = re.compile("[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f\ud800-\udfff]")


def unique_keys(pairs):
    """An object of a file; a key written twice would silently drop what the first holds."""
    keys = [key for key, _ in pairs]
    repeated = sorted({key for key in keys if keys.count(key) > 1})
    if repeated:
        raise InputError("the key %s is repeated in one object; write it once" % ", ".join(map(json.dumps, repeated)))
    return dict(pairs)


def unprintable(value, place):
    """Where a text of the data holds half a character or a control character other than a space; those are the marks of the layout."""
    if isinstance(value, str):
        found = UNPRINTABLE.search(value)
        return ["%s: it holds the character U+%04X, which is no text" % (place, ord(found.group()))] if found else []
    if isinstance(value, list):
        return [problem for at, one in enumerate(value, 1) for problem in unprintable(one, "%s, item %d" % (place, at))]
    if isinstance(value, dict):
        return [problem for key, one in value.items() for problem in
                unprintable(key, "a key of %s" % (place or "the file")) or unprintable(one, "%s, %s" % (place, key) if place else key)]
    return []


def refuse(name, problems):
    raise InputError("\n".join(["%s cannot be used:" % name] + ["- " + problem for problem in problems]))


def read_json(text, name):
    """The data of a JSON file. Raise InputError."""
    try:
        data = json.loads(text, object_pairs_hook=unique_keys)
        problems = unprintable(data, "")
    except InputError as error:
        refuse(name, [str(error)])
    except json.JSONDecodeError as error:
        refuse(name, ["it is not valid JSON: line %d, column %d: %s" % (error.lineno, error.colno, error.msg)])
    except (ValueError, RecursionError):
        refuse(name, ["it is not valid JSON"])
    if problems:
        refuse(name, problems)
    return data


def object_problems(value, place, keys, optional=()):
    """What is wrong with an object of a file. `keys` gives what each key must be; those of `optional` may be absent."""
    if not isinstance(value, dict):
        return ["%s: must be an object with %s" % (place, " and ".join(keys))]
    return ["%s: %s is not a key; allowed: %s" % (place, json.dumps(key, ensure_ascii=False), ", ".join(keys))
            for key in value if key not in keys] + [
        "%s: %s must be %s" % (place, key, words) for key, (words, is_right) in keys.items()
        if (key in value or key not in optional) and not is_right(value.get(key))]


def themes_problems(data):
    """What is wrong with the keys and types of a themes file."""
    problems = object_problems(data, "the file", {"themes": FILLED_LIST})
    for at, theme in enumerate(data["themes"] if not problems else [], 1):
        problems_here = object_problems(theme, "theme %d" % at, {"name": TEXT, "sections": FILLED_LIST})
        for spot, section in enumerate(theme["sections"] if not problems_here else [], 1):
            problems_here += object_problems(section, "theme %d, section %d" % (at, spot), {"name": TEXT, "rules": TEXT})
        problems += problems_here
    return problems


def cancelled_codes(rules):
    """Whether each code of the document is cancelled; one it repeats is live while any of its rules is."""
    live = {rule.number for rule in rules if rule.kind != "cancelled"}
    return {rule.number: rule.number not in live for rule in rules}


def read_themes(text, name, rules):
    """The themes of the file, checked against the rules of the document. Raise InputError."""
    data = read_json(text, name)
    problems = themes_problems(data)
    if problems:
        refuse(name, problems)
    cancelled = cancelled_codes(rules)
    place, themes = {}, []
    for theme in data["themes"]:
        sections = []
        for section in theme["sections"]:
            where = "“%s”, “%s”" % (theme["name"], section["name"])
            numbers, ranges, rest, open_list = coverage.scan_citation(section["rules"])
            if rest or open_list or not numbers:
                problems.append("%s: rules holds something that is no code or range: “%s”" % (where, flat(rest or section["rules"])[:60]))
            active, invalid = coverage.classify(numbers, ranges, cancelled)
            problems += ["%s: R%d is not a rule of the document" % (where, number)
                         for number in sorted(invalid) if number not in cancelled]
            times = Counter(number for number in numbers if number in cancelled)
            times.update(number for low, high in ranges for number in active if low < number < high)
            for number in sorted(times):
                if number in place or times[number] > 1:
                    problems.append("%s: R%d is repeated; it already stands in %s" % (where, number, place.get(number, where)))
                place.setdefault(number, where)
            sections.append(Section(section["name"].strip(), [rule for rule in rules if rule.number in active and rule.kind != "cancelled"]))
        themes.append(Theme(theme["name"].strip(), sections))
    if problems:
        refuse(name, problems)
    return Themes(themes, [rule for rule in rules if rule.kind != "cancelled" and rule.number not in place],
                  sorted(number for number in place if cancelled[number]))
