import { lazy as reactLazy } from "react";
import { needsReload, untilLoaded } from "./staleChunks.ts";

/**
 * React.lazy for everything the app loads later: while the server is away it waits. What can't be loaded at all stays
 * at its fallback with the shared message, as a dialog or menu has no error screen of its own and would empty the page.
 */
export const lazy: typeof reactLazy = (load) =>
  reactLazy(() =>
    untilLoaded(load).catch((e: unknown) => {
      console.error(e);
      return needsReload();
    }),
  );
