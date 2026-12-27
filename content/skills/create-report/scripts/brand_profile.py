"""Read the brand profile of a printed document: its issuer, colors, logos and private terms.

Standard library only; it reads and never writes. A profile holds tax data and private words, so no
message repeats the value of `legalName`, `taxId`, `signer`, `rateTable` or `privateTerms`, only the key.
references/brand-profile.md describes the file for who writes it.
"""

import importlib.util
import json
import math
import os
import re
import sys
from pathlib import Path
from typing import Dict, List, NamedTuple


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


engine = sibling("print_engine")

FOLDER_NAME = re.compile(r"[a-z0-9][a-z0-9-]*")
HEX = re.compile(r"#[0-9a-fA-F]{6}")
SIGNER = ("name", "role", "email")
TEXTS = ("legalName", "taxId", "currency", "rateTable")
KEYS = ("name", "legalName", "taxId", "signer", "currency", "validityDays", "rateTable", "privateTerms",
        "colors", "areas", "logos")
# In the order they settle: each color is checked against the ones before it, so a failure blames one color.
COLORS = ("deep", "deep2", "tint", "on2", "hi", "accent", "key")
LOGOS = ("onDark", "mark")
AREAS = 4  # the fifth area color of base.css is always a mix of deep2

TEXT, SHAPE = 4.5, 3  # WCAG 2: the least contrast of text, and of a shape that carries meaning
# What base.css puts over what. `muted` and `deep-warn` are colors of base.css that no profile changes.
PAIRS = (("white", "deep", TEXT), ("white", "deep2", TEXT), ("white", "area-5", TEXT),
         ("on2", "deep", TEXT), ("on2", "deep2", TEXT), ("hi", "deep", TEXT), ("hi", "deep2", TEXT),
         ("deep", "tint", TEXT), ("muted", "tint", TEXT), ("accent", "white", TEXT), ("accent", "tint", TEXT),
         ("key", "white", SHAPE), ("key", "tint", SHAPE), ("deep-warn", "deep", SHAPE), ("deep-warn", "deep2", SHAPE),
         ("area", "white", TEXT))
FIXED = ("muted", "deep-warn")
OTHER_NAMES = {"white": "white", "muted": "the muted text", "deep-warn": "the amber",
               "area-5": "white over the fifth area color, mixed from deep2,"}

COLORLESS = 0.025  # OKLCH chroma under which a color has no hue to build a family from
# Lightness and chroma of a derived color; the hue is that of `deep`. They follow the neutral palette of base.css.
DERIVED = {"tint": (0.965, 0.012), "on2": (0.85, 0.03), "hi": (0.78, 0.12), "accent": (0.5, 0.16), "key": (0.6, 0.165)}
BAND = 0.06  # lightness between the cover and its band
DARKEST_BAND = 0.23  # below this lightness a band looks as black as a black cover

FILLED = "text that is not empty"
COLOR = "a color as #rrggbb"
IMAGE = "a PNG, JPEG, WebP or SVG file inside the folder of the profile, %d MB or less" % engine.IMAGES_LIMIT


class Brand(NamedTuple):
    name: str  # the issuer, printed where there is no logo
    variables: Dict[str, str]  # custom properties of base.css without their dashes
    logos: Dict[str, str]  # "onDark" and "mark", those the profile has, each as a data: address
    private_terms: List[str]


class ProfileError(Exception):
    """Why a profile cannot be used, as one message for the user, and its private terms, or None when they could not be read."""

    def __init__(self, message, private_terms=None):
        super().__init__(message)
        self.private_terms = private_terms


# Color: sRGB as #rrggbb, and OKLCH, where the same step of lightness looks the same in every hue.

def linear(color):
    """The red, green and blue of a color as light, from 0 to 1."""
    values = (int(color[at:at + 2], 16) / 255 for at in (1, 3, 5))
    return [v / 12.92 if v <= 0.04045 else ((v + 0.055) / 1.055) ** 2.4 for v in values]


