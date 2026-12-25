/** Small PNG files, chunk by chunk. */
function crc(bytes: Uint8Array): number {
  let c = ~0;
  for (const b of bytes) {
    c ^= b;
    for (let k = 0; k < 8; k++) c = c & 1 ? (c >>> 1) ^ 0xedb88320 : c >>> 1;
  }
  return ~c >>> 0;
}

/** What an IHDR says of a picture of one pixel. */
const HEAD = [0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0];

export function pngChunk(name: string, data: string | number[] = name === "IHDR" ? HEAD : ""): Uint8Array<ArrayBuffer> {
  const body = [...name, ...data].map((c) => (typeof c === "string" ? c.charCodeAt(0) : c));
  const out = new Uint8Array(8 + body.length);
  const view = new DataView(out.buffer);
  view.setUint32(0, data.length);
  out.set(body, 4);
  view.setUint32(4 + body.length, crc(out.subarray(4, 4 + body.length)));
  return out;
}

export function pngBytes(...chunks: Uint8Array<ArrayBuffer>[]): Blob {
  return new Blob([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), ...chunks], { type: "image/png" });
}
