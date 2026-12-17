import type { Owner } from "./owner.ts";
import { signInOwner } from "./owner.ts";
import { startServer, type RunningServer } from "./server.ts";

/** The mock's share host: where public copies of your artifacts live. */
const shareHostName = "Mutex share";

/** A share host the scenario uses, with its server (stopped with the worker's). */
export interface SeededHost {
  readonly id: string;
  readonly server: RunningServer;
  /** The host's own owner: someone else, who can send you a .cadenza file. */
  readonly owner: Owner;
}

/**
 * Seeds sharing as the mock has it: a second server on this computer as the
 * share host (a host key made there, added here), and a public copy of the
 * canvas u1 that is one version behind, so Share shows Update copy.
 */
export async function seedShareHost(owner: Owner, canvasId: string | undefined): Promise<SeededHost> {
  const server = await startServer();
  try {
    const hostOwner = await signInOwner(server.url);
    const key = await hostOwner.client.call("host-key-add", { body: { label: "e2e home server" } });
    const host = await owner.client.call("share-host-add", { body: { name: shareHostName, url: server.url, key: key.key } });
    if (canvasId) {
      await owner.client.call("copy-publish", { params: { id: canvasId }, body: { host_id: host.id } });
      await newVersion(owner, canvasId);
    }
    return { id: host.id, server, owner: hostOwner };
  } catch (e) {
    await server.stop();
    throw e;
  }
}

/**
 * A .cadenza file someone else made: a canvas on the host, exported there
 * under `sender`, as the bytes a browser would pick.
 */
export async function fileFromSomeoneElse(host: SeededHost, title: string, sender: string): Promise<{ name: string; buffer: Buffer }> {
  const { client } = host.owner;
  const draft = await client.call("draft-save", { body: { title, body: `# ${title}\n\nMade on another server.` } });
  const made = await client.call("draft-publish", { params: { id: draft.id } });
  const out = await client.call("artifact-export", { params: { id: made.artifact_id }, body: { sender_name: sender } });
  const res = await fetch(new URL(out.url, host.server.url));
  if (!res.ok) throw new Error(`download ${out.url}: ${res.status}`);
  const name = `${title.toLowerCase().replace(/[^a-z0-9]+/g, "-")}.cadenza`;
  return { name, buffer: Buffer.from(await res.arrayBuffer()) };
}

/** Publishes the next version of a canvas, so copies of the last one are behind. */
async function newVersion(owner: Owner, canvasId: string): Promise<void> {
  const v = await owner.client.call("thread-view", { params: { id: canvasId } });
  const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
  const body = `${latest?.summary ?? ""}\n\nSay **Order total**, never Grand total.`;
  const draft = await owner.client.call("draft-save", { body: { artifact_id: canvasId, title: v.thread.title, body, files: [] } });
  await owner.client.call("draft-publish", { params: { id: draft.id } });
}
