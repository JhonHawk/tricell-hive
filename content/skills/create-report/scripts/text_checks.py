"""Check a document's text before a browser opens, and compare its figures with those of its sources, both ways.

Standard library only. The programs that print a document turn it into passages, call this module and
decide which findings stop the delivery.
"""

import base64
import bisect
import csv
import functools
import html
import io
import json
import re
import struct
import unicodedata
import urllib.parse
import zlib
from pathlib import Path
from typing import List, NamedTuple, Set, Tuple

PLACEHOLDER = "placeholder"
HIDDEN = "character that hides or turns text"
LOCAL_PATH = "path of this machine"
PRIVATE_TERM = "private term"
LONG_BLOCK = "words in a block"
NO_FONT = "character without a font"

LONGEST_BLOCK = 75  # words; the longest block of the approved samples has 72


class Passage(NamedTuple):
    """A piece of text the reader gets: a block with its inline elements joined, an attribute or a key of the file."""
    line: int  # where it starts in the file; 0 for what stands in none of its lines
    place: str  # how a message names it, such as <p class="note"> or the key footer
    text: str
    is_block: bool = True  # False for an attribute or a key, which has no limit of words


class Finding(NamedTuple):
    """What a check found. Every field is printed as it is, so none holds a private term."""
    check: str  # one of the names above, or the name of a measured check
    place: str  # where, with the line first, such as line 12, <p class="note">
    found: str  # what was measured
    allowed: str  # the limit


class Fact(NamedTuple):
    """A figure, a code or a date of a source or of the document."""
    kind: str  # "figure", "code" or "date"
    written: str  # as its text writes it
    source: str  # the name of the file, or the place in the document
    line: int
    context: str  # a few words around it, on one line
    wants: tuple  # what another text says when it has the fact, as in Reading


class SourceError(Exception):
    """Why a source cannot be read, as one message for the user."""


# Private terms. Text and term are compared by their letters and digits alone, without case or accents. The text may write
# the words of a term together or with any sign between them, and a term never starts or ends inside a word or a number.

MASK = "[private]"
BAR = "\u2588"  # one for each character, where the places of the text must stay
NONE, CHANGE, SIGN = 0, 1, 2  # what stands before a letter: nothing, only a change of kind as in orgAlfa or A4471, a sign
ESCAPES = re.compile("(?:%[0-9A-Fa-f]{2})+")
GROUPED = re.compile(r"(?<!\d)\d{1,3}([.,'’])\d{3}(?:\1\d{3})*(?!\d)")  # 12,500 and 1.250.000 are one number each
CENTS = re.compile(r"(?<=\d)[.,]00(?!\d)")  # of a whole amount: they do not make it another one
LONG_NUMBER = 7  # digits from which a number is a telephone or an account: split anywhere, or inside a longer one


@functools.lru_cache(maxsize=4096)
def folded(character):
    """A character without case or accent: none for an invisible one, a space for any space."""
    if character.isspace():
        return " "
    return "".join(" " if c.isspace() else c for c in unicodedata.normalize("NFKD", character).casefold()
                   if unicodedata.category(c) not in ("Mn", "Me", "Cf"))


def fold(text):
    return "".join(map(folded, text))


def unescaped(text):
    """The characters of a text, with those a link escapes as what they stand for, and where each starts and ends."""
    characters, places, at = [], [], 0

    def as_written(end):
        characters.extend(text[at:end])
        places.extend((place, place + 1) for place in range(at, end))

    for run in ESCAPES.finditer(text):
        as_written(run.start())
        raw, at = bytes.fromhex(run.group().replace("%", "")), run.start()
        try:
            encoding, read = "utf-8", raw.decode("utf-8")
        except UnicodeDecodeError:
            encoding, read = "latin-1", raw.decode("latin-1")
        for character in read:
            end = at + 3 * len(character.encode(encoding))
            characters.append(character)
            places.append((at, end))
            at = end
    as_written(len(text))
    return "".join(characters), places


class Letters(NamedTuple):
    """The letters and digits of a text, folded and one after another."""
    text: str
    places: List[Tuple[int, int]]  # where each one starts and ends in the text it comes from
    before: List[int]  # what stands before each one: NONE, CHANGE or SIGN


def letters_of(text):
    characters, places = unescaped(text)
    # Invisible, the mark of the thousands separates nothing. Each replacement is as long as what it replaces.
    characters = GROUPED.sub(lambda number: re.sub(r"\D", "\u200b", number.group()), characters)
    characters = CENTS.sub("   ", characters)
    found, spots, before, gap, last = [], [], [], SIGN, " "
    for at, character in enumerate(characters):
        for c in folded(character):
            if not c.isalnum():
                gap = SIGN
                continue
            if not gap and (c.isdigit() != last.isdigit()
                            or (character.isupper() and (last.islower() or characters[at + 1:at + 2].islower()))):
                gap = CHANGE
            found.append(c)
            spots.append(places[at])
            before.append(gap)
            gap, last = NONE, character
    return Letters("".join(found), spots, before)


@functools.lru_cache(maxsize=256)
def needle_of(term):
    """The letters of a term, the places where a text may separate them and those where it must."""
    letters = letters_of(term)
    may = {at for at, gap in enumerate(letters.before) if gap and at}
    must = set()
    for run in re.finditer("[0-9]+", letters.text):
        first, last = run.span()
        may |= {at for at in range(first + 1, last) if last - first >= LONG_NUMBER or not (last - at) % 3}
    for mark in re.finditer(r"(?<=\d)[.,](?=\d)", term):  # 12.5 is not 125
        must |= {at for at, (start, _) in enumerate(letters.places) if start == mark.end() and letters.before[at] == SIGN}
    return letters.text, frozenset(may), frozenset(must)


