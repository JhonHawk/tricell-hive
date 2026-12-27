# Printed documents

Read before writing or changing a document that prints as PDF. The writer decides the content and its blocks; the skill's print program owns the look, so a document holds no style of its own. Write facts into the markup, never positions: the program places each bar, date and column from them.

## The content file

One `.html` file without `<html>`, `<head>` or styles: a comment with keys, then the markup. Keep it beside the PDF, since the next version starts from it.

```html
<!--
format: quote
lang: es
title: Room Booking, quote of October 7, 2026
issuer: Example Company
footer: Example Company · Room Booking, quote · October 7, 2026
pages: 3
-->
```

| Key | Value |
| --- | --- |
| `format` | The format's name, that of its guide |
| `lang` | Language of the document, such as `en` or `es` |
| `title` | Title of the PDF: subject, type and date |
| `footer` | Text at the left of every footer, on one line with the page number, which the program adds |
| `issuer` | Who signs the document. Required without `brand` |
| `brand` | Name of a brand profile. Without it the document prints in neutral colors with the issuer's name as its logo |
| `paper` | `letter`, the default, or `a4` |
| `pages` | The most pages it may have. The program tightens the vertical space before it refuses |

`format`, `lang`, `title` and `footer` are required, and an unknown key is an error.

**Allowed markup.** `header main section div p h1 h2 h3 h4 ul ol li table thead tbody tfoot tr th td figure figcaption br span b strong em i s small sup sub code a img`, and inside `svg`: `g rect circle ellipse line path polyline polygon text tspan title desc`. Attributes: `class` and `id`; `colspan`, `rowspan` and `scope` in a cell; `href` to `#id`, `http`, `https` or `mailto`; `src` and `alt` of an image; the shape's own geometry, `viewBox`, `transform`, `role`, `aria-label` and `aria-hidden` in a drawing; and the `data-` attributes of the catalog. A class is one of the catalog. There is no `style`, no script, no color and no entity the browser would fetch. An image is a PNG, JPEG, WebP or SVG file inside the folder of the content file, 40 MB or less in all, and the letters of an SVG are outlines. Anything else stops the run and names its line.

`{{p:ID}}` prints the page of the element with that `id`.

## Compose it to be read

- **The cover answers.** Its `h1` says the result or names the subject in 60 characters or fewer, and `cover-text` adds up to 45 words. The cover is the only strong gesture: the pages after it stay white and calm.
- **Show it before you write it.** Amounts to compare go in bars, parts of a total in a share bar, dates in a schedule or a timeline, a sequence in steps, attributes of several things in a table. A paragraph is for reasoning.
- **One kind of data, one column.** The state, the amount, the date, the owner and the code of a row each get their own column, in the same place in every row, never inside the sentence of another column. The code of something the text only cites stays in the text. A cell stays empty only when the datum does not apply to its row, and its element stays in the file: a row that leaves one out is an error. Figures go to the right with `number`.
- **Short blocks.** At most 75 words in a paragraph, a cell or a list item; 25 in a list item is a good length. Split what is longer into rows with a bold start.
- **State is a word and a color.** `good` done or met, `warn` missing, waiting or to confirm, `bad` late, failed or blocking, and no color for a neutral word such as “No date”. A solid bar is agreed or done; an outline is estimated, optional or open.
- **Say what is missing.** A datum the source lacks prints as “No date”, “No owner” or the like, with `warn`. Never fill it with a guess.
- **One language.** Everything the reader sees is in the document's language, the headings and labels of the examples included.
- **Keep the codes.** Cite the rule, ticket and task codes the source has, as it writes them, so every area finds the same thing in its own tool. In a sentence or a cell they go in a `<code>` tag; the class `code` is the first column of `items`.
- **It is paper.** Name the page or the section instead of “click here”; a link that matters prints its address.

## Catalog

### Cover

```html
<header class="cover">
<div class="masthead"><p><b>Quote</b> · October 7, 2026<br>Valid until November 6, 2026</p></div>
<h1>Room Booking</h1>
<p class="subtitle">Web app and door tablets</p>
<p class="cover-text">For <b>Example Library</b> · Complete project</p>
<div class="strip">…</div>
</header>
```

