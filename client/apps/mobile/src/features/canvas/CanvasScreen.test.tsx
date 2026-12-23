import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { CanvasScreen } from "./CanvasScreen";
import { SAVE_AFTER_MS } from "./useCanvasDraft";
import { screenReaderProblems } from "../../test/a11y";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

function setup() {
  const client = fakeClient({
    "draft-save": () => ({ id: "d1", updated_at: 1 }),
    "draft-publish": () => ({ artifact_id: "t9", post_id: "p1", version: 1 }),
    "draft-discard": () => undefined,
    access: () => ({ level: 2, new_readers: 0 }),
  });
  return { client, shell: fakeShell() };
}

describe("CanvasScreen", () => {
  beforeEach(() => {
    jest.useFakeTimers();
  });
  afterEach(() => {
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
        body: { id: undefined, artifact_id: undefined, title: "Plan", body: "Hello", files: [] },
      }),
    );
    expect(await screen.findByText("Discard draft")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    await waitFor(() => expect(s.shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t9" }));
    expect(s.client.call).toHaveBeenCalledWith("draft-publish", { params: { id: "d1" } });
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
      "draft-save": () => ({ id: "d1", updated_at: 1 }),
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
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("draft-discard", { params: { id: "d1" } }));
    expect(screen.getByTestId("canvas-title").props.value).toBe("");
  });

  it("keeps typing into a new draft when the draft was published elsewhere, and discards one that is gone", async () => {
    const gone = () => {
      throw new ApiError("not_found", "draft not found", 404);
    };
    const client = fakeClient({
      draft: () => ({ id: "d1", title: "Plan", body: "one", files: [] }),
      "draft-save": (o) => ((o as { body: { id?: string } }).body.id === "d1" ? gone() : { id: "d2", updated_at: 2 }),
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
        body: { id: undefined, artifact_id: undefined, title: "Plan", body: "typed after", files: [] },
      }),
    );
    expect(screen.queryByTestId("canvas-error")).toBeNull();
    await fireEvent.press(screen.getByText("Discard draft"));
    await waitFor(() => expect(client.call).toHaveBeenLastCalledWith("draft-discard", { params: { id: "d2" } }));
    await waitFor(() => expect(screen.getByTestId("canvas-body").props.value).toBe(""));
  });

  /** The canvas t1 with your draft d1, which another device published before it started draft d9. */
  function behind() {
    const saved: Record<string, string> = {};
    const client = fakeClient({
      access: () => ({ level: 4, new_readers: 5 }),
      "artifact-access": () => ({ readers: 1 }),
      drafts: () => ({ drafts: [{ id: "d9", artifact_id: "t1", title: "Plan" }] }),
      draft: () => ({ id: "d1", title: "Plan", body: "one", files: [] }),
      "draft-save": (o) => {
        const b = (o as { body: { id?: string; artifact_id?: string; body: string } }).body;
        if (b.id === "d1") throw new ApiError("not_found", "draft not found", 404);
        const id = b.id ?? (b.artifact_id ? "d9" : "d2");
        saved[id] = b.body;
        return { id, updated_at: 2 };
      },
      "draft-discard": () => undefined,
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
    await screen.findByTestId("canvas-other-draft");
    expect(s.saved).toEqual({ d2: "old phone" });
    expect(screen.getByTestId("canvas-body").props.value).toBe("old phone");
  }

  it("keeps the text apart from a newer draft, and publishes it as a new canvas only once you chose", async () => {
    const s = behind();
    await typeBehind(s);
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    expect(await screen.findByText("Choose what to do with the other draft, then publish.")).toBeTruthy();
    expect(s.client.call).not.toHaveBeenCalledWith("draft-publish", expect.anything());
    expect(screen.getByText(/Readable by 1 agent session once/)).toBeTruthy();
    await fireEvent.press(screen.getByText("Keep as a new canvas"));
    await waitFor(() => expect(screen.queryByTestId("canvas-other-draft")).toBeNull());
    expect(await screen.findByText(/Readable by 5 agent sessions once/)).toBeTruthy(); // a new canvas's, not t1's
    await fireEvent.press(screen.getByTestId("canvas-publish"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("draft-publish", { params: { id: "d2" } }));
    expect(s.saved).toEqual({ d2: "old phone" });
  });

  it("replaces the newer draft when you say so", async () => {
    const s = behind();
    await typeBehind(s);
    await fireEvent.press(screen.getByText("Replace the other draft"));
    await waitFor(() => expect(screen.queryByTestId("canvas-other-draft")).toBeNull());
    expect(s.saved).toEqual({ d2: "old phone", d9: "old phone" });
    expect(s.client.call).toHaveBeenLastCalledWith("draft-discard", { params: { id: "d2" } });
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
      expect(s.client.call).toHaveBeenCalledWith("draft-save", { body: expect.objectContaining({ body: "one last line" }) }),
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
      drafts: () => ({ drafts: [] }),
      "thread-view": () => ({
        thread: { title: "Plan" },
        posts: [
          { seq: 1, summary: "v1", attachments: [] },
          { seq: 2, summary: "v2", attachments: [] },
        ],
      }),
      "draft-save": () => ({ id: "d9", updated_at: 1 }),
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
      body: { id: undefined, artifact_id: "t1", title: "Plan", body: "v3", files: [] },
    });
    expect(shell.toast).toHaveBeenCalledWith("Published a new version");
  });
});
