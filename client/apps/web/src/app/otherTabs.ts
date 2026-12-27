// Page-long settings read the latest stored value, not a possibly older event. A clear affects every key.
const readers = new Map<string, () => void>();

export function followSetting(key: string, reload: () => void): void {
  readers.set(key, reload);
}

/** The writing tab already dated the change and arranged to sync it. */
export let readingOtherTab = false;
globalThis.window?.addEventListener("storage", (e) => {
  if (e.storageArea && e.storageArea !== localStorage) return;
  readingOtherTab = true;
  try {
    if (e.key === null) for (const reload of readers.values()) reload();
    else readers.get(e.key)?.();
  } finally {
    readingOtherTab = false;
  }
});
