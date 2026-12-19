import * as SecureStore from "expo-secure-store";
import { familiesOf } from "../lib/monoFont";
import { STORE_KEYS } from "../lib/storeKeys";

/**
 * The font pair saved under Settings → Font, read once as the app starts:
 * every style sheet takes its family then, so a new pick applies on the
 * next start (Settings restarts the app for it).
 */
export function savedFamilies(): { mono: string; sans: string } {
  try {
    const raw = SecureStore.getItem(STORE_KEYS.look);
    const font = raw ? (JSON.parse(raw) as { font?: unknown }).font : null;
    return familiesOf(typeof font === "string" ? font : null);
  } catch {
    return familiesOf(null);
  }
}
