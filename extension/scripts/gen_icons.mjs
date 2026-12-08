// Makes the icon set of the extension (plan AM27): icon16.png, icon48.png, and
// icon128.png, for the `icons` key of extension/manifest.json. Usage:
//   node extension/scripts/gen_icons.mjs [<folder>]
// <folder> defaults to extension/icons/, found from this file and not from the working
// folder. The sign: a square with round corners in one blue, with a white ring in its
// middle. It is not the sign of the handover notification (extension/icon128.png, a
// white "!" on red), which stays as it is. The person can replace the three files; then
// the test of the script in extension/test/manifest.test.ts changes in the same commit.
//
// Each file is an 8-bit RGBA PNG with only the chunks IHDR, IDAT, and IEND: no time and
// no text. The pixel data goes into stored (not compressed) deflate blocks, written here
// with no zlib, because the compressed bytes of node:zlib can change with the version of
// zlib in Node. The drawing uses only +, -, *, /, Math.abs, and Math.round, which give
// exact results, the same on each computer. So each run gives the same bytes. The release
// zip compresses the files.

import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const USAGE = "usage: node extension/scripts/gen_icons.mjs [<folder>]";
const DEFAULT_OUT = join(import.meta.dirname, "..", "icons");
const SIZES = [16, 48, 128];
// The shape, in units of the icon side. The square leaves 1/16 free on each side.
const EDGE = 1 / 16;
const CORNER = 0.18;
const RING_OUT = 0.28;
const RING_IN = 0.16;
const BLUE = [37, 99, 235];
const WHITE = [255, 255, 255];
// Samples for each pixel, on each axis, for smooth edges.
const SAMPLES = 8;

function inSquare(x, y) {
  const half = 0.5 - EDGE;
  const qx = Math.abs(x - 0.5) - (half - CORNER);
  const qy = Math.abs(y - 0.5) - (half - CORNER);
  if (qx <= 0 || qy <= 0) return qx <= CORNER && qy <= CORNER;
  return qx * qx + qy * qy <= CORNER * CORNER;
}

function inRing(x, y) {
  const d = (x - 0.5) * (x - 0.5) + (y - 0.5) * (y - 0.5);
  return d <= RING_OUT * RING_OUT && d >= RING_IN * RING_IN;
}

// The RGBA rows of one icon, each row after its filter byte 0.
function pixels(size) {
  const row = 1 + size * 4;
  const out = Buffer.alloc(size * row);
  const all = SAMPLES * SAMPLES;
  for (let py = 0; py < size; py++) {
    for (let px = 0; px < size; px++) {
      let square = 0;
      let ring = 0;
      for (let sy = 0; sy < SAMPLES; sy++) {
        for (let sx = 0; sx < SAMPLES; sx++) {
          const x = (px + (sx + 0.5) / SAMPLES) / size;
          const y = (py + (sy + 0.5) / SAMPLES) / size;
          if (!inSquare(x, y)) continue;
          square++;
          if (inRing(x, y)) ring++;
        }
      }
      const at = py * row + 1 + px * 4;
      if (square === 0) continue;
      for (let c = 0; c < 3; c++) {
        out[at + c] = Math.round((ring * WHITE[c] + (square - ring) * BLUE[c]) / square);
      }
      out[at + 3] = Math.round((255 * square) / all);
    }
  }
  return out;
}

const CRC_TABLE = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});

function crc32(bytes) {
  let c = 0xffffffff;
  for (const b of bytes) c = CRC_TABLE[(c ^ b) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

// A zlib stream of stored deflate blocks (RFC 1950 and RFC 1951, block type 0).
function stored(data) {
  const parts = [Buffer.from([0x78, 0x01])];
  for (let at = 0; at < data.length; at += 65535) {
    const block = data.subarray(at, at + 65535);
    const head = Buffer.alloc(5);
    head[0] = at + 65535 >= data.length ? 1 : 0;
    head.writeUInt16LE(block.length, 1);
    head.writeUInt16LE(~block.length & 0xffff, 3);
    parts.push(head, block);
  }
  let a = 1;
  let b = 0;
  for (const byte of data) {
    a = (a + byte) % 65521;
    b = (b + a) % 65521;
  }
  const adler = Buffer.alloc(4);
  adler.writeUInt32BE(((b << 16) | a) >>> 0);
  parts.push(adler);
  return Buffer.concat(parts);
}

function chunk(type, data) {
  const body = Buffer.concat([Buffer.from(type, "ascii"), data]);
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(body));
  return Buffer.concat([length, body, crc]);
}

function png(size) {
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", ihdr),
    chunk("IDAT", stored(pixels(size))),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

const args = process.argv.slice(2);
if (args.length > 1) {
  console.error(USAGE);
  process.exit(2);
}
const out = args[0] ?? DEFAULT_OUT;
mkdirSync(out, { recursive: true });
for (const size of SIZES) {
  writeFileSync(join(out, `icon${size}.png`), png(size));
}
console.log(`gen_icons: ${SIZES.map((size) => `icon${size}.png`).join(", ")}, to ${out}`);
