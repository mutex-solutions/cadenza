// The data in Share, refreshed when this artifact's copies change.
import type { Client, SyncEngine } from "@cadenza/app-transport";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";

export interface ShareCopies {
  hosts: ShareHost[];
  copies: SentCopy[];
  mode?: string;
  hostedOff?: boolean;
}

export interface ShareCopiesWatch {
  reload: () => Promise<void>;
  stop: () => void;
}

/** Loads the Share window's data and follows changes from its own source while open. */
export function watchShareCopies(
  { client, id, onChange }: { client: Pick<Client, "call">; id: string; onChange: SyncEngine["onChange"] },
  { loaded, failed }: { loaded: (data: ShareCopies) => void; failed: (error: unknown) => void },
): ShareCopiesWatch {
  let live = true;
  let latest = 0;
  let shown = 0;
  const reload = async () => {
    const request = ++latest;
    try {
      const [hosts, copies, version] = await Promise.all([
        client.call("share-hosts"),
        client.call("artifact-copies", { params: { id } }),
        client.call("version").catch(() => undefined),
      ]);
      if (live && request > shown) {
        shown = request;
        loaded({ hosts: hosts.hosts, copies: copies.copies, mode: version?.mode, hostedOff: version?.hosted_off });
      }
    } catch (error) {
      if (live && request === latest) failed(error);
    }
  };
  void reload();
  const unsubscribe = onChange((event) => {
    if (!event || (event.kind === "copy.changed" && event.thread === id)) void reload();
  });
  return {
    reload,
    stop: () => {
      live = false;
      unsubscribe();
    },
  };
}