def spans_of(term, text, letters):
    """Where the term stands in the text, whose letters are `letters`."""
    needle, may, must = needle_of(term)
    if len(needle) < 2 and len(needle) < len(term.strip()):  # C++: without its signs it would be any C
        yield from (found.span() for found in re.finditer(re.escape(term.strip()), text, re.IGNORECASE) if found.group())
        return
    is_long = len(needle) >= LONG_NUMBER and needle.isdigit()
    at = letters.text.find(needle) if needle else -1
    while at >= 0:
        after = at + len(needle)
        if is_long or (letters.before[at] and (after == len(letters.text) or letters.before[after])):
            signs = {place for place in range(1, len(needle)) if letters.before[at + place] == SIGN}
            if must <= signs <= may:
                end = letters.places[after - 1][1]
                while end < len(text) and not folded(text[end]):
                    end += 1
                yield letters.places[at][0], end
        at = letters.text.find(needle, at + 1)


def private_spans(text, terms):
    """Where each term stands in the text: (start, end, name of the term), in order."""
    letters = letters_of(text) if terms else None
    return sorted((start, end, name) for name, term in terms for start, end in spans_of(term, text, letters))


def without(text, spans, start=0, end=None, mask=MASK):
    """The part of the text between two places, with `mask` over each span, also one that only starts or ends in it."""
    end = len(text) if end is None else end
    out, at = [], start
    for first, last, _ in spans:
        if last > at and first < end:
            if first >= at:
                out += [text[at:first], mask]
            elif at == start:
                out.append(mask)
            at = last
    return "".join(out) + text[at:end]


def shown(text, limit=60):
    """A text of the document on one line, short and without control characters."""
    flat = "".join(c if c.isprintable() else "\\x%02x" % ord(c) for c in " ".join(text.split()))
    return "“%s”" % (flat if len(flat) <= limit else flat[:limit] + "…")


# Spaces to fill and paths of this machine.

BRACKETS = re.compile(r"(?<![\w\])/])\[([^\[\]]{1,80})\](?![(/])")
# Words of the labels a template leaves in brackets, folded. Any other text in brackets passes, such as [sic].
LABEL_WORDS = frozenset("""
    address amount cargo cedula city ciudad client cliente company compania contact contacto contrato contract correo
    cantidad currency customer date descripcion description direccion domicilio email empresa fecha firma firmante folio
    importe lugar moneda monto name nombre number numero phone place position precio price product producto
    proveedor provider project proyecto puesto quantity razon reference referencia responsable rfc rol role
    signature signer supplier telefono title titulo vendor version
    add agregar aqui completar completa describe describir enter escribe escribir fill here inserta insertar insert
    pendiente placeholder poner reemplazar replace sustituir tbc tbd your definir""".split())
ORDERS = frozenset("""add agregar completa completar definir describe describir enter escribe escribir fill insert inserta insertar poner reemplazar
    replace sustituir""".split())  # what a label can start with
NOT_LABELS = ("sic", "ver", "vease", "see", "cf", "nota", "note")  # what an editor's bracket starts with
PLACEHOLDERS = re.compile(r"""\{\{[^{}]*\}\}
    | (?<!\w)(?i:tbd|lorem\s+ipsum)(?!\w)
    | [$€£]\s?(?:X[X.,]*|x[x.,]*x)(?!\w)
    | (?<![\w.,])X{1,3}(?:[.,]XXX)+(?!\w)""", re.VERBOSE)
# A path starts there: after a letter, a slash, a dot or a closing bracket it would be the middle of another one.
PATHS = re.compile(r"""(?: (?<!\w)(?i:file)://
    | (?<!\w)[A-Za-z]:(?:\\|/(?!/))
    | (?<![\w/.~*)\]}>%-])/(?:(?:Users|home)/[^/\s]+|tmp|private|var/folders)/ )[^\s"'<>|)]*""", re.VERBOSE)


def is_label(text):
    if any(c in text for c in "=\"'{}()<>") or re.search(r"[a-z][A-Z]", text):  # code, such as [name, setName]
        return False
    if re.fullmatch(r"[_\s]+|[Xx]{2,}", text):
        return bool(text.strip())
    words = re.findall(r"[^\W_]+", fold(text))
    if not words or words[0] in NOT_LABELS:
        return False
    # With a number it names something, such as [RFC 9110] or [version 2], unless it says what to write.
    return words[0] in ORDERS or (not re.search("[0-9]", text) and any(word in LABEL_WORDS for word in words))


def placeholders(text):
    """Where each space to fill stands, without the ones inside another."""
    spans = [m.span() for m in BRACKETS.finditer(text) if is_label(m.group(1))]
    spans += [m.span() for m in PLACEHOLDERS.finditer(text)]
    end = 0
    for span in sorted(spans):
        if span[0] >= end:
            end = span[1]
            yield span


# Characters that nobody sees: they print a figure backwards, or carry words that only a program reads.
UNSEEN = re.compile("[\u202a-\u202e\u2066-\u2069\U000e0000-\U000e007f]")

# The characters the fonts cover.

FONTS = Path(__file__).resolve().parents[1] / "assets/print/fonts.css"
FACE = re.compile(r'font-family:"([^"]+)"[^}]*?url\(data:font/woff;base64,([^)]+)\)')


