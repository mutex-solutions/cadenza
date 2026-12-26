import { beforeEach, expect, it, jest } from "@jest/globals";
import { sourceDisk } from "./disk";
import { heldFiles } from "./heldFiles";

/** The phone's files and folders by path. */
const mockFiles = new Map<string, string>();
jest.mock("expo-file-system", () => {
  const join = (parts: (string | { uri: string })[]) => parts.map((p) => (typeof p === "string" ? p : p.uri)).join("/");
  class Entry {
    uri: string;
    constructor(...parts: (string | { uri: string })[]) {
      this.uri = join(parts);
    }
    get name() {
      return this.uri.slice(this.uri.lastIndexOf("/") + 1);
    }
  }
  class File extends Entry {
    get exists() {
      return mockFiles.has(this.uri);
    }
    delete() {
      mockFiles.delete(this.uri);
    }
    async copy(to: File) {
      const bytes = mockFiles.get(this.uri);
      if (bytes === undefined) throw new Error("no such file");
      mockFiles.set(to.uri, bytes);
    }
    async move(to: File) {
      await this.copy(to);
      this.delete();
    }
  }
  class Directory extends Entry {
    get exists() {
      return [...mockFiles.keys()].some((k) => k.startsWith(`${this.uri}/`));
    }
    create() {}
    list() {
      return [...mockFiles.keys()].filter((k) => k.startsWith(`${this.uri}/`)).map((k) => new File(k));
    }
    delete() {
      for (const k of [...mockFiles.keys()]) if (k.startsWith(`${this.uri}/`)) mockFiles.delete(k);
    }
  }
  return { File, Directory, Paths: { cache: { uri: "file:///cache" } } };
});

const kept = (id: string, name: string, type = "application/pdf") => ({ id, name, type, size: 4 });
const paths = () => [...mockFiles.keys()];
beforeEach(() => mockFiles.clear());

it("holds what was picked outside device backups, and finds it again after a restart by its id", async () => {
  mockFiles.set("file:///cache/ImagePicker/x.HEIC", "photo");
  const source = { uri: "file:///cache/ImagePicker/x.HEIC", name: "IMG_1.HEIC", type: "application/octet-stream", size: 4, photo: true };
  const file = kept("id-1", "IMG_1.HEIC", "image/jpeg");
  const held = await heldFiles.hold("home", source, file);
  expect(held).toMatchObject({ name: "IMG_1.HEIC", photo: true });
  expect(paths()).toEqual([held.uri]);
  expect(held.uri).toMatch(/^file:\/\/\/cache\/attached\/s-home-[0-9a-f]+\/id-1\.HEIC$/);
  // Tried again it is there already.
  expect(await heldFiles.hold("home", held, file)).toBe(held);
  expect(heldFiles.find("home", file)).toEqual({ uri: held.uri, name: "IMG_1.HEIC", type: "image/jpeg", size: 4, photo: true });
  heldFiles.drop("home", file);
  expect(heldFiles.find("home", file)).toBeUndefined();
});

it("copies a file that isn't the app's own, and never deletes it", async () => {
  mockFiles.set("file:///shared/a.pdf", "text");
  await heldFiles.hold("home", { uri: "file:///shared/a.pdf", name: "a.pdf", type: "application/pdf" }, kept("id-2", "a.pdf"));
  expect(paths()).toHaveLength(2);
  expect(heldFiles.find("home", kept("id-2", "a.pdf"))).not.toHaveProperty("photo");
});

it("stays when a source's other files are cleared, goes when the person leaves, and leaves other sources alone", async () => {
  for (const s of ["home", "work"]) {
    mockFiles.set("file:///cache/p/a.pdf", "text");
    await heldFiles.hold(s, { uri: "file:///cache/p/a.pdf", name: "a.pdf", type: "application/pdf" }, kept("id-3", "a.pdf"));
  }
  await sourceDisk("home").clear();
  expect(heldFiles.find("home", kept("id-3", "a.pdf"))).toBeTruthy();
  heldFiles.forget("home");
  expect(heldFiles.find("home", kept("id-3", "a.pdf"))).toBeUndefined();
  expect(heldFiles.find("work", kept("id-3", "a.pdf"))).toBeTruthy();
});

it("sweeps out what no words name any more", async () => {
  for (const id of ["used", "left"]) {
    mockFiles.set("file:///cache/p/a.pdf", "text");
    await heldFiles.hold("home", { uri: "file:///cache/p/a.pdf", name: "a.pdf", type: "application/pdf" }, kept(id, "a.pdf"));
  }
  heldFiles.sweep("home", (id) => id === "used");
  expect(paths().map((p) => p.split("/").pop())).toEqual(["used.pdf"]);
  heldFiles.sweep("nowhere", () => false);
});
