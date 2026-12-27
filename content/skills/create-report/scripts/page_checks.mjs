// Measures a printed document in the browser: margins, overlaps, type size, alignment and contrast.
// print_engine.py adds this file to a copy of the page that is only measured, puts a fence of that run
// where @FENCE@ stands, and reads the result back; nothing here reaches the PDF.
const FENCE = '@FENCE@';
const PAGES = Number('@PAGES@'); // of the printed document

const MARGIN = 1;          // px a text may pass an edge or another text before it counts
const SMALLEST = 8;        // pt
const COLUMN = 1.5;        // px between pieces of one column, and between the tops of sibling blocks
const CONTRAST = 4.5;      // text against what is behind it
const GRAY = 1.2;          // two adjacent pieces of a bar without labels, printed in gray
const LOGO = 2;            // a logo against the cover
const SYMBOL = 1.2;        // the large symbol of the cover, which can be faint
const LOST = 10;           // % of the width of a logo that nobody sees
const SAME_COLOR = 0.025;  // of each channel, between neighbors of one ground, which can fade
const BEND = 0.015;        // of each channel, between a pixel and the middle of the two BEND_REACH away on opposite sides
const BEND_REACH = 3;      // pixels
const FOOTER_GAP = 6;      // mm between the footer and the page number
const STROKE = 4;          // px, more than half the width of any line of a drawing
const MILLIMETER = 96 / 25.4;

// Painted to the edges of the paper on purpose.
const FULL_BLEED = '.cover, .chapter-band';
// Placed by a period, a date or a value, so their position is data and not a column.
const PLACED = '.track, .block, .units, .column-chart';
// Parts side by side, each with its own width and text: only the tops of their first blocks have to match.
const INDEPENDENT = '.columns, .split, .panel-columns, .share-bar';
// Running text, such as that of a rule: only its start is in a column. The source of the rule follows its last sentence.
const RUNNING = '.entry-text';

const style = (element) => getComputedStyle(element);
const round = (value) => Math.round(value * 10) / 10;
const all = (selector, root = document.body) => [...root.querySelectorAll(selector)];
const spread = (values) => Math.max(...values) - Math.min(...values);
const middle = (values) => [...values].sort((a, b) => a - b)[Math.floor((values.length - 1) / 2)];
const brief = (text) => text.replace(/\s+/g, ' ').trim().slice(0, 60);

const findings = [];
const reported = new Map(); // by check, the elements it already named

/** Record a finding once per element and check. */
function report(check, allowed, element, text, found) {
  const source = element.closest('[data-line]');
  const named = reported.get(check) || reported.set(check, new Set()).get(check);
  if (named.has(element)) return;
  named.add(element);
  findings.push({
    check, allowed, found, text: brief(text),
    line: source ? Number(source.dataset.line) : 0,
    tag: (source || element).tagName.toLowerCase(),
    classes: (source || element).getAttribute('class') || '',
  });
}

// ---- Text, line by line ----

const pen = document.createElement('canvas').getContext('2d', { willReadFrequently: true });

const setPen = (css) => { pen.font = `${css.fontStyle} ${css.fontWeight} ${css.fontSize} ${css.fontFamily}`; };

function letterWidth(text, css) {
  setPen(css);
  return pen.measureText(text).width;
}

/** How far the letters of a text rise and fall from its baseline, and the ascent and height of its typeface, in px. */
function letterSize(text, css) {
  setPen(css);
  const size = pen.measureText(text);
  return {
    up: size.actualBoundingBoxAscent, down: size.actualBoundingBoxDescent,
    ascent: size.fontBoundingBoxAscent, height: size.fontBoundingBoxAscent + size.fontBoundingBoxDescent,
  };
}

/** The scale an SVG text prints at, and whether it is turned. */
function drawingScale(element) {
  const matrix = element.closest('svg') && element.getScreenCTM ? element.getScreenCTM() : null;
  if (!matrix) return { scale: 1, turned: false };
  return { scale: Math.sqrt(Math.abs(matrix.a * matrix.d - matrix.b * matrix.c)), turned: Math.abs(matrix.b) + Math.abs(matrix.c) > 0.001 };
}

/** The lines a text node prints on, each with the box of its letters rather than that of its typeface. */
function linesOf(node) {
  const parent = node.parentElement, css = style(parent), { scale, turned } = drawingScale(parent);
  const range = document.createRange(), lines = [];
  const add = (from, to) => {
    range.setStart(node, from);
    range.setEnd(node, to);
    for (const box of range.getClientRects()) {
      if (box.width <= 0.5) continue;
      const line = lines[lines.length - 1];
      if (line && Math.abs(line.top - box.top) < 1) {
        line.right = Math.max(line.right, box.right);
        line.left = Math.min(line.left, box.left);
        line.text += ' ' + node.data.slice(from, to);
      } else {
        lines.push({ left: box.left, right: box.right, top: box.top, bottom: box.bottom, text: node.data.slice(from, to) });
      }
    }
  };
  const start = node.data.search(/\S/), end = node.data.trimEnd().length;
  range.setStart(node, start);
  range.setEnd(node, end);
  if (range.getClientRects().length > 1) {
    for (const word of node.data.matchAll(/\S+/g)) add(word.index, word.index + word[0].length);
  } else {
    add(start, end);
  }
  return lines.map((line) => {
    const letters = letterSize(line.text, css);
    const baseline = line.top + letters.ascent * scale;
    return {
      node, parent, text: line.text, size: parseFloat(css.fontSize) * scale, left: line.left, right: line.right,
      top: turned ? line.top : baseline - letters.up * scale,
      bottom: turned ? line.bottom : baseline + letters.down * scale,
    };
  });
}

