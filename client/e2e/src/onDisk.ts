/** What a browser wrote down of a page: a search through every file of a profile on disk. */
import { readdir, readFile } from "node:fs/promises";
import { join } from "node:path";

/** Firefox packs its session files: LZ4 blocks behind a header with the length. */
function unpacked(file: Buffer): Buffer {
  if (file.subarray(0, 8).toString("latin1") !== "mozLz40\0") return file;
  const out = Buffer.alloc(file.readUInt32LE(8));
  let from = 12;
  let to = 0;
  const length = (short: number) => {
    let all = short;
    if (short === 15)
      for (let more = 255; more === 255; all += more) {
        more = file[from++] ?? 0;
      }
    return all;
  };
  while (from < file.length) {
    const token = file[from++]!;
    const plain = length(token >> 4);
    file.copy(out, to, from, from + plain);
    from += plain;
    to += plain;
    if (from >= file.length) break;
    const back = file.readUInt16LE(from);
    from += 2;
    for (let left = length(token & 15) + 4; left > 0; left--, to++) out[to] = out[to - back]!;
  }
  return out;
}

/** The texts that stand in a file of the profile, each with the files. */
export async function writtenIn(profile: string, texts: readonly string[]): Promise<Record<string, string[]>> {
  const found: Record<string, string[]> = {};
  for (const file of await readdir(profile, { recursive: true, withFileTypes: true })) {
    if (!file.isFile()) continue;
    const path = join(file.parentPath, file.name);
    // The browser runs: a file may be gone by now.
    const bytes = unpacked(await readFile(path).catch(() => Buffer.alloc(0)));
    for (const text of texts)
      if (bytes.includes(text) || bytes.includes(Buffer.from(text, "utf16le"))) (found[text] ??= []).push(path.slice(profile.length + 1));
  }
  return found;
}
