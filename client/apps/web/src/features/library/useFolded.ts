import { foldedPref } from "../../app/prefs.ts";

/** The groups and sources you folded by clicking their heading, kept on this device. */
export function useFolded(): [Set<string>, (key: string) => void] {
  const raw = foldedPref.use();
  const folded = new Set(raw.split(",").filter(Boolean));
  const toggle = (key: string) => {
    const next = new Set(folded);
    if (!next.delete(key)) next.add(key);
    foldedPref.set([...next].join(","));
  };
  return [folded, toggle];
}