function visibleTexts(root) {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT), nodes = [];
  while (walker.nextNode()) {
    const node = walker.currentNode, parent = node.parentElement;
    if (node.data.trim() && !parent.closest('title, desc, script') && style(parent).visibility !== 'hidden') nodes.push(node);
  }
  return nodes;
}

const cachedLines = new Map();
function lines(root) {
  return visibleTexts(root).flatMap((node) => {
    if (!cachedLines.has(node)) cachedLines.set(node, linesOf(node));
    return cachedLines.get(node);
  });
}

// ---- Text past its place ----

const isPainted = (css) => css.backgroundColor !== 'rgba(0, 0, 0, 0)' || css.boxShadow !== 'none'
  || ['Top', 'Right', 'Bottom', 'Left'].some((side) => css[`border${side}Width`] !== '0px');

function checkPlace(texts) {
  const page = pageEdges();
  for (const line of texts) {
    const past = Math.max(page.left - line.left, line.right - page.right);
    if (past > MARGIN) report('text past the page margin', 'inside the margins', line.parent, line.text, `${round(past)} px past the margin`);
    let holds = true; // false above an element that is positioned on its own, which its boxes do not hold
    for (let box = line.parent; box && box !== document.body; box = box.parentElement) {
      if (box instanceof SVGElement && box.tagName !== 'svg') continue;
      const look = style(box), edge = box.getBoundingClientRect(), clips = look.overflowX !== 'visible' && box.tagName !== 'svg';
      const cell = box.matches('td, th');
      if (clips || (holds && (cell || (look.display !== 'inline' && isPainted(look))))) {
        const across = Math.max(edge.left - line.left, line.right - edge.right);
        const along = Math.max(edge.top - line.top, line.bottom - edge.bottom);
        if (Math.max(across, along) > MARGIN) {
          report('text past its box', 'inside its box', line.parent, line.text, `${round(Math.max(across, along))} px past the edge of its ${cell ? 'cell' : 'box'}`);
          break;
        }
      }
      if (look.position === 'absolute') holds = false;
    }
    if (line.parent.closest('svg')) checkDrawnBox(line);
  }
}

/** How far a box passes each edge of another one, in px: the most of the four. */
const beyond = (inner, outer) => Math.max(outer.left - inner.left, inner.right - outer.right, outer.top - inner.top, inner.bottom - outer.bottom);
const meet = (one, other) => Math.min(one.right, other.right) - Math.max(one.left, other.left) > MARGIN
  && Math.min(one.bottom, other.bottom) - Math.max(one.top, other.top) > MARGIN;

/** How far a text passes the edge of a drawn shape, in px: 0 or less when it is whole inside, null when they do not touch. */
function pastShape(line, shape) {
  const box = shape.getBoundingClientRect();
  if (!meet(line, box)) return null;
  if (shape.tagName === 'rect') return beyond(line, box);
  // The box of a round or slanted shape is larger than the shape: look at the text every 2 px, at three heights.
  const matrix = shape.getScreenCTM().inverse(), width = line.right - line.left - 2 * MARGIN, steps = Math.max(1, Math.ceil(width / 2));
  const heights = [line.top + MARGIN, (line.top + line.bottom) / 2, line.bottom - MARGIN];
  const held = Array.from({ length: steps + 1 }, (_, step) => heights.map((y) =>
    shape.isPointInFill(new DOMPoint(line.left + MARGIN + width * step / steps, y).matrixTransform(matrix))));
  return held.flat().includes(true) ? 2 * held.filter((places) => places.includes(false)).length : null;
}

/** A text of a drawing is whole inside each box it touches, but those its own box or its mark is drawn over. */
function checkDrawnBox(line) {
  const past = all('rect, circle.box, ellipse.box, polygon.box, path.box, .mark', line.parent.closest('svg')).map((shape) => pastShape(line, shape));
  const own = past.reduce((last, length, at) => length !== null && length <= MARGIN ? at : last, -1);
  const crossed = past.slice(own + 1).find((length) => length !== null);
  if (crossed !== undefined) report('text past its box', 'inside its box', line.parent, line.text, `${round(crossed)} px past the edge of its box`);
}

