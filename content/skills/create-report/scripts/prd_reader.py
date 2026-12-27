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

STATES = [(kind, re.compile(r"(?i)(?:%s)\b" % words)) for kind, words in (
    ("decided", "decided|decidid[ao]"), ("assumption", "assumption|supuesto"), ("to-decide", "to decide|por decidir"),
    ("cancelled", "cancell?ed|cancelad[ao]"))]
RULE = re.compile(r"^[*_`]*([Rr]([0-9]{1,9}))(?![0-9])[*_`]*\s*(?:[·:.|–—-]\s*(.*))?$")
PRIORITY = re.compile(r"(?i)^(P[0-2])\b\s*(.*)$")
VERSION_OF = re.compile(r"(?i)\b(?:versi[oó]n\s*|v)([0-9]{1,9}(?:\.[0-9]{1,9})*)(?![0-9])")
VERSION_FIRST = re.compile(r"((?!(?:19|20)[0-9]{2}\b)[0-9]{1,9}(?:\.[0-9]{1,9})*)(?:\s*[·:|(–—]|\s-\s|\.\s|\.?$)")  # 3 · 2026-10-07; a year is none
# The words of “cancelled in version 2, replaced by R5” besides its version and its codes.
CANCEL_WORDS = re.compile(r"(?i)\b(?:in|en|versi[oó]n|by|por|is|and|y|e|replaced|replaces?|reemplazad[ao]|reemplazan?|l[ao]s?"
                          r"|R[0-9]+)\b|[\s.,;:()·–—-]")
ANSWERS = re.compile(r"(?i)^(?:(.+?)\s+(?:answers?|decides?|responden?|deciden?)|(?:answers?|decides?|responden?|deciden?):?\s+(.+))$")
LABEL = r"(?i)^[*_]*(?:%s)[*_]*\s*:[*_]*\s*"
SOURCE, VERDICT = re.compile(LABEL % "source|fuente"), re.compile(LABEL % "verdict|veredicto")
WHO_WORDS, HOLD_WORDS = "answers?|answered by|responden?", "holds? back|blocks|detienen?|bloquean?"
WHO, HOLDS = re.compile(LABEL % WHO_WORDS), re.compile(LABEL % HOLD_WORDS)
BEFORE_LABEL = re.compile(r"(?i)\s*[;,·|]\s*(?=[*_]*(?:%s|%s)[*_]*\s*:)" % (WHO_WORDS, HOLD_WORDS))
RULES_OF = re.compile(r"(?i)(?:^|\s)[*_]*(?:rules?|reglas?)[*_]*\s*:[*_]*\s*(.+)$")
HOLDING = re.compile(r"(?i)\b(?:%s)\b(?! no\b| none\b| nothing\b)" % HOLD_WORDS)
NOT_HOLDING = re.compile(r"(?i)\b(?:no|not|never|nunca)\s+(?:longer\s+)?(?:holds? back|blocks?|detienen?|bloquean?)\b")
# What starts another phrase after the codes that a question holds back, as in “blocks R1 until R7 is settled”.
OTHER_PHRASE = re.compile(r"(?i)\b(?:until|unless|because|since|when|while|if|hasta que|salvo|porque|cuando|mientras|si)\b")
VERDICTS = (("contradicts", re.compile(r"(?i)^(?:contradicts|contradice)\b[\s.,;:–—-]*")),
            ("not-checked", re.compile(r"(?i)^(?:not checked|sin revisar)\b[\s.,;:–—-]*")))
# Other ways to say that nobody compared the rule with the code. A name after them says something else, as in “pending orders are kept”.
AFTER = (r"(?=\s*(?:$|[.,;:(–—-])|\s(?:%syet|with|against|by|for|until|because|since|as|due|aún|todavía|con|contra|por|hasta|porque|ya que|debido)\b)")
NOT_COMPARED = re.compile(
    r"(?i)(?:(?:not|never)(?: yet)?(?: been)? (?:checked|compared|reviewed|verified)|to be (?:checked|compared|reviewed|verified)"
    r"|(?:aún |todavía )?(?:sin|por) (?:revisar|comparar|verificar)|(?:aún |todavía )?no (?:se ha )?(?:revisad|comparad|verificad)[oa])" + AFTER % "in|en|"
    + r"|(?:(?:pending|pendiente)(?: (?:review|de (?:revisar|revisión|comparar|verificar)))?|unchecked(?! (?:by|for)\b))" + AFTER % ""
    + r"|(?:n\.?/?a|s/d|tbd|none|ningun[oa]|[?–—-]+)[\s.]*$")