The program adds the logo or the issuer's name, the drawing of the format and the size of the title. The optional `strip` holds one of these:

```html
<ol class="flow-steps"><li><b>Search</b>by date and size</li><li><b>Book</b>in two steps</li><li><b>Check in</b>at the door</li></ol>
<div class="compare"><div><p class="value"><s>40</s> <em>→</em> 80</p><p class="label">hours a month</p></div></div>
<div class="facts"><div><p class="value">USD 96.50</p><p class="label">a month, the known cost</p></div></div>
```

`flow-steps` takes 3 to 5 steps, each with a number, or with a line icon as its first child: an `svg` with `viewBox="0 0 34 34"`. `facts` takes 3 or 4 columns there. A cover with a score has two columns and no strip:

```html
<div class="cover-split">
<div><h1>The opening is two weeks late</h1><p class="cover-text">…</p></div>
<div class="score"><p class="score-value">5 <small>of 9</small></p><p class="label">tasks for the opening</p>
<div class="segments" data-done="5" data-partial="1" data-total="9"></div></div>
</div>
```

### Page and columns

- `new-page` on a heading or a block starts a page there; drop it when it leaves more than half of the page before it empty. `keep` holds a block in one page.
- `<div class="columns" data-cols="2">`: equal columns, one child per column.
- `<div class="split" data-side="60">`: the second column measures those millimeters and the first takes the rest. Two `callout` children become two boxes of one height.
- `<div class="heading-row"><h2>…</h2><span class="state warn">…</span></div>`: a heading with its state at the right. `<span class="count">6</span>` inside a heading is its total.
- `lead` is a larger opening paragraph, `note` a small one under a block, `muted` gray text, and `sources` the last line of the document.

### Figures and tables

```html
<div class="facts"><div class="main"><p class="value">$16,000</p><p class="label">USD, before tax</p></div><div><p class="value">8 weeks</p><p class="label">…</p></div></div>

<table class="bars"><tbody>
<tr class="area-1"><td data-width="60"><b>Web app</b><small>Members and librarians</small></td><td><span class="bar" data-value="120"></span></td><td class="figure">120 h</td></tr>
</tbody><tfoot><tr class="total"><td class="label">320 hours at $50.00 USD</td><td class="number" colspan="2">$16,000.00 USD</td></tr></tfoot></table>
```

- `facts` stacks its figures one under another, for the narrow column of a `split`.
- A plain `table` with `thead` needs no class. `number` aligns a figure to the right in its `th` and its `td`, `figure` is a figure in large type, `before` a value that no longer holds, `status` the cell of a `state`, `total` the closing row, and `data-width` the millimeters of a column.
- `<table class="terms">` holds label and value rows, `<tr><th>Who reviews</th><td>…</td><td class="status">…</td></tr>`.
- `<span class="state good">Done</span>`: `good`, `warn`, `bad` or neither. Alone in a `number` cell it fills the column, so the amounts still to quote line up.
- `<span class="key">P03</span>` is the code that names a row or a block of this document, in strong type. In `bars`, `soft` on a row marks what is compared with the one that stands out.
- A footnote is a `<span class="muted">¹</span>` in its cell and a `note` under the table that opens with it.
- `area-1` to `area-5` tell areas or phases apart by color. They go on a row of `bars`, a part of a `share-bar` or of `units`, a row of the schedule or a section of `scope`. Keep each area's number through the document. `area-5` is a dark neutral, for work that crosses the others.

### Bars, dates and parts