/** Whatever passes the margins makes the browser print every page smaller, or is cut at the edge of the paper. */
function checkWidth() {
  const page = pageEdges();
  for (const element of all('*')) {
    if (element.closest(`${FULL_BLEED}, defs`) || !(element.matches('table, img') || element instanceof SVGGeometryElement || isPainted(style(element)))) continue;
    let { left, right } = element.getBoundingClientRect();
    for (let box = element.parentElement; box !== document.body; box = box.parentElement) {
      if (style(box).overflowX === 'visible') continue;
      left = Math.max(left, box.getBoundingClientRect().left);
      right = Math.min(right, box.getBoundingClientRect().right);
    }
    const past = Math.max(page.left - left, right - page.right);
    // A mark sits on the corner of a box, which may end at the margin: up to half of it is outside.
    const allowed = element.matches('.mark') ? (right - left) / 2 : MARGIN;
    if (past > allowed && !element.parentElement.closest('[data-past]')) {
      element.dataset.past = ''; // what it holds passes the margin because it does
      report('block past the page margin', 'inside the margins', element, '', `${round(past)} px past the margin`);
    }
  }
}

function pageEdges() {
  const body = document.body.getBoundingClientRect(), css = style(document.body);
  return { left: body.left + parseFloat(css.paddingLeft), right: body.right - parseFloat(css.paddingRight) };
}

/** The footer and the longest page number print on one line; the engine leaves both on the element that loads their typeface. */
function checkFooter() {
  const holder = document.querySelector('.footer-font'), { left, right } = pageEdges();
  const width = (text) => letterWidth(text.replace(/\s+/g, ' '), style(holder));
  const names = ['', ...JSON.parse(holder.dataset.parts).map((name) => `${name} · `)];
  const numbers = Array.from({ length: PAGES }, (_, at) => holder.dataset.number.replace('{page}', at + 1).replace('{pages}', PAGES));
  const needed = width(holder.dataset.footer) + FOOTER_GAP * MILLIMETER + Math.max(...numbers.map(width)) + Math.max(...names.map(width));
  if (needed <= right - left) return;
  findings.push({ check: 'footer', allowed: `${round((right - left) / MILLIMETER)} mm or less, one line`, key: 'footer', text: '',
    found: `${round(needed / MILLIMETER)} mm with the page number and ${FOOTER_GAP} mm between them` });
}

function checkOverlaps(texts) {
  const byTop = [...texts].sort((a, b) => a.top - b.top);
  byTop.forEach((upper, at) => {
    for (let next = at + 1; next < byTop.length && byTop[next].top < upper.bottom - MARGIN; next++) {
      const lower = byTop[next];
      const across = Math.min(upper.right, lower.right) - Math.max(upper.left, lower.left);
      const along = Math.min(upper.bottom, lower.bottom) - lower.top;
      if (across <= MARGIN || along <= MARGIN) continue;
      report('text over text', 'no overlap', lower.parent, lower.text, `${round(across)} by ${round(along)} px over “${brief(upper.text)}”`);
    }
  });
}

/** Whether an image paints something inside a box: a symbol leaves most of its own box transparent. */
function imageMeets(image, box) {
  const edge = image.getBoundingClientRect(), scale = Math.min(edge.width / image.naturalWidth, edge.height / image.naturalHeight);
  const [across, down] = style(image).objectPosition.split(' ').map((part) => parseFloat(part) / 100);
  const width = image.naturalWidth * scale, height = image.naturalHeight * scale;
  const canvas = document.createElement('canvas');
  canvas.width = Math.ceil(box.right - box.left);
  canvas.height = Math.ceil(box.bottom - box.top);
  const paint = canvas.getContext('2d');
  paint.drawImage(image, edge.left + (edge.width - width) * across - box.left, edge.top + (edge.height - height) * down - box.top, width, height);
  return paint.getImageData(0, 0, canvas.width, canvas.height).data.some((value, at) => at % 4 === 3 && value > 25);
}

/**
 * How much of the width of an image nobody sees on the cover, in %: what is under `least`:1 against it. The ground of a
 * part that is seen, such as the black tile of a white letter, does not count, but what has another color on it does.
 */
