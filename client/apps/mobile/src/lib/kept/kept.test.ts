import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { AttachmentView } from "@cadenza/app-transport/api";
import { fakeDisk } from "../../test/disk";
import { diskKV, forget, keptLibraries } from "./disk";
import { fileHints, KeptFiles } from "./files";
import { KeptViewer } from "./viewer";

const A = "a".repeat(64);
const B = "b".repeat(64);
const C = "c".repeat(64);
const link = (sha: string) => `https://files.test/${sha}`;

describe("the saved copy on the phone", () => {
  it("keeps a value under its key and gives it back after a restart", async () => {
    const disk = fakeDisk();
    await diskKV(disk).set("sync:v1", { v: 1, inbox: [{ id: "t1" }] });
    expect([...disk.files.keys()]).toEqual(["sync_v1.json"]);
    expect(await diskKV(disk).get("sync:v1")).toEqual({ v: 1, inbox: [{ id: "t1" }] });
  });

  it("has nothing for a key never set, and nothing after a delete", async () => {
    const kv = diskKV(fakeDisk());
    expect(await kv.get("sync:v1")).toBeUndefined();
    await kv.set("sync:v1", 1);
    await kv.delete("sync:v1");
    expect(await kv.get("sync:v1")).toBeUndefined();
  });

  it("rejects a file that is not JSON, so the engine starts without a saved copy", async () => {
    await expect(diskKV(fakeDisk({ "sync_v1.json": "{half" })).get("sync:v1")).rejects.toThrow();
  });

  it("keeps each source's library in that source's folder", async () => {
    const disks = { home: fakeDisk(), work: fakeDisk() };
    const kept = keptLibraries((id) => disks[id as "home" | "work"], ["home", "work"]);
    await kept.save("home", { items: [], machines: [], at: 7 });
    expect(await kept.load("home")).toEqual({ items: [], machines: [], at: 7 });
    expect(await kept.load("work")).toBeUndefined();
  });

  it("opens each source's folder once, at the start, so a library that loads after a sign-out isn't written back", async () => {
    const opened: string[] = [];
    const disk = fakeDisk();
    const kept = keptLibraries(
      (id) => {
        opened.push(id);
        return disk;
      },
      ["home"],
    );
    expect(opened).toEqual(["home"]);
    await kept.save("home", { items: [], machines: [], at: 7 });
    await kept.load("home");
    expect(opened).toEqual(["home"]);
  });
});

describe("the kept viewer", () => {
  const js = (text: string, type = "text/javascript") => new Response(text, { status: 200, headers: { "Content-Type": type } });
  const viewer = (disk = fakeDisk(), answer: () => Promise<Response> = async () => js("window.CadenzaViewer={v:2}")) => {
    const fetch = vi.fn(answer);
    return { disk, fetch, v: new KeptViewer({ disk, url: "https://cz.test/viewer/viewer.js", fetch }) };
  };

  it("has none before the server gave one, then keeps the server's", async () => {
    const { disk, fetch, v } = viewer();
    expect(await v.get()).toBeUndefined();
    await v.refresh();
    expect(fetch).toHaveBeenCalledWith("https://cz.test/viewer/viewer.js");
    expect(await v.get()).toBe("window.CadenzaViewer={v:2}");
    expect(disk.files.get("viewer.js")).toBe("window.CadenzaViewer={v:2}");
  });

  it("gives the kept one when the server can't be reached", async () => {
    const { v } = viewer(fakeDisk({ "viewer.js": "window.CadenzaViewer={v:1}" }), () => Promise.reject(new Error("offline")));
    await v.refresh();
    expect(await v.get()).toBe("window.CadenzaViewer={v:1}");
  });

  it("asks again each time the app comes back, once for callers asking together", async () => {
    let version = 1;
    const { disk, fetch, v } = viewer(fakeDisk(), async () => js(`window.CadenzaViewer={v:${version}}`));
    await Promise.all([v.refresh(), v.refresh()]);
    expect(fetch).toHaveBeenCalledTimes(1);
    version = 2;
    await v.refresh();
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(await v.get()).toBe("window.CadenzaViewer={v:2}");
    expect(disk.files.get("viewer.js")).toBe("window.CadenzaViewer={v:2}");
  });

  it.each([
    ["a page that is not the script", () => js("<html>Sign in to Wi-Fi</html>", "text/html")],
    ["a script that is not the viewer", () => js("alert(1)")],
    ["an error", () => new Response("window.CadenzaViewer", { status: 500, headers: { "Content-Type": "text/javascript" } })],
  ])("never keeps %s", async (_name, answer) => {
    const { disk, v } = viewer(fakeDisk({ "viewer.js": "window.CadenzaViewer={v:1}" }), async () => answer());
    await v.refresh();
    expect(disk.files.get("viewer.js")).toBe("window.CadenzaViewer={v:1}");
  });
});

