import { foldedPref } from "../../app/prefs.ts";

/** A JSON list; before there was one, keys joined by commas. */
function parse(raw: string): string[] {
  if (!raw.startsWith("[")) return raw.split(",").filter(Boolean);
  try {
    return JSON.parse(raw) as string[];
  } catch {
    return [];
  }
}

/** The groups and sources you folded by clicking their heading, kept on this device. Another source's groups are its own. */
export function useFolded(sourceId?: string): { folded: (key: string) => boolean; toggle: (key: string) => void } {
  const keys = new Set(parse(foldedPref.use()));
  const own = (key: string) => (sourceId ? `source:${sourceId}/${key}` : key);
  const toggle = (key: string) => {
    if (!keys.delete(own(key))) keys.add(own(key));
    foldedPref.set(JSON.stringify([...keys]));
  };
  return { folded: (key) => keys.has(own(key)), toggle };
}
