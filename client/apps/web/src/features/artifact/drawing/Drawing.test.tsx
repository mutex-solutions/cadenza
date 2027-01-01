// Start at a real artifact so access, feature negotiation and edits are exercised together.
import { fireEvent, screen, waitFor, act } from "@testing-library/react";
import { it, expect, vi, beforeEach, afterEach } from "vitest";
import { loadDrawing } from "./loadDrawing.ts";
import { ApiError } from "@cadenza/app-transport";
import { openArtifact, ownView, threadView } from "../test/setup.tsx";

beforeEach(() => localStorage.clear());
vi.mock("./loadDrawing.ts", () => ({
  loadDrawing: vi.fn(async () => ({
    Canvas: ({ change, link }: { change: (s: unknown) => void; link: (url: string) => void }) => (
      <>
        <button onClick={() => change({ elements: [{ type: "text", text: "Huế" }], files: {} })}>Draw</button>
        <button
          onClick={() =>
            change({
              elements: [
                { type: "text", text: "Huế" },
                { type: "text", text: "Hội An" },
              ],
              files: {},
            })
          }
        >
          Draw more
        </button>
        <button onClick={() => link("https://example.org")}>Link</button>
      </>
    ),
    convert: async () => ({ elements: [], files: {} }),
    pictures: async () => ({ png: async () => new Blob(), light: "<svg/>", dark: "<svg/>", upload: async () => ({ box: [0, 0, 12, 12] }) }),
  })),
}));
vi.mock("./scene.ts", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./scene.ts")>()),
  readScene: async () => ({ elements: [], files: {} }),
}));
const file = { name: "map.excalidraw", type: "application/octet-stream", size: 10, sha256: "j", drawing: { shapes: 1, svg: "s" } };
function open(status = 200, agent?: string) {
  const view = ownView("upload", { kind: "drawing" });
  view.posts.at(-1)!.attachments = [{ index: 0, file }];
  if (agent) view.posts.at(-1)!.made_by = { kind: "agent", agent };
  const app = openArtifact(view, {
    "POST /api/v1/artifacts/t1/drawing": () => ({
      status,
      body: status === 200 ? { artifact_id: "t1", version: 2 } : { error: { kind: "conflict", reason: "stale", message: "changed" } },
    }),
    "GET /api/v1/me": () => ({ body: { owner_id: "u" } }),
    "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
  });
  app.services.upload = async () => [file];
  return app;
}
async function edit(status = 200, agent?: string) {
  const app = open(status, agent);
  await screen.findByRole("heading", { level: 1 });
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  await screen.findByRole("button", { name: "Draw" });
  return app;
}
it("tells the server this reader can show drawings", async () => {
  const { f } = open();
  await screen.findByRole("heading", { level: 1 });
  expect(f.of("GET", "/api/v1/threads/t1")[0]?.headers["Cadenza-App-Shows"]).toContain("drawings");
});
it("opens Edit without making a version until something changes", async () => {
  const { f } = await edit();
  expect(await screen.findByText(/Saved · version/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(0);
});

it("shows unsaved changes and saves once on Ctrl+S", async () => {
  const { f } = await edit();
  fireEvent.click(screen.getByText("Draw"));
  expect(screen.getByText("Not saved yet")).toBeTruthy();
  expect(fireEvent.keyDown(window, { key: "s", ctrlKey: true, isComposing: true })).toBe(true);
  fireEvent.keyDown(window, { key: "s", ctrlKey: true });
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1));
  await screen.findByText("Saved · version 2");
});
it("asks before opening a shape link", async () => {
  await edit();
  fireEvent.click(screen.getByText("Link"));
  expect(screen.getByText("Open this link?")).toBeTruthy();
  const cancel = screen.getByRole("button", { name: "Cancel" });
  const open = screen.getByRole("link", { name: "Open" });
  expect(cancel.classList.contains("cz-btn")).toBe(true);
  expect(cancel.nextElementSibling).toBe(open);
  expect(open.matches(".cz-btn.primary")).toBe(true);
  fireEvent.click(cancel);
  expect(screen.queryByText("Open this link?")).toBeNull();
});
it("offers three choices after another save", async () => {
  await edit(409);
  fireEvent.click(screen.getByText("Draw"));
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText(/Keep mine as version/);
  for (const name of ["Back", "Done"]) expect.soft(screen.getByRole("button", { name }).hasAttribute("disabled")).toBe(true);
  expect.soft(screen.getByText(/^Use /).textContent).toBe("Use version 1");
  expect.soft(screen.getByText(/^Look at /).textContent).toBe("Look at version 1");
  expect.soft(screen.getByText(/Keep mine as version/).classList.contains("primary")).toBe(true);
  expect.soft(screen.getByText(/^Use /).classList.contains("cz-btn")).toBe(true);
  const look = vi.spyOn(window, "open").mockReturnValue(null);
  try {
    fireEvent.click(screen.getByText(/^Look at /));
    expect(look).toHaveBeenCalledWith("/a/t1?post=p_1", "_blank", "noopener");
  } finally {
    look.mockRestore();
  }
});
it("offers a download on loss of edit access", async () => {
  await edit(403);
  fireEvent.click(screen.getByText("Draw"));
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText("Download your drawing", { selector: ".draw-page button" });
  expect(screen.queryByText("Draw")).toBeNull();
});

