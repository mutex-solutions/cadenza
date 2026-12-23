import type { Client } from "@cadenza/app-transport";

/** Writes and publishes a canvas as the client's account; returns its id. */
export async function makeCanvas(client: Client, title: string, body: string): Promise<string> {
  const draft = await client.call("draft-save", { body: { title, body } });
  return (await client.call("draft-publish", { params: { id: draft.id } })).artifact_id;
}

/** Publishes the next version of a canvas, so copies of the last one are behind. */
export async function newVersion(client: Client, id: string): Promise<void> {
  const v = await client.call("thread-view", { params: { id } });
  const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
  const body = `${latest?.summary ?? ""}\n\nSay **Order total**, never Grand total.`;
  const draft = await client.call("draft-save", { body: { artifact_id: id, title: v.thread.title, body, files: [] } });
  await client.call("draft-publish", { params: { id: draft.id } });
}