OWN_CODE = re.compile(r"^([A-Z]{1,4}-?[0-9]{1,9}[a-z]?)(?:\s*\(([^()]*)\))?\s*(?:[.:·–—]|-\s|$)\s*")
CODE_START = re.compile(r"(?<!\w)_{0,2}[Rr][0-9]")
LONG_NUMBER = re.compile(r"[0-9]{10,}")  # no code has so many digits, and Python reads no number of more than 4,300
DASH_ITEM = re.compile(r"(?m)^([ \t]*)-(?=[ \t])")
LAST_CODES = re.compile(r"\s*\(([^()]*)\)\s*(\.?)\s*$")

SENTENCE_END = re.compile(r"(?<=[.?!…])([\"'”’»)*_]*)\s+(?=[\"'“‘«(*_`\[]*[A-ZÁÉÍÓÚÑÜ¿¡])")
ABBREVIATIONS = set("art arts no nos núm núms num fig figs vs mr mrs ms dr dra sr sra ing lic etc min max máx mín approx aprox "
                    "ej fr frac pág págs pp inc ltd st".split())
LAST_WORD = re.compile(r"(?<![^\s(\[«“\"'*])([^\s(\[«“\"'*]*)\.$")  # of a sentence that ends in a period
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


def unwrapped(text):
    """The text without the marks around its first words, as in **decided** (Ana)."""
    return re.sub(r"^([*_]+)(?=\S)(.+?)(?<=\S)\1(?!\w)", r"\2", text)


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
    numbers, ranges, rest, open_list = coverage.scan_citation(LONG_NUMBER.sub("…", text))
    return tuple(sorted(set(numbers) | {number for low, high in ranges for number in known if low < number < high})
                 ) if numbers and not rest and not open_list else None


def cited(text, known):
    """Every rule a text names, by its code or inside a range. The dash that opens an item of a list joins no two codes."""
    text, found, at = DASH_ITEM.sub(r"\1;", LONG_NUMBER.sub("…", text)), set(), 0
    for start in CODE_START.finditer(text):
        if start.start() >= at:
            code = coverage.ITEM_RE.match(text, start.start())
            low, high = int(code.group(1)), int(code.group(2) or code.group(1))
            found.update({low, high}, (number for number in known if low < number < high))
            at = code.end()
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

def bold_start(text):
    """The bold start of a text, or nothing, and the rest."""
    bold = re.match(r"\*\*(.+?)\*\*\s*", text)
    return (bold.group(1), text[bold.end():]) if bold else ("", text)


def read_term(block):
    """A term has no code: what looks like one is its name."""
    _, own, nested = open_item(block)
    return Item(block.line, "", (), *bold_start(own), nested)


def read_item(block, known=None):
    """An item and its code. The rules it opens with go to `refs`, or stay in its text without `known`, the rules of the document."""
    marker, own, nested = open_item(block)
    head, body = bold_start(own)
    found, code, refs = OWN_CODE.match(head or body), "", ()
    if found:
        lead, code = (head or body)[found.end():], found.group(1)
        if known is not None:
            refs = known_codes(found.group(2) or "", known) or ()
        if found.group(2) and not refs:
            lead = "(%s) %s" % (found.group(2), lead)
        if known is not None and re.fullmatch("R[0-9]+", code):  # a criterion that carries the code of its rule has none of its own
            refs, code = tuple(sorted(set(refs) | {int(code[1:])})), ""
        head, body = (lead, body) if head else bold_start(lead)  # Q1. **Which one?**
    elif marker[0].isdigit():
        code = marker[:-1]
    return Item(block.line, code, refs, head.strip(), body, nested)


def read_story(block, known):
    item = read_item(block, known)
    label = RULES_OF.search(item.body)
    refs = known_codes(label.group(1), known) if label else None
    return item._replace(refs=tuple(sorted(set(item.refs) | set(refs))), body=item.body[:label.start()].strip()) if refs else item


def read_criterion(block, known):
    item = read_item(block, known)
    last = LAST_CODES.search(item.body)
    refs = known_codes(last.group(1), known) if last and last.start() else None
    if not refs:
        return item
    return item._replace(refs=tuple(sorted(set(item.refs) | set(refs))), body=item.body[:last.start()] + last.group(2))


