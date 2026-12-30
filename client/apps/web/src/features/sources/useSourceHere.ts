import { useServices } from "../../app/services.tsx";
import { sourceNames } from "./sourceNames.ts";
import { useSources } from "./useSources.ts";

/** The source this screen shows, by its name on this device; undefined while there is only one source. */
export function useSourceHere(): { id: string; name: string } | undefined {
  const { source } = useServices();
  const st = useSources();
  if (!st.enabled || st.sources.length === 0) return undefined;
  return { id: source?.id ?? "home", name: sourceNames(st).name(source?.id ?? "") ?? source?.name ?? st.homeName };
}
