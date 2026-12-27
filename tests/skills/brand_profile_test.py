from pathlib import Path
import base64
import colorsys
import importlib.util
import json
import os
import re
import sys
import tempfile
import unittest
from unittest import mock


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "content/skills/create-report/scripts/brand_profile.py"
sys.dont_write_bytecode = True  # keep __pycache__ out of the distributed skill folder

SVG = b'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><path d="M0 0h1v1z"/></svg>'
PNG = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
FILES = {"logo-white.svg": SVG, "mark.png": PNG}
COMPLETE = {
    "name": "Example Company",
    "legalName": "Example Company, S.A. de C.V.",
    "taxId": "XAXX010101000",
    "signer": {"name": "Ana Example", "role": "Direction", "email": "ana@example.com"},
    "currency": "MXN",
    "validityDays": 30,
    "rateTable": "/absolute/path/rates.md",
    "privateTerms": ["internal-name"],
    "colors": {"deep": "#1f2a37", "deep2": "#2c3a4a", "on2": "#c9d3df", "hi": "#8fc0ff", "key": "#3b7de0",
               "accent": "#1F5FBF", "tint": "#eef3fb"},
    "areas": ["#1f5fbf", "#b4560f", "#08795a"],
    "logos": {"onDark": "logo-white.svg", "mark": "mark.png"},
}
MINIMAL = {"name": "Example Company", "colors": {"deep": "#1f2a37"}}
COLORS = {"deep", "deep2", "on2", "hi", "key", "accent", "tint"}

# What base.css puts over what, and the contrast it needs: 4.5 for text, 3 for shapes.
PAIRS = (
    ("white", "deep", 4.5), ("white", "deep2", 4.5), ("white", "accent", 4.5), ("white", "area-5", 4.5),
    ("on2", "deep", 4.5), ("on2", "deep2", 4.5), ("hi", "deep", 4.5), ("hi", "deep2", 4.5),
    ("deep", "tint", 4.5), ("accent", "tint", 4.5), ("muted", "tint", 4.5),
    ("key", "white", 3), ("key", "tint", 3), ("amber", "deep", 3), ("amber", "deep2", 3),
)


def load_module():
    spec = importlib.util.spec_from_file_location("brand_profile", str(SCRIPT))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def channels(color):
    return [int(color[at:at + 2], 16) / 255 for at in (1, 3, 5)]


def luminance(color):
    red, green, blue = (c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4 for c in channels(color))
    return 0.2126 * red + 0.7152 * green + 0.0722 * blue


def contrast(one, other):
    low, high = sorted((luminance(one), luminance(other)))
    return (high + 0.05) / (low + 0.05)


def broken_pairs(variables):
    colors = dict(variables, white="#ffffff", muted="#535e6f", amber="#ffc24d")
    colors["area-5"] = "#" + "".join("%02x" % round(255 * (0.86 * c + 0.14)) for c in channels(variables["deep2"]))
    return [(over, colors[over], under, colors[under], round(contrast(colors[over], colors[under]), 3))
            for over, under, limit in PAIRS if contrast(colors[over], colors[under]) < limit]


def hue(color):
    return colorsys.rgb_to_hsv(*channels(color))[0] * 360


