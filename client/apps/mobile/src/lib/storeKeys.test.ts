// Every secure-store write must use a key from storeKeys.ts, so the
// fresh-install wipe (freshInstall.ts) knows every key there is.
import { describe, expect, it } from "vitest";
import { PER_SOURCE_KEYS, STORE_KEYS, staysHere } from "./storeKeys";

declare global {
  interface ImportMeta {
    glob(patterns: string[], options: { query: "?raw"; import: "default"; eager: true }): Record<string, string>;
  }
}

// Vitest reads every source file (not tests) as text.
const FILES = import.meta.glob(["../**/*.ts", "../**/*.tsx", "../../App.tsx", "!../**/*.test.ts", "!../**/*.test.tsx", "!../test/**"], {
  query: "?raw",
  import: "default",
  eager: true,
});

/** The store interface and the thin wrappers that pass a caller's key through. */
const PASS_THROUGH = ["/secureStore.ts", "/prefs.ts", "/session.ts", "/keptMap.ts", "/features/keys/pinStore.ts"];

/** A key expression that comes from storeKeys.ts. */
function fromList(arg: string, text: string): boolean {
  if (
    /^STORE_KEYS\.\w+$/.test(arg) ||
    /^(tokenKey|accountKey|serverKey|personKey|signInKey|deviceKey|notifyKey|notifySettingsKey|syncNewCopiesKey|shareDestKey|notesFeatureKey|keysRoomKey)\(/.test(
      arg,
    )
  )
    return true;
  // One of everyKey (freshInstall.ts), which reads this list.
  if (arg === "listedKey") return /everyKey\(store\)/.test(text);
  if (arg === "unsentKey" || arg === "unsavedCanvasKey") return true;
  // A local name for a listed key: `const KEY = STORE_KEYS.x` or a destructured alias.
  const alias = new RegExp(`(const ${arg} = STORE_KEYS(\\.\\w+|\\[\\w+\\])|\\b${arg}\\b[^;]*\\} = STORE_KEYS)`);
  return /^[A-Z_]+$/.test(arg) && alias.test(text);
}

describe("secure-store keys", () => {
  const files = Object.entries(FILES);

  it("are all named in storeKeys.ts", () => {
    expect(files.length).toBeGreaterThan(50);
    let writes = 0;
    for (const [path, text] of files) {
      if (PASS_THROUGH.some((p) => path.endsWith(p))) continue;
      const args = [
        ...[...text.matchAll(/setItemAsync\(\s*([^,]+?)\s*,/g)].map((m) => m[1] ?? ""),
        ...[...text.matchAll(/new KeptMap<\w+>\(\s*([^,]+?)\s*,/g)].map((m) => m[1] ?? ""),
        ...[...text.matchAll(/saveChoice\(\s*[^,]+,\s*([^,]+?)\s*,/g)].map((m) => m[1] ?? ""),
      ];
      for (const arg of args) {
        writes++;
        expect(fromList(arg, text), `${path}: ${arg}`).toBe(true);
      }
    }
    expect(writes).toBeGreaterThan(5);
  });

  it("are never spelled out anywhere else", () => {
    const listed = new Set<string>(Object.values(STORE_KEYS));
    for (const [path, text] of files) {
      if (path.endsWith("/storeKeys.ts")) continue;
      for (const m of text.matchAll(/["'`](cadenza\.[a-zA-Z.]+)/g)) {
        const key = m[1] ?? "";
        const isStoreKey = listed.has(key) || key.startsWith("cadenza.token.") || key.startsWith("cadenza.device.");
        expect(isStoreKey, `${path}: ${key}`).toBe(false);
      }
    }
  });

  it("stay on this phone, but for choices, addresses and what says nothing about a person", () => {
    const inBackups = [
      ...["sources", "legacyServer", "legacyDevice", "welcome", "appearance", "look", "syncNewCopies", "settingsSync", "groupBy"],
      ...["folded", "newPlace", "notesStart", "notesOnPhone", "notesNoticeSeen", "notesVim", "hardwareKeyboard", "answeredBefore"],
      ...["notificationsOff", "notificationTests", "sharedSeen"],
    ];
    const fixed = Object.entries(STORE_KEYS).filter(([, key]) => !staysHere(key));
    expect(fixed.map(([name]) => name).sort()).toEqual(inBackups.sort());
    const perSource = PER_SOURCE_KEYS.map((k) => k("home")).filter((key) => !staysHere(key));
    expect(perSource.map((key) => key.replace(/^cadenza\.|\.home$/g, "")).sort()).toEqual(
      ["device", "notes.feature", "notify", "person", "share.last", "sign-in", "sync.new-copies"].sort(),
    );
  });
});
