// Display names for screens with several servers. The first screen needs only the registry subscription.
import { sourceHint, sourceWords } from "@cadenza/app-state";
import type { SourcesState } from "./sourceModel.ts";

/** The home server uses an empty source id in history and settings sync. */
export function sourceNames(st: SourcesState) {
  const list = [{ id: "", name: st.homeName, url: location.origin }, ...st.sources.map((v) => v.source)];
  const find = (id: string) => list.find((s) => s.id === id);
  return {
    list,
    hint: (id: string) => {
      const s = find(id);
      return s && sourceHint(list, s);
    },
    name: (id: string) => {
      const s = find(id);
      return s && sourceWords(list, s);
    },
  };
}
