import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError, uploadFiles } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { AccessibilityInfo, AppState } from "react-native";
import { fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { pickFiles, readFiles } from "../../native/files";
import { CanvasScreen } from "./CanvasScreen";
import { forgetUnsavedCanvases, unsavedCanvases, unsavedOnPhone } from "./unsavedCanvases";
import { SAVE_AFTER_MS } from "./useCanvasDraft";
import { screenReaderProblems } from "../../test/a11y";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

function setup() {
  const client = fakeClient({
    drafts: () => ({ drafts: [], revisions: true }),
    draft: () => ({ id: "d1", title: "Notes", body: "", files: [], revision: 1 }),
    "draft-save": () => ({ id: "d1", updated_at: 1, revision: 1 }),
    "draft-publish": () => ({ artifact_id: "t9", post_id: "p1", version: 1 }),
    "draft-discard": () => undefined,
    access: () => ({ level: 2, new_readers: 0 }),
  });
  return { client, shell: fakeShell() };
}

describe("CanvasScreen", () => {
  const appState = AppState.currentState;
  beforeEach(() => {
    AppState.currentState = "active";
    jest.useFakeTimers();
  });
  afterEach(() => {
    forgetUnsavedCanvases("src1");
    AppState.currentState = appState;
    jest.useRealTimers();
  });

  it("keeps Publish off while empty, saves the draft after a pause, and publishes and opens it", async () => {
    const s = setup();
    await renderInApp(<CanvasScreen />, s);
    expect(screen.getByTestId("canvas-publish").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByTestId("canvas-title"), "Plan");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "Hello");
    expect(s.client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
    await act(async () => {
      jest.advanceTimersByTime(SAVE_AFTER_MS);
    });
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("draft-save", {
        body: { id: undefined, new_id: expect.any(String), artifact_id: undefined, title: "Plan", body: "Hello", files: [], revision: 0 },
        keepalive: true,
      }),
    );
    expect(await screen.findByText("Discard draft")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    await waitFor(() => expect(s.shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t9" }));
    expect(s.client.call).toHaveBeenCalledWith("draft-publish", {
      params: { id: "d1" },
      query: { revision: 1 },
      signal: expect.anything(),
    });
    expect(s.shell.sources.library.returned).toHaveBeenCalledWith("src1", "t9");
    expect(s.shell.toast).toHaveBeenCalledWith("Published. Only you can see it until you allow an agent");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says how many agent sessions can read it, and nothing on a server that can't say", async () => {
    const counted = { client: fakeClient({ access: () => ({ level: 4, new_readers: 2 }) }), shell: fakeShell() };
    const first = await renderInApp(<CanvasScreen />, counted);
    expect(await screen.findByText("Readable by 2 agent sessions once you publish. Don't paste secrets here.")).toBeTruthy();
    await first.unmount();
    await renderInApp(<CanvasScreen />, { client: fakeClient({ access: () => ({ level: 4 }) }), shell: fakeShell() });
    expect(screen.queryByText(/Readable by/)).toBeNull();
  });

  it("follows access while open, and asks once more when more can read it than it said", async () => {
    let count = 0;
    const client = fakeClient({
      access: () => ({ level: 4, new_readers: count }),
      "draft-save": () => ({ id: "d1", updated_at: 1, revision: 1 }),
      "draft-publish": () => ({ artifact_id: "t9", post_id: "p1", version: 1 }),
    });
    const s = { client, sync: fakeSync(), shell: fakeShell() };
    await renderInApp(<CanvasScreen />, s);
    expect(await screen.findByText("Readable by 0 agent sessions once you publish.")).toBeTruthy();
    count = 1;
    await act(async () => s.sync.onChange.mock.calls.forEach(([f]) => f({ seq: 1, at: 1, kind: "access.changed" })));
    expect(await screen.findByText(/Readable by 1 agent session once/)).toBeTruthy();
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "Hello");
    count = 3;
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    expect(await screen.findByText(/3 agent sessions can read this now, not 1\./)).toBeTruthy();
    expect(client.call).not.toHaveBeenCalledWith("draft-publish", expect.anything());
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    await waitFor(() => expect(s.shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t9" }));
  });

  it("makes no draft of a canvas nobody changed when Publish stops because more can read it", async () => {
    let readers = 1;
    const client = fakeClient({
      "artifact-access": () => ({ readers }),
      drafts: () => ({ drafts: [], revisions: true }),
      "thread-view": () => ({ thread: { title: "Plan" }, posts: [{ seq: 1, summary: "v1", attachments: [] }] }),
    });
    const view = await renderInApp(<CanvasScreen artifactId="t1" />, { client });
    await screen.findByDisplayValue("v1");
    await screen.findByText(/Readable by 1 agent session once/);
    readers = 3;
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    await screen.findByText(/3 agent sessions can read this now/);
    await view.unmount();
    await act(async () => undefined);
    expect(client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
  });

  it("has no text box until the draft is here, and a new one for each text it did not type", async () => {
    let arrive: (d: object) => void = () => undefined;
    const client = fakeClient({ draft: () => new Promise((r) => (arrive = r)) });
    await renderInApp(<CanvasScreen draftId="d1" />, { client });
    expect(screen.queryByTestId("canvas-body")).toBeNull();
    expect(screen.queryByTestId("canvas-title")).toBeNull();
    expect(screen.getByText("Loading…")).toBeTruthy();
    await act(async () => arrive({ id: "d1", title: "Plan", body: "one", files: [], revision: 1 }));
    expect(screen.getByTestId("canvas-body").props.value).toBe("one");
  });

  it("opened without a connection, shows the draft once the connection is back", async () => {
    let down = true;
    const client = fakeClient({
      draft: () => {
        if (down) throw new ApiError("offline", "Can't reach the Cadenza server.", 0);
        return { id: "d1", title: "Plan", body: "one", files: [], revision: 1 };
      },
    });
    await renderInApp(<CanvasScreen draftId="d1" />, { client });
    expect(await screen.findByTestId("canvas-error")).toBeTruthy();
    expect(screen.queryByTestId("canvas-body")).toBeNull();
    down = false;
    await act(async () => {
      await jest.advanceTimersByTimeAsync(2000);
    });
    expect(screen.getByTestId("canvas-body").props.value).toBe("one");
    expect(screen.queryByTestId("canvas-error")).toBeNull();
  });

  it("wraps and prefixes with the toolbar, and previews the Markdown", async () => {
    await renderInApp(<CanvasScreen />, setup());
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "word");
    await fireEvent.press(screen.getByLabelText("Heading"));
    expect(screen.getByTestId("canvas-body").props.value).toBe("## word");
    await fireEvent.press(screen.getByLabelText("Bold"));
    expect(screen.getByTestId("canvas-body").props.value).toBe("## **bold**word");
    await fireEvent.press(screen.getByRole("tab", { name: "Preview" }));
    expect(screen.getByTestId("canvas-preview")).toBeTruthy();
    expect(screen.getByRole("header", { name: "boldword" })).toBeTruthy();
  });

  it("previews a Markdown table as rows of cells, not as a line of bars", async () => {
    await renderInApp(<CanvasScreen />, setup());
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "| a | b |\n|---|---|\n| 1 | 2 |");
    await fireEvent.press(screen.getByRole("tab", { name: "Preview" }));
    for (const cell of ["a", "b", "1", "2"]) expect(screen.getByText(cell)).toBeTruthy();
    expect(screen.queryByText(/\|/)).toBeNull();
  });

  it("Cancel saves what was typed and goes back; Discard draft throws it away", async () => {
    const s = setup();
    await renderInApp(<CanvasScreen />, s);
    await fireEvent.changeText(screen.getByTestId("canvas-title"), "Notes");
    await fireEvent.press(screen.getByTestId("canvas-cancel"));
    await waitFor(() => expect(s.shell.nav).toHaveBeenCalledWith({ type: "pop" }));
    expect(s.client.call).toHaveBeenCalledWith("draft-save", expect.anything());
    expect(s.shell.toast).toHaveBeenCalledWith("Draft saved");
    await fireEvent.press(screen.getByText("Discard draft"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("draft-discard", {
        params: { id: "d1" },
        query: { revision: 1 },
        signal: expect.anything(),
      }),
    );
    expect(screen.getByTestId("canvas-title").props.value).toBe("");
    expect(s.shell.nav).toHaveBeenCalledTimes(1); // Only Cancel leaves a never-published canvas.
  });

  it("keeps typing into a new draft when the draft was published elsewhere, and discards one that is gone", async () => {
    const gone = () => {
      throw new ApiError("not_found", "draft not found", 404);
    };
    const client = fakeClient({
      draft: (o) => {
        const { id } = (o as { params: { id: string } }).params;
        return id === "d1"
          ? { id, title: "Plan", body: "one", files: [], revision: 1 }
          : { id, title: "Plan", body: "typed after", files: [], revision: 1 };
      },
      "draft-save": (o) => ((o as { body: { id?: string } }).body.id === "d1" ? gone() : { id: "d2", updated_at: 2, revision: 1 }),
      "draft-discard": gone,
    });
    await renderInApp(<CanvasScreen draftId="d1" />, { client });
    await screen.findByDisplayValue("one");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "typed after");
    await act(async () => {
      jest.advanceTimersByTime(SAVE_AFTER_MS);
    });
    await waitFor(() =>
      expect(client.call).toHaveBeenLastCalledWith("draft-save", {
        body: {
          id: undefined,
          new_id: expect.any(String),
          artifact_id: undefined,
          title: "Plan",
          body: "typed after",
          files: [],
          revision: 0,
        },
        keepalive: true,
      }),
    );
    expect(screen.queryByTestId("canvas-error")).toBeNull();
    await fireEvent.press(screen.getByText("Discard draft"));
    await waitFor(() =>
      expect(client.call).toHaveBeenLastCalledWith("draft-discard", {
        params: { id: "d2" },
        query: { revision: 1 },
        signal: expect.anything(),
      }),
    );
    await waitFor(() => expect(screen.getByTestId("canvas-body").props.value).toBe(""));
  });

  /** The canvas t1 with your draft d1, which another device published before it started draft d9. */
  function behind(old: boolean) {
    const revision = old ? undefined : 4;
    const saved: Record<string, string> = {};
    let gone = false;
    const client = fakeClient({
      access: () => ({ level: 4, new_readers: 5 }),
      "artifact-access": () => ({ readers: 1 }),
      drafts: () => ({ drafts: [{ id: "d9", artifact_id: "t1", title: "Plan" }], revisions: old ? undefined : true }),
      draft: (o) => {
        const { id } = (o as { params: { id: string } }).params;
        if (id === "d9") return { id, artifact_id: "t1", title: "Plan", body: "from the browser", files: [], revision };
        if (gone) throw new ApiError("not_found", "draft not found", 404);
        gone = true;
        return { id, title: "Plan", body: "one", files: [], revision };
      },
      "draft-save": (o) => {
        const b = (o as { body: { id?: string; artifact_id?: string; body: string; revision?: number } }).body;
        if (b.id === "d1") throw new ApiError("not_found", "draft not found", 404);
        if (!old && b.artifact_id && b.revision !== revision) throw new ApiError("conflict", "changed somewhere else", 409);
        const id = b.id ?? (b.artifact_id ? "d9" : "d2");
        saved[id] = b.body;
        return { id, updated_at: 2, revision: revision && revision + 1 };
      },
      "draft-publish": () => ({ artifact_id: "t2", post_id: "p1", version: 1 }),
    });
    return { client, shell: fakeShell(), saved };
  }

  async function typeBehind(s: ReturnType<typeof behind>) {
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, s);
    await screen.findByDisplayValue("one");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "old phone");
    await act(async () => {
      jest.advanceTimersByTime(SAVE_AFTER_MS);
    });
    await screen.findByTestId("canvas-conflict");
    expect(s.saved).toEqual({});
    expect(screen.getByTestId("canvas-body").props.value).toBe("old phone");
  }

  describe.each([false, true])("with a newer draft made elsewhere (server before 0.3.2: %s)", (old) => {
    it("keeps the text apart from it, and publishes it as a new canvas only once you chose", async () => {
      const s = behind(old);
      await typeBehind(s);
      expect(screen.getByTestId("canvas-publish").props.accessibilityState.disabled).toBe(true);
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      expect(s.client.call).not.toHaveBeenCalledWith("draft-publish", expect.anything());
      expect(screen.getByText(/Readable by 1 agent session once/)).toBeTruthy();
      await fireEvent.press(screen.getByText("Keep both"));
      await waitFor(() => expect(screen.queryByTestId("canvas-conflict")).toBeNull());
      expect(await screen.findByText(/Readable by 5 agent sessions once/)).toBeTruthy(); // a new canvas's, not t1's
      expect(s.saved).toEqual({ d2: "old phone" });
    });

    it("replaces it when you say so", async () => {
      const s = behind(old);
      await typeBehind(s);
      await fireEvent.press(screen.getByText("Use this text"));
      await waitFor(() => expect(screen.queryByTestId("canvas-conflict")).toBeNull());
      expect(s.saved).toEqual({ d9: "old phone" });
    });
  });

  it("does not leave or say it saved when saving fails, unless you agree", async () => {
    const client = fakeClient({
      "draft-save": () => {
        throw new ApiError("unavailable", "down", 503);
      },
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen />, { client, shell });
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "typed offline");
    await act(async () => {
      jest.advanceTimersByTime(SAVE_AFTER_MS);
    });
    await fireEvent.press(screen.getByTestId("canvas-cancel"));
    expect(await screen.findByText("Leave without saving?")).toBeTruthy();
    expect(shell.nav).not.toHaveBeenCalled();
    expect(shell.toast).not.toHaveBeenCalled();
    expect(screen.getByTestId("canvas-body").props.value).toBe("typed offline");
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
  });

  it("saves what was just typed when you go back without Cancel", async () => {
    const s = setup();
    const view = await renderInApp(<CanvasScreen />, s);
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "one last line");
    await view.unmount();
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("draft-save", {
        body: expect.objectContaining({ body: "one last line" }),
        keepalive: true,
      }),
    );
  });

  it("previews attached images using the file cache", async () => {
    const file = { name: "x.png", type: "image/png", size: 1, sha256: "x" };
    const client = fakeClient({ draft: () => ({ id: "d1", title: "Plan", body: "![Photo](x.png)", files: [file] }) });
    await renderInApp(<CanvasScreen draftId="d1" />, { client });
    await screen.findByText("x.png");
    await fireEvent.press(screen.getByRole("tab", { name: "Preview" }));
    expect((await screen.findByLabelText("Photo")).props.source.uri).toBe("https://files.test/x");
  });

  it("takes a rename while saving the text typed here", async () => {
    const draft = { id: "d1", artifact_id: "t1", title: "Old", body: "first", files: [], revision: 1 };
    const client = fakeClient({
      draft: () => ({ ...draft }),
      "draft-save": (o) => {
        if ((o as { body: { revision: number } }).body.revision !== draft.revision) throw new ApiError("conflict", "changed", 409);
        return { id: "d1", updated_at: 1, revision: 3 };
      },
    });
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client });
    expect(screen.getByTestId("canvas-title").props.value).toBe("Old");
    Object.assign(draft, { title: "New", revision: 2 });
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "typed here");
    await act(async () => {
      jest.advanceTimersByTime(SAVE_AFTER_MS);
    });
    expect(screen.getByTestId("canvas-title").props.value).toBe("New");
    expect(client.call).toHaveBeenCalledWith("draft-save", {
      body: expect.objectContaining({ title: "New", body: "typed here", revision: 2 }),
      keepalive: true,
    });
  });

  it("keeps a rename with Use this text after Publish was refused", async () => {
    const draft = { id: "d1", artifact_id: "t1", title: "Old", body: "first", files: [], revision: 1 };
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      version: () => ({ features: [] }),
      draft: () => ({ ...draft }),
      "draft-save": (o) => {
        Object.assign(draft, (o as { body: object }).body);
        return { id: draft.id, updated_at: 1, revision: ++draft.revision };
      },
      "draft-publish": () => {
        draft.title = "New";
        draft.revision++;
        throw new ApiError("conflict", "changed", 409);
      },
    });
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client });
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "typed");
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    await fireEvent.press(await screen.findByText("Use this text"));
    expect(screen.getByTestId("canvas-title").props.value).toBe("New");
    expect(draft).toMatchObject({ title: "New", body: "typed", revision: 4 });
  });

  it("edits a published canvas: starts from its latest version and publishes the next", async () => {
    const client = fakeClient({
      drafts: () => ({ drafts: [], revisions: true }),
      "thread-view": () => ({
        thread: { title: "Plan" },
        posts: [
          { seq: 1, summary: "v1", attachments: [] },
          { seq: 2, summary: "v2", attachments: [] },
        ],
      }),
      "draft-save": () => ({ id: "d9", updated_at: 1, revision: 1, title: "Renamed elsewhere" }),
      "draft-publish": () => ({ artifact_id: "t1", post_id: "p3", version: 3 }),
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen artifactId="t1" />, { client, shell });
    expect(screen.getByRole("header", { name: "Edit canvas" })).toBeTruthy();
    await waitFor(() => expect(screen.getByTestId("canvas-body").props.value).toBe("v2"));
    expect(screen.getByText("Published version 2. Changes are a private draft until you publish.")).toBeTruthy();
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "v3");
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" }));
    expect(client.call).toHaveBeenCalledWith("draft-save", {
      body: {
        id: undefined,
        new_id: expect.any(String),
        artifact_id: "t1",
        title: "Plan",
        base_title: "Plan",
        body: "v3",
        files: [],
        revision: 0,
        base_version: 2,
      },
      keepalive: true,
    });
    expect(screen.getByTestId("canvas-title").props.value).toBe("Renamed elsewhere");
    expect(client.call).toHaveBeenCalledWith("draft-publish", expect.objectContaining({ query: { revision: 1, base_version: 2 } }));
    expect(shell.toast).toHaveBeenCalledWith("Published a new version");
  });

  /** The canvas t1 at version 1, on a server that keeps one draft of it, and an app that hears of changes. */
  function canvasServer() {
    const versions = ["v1"];
    const state = {
      draft: undefined as { id: string; artifact_id?: string; body: string; base_version?: number; revision: number } | undefined,
      publishing: undefined as Promise<void> | undefined,
      by: undefined as object | undefined,
      readers: 1,
      down: false,
      drafts: 0,
    };
    const gone = () => new ApiError("not_found", "draft not found", 404);
    const client = fakeClient({
      "artifact-access": () => ({ readers: state.readers }),
      access: () => ({ level: 4, new_readers: 1 }),
      drafts: () => ({
        drafts: state.draft?.artifact_id ? [{ id: state.draft.id, artifact_id: "t1", title: "Plan" }] : [],
        revisions: true,
      }),
      draft: () => {
        if (!state.draft) throw gone();
        return { title: "Plan", files: [], ...state.draft };
      },
      "thread-view": () => ({
        thread: { title: "Plan" },
        posts: versions.map((summary, i) => ({ seq: i + 1, summary, attachments: [], made_by: state.by })),
      }),
      "draft-save": (o) => {
        if (state.down) throw new ApiError("offline", "Can't reach the server", 0);
        const { id, ...body } = (o as { body: { id?: string; artifact_id?: string; body: string; base_version?: number } }).body;
        if (id && id !== state.draft?.id) throw gone();
        const saved = { ...body, id: id ?? `d${++state.drafts}`, revision: (state.draft?.revision ?? 0) + 1 };
        state.draft = saved;
        return { id: saved.id, updated_at: 1, revision: saved.revision };
      },
      "draft-publish": async (o) => {
        const { signal } = o as { signal?: AbortSignal };
        await Promise.race([
          state.publishing,
          new Promise((_, fail) => signal?.addEventListener("abort", () => fail(new Error("aborted")))),
        ]);
        const { base_version } = (o as { query: { base_version?: number } }).query;
        if (base_version && base_version !== versions.length) throw new ApiError("conflict", "newer version", 409, undefined, "t1");
        return { artifact_id: "t1", post_id: "p3", version: versions.push(state.draft?.body ?? "") };
      },
      "draft-discard": (o) => {
        if (state.down) throw new ApiError("offline", "Can't reach the server", 0);
        if ((o as { params: { id: string } }).params.id === state.draft?.id) state.draft = undefined;
      },
    });
    const shell = fakeShell();
    const sync = fakeSync();
    const heard = new Set<(e?: ChangeEvent) => void>();
    sync.onChange.mockImplementation((f) => {
      heard.add(f);
      return () => heard.delete(f);
    });
    /** The app hears of a change; without one, that it was away and caught up. */
    const hears = (e?: ChangeEvent) => act(async () => heard.forEach((f) => f(e)));
    const open = () => renderInApp(<CanvasScreen artifactId="t1" />, { client, shell, sync });
    return { versions, state, shell, client, open, hears };
  }
  const arrived = { seq: 9, kind: "post.added", thread: "t1", at: 1 } as ChangeEvent;
  const type = (text: string) => fireEvent.changeText(screen.getByTestId("canvas-body"), text);
  const publish = () => fireEvent.press(screen.getByTestId("canvas-publish"));
  const pause = () => act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
  const scrolls = (node: { type: unknown; parent: unknown } | null): boolean =>
    !!node && (node.type === "RCTScrollView" || scrolls(node.parent as typeof node));

  describe("when a newer version was added since the editor opened", () => {
    const added = "Codex on vm-03 added version 2. Your text is still here.";

    /** Opened at version 1 and typed into; then Codex adds version 2, which this app has not heard of. */
    async function behind() {
      const s = canvasServer();
      const view = await s.open();
      await screen.findByDisplayValue("v1");
      s.versions.push("codex");
      s.state.by = { kind: "agent", agent: "codex", machine: "vm-03" };
      await type("phone");
      return { ...s, view };
    }

    /** As behind, and the person was asked at Publish. */
    async function asked() {
      const s = await behind();
      await publish();
      await screen.findByText(added);
      expect(s.versions).toEqual(["v1", "codex"]);
      return s;
    }

    it("asks at Publish, with who added it, also when that saved the text for the first time", async () => {
      const { state } = await asked();
      expect(state.draft).toMatchObject({ body: "phone", base_version: 1 });
      expect(screen.getByTestId("canvas-publish").props.accessibilityState.disabled).toBe(true);
      expect(screen.queryByTestId("canvas-stopped")).toBeNull();
      for (const c of ["Keep both", "Use this text", "Use the other text"]) expect(screen.getByText(c)).toBeTruthy();
    });

    it("asks above the text, however long that is, and says it to VoiceOver", async () => {
      const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions").mockImplementation(() => undefined);
      say.mockClear();
      await asked();
      expect(scrolls(screen.getByTestId("canvas-body"))).toBe(true);
      expect(scrolls(screen.getByText(added))).toBe(false);
      expect(say.mock.calls).toEqual([[added, { queue: true }]]);
    });

    it.each([
      ["when it arrives", arrived],
      ["when you published or put back a version somewhere else", { ...arrived, kind: "artifact.published" }],
      ["when the app was away and caught up", undefined],
    ])("asks at once %s, and goes on saving", async (_, event) => {
      const { hears, state, versions } = await behind();
      await hears(event);
      expect(await screen.findByText(added)).toBeTruthy();
      await type("phone, more");
      await pause();
      expect(state.draft).toMatchObject({ body: "phone, more", base_version: 1 });
      expect(screen.getByText(added)).toBeTruthy();
      expect(versions).toEqual(["v1", "codex"]);
    });

    it("does not look for changes of another artifact", async () => {
      const { hears, client } = await behind();
      const looks = () => client.call.mock.calls.filter(([name]) => name === "thread-view").length;
      const before = looks();
      await hears({ ...arrived, thread: "t2" });
      expect(looks()).toBe(before);
    });

    it("asks when a draft from before it is opened", async () => {
      const { open, view } = await behind();
      await pause();
      await view.unmount();
      await open();
      expect(await screen.findByText(added)).toBeTruthy();
      expect(screen.getByDisplayValue("phone")).toBeTruthy();
    });

    it("shows it when nothing was written, and says so", async () => {
      const { open, hears, versions, shell, state } = canvasServer();
      await open();
      await screen.findByDisplayValue("v1");
      versions.push("web");
      await hears(arrived);
      expect(await screen.findByDisplayValue("web")).toBeTruthy();
      expect(shell.toast).toHaveBeenCalledWith("Version 2 was published somewhere else. You see it now.");
      expect(screen.queryByTestId("canvas-conflict")).toBeNull();
      expect(screen.queryByText(/Published version 1/)).toBeNull();
      expect(state.draft).toBeUndefined();
    });

    it("Use this text: the next Publish adds it after the other version", async () => {
      const { versions, state, shell } = await asked();
      await fireEvent.press(screen.getByText("Use this text"));
      await waitFor(() => expect(state.draft?.base_version).toBe(2));
      expect(screen.queryByTestId("canvas-conflict")).toBeNull();
      await publish();
      await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" }));
      expect(versions).toEqual(["v1", "codex", "phone"]);
    });

    it("Use the other text: shows it, and this text's draft is gone", async () => {
      const { versions, state } = await asked();
      await fireEvent.press(screen.getByText("Use the other text"));
      expect(await screen.findByDisplayValue("codex")).toBeTruthy();
      expect(state.draft).toBeUndefined();
      expect(screen.queryByTestId("canvas-conflict")).toBeNull();
      expect(screen.queryByText("Discard draft")).toBeNull();
      expect(versions).toEqual(["v1", "codex"]);
    });

    it("Use the other text: a file whose upload ends meanwhile is not added to the text being thrown away", async () => {
      const { state, client } = await asked();
      let picked!: (files: never[]) => void;
      let answer!: () => void;
      jest.mocked(pickFiles).mockResolvedValue([]);
      jest.mocked(readFiles).mockReturnValue(new Promise((r) => (picked = r)));
      jest.mocked(uploadFiles).mockResolvedValue([{ sha256: "f1", name: "late.txt", type: "text/plain", size: 1 }]);
      await fireEvent.press(screen.getByTestId("canvas-attach"));
      const call = client.call.getMockImplementation()!;
      client.call.mockImplementation(async (name, o) => {
        if (name === "draft-discard") await new Promise<void>((r) => (answer = r));
        return call(name, o);
      });
      await fireEvent.press(screen.getByText("Use the other text"));
      await waitFor(() => expect(answer).toBeTruthy());
      await act(async () => picked([{ name: "late.txt", type: "text/plain", data: { size: 1 } }] as never[]));
      expect(uploadFiles).toHaveBeenCalled();
      const saves = () => client.call.mock.calls.filter(([name]) => name === "draft-save").length;
      const before = saves();
      await pause();
      expect(saves()).toBe(before);
      await act(async () => answer());
      expect(await screen.findByDisplayValue("codex")).toBeTruthy();
      expect(screen.queryByText("late.txt")).toBeNull();
      expect(state.draft).toBeUndefined();
    });

    it("Use the other text: keeps this text and the question when its draft can't be discarded", async () => {
      const { state } = await asked();
      state.down = true;
      await fireEvent.press(screen.getByText("Use the other text"));
      expect(await screen.findByText(/Can't reach the server/)).toBeTruthy();
      expect(screen.getByDisplayValue("phone")).toBeTruthy();
      expect(screen.getByText(added)).toBeTruthy();
      expect(state.draft?.body).toBe("phone");
    });

    it("Keep both: this text is a new canvas's draft", async () => {
      const { versions, state, shell } = await asked();
      await fireEvent.press(screen.getByText("Keep both"));
      await waitFor(() => expect(state.draft).toMatchObject({ id: "d2", artifact_id: undefined, body: "phone" }));
      expect(shell.toast).toHaveBeenCalledWith("Your text is a new draft. The other one is unchanged.");
      expect(screen.getByRole("header", { name: "New canvas" })).toBeTruthy();
      expect(versions).toEqual(["v1", "codex"]);
    });

    it.each(["Use this text", "Keep both"])("%s: the text is saved on leaving when saving it failed", async (choice) => {
      const { state, view } = await asked();
      state.down = true;
      await fireEvent.press(screen.getByText(choice));
      expect(await screen.findByText(/Can't reach the server/)).toBeTruthy();
      state.down = false;
      const { revision } = state.draft!;
      await view.unmount();
      await waitFor(() => expect(state.draft).toMatchObject({ body: "phone", revision: revision + 1 }));
    });

    it("Cancel keeps the draft while the question waits", async () => {
      const { shell, state } = await asked();
      await fireEvent.press(screen.getByTestId("canvas-cancel"));
      await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "pop" }));
      expect(screen.queryByText("Leave without saving?")).toBeNull();
      expect(state.draft).toMatchObject({ body: "phone", base_version: 1 });
    });
  });

  describe("when Publish stops", () => {
    const message = /saved as a new draft of this canvas/;

    /** Typed into, and the draft was discarded somewhere else: the text goes to a new one, and Publish says so first. */
    async function moved() {
      const s = canvasServer();
      await s.open();
      await screen.findByDisplayValue("v1");
      await type("phone");
      await pause();
      s.state.draft = undefined;
      return s;
    }

    it("says why above the text and to VoiceOver, and publishes when asked again", async () => {
      const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions").mockImplementation(() => undefined);
      say.mockClear();
      const { versions } = await moved();
      await publish();
      expect(scrolls(await screen.findByText(message))).toBe(false);
      expect(say).toHaveBeenCalledTimes(1);
      expect(say).toHaveBeenCalledWith(expect.stringMatching(message), { queue: true });
      expect(versions).toEqual(["v1"]);
      await publish();
      await waitFor(() => expect(versions).toEqual(["v1", "phone"]));
    });

    it.each([
      ["more agents can read it now", { readers: 3 }, /3 agent sessions can read this now, not 1\./],
      ["the save before it failed", { down: true }, /Can't reach the server/],
    ])("shows beside the button, in place of the older message, that %s", async (_, change, why) => {
      const { versions, state } = await moved();
      await publish();
      await screen.findByText(message);
      Object.assign(state, change);
      await publish();
      // The only place: getByText fails when it is there twice.
      expect(scrolls(await screen.findByText(why))).toBe(false);
      expect(screen.queryByText(message)).toBeNull();
      expect(versions).toEqual(["v1"]);
      state.down = false;
      await publish();
      await waitFor(() => expect(versions).toEqual(["v1", "phone"]));
    });

    it("counts the message as seen only once the person is back in the app", async () => {
      const { versions } = await moved();
      const listen = jest.spyOn(AppState, "addEventListener");
      const before = listen.mock.calls.length;
      AppState.currentState = "background";
      await publish();
      await screen.findByText(message);
      await publish();
      await screen.findByText(message);
      expect(versions).toEqual(["v1"]);
      AppState.currentState = "active";
      const removed = (i: number) => jest.mocked(listen.mock.results[i]!.value as { remove: () => void }).remove.mock.calls.length > 0;
      const heard = listen.mock.calls.flatMap(([, f], i) => (i < before || removed(i) ? [] : [f as (state: string) => void]));
      await act(async () => heard.forEach((f) => f("active")));
      await publish();
      await waitFor(() => expect(versions).toEqual(["v1", "phone"]));
    });

    it("keeps the message while what is typed next is saved", async () => {
      const { versions } = await moved();
      await publish();
      await screen.findByText(message);
      await type("phone, more");
      await pause();
      expect(screen.getByText(message)).toBeTruthy();
      await publish();
      await waitFor(() => expect(versions).toEqual(["v1", "phone, more"]));
      expect(screen.queryByText(message)).toBeNull();
    });

    it("unlocks the text and says so when a publish gets no answer", async () => {
      const { state, open } = canvasServer();
      await open();
      await screen.findByDisplayValue("v1");
      await type("phone");
      state.publishing = new Promise(() => undefined);
      await publish();
      await act(async () => jest.advanceTimersByTime(29_000));
      expect(screen.getByTestId("canvas-body").props.editable).toBe(false);
      await act(async () => jest.advanceTimersByTime(1_000));
      expect(await screen.findByText(/server didn't answer/)).toBeTruthy();
      expect(screen.getByTestId("canvas-body").props.editable).toBe(true);
    });

    it("locks the text while it publishes", async () => {
      const { state, open } = canvasServer();
      await open();
      await screen.findByDisplayValue("v1");
      await type("phone");
      let refuse: () => void = () => undefined;
      state.publishing = new Promise((_, fail) => (refuse = () => fail(new ApiError("offline", "Can't reach the server", 0))));
      await publish();
      const locked = () => [
        ...["canvas-title", "canvas-body"].map((id) => screen.getByTestId(id).props.editable === false),
        ...["Heading", "Take a photo", "Attach files"].map((l) => screen.getByLabelText(l).props.accessibilityState?.disabled === true),
      ];
      expect(locked()).toEqual([true, true, true, true, true]);
      await act(async () => refuse());
      expect(await screen.findByText(/Can't reach the server/)).toBeTruthy();
      expect(locked()).toEqual([false, false, false, false, false]);
    });
  });

  it("stops when the canvas was deleted meanwhile, says it is a new one now, and publishes it when asked again", async () => {
    const client = fakeClient({
      access: () => ({ level: 4, new_readers: 5 }),
      "artifact-access": () => ({ readers: 1 }),
      draft: () => ({ id: "d1", artifact_id: "t1", title: "Plan", body: "v2", files: [], revision: 1 }),
      "draft-save": (o) => {
        const { body } = o as { body: { id?: string; artifact_id?: string } };
        if (body.id === "d1" || body.artifact_id) throw new ApiError("not_found", "not found", 404);
        return { id: "d2", updated_at: 1, revision: 1 };
      },
      "draft-publish": () => ({ artifact_id: "t2", post_id: "p1", version: 1 }),
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("v2");
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    expect(await screen.findByText(/saved as a new canvas, not published yet.*Readable by 5 agent sessions/)).toBeTruthy();
    expect(client.call).not.toHaveBeenCalledWith("draft-publish", expect.anything());
    expect(screen.getByRole("header", { name: "New canvas" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t2" }));
  });

  /** A draft open here and in a browser, where it was saved again after this screen loaded it. */
  async function changedElsewhere() {
    const theirs = { id: "d1", title: "Plan", body: "from the browser", files: [], revision: 2 };
    const saves: { id?: string; body: string; revision?: number }[] = [];
    let opened = false;
    const client = fakeClient({
      draft: () => {
        if (opened) return theirs;
        opened = true;
        return { ...theirs, body: "one", revision: 1 };
      },
      "draft-save": (o) => {
        const { body } = o as { body: (typeof saves)[number] };
        if (body.id && body.revision !== 2) throw new ApiError("conflict", "changed somewhere else", 409);
        saves.push(body);
        return { id: body.id ?? "d2", updated_at: 2, revision: 3 };
      },
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("one");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "from the phone");
    await act(async () => {
      jest.advanceTimersByTime(SAVE_AFTER_MS);
    });
    await screen.findByTestId("canvas-conflict");
    expect(saves).toEqual([]);
    return { saves, shell, client };
  }

  it("asks which text to keep when the draft was changed elsewhere, and replaces nothing before that", async () => {
    const { saves } = await changedElsewhere();
    expect(screen.getByTestId("canvas-publish").props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByText("Keep both"));
    await waitFor(() => expect(saves).toMatchObject([{ body: "from the phone" }]));
    expect(saves[0]?.id).toBeUndefined();
    await waitFor(() => expect(screen.queryByTestId("canvas-conflict")).toBeNull());
  });

  it("shows the other text on request", async () => {
    const { saves } = await changedElsewhere();
    await fireEvent.press(screen.getByText("Use the other text"));
    expect(await screen.findByDisplayValue("from the browser")).toBeTruthy();
    expect(saves).toEqual([]);
  });

  it("stays on Cancel while the text waits for a choice, and asks again when you left and came back", async () => {
    const { shell, client } = await changedElsewhere();
    await fireEvent.press(screen.getByTestId("canvas-cancel"));
    expect(await screen.findByText("Leave without saving?")).toBeTruthy();
    expect(shell.nav).not.toHaveBeenCalled();
    expect(shell.toast).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
    await screen.unmount();
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Draft not saved — open the canvas again to retry."));
    await renderInApp(<CanvasScreen draftId="d1" />, { client, shell });
    expect(await screen.findByDisplayValue("from the phone")).toBeTruthy();
    expect(screen.getByText("Keep both")).toBeTruthy();
  });

  /** Types into a new canvas while the server is down, and leaves with the back gesture. */
  async function leftUnsaved() {
    const saves: string[] = [];
    const state = { down: true };
    const client = fakeClient({
      drafts: () => ({ drafts: [], revisions: true }),
      "draft-save": (o) => {
        if (state.down) throw new ApiError("offline", "down", 0);
        saves.push((o as { body: { body: string } }).body.body);
        return { id: "d1", updated_at: 1, revision: 1 };
      },
    });
    const shell = fakeShell();
    const view = await renderInApp(<CanvasScreen />, { client, shell });
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "typed offline");
    await view.unmount();
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith(expect.stringMatching(/not saved/)));
    state.down = false;
    return { client, saves, shell };
  }

  it("shows text that could not be saved when the canvas is opened again, and saves it", async () => {
    const { client, saves, shell } = await leftUnsaved();
    await renderInApp(<CanvasScreen />, { client, shell });
    expect(await screen.findByDisplayValue("typed offline")).toBeTruthy();
    await waitFor(() => expect(saves).toEqual(["typed offline"]));
    expect(screen.queryByTestId("canvas-error")).toBeNull();
    // Saved, it is the server's: the phone keeps nothing.
    expect(unsavedCanvases.waiting(unsavedCanvases.owner("src1"), client)).toEqual([]);
  });

  /** A new canvas typed into while the server is down, and the connection coming back. */
  async function typedOffline() {
    const state = { down: true, connection: "offline" };
    const heard = new Set<() => void>();
    const sync = {
      ...fakeSync(),
      getState: () => state,
      subscribe: (f: () => void) => {
        heard.add(f);
        return () => void heard.delete(f);
      },
    } as unknown as ReturnType<typeof fakeSync>;
    const save = jest.fn(() => {
      if (state.down) throw new ApiError("offline", "down", 0);
      return { id: "d1", updated_at: 1, revision: 1 };
    });
    const client = fakeClient({ drafts: () => ({ drafts: [], revisions: true }), "draft-save": save, "draft-discard": () => undefined });
    await renderInApp(<CanvasScreen />, { client, sync });
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "typed offline");
    await act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
    expect(await screen.findByTestId("canvas-error")).toBeTruthy();
    const kept = () => unsavedOnPhone("src1");
    return {
      save,
      kept,
      async back() {
        state.down = false;
        state.connection = "polling";
        await act(async () => heard.forEach((f) => f()));
      },
    };
  }

  it("saves itself when the connection is back, and is on the phone until then", async () => {
    const s = await typedOffline();
    expect(s.kept()).toEqual(["typed offline"]);
    expect(s.save).toHaveBeenCalledTimes(1);
    await s.back();
    expect(s.save).toHaveBeenCalledTimes(2);
    expect(screen.queryByTestId("canvas-error")).toBeNull();
    expect(s.kept()).toEqual([]);
  });

  it("puts what was just typed on the phone when the app goes to the background", async () => {
    const s = await typedOffline();
    const listen = jest.spyOn(AppState, "addEventListener");
    await screen.unmount();
    await renderInApp(<CanvasScreen draftId="d5" />, {
      client: fakeClient({
        draft: () => ({ id: "d5", title: "", body: "one", files: [], revision: 1 }),
        "draft-save": () => new Promise(() => undefined),
      }),
    });
    await screen.findByDisplayValue("one");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "one last line");
    const heard = listen.mock.calls.filter(([kind]) => kind === "change").at(-1)?.[1] as (state: string) => void;
    await act(async () => heard("background"));
    expect(s.kept()).toContain("one last line");
  });

  it("neither shows nor sends it to someone else who signed in since", async () => {
    const { client, saves, shell } = await leftUnsaved();
    forgetUnsavedCanvases("src1");
    await renderInApp(<CanvasScreen />, { client, shell });
    expect(screen.getByTestId("canvas-body").props.value).toBe("");
    expect(saves).toEqual([]);
  });

  it("sends nothing from an editor still open when someone else signs in", async () => {
    const s = setup();
    const view = await renderInApp(<CanvasScreen />, s);
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "the last person's words");
    forgetUnsavedCanvases("src1");
    await view.unmount();
    await act(async () => undefined);
    expect(s.client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
  });

  it("saves when the app goes to the background", async () => {
    const listen = jest.spyOn(AppState, "addEventListener");
    const s = setup();
    await renderInApp(<CanvasScreen />, s);
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "one last line");
    const heard = listen.mock.calls.filter(([kind]) => kind === "change").at(-1)?.[1] as (state: string) => void;
    await act(async () => heard("background"));
    expect(s.client.call).toHaveBeenCalledWith("draft-save", { body: expect.objectContaining({ body: "one last line" }), keepalive: true });
    listen.mockRestore();
  });
});

it("text is on the phone while the save made on leaving waits for its answer", async () => {
  jest.spyOn(AppState, "addEventListener").mockReturnValue({ remove: jest.fn() } as never);
  const save = jest.fn(() => new Promise<never>(() => undefined));
  await renderInApp(<CanvasScreen />, { client: fakeClient({ "draft-save": save }) });
  await fireEvent.changeText(screen.getByTestId("canvas-body"), "last line");
  await screen.unmount();
  jest.restoreAllMocks();
  expect(save).toHaveBeenCalledTimes(1);
  expect(unsavedOnPhone("src1")).toContain("last line");
  await forgetUnsavedCanvases("src1");
});