it("offers Edit as drawing for a plain upload", async () => {
  const view = ownView("upload");
  view.posts.at(-1)!.attachments = [{ index: 0, file: { ...file, drawing: undefined } }];
  openArtifact(view, { "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }) });
  await screen.findByRole("heading", { level: 1 });
  expect.soft(screen.getByText("Edit as drawing").classList.contains("cz-btn")).toBe(true);
});
it("saves once from an explicit Save when the browser says offline and the local server answers", async () => {
  const { f } = await edit();
  const online = vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  try {
    fireEvent.click(screen.getByText("Draw"));
    fireEvent.click(screen.getByText("Save"));
    await screen.findByText("Saved · version 2");
    expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1);
    fireEvent.click(screen.getByText("Draw more"));
    await act(async () => void fireEvent.click(screen.getByText("Done")));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(2));
  } finally {
    online.mockRestore();
  }
});
it("keeps changes and saves again once back online when the server does not answer", async () => {
  const { services, f } = await edit();
  let down = true;
  const call = services.client.call;
  services.client.call = ((name: "drawing-save", ...args: never[]) => {
    if (name === "drawing-save" && down) return Promise.reject(new ApiError("offline", "offline", 0));
    return (call as (...all: unknown[]) => unknown)(name, ...args);
  }) as typeof call;
  const online = vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  try {
    fireEvent.click(screen.getByText("Draw"));
    fireEvent.click(screen.getByText("Save"));
    await screen.findByText(/Offline · kept/);
    expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(0);
    down = false;
    online.mockReturnValue(true);
    fireEvent(window, new Event("online"));
    await screen.findByText("Saved · version 2");
  } finally {
    online.mockRestore();
  }
});
it("saves by itself on a local server when the browser says offline", async () => {
  const { f } = await edit();
  const online = vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  vi.useFakeTimers();
  try {
    fireEvent.click(screen.getByText("Draw"));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300000);
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1);
  } finally {
    vi.useRealTimers();
    online.mockRestore();
  }
});
it("does not ask a public server by itself while the browser says offline", async () => {
  const { services, f } = await edit();
  (services.client as { baseUrl: string }).baseUrl = "https://cadenza.example.com";
  const online = vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  vi.useFakeTimers();
  try {
    fireEvent.click(screen.getByText("Draw"));
    await act(async () => vi.advanceTimersByTimeAsync(300000));
    expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(0);
  } finally {
    vi.useRealTimers();
    online.mockRestore();
  }
});
it("recovers a device copy with Save and Discard", async () => {
  const { words } = await import("../../../app/unsentStore.ts");
  words.keep(
    "home",
    "drawing",
    "t1",
    JSON.stringify({ version: 1, id: "t1", title: "Plan", retry: "old-retry", scene: { elements: [], files: {} } }),
  );
  await edit();
  expect(screen.getByText("You have changes that aren't saved.")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Discard" }));
  expect(words.read("home", "drawing", "t1")).toBeNull();
});

it("opens a copy of an agent flowchart and comments only after the first save", async () => {
  const view = threadView("t1");
  const post = view.posts[0]!;
  post.attachments = [
    {
      index: 0,
      template: "plan",
      data: { template: "plan", slots: [{ name: "flow", label: "Flow", block: "diagram", value: { mermaid: "flowchart LR\nA-->B" } }] },
    },
  ];
  const { services, f } = openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
    "POST /api/v1/artifacts/drawings": () => ({ body: { artifact_id: "new1", version: 1 } }),
    "POST /api/v1/replies": () => ({ body: {} }),
  });
  services.upload = async () => [file];
  await screen.findByRole("heading", { level: 1 });
  expect.soft(screen.getByText("Edit as drawing").classList.contains("cz-btn")).toBe(true);
  fireEvent.click(screen.getByText("Edit as drawing"));
  await screen.findByText("Draw");
  expect(f.of("POST", "/api/v1/replies")).toHaveLength(0);
  fireEvent.click(screen.getByText("Save"));
  await waitFor(() => expect(f.of("POST", "/api/v1/replies")).toHaveLength(1));
  expect(f.of("POST", "/api/v1/replies")[0]?.body).toMatchObject({ post_id: post.id, kind: "note", artifacts: ["new1"] });
});
it("shows an agent version without a stored picture as a pinnable picture", async () => {
  const view = ownView("upload", { kind: "drawing" });
  view.posts[0]!.attachments = [{ index: 0, file: { ...file, drawing: { shapes: 1 } } }];
  openArtifact(view);
  await screen.findByRole("heading", { level: 1 });
  expect(document.querySelector(".cz-pick-area img")).toBeTruthy();
});
it("opens a second tab only after asking to edit here", async () => {
  const request = vi.fn(async (_name: string, opts: { steal?: boolean }, enter: (lock: unknown) => void) => enter(opts.steal ? {} : null));
  Object.defineProperty(navigator, "locks", { configurable: true, value: { request } });
  try {
    open();
    await screen.findByRole("heading", { level: 1 });
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
    fireEvent.click(await screen.findByText("Edit here instead"));
    await screen.findByText("Draw");
    expect(request).toHaveBeenCalledTimes(2);
  } finally {
    Reflect.deleteProperty(navigator, "locks");
  }
});

