// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { hostPosts } from "./hostPosts";
import { buildHostHtml } from "./hostHtml";

interface File {
  sha256: string;
  name: string;
  type: string;
}
interface Media {
  mount: HTMLElement;
  onOpen: (on: boolean) => void;
  back: (close: () => void) => () => void;
  save: (f: File) => Promise<unknown>;
  send: (f: File) => Promise<unknown>;
  comment?: (spot: object) => Promise<unknown>;
}
type Sent = Record<string, unknown> & { type: string };
interface Bridge {
  look: (theme: string, css: string) => void;
  render: (posts: object[], at?: object, comments?: boolean) => void;
  resolved: (id: number, answer: string | null) => void;
  commented: () => void;
  leaveFullScreen: () => void;
}

const SHA = "a".repeat(64);
const file: File = { sha256: SHA, name: "a.png", type: "image/png" };
const post = { id: "p1", attachments: [{ index: 3, file }] };

let sent: Sent[];
let media: Media[];
let openFiles: ReturnType<typeof vi.fn>;

/** Runs the host page's bridge in this DOM with a viewer that remembers what it is given. */
function boot(viewer: object = {}): Bridge {
  const html = buildHostHtml({ serverUrl: "https://cz.example.com", theme: "light", key: "k", nonce: "n1" });
  const script = [...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].at(-1)?.[1] ?? "";
  document.body.innerHTML = '<div id="posts"></div>';
  const w = window as unknown as Record<string, unknown>;
  w.ReactNativeWebView = { postMessage: (m: string) => sent.push(JSON.parse(m) as Sent) };
  w.CadenzaViewer = {
    renderPost: (_box: unknown, _attachments: unknown, opts: { media: Media }) => {
      media.push(opts.media);
      return { destroy: () => undefined, openFiles };
    },
    setLazyLoaders: () => undefined,
    ...viewer,
  };
  new Function(script)();
  return w.__cz as Bridge;
}
const of = (type: string) => sent.filter((m) => m.type === type);
/** What the viewer does when a picture opens. */
const opened = (m: Media, close = vi.fn()) => {
  const over = document.createElement("div");
  over.className = "cz-over";
  m.mount.append(over);
  const done = m.back(close);
  m.onOpen(true);
  return () => {
    over.remove();
    m.onOpen(false);
    done();
  };
};

beforeEach(() => {
  sent = [];
  media = [];
  openFiles = vi.fn();
});

describe("a picture that is opened on the phone", () => {
  it("fills the screen while it is open", () => {
    boot().render([post]);
    const root = document.getElementById("posts")!;
    const leave = opened(media[0]!);
    expect(of("fullscreen").map((m) => m.on)).toEqual([true]);
    expect(root.classList.contains("cz-host-full")).toBe(true);
    leave();
    expect(of("fullscreen").map((m) => m.on)).toEqual([true, false]);
    expect(root.classList.contains("cz-host-full")).toBe(false);
  });

  it("closes with the phone's Back, once", () => {
    const cz = boot();
    cz.render([post]);
    const close = vi.fn();
    const leave = opened(media[0]!, close);
    cz.leaveFullScreen();
    expect(close).toHaveBeenCalledTimes(1);
    leave();
    cz.leaveFullScreen();
    expect(close).toHaveBeenCalledTimes(1);
  });

  it("has the app save the file and hand it on, and hears how that went", async () => {
    const cz = boot();
    cz.render([post]);
    const saved = media[0]!.save(file);
    const failed = media[0]!.send(file);
    const [save, send] = [of("saveFile")[0]!, of("sendFile")[0]!];
    expect([save.sha256, send.sha256, save.k]).toEqual([SHA, SHA, "k"]);
    cz.resolved(save.id as number, "left");
    cz.resolved(send.id as number, null);
    await expect(saved).resolves.toBe("left");
    await expect(failed).rejects.toThrow("file unavailable");
  });

  it("asks the app for the words of a comment, only where somebody reads them", async () => {
    const cz = boot();
    cz.render([post]);
    expect(media[0]!.comment).toBeUndefined();
    cz.render([post], {}, true);
    const spot = { attachment: 3, x: 0.5, y: 0.5 };
    let over = false;
    const done = media[1]!.comment!(spot).then(() => (over = true));
    expect(of("spot")).toEqual([{ type: "spot", postId: "p1", spot, k: "k" }]);
    await Promise.resolve();
    expect(over).toBe(false);
    cz.commented();
    await done;
    // Nothing waits: a comment made from the page itself.
    cz.commented();
  });
});

