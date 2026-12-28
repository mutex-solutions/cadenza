import { useServices } from "../../app/services.tsx";
import { useSources } from "./useSources.ts";

/** The source this screen shows, by its name on this device; undefined while there is only one source. */
export function useSourceHere(): { id: string; name: string } | undefined {
  const { source } = useServices();
  const st = useSources();
  if (!st.enabled || st.sources.length === 0) return undefined;
  if (!source) return { id: "home", name: st.homeName };
  return st.sources.find((v) => v.source.id === source.id)?.source ?? source;
}