it("leaves no Edit row once an inline drawing is known to be read-only", async () => {
  const view = ownView("canvas");
  const post = view.posts[0]!;
  post.summary_html = '<p><img src="cadenza-file:j" alt="Map"></p>';
  post.attachments = [{ index: 0, file: { ...file, drawing: undefined } }];
  let release!: () => void;
  const ready = new Promise<void>((done) => (release = done));
  const owner = { id: "o_1", name: "Sam", handle: "sam", server: "" };
  openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["share", "drawings"] } }),
    "GET /api/v1/artifacts/t1/sharing": async () => {
      await ready;
      return { body: { role: "view", owner, people: [], links: [], copies: [] } };
    },
  });
  await screen.findByAltText("Map");
  expect.soft(document.querySelector(".post-summary .draw-inline")).not.toBeNull();
  release();
  await screen.findByRole("button", { name: /^Sam's · you can view/ });
  expect(document.querySelector(".post-summary .draw-inline")).toBeNull();
});

it("edits an inline drawing as a new note version without replacing the words", async () => {
  const view = ownView("canvas");
  const post = view.posts[0]!;
  const plain = { ...file, drawing: undefined };
  post.summary = "Around ![Map](map.excalidraw) here";
  post.summary_html = '<p>Around <img src="cadenza-file:j" alt="Map"> here</p>';
  const old = { ...plain, name: "drawing-j.webp", type: "image/webp", sha256: "old" };
  post.attachments = [
    { index: 0, file: plain },
    { index: 1, file: old },
  ];
  const { services, f } = openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
    "GET /api/v1/artifacts/t1/note": () => ({ body: { body: post.summary, files: [plain, old], version: 1 } }),
    "POST /api/v1/artifacts/t1/note": () => ({ body: { artifact_id: "t1", version: 2 } }),
  });
  services.upload = async (files) => files.map((f) => ({ ...plain, name: f.name, sha256: f.name.endsWith(".png") ? "pic" : "new" }));
  await screen.findByRole("heading", { level: 1 });
  const editMap = await screen.findByRole("button", { name: "Edit drawing: Map" });
  expect.soft(document.querySelector(".post-body img")).toBeNull();
  fireEvent.click(editMap);
  fireEvent.click(await screen.findByText("Draw"));
  fireEvent.click(screen.getByText("Save"));
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/note")).toHaveLength(1));
  expect(f.of("POST", "/api/v1/artifacts/t1/note")[0]?.body).toMatchObject({
    base_version: 1,
    body: post.summary,
    files: [
      { name: "map.excalidraw", sha256: "new" },
      { name: "drawing-new.png", sha256: "pic" },
    ],
  });
});
it("makes a drawing available as a portable file", async () => {
  open();
  await screen.findByRole("heading", { level: 1 });
  expect.soft((await screen.findByRole("button", { name: "Edit" })).closest("header")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  expect(screen.queryByRole("menuitem", { name: "Download" })).toBeTruthy();
});

/** The editor's next ask for the tools gets this. The artifact's own picture asks too, without a signal, before or after it. */
function nextForTheEditor(answer: typeof loadDrawing) {
  const tools = vi.mocked(loadDrawing);
  const usual = tools.getMockImplementation()!;
  tools.mockImplementation((signal) => {
    if (!signal) return usual();
    tools.mockImplementation(usual);
    return answer(signal);
  });
}

it("stops waiting for the tools when the drawing is closed", async () => {
  const waiting = vi.fn(() => new Promise<never>(() => {}));
  nextForTheEditor(waiting);
  open();
  await screen.findByRole("heading", { level: 1 });
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  await waitFor(() => expect(waiting).toHaveBeenCalled());
  fireEvent.click(screen.getByRole("button", { name: "Back" }));
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull());
  expect(waiting).toHaveBeenCalledWith(expect.objectContaining({ aborted: true }));
});