def held_back(sentence, known):
    """The rules that a sentence says its question holds back."""
    verb = HOLDING.search(sentence)
    first = CODE_START.search(sentence, verb.end()) if verb and not NOT_HOLDING.search(sentence) else None
    if not first:
        return []
    other = OTHER_PHRASE.search(sentence, first.end())
    return cited(sentence[first.start():other.start() if other else len(sentence)], known)


def read_question(block, known):
    item = read_item(block, known)
    who, holds = [], set(item.refs)

    def besides(text):
        """The sentences of a text, but for the labels that say who answers and what waits, which it reads."""
        kept = []
        for piece in (piece for sentence in sentences(text) for piece in BEFORE_LABEL.split(sentence)):
            label = HOLDS.match(piece)
            codes = known_codes(piece[label.end():], known) if label else None
            if WHO.match(piece):
                who.append(WHO.sub("", piece).rstrip(". "))
            elif codes:
                holds.update(codes)
            else:
                kept.append(piece)
                holds.update(held_back(piece, known))
        return kept

    def holds_more(nested):
        """Read the labels of a block under the question; whether it says anything else."""
        own, under = open_item(nested)[1:] if nested.kind == "item" else (flat(nested.text), "")
        return nested.kind not in ("item", "text") or bool(besides(own) or under)

    kept, under = besides(item.body), blocks(item.nested.split("\n"), 1)
    left = list(filter(holds_more, under))
    head = item.head or (kept.pop(0) if kept else "")
    return item._replace(head=head, body=" ".join(kept).strip(), nested=item.nested if len(left) == len(under) else join(left),
                         who="; ".join(who), holds=tuple(sorted(holds)))


# Rules.

def is_state(part):
    return any(pattern.match(unwrapped(part)) for _, pattern in STATES)


def read_state(parts, known):
    """The fields of a rule that its state gives, from the part of its heading that names it and those after it."""
    text = unwrapped(parts[0]) if parts else ""
    kind, found = next(((kind, pattern.match(text)) for kind, pattern in STATES if pattern.match(text)), ("unknown", None))
    own = text[found.end():].strip(" .,;:") if found else ""
    said = [part for part in [own] + parts[1:] if part] if found else []
    rest = " · ".join(said)
    fields = {"kind": kind, "who": "", "cancelled_in": "", "replaced_by": (), "state_rest": rest}
    if kind == "to-decide" and said:
        inner = re.fullmatch(r"\((.*)\)", said[0])
        who = inner.group(1) if inner else said[0]
        answers = ANSWERS.match(who)
        if own or inner or answers:  # a later part that names nobody is the title of the rule, or a version
            fields.update(who=(answers.group(1) or answers.group(2)) if answers else who, state_rest=" · ".join(said[1:]))
    elif kind == "cancelled":
        version = VERSION_OF.search(rest)
        fields.update(cancelled_in=version.group(1) if version else "", replaced_by=tuple(cited(rest, known)),
                      state_rest=rest if CANCEL_WORDS.sub("", VERSION_OF.sub(" ", rest, count=1)) else "")
    return fields


def read_heading(rest, known):
    """The priority of a rule and the fields its state gives, from what follows its code. What is neither goes to `state_rest`.

    The state starts at the first part after the priority that names one, otherwise at the last part that does: a title may start as one.
    """
    parts = [part.strip() for part in rest.split("·") if part.strip()]
    first = next((at for at, part in enumerate(parts) if PRIORITY.match(part)), None)
    priority, beside = PRIORITY.match(parts.pop(first)).groups() if first is not None else ("", "")
    named = [at for at, part in enumerate(parts) if is_state(part)]
    at = next((at for at in named if first is not None and at >= first), named[-1] if named else None)
    before, state = (parts[:at], parts[at:]) if at is not None else (parts, [])
    fields = read_state(state, known)
    fields["state_rest"] = " · ".join(part for part in [beside] + before + [fields["state_rest"]] if part)
    return priority.upper(), fields


