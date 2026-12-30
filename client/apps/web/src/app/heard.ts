// What a change on this server does to what is on screen. Loaded with the live connection, which hears of it.
import type { LibraryStore } from "@cadenza/app-state/web";
import { deviceChange, readArtifact, type Client, type SyncEngine } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import type { Toaster } from "@cadenza/ui-web";
import { goneLine } from "./gone.ts";

export interface Hearers {
  library: LibraryStore;
  /** The artifact of a change made here. */
  own: (e: ChangeEvent) => string | undefined;
  toaster: Toaster;
  arrived: (from: Client, e: ChangeEvent) => void;
  /** Everyone who asked for every change; no event when some may have been missed. */
  tell: (e?: ChangeEvent) => void;
}

type Hears = Required<Pick<ConstructorParameters<typeof SyncEngine>[0], "onEvent" | "onResync">>;

export function heard(client: Client, { library, own, toaster, arrived, tell }: Hearers): Hears {
  return {
    onEvent: (e) => {
      const read = readArtifact(e);
      if (read) return library.markSeen(read, e.at);
      if (!deviceChange(e.kind)) library.changed(own(e));
      const gone = goneLine(e.kind);
      if (gone) toaster.show(gone);
      arrived(client, e);
      tell(e);
    },
    onResync: () => {
      library.changed();
      tell();
    },
  };
}
