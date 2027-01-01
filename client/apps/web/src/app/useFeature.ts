// Never offer creation on servers that have not advertised it.
import { useEffect, useReducer } from "react";
import { askServer, heardHas } from "@cadenza/app-state";
import { FEATURES, read, write } from "./kept.ts";
import { useOptionalServices } from "./services.tsx";

/** Until this server answers, what it said last counts: an app opened while it is away offers the same as before. */
export function useFeature(feature: Parameters<typeof heardHas>[1], enabled = true) {
  const { client, source } = useOptionalServices() ?? {};
  const [, heard] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    if (!client || !enabled) return;
    const keep = () => {
      const has = heardHas(client, feature);
      if (has !== undefined && !source) write(FEATURES + feature, has ? "1" : null);
    };
    if (heardHas(client, feature) !== undefined) return keep();
    void askServer(client, feature).then(() => {
      keep();
      heard();
    });
  }, [client, source, feature, enabled]);
  return !!client && enabled && (heardHas(client, feature) ?? (!source && !!read(FEATURES + feature)));
}
