import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { AttachmentView } from "@cadenza/app-transport/api";
import { fakeDisk } from "../../test/disk";
import { diskKV, forget, keptLibraries } from "./disk";
import { fileHints, KeptFiles, notSaved, safeName } from "./files";
import { KeptThumbs } from "./thumbs";
import { KeptViewer } from "./viewer";

const A = "a".repeat(64);
const B = "b".repeat(64);
const C = "c".repeat(64);
const link = (sha: string) => `https://files.test/${sha}`;

describe("the saved copy on the phone", () => {
  it("keeps custom block pictures, not references typed into the form", () => {
    const picture = { sha256: B, type: "image/png", name: "logo.png", size: 72 };
    const file = {
      sha256: A,
      type: "text/html",
      size: 99,
      name: "brand.html",
      block: { name: "brand", version: 1, data: { ...picture, sha256: C }, pictures: [picture] },
    };
    const hints = fileHints([{ index: 0, template: "weekly", data: { slots: [{ block: "webpage", value: { file } }] } }], "t_9");
    expect(hints[B]).toEqual({ type: "image/png", name: "logo.png", size: 72, of: "t_9" });
    expect(hints[C]).toBeUndefined();
  });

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

  it("a background page finishing last cannot overwrite the ordinary library", async () => {
    const disk = fakeDisk();
    const open = () => keptLibraries(() => disk, ["home"]);
    const early = open();
    await open().save("home", { items: [], machines: [], at: 2 });
    await early.save("home", { items: [], machines: [], at: 1, fallback: true });
    expect((await open().load("home"))?.at).toBe(2);
  });

  it("changing a read mark on a fallback keeps it separate from a newer library", async () => {
    const disk = fakeDisk();
    const kept = keptLibraries(() => disk, ["home"]);
    await kept.save("home", { items: [], machines: [], at: 1, fallback: true });
    const before = await kept.load("home");
    if (!before) throw new Error("No first page");
    await kept.save("home", { items: [], machines: [], at: 2 });
    // As readKept does when its read finishes after a refresh.
    await kept.save("home", { ...before, items: [] });
    expect((await kept.load("home"))?.at).toBe(2);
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
    expect(fetch).toHaveBeenCalledWith("https://cz.test/viewer/viewer.js", expect.objectContaining({ redirect: "manual" }));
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

describe("where the kept viewer comes from", () => {
  const AT = "https://cz.test/viewer";
  const [SCRIPT, CHART] = ["window.CadenzaViewer={}", "window.CadenzaViewerLazy={chart:{}}"];
  /** The web: a text is a script, sent: an address the answer names instead. */
  function web(answers: Record<string, string | { sent: string }>, disk = fakeDisk()) {
    const asked: string[] = [];
    const fetch: typeof globalThis.fetch = async (input, init) => {
      let at = String(input);
      asked.push(at);
      let answer = answers[at];
      // As the phone does by itself unless it is told not to.
      while (typeof answer === "object" && init?.redirect !== "manual") {
        at = answer.sent;
        asked.push(at);
        answer = answers[at];
      }
      if (answer === undefined) throw new Error("offline");
      if (typeof answer === "object") return new Response(null, { status: 302, headers: { location: answer.sent } });
      return new Response(answer, { headers: { "Content-Type": "text/javascript" } });
    };
    return { asked, disk, answers, v: new KeptViewer({ disk, url: `${AT}/viewer.js`, fetch }) };
  }

  it.each(["http://127.0.0.1:9000/x", "http://192.168.1.1/x", "https://other.test/viewer/viewer.js"])("is never %s", async (sent) => {
    const { asked, disk, v } = web({ [`${AT}/viewer.js`]: { sent }, [`${AT}/viewer-chart.js`]: { sent }, [sent]: `${SCRIPT};${CHART}` });
    await v.refresh();
    expect(await v.get()).toBeUndefined();
    expect(await v.part("chart")).toBeUndefined();
    expect(asked).toEqual([`${AT}/viewer.js`, `${AT}/viewer-chart.js`]);
    expect([...disk.files.keys()]).toEqual([]);
  });

  it("may be another path of the server's own", async () => {
    const { v } = web({ [`${AT}/viewer.js`]: { sent: "/v2/viewer.js" }, "https://cz.test/v2/viewer.js": SCRIPT });
    await v.refresh();
    expect(await v.get()).toBe(SCRIPT);
  });

  it("is made sure of once for what an earlier app kept: a wrong script and wrong parts are replaced", async () => {
    const answers = { [`${AT}/viewer.js`]: SCRIPT, [`${AT}/viewer-chart.js`]: CHART };
    const had = { "viewer.js": SCRIPT, "viewer-chart.js": "CadenzaViewerLazy of another address" };
    const { asked, disk, v } = web(answers, fakeDisk(had));
    await v.refresh();
    expect(await v.part("chart")).toBe(CHART);
    expect(asked).toHaveLength(2);
    // From then on a part stays until the script changes.
    const again = web(answers, disk);
    await again.v.refresh();
    expect(await again.v.part("chart")).toBe(CHART);
    expect(again.asked).toEqual([`${AT}/viewer.js`]);
    const wrong = web(answers, fakeDisk({ "viewer.js": "CadenzaViewer of another address" }));
    await wrong.v.refresh();
    expect(await wrong.v.get()).toBe(SCRIPT);
    expect(wrong.disk.files.get("viewer.js")).toBe(SCRIPT);
  });

  it("tries again when the phone could not list the earlier parts", async () => {
    const disk = fakeDisk({ "viewer.js": SCRIPT, "viewer-chart.js": "earlier chart" });
    vi.spyOn(disk, "list").mockRejectedValueOnce(new Error("unavailable"));
    const { v } = web({ [`${AT}/viewer.js`]: SCRIPT, [`${AT}/viewer-chart.js`]: CHART }, disk);
    await v.refresh();
    await v.refresh();
    expect(await v.part("chart")).toBe(CHART);
  });

  it.each(["list", "remove", "write"] as const)(
    "clears the earlier parts the next time when a new script came and %s failed",
    async (what) => {
      const NEW = "window.CadenzaViewer={v:2}";
      const disk = fakeDisk({ "viewer.js": SCRIPT, "viewer-chart.js": "earlier chart", "viewer-own": "1" });
      const { v } = web({ [`${AT}/viewer.js`]: NEW, [`${AT}/viewer-chart.js`]: CHART }, disk);
      const real = disk[what].bind(disk) as (...a: unknown[]) => Promise<never>;
      let failed = false;
      vi.spyOn(disk, what).mockImplementation(async (...a: unknown[]) => {
        // The mark goes; the part is what can't be removed.
        if (failed || a[0] === "viewer-own") return real(...a);
        failed = true;
        throw new Error("unavailable");
      });
      await v.refresh();
      expect(failed).toBe(true);
      // Artifacts open all the same.
      expect(await v.get()).toBe(NEW);
      await v.refresh();
      expect(await v.part("chart")).toBe(CHART);
    },
  );

  it("never keeps a new script's parts beside the earlier script while the new one can't be written", async () => {
    const NEW = "window.CadenzaViewer={v:2}";
    const disk = fakeDisk({ "viewer.js": SCRIPT, "viewer-chart.js": "earlier chart", "viewer-own": "1" });
    const answers = { [`${AT}/viewer.js`]: NEW, [`${AT}/viewer-chart.js`]: CHART, [`${AT}/viewer-diagram.js`]: CHART };
    const { v } = web(answers, disk);
    const real = disk.write.bind(disk);
    let full = true;
    vi.spyOn(disk, "write").mockImplementation(async (name, ...a) => {
      if (full && name === "viewer.js") throw new Error("no room");
      return real(name, ...a);
    });
    await v.refresh();
    await v.refresh();
    // What is open now has the new script with its own parts; the next start without the server has the earlier ones.
    expect([await v.get(), await v.part("chart"), await v.part("diagram")]).toEqual([NEW, CHART, CHART]);
    expect(Object.fromEntries(disk.files)).toEqual({ "viewer.js": SCRIPT, "viewer-chart.js": "earlier chart" });
    full = false;
    await v.refresh();
    expect(Object.fromEntries(disk.files)).toEqual({ "viewer.js": NEW, "viewer-own": "1" });
    expect(await v.part("chart")).toBe(CHART);
    expect(disk.files.get("viewer-chart.js")).toBe(CHART);
  });

  it("keeps the earlier script with its parts while the phone can't take its mark away", async () => {
    const NEW = "window.CadenzaViewer={v:2}";
    const disk = fakeDisk({ "viewer.js": SCRIPT, "viewer-chart.js": "earlier chart", "viewer-own": "1" });
    const { v } = web({ [`${AT}/viewer.js`]: NEW, [`${AT}/viewer-chart.js`]: CHART }, disk);
    vi.spyOn(disk, "remove").mockRejectedValueOnce(new Error("unavailable"));
    await v.refresh();
    expect([await v.get(), await v.part("chart")]).toEqual([SCRIPT, "earlier chart"]);
    await v.refresh();
    expect([await v.get(), await v.part("chart")]).toEqual([NEW, CHART]);
  });

  it("stays as kept while the server is out of reach", async () => {
    const { v } = web({}, fakeDisk({ "viewer.js": SCRIPT, "viewer-chart.js": CHART }));
    await v.refresh();
    expect(await v.get()).toBe(SCRIPT);
    expect(await v.part("chart")).toBe(CHART);
  });
});

describe("the kept viewer's parts", () => {
  const CHART = "window.CadenzaViewerLazy={chart:{}}";
  const js = (text: string, type = "text/javascript") => new Response(text, { status: 200, headers: { "Content-Type": type } });
  function setup(disk = fakeDisk(), parts: Record<string, () => Response> = {}) {
    const fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith("/viewer.js")) return js(`window.CadenzaViewer={v:${disk.files.size}}`);
      const answer = parts[url];
      if (!answer) throw new Error("offline");
      return answer();
    });
    return { disk, fetch, v: new KeptViewer({ disk, url: "https://cz.test/viewer/viewer.js", fetch }) };
  }

  it("keeps a part the first time the viewer needs it, next to the script", async () => {
    const { disk, fetch, v } = setup(fakeDisk(), { "https://cz.test/viewer/viewer-chart.js": () => js(CHART) });
    expect(await v.part("chart")).toBe(CHART);
    expect(await v.part("chart")).toBe(CHART);
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(disk.files.get("viewer-chart.js")).toBe(CHART);
  });

  it("asks the server once for callers asking together, and reads the phone's copy afterwards", async () => {
    const { disk, fetch, v } = setup(fakeDisk(), { "https://cz.test/viewer/viewer-chart.js": () => js(CHART) });
    expect(await Promise.all([v.part("chart"), v.part("chart")])).toEqual([CHART, CHART]);
    expect(fetch).toHaveBeenCalledTimes(1);
    // Nothing is held in memory: what the phone has now is what the next caller gets.
    disk.files.set("viewer-chart.js", `${CHART};2`);
    expect(await v.part("chart")).toBe(`${CHART};2`);
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it("gives the kept part when the server can't be reached", async () => {
    const { fetch, v } = setup(fakeDisk({ "viewer-diagram.js": "window.CadenzaViewerLazy={diagram:{}}" }));
    expect(await v.part("diagram")).toBe("window.CadenzaViewerLazy={diagram:{}}");
    expect(fetch).not.toHaveBeenCalled();
  });

  it("has none for a part never kept while the server is out of reach, and asks again later", async () => {
    const parts: Record<string, () => Response> = {};
    const { fetch, v } = setup(fakeDisk(), parts);
    expect(await v.part("chart")).toBeUndefined();
    parts["https://cz.test/viewer/viewer-chart.js"] = () => js(CHART);
    expect(await v.part("chart")).toBe(CHART);
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it.each([
    ["a page that is not a script", () => js("<html>Sign in to Wi-Fi</html>", "text/html")],
    ["a script that is not a part", () => js("alert(1)")],
  ])("never keeps %s", async (_name, answer) => {
    const { disk, v } = setup(fakeDisk(), { "https://cz.test/viewer/viewer-chart.js": answer });
    expect(await v.part("chart")).toBeUndefined();
    expect(disk.files.has("viewer-chart.js")).toBe(false);
  });

  it("asks for nothing but a plain part name", async () => {
    const { fetch, v } = setup();
    expect(await v.part("../secret")).toBeUndefined();
    expect(await v.part("Chart")).toBeUndefined();
    expect(fetch).not.toHaveBeenCalled();
  });

  it("drops the parts when the server's script changes, so a new script never runs old parts", async () => {
    const { disk, v } = setup(fakeDisk({ "viewer.js": "old CadenzaViewer", "viewer-chart.js": CHART, "library.json": "{}" }));
    expect(await v.part("chart")).toBe(CHART);
    await v.refresh();
    expect([...disk.files.keys()].sort()).toEqual(["library.json", "viewer-own", "viewer.js"]);
    expect(await v.part("chart")).toBeUndefined();
  });
});

describe("the files of an artifact", () => {
  it("reads no files from a chart's rows", () => {
    const row = { name: "app.tar.gz", type: "archive", sha256: "c".repeat(64) };
    const shot = { sha256: "d".repeat(64), type: "image/webp", size: 1, name: "a.webp" };
    const slots = [
      { name: "sizes", block: "chart", value: { data: { values: [row] } } },
      { name: "after", block: "image", value: { file: shot } },
    ];
    expect(Object.keys(fileHints([{ index: 0, template: "data-report", data: { slots } }]))).toEqual([shot.sha256]);
  });

  it("finds each attached file, its preview and the files inside a template's data", () => {
    const attachments: AttachmentView[] = [
      { index: 0, file: { sha256: A, size: 10, type: "image/png", name: "a.png", preview_sha256: B } },
      { index: 1, template: "gallery", data: { blocks: [{ image: { sha256: C, size: 5, type: "text/html", name: "p.html" } }] } },
      { index: 2, template: "note", data: { text: "no files", sha256: "not a file" } },
    ];
    expect(fileHints(attachments)).toEqual({
      [A]: { type: "image/png", size: 10, name: "a.png", preview: B },
      [B]: { type: "image/webp" },
      [C]: { type: "text/html", size: 5, name: "p.html" },
    });
  });
});

describe("kept files", () => {
  function setup(over: { offline?: boolean; limits?: { file: number; download: number; total: number } } = {}) {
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

  it("asks for a link that downloads under the name the artifact gives the file", async () => {
    const { files, url } = setup();
    await files.get(A, { [A]: { type: "application/pdf", size: 4, name: "report.pdf" } });
    expect(url).toHaveBeenCalledWith(A, "report.pdf", undefined);
  });

  it("asks for a new link for a file that didn't come, and offline gives the kept copy or says that there is none", async () => {
    const { files, url, disk, state } = setup();
    expect(await files.get(A, HINTS, true)).toBe(link(A));
    expect(url).toHaveBeenLastCalledWith(A, undefined, undefined, true);
    state.offline = state.fail = true;
    await expect(files.get(A, HINTS, true)).rejects.toMatchObject({ status: 0 });
    state.offline = state.fail = false;
    disk.remote = { [link(A)]: "full" };
    await files.keep(HINTS);
    state.offline = state.fail = true;
    expect(await files.get(A, HINTS, true)).toBe(`data:image/png;base64,${btoa("full")}`);
  });

  it("saves a file whose link got no answer the first time when it is asked to keep them again", async () => {
    const { files, disk, state } = setup();
    disk.remote = { [link(A)]: "full" };
    const hints = { [A]: { type: "image/png", size: 4, name: "shot.png" } };
    state.fail = true;
    await files.keep(hints);
    expect(await files.notKept(hints)).toEqual(["shot.png"]);
    state.fail = false;
    await files.keep(hints);
    expect(await files.notKept(hints)).toEqual([]);
  });

  it("leaves out a file the server refused when it tries the missing ones again, until it has come or is opened anew", async () => {
    const { files, url, disk } = setup();
    disk.remote = { [link(A)]: "full", [link(C)]: "page" };
    // B has no size: that is asked for before it is kept.
    const hints = { [A]: { type: "image/png", size: 4, name: "a.png" }, [B]: { type: "image/png", name: "b.png" } };
    const answer = { a: 0, b: 404 };
    url.mockImplementation(async (sha) => {
      const status = sha === A ? answer.a : answer.b;
      if (sha !== C && status !== 200) throw new ApiError("x", "no", status);
      return link(sha);
    });
    const asked = () => url.mock.calls.splice(0).map(([sha]) => sha);
    await files.keep(hints);
    expect(asked()).toEqual([A, B, B]);
    await files.keep(hints, true);
    expect(asked()).toEqual([A]);
    answer.a = 503;
    await files.keep(hints, true);
    expect(asked()).toEqual([A]);
    // The reader's own try is refused: that counts too.
    answer.a = 403;
    await files.get(A, hints, true).catch(() => undefined);
    asked();
    await files.keep(hints, true);
    expect(asked()).toEqual([]);
    expect(await files.notKept(hints)).toEqual(["a.png", "b.png"]);
    answer.a = 200;
    await files.get(A, hints, true);
    asked();
    await files.keep(hints, true);
    expect(asked()).toEqual([A]);
    expect(await files.notKept(hints)).toEqual(["b.png"]);
    await files.keep(hints);
    expect(asked()).toEqual([B, B]);
  });

  it("asks for every file of somebody else's artifact, to show and to keep, through that artifact", async () => {
    const { files, url, disk } = setup();
    disk.remote = { [link(A)]: "full", [link(B)]: "pre" };
    const file = { sha256: A, type: "image/png", size: 4, name: "shot.png", preview_sha256: B };
    const hints = fileHints([{ index: 0, file }], "t_9");
    await files.get(A, hints);
    await files.keep(hints);
    expect(url.mock.calls.length).toBeGreaterThan(2);
    expect((url.mock.calls as unknown[][]).every((c) => c[2] === "t_9")).toBe(true);
  });

  it("keeps both drawing pictures as plain bytes scoped to their shared artifact", async () => {
    const { files, disk, state } = setup();
    disk.remote = { [link(A)]: "light", [link(B)]: "dark" };
    const file = {
      sha256: C,
      type: "application/vnd.excalidraw+json",
      size: 4,
      name: "map.excalidraw",
      drawing: { svg: A, svg_dark: B, shapes: 1 },
    };
    const hints = fileHints([{ index: 2, file }], "t_9");
    expect(hints[A]?.of).toBe("t_9");
    await files.keep(hints);
    state.offline = true;
    expect(await files.get(A, hints)).toBe(`data:text/plain;base64,${btoa("light")}`);
    expect(await files.get(B, hints)).toBe(`data:text/plain;base64,${btoa("dark")}`);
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

  it("gives an image as a data: link for a page that loads nothing itself, a big one as its preview", async () => {
    const { files, disk, state } = setup({ limits: { file: 10, download: 100, total: 1000 } });
    disk.remote = { [link(A)]: "full", [link(B)]: "pre" };
    const image = { sha256: A, name: "a.png", type: "image/png", size: 4 };
    expect(await files.picture(image)).toBe(`data:image/png;base64,${btoa("full")}`);
    expect(await files.picture({ ...image, sha256: C, size: 11, preview_sha256: B })).toBe(`data:image/webp;base64,${btoa("pre")}`);
    state.offline = true;
    expect(await files.picture(image)).toBe(`data:image/png;base64,${btoa("full")}`);
    expect(await files.picture({ ...image, sha256: "d".repeat(64) })).toBeUndefined();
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
    const { files, disk, state } = setup({ limits: { file: 3, download: 5, total: 100 } });
    disk.remote = { [link(B)]: "pre" };
    await files.keep(HINTS);
    expect(disk.downloads).toEqual([link(B)]);
    state.offline = true;
    expect(await files.get(A, HINTS)).toBe(`data:image/webp;base64,${btoa("pre")}`);
  });

  it("stops looking when two files name each other as their preview", async () => {
    const { files, state } = setup();
    state.offline = true;
    state.fail = true;
    let looks = 0;
    const endless = (preview: string) => ({
      preview,
      get type() {
        if (++looks > 50) throw new Error("still looking");
        return "image/png";
      },
    });
    await expect(files.get(A, { [A]: endless(B), [B]: endless(C), [C]: endless(A) })).rejects.toThrow("Can't reach the server");
  });

  it("fails as before for a file that was never kept", async () => {
    const { files, state } = setup();
    state.fail = true;
    await expect(files.get(A, HINTS)).rejects.toThrow("Can't reach the server");
    await expect(files.get(C)).rejects.toThrow("Can't reach the server");
  });

  it("keeps no video or sound, and nothing while the server is out of reach", async () => {
    const { files, disk, state } = setup();
    await files.keep({ [A]: { type: "video/mp4", size: 1 }, [B]: { type: "audio/mpeg", size: 1 } });
    state.offline = true;
    await files.keep({ [C]: { type: "application/pdf", size: 1 } });
    expect(disk.downloads).toEqual([]);
  });

  it("keeps a PDF or download up to its own limit, and offers it to open from the phone", async () => {
    const { files, disk, state } = setup({ limits: { file: 3, download: 5, total: 100 } });
    disk.remote = { [link(A)]: "%PDF-", [link(C)]: "PK..." };
    const hints = {
      [A]: { type: "application/pdf", size: 5, name: "notes.pdf" },
      [B]: { type: "application/zip", size: 6, name: "big.zip" },
      [C]: { type: "application/zip", size: 4, name: "code.zip" },
    };
    await files.keep(hints);
    expect(disk.downloads).toEqual([link(A), link(C)]);
    state.offline = true;
    expect(await files.get(A, hints)).toBe(`cadenza-kept:${A}`);
    await expect(files.get(B, hints)).resolves.toBe(link(B));
  });

  it("hands a kept file over under its own name and type, and nothing for a file not kept or not of the version", async () => {
    const { files, disk } = setup();
    disk.remote = { [link(A)]: "%PDF-" };
    const pdf = { type: "application/pdf", size: 5, name: "../Q3 notes.pdf" };
    const hints = { [A]: pdf, [B]: { type: "application/zip", size: 6, name: "code.zip" } };
    await files.keep({ [A]: pdf });
    expect(await files.copy(A, hints)).toEqual({ uri: "file:///kept/open/_Q3 notes.pdf", name: "_Q3 notes.pdf", type: "application/pdf" });
    expect(await files.copy(B, hints)).toBeUndefined();
    expect(await files.copy(A, {})).toBeUndefined();
    expect(await files.copy("../library.json", hints)).toBeUndefined();
  });

  it("reads a kept download's text for a preview, unless it is too big to draw", async () => {
    const { files, disk } = setup({ limits: { file: 8, download: 20, total: 100 } });
    disk.remote = { [link(A)]: "a,b\n1,2", [link(B)]: "x".repeat(12) };
    const hints = {
      [A]: { type: "application/octet-stream", size: 7, name: "rows.csv" },
      [B]: { type: "application/octet-stream", size: 12, name: "long.log" },
      [C]: { type: "application/octet-stream", size: 3, name: "gone.txt" },
    };
    await files.keep(hints);
    expect(await files.text(A, hints)).toBe("a,b\n1,2");
    expect(await files.text(B, hints)).toBeUndefined();
    expect(await files.text(C, hints)).toBeUndefined();
    expect(await files.text(A, {})).toBeUndefined();
  });

  it("reads the text of a kept file saved as UTF-16, longer than one step, in either byte order", async () => {
    const text = `tên,số\n${"x".repeat(20_000)}`;
    const units = Array.from({ length: text.length }, (_, i) => text.charCodeAt(i));
    const bytes = (high: boolean) =>
      [0xfeff, ...units].map((u) => (high ? String.fromCharCode(u >> 8, u & 255) : String.fromCharCode(u & 255, u >> 8))).join("");
    const disk = fakeDisk({ [`f-${A}`]: bytes(false), [`f-${B}`]: bytes(true) });
    const files = new KeptFiles({ url: async () => "", size: async () => undefined, disk, offline: () => true });
    const hint = { type: "text/csv", size: 10, name: "a.csv" };
    expect(await files.text(A, { [A]: hint })).toBe(text);
    expect(await files.text(B, { [B]: hint })).toBe(text);
  });

  it("makes a file's name safe to write on the phone, keeping its ending", () => {
    expect(safeName("Q3 notes.pdf")).toBe("Q3 notes.pdf");
    expect(safeName("../../etc/passwd")).toBe("_.._etc_passwd");
    expect(safeName("a\\b:c\n.txt")).toBe("a_b_c_.txt");
    expect(safeName(".hidden")).toBe("hidden");
    expect(safeName(`e\u0301${"a".repeat(119)}`)).toBe("a".repeat(119));
    expect(safeName(`${"x".repeat(200)}.pdf`)).toBe(`${"x".repeat(116)}.pdf`);
    expect(safeName("..")).toBe("file");
    expect(safeName(undefined)).toBe("file");
  });

  it("says which files weren't saved, counting the ones past the first three", () => {
    expect(notSaved([])).toBe("");
    expect(notSaved(["demo.mp4"])).toBe("Not saved for reading offline: demo.mp4.");
    expect(notSaved(["a.mp4", "b.zip", "c.zip", "d.zip", "e.zip"])).toBe("Not saved for reading offline: a.mp4, b.zip, c.zip and 2 more.");
  });

  it("names the files that can't show without the server: not kept, and no preview kept", async () => {
    const { files, disk } = setup({ limits: { file: 3, download: 5, total: 100 } });
    disk.remote = { [link(B)]: "pre", [link(C)]: "%PDF-" };
    await files.keep({
      [A]: { type: "image/png", size: 4, name: "shot.png", preview: B },
      [B]: { type: "image/webp" },
      [C]: { type: "application/pdf", size: 5, name: "notes.pdf" },
    });
    const hints = {
      [A]: { type: "image/png", size: 4, name: "shot.png", preview: B },
      [B]: { type: "image/webp" },
      [C]: { type: "application/pdf", size: 5, name: "notes.pdf" },
      ["d".repeat(64)]: { type: "video/mp4", size: 1, name: "demo.mp4" },
      ["e".repeat(64)]: { type: "application/zip", size: 9, name: "big.zip" },
    };
    expect(await files.notKept(hints)).toEqual(["demo.mp4", "big.zip"]);
  });

  it("drops a preview that turns out too big, and goes on after a file that fails", async () => {
    const { files, disk } = setup({ limits: { file: 3, download: 5, total: 100 } });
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
    const { files, disk, size, sizes } = setup();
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
    const { files, disk, size } = setup();
    disk.remote = { [link(B)]: "x".repeat(2 * 1024 * 1024 + 1) };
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
    const { files, disk } = setup({ limits: { file: 10, download: 10, total: 9 } });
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

describe("kept thumbnails", () => {
  const signed = (sha: string, exp: number) => `https://files.test/files/${sha}?exp=${exp}&sig=x`;
  function setup(over: { offline?: boolean; limits?: { file: number; total: number } } = {}) {
    const disk = fakeDisk();
    const state = { offline: over.offline ?? false };
    const asked: string[] = [];
    const read = async (url: string, max: number) => {
      asked.push(url);
      const text = disk.remote[url] ?? "";
      return text.length > max ? { at: url } : { at: url, base64: btoa(text) };
    };
    const thumbs = new KeptThumbs({ disk, read, offline: () => state.offline, ...(over.limits ? { limits: over.limits } : {}) });
    /** What the library draws, once the phone kept it. */
    const loads = async (url: string) => {
      const drawn = await thumbs.loads(url);
      await new Promise<void>((done) => setImmediate(() => done()));
      return drawn;
    };
    return { disk, state, thumbs, asked, loads };
  }

  it("keeps a thumbnail once, under its file, and gives it back after the link expired", async () => {
    const { disk, thumbs, loads } = setup();
    disk.remote = { [signed(A, 1)]: "webp" };
    expect(await loads(signed(A, 1))).toBe(`data:image/webp;base64,${btoa("webp")}`);
    const write = vi.spyOn(disk, "write");
    await loads(signed(A, 1));
    expect(write).not.toHaveBeenCalled();
    expect(await thumbs.get(signed(A, 2))).toBe(`data:image/webp;base64,${btoa("webp")}`);
    expect(await thumbs.get(signed(B, 1))).toBeUndefined();
  });

  it("finds the file in an S3 link's path too, and keeps nothing for a link that names none", async () => {
    const { disk, loads } = setup();
    disk.remote = { [`https://bucket.s3.test/blobs/aa/${A}?X-Amz-Signature=x`]: "webp" };
    await loads(`https://bucket.s3.test/blobs/aa/${A}?X-Amz-Signature=x`);
    await loads("https://files.test/thumb.png");
    await loads("not a link");
    expect([...disk.files.keys()]).toEqual([`t-${A}`]);
  });

  it("keeps nothing while the source is out of reach, and draws a big picture from where it is", async () => {
    const { disk, state, loads } = setup({ offline: true, limits: { file: 3, total: 100 } });
    disk.remote = { [signed(A, 1)]: "webp", [signed(B, 1)]: "abc" };
    await loads(signed(B, 1));
    expect(disk.files.size).toBe(0);
    state.offline = false;
    expect(await loads(signed(A, 1))).toBe(signed(A, 1));
    expect(disk.files.size).toBe(0);
    await loads(signed(B, 1));
    expect([...disk.files.keys()]).toEqual([`t-${B}`]);
  });

  it("makes room by dropping the thumbnails kept longest ago, never the artifacts' files", async () => {
    const { disk, loads } = setup({ limits: { file: 10, total: 8 } });
    await disk.write(`f-${C}`, "x".repeat(50));
    disk.remote = { [signed(A, 1)]: "aaaa", [signed(B, 1)]: "bbbb", [signed(C, 1)]: "cccc" };
    for (const sha of [A, B, C]) await loads(signed(sha, 1));
    expect([...disk.files.keys()]).toEqual([`f-${C}`, `t-${B}`, `t-${C}`]);
  });
});

describe("forgetting a source", () => {
  it("drops the engine's saved copy first, then everything kept on the phone", async () => {
    const disk = fakeDisk({
      "sync_v1.json": "{}",
      "library.json": "{}",
      "viewer.js": "var CadenzaViewer;",
      "viewer-chart.js": "var CadenzaViewerLazy;",
      [`t-${A}`]: "thumb",
      [`f-${B}`]: "%PDF-",
    });
    const seen: number[] = [];
    await forget({ sync: { clear: async () => void seen.push(disk.files.size) } }, disk);
    expect(seen).toEqual([6]);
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