def read_rule(line, named, body, key, group, known):
    code, number, rest = named
    priority, state = read_heading(rest, known)
    text, own = [], {}
    for block in body:
        words = open_item(block)[1:] if block.kind == "item" else ("", "")
        label = next((name for name, pattern in (("source", SOURCE), ("verdict", VERDICT)) if pattern.match(words[0])), None)
        if label and label not in own:
            own[label] = flat({"source": SOURCE, "verdict": VERDICT}[label].sub("", words[0]) + " " + words[1])
        else:
            text.append(block)
    verdict = unwrapped(own.get("verdict", ""))
    kind, pattern = next(((kind, pattern) for kind, pattern in VERDICTS if pattern.match(verdict)),
                         ("not-checked" if NOT_COMPARED.match(verdict) else "other", None))
    return Rule(line=line, code=code, number=number, key=key, priority=priority, text=join(text), body=text,
                source=own.get("source", ""), verdict=verdict, verdict_kind=kind,
                verdict_rest=pattern.sub("", verdict) if pattern else verdict, group=group, **state)


def heading_of(block):
    """The level and the text of a heading, which may have none: a block has no space at its end."""
    level, text = markdown.HEADING.match(block.text + " ").groups()
    return len(level), flat(text)


def rule_heading(block):
    """The code of a rule, its number and what follows them in its heading, or None for any other block."""
    level, text = heading_of(block) if block.kind == "heading" else (0, "")
    found = RULE.match(text) if level > 2 else None
    return (found.group(1).upper(), int(found.group(2)), found.group(3) or "") if found else None


def read_rules(body):
    """The rules of a section, and the text that stands before the first rule of the section or of a heading."""
    known = {rule_heading(block)[1] for block in body if rule_heading(block)}
    groups = [heading_of(block)[0] for block in groupings(body)]
    top = min(groups, default=0)
    rules, notes, group, keys, at = [], [], ("", ""), {}, 0
    while at < len(body):
        block, named, at = body[at], rule_heading(body[at]), at + 1
        if named:
            start, level = at, heading_of(block)[0]
            while at < len(body) and (body[at].kind != "heading" or heading_of(body[at])[0] > level and not rule_heading(body[at])):
                at += 1
            code = named[0]
            keys[code] = keys.get(code, 0) + 1
            key = code + ("-%d" % keys[code] if keys[code] > 1 else "")
            rules.append(read_rule(block.line, named, body[start:at], key, group, known))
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
    number, date = VERSION_OF.search(title) or VERSION_FIRST.match(title), re.search(r"\b[0-9]{4}-[0-9]{2}-[0-9]{2}\b", title + " " + rest)
    changes = [rest] if rest else []
    changes += [piece.text for piece in blocks(nested.split("\n"), 1)]
    return Version(block.line, title, number.group(1) if number else "", date.group() if date else "", changes,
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
            terms.append(read_term(block))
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
    known, unknown, places, unplaced = {}, [], {}, []
    empty = [start for body, start, _ in parts if not body and heading_of(start)[1]]
    for body, start, end in parts:
        title = heading_of(start)[1]
        key = known_names.get(normalized(title))
        if not body or not title:
            unplaced += body
        elif key is None or key in known:
            unknown.append((Unknown(start.line, title, trimmed(lines[start.line:end - 1]), body), body))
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

    def items(key, read):
        """The items of a section; its other blocks have no place in the print."""
        unplaced.extend(block for block in known.get(key, []) if block.kind != "item")
        return [read(block, codes) for block in known.get(key, []) if block.kind == "item"]

    def text_item(block, _):
        """An item of a list that has no place of its own for the rules it names."""
        return read_item(block)

    table = next((block for block in known.get("success metrics", []) if block.kind == "table"), None)
    metrics = items("success metrics", text_item)
    if table:
        unplaced.remove(table)
        rows = table.text.split("\n")
        table = Table(table.line, markdown.cells(rows[0]), [markdown.cells(row) for row in rows[2:]])
    return Prd(
        lang=language([normalized(heading_of(start)[1]) for start in starts]),
        title=title and heading_of(title)[1] or stem, meta=meta, notes=notes + intro, terms=terms,
        problem=known.get("problem", []), goals=items("goals", text_item), metrics=metrics, metric_table=table,
        non_goals=items("non-goals", text_item), stories=items("user stories", read_story), rules=rules,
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
        raise InputError("the key %s is repeated in one object; write it once" % ", ".join(json.dumps(key, ensure_ascii=False) for key in repeated))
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


def read_themes(text, name, rules, shown=flat):
    """The themes of the file, checked against the rules of the document. Raise InputError, whose message has texts of the file as `shown` gives them."""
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
            numbers, ranges, rest, open_list = coverage.scan_citation(LONG_NUMBER.sub("…", section["rules"]))
            if rest or open_list or not numbers:
                problems.append("%s: rules holds something that is no code or range: “%s”" % (where, shown(rest or section["rules"])))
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