function lostOnCover(image, least) {
  const box = image.getBoundingClientRect(), canvas = document.createElement('canvas');
  const width = canvas.width = Math.ceil(box.width), height = canvas.height = Math.ceil(box.height);
  const paint = canvas.getContext('2d'), cover = readColor(style(image.closest('.cover')).backgroundColor).slice(0, 3);
  paint.drawImage(image, 0, 0, width, height);
  const { data } = paint.getImageData(0, 0, width, height), lost = new Set(), seen = [], printed = [];
  for (let at = 0; at < width * height; at++) {
    const color = [...data.slice(4 * at, 4 * at + 4)].map((value) => value / 255);
    if (color[3] < 0.5) continue;
    printed[at] = over(color, cover);
    if (contrast(printed[at], cover) < least) lost.add(at);
    else seen.push(at);
  }
  const columns = (places) => new Set([...places].map((at) => at % width)), drawn = columns([...lost, ...seen]);
  const lostAround = (at) => [-width - 1, -width, -width + 1, -1, 1, width - 1, width, width + 1].map((by) => at + by)
    .filter((next) => lost.has(next) && Math.abs(next % width - at % width) < 2);
  // An edge mixes its two colors over a pixel or two, and a JPEG or a WebP leaves noise up to 8 of its own pixels away.
  const blur = /^data:image\/(jpeg|webp)/.test(image.src) ? Math.max(2, Math.ceil(8 * width / image.naturalWidth)) : 2;
  const edges = [seen];
  while (edges.length <= blur) edges.push(edges.at(-1).flatMap(lostAround).filter((at) => lost.delete(at)));
  // A ground can fade. Where its color changes pace something can be drawn on it, even behind an edge soft enough to walk through.
  const around = new Set(lost), away = (at, across, down) => (Math.floor((at + across) / width) === Math.floor(at / width) ? at + across + down * width : -1);
  const bends = (at) => [[BEND_REACH, 0], [0, BEND_REACH]].some(([across, down]) => {
    const one = away(at, -across, -down), other = away(at, across, down);
    return around.has(one) && around.has(other)
      && printed[at].some((value, channel) => Math.abs(value - (printed[one][channel] + printed[other][channel]) / 2) > BEND);
  });
  const alike = (one, other) => printed[one].every((value, channel) => Math.abs(value - printed[other][channel]) <= SAME_COLOR);
  const reach = Array.from({ length: 2 * BEND_REACH + 1 }, (_, step) => step - BEND_REACH);
  const clear = (ground) => {
    for (const at of ground) {  // it grows while it is walked
      for (const next of lostAround(at)) if (!bends(next) && alike(next, at) && lost.delete(next)) ground.push(next);
    }
    // The walk ends BEND_REACH pixels before what is drawn, and what has the color of the ground up to there is ground too.
    for (const at of [...ground]) for (const down of reach) for (const across of reach) {
      const near = away(at, across, down);
      if (lost.has(near) && alike(near, at) && lost.delete(near)) ground.push(near);
    }
    return ground;
  };
  // A gradient changes pace at each of its stops too. What follows one reaches the edge of the tile, so it is walked from there.
  const beyond = new Set(clear(edges.slice(1).flat()));
  for (const at of beyond) for (const next of lostAround(at)) if (alike(next, at)) beyond.add(next);
  const rim = (at) => [[1, 0], [-1, 0], [0, 1], [0, -1]].some(([across, down]) => !printed[away(at, across, down)]);
  clear([...beyond].filter((at) => rim(at) && !bends(at) && lost.delete(at)));
  return drawn.size ? Math.round(100 * columns(lost).size / drawn.size) : 100;
}

function checkImages() {
  for (const image of document.images) {
    if (!image.naturalWidth) report('image', 'one the browser can draw', image, '', 'it draws nothing');
  }
  for (const [selector, least, most, allowed] of [
    ['.masthead .logo', LOGO, LOST, `every part of it at ${LOGO}:1 or more against the cover, or on one that is`],
    ['.cover > img.cover-art', SYMBOL, 100, 'a symbol that can be told from the cover'],
  ]) {
    const image = document.querySelector(selector), lost = image && image.naturalWidth ? lostOnCover(image, least) : 0;
    if (lost >= most) report('logo', allowed, image, '', `${lost} % of its width cannot be seen on the cover`);
  }
}

/** Whether any part of a drawn shape is inside a box. A wire is followed along its length: its own box is empty or flat. */
function shapeMeets(shape, box) {
  if (shape.tagName === 'IMG') return imageMeets(shape, box);
  if (shape.tagName !== 'path' || style(shape).fill !== 'none') return meet(shape.getBoundingClientRect(), box);
  const matrix = shape.getScreenCTM(), length = shape.getTotalLength();
  for (let at = 0; at <= length; at += length / 100) {
    const point = shape.getPointAtLength(at).matrixTransform(matrix);
    if (box.left < point.x && point.x < box.right && box.top < point.y && point.y < box.bottom) return true;
  }
  return false;
}

function checkCoverDrawing() {
  for (const cover of all('.cover')) {
    const shapes = all('.cover-art', cover).flatMap((art) => art.tagName === 'svg' ? all('rect, circle, ellipse, polygon, path', art) : [art]);
    for (const line of lines(cover)) {
      if (shapes.some((shape) => shapeMeets(shape, line))) {
        report('text over the drawing of the cover', 'no overlap', line.parent, line.text, 'it reaches the drawing');
      }
    }
  }
}

/** The points of a wire on the page, one per unit of its drawing. */
function pointsOf(wire) {
  const matrix = wire.getScreenCTM(), length = wire.getTotalLength(), steps = Math.ceil(length);
  return Array.from({ length: steps + 1 }, (_, at) => wire.getPointAtLength(length * at / steps).matrixTransform(matrix));
}