def contrast(one, other):
    """The WCAG 2 contrast ratio of two colors."""
    low, high = sorted(0.2126 * r + 0.7152 * g + 0.0722 * b for r, g, b in (linear(one), linear(other)))
    return (high + 0.05) / (low + 0.05)


def oklch(color):
    """Lightness, chroma and hue, this one in radians."""
    r, g, b = linear(color)
    l, m, s = (max(v, 0) ** (1 / 3) for v in (0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b,
                                              0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b,
                                              0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b))
    a = 1.9779984951 * l - 2.4285922050 * m + 0.4505937099 * s
    b = 0.0259040371 * l + 0.7827717662 * m - 0.8086757660 * s
    return 0.2104542553 * l + 0.7936177850 * m - 0.0040720468 * s, math.hypot(a, b), math.atan2(b, a)


def light_of(lightness, chroma, hue):
    """The red, green and blue of an OKLCH color as light; outside 0 to 1 when no screen shows it."""
    a, b = chroma * math.cos(hue), chroma * math.sin(hue)
    l, m, s = ((lightness + x * a + y * b) ** 3 for x, y in (
        (0.3963377774, 0.2158037573), (-0.1055613458, -0.0638541728), (-0.0894841775, -1.2914855480)))
    return (4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
            -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
            -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s)


def shade(lightness, chroma, hue):
    """The #rrggbb of an OKLCH color, with less chroma when sRGB does not reach it."""
    fits = lambda value: all(-0.0001 <= v <= 1.0001 for v in light_of(lightness, value, hue))
    if not fits(chroma):
        low, high = 0, chroma
        for _ in range(12):
            middle = (low + high) / 2
            low, high = (middle, high) if fits(middle) else (low, middle)
        chroma = low
    values = (min(max(v, 0), 1) for v in light_of(lightness, chroma, hue))
    return "#" + "".join("%02x" % round(255 * (12.92 * v if v <= 0.0031308 else 1.055 * v ** (1 / 2.4) - 0.055))
                         for v in values)


def fifth_area(deep2):
    """What `--area-5` of base.css makes of deep2: 86% of it with white."""
    return "#" + "".join("%02x" % round(0.86 * int(deep2[at:at + 2], 16) + 0.14 * 255) for at in (1, 3, 5))


def base_colors():
    """The colors `:root` of base.css defines: the neutral palette and the ones no profile changes."""
    css = (engine.ASSETS / "base.css").read_text(encoding="utf-8")
    return dict(re.findall(r"--([\w-]+):(#[0-9a-f]{6});", css))


def failures(key, color, settled):
    """The pairs `color` breaks as `key` beside the settled colors: (the other name, its color, ratio, limit)."""
    known = dict(settled, white="#ffffff", **{key: color})
    if key == "deep2":
        known["area-5"] = fifth_area(color)
    found = []
    for over, under, limit in PAIRS:
        if (key in (over, under) or (key == "deep2" and under == "area-5")) and over in known and under in known:
            ratio = contrast(known[over], known[under])
            if ratio < limit:
                other = over if under == key else under
                found.append((other, known[other], ratio, limit))
    return found


def nearest_passing(key, target, settled):
    """The shade closest in lightness to an OKLCH target that breaks no pair. White or black always passes."""
    lightness, chroma, hue = target
    for step in range(501):
        for level in (lightness + step / 500, lightness - step / 500):
            if 0 <= level <= 1:
                color = shade(level, chroma, hue)
                if not failures(key, color, settled):
                    return color
    return shade(1 if key in ("tint", "on2", "hi") else 0, 0, 0)


def derived(key, deep, neutral, settled):
    """The color of a key the profile does not give."""
    lightness, chroma, hue = oklch(deep)
    if key == "deep2":
        band = nearest_passing(key, (max(lightness + BAND, DARKEST_BAND), chroma, hue), settled)
        if oklch(band)[0] < lightness + BAND / 2:  # a light cover leaves no room above it: the band goes darker
            band = nearest_passing(key, (lightness - BAND, chroma, hue), settled)
        return band
    if chroma < COLORLESS:
        return neutral[key] if not failures(key, neutral[key], settled) else nearest_passing(key, oklch(neutral[key]), settled)
    return nearest_passing(key, DERIVED[key] + (hue,), settled)


