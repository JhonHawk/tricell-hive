"""Read the file of the tickets and designs that cite the rules of a requirement document, and find what each area lacks.

Standard library only; it reads text and prints nothing. The file is written for the program, so an error of its
shape raises InputError. What a ticket or a design cites was written by someone else in another tool: a code that
does not count comes back in `ignored`, and every text is plain text.

A source that was not read is None and never zero. A ticket that cites no rule says nothing of its theme, so the
rules of the theme that no other ticket cites count apart, as unknown.
"""

import datetime
import importlib.util
import re
import sys
from pathlib import Path
from typing import Dict, List, NamedTuple, Optional, Set, Tuple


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
coverage = reader.coverage

SIZE_LIMIT = 1000000  # bytes of the file


class Tickets(NamedTuple):
    source: str
    read: str  # the day, as 2026-10-07
    closed: Set[int]  # the rules that a closed ticket cites
    open: Set[int]  # those that only open tickets cite
    unknown: Set[int]  # those no ticket cites, in the reach of a ticket that cites none
    silent: List[Tuple[str, int]]  # the tickets that cite no rule, by theme, which is empty when they reach the whole document


class Designs(NamedTuple):
    source: str
    read: str
    shown: Set[int]  # the rules with an approved screen


class Links(NamedTuple):
    tickets: Optional[Tickets]
    designs: Optional[Designs]
    ignored: List[Tuple[str, str]]  # the id of a ticket or design and what of it does not count


class Row(NamedTuple):
    """What a theme has and lacks. A count is None when its source was not read."""
    name: str
    rules: int
    to_decide: int
    who: Tuple[str, ...]
    screens: Optional[int]
    compared: int
    closed: Optional[int]
    open: Optional[int]
    unknown: int
    tested: int
    contradicts: int
    urgent: int  # P0 and P1 rules without a test
    gaps: Dict[str, Optional[List[int]]]  # what `gaps` finds, the rules behind the counts


def is_day(value):
    try:
        return bool(re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}", value)) and bool(datetime.date(*map(int, value.split("-"))))
    except (TypeError, ValueError):
        return False


SOURCE = {"source": reader.TEXT, "read": ("a day such as 2026-10-07", is_day), "items": reader.LIST}
KINDS = {"tickets": ({"id": reader.TEXT, "done": reader.YES_OR_NO, "covers": reader.TEXT, "theme": reader.TEXT}, ("covers", "theme")),
         "designs": ({"id": reader.TEXT, "approved": reader.YES_OR_NO, "rules": reader.TEXT}, ())}


def shape_problems(data):
    """What is wrong with the keys and types of the file."""
    anything = ("", lambda value: True)
    problems = reader.object_problems(data, "the file", dict.fromkeys(KINDS, anything), KINDS)
    for kind in KINDS if not problems else ():
        if kind not in data:
            continue
        here = reader.object_problems(data[kind], kind, SOURCE)
        for at, item in enumerate(data[kind]["items"] if not here else [], 1):
            here += reader.object_problems(item, "%s, item %d" % (kind, at), *KINDS[kind])
        problems += here
    return problems


