import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { uploadFiles } from "@cadenza/app-transport";
import { AccessibilityInfo, AppState } from "react-native";
import { arrived, canvasServer, pause, publish, scrolls, type } from "../../test/canvasServer";
import { pickFiles, readFiles } from "../../native/files";
import { forgetUnsavedCanvases } from "./unsavedCanvases";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));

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

    it("Use this text: version 1 is not called the published one, and Publish adds it after the other", async () => {
      const { versions, state, shell } = await asked();
      await fireEvent.press(screen.getByText("Use this text"));
      await waitFor(() => expect(state.draft?.base_version).toBe(2));
      expect(screen.queryByText(/Published version 1/)).toBeNull();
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
});