def contrast_problem(place, key, color, settled, given):
    """Return the problem of a given color, or None, and the color the next ones are checked against."""
    broken = failures(key, color, settled)
    if not broken:
        return None, color
    proposal = nearest_passing(key, oklch(color), settled)
    pairs = []
    for other, value, ratio, limit in broken:
        name = "colors." + other if other in COLORS else OTHER_NAMES[other]
        name += " as proposed," if other in COLORS and given[other] != value else ""
        pairs.append("%.2f:1 with %s %s, where it needs %s:1 or more" % (math.floor(ratio * 100) / 100, name, value, limit))
    return "%s: %s has too little contrast: %s; the nearest shade that passes is %s" % (
        place, color, "; ".join(pairs), proposal), proposal


def read_palette(colors, areas):
    """The variables of the valid colors of a profile, the missing ones derived, and the problems of contrast."""
    base, problems = base_colors(), []
    settled = {name: base[name] for name in FIXED}
    for key in COLORS:
        if key in colors:
            problem, settled[key] = contrast_problem("colors." + key, key, colors[key], settled, colors)
            problems += [problem] if problem else []
    for place, color in areas:
        problem, _ = contrast_problem("areas, item %d" % place, "area", color, {}, colors)
        problems += [problem] if problem else []
    if problems or "deep" not in colors:
        return {}, problems
    for key in COLORS:
        if key not in settled:
            settled[key] = derived(key, colors["deep"], base, settled)
    variables = {key: settled[key] for key in COLORS}
    variables.update(("area-%d" % place, color) for place, color in areas)
    return variables, problems


# The file.

def is_filled(value):
    return isinstance(value, str) and bool(value.strip())


def read_group(data, prefix, allowed, problems):
    """The known keys of an object, with a problem for each unknown one. `prefix` is empty at the top level."""
    listed = ", ".join(allowed)
    if not isinstance(data, dict):
        problems.append("%s: must be an object; allowed keys: %s" % (prefix, listed))
        return {}
    where = prefix + ": " if prefix else ""
    problems += ["%s%s is not a key; allowed: %s" % (where, engine.quoted(key), listed) for key in data if key not in allowed]
    return {key: data[key] for key in allowed if key in data}


def read_facts(data, problems):
    """Check the keys that hold text and numbers; return the private terms, or None when one cannot be read.

    No message here repeats a value: they are private.
    """
    if not is_filled(data.get("name")):
        problems.append("name: %s; allowed: %s" % ("is not valid" if "name" in data else "is missing", FILLED))
    texts = [(key, data[key]) for key in TEXTS if key in data]
    if "signer" in data:
        texts += [("signer." + key, value) for key, value in read_group(data["signer"], "signer", SIGNER, problems).items()]
    problems += ["%s: is not valid; allowed: %s" % (key, FILLED) for key, value in texts if not is_filled(value)]
    if is_filled(data.get("rateTable")) and not os.path.isabs(os.path.expanduser(data["rateTable"])):
        problems.append("rateTable: is not valid; allowed: an absolute path")
    days = data.get("validityDays", 1)
    if type(days) is not int or days < 1:  # `True` is an int for isinstance
        problems.append("validityDays: is not valid; allowed: a whole number, 1 or more")
    terms = data.get("privateTerms", [])
    if not isinstance(terms, list):
        problems.append("privateTerms: is not valid; allowed: a list of texts")
        return None
    problems += ["privateTerms, item %d: is not valid; allowed: %s" % (at, FILLED)
                 for at, term in enumerate(terms, 1) if not is_filled(term)]
    return [term.strip() for term in terms] if all(map(is_filled, terms)) else None


