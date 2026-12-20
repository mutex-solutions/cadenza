import type { Client } from "@cadenza/app-transport";

/**
 * Settings sync (round 1, like VS Code's): a phone or browser that turned it
 * on keeps its appearance and list of sources on one source it picked. Each
 * setting carries when it last changed here; the server keeps the newest
 * value of each key, and this side applies what came back newer than its
 * own. Credentials never go in: callers pass only plain settings.
 */

export type SyncCategory = "appearance" | "notifications" | "sources";

/** When each local setting last changed (ms), by key. */
export type Stamps = Record<string, number>;

/** Plain settings by key; values are JSON. */
export type Values = Record<string, unknown>;

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** stampChanges records now for every key whose value differs from before. */
export function stampChanges(before: Values, after: Values, stamps: Stamps, now: number): Stamps {
  const out = { ...stamps };
  for (const k of Object.keys(after)) {
    if (!same(before[k], after[k])) out[k] = now;
  }
  return out;
}

/** What one round of sync found: values to apply here, and the stamps after applying them. */
export interface SyncResult {
  apply: Values;
  stamps: Stamps;
}

/**
 * syncCategory sends this client's values with their stamps and applies the
 * merged answer: a key comes back to apply when the source holds a newer
 * value than this client's. Keys never stamped here go with stamp 0, so a
 * client that just joined takes what the others chose.
 */
export async function syncCategory(client: Client, category: SyncCategory, local: Values, stamps: Stamps, by: string): Promise<SyncResult> {
  const settings: Record<string, { v: unknown; t: number; by: string }> = {};
  for (const [k, v] of Object.entries(local)) settings[k] = { v, t: stamps[k] ?? 0, by };
  const merged = await client.call("synced-settings-merge", { params: { category }, body: { settings } });
  return mergeAnswer(merged.settings, local, stamps);
}

/** mergeAnswer picks, from the source's merged settings, what to apply here. */
export function mergeAnswer(merged: Record<string, { v: unknown; t: number }>, local: Values, stamps: Stamps): SyncResult {
  const apply: Values = {};
  const out = { ...stamps };
  for (const [k, m] of Object.entries(merged)) {
    if (m.t > (stamps[k] ?? 0) && !same(m.v, local[k])) apply[k] = m.v;
    if (m.t > (out[k] ?? 0)) out[k] = m.t;
  }
  return { apply, stamps: out };
}

/** The choices a client keeps about sync itself; they never sync. */
export interface SyncChoice {
  on: boolean;
  /** The source synced through (its address); the web app's own server when empty. */
  through: string;
  categories: SyncCategory[];
}

export const SYNC_OFF: SyncChoice = { on: false, through: "", categories: ["appearance", "notifications", "sources"] };

/** parseSyncChoice reads a stored choice, falling back to off. */
export function parseSyncChoice(raw: string | null): SyncChoice {
  if (!raw) return SYNC_OFF;
  try {
    const v = JSON.parse(raw) as Partial<SyncChoice>;
    const cats = Array.isArray(v.categories)
      ? v.categories.filter((c): c is SyncCategory => ["appearance", "notifications", "sources"].includes(c))
      : SYNC_OFF.categories;
    return { on: v.on === true, through: typeof v.through === "string" ? v.through : "", categories: cats };
  } catch {
    return SYNC_OFF;
  }
}
