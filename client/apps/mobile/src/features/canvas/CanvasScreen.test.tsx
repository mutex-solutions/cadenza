import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { AccessibilityInfo, AppState } from "react-native";
import { fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { CanvasScreen } from "./CanvasScreen";
import { unsavedCanvases } from "./unsavedCanvases";
import { SAVE_AFTER_MS } from "./useCanvasDraft";
import { screenReaderProblems } from "../../test/a11y";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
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
    unsavedCanvases.forget();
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
    await act(async () => s.sync.onChange.mock.lastCall?.[0]({ seq: 1, at: 1, kind: "access.changed" }));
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
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("draft-discard", { params: { id: "d1" }, query: { revision: 1 } }));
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
    await waitFor(() => expect(client.call).toHaveBeenLastCalledWith("draft-discard", { params: { id: "d2" }, query: { revision: 1 } }));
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
      "draft-save": () => ({ id: "d9", updated_at: 1, revision: 1 }),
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
        body: "v3",
        files: [],
        revision: 0,
        base_version: 2,
      },
      keepalive: true,
    });
    expect(shell.toast).toHaveBeenCalledWith("Published a new version");
  });

  it("returns to the published canvas after Discard, without saving the pending edit on leaving", async () => {
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      drafts: () => ({ drafts: [{ id: "d1", artifact_id: "t1" }], revisions: true }),
      draft: () => ({ id: "d1", artifact_id: "t1", title: "Plan", body: "saved draft", files: [], revision: 1, base_version: 1 }),
      "draft-discard": () => undefined,
    });
    const shell = fakeShell();
    const view = await renderInApp(<CanvasScreen artifactId="t1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "pending edit");
    await fireEvent.press(screen.getByText("Discard draft"));
    expect(client.call).toHaveBeenCalledWith("draft-discard", { params: { id: "d1" }, query: { revision: 1 } });
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" });
    await view.unmount();
    await act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
    expect(client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
  });

  it("waits for the save on its way before Discard and sends no more saves if the app goes to the background", async () => {
    const listen = jest.spyOn(AppState, "addEventListener");
    let finishSave: () => void = () => undefined;
    const saving = new Promise<void>((resolve) => (finishSave = resolve));
    const draft = { id: "d1", artifact_id: "t1", title: "Plan", body: "saved draft", files: [], revision: 1 };
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => ({ ...draft }),
      "draft-save": async (o) => {
        await saving;
        draft.body = (o as { body: { body: string } }).body.body;
        return { id: draft.id, updated_at: 2, revision: ++draft.revision };
      },
      "draft-discard": () => undefined,
    });
    const shell = fakeShell();
    const view = await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "saving now");
    await act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
    expect(client.call).toHaveBeenCalledWith(
      "draft-save",
      expect.objectContaining({ body: expect.objectContaining({ body: "saving now" }) }),
    );
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "still typing");
    await fireEvent.press(screen.getByText("Discard draft"));
    expect(client.call).not.toHaveBeenCalledWith("draft-discard", expect.anything());
    const heard = listen.mock.calls.filter(([kind]) => kind === "change").at(-1)?.[1] as (state: string) => void;
    await act(async () => heard("background"));
    await act(async () => finishSave());
    expect(client.call).toHaveBeenCalledWith("draft-discard", { params: { id: "d1" }, query: { revision: 2 } });
    await view.unmount();
    expect(client.call.mock.calls.filter(([name]) => name === "draft-save")).toHaveLength(1);
  });

  it.each([
    ["offline", "Can't reach the server", 0],
    ["unavailable", "Server unavailable", 503],
  ])("keeps the published canvas editor and its text open when Discard fails (%s)", async (kind, reason, status) => {
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => ({ id: "d1", artifact_id: "t1", title: "Plan", body: "saved draft", files: [], revision: 1 }),
      "draft-discard": () => {
        throw new ApiError(kind, reason, status);
      },
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "still typing");
    await fireEvent.press(screen.getByText("Discard draft"));
    expect(await screen.findByText(`Draft not discarded — ${reason}.`)).toBeTruthy();
    expect(screen.getByDisplayValue("still typing")).toBeTruthy();
    expect(shell.nav).not.toHaveBeenCalled();
    expect(screen.getByText("Discard draft")).toBeTruthy();
  });

  it("returns to the published canvas when the draft was already discarded elsewhere", async () => {
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => ({ id: "d1", artifact_id: "t1", title: "Plan", body: "saved draft", files: [], revision: 1 }),
      "draft-discard": () => {
        throw new ApiError("not_found", "draft not found", 404);
      },
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.press(screen.getByText("Discard draft"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" });
    expect(screen.queryByTestId("canvas-error")).toBeNull();
    expect(client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
  });

  it("does not recreate a draft that another device discarded while a save was on its way", async () => {
    let rejectSave: (reason: Error) => void = () => undefined;
    const saving = new Promise((_, reject) => (rejectSave = reject));
    const gone = new ApiError("not_found", "draft not found", 404);
    let discarded = false;
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => {
        if (discarded) throw gone;
        return { id: "d1", artifact_id: "t1", title: "Plan", body: "saved draft", files: [], revision: 1 };
      },
      "draft-save": (o) => ((o as { body: { id?: string } }).body.id ? saving : { id: "d2", updated_at: 2, revision: 1 }),
      "draft-discard": () => undefined,
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "phone edit");
    await act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
    await fireEvent.press(screen.getByText("Discard draft"));
    discarded = true;
    await act(async () => rejectSave(gone));
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" });
    expect(client.call.mock.calls.filter(([name]) => name === "draft-save")).toHaveLength(1);
  });

  it("does not reopen the canvas when Discard finishes after the person already went back", async () => {
    let finishDiscard: () => void = () => undefined;
    const deleting = new Promise<void>((resolve) => (finishDiscard = resolve));
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => ({ id: "d1", artifact_id: "t1", title: "Plan", body: "saved draft", files: [], revision: 1 }),
      "draft-discard": () => deleting,
    });
    const shell = fakeShell();
    const view = await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "phone edit");
    await fireEvent.press(screen.getByText("Discard draft"));
    await view.unmount();
    await act(async () => finishDiscard());
    expect(shell.nav).not.toHaveBeenCalled();
    expect(client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
  });

  describe("when a newer version was published elsewhere since the editor opened", () => {
    /** The canvas t1, open here at v1, with a version published elsewhere since. */
    async function behind() {
      const versions = ["v1"];
      let draft: { body: string; base_version?: number } | undefined;
      const state = { publishing: undefined as Promise<void> | undefined, readers: 1, down: false };
      const client = fakeClient({
        "artifact-access": () => ({ readers: state.readers }),
        drafts: () => ({ drafts: draft ? [{ id: "d9", artifact_id: "t1", title: "Plan" }] : [], revisions: true }),
        draft: () => ({ id: "d9", artifact_id: "t1", title: "Plan", files: [], revision: 1, ...draft }),
        "thread-view": () => ({
          thread: { title: "Plan" },
          posts: versions.map((summary, i) => ({ seq: i + 1, summary, attachments: [] })),
        }),
        "draft-save": (o) => {
          if (state.down) throw new ApiError("offline", "Can't reach the server", 0);
          draft = { ...draft, ...(o as { body: { body: string; base_version?: number } }).body };
          return { id: "d9", updated_at: 1, revision: 1 };
        },
        "draft-publish": async (o) => {
          const { signal } = o as { signal?: AbortSignal };
          await Promise.race([
            state.publishing,
            new Promise((_, fail) => signal?.addEventListener("abort", () => fail(new Error("aborted")))),
          ]);
          const { base_version } = (o as { query: { base_version?: number } }).query;
          if (base_version && base_version !== versions.length) throw new ApiError("conflict", "newer version", 409, undefined, "t1");
          return { artifact_id: "t1", post_id: "p3", version: versions.push(draft?.body ?? "") };
        },
        "draft-discard": () => {
          draft = undefined;
        },
      });
      const shell = fakeShell();
      const open = () => renderInApp(<CanvasScreen artifactId="t1" />, { client, shell });
      const view = await open();
      await screen.findByDisplayValue("v1");
      versions.push("web");
      await fireEvent.changeText(screen.getByTestId("canvas-body"), "phone");
      return { versions, state, shell, open, view };
    }
    const message = /published.*somewhere else.*Look at the latest version/;
    const scrolls = (node: { type: unknown; parent: unknown } | null): boolean =>
      !!node && (node.type === "RCTScrollView" || scrolls(node.parent as typeof node));

    it("stops once, and not again after leaving to look at it", async () => {
      const { versions, shell, open, view } = await behind();
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      expect(await screen.findByText(message)).toBeTruthy();
      expect(versions).toEqual(["v1", "web"]);
      await view.unmount();
      await open();
      await screen.findByDisplayValue("phone");
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" }));
      expect(versions).toEqual(["v1", "web", "phone"]);
    });

    it("stops again when the person left before the message was on the screen", async () => {
      const { versions, state, open, view } = await behind();
      let refuse: () => void = () => undefined;
      state.publishing = new Promise((r) => (refuse = r));
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await fireEvent.press(screen.getByTestId("canvas-cancel"));
      await view.unmount();
      await act(async () => refuse());
      await open();
      await screen.findByDisplayValue("phone");
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      expect(await screen.findByText(message)).toBeTruthy();
      expect(versions).toEqual(["v1", "web"]);
    });

    it("shows it above the text, however long that is, and says it to VoiceOver", async () => {
      const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions").mockImplementation(() => undefined);
      say.mockClear();
      await behind();
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      expect(scrolls(screen.getByTestId("canvas-body"))).toBe(true);
      expect(scrolls(await screen.findByText(message))).toBe(false);
      expect(say).toHaveBeenCalledTimes(1);
      expect(say).toHaveBeenCalledWith(expect.stringMatching(message), { queue: true });
    });

    it.each([
      ["more agents can read it now", { readers: 3 }, /3 agent sessions can read this now, not 1\./],
      ["the save before it failed", { down: true }, /Can't reach the server/],
    ])("shows beside the button, in place of the older message, that %s", async (_, change, why) => {
      const { versions, state } = await behind();
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await screen.findByText(message);
      Object.assign(state, change);
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      // The only place: getByText fails when it is there twice.
      expect(scrolls(await screen.findByText(why))).toBe(false);
      expect(screen.queryByText(message)).toBeNull();
      expect(versions).toEqual(["v1", "web"]);
      state.down = false;
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await waitFor(() => expect(versions).toEqual(["v1", "web", "phone"]));
    });

    it("stops again for the newer version when another reason took the message's place before it was seen", async () => {
      const { versions, state, back } = await refusedInTheBackground();
      state.readers = 3;
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await screen.findByText(/3 agent sessions can read this now/);
      await back();
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      expect(await screen.findByText(message)).toBeTruthy();
      expect(versions).toEqual(["v1", "web"]);
    });

    /** Publishes, and the refusal arrives while another app is in front. */
    async function refusedInTheBackground() {
      const s = await behind();
      const listen = jest.spyOn(AppState, "addEventListener");
      const before = listen.mock.calls.length;
      AppState.currentState = "background";
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await screen.findByText(message);
      const back = async () => {
        AppState.currentState = "active";
        const removed = (i: number) => jest.mocked(listen.mock.results[i]!.value as { remove: () => void }).remove.mock.calls.length > 0;
        const heard = listen.mock.calls.flatMap(([, f], i) => (i < before || removed(i) ? [] : [f as (state: string) => void]));
        await act(async () => heard.forEach((f) => f("active")));
      };
      return { ...s, back };
    }

    it.each([
      ["stops again when the app was closed before the person came back to it", false, ["v1", "web"]],
      ["counts the message as seen once the person comes back to the app", true, ["v1", "web", "phone"]],
    ])("%s", async (_, cameBack, want) => {
      const { versions, open, view, back } = await refusedInTheBackground();
      if (cameBack) await back();
      await view.unmount();
      AppState.currentState = "active";
      await open();
      await screen.findByDisplayValue("phone");
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      if (!cameBack) expect(await screen.findByText(message)).toBeTruthy();
      await waitFor(() => expect(versions).toEqual(want));
    });

    it("unlocks the text and says so when a publish gets no answer", async () => {
      const { state } = await behind();
      state.publishing = new Promise(() => undefined);
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await act(async () => {
        jest.advanceTimersByTime(29_000);
      });
      expect(screen.getByTestId("canvas-body").props.editable).toBe(false);
      await act(async () => {
        jest.advanceTimersByTime(1_000);
      });
      expect(await screen.findByText(/server didn't answer/)).toBeTruthy();
      expect(screen.getByTestId("canvas-body").props.editable).toBe(true);
    });

    it("locks the text while it publishes", async () => {
      const { state } = await behind();
      let refuse: () => void = () => undefined;
      state.publishing = new Promise((r) => (refuse = r));
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      const locked = () => [
        ...["canvas-title", "canvas-body"].map((id) => screen.getByTestId(id).props.editable === false),
        ...["Heading", "Take a photo", "Attach files"].map((l) => screen.getByLabelText(l).props.accessibilityState?.disabled === true),
      ];
      expect(locked()).toEqual([true, true, true, true, true]);
      await act(async () => refuse());
      expect(await screen.findByText(message)).toBeTruthy();
      expect(locked()).toEqual([false, false, false, false, false]);
    });

    it("keeps the message while what is typed next is saved", async () => {
      const { versions, shell } = await behind();
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await screen.findByText(message);
      await fireEvent.changeText(screen.getByTestId("canvas-body"), "phone, more");
      await act(async () => {
        jest.advanceTimersByTime(SAVE_AFTER_MS);
      });
      expect(screen.getByText(message)).toBeTruthy();
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" }));
      expect(screen.queryByText(message)).toBeNull();
      expect(versions).toEqual(["v1", "web", "phone, more"]);
    });

    it("leaves the newer published version and clears the Publish message when the draft is discarded", async () => {
      const { versions, shell, open, view } = await behind();
      await fireEvent.press(screen.getByTestId("canvas-publish"));
      await screen.findByText(message);
      await fireEvent.press(screen.getByText("Discard draft"));
      expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" });
      expect(screen.queryByText(message)).toBeNull();
      expect(versions).toEqual(["v1", "web"]);
      await view.unmount();
      await open();
      expect(await screen.findByDisplayValue("web")).toBeTruthy();
      expect(screen.queryByText(message)).toBeNull();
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
    expect(screen.getByTestId("canvas-error")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("canvas-cancel"));
    await waitFor(() => expect(saves).toEqual(["typed offline"]));
  });

  it("neither shows nor sends it to someone else who signed in since", async () => {
    const { client, saves, shell } = await leftUnsaved();
    unsavedCanvases.forget("src1");
    await renderInApp(<CanvasScreen />, { client, shell });
    expect(screen.getByTestId("canvas-body").props.value).toBe("");
    expect(saves).toEqual([]);
  });

  it("sends nothing from an editor still open when someone else signs in", async () => {
    const s = setup();
    const view = await renderInApp(<CanvasScreen />, s);
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "the last person's words");
    unsavedCanvases.forget("src1");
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