def woff_table(font, name):
    """One table of a WOFF 1.0 file."""
    for at in range(44, 44 + 20 * struct.unpack_from(">H", font, 12)[0], 20):
        tag, offset, packed, size = struct.unpack_from(">4sLLL", font, at)
        if tag == name:
            data = font[offset:offset + packed]
            return zlib.decompress(data) if packed < size else data
    raise ValueError("a font has no %s table" % name.decode())


def mapped(cmap):
    """The glyph that a cmap table gives to each code point, in the two formats that fonts use for Unicode."""
    found = {}
    for number in range(struct.unpack_from(">H", cmap, 2)[0]):
        table = cmap[struct.unpack_from(">L", cmap, 8 + 8 * number)[0]:]
        kind = struct.unpack_from(">H", table)[0]
        if kind == 12:
            for group in range(struct.unpack_from(">L", table, 12)[0]):
                first, last, glyph = struct.unpack_from(">LLL", table, 16 + 12 * group)
                found.update((code, glyph + code - first) for code in range(first if glyph else first + 1, last + 1))
        elif kind == 4:
            count = struct.unpack_from(">H", table, 6)[0] // 2
            ends, starts, deltas, offsets = (struct.unpack_from(">%dH" % count, table, 14 + skip + 2 * count * column)
                                             for column, skip in enumerate((0, 2, 2, 2)))
            for segment, (first, last, delta, offset) in enumerate(zip(starts, ends, deltas, offsets)):
                row = 16 + 6 * count + 2 * segment + offset
                for code in range(first, last + 1):
                    glyph = code if not offset else struct.unpack_from(">H", table, row + 2 * (code - first))[0]
                    if glyph and (glyph + delta) & 0xFFFF:
                        found[code] = (glyph + delta) & 0xFFFF
    found.pop(0xFFFF, None)
    return found


@functools.lru_cache(maxsize=1)
def font_coverage():
    """The names of the families, and every character that one of them covers."""
    families, codes = [], set()
    for family, data in FACE.findall(FONTS.read_text(encoding="utf-8")):
        if family not in families:
            families.append(family)
        codes.update(mapped(woff_table(base64.b64decode(urllib.parse.unquote(data)), b"cmap")))
    return families, frozenset(map(chr, codes))


def is_drawn(character):
    """False for spaces, line breaks, joiners and the marks that only choose how the character before looks."""
    return not (character.isspace() or unicodedata.category(character) == "Cf" or character == "\u034f"
                or "\ufe00" <= character <= "\ufe0f")


# The checks of a document.

def private_by_passage(passages, terms):
    """The private spans of each passage, and the names of the terms that start in it.

    The blocks are read as one text too: a term may start in a cell and end in the next one."""
    found = [private_spans(p.text, terms) for p in passages]
    names = [{name for _, _, name in spans} for spans in found]
    blocks = [at for at, p in enumerate(passages) if p.is_block]
    starts, position = [], 0
    for at in blocks:
        starts.append(position)
        position += len(passages[at].text) + 1
    for start, end, name in private_spans("\n".join(passages[at].text for at in blocks), terms):
        first, last = bisect.bisect_right(starts, start) - 1, bisect.bisect_left(starts, end) - 1
        if first < last:
            names[blocks[first]].add(name)
            for part in range(first, last + 1):
                text = passages[blocks[part]].text
                found[blocks[part]].append((max(start - starts[part], 0), min(end - starts[part], len(text)), name))
    return [(sorted(spans), sorted(held)) for spans, held in zip(found, names)]


def word_count(text):
    return sum(1 for word in text.split() if any(c.isalnum() for c in word))


def passage_findings(passage, spans, names):
    """(check, what was found, the limit) for each problem of a passage."""
    text = passage.text
    quoted = lambda start, end: shown(without(text, spans, start, end))
    for found in dict.fromkeys(quoted(*span) for span in placeholders(text)):
        yield PLACEHOLDER, found, "no space left to fill"
    for found in dict.fromkeys(quoted(*m.span()) for m in PATHS.finditer(text)):
        yield LOCAL_PATH, found, "no path of the machine that prints"
    for character in dict.fromkeys(UNSEEN.findall(text)):
        yield HIDDEN, "U+%04X %s" % (ord(character), unicodedata.name(character, "")), "none"
    for name in names:
        yield PRIVATE_TERM, name, "no private term"
    if passage.is_block and word_count(text) > LONGEST_BLOCK:
        yield LONG_BLOCK, "%d words" % word_count(text), "%d words or fewer" % LONGEST_BLOCK
    families, covered = font_coverage()
    # Composed first, as the browser does: a letter and its loose accent are one character of the font.
    for character in dict.fromkeys(unicodedata.normalize("NFC", without(text, spans, mask=" "))):
        if character not in covered and is_drawn(character):
            yield (NO_FONT, "“%s” U+%04X %s" % (character if character.isprintable() else " ", ord(character),
                                               unicodedata.name(character, "without a name")),
                   "the characters of " + ", ".join(families))


def check_text(passages: List[Passage], terms: List[Tuple[str, str]]) -> List[Finding]:
    """Every finding of the five checks, in the order of the file.

    `terms` are pairs of the name a message may print, such as privateTerms, item 1, and the term it stands for.
    """
    findings = []
    for passage, (spans, names) in zip(passages, private_by_passage(passages, terms)):
        place = ("line %d, " % passage.line if passage.line else "") + masked(passage.place, terms)
        findings += [(passage.line, Finding(check, place, found, allowed))
                     for check, found, allowed in passage_findings(passage, spans, names)]
    return [finding for _, finding in sorted(findings, key=lambda pair: pair[0])]


def masked(text: str, terms: List[Tuple[str, str]]) -> str:
    """The text with every private term replaced, for a message that quotes a document or a source."""
    return without(text, private_spans(text, terms))


