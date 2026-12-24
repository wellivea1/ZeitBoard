// Draws ZeitBoard's icon wherever one is needed, from the one description of it below (ADR-0087).
//
//   node scripts/make-icons.mjs           writes the files
//   node scripts/make-icons.mjs --check   says whether they still match
//
// Windows takes an icon only as pixels, so those files are drawn here too, each size on whole pixels.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { crc32, deflateSync, inflateSync } from "node:zlib";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");

const navy = "#1B2740";
const onNavy = { day: "#F2EEE5", week: "#4A5E86", today: "#EC8661" };
const onPaper = { day: navy, week: "#BCC6DA", today: "#B3401F" };
const onDark = { day: "#EBE5D6", week: "#3F4E73", today: "#E27D5D" };

// The weave. Days run across and the week's threads run down. A day goes over two threads, and starts one
// thread further along than the day below it. The newest day is on top, in red. A thread is rounded where it
// dips under another and square where the cloth is cut. Every thread is as wide as every other.
function weave(threads, cell, gap, round) {
  const pitch = cell + gap;
  const over = (row, column) => (column - (threads - 2 - row) + 2 * threads) % threads < 2;
  const blocks = [];
  const lay = (covers, block) => {
    for (let from = 0; from < threads; from++) {
      if (!covers(from)) continue;
      let to = from + 1;
      while (to < threads && covers(to)) to++;
      const start = from > 0 ? round : 0;
      const end = to < threads ? round : 0;
      blocks.push(block(from * pitch, (to - from) * pitch - gap, start, end));
      from = to;
    }
  };
  for (let row = 0; row < threads; row++) {
    const part = row === 0 ? "today" : "day";
    lay(
      (column) => over(row, column),
      (x, w, l, r) => ({ part, x, y: row * pitch, w, h: cell, corners: [l, r, r, l] }),
    );
  }
  for (let column = 0; column < threads; column++) {
    lay(
      (row) => !over(row, column),
      (y, h, t, b) => ({ part: "week", x: column * pitch, y, w: cell, h, corners: [t, t, b, b] }),
    );
  }
  return { blocks, side: threads * pitch - gap };
}

// Size, threads, the width of a thread, the gap, and the rounding of the tile and of a thread, all in whole
// pixels where it shows. Small icons have three days and three threads, so that a thread stays wide enough to see.
const icons = [
  [16, 3, 4, 1, 3, 1],
  [20, 3, 5, 1, 4, 1],
  [24, 3, 6, 1, 5, 1.5],
  [32, 4, 5, 2, 7, 1.5],
  [40, 4, 7, 2, 9, 2],
  [48, 4, 8, 2, 10, 2],
  [64, 4, 10, 2, 14, 3],
  [128, 4, 20, 4, 28, 5],
  [256, 4, 39, 6, 56, 10],
  [512, 4, 77, 12, 112, 21],
  [1024, 4, 154, 24, 224, 42],
];

function icon(size) {
  const [, threads, cell, gap, tile, round] = icons.find(([wanted]) => wanted === size);
  const { blocks, side } = weave(threads, cell, gap, round);
  const edge = Math.floor((size - side) / 2); // At 20 pixels, half a pixel up and to the left.
  return [
    { fill: navy, x: 0, y: 0, w: size, h: size, corners: [tile, tile, tile, tile] },
    ...blocks.map((b) => ({ ...b, fill: onNavy[b.part], x: b.x + edge, y: b.y + edge })),
  ];
}

// ---- as vectors

const number = (value) => String(Math.round(value * 100) / 100);
function outline({ x, y, w, h, corners: [tl, tr, br, bl] }) {
  const turn = (r, dx, dy) =>
    r ? `a${number(r)} ${number(r)} 0 0 1 ${number(dx)} ${number(dy)}` : "";
  return (
    `M${number(x + tl)} ${number(y)}H${number(x + w - tr)}${turn(tr, tr, tr)}V${number(y + h - br)}` +
    `${turn(br, -br, br)}H${number(x + bl)}${turn(bl, -bl, -bl)}V${number(y + tl)}${turn(tl, tl, -tl)}Z`
  );
}
const byFill = (blocks, fill) => {
  const fills = new Map();
  for (const block of blocks)
    fills.set(fill(block), (fills.get(fill(block)) ?? "") + outline(block));
  return [...fills];
};
const svg = (side, paths) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${side} ${side}">\n${paths
    .map(([fill, d]) => `  <path fill="${fill}" d="${d}"/>\n`)
    .join("")}</svg>\n`;
const iconSvg = (size) =>
  svg(
    size,
    byFill(icon(size), (b) => b.fill),
  );
function markSvg(colours) {
  const { blocks, side } = weave(4, 86, 12, 23);
  return svg(
    side,
    byFill(blocks, (b) => colours[b.part]),
  );
}
// In one colour the week's threads are outlines, drawn wholly inside their own edge.
function oneColourSvg(colour, line = 10) {
  const { blocks, side } = weave(4, 86, 12, 23);
  const solid = blocks
    .filter((b) => b.part !== "week")
    .map(outline)
    .join("");
  const thin = blocks
    .filter((b) => b.part === "week")
    .map((b) => {
      const inner = b.corners.map((r) => Math.max(r - line / 2, 0));
      return outline({
        x: b.x + line / 2,
        y: b.y + line / 2,
        w: b.w - line,
        h: b.h - line,
        corners: inner,
      });
    })
    .join("");
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${side} ${side}">\n` +
    `  <path fill="${colour}" d="${solid}"/>\n` +
    `  <path fill="none" stroke="${colour}" stroke-width="${line}" d="${thin}"/>\n</svg>\n`
  );
}