const isIn = (box, slack) => (point) => box.left - slack < point.x && point.x < box.right + slack && box.top - slack < point.y && point.y < box.bottom + slack;

/** Whether a drawn box holds one of the points. */
function holds(box, points) {
  const matrix = box.getScreenCTM().inverse();
  return points.filter(isIn(box.getBoundingClientRect(), 0)).some((point) => box.isPointInFill(point.matrixTransform(matrix)));
}

/** The wires of a drawing go around its boxes and its texts. A zone holds other boxes, so wires cross it. One without length draws nothing. */
function checkWires() {
  for (const drawing of all('svg')) {
    const wires = all('.wire', drawing).filter((wire) => wire.getTotalLength() > 0).map((wire) => ({ wire, points: pointsOf(wire) }));
    const boxes = all('.box', drawing), texts = lines(drawing);
    for (const { wire, points } of wires) {
      const ends = [points[0], points[points.length - 1]];
      const crossed = boxes.find((box) => !box.matches('.zone') && holds(box, points) && !ends.some(isIn(box.getBoundingClientRect(), MARGIN)));
      if (!crossed) continue;
      const name = texts.find((line) => beyond(line, crossed.getBoundingClientRect()) <= MARGIN);
      report('wire across a box', 'around every box but its start and its end', wire, '', `crosses ${name ? `the box of “${brief(name.text)}”` : 'a box without a name'}`);
    }
    const covers = all('.box, .mark', drawing);
    for (const line of texts) {
      const hides = (wire) => covers.some((shape) => wire.compareDocumentPosition(shape) & Node.DOCUMENT_POSITION_FOLLOWING && beyond(line, shape.getBoundingClientRect()) <= MARGIN);
      const near = ({ wire, points }) => points.some(isIn(line, parseFloat(style(wire).strokeWidth) * wire.getScreenCTM().a / 2)) && !hides(wire);
      if (wires.some(near)) report('text on a wire', 'beside it', line.parent, line.text, 'a wire passes through it');
    }
  }
}

function checkTypeSize(texts) {
  for (const line of texts) {
    const points = line.size * 72 / 96;
    if (points < SMALLEST - 0.05) report('type size', `${SMALLEST} pt or more`, line.parent, line.text, `${round(points)} pt`);
  }
}

// ---- Alignment ----