describe("the files of an artifact", () => {
  it("finds each attached file, its preview and the files inside a template's data", () => {
    const attachments: AttachmentView[] = [
      { index: 0, file: { sha256: A, size: 10, type: "image/png", name: "a.png", preview_sha256: B } },
      { index: 1, template: "gallery", data: { blocks: [{ image: { sha256: C, size: 5, type: "text/html", name: "p.html" } }] } },
      { index: 2, template: "note", data: { text: "no files", sha256: "not a file" } },
    ];
    expect(fileHints(attachments)).toEqual({
      [A]: { type: "image/png", size: 10, preview: B },
      [B]: { type: "image/webp" },
      [C]: { type: "text/html", size: 5 },
    });
  });
});

describe("kept files", () => {
  function setup(over: { offline?: boolean; limits?: { file: number; total: number } } = {}) {
    const disk = fakeDisk();
    const state = { offline: over.offline ?? false, fail: false };
    const url = vi.fn(async (sha: string) => {
      if (state.fail) throw new ApiError("offline", "Can't reach the server", 0);
      return link(sha);
    });
    /** What the server says each link's file weighs; it doesn't say for a link not listed. */
    const sizes: Record<string, number> = {};
    const size = vi.fn(async (of: string): Promise<number | undefined> => sizes[of]);
    const files = new KeptFiles({ url, disk, size, offline: () => state.offline, ...(over.limits ? { limits: over.limits } : {}) });
    return { disk, state, url, files, size, sizes };
  }
  const HINTS = { [A]: { type: "image/png", size: 4, preview: B }, [B]: { type: "image/webp" } };

  it("gives the server's link while the server answers", async () => {
    const { files, disk } = setup();
    expect(await files.get(A, HINTS)).toBe(link(A));
    expect(disk.downloads).toEqual([]);
  });

  it("keeps an opened artifact's images and pages, once", async () => {
    const { files, disk } = setup();
    disk.remote = { [link(A)]: "full", [link(B)]: "pre", [link(C)]: "<p>page</p>" };
    const hints = { ...HINTS, [C]: { type: "text/html", size: 11 } };
    await files.keep(hints);
    await files.keep(hints);
    expect(disk.downloads).toEqual([link(A), link(B), link(C)]);
    expect([...disk.files.keys()]).toEqual([`f-${A}`, `f-${B}`, `f-${C}`]);
  });

  it("gives the kept copy when the server can't be reached, with the file's type", async () => {
    const { files, disk, state } = setup();
    disk.remote = { [link(A)]: "full", [link(B)]: "pre" };
    await files.keep(HINTS);
    state.offline = true;
    expect(await files.get(A, HINTS)).toBe(`data:image/png;base64,${btoa("full")}`);
    // Not yet known to be out of reach: the link request fails first.
    state.offline = false;
    state.fail = true;
    expect(await files.get(B, HINTS)).toBe(`data:image/webp;base64,${btoa("pre")}`);
  });

  it("shows the preview when the image itself was too big to keep", async () => {
    const { files, disk, state } = setup({ limits: { file: 3, total: 100 } });
    disk.remote = { [link(B)]: "pre" };
    await files.keep(HINTS);
    expect(disk.downloads).toEqual([link(B)]);
    state.offline = true;
    expect(await files.get(A, HINTS)).toBe(`data:image/webp;base64,${btoa("pre")}`);
  });

  it("fails as before for a file that was never kept", async () => {
    const { files, state } = setup();
    state.fail = true;
    await expect(files.get(A, HINTS)).rejects.toThrow("Can't reach the server");
    await expect(files.get(C)).rejects.toThrow("Can't reach the server");
  });

  it("keeps no video, PDF or download, and nothing while the server is out of reach", async () => {
    const { files, disk, state } = setup();
    await files.keep({ [A]: { type: "video/mp4", size: 1 }, [B]: { type: "application/pdf", size: 1 }, [C]: { type: "application/zip" } });
    state.offline = true;
    await files.keep(HINTS);
    expect(disk.downloads).toEqual([]);
  });

  it("drops a preview that turns out too big, and goes on after a file that fails", async () => {
    const { files, disk } = setup({ limits: { file: 3, total: 100 } });
    disk.remote = { [link(B)]: "too big", [link(C)]: "ok" };
    await files.keep({ [A]: { type: "image/png", size: 1 }, [B]: { type: "image/webp" }, [C]: { type: "text/plain", size: 2 } });
    expect(disk.downloads).toEqual([link(A), link(B), link(C)]);
    expect([...disk.files.keys()]).toEqual([`f-${C}`]);
  });

  it.each([
    ["is gone", new ApiError("not_found", "No such file", 404)],
    ["is no longer allowed", new ApiError("forbidden", "Not shared with you", 403)],
  ])("drops the kept copy and its preview when the server says the file %s", async (_name, refusal) => {
    const { files, disk, url, state } = setup();
    disk.remote = { [link(A)]: "full", [link(B)]: "pre", [link(C)]: "page" };
    const hints = { ...HINTS, [C]: { type: "text/plain", size: 4 } };
    await files.keep(hints);
    url.mockRejectedValueOnce(refusal);
    await expect(files.get(A, hints)).rejects.toBe(refusal);
    expect([...disk.files.keys()]).toEqual([`f-${C}`]);
    // Out of reach later, neither it nor its preview shows; the other files still do.
    state.offline = true;
    state.fail = true;
    await expect(files.get(A, hints)).rejects.toThrow("Can't reach the server");
    expect(await files.get(C, hints)).toBe(`data:text/plain;base64,${btoa("page")}`);
  });

  it("gives no kept copy for a server that answers with an error, and keeps the copy", async () => {
    const { files, disk, url, state } = setup();
    disk.remote = { [link(A)]: "full", [link(B)]: "pre" };
    await files.keep(HINTS);
    const broken = new ApiError("internal", "Something went wrong", 500);
    url.mockRejectedValueOnce(broken);
    await expect(files.get(A, HINTS)).rejects.toBe(broken);
    url.mockRejectedValueOnce(new Error("not an answer at all"));
    await expect(files.get(A, HINTS)).rejects.toThrow("not an answer at all");
    state.offline = true;
    expect(await files.get(A, HINTS)).toBe(`data:image/png;base64,${btoa("full")}`);
  });

  it("asks the server how big a file is when its artifact doesn't say, and never fetches one over the limit", async () => {
    const { files, disk, size, sizes } = setup({ limits: { file: 3, total: 100 } });
    disk.remote = { [link(A)]: "huge file", [link(B)]: "pre", [link(C)]: "pg" };
    sizes[link(A)] = 500 * 1024 * 1024;
    sizes[link(B)] = 3;
    const hints = { [A]: { type: "image/png", size: 0 }, [B]: { type: "image/webp" }, [C]: { type: "text/plain", size: 2 } };
    await files.keep(hints);
    await files.keep(hints);
    expect(disk.downloads).toEqual([link(B), link(C)]);
    expect(size.mock.calls).toEqual([[link(A)], [link(B)]]);
  });

  it("fetches a file over the limit once when the server doesn't say how big it is", async () => {
    const { files, disk, size } = setup({ limits: { file: 3, total: 100 } });
    disk.remote = { [link(B)]: "too big" };
    await files.keep({ [B]: { type: "image/webp" } });
    await files.keep({ [B]: { type: "image/webp" } });
    await files.keep({ [B]: { type: "image/webp" } });
    expect(disk.downloads).toEqual([link(B)]);
    expect(size).toHaveBeenCalledTimes(1);
    expect(disk.files.size).toBe(0);
  });

  it("keeps a file again after the system emptied the cache", async () => {
    const { files, disk, state } = setup();
    disk.remote = { [link(A)]: "full", [link(B)]: "pre" };
    await files.keep(HINTS);
    disk.files.clear();
    state.offline = true;
    await expect(files.get(A, HINTS)).resolves.toBe(link(A));
    state.offline = false;
    await files.keep(HINTS);
    expect(disk.downloads).toEqual([link(A), link(B), link(A), link(B)]);
    expect([...disk.files.keys()]).toEqual([`f-${A}`, `f-${B}`]);
  });

  it("makes room by dropping the files kept longest ago, never the library or the viewer", async () => {
    const { files, disk } = setup({ limits: { file: 10, total: 9 } });
    await disk.write("library.json", "x".repeat(50));
    disk.remote = { [link(A)]: "aaaa", [link(B)]: "bbbb", [link(C)]: "cccc" };
    await files.keep({ [A]: { type: "image/png" }, [B]: { type: "image/png" } });
    await files.keep({ [C]: { type: "image/png" } });
    expect([...disk.files.keys()]).toEqual(["library.json", `f-${B}`, `f-${C}`]);
    // What was dropped is fetched again the next time its artifact is opened.
    await files.keep({ [A]: { type: "image/png" } });
    expect(disk.downloads).toEqual([link(A), link(B), link(C), link(A)]);
  });
});

describe("forgetting a source", () => {
  it("drops the engine's saved copy first, then everything kept on the phone", async () => {
    const disk = fakeDisk({ "sync_v1.json": "{}", "library.json": "{}", "viewer.js": "var CadenzaViewer;" });
    const seen: number[] = [];
    await forget({ sync: { clear: async () => void seen.push(disk.files.size) } }, disk);
    expect(seen).toEqual([3]);
    expect(disk.files.size).toBe(0);
  });

  it("still empties the phone when the source was never connected or its engine fails", async () => {
    const disk = fakeDisk({ "library.json": "{}" });
    await forget(undefined, disk);
    expect(disk.files.size).toBe(0);
    const again = fakeDisk({ "library.json": "{}" });
    await forget({ sync: { clear: () => Promise.reject(new Error("busy")) } }, again);
    expect(again.files.size).toBe(0);
  });

  it("doesn't throw when the phone's files can't be removed", async () => {
    const disk = fakeDisk();
    disk.clear = () => Promise.reject(new Error("disk"));
    await expect(forget(undefined, disk)).resolves.toBeUndefined();
  });
});
