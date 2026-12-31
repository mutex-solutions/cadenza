import { crc32, deflateSync } from "node:zlib";

/** A browser without a WebP encoder returns a PNG when asked for WebP. */
export function canEncodeWebP(): Promise<boolean> {
  return new Promise((resolve) => document.createElement("canvas").toBlob((blob) => resolve(blob?.type === "image/webp"), "image/webp"));
}

function chunk(name: string, data: Buffer): Buffer {
  const body = Buffer.concat([Buffer.from(name, "latin1"), data]);
  const size = Buffer.alloc(4);
  size.writeUInt32BE(data.length);
  const sum = Buffer.alloc(4);
  sum.writeUInt32BE(crc32(body));
  return Buffer.concat([size, body, sum]);
}

/** A grey PNG a browser can draw, with a text note inside when given. */
export function greyPng(width: number, height: number, note?: string): Buffer {
  const head = Buffer.alloc(13);
  head.writeUInt32BE(width, 0);
  head.writeUInt32BE(height, 4);
  head[8] = 8; // bits for each pixel; the zeros after it say grey, not interlaced
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", head),
    ...(note ? [chunk("tEXt", Buffer.from(`Comment\0${note}`, "latin1"))] : []),
    chunk("IDAT", deflateSync(Buffer.alloc((width + 1) * height, 0x80).map((v, i) => (i % (width + 1) ? v : 0)))),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}