def read_colors(data, problems):
    """The variables of `colors` and `areas`."""
    given = read_group(data.get("colors", {}), "colors", COLORS, problems)
    if "deep" not in given and isinstance(data.get("colors", {}), dict):
        problems.append("colors.deep: is missing; allowed: %s, dark enough for white text" % COLOR)
    areas = data.get("areas", [])
    if not isinstance(areas, list) or len(areas) > AREAS:
        problems.append("areas: is not valid; allowed: a list of up to %d colors, each as #rrggbb" % AREAS)
        areas = []
    named = [("colors." + key, value) for key, value in given.items()]
    named += [("areas, item %d" % at, value) for at, value in enumerate(areas, 1)]
    is_color = lambda value: isinstance(value, str) and HEX.fullmatch(value) is not None
    problems += ["%s: %s is not valid; allowed: %s" % (place, engine.quoted(value) if isinstance(value, str) else "the value", COLOR)
                 for place, value in named if not is_color(value)]
    variables, found = read_palette({key: value for key, value in given.items() if is_color(value)},
                                    [(at, value) for at, value in enumerate(areas, 1) if is_color(value)])
    problems += found
    return variables


def read_logos(data, folder, problems):
    """Each logo as a data: address."""
    logos = {}
    for key, value in read_group(data.get("logos", {}), "logos", LOGOS, problems).items():
        if not is_filled(value):
            problems.append("logos.%s: is not valid; allowed: %s" % (key, IMAGE))
            continue
        try:
            logos[key] = engine.embedded_image(value, folder)
        except ValueError as error:
            problems.append("logos.%s: %s %s; allowed: %s" % (key, engine.quoted(value), error, IMAGE))
    return logos


def brands_folder():
    config = os.environ.get("XDG_CONFIG_HOME", "")
    return (Path(config) if os.path.isabs(config) else Path.home() / ".config") / "hive" / "brands"


def existing_profiles(brands):
    try:
        return sorted(path.name for path in brands.iterdir()
                      if FOLDER_NAME.fullmatch(path.name) and (path / "brand.json").is_file())
    except OSError:
        return []


def load(path):
    """The object the file holds."""
    try:
        if path.exists() and not path.is_file():
            raise ProfileError("%s: is not a file" % path)
        data = json.loads(path.read_bytes().decode("utf-8-sig"))
    except (FileNotFoundError, NotADirectoryError):
        raise ProfileError("there is no brand profile in %s; the profiles in %s: %s. To print without a brand, replace the "
                           "key brand of the document with issuer: and the name of who signs" % (
                               path.parent, path.parents[1], ", ".join(existing_profiles(path.parents[1])) or "none"), []) from None
    except OSError as error:
        raise ProfileError("%s: cannot be read: %s" % (path, error.strerror)) from None
    except json.JSONDecodeError as error:
        raise ProfileError("%s: is not valid JSON: line %d, column %d: %s" % (path, error.lineno, error.colno, error.msg)) from None
    except (ValueError, RecursionError):
        raise ProfileError("%s: is not valid JSON in UTF-8" % path) from None
    if not isinstance(data, dict):
        raise ProfileError("%s: must hold one object, { }, with these keys: %s" % (path, ", ".join(KEYS)))
    return data


def read_profile(name):
    """Return the Brand of a profile, or raise ProfileError with every problem of its file."""
    if not FOLDER_NAME.fullmatch(name):
        raise ProfileError("brand: %s is not the name of a profile; allowed: lowercase letters, digits and hyphens, "
                           "starting with a letter or a digit" % engine.quoted(name), [])
    folder, problems = brands_folder() / name, []
    path = folder / "brand.json"
    data = read_group(load(path), "", KEYS, problems)
    terms = read_facts(data, problems)
    if terms is None:  # the other messages quote the file, and one could repeat a private term
        raise ProfileError("\n".join(["%s cannot be used:" % path] + ["- " + problem for problem in problems if problem.startswith("privateTerms")]))
    variables = read_colors(data, problems)
    logos = read_logos(data, folder, problems)
    if problems:
        raise ProfileError("\n".join(["%s cannot be used:" % path] + ["- " + problem for problem in problems]), terms)
    return Brand(data["name"].strip(), variables, logos, terms)
