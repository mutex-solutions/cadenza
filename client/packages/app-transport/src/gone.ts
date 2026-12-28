import { ApiError } from "./client.ts";

/** Whether the server says that it doesn't have the thing. A 404 also comes from a server too old to know the address. */
export const isNotFound = (e: unknown): boolean => e instanceof ApiError && e.kind === "not_found";

/** Waits for a removal. What another tab or device removed first is gone all the same, so "not found" counts as done. */
export async function goneIsDone(removal: Promise<unknown>): Promise<void> {
  try {
    await removal;
  } catch (e) {
    if (!isNotFound(e)) throw e;
  }
}
