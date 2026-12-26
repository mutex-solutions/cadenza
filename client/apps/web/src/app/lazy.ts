import { lazy as reactLazy, type ComponentType, type LazyExoticComponent } from "react";
import { needsReload, untilLoaded, type Part } from "./staleChunks.ts";

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- any props, as React.lazy has it
type Any = ComponentType<any>;

/**
 * React.lazy for everything the app loads later: while the server is away it waits. What can't be loaded at all stays
 * at its fallback with the shared message, as a dialog or menu has no error screen of its own and would empty the page.
 * With `part`, for one that loads by itself, no message shows before somebody asks for it.
 */
export const lazy = <T extends Any>(load: () => Promise<{ default: T }>, part?: Part): LazyExoticComponent<T> =>
  reactLazy(() =>
    untilLoaded(load, part).catch(async (e: unknown) => {
      console.error(e);
      await part?.asked;
      return needsReload();
    }),
  );