it("says the tools are loading and offers a retry on failure", async () => {
  const request = vi.fn(async (_name: string, _opts: unknown, enter: (held: object) => void) => enter({}));
  Object.defineProperty(navigator, "locks", { configurable: true, value: { request } });
  try {
    let refuse: ((error: Error) => void) | undefined;
    nextForTheEditor(
      () =>
        new Promise((_, reject) => {
          refuse = reject;
        }),
    );
    open();
    await screen.findByRole("heading", { level: 1 });
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
    await screen.findByRole("dialog", { name: "Drawing" });
    expect(screen.queryByText("Getting the drawing tools…")).toBeTruthy();
    expect(screen.queryByText("Only the first time on this device.")).toBeTruthy();
    // The window shows before it asks for the tools.
    await waitFor(() => expect(refuse).toBeDefined());
    await act(async () => refuse?.(Error()));
    fireEvent.click(await screen.findByText("Try again"));
    await screen.findByText("Draw");
    expect(request).toHaveBeenCalledTimes(1);
  } finally {
    Reflect.deleteProperty(navigator, "locks");
  }
});
it("lets Done keep an offline change for the next opening", async () => {
  const { services } = await edit();
  const call = services.client.call;
  services.client.call = ((name: "drawing-save", ...args: never[]) => {
    if (name === "drawing-save") return Promise.reject(new ApiError("offline", "offline", 0));
    return (call as (...all: unknown[]) => unknown)(name, ...args);
  }) as typeof call;
  const online = vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  try {
    fireEvent.click(screen.getByText("Draw"));
    await act(async () => {
      fireEvent.click(screen.getByText("Done"));
    });
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull());
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
    await screen.findByText("Discard");
  } finally {
    online.mockRestore();
  }
});
it("saves a quiet drawing and keeps the next stroke outside the pending save", async () => {
  const { services, f } = await edit();
  const put = services.upload;
  let release!: () => void;
  services.upload = async (...args) => {
    await new Promise<void>((done) => (release = done));
    return put(...args);
  };
  vi.useFakeTimers();
  try {
    fireEvent.click(screen.getByText("Draw"));
    await act(async () => vi.advanceTimersByTimeAsync(300000));
    expect(screen.getByText("Saving…")).toBeTruthy();
    fireEvent.click(screen.getByText("Draw"));
    await act(async () => {
      release();
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(screen.getByText("Not saved yet")).toBeTruthy();
    expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1);
  } finally {
    vi.useRealTimers();
  }
});

it("shows the drawing's version and puts a personal drawing under Yours", async () => {
  open();
  await screen.findByRole("heading", { level: 1 });
  expect(document.querySelector(".cz-tempo")?.textContent).toContain("Drawing · version 1");
  await waitFor(() => expect(screen.getByRole("navigation", { name: "Where this is" }).textContent).toContain("Yours"));
});

it("opens on a plain HTTP origin without randomUUID", async () => {
  const random = crypto.randomUUID;
  Object.defineProperty(crypto, "randomUUID", { value: undefined, configurable: true });
  try {
    await edit();
    fireEvent.click(screen.getByText("Draw"));
    expect(screen.getByText("Not saved yet")).toBeTruthy();
  } finally {
    Object.defineProperty(crypto, "randomUUID", { value: random, configurable: true });
  }
});

it("tries to save on browser Back, even without an app navigation", async () => {
  const { f } = await edit();
  fireEvent.click(screen.getByText("Draw"));
  await act(async () => {
    window.dispatchEvent(new PopStateEvent("popstate"));
  });
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1);
});
it("keeps a stroke before a tab goes into the background", async () => {
  const { words } = await import("../../../app/unsentStore.ts");
  await edit();
  fireEvent.click(screen.getByText("Draw"));
  fireEvent(window, new Event("blur"));
  expect(words.read("home", "drawing", "t1")).toContain("Huế");
});
it("saves before opening Share", async () => {
  const { f } = await edit();
  fireEvent.click(screen.getByText("Draw"));
  fireEvent.click(screen.getByRole("button", { name: "Share" }));
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1));
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull());
});
it("never offers editing to a reader", async () => {
  const view = ownView("upload", { kind: "drawing" });
  view.posts[0]!.attachments = [{ index: 0, file }];
  openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["share", "drawings"] } }),
    "GET /api/v1/artifacts/t1/sharing": () => ({
      body: { role: "view", owner: { name: "Lan", id: "o", server: "", handle: "lan" }, people: [], links: [], copies: [] },
    }),
  });
  await screen.findByText(/Lan/);
  expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
});