// Android draws vectors itself. Where it allows one colour only, the week's threads are the same colour, fainter.
function androidVector(side, view, cloth, paint, comment) {
  const { blocks, side: width } = weave(...cloth);
  const edge = (view - width) / 2;
  const paths = byFill(
    blocks.map((b) => ({ ...b, x: b.x + edge, y: b.y + edge })),
    (b) => paint[b.part],
  );
  return (
    `<?xml version="1.0" encoding="utf-8"?>\n<!-- ${comment} Drawn by scripts/make-icons.mjs. -->\n` +
    `<vector xmlns:android="http://schemas.android.com/apk/res/android"\n` +
    `    android:width="${side}dp"\n    android:height="${side}dp"\n` +
    `    android:viewportWidth="${view}"\n    android:viewportHeight="${view}">\n${paths
      .map(([fill, d]) => {
        const [colour, alpha] = fill.split(" ");
        const faint = alpha ? `        android:fillAlpha="${alpha}"\n` : "";
        return `    <path\n        android:fillColor="${colour}"\n${faint}        android:pathData="${d}" />\n`;
      })
      .join("")}</vector>\n`
  );
}
const themed = { day: "@color/brand_name", week: "@color/brand_week", today: "@color/brand_dot" };
const oneTint = { day: "#FFFFFF", today: "#FFFFFF", week: "#FFFFFF 0.45" };

// The window colours the mark with its theme, so it takes the shapes alone.
function markModule() {
  const { blocks, side } = weave(4, 86, 12, 23);
  const shapes = byFill(blocks, (b) => b.part).map(([part, d]) => `  ${part}: "${d}",\n`);
  return `// Drawn by scripts/make-icons.mjs: the weave's three colours, each as one shape.\nexport const mark = {\n  side: ${side},\n${shapes.join("")}};\n`;
}

// ---- as pixels

