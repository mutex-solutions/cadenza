// A folder of note files in memory, for tests.
import type { NoteDisk } from "../lib/notes/store";

/** `hold`, while set, makes every write wait for it. */
export function memoryDisk(files = new Map<string, string>()): NoteDisk & { files: Map<string, string>; hold?: Promise<void> } {
  const d: NoteDisk & { files: Map<string, string>; hold?: Promise<void> } = {
    files,
    read: async (name) => files.get(name),
    async write(name, text) {
      await d.hold;
      files.set(name, text);
    },
    remove: async (name) => void files.delete(name),
    list: async () => [...files.keys()].map((name) => ({ name })),
    clear: async () => files.clear(),
  };
  return d;
}