# Facts. `scan` reads the same way a source and a document, and gives each figure, code and date the values it can mean.

class Reading(NamedTuple):
    """Something a text states. A source's fact is present when the document says one value of each of its `wants`."""
    kind: str
    start: int
    end: int
    wants: tuple  # sets of values: one set, or one for each part of a range such as 40/30/30 %
    says: frozenset  # every value a reader finds here
    is_fact: bool = True  # False for what says too little to look for, such as a lone digit


MONTHS = {name: number for number, names in enumerate((
    "enero ene january jan", "febrero feb february", "marzo mar march", "abril abr april apr", "mayo may",
    "junio jun june", "julio jul july", "agosto ago august aug", "septiembre setiembre sep sept september",
    "octubre oct october", "noviembre nov november", "diciembre dic december dec"), 1) for name in names.split()}
MONTH = r"(?P<month>%s)\b\.?" % "|".join(sorted(MONTHS, key=len, reverse=True))
ORDINAL = r"(?:º|°|er|ro|st|nd|rd|th)?"
DAY = r"(?P<day>[0-9]{1,2})" + ORDINAL
YEAR = r"(?P<year>(?:19|20)[0-9]{2})(?![0-9])"
TO = r"\s{0,2}(?:-|–|—|\b(?:al|a|y|to|and|hasta)\b)\s{0,2}"
DATES = [re.compile(form, re.IGNORECASE) for form in (
    # 2026-10-07, also with a time
    YEAR + r"([-/.])(?P<month>[0-9]{1,2})\2(?P<day>[0-9]{1,2})(?![0-9])"
    r"(?:T[0-9]{2}:[0-9]{2}[0-9:.]*(?:Z|[+-][0-9]{2}:?[0-9]{2})?)?",
    # 07/10/2026, 07-10-26
    r"(?P<one>[0-9]{1,2})([-/.])(?P<other>[0-9]{1,2})\2" + YEAR,
    r"(?P<one>[0-9]{1,2})([-/])(?P<other>[0-9]{1,2})\2(?P<short>[0-9]{2})(?![-/]?[0-9])",
    # 7 de octubre de 2026, 7 Oct, 7-oct-26, 12 al 15 de octubre
    r"(?:(?P<from>[0-9]{1,2})" + ORDINAL + TO + ")?" + DAY + r"(?:\s{1,3}(?:(?:de|of)\s{1,3})?|[-/])" + MONTH
    + r"(?:(?:,?\s{1,3}(?:del?\s{1,3})?|[-/])" + YEAR + r"|[-/](?P<short>[0-9]{2})(?![0-9]))?",
    # October 7, 2026, Oct 12-15
    MONTH + r"\s{1,3}(?:(?P<from>[0-9]{1,2})" + ORDINAL + TO + ")?" + DAY + r"(?![0-9%]|[.,:][0-9])"
    r"(?:,?\s{1,3}(?:del?\s{1,3})?" + YEAR + ")?",
    # octubre de 2026, 2026-10, 10/2026
    MONTH + r",?(?:\s{1,3}(?:del?\s{1,3})?|[-/])" + YEAR,
    YEAR + r"-(?P<month>0[1-9]|1[0-2])(?![-0-9])",
    r"(?P<month>0?[1-9]|1[0-2])/" + YEAR,
    # 07/10: only with a zero, since 24/7 and 10/12 are not dates
    r"(?=0|[0-9]{2}/0)(?P<one>[0-9]{2})/(?P<other>[0-9]{2})(?![/0-9])")]
DAYS = (31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31)

SPACE = "[ \u00a0\u2009\u202f]"
CURRENCY = "MXN|USD|EUR|GBP|CAD|COP|ARS|CLP|PEN|BRL"
MONEY_AFTER = r"(?:[ \u00a0]?(?:€|(?:de[ ])?(?:pesos|d[oó]lares|dollars|euros)|%s)(?!\w))" % CURRENCY
NUMBER = r"""(?:(?<![0-9][.,])(?:
      [0-9]{1,3}(?:,[0-9]{3})+(?:\.[0-9]+)?
    | [0-9]{1,3}(?:\.[0-9]{3})+(?:,[0-9]+)?
    | [0-9]{1,3}(?:['’\u00a0\u2009\u202f][0-9]{3})+(?:[.,][0-9]+)?
    | [0-9]{1,3}(?:[ ][0-9]{3}){2,}(?:[.,][0-9]+)?
    | [0-9]{1,3}[ ][0-9]{3}(?:[.,][0-9]+)?(?=""" + MONEY_AFTER + r""")
    | [0-9]+[.,][0-9]+ )(?![.,]?[0-9]) | [0-9]+)"""
SCALES = {"k": 3, "mil": 3, "thousand": 3, "m": 6, "mm": 6, "millon": 6, "millones": 6, "million": 6, "millions": 6,
          "mdp": 6, "mdd": 6, "mil millones": 9, "billion": 9}
