import { PlainError } from "./apiError.ts";
import { FILE_LIMIT_MS, withTimeLimit } from "./timeLimit.ts";

/** Fetches an exported copy from its link, for Save a copy. Any failure, or ten minutes without the whole file, reads the same. */
export async function downloadCopy(url: string): Promise<Blob> {
  try {
    return await withTimeLimit(FILE_LIMIT_MS, async (signal) => {
      const res = await fetch(url, { signal });
      if (!res.ok) throw new Error(`status ${res.status}`);
      return res.blob();
    });
  } catch {
    throw new PlainError("The copy couldn't be downloaded. Try again.");
  }
}