```html
<div class="share-bar"><div data-share="40"><b>$6,400.00</b>40 %, at signing</div><div class="open" data-share="30"><b>$4,800.00</b>30 %, at acceptance</div></div>

<div class="units"><div class="area-1" data-count="2"><b>2 h</b>New features</div><div class="area-2" data-count="1"><b>1 h</b>Support</div></div>

<div class="column-chart"><div data-value="9"><b>9</b>Nov 16</div><div class="warn" data-value="3"><b>3</b>Dec 7</div></div>

<div class="schedule" data-periods="8">
<div class="schedule-head"><span>Week 1</span><span>Week 2</span><span>Week 3</span><span>Week 4</span><span>Week 5</span><span>Week 6</span><span>Week 7</span><span>Week 8</span></div>
<div class="schedule-row area-1"><b>Web app</b><span class="block" data-from="1" data-to="3">Search and booking</span><span class="block optional" data-from="7" data-to="7">Optional</span><span class="block closing" data-from="8" data-to="8">Tests</span></div>
<ul class="milestones"><li data-at="0"><b>$6,400.00 <small>USD</small></b>40 % at signing</li><li data-at="5">…</li></ul>
</div>

<div class="timeline" data-start="2026-10-12" data-end="2027-01-08">
<div class="timeline-head"><div><span data-on="2026-10-12">Oct 12</span>…</div></div>
<div class="timeline-row"><p class="timeline-name">Design<small>data model</small></p><div class="track"><span class="period" data-from="2026-10-12" data-to="2026-10-19"></span></div><p class="figure">4 of 4</p><span class="state good">Done</span></div>
<div class="timeline-row"><p class="timeline-name">Notices<small>waits for mail</small></p><div class="track"><span class="period open" data-from="2026-11-23" data-to="2026-12-24" data-done="50"></span></div><p class="figure">2 of 4</p><span class="state warn">Waiting</span></div>
<div class="timeline-mark goal" data-on="2026-12-11"><b>Planned opening</b></div><div class="timeline-mark" data-on="2026-12-18"><b>Today</b></div>
</div>
<p class="legend"><i class="done"></i>done <i class="open"></i>open <i class="partial"></i>done part of an open term</p>
```

- `schedule` is for equal periods, with one `<span>` in its head for each, empty when it needs no label. `block` names the first and the last period it fills, and two blocks of a row share none; a milestone's `data-at` is the period it closes, `0` for the start. Up to 3 milestones fit under a schedule, a quarter of its length apart or more; show other payments as a `share-bar`. Above 10 periods, label each head with its number alone.
- `timeline` is for real dates. Its head starts with one `<div>` for all the dates, and after it a `<p class="label">` can name each of the two columns at the right. A `track` holds one `period`, or two when part of the row ended and the rest is still open: a filled one to the last date that closed, then `period open` from it. Without a `period` it says why in words, such as “No date in the plan”.
- `segments` draws a piece per unit up to 20 units, and one continuous bar above that. `data-partial` counts the units already started and not done.

| Where | Attribute | Value |
| --- | --- | --- |
| `columns`, `tiles`, `steps`, `phases`, `checks`, `signatures` | `data-cols` | 1 to 6 |
| `split` | `data-side` | 20 to 140, millimeters |
| `part` | `data-name` | 1 to 30 characters, which the footer prints beside the page number |
| `th`, `td` | `data-width` | 5 to 150, millimeters |
| `segments` | `data-done`, `data-partial`, `data-total` | Whole numbers; done and partial add up to the total or less |
| `bar`, child of `column-chart` | `data-value` | 0 or more; the largest of the table or chart sets the scale |
| Child of `share-bar` | `data-share` | More than 0, in any unit |
| Child of `units` | `data-count` | 1 to 24, whole |
| `schedule` | `data-periods` | 2 to 26, whole |
| `block` | `data-from`, `data-to` | Whole periods inside the schedule |
| Child of `milestones` | `data-at` | 0 to the number of periods |
| `timeline` | `data-start`, `data-end` | Dates, `YYYY-MM-DD` |
| `timeline-head` label, `timeline-mark` | `data-on` | A date inside the timeline |
| `period` | `data-from`, `data-to` | Dates inside the timeline |
| `period open` | `data-done` | 0 to 100 |

### Lists and blocks

```html
<ol class="steps" data-cols="3"><li><b>Book.</b> …</li></ol>
<ul class="checks" data-cols="2"><li class="done">…</li><li class="partial">…</li><li class="missing">…</li></ul>
<ul class="items"><li class="item"><span class="code">ABC-61</span><div><b>Load the rooms</b><small>Name, size and photos.</small></div></li></ul>
<div class="tiles" data-cols="3"><div class="tile"><h3>Use reports</h3><p>…</p><div class="tile-foot"><p class="value">$1,600.00 <small>USD</small></p><p class="label">32 h</p></div></div></div>
<div class="columns scope" data-cols="2"><div><section class="area-1"><h3>Web app <span>120 h</span></h3><h4>Member</h4><p class="row"><b>Search.</b> By date, time and size.</p></section></div></div>
```