UNITS = "hrs|hr|hs|h|mins|min|ms|seg|sec|s|d|km|cm|mm|m2|m²|m|kg|g|KB|MB|GB|TB|px|pt|am|pm|x|er|ro|do|ra|st|nd|rd|th|º|ª|°"
FIGURE = re.compile(r"""(?P<before>(?:(?:US|MX|CA|A|C)?[$€£¥]|(?:""" + CURRENCY + r""")(?![^\W0-9]))[ \u00a0]?\$?[ \u00a0]?)?
    (?P<number>(?(before)(?:[0-9]{1,3}(?:[ ][0-9]{3})+(?:[.,][0-9]+)?(?![.,]?[0-9])|""" + NUMBER + ")|" + NUMBER + r"""))
    (?: (?P<scale>[kK]|MM?|[ \u00a0]?(?i:mil[ ]millones|mil|thousand|mill[oó]n|millones|millions?|billion|mdp|mdd))(?!\w)
      | (?:""" + UNITS + r"""|[ \u00a0](?:hrs|h|min|km|cm|mm|kg|KB|MB|GB|TB))(?!\w) )?
    (?P<after>[ \u00a0\u202f]?(?:%|(?i:por[ ]ciento|per[ ]?cent)\b) | """ + MONEY_AFTER + ")?", re.VERBOSE)
SMALL = r"[0-9]{1,3}(?:[.,][0-9]{1,2})?"
PERCENTS = re.compile(r"%s(?:(?:%s?[-–/]%s?|\s(?:a|y|to|and)\s)%s){1,5}%s?%%" % (SMALL, SPACE, SPACE, SMALL, SPACE))
VERSION = re.compile(r"[0-9]+(?:\.[0-9]+){2,}(?![0-9])")
TIME = re.compile(r"([01]?[0-9]|2[0-4]):([0-5][0-9])(?::[0-5][0-9])?(?![:0-9])")
PHONE = re.compile(r"(?:[0-9]{1,3}[ -]\(?)?[0-9]{2,3}\)?[ -][0-9]{3,4}[ -][0-9]{4}(?![-0-9])")
FRACTION = re.compile(r"(?<![0-9/])([0-9]{1,2})/([0-9]{1,2})(?![/0-9])")
CODE = re.compile(r"[^\W_]+(?:[-‐‑_][^\W_]+|(?<=[0-9])\.(?=[0-9a-z])[^\W_]+)*")
ANCHOR = re.compile(r"[0-9$€£¥]|[^\W\d_]+")
LONGEST_FACT = 64  # characters; a longer run of letters and digits is data, not something a person looks for


def values(number, power=0):
    """What a number can mean, as plain digits: 1.234 is one thousand or one and a bit."""
    number = re.sub("['’]|" + SPACE, "", number)
    marks = re.sub("[0-9]", "", number)
    whole, _, rest = number.rpartition(marks[-1]) if marks else (number, "", "")
    if len(marks) > 1 and len(set(marks)) == 1:
        options = [(whole + rest, "")]
    else:
        options = [(whole, rest)]
        if len(rest) == 3 and len(marks) == 1 and len(whole) <= 3 and whole[0] != "0":
            options.append((whole + rest, ""))
    found = []
    for whole, rest in options:
        rest = rest.ljust(power, "0")
        whole = re.sub("[.,]", "", whole) + rest[:power]
        rest = rest[power:].rstrip("0")
        found.append((whole.lstrip("0") or "0") + ("." + rest if rest else ""))
    return found


def day_values(year, month, day):
    """What a date asks for and what it says, or None when there is no such day. A date without a year fits any."""
    if not (1 <= month <= 12 and 1 <= day <= DAYS[month - 1]):
        return None
    wants = {("day", None, month, day), ("day", year, month, day)} if year else {("day", "any", month, day)}
    says = {("day", year, month, day), ("day", "any", month, day)}
    if year:
        says |= {("month", year, month), ("number", str(year))}
    return wants, says


def read_date(match):
    """The wants and the says of a match of DATES, or None when its numbers are no date."""
    parts = match.groupdict()
    year = int(parts["year"]) if parts.get("year") else None
    if parts.get("short"):
        year = int(parts["short"]) + (1900 if int(parts["short"]) >= 70 else 2000)
    if parts.get("one"):
        one, other = int(parts["one"]), int(parts["other"])
        found = [pair for pair in (day_values(year, other, one), day_values(year, one, other)) if pair]
        return ((frozenset().union(*(w for w, _ in found)),), frozenset().union(*(s for _, s in found))) if found else None
    month = parts["month"]
    month = int(month) if month.isdigit() else MONTHS[month.lower()]
    if not parts.get("day"):
        return (frozenset({("month", year, month)}),), frozenset({("month", year, month), ("number", str(year))})
    found = [day_values(year, month, int(parts[key])) for key in ("from", "day") if parts.get(key)]
    return (tuple(frozenset(w) for w, _ in found), frozenset().union(*(s for _, s in found))) if all(found) else None


def date_at(text, at):
    for form in DATES:
        match = form.match(text, at)
        found = match and read_date(match)
        if found:
            return Reading("date", at, match.end(), *found)
    return None


def code_value(code):
    """A code without case, kind of hyphen, or hyphen between its letters and its number; a version without its v."""
    code = re.sub(r"(?<=[^\W\d_])[-_](?=[0-9])", "", re.sub("[‐‑]", "-", code.casefold()))
    return "code", code[1:] if re.fullmatch(r"v[0-9]+(?:\.[0-9]+)+", code) else code


def figure_at(text, at, prefix):
    """The figure that starts at a digit or a currency, or None. `prefix` is the word before: ABC 123 also says ABC-123."""
    match = FIGURE.match(text, at)
    if not match:
        return None
    number, after = match.group("number"), match.group("after") or ""
    is_share = bool(re.search("%|cent|cient", after, re.IGNORECASE))
    is_money = bool(match.group("before") or (after and not is_share))
    scale = fold(match.group("scale") or "").strip()
    found = values(number, SCALES.get(scale, 0))
    says = {("share" if is_share else "number", value) for value in found}
    is_lone = len(re.sub("[^0-9]", "", number)) == 1 and not (is_share or is_money or scale)
    if not (is_share or is_money):
        lone = {("digit", value) for value in found if len(value) == 1}
        says = lone if is_lone else says | lone
    if prefix:
        says.add(code_value(prefix + number))
    if "." in number:
        says.add(("code", number))
    return Reading("figure", at, match.end(), (frozenset(says),), frozenset(says), not is_lone)


