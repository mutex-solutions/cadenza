import { lazy as reactLazy } from "react";
import { untilLoaded } from "./staleChunks.ts";

/** React.lazy for everything the app loads later: while the server is down it waits, instead of failing for good. */
export const lazy: typeof reactLazy = (load) => reactLazy(() => untilLoaded(load));