afterEach(() => vi.unstubAllGlobals());
it("keeps an agent's pictures when edit rights arrive after the post", async () => {
  vi.stubGlobal("IntersectionObserver", undefined);
  const view = ownView("upload", { kind: "drawing" });
  view.posts[0]!.attachments = [{ index: 0, file: { ...file, drawing: { shapes: 1 } } }];
  let allow!: () => void;
  const permission = new Promise<void>((done) => (allow = done));
  const { f } = openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["share", "drawings"] } }),
    "GET /api/v1/artifacts/t1/sharing": async () => {
      await permission;
      return { body: { role: "edit", owner: { name: "Lan", id: "o", server: "", handle: "lan" }, people: [], links: [], copies: [] } };
    },
    "POST /api/v1/artifacts/t1/drawing/pictures": () => ({ body: {} }),
  });
  await screen.findByRole("heading", { level: 1 });
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing/pictures")).toHaveLength(0);
  allow();
  await screen.findByRole("button", { name: "Edit" });
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/drawing/pictures")).toHaveLength(1));
});
it("says a drawing is damaged, not that the file store is away", async () => {
  vi.stubGlobal("IntersectionObserver", undefined);
  const view = ownView("upload", { kind: "drawing" });
  view.posts[0]!.attachments = [{ index: 0, file: { ...file, drawing: { shapes: 1 } } }];
  const engine = await loadDrawing();
  vi.mocked(loadDrawing).mockResolvedValueOnce({ ...engine, pictures: () => Promise.reject(new TypeError("no length")) });
  openArtifact(view);
  await screen.findByText("This drawing can't be shown. Its file is damaged.");
  expect(screen.queryByText(/Try again later/)).toBeNull();
});
vi.mock("@excalidraw/mermaid-to-excalidraw", () => ({
  parseMermaidToExcalidraw: async (source: string) => ({ elements: [{ type: source.startsWith("sequence") ? "rectangle" : "image" }] }),
}));
it("offers only diagrams that convert to editable shapes", async () => {
  const view = threadView("t1");
  view.posts[0]!.attachments = [
    {
      index: 0,
      template: "plan",
      data: {
        template: "plan",
        slots: ["sequenceDiagram\nAlice->>Bob: Hi", "pie\nA: 1"].map((mermaid, i) => ({
          name: `m${i}`,
          block: "diagram",
          value: { mermaid },
        })),
      },
    },
  ];
  openArtifact(view, { "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }) });
  await screen.findByRole("heading", { level: 1 });
  await waitFor(() => expect(screen.queryAllByRole("button", { name: "Edit as drawing" })).toHaveLength(1));
});

it("dates recovered changes and saves them directly from the notice", async () => {
  const { words } = await import("../../../app/unsentStore.ts");
  words.keep(
    "home",
    "drawing",
    "t1",
    JSON.stringify({ version: 1, id: "t1", title: "Plan", changed: 1234567890000, retry: "retry", scene: { elements: [], files: {} } }),
  );
  await edit();
  expect.soft(document.querySelector(".draw-page time")?.getAttribute("datetime")).toBe(new Date(1234567890000).toISOString());
  fireEvent.click(screen.getByRole("button", { name: "Save them" }));
  await screen.findByText("Saved · version 2");
  expect(words.read("home", "drawing", "t1")).toBeNull();
});

it("uses the agent's display name for the competing version", async () => {
  await edit(409, "codex");
  fireEvent.click(screen.getByText("Draw"));
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText(/Keep mine as version/);
  expect(screen.getByText(/Codex saved version/)).toBeTruthy();
  expect(screen.getByText(/^Use /).textContent).toBe("Use version 1");
  expect(screen.getByText(/^Look at /).textContent).toBe("Look at version 1");
});

it("names the owner in a shared drawing conflict", async () => {
  const view = ownView("upload", { kind: "drawing" });
  view.posts[0]!.attachments = [{ index: 0, file }];
  const { services } = openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["share", "drawings"] } }),
    "GET /api/v1/artifacts/t1/sharing": () => ({
      body: { role: "edit", owner: { name: "Lan", id: "o", server: "", handle: "lan" }, people: [], links: [], copies: [] },
    }),
    "POST /api/v1/artifacts/t1/drawing": () => ({
      status: 409,
      body: { error: { kind: "conflict", reason: "stale", message: "changed" } },
    }),
  });
  services.upload = async () => [file];
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  fireEvent.click(await screen.findByText("Draw"));
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText(/Keep mine as version/);
  expect(screen.getByText(/Lan saved version/)).toBeTruthy();
  expect(screen.getByText(/^Use /).textContent).toBe("Use version 1");
  expect(screen.getByText(/^Look at /).textContent).toBe("Look at version 1");
});