describe("a picture in the text of a canvas", () => {
  const text = (html: string) => ({ ...post, summary_html: html });
  const img = `<img src="cadenza-file:${SHA}" alt="The header">`;

  it("opens like the others, except inside a link", () => {
    const opensPicture = vi.fn();
    boot({ opensPicture }).render([text(`<p>${img}</p><p><a href="https://example.com">${img}</a></p>`)]);
    expect(opensPicture).toHaveBeenCalledTimes(1);
    const [el, name, open] = opensPicture.mock.calls[0] as [HTMLElement, string, () => void];
    expect(name).toBe("The header");
    open();
    expect(openFiles).toHaveBeenCalledWith([{ file, el, caption: "The header", attachment: 3 }], 0);
  });

  it("is itself when it is named like a drawing, whatever stands beside it", () => {
    const named = { ...file, name: "map.excalidraw" };
    const beside = { ...file, name: `drawing-${SHA}.png`, sha256: "e".repeat(64) };
    boot().render([{ ...text(img), attachments: [named, beside].map((f, index) => ({ index, file: f })) }]);
    expect(document.querySelector("img[data-file]")?.getAttribute("data-file")).toBe(SHA);
  });

  it("is drawn as before by a viewer from an older server", () => {
    boot().render([text(img)]);
    expect(document.querySelector("img[data-file]")).not.toBeNull();
  });
});

it("puts pictures a filled note names into its text, and not below it again", async () => {
  const scene = { sha256: "b".repeat(64), name: "map.excalidraw", type: "application/octet-stream" };
  const photo = { ...file, name: "photo one.webp", type: "image/webp", width: 40, height: 20 };
  const left = { ...file, sha256: "c".repeat(64), name: "left.webp" };
  const html =
    '<p>The station.</p><img src="map.excalidraw" alt="Map"><img src="photo%20one.webp" alt="Photo"><img src="https://a.test/b.png" alt="Far">';
  const note = { index: 0, template: "note", data: { slots: [{ value: { html } }] } };
  const opensPicture = vi.fn();
  const renderPost = vi.fn((box: HTMLElement) => {
    box.innerHTML = `<div data-template="note">${html}</div>`;
    return { destroy: () => undefined, openFiles };
  });
  const cz = boot({ opensPicture, renderPost });
  cz.render([{ id: "p1", attachments: [note, ...[scene, photo, left].map((f, i) => ({ index: i + 1, file: f }))] }]);
  const below = (renderPost.mock.calls as unknown as [unknown, { index: number }[]][])[0]![1];
  // The phone can't draw a scene: its file stays below, without a broken picture in the text.
  expect(below.map((a) => a.index)).toEqual([0, 1, 3]);
  const shown = () => [...document.querySelectorAll("img")].map((img) => [img.alt, img.getAttribute("src")]);
  expect(shown()).toEqual([
    ["Photo", null],
    ["Far", "https://a.test/b.png"],
  ]);
  cz.resolved(of("resolve")[0]!.id as number, "https://files.test/p");
  await vi.waitFor(() => expect(shown()[0]).toEqual(["Photo", "https://files.test/p"]));
  (opensPicture.mock.calls[0]![2] as () => void)();
  expect(openFiles.mock.calls[0]![0]).toMatchObject([{ file: photo, caption: "Photo", attachment: 2 }]);
});

const picture = { index: 1, file: { ...file, size: 20 } };
const source = {
  index: 2,
  file: {
    name: "map.excalidraw",
    sha256: "b".repeat(64),
    type: "application/vnd.excalidraw+json",
    size: 10,
    drawing: { svg: "c".repeat(64), svg_dark: "d".repeat(64), shapes: 1, png: SHA },
  },
};
const map = {
  id: "post",
  title: "Map",
  summary_html: "<p>Checkout</p>",
  made_by: { kind: "agent", agent: "codex" },
  attachments: [picture, source],
};

it("uses the drawing viewer for zoom and pins and releases its blob with the post", () => {
  const renderPost = vi.fn();
  const close = vi.fn();
  const resolveFile = vi.fn();
  const drawing = vi.fn(() => ({ attachments: [picture], close, resolveFile }));
  const bridge = boot({ renderPost, drawing });
  const posts = hostPosts(map, "drawing", true);
  bridge.render(posts, {}, true);
  expect(drawing).toHaveBeenCalledWith(posts[0], false, expect.any(Function));
  const [, attachments, opts] = renderPost.mock.calls[0]!;
  expect(attachments).toEqual([picture]);
  expect(document.body.textContent).toContain("Edit on the web");
  expect(opts.resolveFile).toBe(resolveFile);
  void opts.media.comment({ attachment: 1, x: 0.35, y: 0.8 });
  expect(of("spot")[0]).toMatchObject({ postId: "post", spot: { attachment: 1, x: 0.35, y: 0.8 } });
  bridge.render([]);
  expect(close).toHaveBeenCalledOnce();
});

