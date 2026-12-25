import { ApiError } from "./client.ts";

/** Waits for a removal. What another tab or device removed first is gone all the same, so "not found" counts as done. */
export async function goneIsDone(removal: Promise<unknown>): Promise<void> {
  try {
    await removal;
  } catch (e) {
    if (!(e instanceof ApiError && (e.status === 404 || e.kind === "not_found"))) throw e;
  }
}