it("rejects a photo drop in a note before the drawing changes", async () => {
  const view = ownView("canvas");
  const post = view.posts[0]!;
  post.summary_html = '<p><img src="cadenza-file:j" alt="Map"></p>';
  post.attachments = [{ index: 0, file: { ...file, drawing: undefined } }];
  openArtifact(view);
  fireEvent.click(await screen.findByRole("button", { name: "Edit drawing: Map" }));
  const canvas = await screen.findByText("Draw");
  const dataTransfer = new DataTransfer();
  dataTransfer.items.add(new File(["pic"], "photo.png", { type: "image/png" }));
  expect(fireEvent.drop(canvas, { dataTransfer })).toBe(false);
  expect(screen.getByText("Pictures inside drawings need a separate drawing.")).toBeTruthy();
  expect(document.querySelector(".draw-bar [role=status]")?.textContent).toBe("Saved · version 1");
});

it("keeps keyboard focus in the drawing and returns it to Edit", async () => {
  open();
  const edit = await screen.findByRole("button", { name: "Edit" });
  edit.focus();
  fireEvent.click(edit);
  const last = await screen.findByText("Link");
  const page = screen.getByRole("dialog", { name: "Drawing" });
  expect.soft(page.contains(document.activeElement)).toBe(true);
  last.focus();
  fireEvent.keyDown(last, { key: "Tab" });
  expect.soft(document.activeElement === page.querySelector("button")).toBe(true);
  fireEvent.click(screen.getByText("Done"));
  await waitFor(() => expect(page.isConnected).toBe(false));
  expect(document.activeElement === edit).toBe(true);
});

