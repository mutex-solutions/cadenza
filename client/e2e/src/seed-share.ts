import { makeCanvas, newVersion } from "./canvas.ts";
import type { Owner } from "./owner.ts";
import { signInOwner } from "./owner.ts";
import { startShareHost, type RunningServer } from "./server.ts";

/** The share host: where public copies of your artifacts live. */
const shareHostName = "Mutex share";

/** A share host the scenario uses, with its server (stopped with the worker's). */
export interface SeededHost {
  readonly id: string;
  readonly server: RunningServer;
  /** The host's own owner: someone else, who can send you a .cadenza file. */
  readonly owner: Owner;
}

/**
 * Seeds sharing: a second server on this computer as the
 * share host (a host key made there, added here), and a public copy of the
 * canvas u1 that is one version behind, so Share shows Update to version.
 */
export async function seedShareHost(owner: Owner, canvasId: string | undefined): Promise<SeededHost> {
  const server = await startShareHost();
  try {
    const hostOwner = await signInOwner(server.url, server.log());
    const key = await hostOwner.client.call("host-key-add", { body: { label: "e2e home server" } });
    const host = await owner.client.call("share-host-add", { body: { name: shareHostName, url: server.url, key: key.key } });
    if (canvasId) {
      await owner.client.call("copy-publish", { params: { id: canvasId }, body: { host_id: host.id } });
      await newVersion(owner.client, canvasId);
    }
    return { id: host.id, server, owner: hostOwner };
  } catch (e) {
    await server.stop();
    throw e;
  }
}

/** Runs run while agents have to ask before they publish to the host, then lets them publish again. */
export async function whileAgentsAsk<T>(owner: Owner, host: Pick<SeededHost, "id">, run: () => Promise<T>): Promise<T> {
  const allow = (agents_may_publish: boolean) =>
    owner.client.call("share-host-set", { params: { id: host.id }, body: { agents_may_publish } });
  await allow(false);
  try {
    return await run();
  } finally {
    await allow(true);
  }
}

/**
 * A .cadenza file someone else made: a canvas on the host, exported there
 * under `sender`, as the bytes a browser would pick.
 */
export async function fileFromSomeoneElse(host: SeededHost, title: string, sender: string): Promise<{ name: string; buffer: Buffer }> {
  const { client } = host.owner;
  const id = await makeCanvas(client, title, `# ${title}\n\nMade on another server.`);
  const out = await client.call("artifact-export", { params: { id }, body: { sender_name: sender } });
  const res = await fetch(new URL(out.url, host.server.url));
  if (!res.ok) throw new Error(`download ${out.url}: ${res.status}`);
  const name = `${title.toLowerCase().replace(/[^a-z0-9]+/g, "-")}.cadenza`;
  return { name, buffer: Buffer.from(await res.arrayBuffer()) };
}
