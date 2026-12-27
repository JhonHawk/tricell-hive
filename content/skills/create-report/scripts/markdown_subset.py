"""Convert the Markdown subset of Hive's documents to HTML.

Headings, paragraphs, lists, tables, block quotes, code, emphasis and links;
anything outside that subset stays as literal text. Standard library only.

The Markdown is untrusted text: every character of it is HTML-escaped, so
markup it carries shows as text, and a link becomes one only when it points to
http, https or mailto.
"""

import html
import re

SAFE_LINK = re.compile(r"(?i)^(https?://|mailto:)")
FENCE = re.compile(r"^( {0,3})(`{3,}|~{3,})")
HEADING = re.compile(r"^ {0,3}(#{1,6})[ \t]+((?:[^ \t\n]+(?:[ \t]+[^ \t\n]+)*?)?)(?:[ \t]+#+)?[ \t]*$")
RULE = re.compile(r"^ {0,3}([-*_])(\s*\1){2,}\s*$")
QUOTE = re.compile(r"^ {0,3}>\s?")
ITEM = re.compile(r"^(\s*)([-*+]|\d{1,9}[.)])\s+(.*)$")
DEEPEST = 10  # quotes and lists one inside another; deeper ones, which no page has room for, are text of the last level
MARKS = re.compile(r"^(?:\s*>)+\s?")
SHORT_CELL = 20  # characters: a column whose every cell is at most this long holds short values
SHORT_COLUMNS_TOTAL = 60  # characters: the short columns keep one line only while they fit together
TABLE_SEPARATOR = re.compile(r"^\s*(?:\|\s*)?:?-+:?(?:\s*\|\s*:?-+:?)*(?:\s*\|)?\s*$")


# What opens and what closes each emphasis, in the order they apply.
EMPHASIS = [(re.compile(opens), re.compile(closes), tag) for opens, closes, tag in (
    (r"\*\*(?!\s)", r"(?<!\s)\*\*", "strong"), (r"(?<!\w)__(?!\s)", r"(?<!\s)__(?!\w)", "strong"),
    (r"(?<![*\w])\*(?![\s*])", r"(?<![\s*])\*(?![*\w])", "em"), (r"(?<!\w)_(?![\s_])", r"(?<![\s_])_(?!\w)", "em"))]
# A target holds no token, so a code span never ends up inside an href; one level of parentheses belongs to the target.
TARGET = re.compile(r"\]\(((?:[^()\s\x00]|\([^()\s\x00]*\))+)\)")
LABEL = re.compile(r"(?<!!)\[(?=[^\]])")


def emphasized(text, opens, closes, tag):
    """The text with each pair of marks as an element. Without a mark that closes, no later one opens anything."""
    out, at = [], 0
    while True:
        start = opens.search(text, at)
        end = closes.search(text, start.end() + 1) if start else None
        if not end:
            return "".join(out) + text[at:]
        out += [text[at:start.start()], "<%s>" % tag, text[start.end():end.start()], "</%s>" % tag]
        at = end.end()


def linked(text, link):
    """The text with each [label](target) as `link` writes it from its label, its target and its whole text."""
    out, at, target = [], 0, TARGET.search(text)
    while target:
        label, after = LABEL.search(text, max(at, text.rfind("]", at, target.start()) + 1), target.start()), target.start() + 1
        if label:
            out += [text[at:label.start()], link(text[label.end():target.start()], target.group(1), text[label.start():target.end()])]
            at = after = target.end()
        target = TARGET.search(text, after)
    return "".join(out) + text[at:]


