"""What each annex of a requirement document holds, as markup. Standard library only.

`contents` takes the Layout of prd_layout.py, whose pieces write every text, so all of it comes out escaped.
"""

import html
import re


WEB_LINK = re.compile(r"(?i)\]\(http")


def contents(layout, unplaced):
    """The name, the line under it and the markup of each annex. `unplaced` is the text that stands nowhere else."""
    prd, labels, found = layout.prd, layout.labels, []
    if layout.links and layout.themes:
        found.append((labels["gaps"], labels["gapsLine"], layout.gaps()))
    if layout.cancelled:
        found.append((labels["cancelledRules"], layout.count("cancelledLine", len(layout.cancelled)), cancelled_rules(layout)))
    number, table = provenance(layout)
    if number:
        found.append((labels["provenance"], layout.count("provenanceLine", number), table))
    if prd.versions:
        found.append((labels["history"], layout.count("historyLine", len(prd.versions)), history(layout)))
    if prd.notes:
        found.append((labels["notes"], labels["notesLine"], notes(layout)))
    found += [(section.title, labels["unknownLine"], layout.whole(section.body)) for section in prd.unknown]
    if unplaced:
        found.append((labels["outside"], labels["outsideLine"], outside(layout, sorted(unplaced))))
    return found


def comparison(layout, rule):
    """What the verdict of a rule tells of the code; nothing when it only says that nobody compared them."""
    text = rule.verdict if rule.verdict_kind != "not-checked" else rule.verdict_rest
    return layout.inline(layout.dated(text[:1].upper() + text[1:]))


def cancelled_rules(layout):
    rows, labels = [], layout.labels
    for rule in layout.cancelled:
        beside = [layout.inline(layout.dated(layout.source(rule)))] if rule.source else []
        beside += [comparison(layout, rule)] * bool(comparison(layout, rule))
        if rule.state_rest:
            beside.append(layout.inline(layout.dated(rule.state_rest)))
        rows.append('<tr id="%s"%s><td><span class="code">%s</span><span class="priority">%s</span></td><td>%s%s</td><td>%s</td><td>%s</td></tr>' % (
            rule.key, layout.at(rule.line), rule.code, rule.priority, layout.rule_text(rule), '<p class="beside">%s</p>' % " · ".join(beside) if beside else "",
            html.escape(rule.cancelled_in), layout.codes(rule.replaced_by) if rule.replaced_by else labels["noReplacement"]))
    return '<table class="cancelled-rules"><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>%s</tbody></table>' % (
        labels["rule"], labels["itSaid"], labels["versionColumn"], labels["replacedBy"], "".join(rows))


def provenance(layout):
    """The rules whose theme does not hold their whole source, with the addresses of its links, or their verdict: how many, and their table."""
    rows, labels = [], layout.labels
    for rule in (rule for theme in layout.themes for section in theme.sections for rule in section.rules):
        compared, source = comparison(layout, rule), layout.source(rule)
        if compared or WEB_LINK.search(source) or source != layout.short_source(rule):
            rows.append('<tr%s><td><span class="code">%s</span></td><td>%s</td><td>%s</td></tr>' % (
                layout.at(rule.line), rule.code, layout.inline(layout.dated(source)), compared))
    note = '<p class="note">%s</p>' % labels["provenanceNote"] if len(rows) < len(layout.live) else ""
    return len(rows), '%s<table class="provenance"><thead><tr><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>%s</tbody></table>' % (
        note, labels["rule"], labels["source"], labels["comparison"], "".join(rows))


def history(layout):
    return '<div class="two-columns history">%s</div>' % "".join(
        "<h3%s>%s</h3>%s" % (layout.at(version.line), layout.inline(layout.dated(version.title)),
                             layout.whole(layout.dated(version.raw), line=version.line)) for version in layout.prd.versions)


def notes(layout):
    """What the document says before its first section and before its first rule, except its terms."""
    out, waiting = [], []
    for block in layout.prd.notes:
        if block.kind == "text" and re.fullmatch(r"[^\n.]{1,60}:", block.text):  # the title of what follows
            out += [layout.whole(waiting), layout.heading(block.text[:-1], level=3, line=block.line)]
            waiting = []
        else:
            waiting.append(block)
    return "".join(out) + layout.whole(waiting)


def outside(layout, blocks):
    return "".join(layout.entry('<span class="line">%s</span>' % layout.label("line", line=block.line), layout.convert(block.text), line=block.line)
                   for block in blocks)
