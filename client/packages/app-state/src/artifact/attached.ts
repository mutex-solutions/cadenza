// The files attached to a canvas: what an image in its text may call them, and the names they get.
import { clipFileName } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";

/** The attached file an image points at, by name or hash; the first of two with one name, as the server publishes it. */
export function attachedFile(files: readonly FileRef[], dest: string): FileRef | undefined {
  let name = dest.trim().replace(/^\.\//, "");
  try {
    name = decodeURIComponent(name);
  } catch {
    // A stray % is part of the name.
  }
  const hash = /^(?:cadenza-)?file:(.*)$/.exec(name)?.[1];
  return files.find((f) => f.sha256 === hash) ?? files.find((f) => f.name === name);
}

/** The attached files with the new ones added, each under a name of its own ("image-2.webp"), so the text can place it. */
export function attachFiles(files: readonly FileRef[], added: readonly FileRef[]): FileRef[] {
  const out = [...files];
  const taken = new Set(files.map((f) => f.name));
  for (const f of added) {
    const dot = f.name.lastIndexOf(".");
    const at = dot > 0 ? dot : f.name.length;
    let name = f.name;
    for (let n = 2; taken.has(name); n++) {
      const end = `-${n}${f.name.slice(at)}`;
      name = clipFileName(f.name.slice(0, at) + end, end);
    }
    taken.add(name);
    out.push(name === f.name ? f : { ...f, name });
  }
  return out;
}
