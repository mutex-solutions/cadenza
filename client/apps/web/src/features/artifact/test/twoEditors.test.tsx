// One canvas open in two tabs: what one tab does to the draft must never cost the other its text or hold it on the page.
import { act, cleanup, fireEvent, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import type { DraftInput } from "@cadenza/app-transport/api";
import { navigate } from "../../../app/router.tsx";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import CanvasEditor from "../editor/CanvasEditor.tsx";
import { forgetUnsavedDrafts } from "../editor/unsavedDrafts.ts";
import { ownView } from "./setup.tsx";

const gone = (what: string) => ({ status: 404, body: { error: { kind: "not_found", message: `${what} not found` } } });

/** A server that keeps drafts as the real one does: one per canvas, gone once published or discarded. */
function draftServer() {
  const state = { drafts: new Map<string, DraftInput>(), published: ["first"], canvas: true, down: false, next: 1 };
  const save = (input: DraftInput) => {
    if (state.down) return { status: 503, body: { error: { kind: "unavailable", message: "down" } } };
    let id = input.id;
    if (id && !state.drafts.has(id)) return gone("draft");
    if (!id && input.artifact_id) {
      if (!state.canvas) return gone("canvas");
      id = [...state.drafts].find(([, d]) => d.artifact_id === input.artifact_id)?.[0];
    }
    const artifact_id = id ? state.drafts.get(id)?.artifact_id : input.artifact_id;
    id ??= `d_${state.next++}`;
    state.drafts.set(id, { ...input, id, artifact_id });
    return { body: { id, updated_at: 1 } };
  };
  const routes: Routes = {
    "GET /api/v1/drafts": () => ({
      body: { drafts: [...state.drafts].map(([id, d]) => ({ id, artifact_id: d.artifact_id, title: d.title })) },
    }),
    "POST /api/v1/drafts": (c) => save(c.body as DraftInput),
    "GET /api/v1/threads/t1": () => {
      if (!state.canvas) return gone("canvas");
      const view = ownView("canvas");
      view.posts = state.published.map((summary, i) => ({ ...view.posts[0]!, id: `p${i}`, seq: i + 1, summary, attachments: [] }));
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
      return d ? { body: d } : gone("draft");
    };
    routes[`DELETE ${path}`] = () =>
      state.down ? { status: 503, body: { error: { kind: "unavailable", message: "down" } } } : take() ? { body: {} } : gone("draft");
    routes[`POST ${path}/publish`] = () => {
      const d = take();
      if (!d) return gone("draft");
      state.published.push(d.body);
      return { body: { artifact_id: d.artifact_id ?? "t_new", post_id: "p", version: state.published.length } };
    };
  }
  return { state, routes };
}

describe("a canvas open in two editors", { timeout: 15_000 }, () => {
  let server: ReturnType<typeof draftServer>;
  beforeEach(() => {
    server = draftServer();
    navigate("/a/t1/edit");
  });
  afterEach(() => {
    cleanup();
    forgetUnsavedDrafts();
  });

  async function open() {
    const { services } = makeServices(server.routes);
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
    return { ...view, ui, services, press, type, typeSaved };
  }
  const bodies = () => [...server.state.drafts.values()].map((d) => d.body);

  /** Both tabs share one draft, then the first publishes or discards it. */
  async function shared(first: "Publish" | "Discard draft") {
    const a = await open();
    const b = await open();
    await a.typeSaved("from A");
    await b.typeSaved("from B");
    a.press(first);
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    expect(server.state.drafts.size).toBe(0);
    a.unmount();
    act(() => navigate("/a/t1/edit"));
    return b;
  }

  it.each(["Publish", "Discard draft"] as const)("saves what is typed after %s elsewhere to a new draft", async (first) => {
    const b = await shared(first);
    await b.typeSaved("LONG WORK typed after");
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
    again.press("retry");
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
    expect(b.services.toaster.getState()?.text).toBe("Draft not discarded — open the editor to retry.");
    server.state.down = false;
    expect((await open()).ui.getByDisplayValue("one")).toBeTruthy();
  });

  it("keeps the text as a new canvas's draft when the canvas was deleted", async () => {
    const b = await shared("Publish");
    server.state.canvas = false;
    await b.typeSaved("outlives its canvas");
    expect([...server.state.drafts.values()][0]?.artifact_id).toBeUndefined();
  });
});