def inline(text):
    """Escape one run of text and apply emphasis, code spans and safe links."""
    tokens = []

    def keep(markup):
        tokens.append(markup)
        return "\x00%d\x00" % (len(tokens) - 1)

    def link(label, target, whole):
        if not SAFE_LINK.match(target):
            return whole
        return keep('<a href="%s">' % target) + label + keep("</a>")

    text = html.escape(text.replace("\x00", ""), quote=True)
    text = re.sub(r"`([^`]+)`", lambda m: keep("<code>%s</code>" % m.group(1)), text)
    # A target holds no token, so a code span never ends up inside an href; one level of
    # parentheses belongs to the target.
    text = linked(text, link)
    for opens, closes, tag in EMPHASIS:
        text = emphasized(text, opens, closes, tag)
    return re.sub(r"\x00(\d+)\x00", lambda m: tokens[int(m.group(1))], text)


def cells(row):
    row = row.strip()
    if row.startswith("|"):
        row = row[1:]
    if row.endswith("|") and not row.endswith("\\|"):
        row = row[:-1]
    return [cell.replace("\\|", "|").strip() for cell in re.split(r"(?<!\\)\|", row)]


def starts_table(lines, i):
    """A header row with a pipe, then a separator row with the same number of cells."""
    return ("|" in lines[i] and i + 1 < len(lines) and "|" in lines[i + 1]
            and bool(TABLE_SEPARATOR.match(lines[i + 1])) and len(cells(lines[i])) == len(cells(lines[i + 1])))


def opens_fence(line):
    """The fence a line opens, or None. A backtick fence holds no backtick after it: that is inline code."""
    match = FENCE.match(line)
    if match and match.group(2)[0] == "`" and "`" in line[match.end():]:
        return None
    return match


def is_text_number(match):
    """An ordered marker other than 1 on a line that continues text is text, such as a year."""
    return is_ordered(match) and match.group(2)[:-1] != "1"


def render_table(head, rows):
    """Render a table; columns of short values stay on one line so the long column takes the wrapping."""
    widths = {}
    for row in [head] + rows:
        for column, cell in enumerate(row):
            widths[column] = max(widths.get(column, 0), len(cell))
    short = {column for column, width in widths.items() if width <= SHORT_CELL}
    # Only when those columns fit together: a table of nothing but short columns must stay free to wrap.
    if sum(widths[column] for column in short) > SHORT_COLUMNS_TOTAL or len(short) == len(widths):
        short = set()

    def cell(tag, column, text):
        return "<%s%s>%s</%s>" % (tag, ' class="short"' if column in short else "", inline(text), tag)

    table = ["<table>", "<thead><tr>%s</tr></thead>" % "".join(cell("th", c, t) for c, t in enumerate(head)),
             "<tbody>"]
    for row in rows:
        table.append("<tr>%s</tr>" % "".join(cell("td", c, t) for c, t in enumerate(row)))
    return "\n".join(table + ["</tbody>", "</table>"])


def is_ordered(match):
    return match.group(2)[0].isdigit()


def interrupts_paragraph(lines, i):
    """Whether line i starts a block although it directly follows paragraph text."""
    line = lines[i]
    if opens_fence(line) or HEADING.match(line) or RULE.match(line) or QUOTE.match(line) or starts_table(lines, i):
        return True
    item = ITEM.match(line)
    return bool(item) and not is_text_number(item)


def take_fence(lines, i):
    """Return the lines of the fenced block that opens at i, and the index after it."""
    indent, fence = opens_fence(lines[i]).groups()
    body, i = [], i + 1
    while i < len(lines):
        closing = lines[i].strip()
        if closing and set(closing) == {fence[0]} and len(closing) >= len(fence):
            return body, i + 1
        body.append(lines[i][len(indent):] if lines[i].startswith(indent) else lines[i].lstrip())
        i += 1
    return body, i


