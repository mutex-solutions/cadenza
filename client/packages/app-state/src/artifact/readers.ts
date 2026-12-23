// Who can read a canvas once it is published: counted by the server, followed while the editor is open.
import type { Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";

/**
 * How many agent sessions can read a canvas once it's published: the server counts them by its own access rules.
 * undefined when it can't say, as on an older server or offline.
 * @internal Exported for its tests.
 */
export async function canvasReaders(client: Pick<Client, "call">, artifactId?: string): Promise<number | undefined> {
  try {
    if (artifactId) return (await client.call("artifact-access", { params: { id: artifactId } })).readers;
    return (await client.call("access")).new_readers;
  } catch {
    return undefined;
  }
}

export interface ReadersWatch {
  /** Counts again before publishing; throws when more can read it now than the screen said, after telling it so. */
  confirm(): Promise<void>;
  stop(): void;
}

/** Tells set the count now and after every change to access, and stops telling older answers. onChange is the source's own. */
export function watchReaders(
  o: { client: Pick<Client, "call">; onChange: (f: (e?: ChangeEvent) => void) => () => void; artifactId?: string },
  set: (n: number | undefined) => void,
): ReadersWatch {
  let asked = 0;
  let live = true;
  let shown: number | undefined;
  const load = async () => {
    const mine = ++asked;
    const n = await canvasReaders(o.client, o.artifactId);
    if (live && mine === asked) set((shown = n));
    return n;
  };
  void load();
  const stop = o.onChange((e) => {
    if (!e || e.kind.startsWith("access.") || e.kind === "machine.changed") void load();
  });
  return {
    confirm: async () => {
      const before = shown;
      const n = await load();
      if (before === undefined || n === undefined || n <= before) return;
      throw new Error(`${n} agent ${n === 1 ? "session" : "sessions"} can read this now, not ${before}. Press Publish again to go on.`);
    },
    stop: () => {
      live = false;
      stop();
    },
  };
}
