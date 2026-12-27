# Brand profile

Read when a printed document carries a brand: the request names a company or a product with its own logo or colors, the issuer already has a profile, or the user hands over a logo.

A profile keeps what a brand repeats in every document, so the next one asks for none of it. It lives in this machine, outside every repository, in `~/.config/hive/brands/<brand>/`, or in `$XDG_CONFIG_HOME/hive/brands/<brand>/` when that variable holds an absolute path. The folder holds `brand.json` and the logo files. Its name uses lowercase letters, digits and hyphens, and the content file names it with `brand: <brand>`.

```json
{
  "name": "Example Company",
  "legalName": "Example Company, S.A. de C.V.",
  "taxId": "XAXX010101000",
  "signer": {"name": "Luis Example", "role": "Technical direction", "email": "luis@example.com"},
  "currency": "MXN",
  "validityDays": 30,
  "rateTable": "/absolute/path/rates.md",
  "privateTerms": ["internal-name"],
  "colors": {"deep": "#1f2a37"},
  "areas": ["#1f5fbf", "#b1540a", "#08795a"],
  "logos": {"onDark": "logo-white.svg", "mark": "mark.svg"}
}
```

Only `name` and `colors.deep` are required.

| Key | What it is for |
| --- | --- |
| `name` | The issuer. It stands on the cover when there is no logo |
| `legalName`, `taxId`, `signer` | Tax data and signature. Print only what the document needs |
| `currency`, `validityDays` | What a quote uses when the request says nothing else |
| `rateTable` | The absolute path of the file with the rates; it may start with `~`. The session reads it; the program does not open it |
| `privateTerms` | Words that must never reach a reader, such as an internal name or another client. The program stops when one appears, and names its place instead of the word |
| `colors.deep` | The background of the cover. It is dark: white text goes on it |
| `colors.deep2`, `on2`, `hi`, `key`, `accent`, `tint` | Band of the cover, soft text and highlight on it, bars, links and light boxes. One that is missing is derived from `deep`; a black or gray `deep` has no hue to derive from, and takes a neutral blue. When `deep` is red or amber, give `hi` and `accent` from the brand's other colors: in these documents red and amber mean a state |
| `areas` | Up to 4 colors that tell areas or phases apart, each with white text on it |
| `logos.onDark` | The logo for the cover, in the version made for dark backgrounds. The program stops when the cover hides a part of it, such as a dark name beside a light symbol |
| `logos.mark` | The symbol without letters, about as wide as it is high. It goes large, cropped at the corner of the cover, where it may be faint |

The program checks each color against what goes on it, and proposes the nearest shade that passes.

A logo is a PNG, JPEG, WebP or SVG file of the same folder, with a transparent background. The letters of an SVG are outlines: live text would print in another typeface, and stops the run. Store no password, key or bank data in a profile.

## Use one

List the folders of `brands/` and take the one whose `name` or folder matches the issuer. Use its values without asking for them again, and ask only for what it lacks and the document needs. A value the request gives wins for that document.

## Create one

1. Collect before asking: the last documents of the same issuer, its logo files, and the brand guide or the site's styles for the colors. Take each color from a file, not by eye.
2. Ask for what is missing in the same round as the document's other data.
3. Write the profile in a temporary folder and print the document with it: `XDG_CONFIG_HOME=<temporary-folder> python3 -I <skill-dir>/scripts/print_report.py <content.html>`, with the profile in `<temporary-folder>/hive/brands/<brand>/`.
4. Show the user the printed document and the values of the profile, tax data included, and ask whether to save it for the next documents.
5. Save it only on a yes: the folders with mode `0700` and the files with `0600`, since it holds tax data. On a no, delete the temporary folder; the document stays as printed.

A later change to a saved profile follows steps 4 and 5.

## On another machine

A profile does not travel with the project. When a content file names a brand this machine lacks, the program says so. Ask the user whether to copy the folder from the other machine, create the profile again, or print without a brand by removing the `brand` key and adding `issuer`.