- An `item` starts with its `code`, empty when it has none.
- A `ul` without a class is a bulleted list and an `ol` a numbered one. In `steps`, `bad` and `warn` on an item color its number: what stops the decision, and what is still to confirm. The typefaces have no italic: use `b` for what must stand out. A `tile` holds up to 4 blocks and its `tile-foot`, which lines up with the others. `callout` is a light box for a proposal or terms, and `panel` a dark one for the action the reader must take, with up to three columns in `<div class="panel-columns">`; one `panel` per document.
- `<ul class="checklist"><li>…</li></ul>` prints boxes to tick, and `<div class="choices"><span>Accepted</span><span>With remarks</span></div>` a choice.
- Signatures: `<div class="signatures" data-cols="2"><div><p>For Example Company</p><p class="line">Name<br><span class="muted">Position</span></p></div></div>`.

### Drawings

A `figure` holds an `svg` with a `viewBox` 700 wide, `role="img"` and an `aria-label` that says what connects with what, and an optional `figcaption`. Shapes take their color from classes, on white:

- `box` is a piece. With `main` it is the center of the drawing, `active` what is in use, `outside` someone or something the work does not change, `zone` a group behind others, `warn` in doubt, `bad` failing or to decide, `later` planned or temporary. They combine, and `warn` and `bad` keep their color over the others: `box warn later` is a temporary piece still to quote, and `box zone warn` a group that is itself a piece to quote.
- `wire` is a connection with its arrow. With `main` it is the path that matters and with `soft` a secondary one; `both` points both ways, `plain` has no arrow, `warn` is temporary or in doubt, `later` is dashed.
- Text: `name`, `detail` under it, `fact` for a cost or a state, `title` for the center piece, `zone-name` for a group; `middle` and `end` anchor it; `on-main`, `on-main-2`, `on-active`, `on-warn` and `on-bad` color it over a box of that kind.
- `<svg class="map">` has smaller type, for 6 to 12 boxes. A `circle` of class `mark` on the corner of a box, with its number in a `mark-number`, ties it to a step of the list below; both take `bad`.
- `box`, `wire` and `mark` go on each shape, never on a `<g>` around several.
- A `legend` under it names the treatments used, and no other: `<i class="active"></i>in use`, and the same with `main`, `box`, `outside`, `warn`, `bad` and `later`.

Before drawing more than five boxes, read [diagram grammar](diagram-grammar.md#10-on-white-paper). Leave 16 units between a text and the edge of its box, and end each wire on an edge, not on a corner. A `main` wire ends 3 units before it, where its point reaches. Keep the drawing under 750 units high: a taller one shrinks to fit the page, its letters with it.

## Blocks any format can carry

Each one appears only when the source has its data; without data, leave out the block and its heading.

**What changed since the version you read**, right after the cover, from the second version on:

```html
<h2>What changed since September 30</h2>
<table><thead><tr><th>What</th><th>Before</th><th>Now</th></tr></thead><tbody>
<tr><td><b>Price</b></td><td class="before">$17,600.00 USD</td><td>$16,000.00 USD, without the use reports</td></tr>
</tbody></table>
```

**What is missing**, on the first page when it stops the reader's decision, otherwise before the acceptance or the signature. The heading counts the items and those without a date:

```html
<div class="heading-row"><h2>What is missing</h2><span class="state warn">2 items, 1 with no date</span></div>
<table><thead><tr><th>What is missing</th><th>What it stops</th><th>Who answers</th><th>By</th></tr></thead><tbody>
<tr><td><b>Mail account</b></td><td>Notices, <code>ABC-58</code></td><td>Ana, Example Library</td><td>October 15</td></tr>
<tr><td><b>Stands of the tablets</b></td><td>Installation in two branches</td><td><span class="state warn">No owner</span></td><td><span class="state warn">No date</span></td></tr>
</tbody></table>
```

**Sources**, the last lines, in one `sources` paragraph per kind of source: each one with the date it was read, and what was not read. A link in it prints underlined.

The document's typefaces are in [their license](license-print-fonts.md).