def fraction_at(text, at, prefix):
    """Two numbers that may also be a day, as in 15/10: another text has them with that day or with both numbers."""
    match = FRACTION.match(text, at)
    second = match and figure_at(text, match.start(2), "")
    if not match or second.end > match.end() or date_at(text, match.start(2)):  # 1/10,000, 10/12 h, 12/15 de octubre
        return None
    one, other = map(int, match.groups())
    days = [pair for pair in (day_values(None, other, one), day_values(None, one, other)) if pair]
    if not days:
        return None
    wants, says = (frozenset({("fraction", one, other)}).union(*sets) for sets in zip(*days))
    parts = [figure_at(match.group(1), 0, prefix), second]
    return Reading("figure", at, match.end(), tuple(part.wants[0] | wants for part in parts if part.is_fact) or (wants,),
                   says.union(*(part.says for part in parts)), any(part.is_fact for part in parts))


def number_at(text, at, prefix):
    """The reading that starts at a digit and is neither a date nor part of a code."""
    match = PERCENTS.match(text, at)
    if match:
        found = [values(number) for number in re.findall(SMALL, match.group())]
        says = {(kind, value) for options in found for value in options for kind in ("share", "number")}
        return Reading("figure", at, match.end(), tuple(frozenset(("share", v) for v in o) for o in found), frozenset(says))
    match = PHONE.match(text, at)
    digits = re.sub("[^0-9]", "", match.group()) if match else ""
    if 10 <= len(digits) <= 13:
        value = frozenset({("phone", digits[-10:])})
        start = at - 1 if text[at - 1:at] in ("(", "+") else at
        return Reading("figure", start, match.end(), (value,), value)
    match = TIME.match(text, at)
    if match:
        value = frozenset({("time", int(match.group(1)), match.group(2))})
        return Reading("figure", at, match.end(), (value,), value)
    match = VERSION.match(text, at)
    if match and not re.fullmatch(r"[0-9]{1,3}(?:\.[0-9]{3})+", match.group()):
        value = frozenset({("code", match.group())})
        return Reading("code", at, match.end(), (value,), value, False)
    return fraction_at(text, at, prefix) or figure_at(text, at, prefix)


def has_both(text):
    return bool(re.search("[0-9]", text) and re.search(r"[^\W\d_]", text))


def is_code(word):
    """Whether a run of letters, digits and hyphens is one code, and not a number with its unit, such as 28h or 30-day."""
    if not has_both(word):
        return False
    parts = re.split("[-‐‑_.]", word)
    if not parts[0].isdigit() and not has_both(parts[0]):
        return True
    mixed = [part for part in parts if has_both(part)]
    return (any(FIGURE.match(part).end() < len(part) if part[0] in "0123456789" else True for part in mixed)
            or any(part.isalpha() and part.isupper() for part in parts))


def codes_in(word, at):
    """The code of a word, or each end of a range such as R4-R7."""
    parts = re.split("[-‐‑]", word)
    if len(parts) > 1 and all(re.fullmatch(r"[^\W\d_]+[0-9]+", part) for part in parts) and len(
            {re.sub("[0-9]", "", part) for part in parts}) == 1:
        for part in parts:
            value = frozenset({code_value(part)})
            yield Reading("code", at, at + len(part), (value,), value)
            at += len(part) + 1
        return
    value = frozenset({code_value(word)})
    yield Reading("code", at, at + len(word), (value,), value)


def scan(text):
    """Every reading of a text, in order and without overlaps."""
    at, word_end, prefix, prefix_end = 0, 0, "", 0
    while True:
        anchor = ANCHOR.search(text, at)
        if not anchor:
            return
        at, first = anchor.start(), anchor.group()
        is_digit = first in "0123456789"
        reading = date_at(text, at) if is_digit or first.lower() in MONTHS else None
        goes_on = is_digit or text[anchor.end():anchor.end() + 1] in tuple("-‐‑_0123456789")
        word = CODE.match(text, at) if goes_on and not reading and at >= word_end else None
        if word:
            word_end = word.end()
            if is_code(word.group()) and not re.match("(?:%s)[0-9]" % CURRENCY, word.group()):
                if word_end - at <= LONGEST_FACT and text[word_end:word_end + 1] != "@":
                    yield from codes_in(word.group(), at)
                at = word_end
                continue
        if not reading and is_digit:
            is_next = prefix and text[prefix_end:at] in (" ", "\u00a0")
            reading = number_at(text, at, prefix if is_next else "")
        elif not reading:
            reading = figure_at(text, at, "")
        if reading:
            if reading.end - at <= LONGEST_FACT:
                yield reading
            at = reading.end
        else:
            at = anchor.end()
            prefix, prefix_end = first if len(first) <= 12 else "", at
            if first.casefold() in ("version", "versión"):
                prefix = "v"


# Sources, each as one text and the line where its parts start.