/** Opens an inline drawing of a note that is at version 1. */
async function editInNote(save: (body: Record<string, unknown>) => { status?: number; body: unknown }) {
  const view = ownView("canvas");
  const post = view.posts[0]!;
  const plain = { ...file, drawing: undefined };
  post.summary = "Around ![Map](map.excalidraw) here";
  post.summary_html = '<p>Around <img src="cadenza-file:j" alt="Map"> here</p>';
  post.attachments = [{ index: 0, file: plain }];
  const note = { body: post.summary, files: [plain], version: 1 };
  const app = openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
    "GET /api/v1/artifacts/t1/note": () => ({ body: note }),
    "POST /api/v1/artifacts/t1/note": ({ body }: { body: unknown }) => {
      const sent = body as typeof note;
      Object.assign(note, { body: sent.body, files: sent.files, version: note.version + 1 });
      return save(body as Record<string, unknown>);
    },
  });
  app.services.upload = async (files) =>
    Promise.all(
      files.map(async (f) => ({ ...plain, name: f.name, sha256: `sha-${f.name.endsWith(".png") ? "pic" : (await f.text()).length}` })),
    );
  fireEvent.click(await screen.findByRole("button", { name: "Edit drawing: Map" }));
  await screen.findByText("Draw");
  return { ...app, note };
}

it("goes on in a note after a save that was stored but not answered", async () => {
  let calls = 0;
  const { f } = await editInNote(() => (++calls === 1 ? { status: 503, body: {} } : { body: { artifact_id: "t1", version: 3 } }));
  fireEvent.click(screen.getByText("Draw"));
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText("Not saved yet · trying again");
  fireEvent.click(screen.getByText("Draw more"));
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText("Saved · version 3");
  expect(f.of("POST", "/api/v1/artifacts/t1/note").map((r) => (r.body as { base_version: number }).base_version)).toEqual([1, 2]);
});

it("says at a note's drawing that changes wait on this device", async () => {
  const { services } = await editInNote(() => ({ body: {} }));
  const mark = () => screen.getByText("Not saved yet", { selector: ".draw-unsaved" }).parentElement!;
  expect(mark().hidden).toBe(true);
  const call = services.client.call;
  services.client.call = ((name: "note-text", ...args: never[]) => {
    if (name === "note-text") return Promise.reject(new ApiError("offline", "offline", 0));
    return (call as (...all: unknown[]) => unknown)(name, ...args);
  }) as typeof call;
  const online = vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  try {
    fireEvent.click(screen.getByText("Draw"));
    await act(async () => void fireEvent.click(screen.getByText("Done")));
    await waitFor(() => expect(mark().hidden).toBe(false));
  } finally {
    online.mockRestore();
  }
});

