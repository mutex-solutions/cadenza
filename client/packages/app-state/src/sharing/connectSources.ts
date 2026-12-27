import { ApiError, type Client, PlainError } from "@cadenza/app-transport";

/** Whether a failed check ended a connection that waits for its code: it can't finish, so only starting again helps. */
export function connectionEnded(error: unknown): boolean {
  return error instanceof ApiError && error.kind === "conflict";
}

/**
 * Connects one source to another that the same app is signed in to, so the first publishes public links on the
 * second: the first asks, the app confirms the code on the second with its own sign-in there, and the first
 * collects its key. No code or key is shown, typed or kept by the app.
 */
export async function connectSources(from: Client, to: Client, url: string): Promise<void> {
  const start = await from.call("connection-start", { body: { url } });
  await to.call("connection-approve", { body: { code: start.code } });
  const done = await from.call("connection-status", { params: { id: start.id } });
  if (done.status !== "connected") throw new PlainError("The two sources didn't finish connecting.");
}