def read_links(text, name, rules, themes, shown=reader.flat):
    """The links of the document. `themes` are those of their file, or None without one. Raise InputError, as reader.read_themes does."""
    data = reader.read_json(text, name)
    problems = shape_problems(data)
    if problems:
        reader.refuse(name, problems)
    cancelled, ignored = reader.cancelled_codes(rules), []

    def counted(item, numbers, ranges):
        """The live rules among those an item cites; it reports the ones it names that are not."""
        active, invalid = coverage.classify(numbers, ranges, cancelled)
        ignored.extend((item["id"], "R%d is %s" % (number, invalid[number])) for number in sorted(invalid))
        return active

    def read_items(kind, read):
        """What `read` gives for each item of a section, with the place of the item in the message of its error."""
        found = []
        for at, item in enumerate(data[kind]["items"], 1):
            try:
                found.append(read(item))
            except reader.InputError as error:
                problems.append("%s, item %d, “%s”: %s" % (kind, at, shown(item["id"]), error))
            except ValueError:  # Python reads no number of more than 4,300 digits
                problems.append("%s, item %d, “%s”: it cites a code that is too long to be one" % (kind, at, shown(item["id"])))
        return found

    reach = {}  # the rules by the name of their theme, which two themes may share
    for theme in themes or ():
        reach.setdefault(reader.flat(theme.name), set()).update(rule.number for section in theme.sections for rule in section.rules)

    def read_ticket(item):
        """The rules a ticket cites, and its theme when it cites none, otherwise None."""
        theme = reader.flat(item.get("theme", ""))
        if theme and themes is not None and theme not in reach:
            raise reader.InputError("“%s” is not a theme of the document" % shown(theme))
        line = item.get("covers", "")
        if line and not any(map(coverage.COVERS_LINE_RE.match, line.split("\n"))):
            raise reader.InputError("covers must be the line of the ticket that starts with “Covers:” or “Cubre:”")
        numbers, ranges, malformed, says = coverage.draft_citation(line)
        ignored.extend((item["id"], "part of its line is no code: “%s”" % text) for text, _ in malformed)
        silent = not says or malformed and not numbers
        return item["done"], counted(item, numbers, ranges), (theme if themes is not None else "") if silent else None

    def read_design(item):
        numbers, ranges, rest, open_list = coverage.scan_citation(item["rules"])
        if not numbers or rest or open_list:
            raise reader.InputError("rules holds something that is no code or range: “%s”" % shown(rest or item["rules"]))
        active = counted(item, numbers, ranges)
        return active if item["approved"] else set()

    tickets = designs = None
    if "tickets" in data:
        found, live = read_items("tickets", read_ticket), {number for number in cancelled if not cancelled[number]}
        closed = set().union(*(cited for done, cited, _ in found if done))
        cited = closed.union(*(cited for _, cited, _ in found))
        silent = [theme for _, _, theme in found if theme is not None]
        unknown = set().union(*(reach[theme] if theme else live for theme in silent)) - cited
        tickets = Tickets(reader.flat(data["tickets"]["source"]), data["tickets"]["read"], closed, cited - closed, unknown,
                          [(theme, silent.count(theme)) for theme in dict.fromkeys(silent)])
    if "designs" in data:
        shown = set().union(*read_items("designs", read_design))
        designs = Designs(reader.flat(data["designs"]["source"]), data["designs"]["read"], shown)
    if problems:
        reader.refuse(name, problems)
    return Links(tickets, designs, ignored)


def gaps(rules, links, tested):
    """The numbers of the rules each area still has to work on, one for each rule. None when nobody read their source."""
    tickets, designs = links.tickets, links.designs
    known = tickets.closed | tickets.open | tickets.unknown if tickets else set()
    which = lambda is_missing: [rule.number for rule in rules if is_missing(rule)]
    return {
        "Product": which(lambda rule: rule.kind == "to-decide"),
        "Design": which(lambda rule: rule.number not in designs.shown) if designs else None,
        "Architecture": which(lambda rule: not rule.verdict or rule.verdict_kind == "not-checked"),
        "Contradicts": which(lambda rule: rule.verdict_kind == "contradicts"),
        "Development": which(lambda rule: rule.number not in known) if tickets else None,
        "Unknown": which(lambda rule: rule.number in tickets.unknown) if tickets else [],
        "Testing": which(lambda rule: rule.number not in tested),
        "Urgent": which(lambda rule: rule.number not in tested and rule.priority in ("P0", "P1"))}


def rows(themes, links, tested, deciders):
    """What each theme has and lacks. `tested` are the rules a criterion cites and `deciders` the names of who settles a rule to decide, by its number.

    Every count is of rules and not of codes, because a document may repeat a code.
    """
    found = []
    for theme in themes:
        rules = [rule for section in theme.sections for rule in section.rules]
        among = lambda numbers: sum(rule.number in numbers for rule in rules)
        lacks, tickets = gaps(rules, links, tested), links.tickets
        found.append(Row(
            name=theme.name, rules=len(rules), to_decide=len(lacks["Product"]),
            who=tuple(dict.fromkeys(name for number in lacks["Product"] for name in deciders.get(number, ()))),
            screens=len(rules) - len(lacks["Design"]) if links.designs else None,
            compared=len(rules) - len(lacks["Architecture"]),
            closed=among(tickets.closed) if tickets else None, open=among(tickets.open) if tickets else None,
            unknown=len(lacks["Unknown"]), tested=len(rules) - len(lacks["Testing"]), contradicts=len(lacks["Contradicts"]),
            urgent=len(lacks["Urgent"]), gaps=lacks))
    return found


def total(rows):
    """The same counts for the whole document."""
    add = lambda name: None if any(getattr(row, name) is None for row in rows) else sum(getattr(row, name) for row in rows)
    return Row(**dict({name: add(name) for name in Row._fields if name not in ("name", "who", "gaps")}, name="", who=(), gaps={}))