def take_list(lines, i):
    """Return the lines of the list that starts at i, and the index after it."""
    first = ITEM.match(lines[i])
    indent, ordered = len(first.group(1)), is_ordered(first)

    def belongs(line):
        item = ITEM.match(line)
        if item and len(item.group(1)) <= indent + 1:
            return is_ordered(item) == ordered
        return len(line) - len(line.lstrip()) >= indent + 2

    block, i = [lines[i]], i + 1
    while i < len(lines):
        if not lines[i].strip():
            j = i
            while j < len(lines) and not lines[j].strip():
                j += 1
            if j == len(lines) or not belongs(lines[j]):
                break
            block.extend(lines[i:j])
            i = j
        elif belongs(lines[i]):
            block.append(lines[i])
            i += 1
        elif not ITEM.match(lines[i]) and block[-1].strip() and not interrupts_paragraph(lines, i):
            block.append(lines[i])  # an unindented line that continues the item above it
            i += 1
        else:
            break
    return block, i


def render_list(block, depth=0):
    """Render one list; what follows an item's own text nests under it as blocks."""
    first = ITEM.match(block[0])
    indent, ordered = len(first.group(1)), is_ordered(first)
    items = []
    for line in block:
        item = ITEM.match(line)
        if item and len(item.group(1)) <= indent + 1:
            items.append((item.group(3), []))
        else:
            items[-1][1].append(line)
    start = first.group(2)[:-1] if ordered else "1"
    out = ['<ol start="%s">' % int(start) if ordered and int(start) != 1 else "<ol>" if ordered else "<ul>"]
    for text, rest in items:
        text, k = [text], 0
        flat = [line.lstrip() for line in rest]
        while k < len(rest) and flat[k] and not (
                (ITEM.match(flat[k]) and not is_text_number(ITEM.match(flat[k]))) or opens_fence(flat[k])
                or QUOTE.match(flat[k]) or starts_table(flat, k)):
            text.append(flat[k])
            k += 1
        children = [line for line in rest[k:]]
        margin = min((len(c) - len(c.lstrip()) for c in children if c.strip()), default=0)
        nested = convert_lines([c[margin:] for c in children], depth + 1)
        out.append("<li>%s%s</li>" % (inline(" ".join(text)), "\n%s\n" % nested if nested else ""))
    out.append("</ol>" if ordered else "</ul>")
    return "\n".join(out)


def convert(markdown):
    """Convert the Markdown subset to HTML; anything outside it stays as literal text."""
    return convert_lines(markdown.replace("\r\n", "\n").replace("\r", "\n").expandtabs(4).split("\n"))


def convert_lines(lines, depth=0):
    if depth >= DEEPEST:
        lines = [MARKS.sub("", line) for line in lines]
    out, i = [], 0
    while i < len(lines):
        line = lines[i]
        if not line.strip():
            i += 1
        elif opens_fence(line):
            body, i = take_fence(lines, i)
            out.append("<pre><code>%s\n</code></pre>" % html.escape("\n".join(body), quote=True))
        elif HEADING.match(line):
            level, text = HEADING.match(line).groups()
            out.append("<h%d>%s</h%d>" % (len(level), inline(text), len(level)))
            i += 1
        elif RULE.match(line):
            out.append("<hr>")
            i += 1
        elif QUOTE.match(line):
            body = []
            while i < len(lines) and QUOTE.match(lines[i]):
                body.append(QUOTE.sub("", lines[i], count=1))
                i += 1
            out.append("<blockquote>\n%s\n</blockquote>" % convert_lines(body, depth + 1))
        elif starts_table(lines, i):
            head, i = cells(line), i + 2
            rows = []
            while i < len(lines) and lines[i].strip() and "|" in lines[i]:
                rows.append(cells(lines[i]))
                i += 1
            out.append(render_table(head, rows))
        elif ITEM.match(line) and depth < DEEPEST:
            block, i = take_list(lines, i)
            out.append(render_list(block, depth))
        else:
            body = [line.strip()]
            i += 1
            while i < len(lines) and lines[i].strip() and not interrupts_paragraph(lines, i):
                body.append(lines[i].strip())
                i += 1
            out.append("<p>%s</p>" % inline(" ".join(body)))
    return "\n".join(out)
