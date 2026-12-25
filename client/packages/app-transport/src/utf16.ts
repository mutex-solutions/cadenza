/** A file whose words Cadenza shows: a web page or a note. Any other file is only stored and downloaded. */
const SHOWN = /\.(txt|text|md|markdown)$/i;

/**
 * A page or note saved as UTF-16, as Windows tools do, as UTF-8, which is how every viewer reads it. Like the CLI,
 * it needs the byte order mark, and leaves every other file as it is.
 */
export async function asUtf8(data: Blob, name: string, type: string, bytes: (b: Blob) => Promise<ArrayBuffer>): Promise<Blob> {
  if (type !== "text/html" && !SHOWN.test(name)) return data;
  const view = new DataView(await bytes(data));
  const mark = view.byteLength > 1 ? view.getUint16(0) : 0;
  if (mark !== 0xfffe && mark !== 0xfeff) return data;
  const units = new Uint16Array((view.byteLength >> 1) - 1);
  for (let i = 0; i < units.length; i++) units[i] = view.getUint16(2 * i + 2, mark === 0xfffe);
  let text = "";
  for (let i = 0; i < units.length; i += 4096) text += String.fromCharCode(...units.subarray(i, i + 4096));
  // Half a character can't be stored as UTF-8, and iOS would send nothing at all.
  return new Blob([text.replace(/[\ud800-\udfff]/gu, "\ufffd")], { type });
}
