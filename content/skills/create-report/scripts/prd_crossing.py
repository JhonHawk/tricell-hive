"""Write what each area lacks, from the counts and the lists of prd_links.py: the page of the main PDF with how many
rules, and the annex with which ones.

It takes the layout of prd_layout.py for its labels and pieces, as prd_annexes.py does; every text of the links file
goes through html.escape.
"""

import html


def page(layout, rows, whole, silent, annexes):
    """The band with the five areas, the table by theme and the notes. `whole` are the counts of every theme
    together, `silent` the tickets that cite no rule by theme, and `annexes` the names of the annexes."""
    labels, annex = layout.labels, annex_named(layout, annexes, "gaps")
    line = layout.count("crossingLine", whole.rules) + (" " + layout.label("codesIn", annex=annex) if annex else "")
    return '<header class="chapter-band crossing-band"><h1>%s</h1><p>%s</p>%s</header>%s%s%s%s' % (
        html.escape(labels["crossing"]), line, areas(layout, whole, annexes),
        layout.heading(labels["byTheme"]), table(layout, rows), legend(layout, whole), notes(layout, rows, silent))


def in_line(text):
    """A text that follows another one in its sentence."""
    return text[0].lower() + text[1:]


def annex_named(layout, annexes, key):
    """How a sentence names an annex, such as “annex B”, or an empty text when the document has none of that kind."""
    name = next((name.split(".")[0] for name in annexes if name.endswith(layout.labels[key])), "")
    return html.escape(in_line(name)).replace(" ", "\u00a0") if name else ""


def source(layout, one):
    if one is None:
        return layout.labels["notRead"]
    return html.escape(layout.label("readOn", source=one.source, date=layout.dated(one.read)))


def areas(layout, whole, annexes):
    """Five columns written row by row, so each kind of datum starts at one height whatever the length of the one above."""
    labels, no_data = layout.labels, layout.labels["noData"]
    document = labels["thisDocument"]
    at = lambda name, first, last: labels[name].format(pages="\x02pages:%s,%s\x03" % (first, last))
    themes = at("readsThemes", "theme-1", "end-theme-%d" % len(layout.themes))
    waits = at("readsPending", "pending", "end-pending") if whole.to_decide else themes
    stories = at("readsStories", "stories", "end-stories") + "; " if layout.prd.stories else ""
    criteria = at("readsCriteria", "criteria", "end-criteria") if layout.prd.criteria else labels["noCriteria"]
    annex = annex_named(layout, annexes, "provenance")
    screens = None if whole.screens is None else whole.rules - whole.screens
    tickets = None if whole.closed is None else whole.rules - whole.closed - whole.open - whole.unknown
    if whole.unknown and not tickets:
        tickets = None
    figures = (whole.to_decide, screens, whole.rules - whole.compared, tickets, whole.rules - whole.tested)
    beside = {"Development": layout.label("alsoUnknown", n=whole.unknown, noData=no_data) if tickets and whole.unknown else "",
              "Testing": layout.count("alsoUrgent", whole.urgent) if whole.urgent else ""}
    columns = list(zip(("Product", "Design", "Architecture", "Development", "Testing"), figures,
                       (document, source(layout, layout.links.designs), document, source(layout, layout.links.tickets), document),
                       (waits, stories + in_line(themes) if stories else themes, "; ".join(filter(None, (themes, annex))), themes, criteria)))
    lacks = lambda area, figure: "; ".join(filter(None, (labels["lacks" + area]["one" if figure == 1 else "other"], beside.get(area))))
    line = lambda name, text: '<div class="area-line"><b>%s</b>%s</div>' % (labels[name], text)
    return '<div class="areas">%s</div>' % "".join(
        ['<b class="area-name">%s</b>' % labels["area" + area] for area, *_ in columns]
        + ['<span class="area-figure">%s</span>' % (no_data if figure is None else figure) for _, figure, *_ in columns]
        + ['<span class="area-lacks">%s</span>' % lacks(area, figure) for area, figure, *_ in columns]
        + [line("areaSource", one) for _, _, one, _ in columns]
        + [line("areaReads", reads) for *_, reads in columns]
        + [line("areaHands", labels["hands" + area]) for area, *_ in columns])


