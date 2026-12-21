import { sourceHint, type SourceLibrary, type Where } from "@cadenza/app-state";

/** One choice under Where in the Filter sheet. */
export interface WhereOption {
  value: string;
  label: string;
  /** The address, when two sources share a name. */
  hint?: string;
  /** A signed-out source can't be picked. */
  disabled?: boolean;
}

/** The Where value a filter holds, in the form `pick` takes. */
export function whereValue(w: Where | null): string {
  if (!w) return "all";
  return w.machine ? `m:${w.source}:${w.machine}` : `src:${w.source}`;
}

/** Where's choices: All, then each source (when there are several) followed by its machines. */
export function whereOptions(libs: SourceLibrary[]): WhereOption[] {
  const out: WhereOption[] = [{ value: "all", label: "All" }];
  const many = libs.length > 1;
  const all = libs.map((l) => l.source);
  for (const lib of libs) {
    const hint = sourceHint(all, lib.source);
    if (many) out.push({ value: `src:${lib.source.id}`, label: lib.source.name, ...(hint ? { hint } : {}), disabled: !lib.signedIn });
    if (!lib.signedIn) continue;
    for (const m of lib.machines) out.push({ value: `m:${lib.source.id}:${m.id}`, label: m.name });
  }
  return out;
}
