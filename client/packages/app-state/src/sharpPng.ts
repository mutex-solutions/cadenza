/** A PNG as it is stored when pictures stay sharp: the same pixels, without what else the file says. */
import { MAX_PICTURE_BYTES } from "./pictures.ts";

const SIGNATURE = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];

/**
 * The chunks that make the picture: pixels, colours and animation. The rest (text, EXIF with a place, the time) is
 * left out, but for which way up EXIF says it is. internal/cli/prepare/png.go keeps the same ones.
 */
const SHOWN = new Set("IHDR PLTE IDAT IEND tRNS cHRM gAMA iCCP sBIT sRGB cICP mDCV cLLI bKGD pHYs acTL fcTL fdAT".split(" "));

/** The name "eXIf" as a number. */
const EXIF = 0x65584966;

type Bytes = Uint8Array<ArrayBuffer>;

/** What a PNG begins with after its signature: how long its header is, and "IHDR". */
const HEADER = [0, 0, 0, 13, 0x49, 0x48, 0x44, 0x52];

/** The picture to store, or null when the file is no PNG, has no header, is cut short or is too big to store. */
export function sharpPng(bytes: Bytes): Bytes | null {
  if (![...SIGNATURE, ...HEADER].every((b, i) => bytes[i] === b)) return null;
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const parts = [bytes.subarray(0, 8)];
  for (let at = 8; at + 12 <= bytes.length;) {
    // Length, name, data, checksum.
    const end = at + 12 + view.getUint32(at);
    if (end > bytes.length) return null;
    const name = String.fromCharCode(...bytes.subarray(at + 4, at + 8));
    if (SHOWN.has(name)) parts.push(bytes.subarray(at, end));
    if (name === "eXIf") parts.push(turnChunk(turnOf(bytes.subarray(at + 8, end - 4))));
    if (name === "IEND") return join(parts);
    at = end;
  }
  return null;
}

/** How big a stored PNG is shown, in pixels; turned when its EXIF says so. */
export function pngSize(png: Bytes): { width: number; height: number } {
  const view = new DataView(png.buffer, png.byteOffset, png.byteLength);
  let turn = 1;
  for (let at = 8; at + 12 <= png.length; at += 12 + view.getUint32(at))
    if (view.getUint32(at + 4) === EXIF) turn = turnOf(png.subarray(at + 8, at + 8 + view.getUint32(at)));
  const [width, height] = [view.getUint32(16), view.getUint32(20)];
  return turn >= 5 ? { width: height, height: width } : { width, height };
}

function join(parts: Bytes[]): Bytes | null {
  const size = parts.reduce((n, p) => n + p.length, 0);
  if (size > MAX_PICTURE_BYTES) return null;
  const out = new Uint8Array(size);
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

/** EXIF's orientation: 2 to 8 are the turns and mirrors, 1 is as it is or nothing that can be read. */
function turnOf(exif: Bytes): number {
  const view = new DataView(exif.buffer, exif.byteOffset, exif.byteLength);
  const little = exif[0] === 0x49;
  if (exif.length < 8) return 1;
  const first = view.getUint32(4, little);
  if (first + 2 > exif.length) return 1;
  const last = first + 2 + view.getUint16(first, little) * 12;
  for (let at = first + 2; at < last && at + 12 <= exif.length; at += 12) {
    if (view.getUint16(at, little) !== 0x0112) continue;
    const turn = view.getUint16(at + 8, little);
    return turn >= 2 && turn <= 8 ? turn : 1;
  }
  return 1;
}

/** A chunk with EXIF that holds this orientation alone; nothing for 1. */
function turnChunk(turn: number): Bytes {
  if (turn === 1) return new Uint8Array();
  const exif = [0x4d, 0x4d, 0, 42, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, turn, 0, 0, 0, 0, 0, 0];
  const out = new Uint8Array([0, 0, 0, exif.length, 0x65, 0x58, 0x49, 0x66, ...exif, 0, 0, 0, 0]);
  new DataView(out.buffer).setUint32(out.length - 4, crc32(out.subarray(4, -4)));
  return out;
}

function crc32(bytes: Bytes): number {
  let c = ~0;
  for (const b of bytes) {
    c ^= b;
    for (let k = 0; k < 8; k++) c = c & 1 ? (c >>> 1) ^ 0xedb88320 : c >>> 1;
  }
  return ~c >>> 0;
}