it("sends a save without an answer again as it was, before newer strokes, also after the page opened anew", async () => {
  const { words } = await import("../../../app/unsentStore.ts");
  const kept = {
    version: 1,
    id: "t1",
    title: "Plan",
    retry: "newer-retry",
    scene: { elements: [{ id: "a" }, { id: "b" }], files: {} },
    sent: { version: 1, id: "t1", title: "Plan", retry: "first-retry", scene: { elements: [{ id: "a" }], files: {} } },
  };
  words.keep("home", "drawing", "t1", JSON.stringify(kept));
  const { services, f } = await edit();
  const scenes: string[] = [];
  services.upload = async (files) => {
    for (const one of files) if (one.name.endsWith(".excalidraw")) scenes.push(await one.text());
    return files.map(() => file);
  };
  fireEvent.click(screen.getByRole("button", { name: "Save them" }));
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(2));
  await screen.findByText("Saved · version 2");
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing").map((r) => r.body)).toMatchObject([
    { save_id: "first-retry", base_version: 1 },
    { save_id: "newer-retry", base_version: 2 },
  ]);
  expect(scenes.map((s) => (JSON.parse(s) as { elements: unknown[] }).elements.length)).toEqual([1, 2]);
  expect(words.read("home", "drawing", "t1")).toBeNull();
});

it("forgets a save the server refused, and keeps one it may have stored, before the answer comes", async () => {
  const { words } = await import("../../../app/unsentStore.ts");
  const read = () => JSON.parse(words.read("home", "drawing", "t1") ?? "{}") as { retry: string; sent?: { retry: string } };
  const { services, f } = await edit(409);
  let during: ReturnType<typeof read> | undefined;
  const call = services.client.call;
  services.client.call = ((name: "drawing-save", ...args: never[]) => {
    if (name === "drawing-save") during = read();
    return (call as (...all: unknown[]) => unknown)(name, ...args);
  }) as typeof call;
  fireEvent.click(screen.getByText("Draw"));
  fireEvent.click(screen.getByText("Save"));
  await screen.findByText(/Keep mine as version/);
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1);
  expect(during?.sent?.retry).toBe(during?.retry);
  expect(read().sent).toBeUndefined();
});

it("lets Done close a save that hangs, and an answer after it leaves newer strokes of the next opening alone", async () => {
  const { words } = await import("../../../app/unsentStore.ts");
  const { services } = await edit();
  let answer = () => {};
  const waits = new Promise<void>((go) => (answer = go));
  const put = services.upload;
  services.upload = async (...args) => waits.then(() => put(...args));
  vi.useFakeTimers();
  try {
    fireEvent.click(screen.getByText("Draw"));
    fireEvent.click(screen.getByText("Save"));
    expect(screen.getByText("Done").hasAttribute("disabled")).toBe(true);
    await act(async () => vi.advanceTimersByTimeAsync(5000));
    expect(screen.getByText("Still saving. Kept on this device")).toBeTruthy();
    fireEvent.click(screen.getByText("Done"));
    expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull();
    const kept = JSON.parse(words.read("home", "drawing", "t1") ?? "{}") as object;
    words.keep("home", "drawing", "t1", JSON.stringify({ ...kept, retry: "newer" }));
    await act(async () => {
      answer();
      await vi.advanceTimersByTimeAsync(100);
    });
    expect(words.read("home", "drawing", "t1")).toContain("newer");
  } finally {
    vi.useRealTimers();
  }
});

it("gives the keys back to the board after a click on Save, and leaves them to a keyboard's Save", async () => {
  await edit();
  const board = document.querySelector(".draw-board")!;
  board.innerHTML += '<div class="excalidraw-container" tabindex="0"></div>';
  const save = screen.getByText("Save");
  save.focus();
  fireEvent.click(save, { detail: 0 });
  expect(document.activeElement).toBe(save);
  fireEvent.click(save, { detail: 1 });
  expect(document.activeElement?.className).toBe("excalidraw-container");
});
