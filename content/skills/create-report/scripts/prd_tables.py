"""The tables that the author of a document writes: they always fit the column they are in.

The style sheet takes from each cell the width of its longest word, in ems. A table whose words do not fit gets smaller
type and then narrower spaces, and only one that does not fit even so cuts its words, the long ones, so no word is cut
in a table that has room.
"""

import html
import re

NARROW = 16  # ems: the words of a table this narrow fit in every column of the document
SHORT_WORD = 4  # ems: a column this narrow keeps its words whole while the others give up room
CODE_ROOM, CODE_LETTER = 6, 0.53  # ems: code and web addresses break anywhere, but not in a column narrower than this; and one of its letters
PADDING = 0.86  # ems between a column and the next one: 8 of 9.3 points
SPARE = 1.01  # the pairs of letters that a font brings closer, or apart, are not counted

TABLE = re.compile(r"<table>.*?</table>", re.S)
ROW = re.compile(r"<tr>(.*?)</tr>", re.S)
CELL = re.compile(r"<(t[hd])([^>]*)>(.*?)</\1>", re.S)
CODE_SPAN = re.compile(r"<code>(.*?)</code>", re.S)
BREAK = re.compile(r"\s+|(?<=[-–—/])(?=[^\W\d])")


def words_width(tag, attributes, content, ems):
    """The width of the longest piece of a cell that the browser does not break."""
    weight = 600 if tag == "th" or "<strong>" in content or "<b>" in content else 400
    text = html.unescape(re.sub(r"<[^>]+>", "", CODE_SPAN.sub(" ", content))).strip()
    pieces = [text] if 'class="short"' in attributes else BREAK.split(text)
    code = [min(CODE_LETTER * len(html.unescape(span)), CODE_ROOM) for span in CODE_SPAN.findall(content)] + [CODE_ROOM] * ('<a href="http' in content)
    return SPARE * max([ems(piece, weight) for piece in pieces] + code)


def fitted(markup, ems):
    """The markup with the measures of each table that some column could be too narrow for."""

    def measured(found):
        table, needed = found.group(), {}
        for row in ROW.findall(table):
            for column, (tag, attributes, content) in enumerate(CELL.findall(row)):
                needed[column] = max(needed.get(column, 1), words_width(tag, attributes, content, ems))
        total = sum(needed.values()) + PADDING * (len(needed) - 1)
        if total <= NARROW:
            return table

        words = sum(needed.values())
        kept = sum(width for width in needed.values() if width <= SHORT_WORD)
        if kept > words / 2:
            kept = 0

        def share(at):
            """The part of the room of the long words that a column takes, or 0 for one that keeps its width."""
            return 0 if kept and needed[at] <= SHORT_WORD else needed[at] / (words - kept)

        def with_widths(row):
            return "<tr>%s</tr>" % "".join('<%s%s style="--word:%.2f;--share:%.4f">%s</%s>' % (tag, attributes, needed[at], share(at), content, tag)
                                           for at, (tag, attributes, content) in enumerate(CELL.findall(row.group(1))))
        return '<div class="fitted" style="--need:%.2f;--words:%.2f;--kept:%.2f;--gaps:%d">%s</div>' % (
            total, words, kept, max(len(needed) - 1, 1), ROW.sub(with_widths, table))
    return TABLE.sub(measured, markup)
