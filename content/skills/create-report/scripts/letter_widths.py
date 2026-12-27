"""How much room a text takes in the fonts of the printed documents, from the fonts themselves.

Standard library only; it reads assets/print/fonts.css. The pairs that a font brings closer are not counted, so a
text can print up to about 1% narrower or wider.
"""

import base64
import functools
import importlib.util
import re
import struct
import sys
import urllib.parse
from pathlib import Path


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


text_checks = sibling("text_checks")
FACE = re.compile(r'font-family:"([^"]+)";font-weight:([0-9]+)[^}]*?url\(data:font/woff;base64,([^)]+)\)')
MILLIMETER = 72 / 25.4  # points


@functools.lru_cache(maxsize=None)
def advances(family, weight):
    """The width of each character of a font, as a share of its size."""
    data = next(data for name, own, data in FACE.findall(text_checks.FONTS.read_text(encoding="utf-8")) if (name, int(own)) == (family, weight))
    font = base64.b64decode(urllib.parse.unquote(data))
    unit = struct.unpack_from(">H", text_checks.woff_table(font, b"head"), 18)[0]
    count = struct.unpack_from(">H", text_checks.woff_table(font, b"hhea"), 34)[0]
    widths = struct.unpack_from(">" + "Hh" * count, text_checks.woff_table(font, b"hmtx"))[::2]
    return {chr(code): widths[min(glyph, count - 1)] / unit for code, glyph in text_checks.mapped(text_checks.woff_table(font, b"cmap")).items()}


def ems(text, weight, family="Figtree"):
    """The width of a text as a multiple of its size. A character of another font counts as a square."""
    own = advances(family, weight)
    return sum(own.get(character, 1) for character in text)


def width(text, weight, points, family="Figtree"):
    """The width of a text in millimeters."""
    return ems(text, weight, family) * points / MILLIMETER


def cut(text, room, weight, points):
    """The text when it fits in `room` millimeters, otherwise its start and “…”."""
    if width(text, weight, points) <= room:
        return text
    while text and width(text + "…", weight, points) > room:
        text = text[:-1].rstrip()
    return text + "…"