def table(layout, rows):
    """A row per theme; the bar of a source and its figure are two columns."""
    labels, no_data = layout.labels, layout.labels["noData"]
    figure = lambda number: '<td class="number%s">%d</td>' % ("" if number else " zero", number)

    def covered(rules, closed, still_open=0, unknown=0):
        """The bar of what a theme has, in pieces as wide as their counts, and its figure."""
        if closed is None or unknown and not closed + still_open:
            return '<td><span class="coverage no-data"></span></td><td class="number zero">%s</td>' % no_data
        pieces = (("covered", closed), ("open", still_open), ("missing", rules - closed - still_open - unknown), ("unknown", unknown))
        cell = figure(closed + still_open)
        return '<td><span class="coverage">%s</span></td>%s' % (
            "".join('<i class="%s" style="flex-grow:%d"></i>' % (kind, count) for kind, count in pieces if count),
            cell.replace("</td>", "<small>%d %s</small></td>" % (unknown, no_data)) if unknown else cell)

    out = []
    for row in rows:
        who = "; ".join(layout.inline(name) for name in row.who) or labels["noOwner"] if row.to_decide else ""
        out.append('<tr><td class="theme-name">%s</td>%s<td class="waits"><span class="%s">%d</span></td><td class="who">%s</td>%s%s%s%s</tr>' % (
            html.escape(row.name), figure(row.rules), "state warn" if row.to_decide else "zero", row.to_decide, who[:1].upper() + who[1:],
            '<td class="number"><span class="no-data">%s</span></td>' % no_data if row.screens is None else figure(row.screens),
            covered(row.rules, row.compared), covered(row.rules, row.closed, row.open, row.unknown), covered(row.rules, row.tested)))
    head = lambda area, name, span: '<th%s%s>%s<small>%s</small></th>' % (
        ' colspan="%d"' % span if span > 1 else "", "" if span > 1 else ' class="number"', labels["area" + area], labels[name])
    return ('<table class="crossing-table"><colgroup>%s</colgroup><thead><tr><th>%s</th><th class="number">%s</th>%s</tr></thead><tbody>%s</tbody></table>' % (
        "".join('<col class="%s">' % name for name in ("", "rules", "waits", "who", "screens") + ("share", "share-figure") * 3),
        labels["theme"], labels["rules"],
        head("Product", "columnProduct", 2) + head("Design", "columnDesign", 1) + head("Architecture", "columnArchitecture", 2)
        + head("Development", "columnDevelopment", 2) + head("Testing", "columnTesting", 2), "".join(out)))


def legend(layout, whole):
    """What each piece of a bar means, only those the page has."""
    shown = [("covered", True), ("open", whole.open), ("missing", True), ("unknown", whole.unknown or whole.closed is None or whole.screens is None)]
    return '<p class="legend crossing-legend">%s</p>' % "".join(
        '<span><i class="%s"></i>%s</span>' % (kind, layout.labels["legend" + kind.capitalize()]) for kind, is_shown in shown if is_shown)


def notes(layout, rows, silent):
    """What the counts ask someone to look at; each note only when it has something."""
    found = [
        ("noteSilent", [(number, theme) for theme, number in silent]),
        ("noteContradicts", [(row.contradicts, row.name) for row in rows if row.contradicts]),
        ("noteUrgent", [(row.urgent, row.name) for row in rows if row.urgent])]
    each = lambda number, theme: layout.label("ofTheme" if theme else "ofNoTheme", n=number, theme=theme)
    found = ["<div><b>%s</b> %s.</div>" % (
        layout.count(name, sum(number for number, _ in themes)),
        html.escape("; ".join(each(*one) for one in themes) if len(themes) > 1 else themes[0][1] or layout.labels["wholeDocument"]))
        for name, themes in found if themes]
    return '<div class="crossing-notes">%s</div>' % "".join(found) if found else ""


def gaps(layout, rows, whole):
    """For each area, the rules that still need its work: a row per theme with how many they are and their codes."""
    labels, links = layout.labels, layout.links

    def listed(area, kind, lacks, read="", note=""):
        found = [row.gaps[kind] for row in rows]
        count = labels["noData"] if None in found else sum(map(len, found))
        lines = "".join('<tr><td>%d</td><td class="theme-name">%s</td><td class="number">%d</td><td>%s</td><td class="codes">%s</td></tr>' % (
            at, html.escape(row.name), len(row.gaps[kind]), layout.label("ofTotal", n=row.rules),
            ", ".join(run.replace(" ", "\u00a0") for run in layout.codes(row.gaps[kind]).split(", "))) for at, row in enumerate(rows, 1) if row.gaps[kind])
        note = note if lines else labels["notRead"] + "." if None in found else labels["gapNone"]
        return layout.section_head("%s: %s" % (labels["area" + area], lacks), side=read, count=count) + ('<p class="note">%s</p>' % note if note else "") + (
            '<table class="gaps"><colgroup><col class="at"><col class="theme"><col class="count"><col class="total"><col></colgroup><thead><tr>'
            '<th colspan="2">%s</th><th colspan="2">%s</th><th>%s</th></tr></thead><tbody>%s</tbody></table>' % (
                labels["theme"], labels["rules"], labels["codesColumn"], lines) if lines else "")

    lacks = lambda area: labels["lacks" + area]["other"]
    urgent = [number for row in rows for number in row.gaps["Urgent"]]
    out = [listed("Product", "Product", lacks("Product")),
           listed("Design", "Design", lacks("Design"), source(layout, links.designs) if links.designs else ""),
           listed("Architecture", "Architecture", lacks("Architecture"))]
    if whole.contradicts:
        out.append(listed("Architecture", "Contradicts", labels["gapContradicts"]))
    read = source(layout, links.tickets) if links.tickets else ""
    if not whole.unknown or any(row.gaps["Development"] for row in rows):  # when no ticket cites a rule, all of them are unknown
        out.append(listed("Development", "Development", lacks("Development"), read))
    if whole.unknown:
        out.append(listed("Development", "Unknown", labels["gapUnknown"], read, labels["gapUnknownNote"]))
    return "".join(out) + listed("Testing", "Testing", lacks("Testing"), note=layout.label("gapUrgent", codes='<span class="codes">%s</span>' % layout.codes(urgent)) if urgent else "")
