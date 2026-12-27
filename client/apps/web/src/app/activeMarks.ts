// An artifact's unsent words outlive its page, but not the connection that reports them.
import type { UnsentMarks } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";

export const activeMarks = new WeakMap<Client, { marks: UnsentMarks; tabs?: BroadcastChannel }>();

export function forgetMarks(client: Client): void {
  const active = activeMarks.get(client);
  if (!active) return;
  activeMarks.delete(client);
  active.marks.stop();
  active.tabs?.close();
}
