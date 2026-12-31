import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { AppState } from "react-native";
import { pickFiles, readFiles } from "../../native/files";
import { fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { CanvasScreen } from "./CanvasScreen";
import { forgetUnsavedCanvases, unsavedCanvases, unsavedOnPhone } from "./unsavedCanvases";
import { SAVE_AFTER_MS } from "./useCanvasDraft";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

describe("Discard canvas draft", () => {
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
    expect(client.call).toHaveBeenCalledWith("draft-discard", { params: { id: "d1" }, query: { revision: 1 }, signal: expect.anything() });
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" });
    await view.unmount();
    await act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
    expect(client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
  });

  it.each(["t1", undefined])("keeps the text again on Undo, with the letters typed right before (canvas: %s)", async (artifactId) => {
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => ({ id: "d1", artifact_id: artifactId, title: "Plan", body: "saved draft", files: [], revision: 1, base_version: 1 }),
      "draft-discard": () => undefined,
    });
    const shell = fakeShell();
    const view = await renderInApp(<CanvasScreen artifactId={artifactId} draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.changeText(screen.getByTestId("canvas-body"), "last letters");
    await fireEvent.press(screen.getByText("Discard draft"));
    expect(shell.toast).toHaveBeenCalledWith("Draft discarded", expect.any(Function));
    await view.unmount();
    expect(unsavedOnPhone("src1")).toEqual([]);
    const undo = jest.mocked(shell.toast).mock.calls[0]?.[1];
    await act(async () => undo?.());
    expect(shell.toast).toHaveBeenLastCalledWith("“Plan” is back");
    expect(unsavedOnPhone("src1")).toEqual(["last letters"]);
    const [kept] = unsavedCanvases.waiting(unsavedCanvases.owner("src1"), client);
    expect(kept?.key).toBe(artifactId ? "a:t1" : "new");
    expect(kept?.draft.hold.id).toBeUndefined();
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
    expect(client.call).toHaveBeenCalledWith("draft-discard", { params: { id: "d1" }, query: { revision: 2 }, signal: expect.anything() });
    await view.unmount();
    expect(client.call.mock.calls.filter(([name]) => name === "draft-save")).toHaveLength(1);
  });

  it.each([
    ["offline", "Can't reach the server", 0],
    ["forbidden", "Access denied", 403],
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
    const outcome = status === 0 ? "Couldn't confirm whether the draft was discarded." : "Draft not discarded.";
    expect(await screen.findByText(`${outcome} ${reason}.`)).toBeTruthy();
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

  it.each([false, true])(
    "discards a replacement draft whose save reply was lost (Discard also lost its reply: %s)",
    async (discardFirst) => {
      let rejectSave: (reason: Error) => void = () => undefined;
      const gone = new ApiError("not_found", "draft not found", 404);
      const offline = new ApiError("offline", "Can't reach the server", 0);
      const drafts = new Map([["d1", "saved draft"]]);
      const client = fakeClient({
        "artifact-access": () => ({ readers: 1 }),
        draft: (o) => {
          const { id } = (o as { params: { id: string } }).params;
          if (!drafts.has(id)) throw gone;
          return { id, artifact_id: "t1", title: "Plan", body: drafts.get(id), files: [], revision: 1 };
        },
        "draft-save": (o) => {
          const { body } = o as { body: { id?: string; new_id: string; body: string } };
          if (body.id) {
            if (!drafts.has(body.id)) throw gone;
            return new Promise((_, reject) => (rejectSave = reject));
          }
          drafts.set(body.new_id, body.body);
          throw offline;
        },
        "draft-discard": (o) => {
          const { id } = (o as { params: { id: string } }).params;
          drafts.delete(id);
          if (id === "d1") throw offline;
        },
      });
      const shell = fakeShell();
      await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
      await screen.findByDisplayValue("saved draft");
      if (discardFirst) await fireEvent.press(screen.getByText("Discard draft"));
      await fireEvent.changeText(screen.getByTestId("canvas-body"), "phone edit");
      await act(async () => jest.advanceTimersByTime(SAVE_AFTER_MS));
      if (discardFirst) expect([...drafts.values()]).toEqual(["phone edit"]);
      await fireEvent.press(screen.getByText("Discard draft"));
      if (!discardFirst) {
        drafts.delete("d1");
        await act(async () => rejectSave(gone));
      }
      expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" });
      expect(drafts.size).toBe(0);
    },
  );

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
    expect(shell.toast).toHaveBeenCalledWith("Draft discarded", expect.any(Function));
    expect(client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
  });

  it("lets Cancel leave during Discard without saving, even when the delete later fails", async () => {
    let fail: (error: Error) => void = () => undefined;
    const deleting = new Promise<void>((_, reject) => (fail = reject));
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
    await fireEvent.press(screen.getByTestId("canvas-cancel"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
    await view.unmount();
    await act(async () => fail(new ApiError("offline", "Can't reach the server", 0)));
    expect(shell.nav).toHaveBeenCalledTimes(1);
    expect(shell.toast).not.toHaveBeenCalled();
    expect(client.call).not.toHaveBeenCalledWith("draft-save", expect.anything());
  });

  it.each(["t1", undefined])("saves the text again on Cancel after a lost Discard answer (canvas: %s)", async (artifactId) => {
    let stored: string | undefined = "saved draft";
    const gone = new ApiError("not_found", "draft not found", 404);
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => {
        if (stored === undefined) throw gone;
        return { id: "d1", artifact_id: artifactId, title: "Plan", body: stored, files: [], revision: 1 };
      },
      "draft-discard": () => {
        stored = undefined;
        throw new ApiError("offline", "Can't reach the server", 0);
      },
      "draft-save": (o) => {
        const { body } = o as { body: { id?: string; body: string } };
        if (body.id) throw gone;
        stored = body.body;
        return { id: "d2", updated_at: 2, revision: 1 };
      },
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen artifactId={artifactId} draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.press(screen.getByText("Discard draft"));
    expect(stored).toBeUndefined();
    await fireEvent.press(screen.getByTestId("canvas-cancel"));
    expect(stored).toBe("saved draft");
    expect(shell.toast).toHaveBeenCalledWith("Draft saved");
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
  });

  it.each(["t1", undefined])("unlocks the editor when Discard does not answer within 30 seconds (canvas: %s)", async (artifactId) => {
    let signal: AbortSignal | undefined;
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => ({ id: "d1", artifact_id: artifactId, title: "Plan", body: "saved draft", files: [], revision: 1 }),
      "draft-discard": (o) => {
        signal = (o as { signal?: AbortSignal }).signal;
        return new Promise((_, reject) => signal?.addEventListener("abort", () => reject(new Error("aborted"))));
      },
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen artifactId={artifactId} draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.press(screen.getByText("Discard draft"));
    await act(async () => jest.advanceTimersByTime(29_000));
    expect(screen.getByTestId("canvas-body").props.editable).toBe(false);
    await act(async () => jest.advanceTimersByTime(1_000));
    expect(screen.getByTestId("canvas-body").props.editable).toBe(true);
    expect(signal?.aborted).toBe(true);
    expect(screen.getByDisplayValue("saved draft")).toBeTruthy();
    expect(screen.getByText("The server didn't respond, so the draft may have been discarded. Your text is still here.")).toBeTruthy();
    expect(shell.nav).not.toHaveBeenCalled();
  });

  it.each([
    ["live", /^The server didn't respond\. Add it again\.$/],
    ["offline", /^The file wasn't added: there was no connection to the server/],
  ])("says why a file wasn't added while the connection is %s", async (connection, why) => {
    jest.mocked(pickFiles).mockResolvedValueOnce([]);
    jest.mocked(readFiles).mockResolvedValueOnce([{ data: new Blob(["note"]), name: "note.pdf", type: "application/pdf" }]);
    const client = fakeClient({
      draft: () => ({ id: "d1", title: "Plan", body: "saved draft", files: [], revision: 1 }),
      upload: () => Promise.reject(new ApiError("offline", "The server didn't answer, so this may have gone through.", 0)),
    });
    const sync = fakeSync();
    const state = sync.getState();
    await renderInApp(<CanvasScreen draftId="d1" />, {
      client,
      sync: { ...sync, getState: () => ({ ...state, connection }) as typeof state },
    });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.press(screen.getByTestId("canvas-attach"));
    expect(await screen.findByText(why)).toBeTruthy();
    expect(screen.queryByText(/may have gone through/)).toBeNull();
  });

  it("disables Discard during a file upload", async () => {
    jest.mocked(pickFiles).mockResolvedValueOnce([]);
    jest.mocked(readFiles).mockResolvedValueOnce([{ data: new Blob(["note"]), name: "note.pdf", type: "application/pdf" }]);
    let finish: (value: { uploads: [] }) => void = () => undefined;
    const uploading = new Promise<{ uploads: [] }>((resolve) => (finish = resolve));
    const client = fakeClient({
      draft: () => ({ id: "d1", title: "Plan", body: "saved draft", files: [], revision: 1 }),
      upload: () => uploading,
    });
    await renderInApp(<CanvasScreen draftId="d1" />, { client });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.press(screen.getByTestId("canvas-attach"));
    expect(screen.getByRole("button", { name: "Discard draft" }).props.accessibilityState.disabled).toBe(true);
    await act(async () => finish({ uploads: [] }));
    expect(screen.getByRole("button", { name: "Discard draft" }).props.accessibilityState.disabled).toBe(false);
  });
});