it("keeps the PNG with an older viewer and omits editing for readers", () => {
  const renderPost = vi.fn();
  boot({ renderPost }).render(hostPosts(map, "drawing", false));
  expect(renderPost.mock.calls[0]![1]).toEqual([picture]);
  expect(document.body.textContent).not.toContain("Edit on the web");
});

it("shows who changed a drawing without pictures above its words, not on a copy or an upload", () => {
  const bridge = boot();
  const bare = { ...map, attachments: [{ ...source, file: { ...source.file, drawing: undefined } }] };
  bridge.render(hostPosts(bare, "drawing", true));
  expect(document.body.textContent).toContain("Changed by Codex. Open it on the web to see it.");
  expect(document.body.textContent).toContain("Checkout");
  bridge.render(hostPosts(bare, "drawing"));
  expect(document.body.textContent).not.toContain("Codex");
  expect(document.body.textContent).toContain("Open it on the web");
  bridge.render(hostPosts(bare, "upload"));
  expect(document.body.textContent).not.toContain("Open it on the web");
});

it("shows the words given beside a drawing above it, and not those of a copy", () => {
  const said = { ...map, summary: "How a **parcel** travels.", summary_html: "<p>How a <strong>parcel</strong> travels.</p>" };
  const bridge = boot({ renderPost: vi.fn(), drawing: vi.fn(() => ({ attachments: [picture], close: vi.fn(), resolveFile: vi.fn() })) });
  const shown = () => document.querySelector(".cz-host-summary")?.textContent;
  for (const attachments of [[picture, source], [source]]) {
    bridge.render(hostPosts({ ...said, attachments }, "drawing", true));
    expect(shown()).toBe("How a parcel travels.");
    expect(document.body.textContent).not.toContain("**");
  }
  bridge.render(hostPosts({ ...said, summary: "" }, "drawing"));
  expect(shown()).toBeUndefined();
});

it("shows a drawing's plain words literally without rendered Markdown", () => {
  boot().render(hostPosts({ ...map, attachments: [source], summary: "<b>Hà Nội</b>", summary_html: undefined }, "drawing", true));
  expect(document.body.textContent).toContain("<b>Hà Nội</b>");
});

it.each(["png", "webp"])("keeps an edited drawing in the note between the paragraphs (%s)", (extension) => {
  const renderPost = vi.fn();
  const inline = { ...picture, file: { ...picture.file, name: `drawing-${source.file.sha256}.${extension}` } };
  boot({ renderPost }).render([
    {
      ...map,
      attachments: [source, inline],
      summary_html: `<p>First</p><img src="cadenza-file:${source.file.sha256}" alt="Map"><p>Last</p>`,
    },
  ]);
  expect(document.querySelector("p + img + p")?.textContent).toBe("Last");
  expect(renderPost.mock.calls[0]?.[1]).toEqual([]);
});

it("changes the drawing picture in place with the phone theme", () => {
  const drawing = vi.fn(() => ({ attachments: [picture], close: vi.fn(), resolveFile: vi.fn() }));
  const bridge = boot({ drawing });
  document.head.innerHTML = '<style id="look"></style>';
  document.documentElement.dataset.theme = "light";
  const posts = hostPosts(map, "drawing", true);
  bridge.render(posts);
  const section = document.getElementById("posts")!.firstChild;
  bridge.look("dark", "");
  expect(drawing).toHaveBeenLastCalledWith(posts[0], true, expect.any(Function));
  expect(document.getElementById("posts")!.firstChild).toBe(section);
  bridge.render([]);
  bridge.look("light", "");
  expect(drawing).toHaveBeenCalledTimes(2);
});

it("shows static blocks in an imported file but not in its original", () => {
  const renderPost = vi.fn(() => ({ destroy: () => undefined }));
  const bridge = boot({ renderPost });
  bridge.render(hostPosts(map, "post", true, true));
  expect(renderPost).toHaveBeenCalledWith(expect.anything(), expect.anything(), expect.objectContaining({ staticBlocks: true }));
  bridge.render(hostPosts(map, "post", true));
  expect(renderPost).toHaveBeenLastCalledWith(expect.anything(), expect.anything(), expect.objectContaining({ staticBlocks: false }));
});
