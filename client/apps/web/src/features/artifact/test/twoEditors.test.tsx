// One canvas open in two tabs: what one tab does to the draft must never cost the other its text or hold it on the page.
import { act, cleanup, fireEvent, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import type { DraftInput, Event as ChangeEvent, MadeBy } from "@cadenza/app-transport/api";
import { navigate } from "../../../app/router.tsx";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import CanvasEditor from "../editor/CanvasEditor.tsx";
import { forgetUnsavedDrafts } from "../editor/unsavedDrafts.ts";
import { ownView } from "./setup.tsx";

const gone = (what: string) => ({ status: 404, body: { error: { kind: "not_found", message: `${what} not found` } } });

function draftState() {
  return {
    drafts: new Map<string, DraftInput & { revision: number }>(),
    published: ["first"],
    title: "Copy rules",
    beforePublish: undefined as (() => void) | undefined,
    /** Who made the latest version, on a server that says so. */
    by: undefined as MadeBy | undefined,
    canvas: true,
    down: false,
    old: false,
    loseAnswers: false,
    /** What another tab saves right after the next save. */
    then: undefined as string | undefined,
    next: 1,
    /** The ids editors made up, and what this server calls those drafts to keep its routes few. */
    made: new Map<string, string>(),
  };
}

/** One draft per canvas. An old server (before 0.3.2) replaces it without checking the revision. */
function draftServer() {
  const state = draftState();
  const changed = { status: 409, body: { error: { kind: "conflict", message: "changed somewhere else" } } };
  const down = { status: 503, body: { error: { kind: "unavailable", message: "down" } } };
  const save = (input: DraftInput) => {
    if (state.down) return down;
    let id = input.id;
    if (id && !state.drafts.has(id)) return gone("draft");
    if (!id && !state.old && input.new_id && state.made.get(input.new_id)) return changed;
    if (!id && input.artifact_id) {
      if (!state.canvas) return gone("canvas");
      id = [...state.drafts].find(([, d]) => d.artifact_id === input.artifact_id)?.[0];
    }
    const revision = (id && state.drafts.get(id)?.revision) || 0;
    if (!state.old && id && input.revision !== undefined && input.revision !== revision) return changed;
    const artifact_id = id ? state.drafts.get(id)?.artifact_id : input.artifact_id;
    const title = !state.old && !id && artifact_id && input.base_title === input.title ? state.title : input.title;
    id ??= `d_${state.next++}`;
    if (input.new_id) state.made.set(input.new_id, id);
    state.drafts.set(id, { ...input, id, artifact_id, title, revision: revision + 1 });
    if (state.then) state.drafts.set(id, { ...input, id, artifact_id, body: state.then, revision: revision + 2 });
    state.then = undefined;
    if (state.loseAnswers) return { status: 504, body: "no answer" };
    return { body: { id, updated_at: 1, title: state.old ? undefined : title, revision: state.old ? undefined : revision + 1 } };
  };
  const routes: Routes = {
    "GET /api/v1/drafts": () => ({
      body: {
        drafts: [...state.drafts].map(([id, d]) => ({ id, artifact_id: d.artifact_id, title: d.title })),
        revisions: state.old ? undefined : true,
      },
    }),
    "GET /api/v1/access": () => ({ body: { level: 4, new_readers: 5 } }),
    "GET /api/v1/artifacts/t1/access": () => ({ body: { readers: 1 } }),
    "POST /api/v1/drafts": (c) => save(c.body as DraftInput),
    "GET /api/v1/threads/t1": () => {
      if (!state.canvas) return gone("canvas");
      const view = ownView("canvas", { title: state.title });
      view.posts = state.published.map((summary, i) => ({
        ...view.posts[0]!,
        id: `p${i}`,
        seq: i + 1,
        summary,
        attachments: [],
        made_by: state.by,
      }));
      return { body: view };
    },
  };
  for (let n = 1; n < 9; n++) {
    const path = `/api/v1/drafts/d_${n}`;
    const take = () => {
      const d = state.drafts.get(`d_${n}`);
      state.drafts.delete(`d_${n}`);
      return d;
    };
    routes[`GET ${path}`] = () => {
      const d = state.drafts.get(`d_${n}`);
      return d ? { body: { files: [], ...d, revision: state.old ? undefined : d.revision } } : gone("draft");
    };
    routes[`DELETE ${path}`] = () => (state.down ? down : take() ? { body: {} } : gone("draft"));
    routes[`POST ${path}/publish`] = (c) => {
      state.beforePublish?.();
      state.beforePublish = undefined;
      const query = new URL(c.url, "http://x").searchParams;
      const [from, base] = [query.get("revision"), query.get("base_version")];
      const now = state.drafts.get(`d_${n}`);
      if (!state.old && now && from && Number(from) !== now.revision) return changed;
      if (!state.old && now?.artifact_id && base && Number(base) !== state.published.length)
        return { status: 409, body: { error: { ...changed.body.error, artifact_id: now.artifact_id } } };
      const d = take();
      if (!d) return gone("draft");
      state.published.push(d.body);
      state.title = d.title;
      return { body: { artifact_id: d.artifact_id ?? "t_new", post_id: "p", version: state.published.length } };
    };
  }
  return { state, routes };
}

let server: ReturnType<typeof draftServer>;
const editors = describe.each([false, true]);

function begin(old: boolean): void {
  beforeEach(() => {
    server = draftServer();
    server.state.old = old;
    navigate("/a/t1/edit");
  });
  afterEach(() => {
    cleanup();
    forgetUnsavedDrafts();
  });
}

async function open() {
  const { services } = makeServices(server.routes);
  const heard = new Set<(e?: ChangeEvent) => void>();
  services.sync.onChange = (f) => {
    heard.add(f);
    return () => heard.delete(f);
  };
  /** The page hears that the canvas has a new version: an agent's, or with "artifact.published" one of yours. */
  const arrives = (kind = "post.added") => act(() => heard.forEach((f) => f({ seq: 9, kind, thread: "t1", at: 1 })));
  const view = renderWith(<CanvasEditor id="t1" />, services);
  const ui = within(view.container);
  await waitFor(() => expect(ui.getByRole("status").textContent).not.toContain("Loading"));
  const press = (name: string) => fireEvent.click(ui.getByRole("button", { name }));
  const type = (value: string) => fireEvent.change(ui.getByRole("textbox", { name: "Body" }), { target: { value } });
  const typeSaved = async (value: string) => {
    type(value);
    await waitFor(() => expect([...server.state.drafts.values()].map((d) => d.body)).toContain(value), { timeout: 3000 });
    await waitFor(() => expect(ui.getByRole("status").textContent).toContain("Draft saved"));
  };
  return { ...view, ui, services, arrives, press, type, typeSaved };
}
const bodies = () => [...server.state.drafts.values()].map((d) => d.body);

/** Both tabs share one draft, then the first publishes or discards it. */
async function shared(first: "Publish" | "Discard draft") {
  const a = await open();
  await a.typeSaved("from A");
  const b = await open();
  await b.typeSaved("from B");
  a.press("Heading");
  await a.ui.findByRole("group", { name: /changed in another tab/ });
  a.press("Use the other text");
  await a.ui.findByDisplayValue("from B");
  a.press(first);
  await waitFor(() => expect(location.pathname).toBe("/a/t1"));
  expect(server.state.drafts.size).toBe(0);
  a.unmount();
  act(() => navigate("/a/t1/edit"));
  return b;
}

/** Tab A saved after tab B opened; B then typed. */
async function changedInBoth() {
  const a = await open();
  const b = await open();
  await a.typeSaved("from A");
  b.type("from B");
  const asks = await b.ui.findByRole("group", { name: /changed in another tab/ }, { timeout: 3000 });
  expect(asks.closest("header")?.textContent).toContain("changed in another tab");
  expect(bodies()).toEqual(["from A"]);
  return { a, b };
}

editors("a draft published or discarded in another editor (server before 0.3.2: %s)", { timeout: 15_000 }, (old) => {
  begin(old);

  it("saves what is typed after Publish elsewhere to a new draft, and asks before publishing over that version", async () => {
    const b = await shared("Publish");
    await b.typeSaved("LONG WORK typed after");
    b.press("Publish");
    await b.ui.findByRole("group", { name: /^Version 2 was published somewhere else/ });
    expect(server.state.published).not.toContain("LONG WORK typed after");
    b.press("Use this text");
    await waitFor(() => expect((b.ui.getByRole("button", { name: "Publish" }) as HTMLButtonElement).disabled).toBe(false));
    b.press("Publish");
    await waitFor(() => expect(server.state.published.at(-1)).toBe("LONG WORK typed after"));
  });

  it("saves what is typed after Discard draft elsewhere to a new draft", async () => {
    const b = await shared("Discard draft");
    await b.typeSaved("LONG WORK typed after");
    b.press("Publish");
    expect((await b.ui.findByRole("alert")).textContent).toMatch(/new draft of this note.*Readable by 1 agent session/);
    expect(server.state.published).not.toContain("LONG WORK typed after");
    b.press("Publish");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    expect(server.state.published.at(-1)).toBe("LONG WORK typed after");
  });

  it("leaves with Cancel and keeps the text", async () => {
    const b = await shared("Publish");
    b.type("LONG WORK typed after");
    b.press("Cancel");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    expect(bodies()).toEqual(["LONG WORK typed after"]);
  });

  it("leaves with Discard draft when the draft is already gone", async () => {
    const b = await shared("Publish");
    b.type("not wanted");
    b.press("Discard draft");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    b.unmount();
    expect(b.services.toaster.getState()?.text).toBe("Draft discarded");
    await act(() => new Promise((r) => setTimeout(r, 20)));
    expect(bodies()).toEqual([]);
  });
});

editors("a draft that lost its place or its server (server before 0.3.2: %s)", { timeout: 15_000 }, (old) => {
  begin(old);

  it("finds text that could not be saved after the draft it was typed in is gone", async () => {
    const b = await shared("Publish");
    server.state.down = true;
    b.type("typed offline");
    b.press("Cancel");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    b.unmount();
    await waitFor(() => expect(b.services.toaster.getState()?.text).toMatch(/not saved/i));
    server.state.down = false;
    const again = await open();
    expect(again.ui.getByDisplayValue("typed offline")).toBeTruthy();
    await waitFor(() => expect(bodies()).toEqual(["typed offline"]));
  });

  it("leaves with Discard draft when the server can't be reached, saving nothing", async () => {
    const b = await open();
    await b.typeSaved("one");
    server.state.down = true;
    b.type("two");
    b.press("Discard draft");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    b.unmount();
    expect(b.services.toaster.getState()?.text).toBe("Couldn't discard the draft. Open the editor and try again.");
    server.state.down = false;
    expect((await open()).ui.getByDisplayValue("one")).toBeTruthy();
  });

  it("keeps the text as a new canvas's draft when the canvas was deleted", async () => {
    const b = await shared("Publish");
    server.state.canvas = false;
    await b.typeSaved("outlives its canvas");
    expect([...server.state.drafts.values()][0]?.artifact_id).toBeUndefined();
    const before = server.state.published.length;
    b.press("Publish");
    expect((await b.ui.findByRole("alert")).textContent).toMatch(/saved as a new note, not published yet.*Readable by 5 agent sessions/);
    expect(server.state.published).toHaveLength(before);
    expect(b.ui.getByText("New note")).toBeTruthy();
    b.press("Publish");
    await waitFor(() => expect(location.pathname).toBe("/a/t_new"));
  });
});

/** An agent adds a version while the canvas may be open: the server says who. */
function codexAdds(body: string) {
  server.state.published.push(body);
  server.state.by = { kind: "agent", agent: "codex", machine: "vm-03" };
}
describe("a version added while the canvas is open", { timeout: 15_000 }, () => {
  begin(false);

  const added = /Codex on vm-03 added version 2\. Your text is still here/;

  /** Text is written here, then Codex's version arrives. */
  async function written() {
    const a = await open();
    await a.typeSaved("first WEB");
    codexAdds("first CODEX");
    a.arrives();
    await a.ui.findByRole("group", { name: added });
    return a;
  }

  it("asks at once, with who added it, and goes on saving; Publish waits for the choice", async () => {
    const a = await written();
    expect(a.ui.getByText(added)).toBeTruthy();
    expect(a.ui.getByRole("status").textContent).toContain("Draft saved");
    expect((a.ui.getByRole("button", { name: "Publish" }) as HTMLButtonElement).disabled).toBe(true);
    a.type("first WEB, more");
    await waitFor(() => expect(bodies()).toEqual(["first WEB, more"]), { timeout: 3000 });
    expect(a.ui.getByRole("group", { name: added })).toBeTruthy();
    expect(server.state.published).toEqual(["first", "first CODEX"]);
  });

  it("Use this text: publishes it as the next version", async () => {
    const a = await written();
    a.press("Use this text");
    await waitFor(() => expect(a.ui.getByRole("status").textContent).toContain("Draft saved"));
    a.press("Publish");
    await waitFor(() => expect(server.state.published).toEqual(["first", "first CODEX", "first WEB"]));
  });

  it("Use the other text: shows it, and this text's draft is gone", async () => {
    const a = await written();
    a.press("Use the other text");
    await a.ui.findByDisplayValue("first CODEX");
    expect(bodies()).toEqual([]);
    expect(a.ui.queryByRole("group", { name: added })).toBeNull();
    expect(a.ui.queryByRole("button", { name: "Discard draft" })).toBeNull();
  });

  it("Keep both: this text is a new canvas's draft", async () => {
    const a = await written();
    a.press("Keep both");
    await waitFor(() => expect(location.pathname).toBe("/new/d_2"));
    expect([...server.state.drafts.values()]).toMatchObject([{ artifact_id: undefined, body: "first WEB" }]);
    expect(server.state.published).toEqual(["first", "first CODEX"]);
  });

  it("shows the new version when nothing was written, and says so", async () => {
    const a = await open();
    codexAdds("first CODEX");
    a.arrives();
    await a.ui.findByDisplayValue("first CODEX");
    expect(a.services.toaster.getState()?.text).toBe("Codex on vm-03 added version 2. You see it now.");
    expect(a.ui.queryByRole("group", { name: added })).toBeNull();
  });

  // The server tells your own versions, also one put back, with another event than an agent's.
  it("asks at once when you published or put back a version somewhere else", async () => {
    const a = await open();
    await a.typeSaved("first WEB");
    server.state.published.push("first PHONE");
    server.state.by = { kind: "owner" };
    a.arrives("artifact.published");
    await a.ui.findByRole("group", { name: /You published version 2 somewhere else/ });
  });

  // Under the text, a page of writing puts it off the screen, and Publish is off without a reason.
  it("asks before the text in the page, so a long text can't hide it", async () => {
    const a = await written();
    const text = a.ui.getByRole("textbox", { name: "Body" });
    const group = a.ui.getByRole("group", { name: added });
    expect(group.compareDocumentPosition(text) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(group.closest("header")?.contains(a.ui.getByText(added))).toBe(true);
  });

  it.each([
    ["Use the other text", "first CODEX"],
    ["Discard draft", ""],
  ])("%s: nothing can be written while the server still answers", async (name, shown) => {
    let answer!: () => void;
    const path = "DELETE /api/v1/drafts/d_1";
    const discard = server.routes[path]!;
    server.routes[path] = async (c) => {
      await new Promise<void>((r) => (answer = r));
      return discard(c);
    };
    const a = shown ? await written() : await open();
    if (!shown) await a.typeSaved("first WEB");
    const body = a.ui.getByRole("textbox", { name: "Body" }) as HTMLTextAreaElement;
    a.press(name);
    await waitFor(() => expect(answer).toBeTruthy());
    const boxes = [body, a.ui.getByRole("textbox", { name: "Title" }), a.ui.getByRole("button", { name: "Attach files" })];
    expect(boxes.map((b) => (b as HTMLInputElement).disabled)).toEqual([true, true, true]);
    // As a file does whose upload began before.
    a.type("late");
    expect(body.value).toBe("first WEB");
    await act(async () => answer());
    if (!shown) return waitFor(() => expect(location.pathname).toBe("/a/t1"));
    await a.ui.findByDisplayValue(shown);
    await a.typeSaved("first CODEX, more");
    expect(bodies()).toEqual(["first CODEX, more"]);
  });

  it("asks when a draft from before the version is opened", async () => {
    const a = await open();
    await a.typeSaved("first WEB");
    a.unmount();
    codexAdds("first CODEX");
    const again = await open();
    await again.ui.findByRole("group", { name: added });
    expect(again.ui.getByDisplayValue("first WEB")).toBeTruthy();
  });

  it("asks at Publish when the news never came", async () => {
    const a = await open();
    await a.typeSaved("first WEB");
    codexAdds("first CODEX");
    a.press("Publish");
    await a.ui.findByRole("group", { name: added });
    expect(server.state.published).toEqual(["first", "first CODEX"]);
    expect(a.ui.queryByRole("alert")).toBeNull();
  });
});

describe("a canvas renamed while its draft is open", { timeout: 15_000 }, () => {
  begin(false);

  it("flushes words typed during the first save when the page closes", async () => {
    let reads = 0;
    server.routes["GET /api/v1/threads/t1"] = () => (++reads === 1 ? { body: ownView("canvas") } : new Promise(() => undefined));
    const path = "POST /api/v1/drafts";
    const save = server.routes[path]!;
    let release!: () => void;
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.routes[path] = async (c) => {
      const saved = await save(c);
      await pending;
      return saved;
    };
    const tab = await open();
    server.state.title = "New";
    tab.type("first words");
    await waitFor(() => expect(bodies()).toEqual(["first words"]));
    tab.type("first and last words");
    await act(async () => {
      window.dispatchEvent(new Event("pagehide"));
      release();
    });
    expect(server.state.drafts.get("d_1")).toMatchObject({ title: "New", body: "first and last words" });
  });

  it.each([
    ["Mine", "Old"],
    ["Old", "New"],
  ])("keeps the opened draft title %s after discard, even if the canvas is now %s", async (title, canvas) => {
    server.state.title = "Old";
    server.state.drafts.set("d_1", { id: "d_1", artifact_id: "t1", title, body: "first", revision: 1 });
    server.state.next = 2;
    const tab = await open();
    server.state.drafts.clear();
    server.state.title = canvas;
    await tab.typeSaved("typed here");
    expect(server.state.drafts.get("d_2")).toMatchObject({ title, body: "typed here" });
    expect(tab.ui.getByDisplayValue(title)).toBeTruthy();
  });

  it.each(["save", "publish"])("keeps a rename when the draft is discarded just before %s", async (when) => {
    const discard = () => {
      server.state.drafts.clear();
      server.state.title = "New";
    };
    const tab = await open();
    server.state.title = "Old";
    await tab.typeSaved("started here");
    if (when === "save") discard();
    else server.state.beforePublish = discard;
    tab.type("typed here");
    tab.press("Publish");
    expect((await tab.ui.findByRole("alert")).textContent).toContain("new draft");
    expect(server.state.drafts.get("d_2")).toMatchObject({ title: "New", body: "typed here" });
    tab.press("Publish");
    await waitFor(() => expect(server.state.published.at(-1)).toBe("typed here"));
    expect(server.state.title).toBe("New");
  });

  it("publishes a rename on the first press even when another thread read would hang", async () => {
    let reads = 0;
    server.routes["GET /api/v1/threads/t1"] = () => (++reads === 1 ? { body: ownView("canvas") } : new Promise(() => undefined));
    const tab = await open();
    // The editor's own look for a newer version: this one hangs.
    await waitFor(() => expect(reads).toBe(2));
    server.state.title = "New";
    tab.type("typed here");
    tab.press("Publish");
    await waitFor(() => expect(server.state.published.at(-1)).toBe("typed here"), { timeout: 2000 });
    expect(server.state.title).toBe("New");
    expect(reads).toBe(2);
  });

  async function renamed() {
    const draft = { id: "d_1", artifact_id: "t1", title: "Old", body: "first", revision: 1, base_version: 1 };
    server.state.drafts.set("d_1", draft);
    const tab = await open();
    server.state.drafts.set("d_1", { ...draft, title: "New", revision: 2, base_version: 2 });
    return { ...tab, title: tab.ui.getByRole<HTMLInputElement>("textbox", { name: "Title" }) };
  }

  it("takes the new title with my text and keeps the version I opened", async () => {
    const tab = await renamed();
    await tab.typeSaved("typed here");
    expect(tab.title.value).toBe("New");
    expect(server.state.drafts.get("d_1")).toMatchObject({ title: "New", body: "typed here", base_version: 1 });
  });

  it("discards immediately when only the title changed", async () => {
    const tab = await renamed();
    tab.press("Discard draft");
    await waitFor(() => expect(server.state.drafts.size).toBe(0));
  });

  it("keeps the rename with Use this text after the forced save", async () => {
    server.state.beforePublish = () => {
      const draft = server.state.drafts.get("d_1")!;
      server.state.drafts.set("d_1", { ...draft, title: "Newest", revision: draft.revision + 1 });
    };
    const tab = await renamed();
    await tab.typeSaved("typed here");
    tab.press("Publish");
    await tab.ui.findByRole("button", { name: "Use this text" });
    tab.press("Use this text");
    await waitFor(() => expect(tab.title.value).toBe("Newest"));
    await waitFor(() =>
      expect(server.state.drafts.get("d_1")).toMatchObject({ title: "Newest", body: "typed here", revision: 6, base_version: 1 }),
    );
  });

  it("keeps a title being typed for the conflict choice", async () => {
    const tab = await renamed();
    fireEvent.change(tab.title, { target: { value: "Mine" } });
    tab.type("typed here");
    await tab.ui.findByRole("button", { name: "Use this text" }, { timeout: 3000 });
    expect(tab.title.value).toBe("Mine");
    expect(server.state.drafts.get("d_1")?.title).toBe("New");
    tab.press("Use this text");
    await waitFor(() => expect(server.state.drafts.get("d_1")).toMatchObject({ title: "Mine", body: "typed here" }));
  });
});

editors("a draft changed in two editors (server before 0.3.2: %s)", { timeout: 15_000 }, (old) => {
  begin(old);

  it("asks before replacing what the other tab saved", async () => {
    const { b } = await changedInBoth();
    expect(b.ui.getByRole<HTMLButtonElement>("button", { name: "Publish" }).disabled).toBe(true);
    expect(b.ui.getByText(/Your text here is not saved/)).toBeTruthy();
    b.press("Use this text");
    await waitFor(() => expect(bodies()).toEqual(["from B"]));
    await waitFor(() => expect(b.ui.getByRole("status").textContent).toContain("Draft saved"));
  });

  it("keeps both texts, this one as a draft of its own", async () => {
    const { b } = await changedInBoth();
    b.press("Keep both");
    await waitFor(() => expect(bodies()).toEqual(["from A", "from B"]));
    await waitFor(() => expect(location.pathname).toBe("/new/d_2"));
    expect(server.state.drafts.get("d_2")?.artifact_id).toBeUndefined();
  });

  it("goes on with the other text", async () => {
    const { b } = await changedInBoth();
    b.press("Use the other text");
    expect(await b.ui.findByDisplayValue("from A")).toBeTruthy();
    await b.typeSaved("from A, then B");
    expect(bodies()).toEqual(["from A, then B"]);
  });

  it("still asks when the editor was closed and opened again", async () => {
    const { b } = await changedInBoth();
    b.press("Cancel");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    b.unmount();
    await waitFor(() => expect(b.services.toaster.getState()?.text).toMatch(/couldn't save the draft/i));
    const again = await open();
    expect(again.ui.getByDisplayValue("from B")).toBeTruthy();
    expect(again.ui.getByRole("button", { name: "Keep both" })).toBeTruthy();
    expect(bodies()).toEqual(["from A"]);
  });

  it("does not discard what the other tab saved since", async () => {
    const a = await open();
    await a.typeSaved("one");
    const b = await open();
    await b.typeSaved("two");
    a.press("Discard draft");
    await a.ui.findByRole("button", { name: "Keep both" });
    expect(bodies()).toEqual(["two"]);
  });
});

editors("a newer draft made elsewhere (server before 0.3.2: %s)", { timeout: 15_000 }, (old) => {
  begin(old);

  /** B still has the first draft open; it was published and the canvas has a newer draft. */
  async function behind() {
    const b = await shared("Publish");
    const c = await open();
    await c.typeSaved("brand new work");
    b.type("old tab");
    await b.ui.findByRole("group", { name: /changed in another tab/ }, { timeout: 3000 });
    expect(b.ui.getByDisplayValue("old tab")).toBeTruthy();
    expect(bodies()).toEqual(["brand new work"]);
    return b;
  }

  it("keeps both, and publishes only once you chose", async () => {
    const b = await behind();
    expect(b.ui.getByRole<HTMLButtonElement>("button", { name: "Publish" }).disabled).toBe(true);
    expect(server.state.published).toHaveLength(2);
    await b.ui.findByText(/Readable by 1 agent session once/);
    b.press("Keep both");
    await waitFor(() => expect(bodies()).toEqual(["brand new work", "old tab"]));
    await waitFor(() => expect(b.ui.queryByRole("group", { name: /changed in another tab/ })).toBeNull());
    await waitFor(() => expect(b.ui.getByRole<HTMLButtonElement>("button", { name: "Publish" }).disabled).toBe(false));
    await b.ui.findByText(/Readable by 5 agent sessions once/); // a new canvas's readers, not t1's
    b.press("Publish");
    await waitFor(() => expect(location.pathname).toBe("/a/t_new"));
    expect(bodies()).toEqual(["brand new work"]);
  });

  it("replaces the newer draft when you say so", async () => {
    const b = await behind();
    b.press("Use this text");
    await waitFor(() => expect(bodies()).toEqual(["old tab"]));
    await waitFor(() => expect(b.ui.queryByRole("group", { name: /changed in another tab/ })).toBeNull());
    expect([...server.state.drafts.values()][0]?.artifact_id).toBe("t1");
  });

  it("asks when unsaved text is saved after reopening", async () => {
    const b = await shared("Publish");
    server.state.down = true;
    b.type("typed offline");
    b.press("Cancel");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    b.unmount();
    await waitFor(() => expect(b.services.toaster.getState()?.text).toMatch(/not saved/i));
    server.state.down = false;
    server.state.drafts.set("d_8", { artifact_id: "t1", title: "Plan", body: "brand new work", revision: 1 });
    const again = await open();
    expect(again.ui.getByDisplayValue("typed offline")).toBeTruthy();
    await again.ui.findByRole("group", { name: /changed in another tab/ });
    expect(bodies()).toEqual(["brand new work"]);
    again.press("Keep both");
    await waitFor(() => expect(bodies()).toEqual(["brand new work", "typed offline"]));
  });
});

editors("a save that meets another, or loses its answer (server before 0.3.2: %s)", { timeout: 15_000 }, (old) => {
  begin(old);

  it("does not publish what another tab saved between the save and the publish", async () => {
    const a = await open();
    await a.typeSaved("from A");
    server.state.then = "from B";
    a.press("Publish");
    await a.ui.findByRole("group", { name: /changed in another tab/ });
    expect(server.state.published).toEqual(["first"]);
    expect(a.ui.getByDisplayValue("from A")).toBeTruthy();
    expect(bodies()).toEqual(["from B"]);
    a.press("Cancel");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    a.unmount();
    await waitFor(() => expect(a.services.toaster.getState()?.text).toMatch(/couldn't save the draft/i));
    const again = await open();
    expect(again.ui.getByDisplayValue("from A")).toBeTruthy();
    expect(again.ui.getByRole("button", { name: "Keep both" })).toBeTruthy();
  });

  it("saves once more after a lost answer, without a second draft or a question", async () => {
    const a = await open();
    server.state.loseAnswers = true;
    a.type("one");
    await a.ui.findByRole("button", { name: "Try again" }, { timeout: 3000 });
    server.state.loseAnswers = false;
    await a.typeSaved("one two");
    expect(a.ui.queryByRole("button", { name: "Keep both" })).toBeNull();
    expect(bodies()).toEqual(["one two"]);
  });
});

editors("leaving the page (server before 0.3.2: %s)", { timeout: 15_000 }, (old) => {
  begin(old);

  const leave = () => {
    const e = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(e);
    window.dispatchEvent(new Event("pagehide"));
    return e.defaultPrevented;
  };

  it("asks, and saves the last words with a request that outlives the page", async () => {
    const a = await open();
    await a.typeSaved("one");
    a.type("one and the last words");
    // Another tab may have saved since: the save could be refused with no page left to say so.
    expect(leave()).toBe(true);
    await waitFor(() => expect(bodies()).toEqual(["one and the last words"]));
  });

  it("asks first when the text can't be saved, also after the editor closed", async () => {
    const a = await open();
    await a.typeSaved("one");
    expect(leave()).toBe(false);
    server.state.down = true;
    a.type("two");
    await a.ui.findByRole("button", { name: "Try again" }, { timeout: 3000 });
    expect(leave()).toBe(true);
    a.press("Cancel");
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    a.unmount();
    await waitFor(() => expect(leave()).toBe(true));
  });

  it("asks first while two texts wait for a choice", async () => {
    const { b } = await changedInBoth();
    expect(leave()).toBe(true);
    expect(bodies()).toEqual(["from A"]);
    b.press("Use the other text");
    await b.ui.findByDisplayValue("from A");
    expect(leave()).toBe(false);
  });

  it("neither asks nor saves once someone else is signed in", async () => {
    const a = await open();
    await a.typeSaved("one");
    a.type("the last person's words");
    forgetUnsavedDrafts();
    expect(leave()).toBe(false);
    expect(bodies()).toEqual(["one"]);
  });
});
