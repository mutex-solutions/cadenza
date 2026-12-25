// What component tests put in place of the phone's note files and its remembered choices: both in memory, fresh
// after `reset()`. Used as `jest.mock(path, () => jest.requireActual("…/test/noteMocks").notesModule)`.
import { Notes } from "../lib/notes/store";
import { memoryDisk } from "./noteDisk";

const fresh = () => {
  const disks = new Map<string, ReturnType<typeof memoryDisk>>();
  return new Notes((place) => disks.get(place) ?? (disks.set(place, memoryDisk()), disks.get(place)!));
};

export const noteMocks = {
  notes: fresh(),
  /** What the secure store holds, by key. */
  flags: new Map<string, string>(),
  reset(): void {
    noteMocks.notes = fresh();
    noteMocks.flags.clear();
  },
};

/** In place of features/note/notes. */
export const notesModule = {
  get notes() {
    return noteMocks.notes;
  },
};

/** In place of native/secureStore. */
export const secureStoreModule = {
  secureStore: {
    getItemAsync: async (k: string) => noteMocks.flags.get(k) ?? null,
    setItemAsync: async (k: string, v: string) => void noteMocks.flags.set(k, v),
    deleteItemAsync: async (k: string) => void noteMocks.flags.delete(k),
  },
};
