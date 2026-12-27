// Takes the notification of a question off the screen once nothing on its artifact waits for an answer any more: it was
// answered on another device, or the agent took it back. It needs Cadenza open in this browser; nothing is pushed for it.
import { ApiError, type Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";

type Changes = (f: (e?: ChangeEvent) => void) => () => void;

/** The notifications of questions that show now, of one artifact or of all. */
async function shown(artifact?: string): Promise<Notification[]> {
  const reg = await navigator.serviceWorker?.getRegistration?.("/sw.js");
  const all = (await reg?.getNotifications?.(artifact ? { tag: artifact } : undefined)) ?? [];
  return all.filter((n) => n.tag && (n.data as { kind?: string } | null)?.kind === "question");
}

/** True once the server says that no question of the artifact is open, or that it no longer opens. */
const settled = (client: Client, artifact: string) =>
  client.call("thread-view", { params: { id: artifact }, query: { view: "summary" } }).then(
    (v) => v.thread.open_questions === 0,
    (e: unknown) => e instanceof ApiError && (e.status === 404 || e.status === 410),
  );

/** When a notification came, where the browser says it. */
const cameAt = (n: Notification) => (n as Notification & { timestamp?: number }).timestamp;

async function closeSettled(client: Client, artifact?: string): Promise<void> {
  for (const n of await shown(artifact)) {
    if (!(await settled(client, n.tag))) continue;
    // A question asked meanwhile has taken its place under the same tag, and stays.
    for (const now of await shown(n.tag)) if (cameAt(now) === cameAt(n)) now.close();
  }
}

/** Looks now, and again with every change. Returns how to stop. */
export function closeSettledQuestions(client: Client, onChange: Changes): () => void {
  // One look after the other, so a slow answer never closes what a later one would keep.
  let looking = Promise.resolve();
  let stopped = false;
  const look = (artifact?: string) => {
    looking = looking.then(() => (stopped ? undefined : closeSettled(client, artifact))).catch(() => undefined);
  };
  look();
  const off = onChange((e) => {
    // A change without an artifact, such as a new device, settles no question.
    if (!e || e.thread) look(e?.thread);
  });
  return () => {
    stopped = true;
    off();
  };
}
