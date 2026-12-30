// Whether an uploaded file is there: what the storage says of an upload, and what the server says when it needs the file.
import type { FileRef } from "./api.gen.ts";
import { ApiError } from "./apiError.ts";
import type { PutAnswer } from "./xhrPut.ts";

/**
 * Whether the storage itself said that it has the file. S3 and a server's own storage say so without a word; a page, or
 * any other text, is from something in between.
 */
export async function isStored(answer: PutAnswer): Promise<boolean> {
  if (![200, 201, 204].includes(answer.status)) return false;
  return !(await answer.text().catch(() => "half an answer")).trim();
}

/** Whether a call failed because a file it names isn't there. A server from before 0.3.6 says so only in words. */
const isMissing = (e: unknown): e is ApiError =>
  e instanceof ApiError && (e.reason === "not_uploaded" || (e.kind === "invalid" && e.message.endsWith("is not uploaded")));

/**
 * Sends a call that names uploaded files. When the server misses one, `up` brings them up again (only what the server
 * lacks is sent) and the call is made once more. `lost` hears that they are not there after all.
 */
export async function withStored<T>(up: () => Promise<FileRef[]>, call: (files: FileRef[]) => Promise<T>, lost: () => void): Promise<T> {
  for (let again = false; ; again = true) {
    const files = await up();
    try {
      return await call(files);
    } catch (e) {
      if (!isMissing(e)) throw e;
      lost();
      if (again) throw new ApiError("unavailable", "The upload didn't reach the server's storage. Try again.", e.status);
    }
  }
}