function inside({ x, y, w, h, corners }, px, py) {
  if (px < x || py < y || px > x + w || py > y + h) return false;
  const left = px - x;
  const top = py - y;
  const near = (r, dx, dy) => dx >= r || dy >= r || (r - dx) ** 2 + (r - dy) ** 2 <= r * r;
  return (
    near(corners[0], left, top) &&
    near(corners[1], w - left, top) &&
    near(corners[2], w - left, h - top) &&
    near(corners[3], left, h - top)
  );
}
function pixels(shapes, size) {
  const image = new Float64Array(size * size * 4);
  const steps = 8;
  for (const shape of shapes) {
    const colour = [1, 3, 5].map((at) => parseInt(shape.fill.slice(at, at + 2), 16));
    for (let y = Math.floor(shape.y); y < Math.ceil(shape.y + shape.h); y++) {
      for (let x = Math.floor(shape.x); x < Math.ceil(shape.x + shape.w); x++) {
        // The shapes bulge outward only, so a pixel with its four corners inside is wholly inside.
        const whole =
          inside(shape, x, y) &&
          inside(shape, x + 1, y) &&
          inside(shape, x, y + 1) &&
          inside(shape, x + 1, y + 1);
        let cover = whole ? 1 : 0;
        if (!whole) {
          for (let i = 0; i < steps * steps; i++) {
            const at = [x + ((i % steps) + 0.5) / steps, y + (Math.floor(i / steps) + 0.5) / steps];
            if (inside(shape, ...at)) cover += 1 / (steps * steps);
          }
        }
        if (!cover) continue;
        const p = (y * size + x) * 4;
        const under = image[p + 3];
        const alpha = cover + under * (1 - cover);
        for (let c = 0; c < 3; c++) {
          image[p + c] = (colour[c] * cover + image[p + c] * under * (1 - cover)) / alpha;
        }
        image[p + 3] = alpha;
      }
    }
  }
  return Uint8Array.from(image, (value, i) => Math.round(i % 4 === 3 ? value * 255 : value));
}
function png(size) {
  const image = pixels(icon(size), size);
  const rows = Buffer.alloc(size * (size * 4 + 1));
  for (let y = 0; y < size; y++)
    rows.set(image.subarray(y * size * 4, (y + 1) * size * 4), y * (size * 4 + 1) + 1);
  const chunk = (name, data) => {
    const body = Buffer.concat([Buffer.from(name, "latin1"), data]);
    const out = Buffer.alloc(body.length + 8);
    out.writeUInt32BE(data.length, 0);
    body.copy(out, 4);
    out.writeUInt32BE(crc32(body), body.length + 4);
    return out;
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(size, 0);
  header.writeUInt32BE(size, 4);
  header.set([8, 6, 0, 0, 0], 8);
  const signature = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  return Buffer.concat([
    signature,
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(rows, { level: 9 })),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}
function ico(sizes) {
  const images = sizes.map(png);
  const head = Buffer.alloc(6 + 16 * sizes.length);
  head.writeUInt16LE(1, 2);
  head.writeUInt16LE(sizes.length, 4);
  let offset = head.length;
  images.forEach((image, i) => {
    const at = 6 + 16 * i;
    head.set([sizes[i] % 256, sizes[i] % 256, 0, 0, 1, 0, 32, 0], at);
    head.writeUInt32LE(image.length, at + 8);
    head.writeUInt32LE(offset, at + 12);
    offset += image.length;
  });
  return Buffer.concat([head, ...images]);
}

// ---- the files

const phone = "apps/android/app/src/main/res/drawable";
const files = {
  "docs/brand/icon.svg": iconSvg(512),
  "docs/brand/icon-small.svg": iconSvg(24),
  "docs/brand/mark.svg": markSvg(onPaper),
  "docs/brand/mark-on-dark.svg": markSvg(onDark),
  "docs/brand/mark-one-colour.svg": oneColourSvg("#000000"),
  "apps/desktop/frontend/src/components/mark.ts": markModule(),
  "apps/desktop/build/appicon.png": png(1024),
  "apps/desktop/build/windows/icon.ico": ico([16, 20, 24, 32, 40, 48, 64, 128, 256]),
  [`${phone}/ic_launcher_foreground.xml`]: androidVector(
    108,
    108,
    [4, 10.8, 1.6, 2.9],
    onNavy,
    "The weave, on the launcher's navy.",
  ),
  [`${phone}/ic_launcher_monochrome.xml`]: androidVector(
    108,
    108,
    [4, 10.8, 1.6, 2.9],
    oneTint,
    "The weave in the one colour a themed launcher gives it.",
  ),
  [`${phone}/brand_mark.xml`]: androidVector(
    19,
    380,
    [4, 86, 12, 23],
    themed,
    "The weave beside the name, in the page's colours.",
  ),
  [`${phone}/ic_notice.xml`]: androidVector(
    24,
    24,
    [3, 6, 1, 1.5],
    oneTint,
    "The status bar's mark: three days of the weave.",
  ),
};

// Two drawings are the same if their pixels are, however tightly either was packed.
function unpacked(data) {
  const parts = [];
  for (let at = data.indexOf("IDAT"); at !== -1; at = data.indexOf("IDAT", at + 4)) {
    const length = data.readUInt32BE(at - 4);
    parts.push(inflateSync(data.subarray(at + 4, at + 4 + length)));
  }
  return Buffer.concat(parts);
}
const same = (path, made, found) =>
  typeof made === "string"
    ? made === found.toString("utf8").replaceAll("\r\n", "\n")
    : unpacked(made).equals(unpacked(found));

const checking = process.argv.includes("--check");
const wrong = [];
for (const [path, made] of Object.entries(files)) {
  const full = join(root, path);
  if (checking) {
    if (!existsSync(full) || !same(path, made, readFileSync(full))) wrong.push(path);
  } else {
    mkdirSync(dirname(full), { recursive: true });
    writeFileSync(full, made);
  }
}
if (wrong.length > 0) {
  console.error(
    `These no longer match scripts/make-icons.mjs. Run it to draw them again:\n  ${wrong.join("\n  ")}`,
  );
  process.exitCode = 1;
} else {
  console.log(`${Object.keys(files).length} icon files ${checking ? "match" : "written"}.`);
}