SOURCE_KINDS = (".md", ".txt", ".html", ".csv", ".json")
CUT = "\0"  # between two cells, values or blocks: no fact crosses it
INLINE = frozenset("a abbr b bdi code del em font i ins kbd mark q s span strong sub sup u var wbr".split())
TAG = re.compile(r"</?([a-zA-Z][a-zA-Z0-9-]*)")
TAG_END = re.compile(r"=\s*([\"'])|>")
JSON_TOKEN = re.compile(r'"(?:[^"\\]|\\.)*"|[^\s"\[\]{}:,]+|:')
# The files whose lines a text cites, as in service.ts:46-49. After any other name with a dot, the number is the port of a host.
FILES = ("[cm]?[jt]sx?|py|go|rs|java|kts?|swift|dart|rb|php|cs|c|h|cpp|hpp|scala|exs?|sql|prisma|graphql|proto|vue|svelte|astro|"
         "html?|s?css|less|json|ya?ml|toml|ini|xml|tf|sh|ps1|mdx?|txt|csv|log")
# What a reader does not take as a fact: addresses, the lines of a file, the target of a link and the number of a list item.
NOT_READ = re.compile(r"(?:https?|ftp|file)://[^\s<>\"'()|\0]+|\bdata:[a-z]+/[^\s<>\"')]+|\]\([^()\s]*\)|(?<=@)[\w.-]+"
                      r"|(?<=\w)\.(?:" + FILES + r"):[0-9]+(?::[0-9]+)?(?:[-–][0-9]+)?"
                      r"|^[ \t>]*(?:#+[ ]+[0-9]+(?:\.[0-9]+)+|(?:#+[ ]+)?[0-9]{1,3}(?:\.[0-9]+)*[.)])(?=[ \t])", re.MULTILINE)


def visible(text):
    """The text without its invisible characters, which would split a number or a word."""
    return re.sub("[\u00ad\u200b-\u200f\u2060-\u2064\ufeff]", "", text)


class Lines:
    """A text built from parts, and the line of the file where each part starts."""

    def __init__(self):
        self.parts, self.starts, self.numbers, self.size = [], [], [], 0

    def add(self, text, line):
        text = visible(text)
        self.starts.append(self.size)
        self.numbers.append(line)
        self.parts.append(text)
        self.size += len(text)

    def line_at(self, place):
        return self.numbers[bisect.bisect_right(self.starts, place) - 1]


def plain_lines(raw):
    lines = Lines()
    for number, line in enumerate(raw.split("\n"), 1):
        lines.add(line + "\n", number)
    return lines


def tag_end(raw, at):
    """The place after the tag that starts at `at`, past any > inside its quoted values, or -1."""
    while True:
        match = TAG_END.search(raw, at)
        if not match:
            return -1
        at = match.end()
        if not match.group(1):
            return at
        closing = raw.find(match.group(1), at)
        if closing < 0:
            return raw.find(">", at) + 1 or -1
        at = closing + 1


def html_lines(raw):
    """The text of an HTML file, without scripts, styles or comments. A block cuts it; an inline tag does not."""
    lines, at, line, last, is_glued = Lines(), 0, 1, "", False

    def add(text):
        nonlocal line, last, is_glued
        # html.unescape turns a reference into an int, which takes longer than linear time on a hostile one
        clean = html.unescape(re.sub("&#[0-9]{8,};?", " ", text)) if "&" in text else text
        if clean and is_glued and last.isalnum() and clean[0].isalnum() and (last.isdigit() or clean[0].isdigit()):
            clean = " " + clean  # <b>Backend</b><span>108</span> is not the code Backend108
        parts = clean.split("\n")
        for number, part in enumerate(parts):
            part = part.rstrip() if number < len(parts) - 1 else part
            lines.add("  " + part.lstrip() if number else part, line + number)  # two spaces join no number
        last, is_glued = clean[-1:] or last, False
        line += text.count("\n")

    while True:
        start = raw.find("<", at)
        if start < 0:
            break
        tag = TAG.match(raw, start)
        name = tag.group(1).lower() if tag else ""
        if raw.startswith("<!--", start):
            end = raw.find("-->", start + 4) + 3
            end = end if end > 2 else len(raw)
        elif tag or raw[start + 1:start + 2] in ("!", "?"):
            end = tag_end(raw, start + 1)
            if end < 0:
                break
        else:
            add(raw[at:start + 1])
            at = start + 1
            continue
        add(raw[at:start])
        if name in ("script", "style") and raw[start + 1] != "/":
            closing = re.compile("</" + name, re.IGNORECASE).search(raw, end)
            end = closing.start() if closing else len(raw)
        if name and name not in INLINE:
            lines.add(CUT, line)
            last = ""
        is_glued = True
        line += raw.count("\n", start, end)
        at = end
    add(raw[at:])
    return lines


def csv_lines(raw):
    first = raw[:raw.find("\n") + 1] or raw
    lines, start = Lines(), 1
    rows = csv.reader(io.StringIO(raw, newline=""), delimiter=max(",;\t|", key=first.count))
    for row in rows:
        lines.add(CUT.join(cell.replace("\n", " ") for cell in row) + "\n", start)
        start = rows.line_num + 1
    return lines


def json_lines(raw):
    json.loads(raw)
    lines, line, at, before = Lines(), 1, 0, CUT
    for token in JSON_TOKEN.finditer(raw):
        line += raw.count("\n", at, token.start())
        at, text = token.start(), token.group()
        if text == ":":
            before = ": "
            continue
        if text[0] == '"':
            text = json.loads(text).encode("utf-8", "replace").decode("utf-8").replace("\n", " ").replace(CUT, " ")
        lines.add(before + text, line)
        before = CUT
    return lines