class BrandProfileTest(unittest.TestCase):
    def setUp(self):
        self.brand_profile = load_module()
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.config = Path(temporary.name).resolve()
        self.brands = self.config / "hive/brands"
        environment = mock.patch.dict(os.environ, {"XDG_CONFIG_HOME": str(self.config)})
        environment.start()
        self.addCleanup(environment.stop)

    def write(self, profile, name="org-a", files=FILES):
        folder = self.brands / name
        folder.mkdir(parents=True, exist_ok=True)
        text = profile if isinstance(profile, str) else json.dumps(profile)
        (folder / "brand.json").write_text(text, encoding="utf-8")
        for file, data in files.items():
            (folder / file).write_bytes(data)
        return folder

    def read(self, profile, **options):
        self.write(profile, **options)
        return self.brand_profile.read_profile("org-a")

    def refusal(self, profile, **options):
        with self.assertRaises(self.brand_profile.ProfileError) as raised:
            self.read(profile, **options)
        return str(raised.exception)

    def test_a_complete_profile_keeps_what_it_gives(self):
        brand = self.read(COMPLETE)
        self.assertEqual(brand.name, "Example Company")
        self.assertEqual(brand.private_terms, ["internal-name"])
        self.assertEqual(brand.variables, dict(COMPLETE["colors"], **{
            "area-1": "#1f5fbf", "area-2": "#b4560f", "area-3": "#08795a"}))
        self.assertEqual(brand.logos, {
            "onDark": "data:image/svg+xml;base64," + base64.b64encode(SVG).decode(),
            "mark": "data:image/png;base64," + base64.b64encode(PNG).decode()})

    def test_the_two_required_keys_are_enough(self):
        brand = self.read(MINIMAL, files={})
        self.assertEqual((brand.name, brand.logos, brand.private_terms), ("Example Company", {}, []))
        self.assertEqual(set(brand.variables), COLORS)
        self.assertEqual(brand.variables["deep"], "#1f2a37")
        self.assertEqual(broken_pairs(brand.variables), [])

    def test_without_an_absolute_config_folder_it_reads_the_home_folder(self):
        self.write(MINIMAL)
        (self.config / "hive").rename(self.config / "moved")
        (self.config / ".config").mkdir()
        (self.config / "moved").rename(self.config / ".config/hive")
        for value in ("", "relative/folder"):
            with self.subTest(value), mock.patch.dict(os.environ, {"XDG_CONFIG_HOME": value, "HOME": str(self.config)}):
                self.assertEqual(self.brand_profile.read_profile("org-a").name, "Example Company")

    def test_a_missing_profile_names_the_folder_the_others_and_the_way_out(self):
        self.write(MINIMAL, name="org-b")
        self.write(MINIMAL, name="org-c")
        (self.brands / "without-file").mkdir()
        with self.assertRaises(self.brand_profile.ProfileError) as raised:
            self.brand_profile.read_profile("org-a")
        message = str(raised.exception)
        self.assertIn(str(self.brands / "org-a"), message)
        self.assertIn("org-b, org-c", message)
        self.assertNotIn("without-file", message)
        self.assertRegex(message, "without a brand.*brand.*issuer")

    def test_a_name_that_is_not_a_folder_name_is_refused_before_a_path_is_built(self):
        outside = self.brands.parent / "x"
        outside.mkdir(parents=True)
        (outside / "brand.json").write_text(json.dumps(MINIMAL), encoding="utf-8")
        self.brands.mkdir()
        for name in ("../x", str(outside), "", ".", "Org-A", "org_a", "-a", "org-a\n", "á"):
            with self.subTest(name), self.assertRaises(self.brand_profile.ProfileError) as raised:
                self.brand_profile.read_profile(name)
            self.assertIn("lowercase letters, digits and hyphens", str(raised.exception))

    def test_a_file_that_is_not_a_json_object_is_refused(self):
        for text, reason in (('{"name": "internal-name",}', "line 1"), ('["internal-name"]', "object"),
                             ("[" * 200000, "JSON")):
            with self.subTest(text[:30]):
                message = self.refusal(text)
                self.assertIn(str(self.brands / "org-a/brand.json"), message)
                self.assertIn(reason, message)
                self.assertNotIn("internal-name", message)

    @unittest.skipUnless(hasattr(os, "mkfifo"), "a named pipe needs a POSIX system")
    def test_a_named_pipe_does_not_hold_the_run(self):
        (self.brands / "org-a").mkdir(parents=True)
        os.mkfifo(str(self.brands / "org-a/brand.json"))
        with self.assertRaisesRegex(self.brand_profile.ProfileError, "is not a file"):
            self.brand_profile.read_profile("org-a")

    def test_each_wrong_value_names_its_key_and_what_is_allowed(self):
        text, color = "text that is not empty", "#rrggbb"
        cases = (
            ("name", 7, "name", text), ("name", " ", "name", text), ("legalName", None, "legalName", text),
            ("taxId", 10, "taxId", text), ("signer", "Ana", "signer", "name, role, email"),
            ("signer.email", [], "signer.email", text), ("currency", False, "currency", text),
            ("validityDays", "30", "validityDays", "whole number"), ("validityDays", 0, "validityDays", "whole number"),
            ("validityDays", True, "validityDays", "whole number"), ("rateTable", {}, "rateTable", text),
            ("rateTable", "rates.md", "rateTable", "absolute path"),
            ("privateTerms", "internal-name", "privateTerms", "list"),
            ("privateTerms", ["internal-name", ""], "privateTerms, item 2", text),
            ("colors", "#1f2a37", "colors", "deep"), ("colors.deep", "#12345", "colors.deep", color),
            ("colors.deep", "#1f2a37;}", "colors.deep", color), ("colors.hi", "red", "colors.hi", color),
            ("colors.tint", 5, "colors.tint", color), ("areas", "#1f5fbf", "areas", "4"),
            ("areas", ["#1f5fbf"] * 5, "areas", "4"), ("areas", ["#1f5fbf", "blue"], "areas, item 2", color),
            ("logos", [], "logos", "onDark, mark"), ("logos.mark", 3, "logos.mark", "PNG, JPEG, WebP or SVG"),
            ("color", "#1f2a37", "“color”", "privateTerms"), ("signer.phone", "55", "signer: “phone”", "email"),
            ("colors.dark", "#1f2a37", "colors: “dark”", "deep2"), ("logos.light", "a.svg", "logos: “light”", "onDark"),
        )
        for key, value, named, allowed in cases:
            with self.subTest(key=key, value=value):
                profile = json.loads(json.dumps(COMPLETE))
                holder = profile
                *path, last = key.split(".")
                for part in path:
                    holder = holder[part]
                holder[last] = value
                lines = self.refusal(profile).splitlines()
                self.assertEqual(len(lines), 2, lines)
                self.assertIn(str(self.brands / "org-a/brand.json"), lines[0])
                self.assertIn(named, lines[1])
                self.assertIn(allowed, lines[1])

    def test_one_run_reports_every_problem(self):
        message = self.refusal({"colour": 1, "colors": {"hi": "red"}, "areas": ["#ffffff"], "logos": {"mark": "no.svg"}})
        for part in ("“colour”", "name", "colors.deep", "colors.hi", "areas, item 1", "logos.mark"):
            self.assertIn(part, message)

    def test_no_message_repeats_a_private_value(self):
        message = self.refusal({
            "name": "", "legalName": ["PRIVATE-1"], "taxId": {"PRIVATE-2": "PRIVATE-3"},
            "signer": {"name": ["PRIVATE-4"], "role": {"PRIVATE-5": 1}, "email": 0}, "rateTable": ["PRIVATE-6"],
            "privateTerms": ["PRIVATE-7", ["PRIVATE-8"], ""], "colors": {"deep": "#ffffff"}, "logos": {"mark": "no.svg"}})
        self.assertIn("privateTerms, item 2", message)
        self.assertNotIn("PRIVATE", message)
        self.assertNotIn("PRIVATE", self.refusal({"signer": "PRIVATE-1", "privateTerms": "PRIVATE-2"}))

    def test_a_logo_outside_the_folder_or_missing_is_refused(self):
        folder = self.write(MINIMAL)
        (self.brands / "outside.svg").write_bytes(SVG)
        (folder / "link.svg").symlink_to(self.brands / "outside.svg")
        for logo, reason in (("no.svg", "does not exist"), ("../outside.svg", "outside"), ("link.svg", "outside"),
                             ("/outside.svg", "absolute path")):
            with self.subTest(logo):
                message = self.refusal(dict(MINIMAL, logos={"onDark": logo}))
                self.assertRegex(message, "logos.onDark: .*%s.*%s" % (re.escape(logo), reason))

    def test_a_color_without_contrast_proposes_a_shade_that_passes(self):
        gray = self.refusal({"name": "Example", "colors": {"deep": "#1f2a37", "accent": "#777777"}})
        for part in ("colors.accent", "#777777", "#ffffff", "4.47:1", "4.5:1"):
            self.assertIn(part, gray)
        base = {"deep": "#1f2a37", "deep2": "#2c3a4a", "tint": "#eef3fb"}
        for key, color in (("deep", "#6f9fd8"), ("deep2", "#5a7896"), ("on2", "#56657a"), ("hi", "#2f5fae"),
                           ("key", "#8ec9f5"), ("accent", "#f28c28"), ("tint", "#9db7dd"), ("areas", "#e8a13a")):
            with self.subTest(key):
                given = {} if key == "areas" else {key: color}
                profile = {"name": "Example", "colors": dict(base, **given), "areas": [color] if key == "areas" else []}
                message = self.refusal(profile)
                self.assertIn(color, message)
                self.assertRegex(message, r"[0-9.]+:1.*(4\.5|3):1")
                proposed = dict(re.findall(r"- (?:colors\.)?(\w+).*nearest shade that passes is (#[0-9a-f]{6})", message))
                self.assertLess(abs(hue(proposed[key]) - hue(color)), 25)
                if key == "areas":
                    profile["areas"] = [proposed[key]]
                    self.assertGreaterEqual(contrast(proposed[key], "#ffffff"), 4.5)
                else:
                    profile["colors"].update(proposed)
                self.assertEqual(broken_pairs(self.read(profile).variables), [])

    def test_the_proposed_shades_pass_together(self):
        profile = {"name": "Example", "colors": {
            "deep": "#6f9fd8", "deep2": "#8fb4e0", "on2": "#56657a", "hi": "#2f5fae", "key": "#8ec9f5",
            "accent": "#f28c28", "tint": "#9db7dd"}}
        proposed = re.findall(r"colors\.(\w+): .*nearest shade that passes is (#[0-9a-f]{6})", self.refusal(profile))
        self.assertEqual({key for key, _ in proposed}, COLORS)
        profile["colors"].update(proposed)
        self.assertEqual(self.read(profile).variables, profile["colors"])

    def test_a_missing_color_adapts_to_the_ones_the_profile_gives(self):
        for given in ({"accent": "#757575"}, {"key": "#949494"}, {"hi": "#86919d"}, {"deep2": "#101820"}):
            with self.subTest(given):
                variables = self.read({"name": "Example", "colors": dict(given, deep="#1f2a37")}).variables
                self.assertEqual({key: variables[key] for key in given}, given)
                self.assertEqual(broken_pairs(variables), [])

    def test_derived_colors_of_every_hue_pass_and_keep_the_hue(self):
        for angle in range(0, 360, 15):
            for value in (0.16, 0.32, 0.46):
                deep = "#" + "".join("%02x" % round(255 * c) for c in colorsys.hsv_to_rgb(angle / 360, 0.8, value))
                with self.subTest(deep):
                    variables = self.read({"name": "Example", "colors": {"deep": deep}}).variables
                    self.assertEqual(broken_pairs(variables), [])
                    self.assertGreater(contrast(variables["deep2"], deep), 1.05)
                    for key in ("deep2", "hi", "key", "accent"):
                        distance = abs(hue(variables[key]) - hue(deep)) % 360
                        self.assertLess(min(distance, 360 - distance), 40, key)

    def test_a_deep_without_color_takes_the_neutral_palette_and_a_band_of_its_own_gray(self):
        neutral = {"on2": "#c6ced9", "hi": "#8fc0ff", "key": "#3b7de0", "accent": "#1f5fbf", "tint": "#eef3fb"}
        for deep in ("#1d242d", "#000000", "#111111", "#333333"):
            with self.subTest(deep):
                variables = self.read({"name": "Example", "colors": {"deep": deep}}).variables
                self.assertEqual({key: variables[key] for key in neutral}, neutral)
                self.assertGreater(contrast(variables["deep2"], deep), 1.1)
                self.assertEqual(broken_pairs(variables), [])
        self.assertEqual(broken_pairs(self.read({"name": "Example", "colors": {"deep": "#6a6a6a"}}).variables), [])


if __name__ == "__main__":
    unittest.main()
