"""The codes of a requirement document that another document cites and that it does not have or has cancelled.

Standard library only; it prints nothing. It informs: whoever writes the document decides what to do with each code.
"""

import re

# As the requirement document writes it, alone or joined to others, whose last one may lose its letter, as in R1-9;
# not a part of a name, a path or an address. A long dash after a code starts another phrase.
CODES = re.compile(r"(?<![\w.@#/\\-])R[1-9][0-9]*(?:\s?[-–—/]\s?R[1-9][0-9]*|[-–][1-9][0-9]*)*(?!\w|[-/\\.]\w)")


class RulesError(ValueError):
    """The requirement document cannot be used."""


def read(path, reader):
    """Each rule of the document by its code; of the rules that share one, the first that is in force."""
    try:
        text = path.read_bytes().decode("utf-8-sig")
    except (OSError, UnicodeDecodeError) as error:
        raise RulesError("cannot read %s: %s" % (path, getattr(error, "strerror", None) or "it is not UTF-8 text")) from error
    rules = {}
    for rule in reader.read_prd(text, path.stem).rules:
        if rule.code not in rules or rules[rule.code].kind == "cancelled":
            rules[rule.code] = rule
    if not rules:
        raise RulesError("%s has no rule; --rules takes a requirement document in PRD format." % path)
    return rules


def problem(code, rules):
    """What is wrong with a code, or nothing."""
    rule = rules.get(code)
    if rule is None:
        return "which it does not have"
    if rule.kind != "cancelled":
        return ""
    return "cancelled%s%s" % (" in version %s" % rule.cancelled_in if rule.cancelled_in else "",
                              ", replaced by %s" % ", ".join("R%d" % number for number in rule.replaced_by) if rule.replaced_by else "")


def lines(passages, rules, addresses, shown):
    """What the codes in the passages say, one line for each code and place; `addresses` matches the text that is not read."""
    cited = {}  # each code of a place, once, in the order of the document
    for passage in passages:
        for codes in CODES.finditer(addresses.sub(lambda found: " " * len(found.group()), passage.text)):
            for number in re.findall("[0-9]+", codes.group()):
                cited["R" + number, passage.line, passage.place] = problem("R" + number, rules)
    if not cited:
        return ["Rules: no code of a rule was found in the document."]
    every, missing = {code for code, _, _ in cited}, {code for code, _, _ in cited if code not in rules}
    cancelled = {code for (code, _, _), found in cited.items() if found} - missing
    count = "%d code%s read" % (len(every), "" if len(every) == 1 else "s")
    if not missing and not cancelled:
        return ["Rules: %s, all in force." % count]
    return ["Rules: %s, %d not in the requirement document and %d cancelled. This only informs." % (count, len(missing), len(cancelled))] + [
        "  %s: %s, %s" % ("line %d, %s" % (line, place) if line else place, code, shown(found, 160)) for (code, line, place), found in cited.items() if found]
