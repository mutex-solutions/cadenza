import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { AppState } from "react-native";
import { pickFiles, readFiles } from "../../native/files";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { CanvasScreen } from "./CanvasScreen";
import { unsavedCanvases } from "./unsavedCanvases";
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
    unsavedCanvases.forget();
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

  it("does not recreate a draft that another device discarded while a save was on its way", async () => {
    let rejectSave: (reason: Error) => void = () => undefined;
    const saving = new Promise((_, reject) => (rejectSave = reject));
    const gone = new ApiError("not_found", "draft not found", 404);
    let discarded = false;
    let recreated: string | undefined;
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => {
        if (discarded) throw gone;
        return { id: "d1", artifact_id: "t1", title: "Plan", body: "saved draft", files: [], revision: 1 };
      },
      "draft-save": (o) => {
        const { body } = o as { body: { id?: string; body: string } };
        if (body.id) return saving;
        recreated = body.body;
        throw new ApiError("offline", "Save arrived but its answer was lost", 0);
      },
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
    expect(recreated).toBeUndefined();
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

  it("saves the text again on Cancel after Discard deleted the draft but lost its answer", async () => {
    let stored: string | undefined = "saved draft";
    const gone = new ApiError("not_found", "draft not found", 404);
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => {
        if (stored === undefined) throw gone;
        return { id: "d1", artifact_id: "t1", title: "Plan", body: stored, files: [], revision: 1 };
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
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.press(screen.getByText("Discard draft"));
    expect(stored).toBeUndefined();
    await fireEvent.press(screen.getByTestId("canvas-cancel"));
    expect(stored).toBe("saved draft");
    expect(shell.toast).toHaveBeenCalledWith("Draft saved");
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
  });

  it("unlocks the editor when Discard does not answer within 30 seconds", async () => {
    let signal: AbortSignal | undefined;
    let finish: () => void = () => undefined;
    const deleting = new Promise<void>((resolve) => (finish = resolve));
    const client = fakeClient({
      "artifact-access": () => ({ readers: 1 }),
      draft: () => ({ id: "d1", artifact_id: "t1", title: "Plan", body: "saved draft", files: [], revision: 1 }),
      "draft-discard": (o) => {
        signal = (o as { signal?: AbortSignal }).signal;
        return deleting;
      },
    });
    const shell = fakeShell();
    await renderInApp(<CanvasScreen artifactId="t1" draftId="d1" />, { client, shell });
    await screen.findByDisplayValue("saved draft");
    await fireEvent.press(screen.getByText("Discard draft"));
    await act(async () => jest.advanceTimersByTime(29_000));
    expect(screen.getByTestId("canvas-body").props.editable).toBe(false);
    await act(async () => jest.advanceTimersByTime(1_000));
    expect(screen.getByTestId("canvas-body").props.editable).toBe(true);
    expect(signal?.aborted).toBe(true);
    expect(screen.getByDisplayValue("saved draft")).toBeTruthy();
    expect(screen.getByText("The server didn't answer, so the draft may have been discarded. Your text is still here.")).toBeTruthy();
    await act(async () => finish());
    expect(screen.getByDisplayValue("saved draft")).toBeTruthy();
    expect(shell.nav).not.toHaveBeenCalled();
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