def read_lines(path, terms):
    name = shown(masked(str(path), terms), 200)
    allowed = "allowed: a file of text in UTF-8 that ends in %s or %s" % (", ".join(SOURCE_KINDS[:-1]), SOURCE_KINDS[-1])
    kind = path.suffix.lower()
    if kind not in SOURCE_KINDS:
        raise SourceError("%s: cannot be read as a source; %s. Of any other file, pass its text" % (name, allowed))
    if not path.is_file():
        raise SourceError("%s: is not a file; %s" % (name, allowed))
    try:
        raw = path.read_bytes().decode("utf-8-sig")
    except OSError as error:
        raise SourceError("%s: cannot be read: %s; %s" % (name, error.strerror, allowed)) from None
    except UnicodeDecodeError:
        raw = CUT
    if CUT in raw:
        raise SourceError("%s: is not text in UTF-8; %s" % (name, allowed))
    raw = unicodedata.normalize("NFC", raw.replace("\r\n", "\n"))
    readers = {".html": html_lines, ".csv": csv_lines, ".json": json_lines}
    try:
        return readers.get(kind, plain_lines)(raw)
    except (csv.Error, ValueError, RecursionError):  # not valid in its format, and still text
        return plain_lines(raw)


def context_of(text, start, end, before=60, after=30):
    """The words around a fact in its line, without the marks of Markdown."""
    left = max(text.rfind("\n", max(start - before, 0), start) + 1, start - before, 0)
    right = text.find("\n", end, end + after)
    right = right if right >= 0 else min(len(text), end + after)
    head, tail = text[left:start], text[end:right]
    if left and text[left - 1] != "\n" and " " in head:
        head = "… " + head.split(" ", 1)[1]
    if right < len(text) and text[right] != "\n" and " " in tail:
        tail = tail.rsplit(" ", 1)[0] + " …"
    head = re.sub("^[ \t]*(?:#+|[-+>])[ \t]+", "", head)
    line = re.sub("[*`]", "", head + text[start:end] + tail).replace(CUT, " | ")
    line = re.sub(r"\s*\|[\s|]*", " | ", line)
    return " ".join("".join(c if c.isprintable() else " " for c in line).split()).strip("| ")


def is_said(one, said):
    """Whether the values hold what a reading or a fact asks for."""
    return all(not want.isdisjoint(said) for want in one.wants)


def own_values(reading):
    """The values that a list holds once it has the reading. A part of it, such as the 40 of 40/60 %, the 24 of 24/7 or the
    year of a date, is none of them, since it may stand alone further on."""
    for kinds in (("fraction",), ("share",), ("day", "month")):
        own = {value for value in reading.says if value[0] in kinds}
        if own:
            return own
    return reading.says


def barred(text, spans):
    """The text with a bar over each span. The bar is as long as the span, so every place and line stays the same."""
    parts, at = [], 0
    for start, end, _ in spans:
        if end > at:
            parts += [text[at:start], re.sub(".", BAR, text[max(start, at):end])]
            at = end
    return "".join(parts) + text[at:]


def facts_only(text):
    """The text with a space over each character that a reader does not take as part of a fact."""
    return NOT_READ.sub(lambda match: " " * len(match.group()), text)


def fact_at(reading, text, source, line):
    return Fact(reading.kind, " ".join(text[reading.start:reading.end].split()), source, line, context_of(text, reading.start, reading.end), reading.wants)


def source_texts(paths, terms):
    """Each source: the name of its file, its lines and its text. Raise SourceError for one that is not text. Each private term is
    covered before anything is read, so no fact, nor the words around it, holds a part of one."""
    for path in map(Path, paths):
        lines = read_lines(path, terms)
        text = "".join(lines.parts)
        yield masked(path.name, terms), lines, barred(text, private_spans(text, terms))


def read_sources(paths, terms: List[Tuple[str, str]] = ()) -> List[Fact]:
    """The facts of the sources, each once, in their order."""
    facts, said = [], set()
    for name, lines, text in source_texts(paths, terms):
        for reading in scan(facts_only(text)):
            if reading.is_fact and not is_said(reading, said):
                said |= own_values(reading)
                facts.append(fact_at(reading, text, name, lines.line_at(reading.start)))
    return facts


def said_in(texts) -> Set[tuple]:
    """Every value that a reader finds in the texts."""
    said = set()
    for text in texts:
        for reading in scan(text):
            said |= reading.says
    return said


def said_by(paths, terms: List[Tuple[str, str]] = ()) -> Set[tuple]:
    """Every value that a reader finds in the sources."""
    return said_in(facts_only(text) for _, _, text in source_texts(paths, terms))


def without_source(passages: List[Passage], said: Set[tuple], terms: List[Tuple[str, str]] = ()) -> Tuple[int, List[Fact]]:
    """How many figures and dates the document says, and those that are not in `said`, what its sources say; each value once.

    Its codes do not count, because a document gives codes of its own to what it lists.
    """
    read, found, listed, missing = 0, set(), set(), []
    for passage, (spans, _) in zip(passages, private_by_passage(passages, terms)):
        text = visible(unicodedata.normalize("NFC", barred(passage.text, spans)))
        for reading in scan(facts_only(text)):
            if not reading.is_fact or reading.kind == "code":
                continue
            if is_said(reading, said):
                read += not is_said(reading, found)
                found |= own_values(reading)
            elif not is_said(reading, listed):
                listed |= own_values(reading)
                missing.append(fact_at(reading, text, passage.place, passage.line))
    return read + len(missing), missing


def left_out(passages: List[Passage], facts: List[Fact]) -> List[Fact]:
    """The facts that stand in no passage, however the document writes them."""
    said = said_in(visible(unicodedata.normalize("NFC", passage.text)) for passage in passages)
    return [fact for fact in facts if not is_said(fact, said)]
