// The phone's files by path, in place of expo-file-system, for what shares leave behind: iOS's app group folder and
// Android's cache. `sharedFilesOn` gives native/sharedFiles working on them.
import { jest } from "@jest/globals";
import { secureStoreModule } from "./noteMocks";

type Part = string | { uri: string };

/** The app group's folder: JavaScript gets it without /private, and what the extension writes comes with it. */
export const GROUP = "/var/mobile/Containers/Shared/AppGroup/0C1D";
export const CACHE = "/data/user/0/cadenza/cache";

export const sharedFolder = {
  files: new Set<string>(),
  onList: undefined as (() => void) | undefined,
  /** What happens when a file is deleted; a test makes it fail. */
  onDelete: undefined as ((path: string) => void) | undefined,
  /** What happens when a file is made. */
  onCreate: undefined as ((path: string) => void) | undefined,
  reset(...files: string[]): void {
    sharedFolder.files = new Set(files);
    sharedFolder.onList = undefined;
    sharedFolder.onDelete = undefined;
    sharedFolder.onCreate = undefined;
  },
};

const plain = (uri: string) => uri.replace("file://", "").replace(/^\/private/, "");

class Entry {
  uri: string;
  constructor(...parts: Part[]) {
    this.uri = `file://${plain(parts.map((p) => (typeof p === "string" ? p : p.uri)).join("/"))}`;
  }
}

class File extends Entry {
  get exists() {
    return sharedFolder.files.has(plain(this.uri));
  }
  create() {
    sharedFolder.onCreate?.(plain(this.uri));
    sharedFolder.files.add(plain(this.uri));
  }
  delete() {
    sharedFolder.onDelete?.(plain(this.uri));
    sharedFolder.files.delete(plain(this.uri));
  }
}

class Directory extends Entry {
  private get inside() {
    return [...sharedFolder.files].filter((f) => f.startsWith(`${plain(this.uri)}/`));
  }
  get exists() {
    return this.inside.length > 0;
  }
  list() {
    sharedFolder.onList?.();
    const names = this.inside.map((f) => f.slice(plain(this.uri).length + 1).split("/"));
    const folders = new Set(names.flatMap(([first, ...rest]) => (rest.length ? [first ?? ""] : [])));
    return [
      ...names.flatMap(([name, ...rest]) => (rest.length ? [] : [new File(this, name ?? "")])),
      ...[...folders].map((name) => new Directory(this, name)),
    ];
  }
  delete() {
    for (const f of this.inside) sharedFolder.files.delete(f);
  }
}

const fileSystem = {
  File,
  Directory,
  Paths: { cache: { uri: `file://${CACHE}` }, appleSharedContainers: { "group.solutions.mutex.cadenza": new Directory(GROUP) } },
};

/** native/sharedFiles as each system gets it: what it does is chosen when it loads. */
export function sharedFilesOn(os: "ios" | "android") {
  let files: typeof import("../native/sharedFiles").sharedFiles | undefined;
  jest.isolateModules(() => {
    jest.doMock("react-native", () => ({ Platform: { OS: os } }));
    jest.doMock("expo-file-system", () => fileSystem);
    jest.doMock("../native/secureStore", () => secureStoreModule);
    files = jest.requireActual<typeof import("../native/sharedFiles")>("../native/sharedFiles").sharedFiles;
  });
  jest.dontMock("react-native");
  if (!files) throw new Error("not loaded");
  return files;
}