/** What the first line of a cell shows, from left to right: runs of text, and each label, bar or drawing on its own. */
function piecesOf(cell) {
  const found = [];
  const visit = (node) => {
    if (node.nodeType === Node.TEXT_NODE) {
      if (node.data.trim()) found.push(...lines(node.parentElement).filter((line) => line.node === node).map((line) => ({ ...line, kind: 'text' })));
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return;
    const look = style(node), box = node.getBoundingClientRect();
    if (look.display === 'none' || look.visibility === 'hidden' || !box.width) return;
    if (node.matches('svg, img') || (look.display !== 'inline' && isPainted(look))) {
      found.push({ left: box.left, right: box.right, top: box.top, bottom: box.bottom, kind: 'box', text: node.textContent });
      return;
    }
    const before = found.length;
    node.childNodes.forEach(visit);
    // A list starts at its marks, which are no text of the page.
    if (node.matches('ul:not([class]), ol:not([class])') && found[before]) found[before].left = Math.min(found[before].left, box.left);
  };
  cell.childNodes.forEach(visit);
  if (!found.length) return [];
  const first = found[0], reach = first.top + Math.max(first.bottom - first.top, 8) * 0.8, pieces = [];
  for (const piece of found.filter((other) => other.top < reach && other.bottom > first.top).sort((a, b) => a.left - b.left)) {
    const last = pieces[pieces.length - 1];
    if (last && last.kind === 'text' && piece.kind === 'text' && piece.left - last.right < 6) last.right = Math.max(last.right, piece.right);
    else pieces.push({ ...piece });
  }
  return pieces;
}

/** Whether a cell lays out blocks of its own, whose columns are compared by themselves. */
const isLaidOut = (cell) => /^(grid|flex)$/.test(style(cell).display) && flowing(cell).length > 1;

/** Compare the cells of one column piece by piece, by the edge or the center that fits them best. */
function checkColumn(cells, name, only = Infinity) {
  const reach = (cell) => (cell.matches(RUNNING) || isLaidOut(cell) ? 1 : only);
  const rows = cells.map((cell) => ({ cell, pieces: piecesOf(cell).slice(0, reach(cell)) })).filter((row) => row.pieces.length);
  for (let at = 0; at < Math.max(0, ...rows.map((row) => row.pieces.length)); at++) {
    const column = rows.filter((row) => row.pieces[at]).map((row) => ({ cell: row.cell, piece: row.pieces[at] }));
    if (column.length < 2) continue;
    const fits = [
      ['left edge', (piece) => piece.left], ['right edge', (piece) => piece.right], ['center', (piece) => (piece.left + piece.right) / 2],
    ].map(([edge, read]) => ({ edge, read, apart: spread(column.map(({ piece }) => read(piece))) })).sort((a, b) => a.apart - b.apart)[0];
    if (fits.apart <= COLUMN) continue;
    const usual = middle(column.map(({ piece }) => fits.read(piece)));
    const worst = column.reduce((a, b) => Math.abs(fits.read(a.piece) - usual) >= Math.abs(fits.read(b.piece) - usual) ? a : b);
    const piece = at ? `, piece ${at + 1} of its cell` : '';
    report('alignment of a column', `${COLUMN} px or less`, worst.cell, worst.piece.text, `${round(fits.apart)} px apart by the ${fits.edge} in ${name}${piece}`);
  }
}

/** Whether a cell holds one figure, such as $30.00 MXN, MXN 30 or 12 days, and not a text that mentions one. */
function isFigure(cell) {
  const text = cell.textContent.trim(), lead = text.match(/^\W*(?:[A-Z]{3}\s)?\W*(?=\d)/);
  return lead !== null && (text.slice(lead[0].length).match(/\p{L}+/gu) || []).length < 2;
}

/**
 * The cells of a table by the column where they stand. A figure over several columns stands in the last of them that
 * holds figures; a text over several, or what starts its row, such as the heading of a group, stands in none.
 */
function tableColumns(table) {
  const columns = new Map(), wide = [];
  const stand = (at, cell) => columns.set(at, [...(columns.get(at) || []), cell]);
  for (const group of [table.tHead, ...table.tBodies, table.tFoot].filter(Boolean)) {
    const taken = []; // by row and column, what a cell of a row above still fills
    [...group.rows].forEach((row, line) => {
      let at = 0;
      for (const cell of row.cells) {
        while (taken[line]?.[at]) at++;
        for (let down = 0; down < cell.rowSpan; down++) {
          for (let across = 0; across < cell.colSpan; across++) (taken[line + down] ||= [])[at + across] = true;
        }
        if (cell.colSpan === 1) stand(at, cell);
        else if (at && group !== table.tHead && isFigure(cell)) wide.push({ cell, first: at, end: at + cell.colSpan });
      }
    });
  }
  for (const { cell, first, end } of wide) {
    const home = [...columns.keys()].filter((at) => first <= at && at < end && columns.get(at).some(isFigure));
    if (home.length) stand(Math.max(...home), cell);
  }
  return columns;
}

function checkColumns() {
  for (const table of all('table')) {
    for (const [at, cells] of [...tableColumns(table)].sort((a, b) => a[0] - b[0])) checkColumn(cells, `column ${at + 1} of its table`);
  }
  for (const grid of all('*').filter((element) => style(element).display === 'grid' && !element.matches(PLACED))) {
    const count = style(grid).gridTemplateColumns.split(' ').length;
    if (count < 2 || grid.matches(INDEPENDENT)) continue;
    // One grid with several rows: the blocks of a column start alike.
    const columns = new Map();
    for (const child of flowing(grid)) {
      const left = Math.round(child.getBoundingClientRect().left);
      columns.set(left, [...(columns.get(left) || []), child]);
    }
    [...columns.values()].forEach((cells, at) => checkColumn(cells, `column ${at + 1} of its grid`, 1));
    // One grid per row, with the same first class and as many columns: the same cell of every row.
    const rows = [...grid.parentElement.children].filter((other) => other.classList[0] === grid.classList[0]
      && style(other).display === 'grid' && style(other).gridTemplateColumns.split(' ').length === count);
    if (grid.classList.length && rows.length > 1 && rows[0] === grid) {
      const longest = Math.max(...rows.map((row) => row.children.length));
      for (let at = 0; at < longest; at++) {
        checkColumn(rows.map((row) => row.children[at]).filter((cell) => cell && !cell.matches(PLACED)), `column ${at + 1} of its rows`);
      }
    }
  }
}

const flowing = (parent) => [...parent.children].filter((child) => style(child).position !== 'absolute' && child.getBoundingClientRect().width > 0);

/** The blocks inside another one; a bold word or a link is part of a text, and stands where its line does. */
const partsOf = (block) => flowing(block).filter((part) => !style(part).display.startsWith('inline'));

/** The blocks of a grid or a flexible box that stand side by side. */
function sideBySide(parent) {
  const rows = [];
  for (const child of flowing(parent)) {
    const row = rows[rows.length - 1], box = child.getBoundingClientRect();
    if (row && box.left >= row[row.length - 1].getBoundingClientRect().right - 1) row.push(child);
    else rows.push([child]);
  }
  return rows.filter((row) => row.length > 1);
}

function checkTops(blocks, what) {
  const tops = blocks.map((block) => block.getBoundingClientRect().top);
  if (spread(tops) <= COLUMN) return;
  const usual = middle(tops);
  const worst = blocks.reduce((a, b, at) => Math.abs(tops[blocks.indexOf(a)] - usual) >= Math.abs(tops[at] - usual) ? a : b);
  report('start of sibling blocks', `${COLUMN} px or less`, worst, worst.textContent, `${round(spread(tops))} px between the tops of ${what}`);
}

function checkSiblings() {
  for (const parent of all('*').filter((element) => /^(inline-)?(grid|flex)$/.test(style(element).display))) {
    if (parent.matches(PLACED)) continue;
    const fromTheTop = /^(normal|stretch|start|flex-start)$/.test(style(parent).alignItems);
    for (const row of sideBySide(parent)) {
      if (fromTheTop) checkTops(row, 'the blocks side by side');
      const parts = row.map(partsOf).filter((inner) => inner.length);
      if (parts.length < 2) continue;
      if (fromTheTop && row.every((block) => !isPainted(style(block)))) checkTops(parts.map((inner) => inner[0]), 'their first blocks');
      if (parent.matches(INDEPENDENT)) continue;
      const kind = (element) => `${element.tagName}.${element.className}`;
      const alike = new Map();
      for (const block of row) {
        const shares = style(block).gridTemplateRows.startsWith('subgrid');
        const inner = partsOf(block), shape = shares ? 'subgrid' : inner.map(kind).join();
        const seen = {};
        inner.forEach((element) => {
          seen[kind(element)] = (seen[kind(element)] || 0) + 1;
          const key = `${shape}|${kind(element)}|${seen[kind(element)]}`;
          alike.set(key, [...(alike.get(key) || []), element]);
        });
      }
      const uneven = [...alike.values()].find((blocks) => blocks.length > 1 && spread(blocks.map((block) => block.getBoundingClientRect().top)) > COLUMN);
      if (uneven) checkTops(uneven, 'the same part of each block');
    }
  }
}

// ---- Color ----

const colors = new Map();
/** Any CSS color as red, green, blue and opacity, 0 to 1 each. */
function readColor(text) {
  if (!colors.has(text)) {
    pen.clearRect(0, 0, 1, 1);
    pen.fillStyle = '#000';
    pen.fillStyle = text;
    pen.fillRect(0, 0, 1, 1);
    colors.set(text, [...pen.getImageData(0, 0, 1, 1).data].map((value) => value / 255));
  }
  return colors.get(text);
}
const over = (top, bottom) => top.slice(0, 3).map((value, at) => value * top[3] + bottom[at] * (1 - top[3]));
const light = (color) => color.map((value) => value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4)
  .reduce((sum, value, at) => sum + value * [0.2126, 0.7152, 0.0722][at], 0);
function contrast(one, other) {
  const [darker, lighter] = [light(one), light(other)].sort((a, b) => a - b);
  return (lighter + 0.05) / (darker + 0.05);
}
const hex = (color) => '#' + color.map((value) => Math.round(value * 255).toString(16).padStart(2, '0')).join('');

function paintOf(element, x, y) {
  const css = style(element);
  let color = css.backgroundColor;
  if (element instanceof SVGGeometryElement) {
    const point = new DOMPoint(x, y).matrixTransform(element.getScreenCTM().inverse());
    color = css.fill !== 'none' && element.isPointInFill(point) ? css.fill : css.stroke;
    if (color === 'none' || color.startsWith('url')) return [0, 0, 0, 0];
  }
  const [red, green, blue, opacity] = readColor(color);
  return [red, green, blue, opacity];
}

/** What is painted behind a text at a point of the window. */
function behind(line, x, y) {
  const stack = document.elementsFromPoint(x, y);
  const own = stack.findIndex((element) => element.contains(line.parent));
  const layers = [];
  for (const element of stack.slice(Math.max(own, 0))) {
    if (element instanceof SVGTextContentElement) continue;
    const paint = paintOf(element, x, y);
    layers.push(paint);
    if (paint[3] === 1) break;
  }
  return layers.reverse().reduce((bottom, layer) => over(layer, bottom), [1, 1, 1]);
}

/** Bring a line into the window, which is all elementsFromPoint sees; return how far the page moved. */
function reach(line) {
  const moved = () => window.scrollY - scrolled;
  if (line.bottom - moved() > window.innerHeight || line.top - moved() < 0) window.scrollTo(0, line.top + scrolled - 20);
  return moved();
}

/** What is painted over a line of text, or undefined: each piece of 8 px or more is found, at three heights. */
function coverOf(line, moved) {
  const steps = Math.max(1, Math.ceil((line.right - line.left - 2) / 8));
  for (let step = 0; step <= steps; step++) {
    const x = line.left + 1 + (line.right - line.left - 2) * step / steps;
    for (const share of [0.25, 0.5, 0.75]) {
      const y = line.top + (line.bottom - line.top) * share - moved, stack = document.elementsFromPoint(x, y);
      const above = stack.slice(0, Math.max(0, stack.findIndex((element) => element.contains(line.parent))));
      const cover = above.find((element) => element.tagName === 'IMG' || paintOf(element, x, y)[3] > 0);
      if (cover) return cover;
    }
  }
}

/** The boxes that paint something other than text, from top to bottom, with room for the width of a stroke. */
function paintedBoxes() {
  return all('*').filter((element) => element.tagName === 'IMG' || element instanceof SVGGeometryElement || readColor(style(element).backgroundColor)[3] > 0)
    .map((element) => {
      const { left, right, top, bottom } = element.getBoundingClientRect();
      return { element, left: left - STROKE, right: right + STROKE, top: top - STROKE, bottom: bottom + STROKE };
    }).sort((a, b) => a.top - b.top);
}

/** `texts` go from top to bottom. The browser is asked only about a line that a painted box touches: on a long document each question is slow. */
function checkCovered(texts) {
  const boxes = paintedBoxes();
  let next = 0, near = [];
  for (const line of texts) {
    while (next < boxes.length && boxes[next].top < line.bottom) near.push(boxes[next++]);
    near = near.filter((box) => box.bottom > line.top);
    if (!near.some((box) => box.left < line.right && box.right > line.left && !box.element.contains(line.parent))) continue;
    const cover = coverOf(line, reach(line));
    if (!cover) continue;
    const name = cover.getAttribute('class');
    report('text under something else', 'nothing painted over it', line.parent, line.text, `<${cover.tagName.toLowerCase()}${name ? ` class="${name}"` : ''}> covers it`);
  }
}

function checkContrast(texts) {
  for (const line of texts) {
    const moved = reach(line);
    if (line.parent.closest('.compare .value em')) continue; // the base paints an arrow in its place
    const css = style(line.parent), own = readColor(line.parent.closest('svg') ? css.fill : css.color);
    const y = (line.top + line.bottom) / 2 - moved;
    let worst = null;
    for (const x of [line.left + 1, (line.left + line.right) / 2, line.right - 1]) {
      const ground = behind(line, x, y), letters = over(own, ground), ratio = contrast(letters, ground);
      if (!worst || ratio < worst.ratio) worst = { ratio, letters, ground };
    }
    if (worst.ratio < CONTRAST - 0.005) {
      report('contrast', `${CONTRAST}:1 or more`, line.parent, line.text, `${Math.floor(worst.ratio * 100) / 100}:1, ${hex(worst.letters)} on ${hex(worst.ground)}`);
    }
  }
}

/** The color of a piece of a bar, or null for one with an outline, open or half filled, which differs by its shape. */
function solid(element, pseudo) {
  const css = getComputedStyle(element, pseudo);
  return css.boxShadow === 'none' ? readColor(css.backgroundColor).slice(0, 3) : null;
}

function checkGray() {
  const bars = [
    ...all('.share-bar').map((bar) => [...bar.children].map((part) => ({ part, color: solid(part, '::before') }))),
    ...all('.units').map((bar) => [...bar.children].map((part) => ({ part, color: solid(part.querySelector('.unit-blocks i')) }))),
    ...all('.segments').map((bar) => [...bar.children]
      .filter((piece, at, every) => !at || every[at - 1].className !== piece.className).map((part) => ({ part, color: solid(part) }))),
  ];
  for (const bar of bars) {
    bar.slice(1).forEach((right, at) => {
      const left = bar[at];
      if (!left.color || !right.color || (left.part.textContent.trim() && right.part.textContent.trim())) return;
      const ratio = contrast(left.color, right.color);
      if (ratio < GRAY) {
        report('contrast in gray', `${GRAY}:1 or more, or a label on each`, right.part, right.part.textContent, `${Math.floor(ratio * 100) / 100}:1 between parts ${at + 1} and ${at + 2} of the bar`);
      }
    });
  }
}

// ---- Run ----

let scrolled = 0; // where the window was when the boxes were read

async function measure() {
  document.body.getBoundingClientRect(); // lays the page out, which starts the load of its typefaces
  await document.fonts.ready;
  // Not image.decode(): it works in real time, and the browser ends this page when the time it gave it, which runs ahead, is over.
  if (document.readyState !== 'complete') await new Promise((loaded) => addEventListener('load', loaded, { once: true }));
  scrolled = window.scrollY;
  const texts = lines(document.body);
  checkPlace(texts);
  checkWidth();
  checkFooter();
  checkOverlaps(texts);
  checkImages();
  checkCoverDrawing();
  checkWires();
  checkTypeSize(texts);
  checkColumns();
  checkSiblings();
  checkGray();
  const down = [...texts].sort((a, b) => a.top - b.top); // the last two scroll
  checkCovered(down);
  checkContrast(down);
  return { findings };
}

let result;
try {
  result = await measure();
} catch (error) {
  result = { error: String(error) };
}
// The result replaces the whole page, so no text of the document is left beside it.
const bytes = new TextEncoder().encode(JSON.stringify(result));
let binary = '';
for (const byte of bytes) binary += String.fromCharCode(byte);
document.documentElement.textContent = FENCE + btoa(binary) + FENCE;
