// The note page for a note of this phone only, and its move to a source.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { askServerHas, NoteHold } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import { Notes, PHONE } from "../../lib/notes/store";
import { NOTE_PAUSE_MS } from "../../lib/notes/timing";
import { sourceAuth } from "../../lib/sourceAuth";
import type { SourceToken } from "../../lib/sourceStore";
import { notesFeatureKey } from "../../lib/storeKeys";
import { memoryDisk } from "../../test/noteDisk";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { publishes, show, status, type } from "../../test/noteScreen";
import { HOME, source } from "../../test/noteSource";
import { aSource, shellOf } from "../../test/shellSources";
import { NoteScreen } from "./NoteScreen";
import { notes } from "./notes";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

describe("NoteScreen", () => {
  beforeEach(() => {
    jest.useFakeTimers();
    notePage.reset();
    noteMocks.reset();
  });
  afterEach(() => void jest.useRealTimers());

  describe("on this phone only", () => {
    it("is deleted from the phone after the person agrees", async () => {
      const s = source();
      const view = await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\nplan");
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-delete"));
      expect(screen.getByRole("header", { name: "Delete this note?" })).toBeTruthy();
      expect(await notes.of(PHONE).list()).toHaveLength(1);
      await fireEvent.press(screen.getByText("Delete"));
      await waitFor(() => expect(view.shell.nav).toHaveBeenCalledWith({ type: "pop" }));
      await view.unmount();
      expect(await notes.of(PHONE).list()).toEqual([]);
    });

    const remove = async () => {
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-delete"));
      expect(screen.queryByText(/can't be undone/)).toBeNull();
      await fireEvent.press(screen.getByTestId("confirm-action"));
    };

    it("comes back with Undo as it was, with its history and the letters typed right before", async () => {
      const s = source();
      const versions = [{ at: 1, text: { title: "Secret", body: "older", files: [] } }];
      await notes.of(PHONE).put({ key: "n1", text: { title: "Secret", body: "plan", files: [] }, updatedAt: 1, versions });
      const view = await show({ place: PHONE, noteKey: "n1" }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\nplan, last");
      // No pause before Delete: these are not in the file yet.
      await act(async () => notePage.type("Secret\nplan, last letters"));
      await remove();
      await waitFor(() => expect(view.shell.toast).toHaveBeenCalledWith("Deleted “Secret”", expect.any(Function)));
      expect(view.shell.nav).toHaveBeenCalledWith({ type: "pop" });
      await view.unmount();
      expect(await notes.of(PHONE).list()).toEqual([]);
      const undo = jest.mocked(view.shell.toast).mock.calls[0]?.[1] as (() => void) | undefined;
      await act(async () => undo?.());
      expect(view.shell.toast).toHaveBeenLastCalledWith("“Secret” is back");
      const back = await notes.of(PHONE).list();
      expect(back).toHaveLength(1);
      expect(back[0]).toMatchObject({ key: "n1", text: { title: "Secret", body: "plan, last letters" }, versions });
    });

    it("goes without a word when there is nothing in it", async () => {
      const s = source();
      const view = await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await remove();
      await waitFor(() => expect(view.shell.nav).toHaveBeenCalledWith({ type: "pop" }));
      expect(view.shell.toast).not.toHaveBeenCalled();
      await view.unmount();
      expect(await notes.of(PHONE).list()).toEqual([]);
    });

    it("writes the note to the phone and asks no server", async () => {
      const s = source();
      await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      expect(screen.getByText("This phone only")).toBeTruthy();
      await type("Secret\nplan");
      await waitFor(() => expect(status()).toBe("Saved on this phone"));
      expect((await notes.of(PHONE).list())[0]).toMatchObject({ text: { title: "Secret", body: "plan" } });
      expect(s.server.calls).toHaveLength(0);
      expect(screen.queryByTestId("note-attach")).toBeNull();
    });

    it("moves to a source and is gone from the phone", async () => {
      const s = source();
      const view = await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\nplan");
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      expect(await screen.findByText("On Home, your agents will see its title.")).toBeTruthy();
      await fireEvent.press(screen.getByTestId("note-move-go"));
      await waitFor(() => expect(view.shell.nav).toHaveBeenCalled());
      const [moved] = await notes.of(HOME.id).list();
      expect(view.shell.nav).toHaveBeenCalledWith({ type: "replace", screen: { name: "canvas", source: HOME.id, note: moved!.key } });
      expect(s.server.versions("t_1")).toEqual(["plan"]);
      await view.unmount();
      await act(async () => jest.advanceTimersByTimeAsync(NOTE_PAUSE_MS));
      expect(await notes.of(PHONE).list()).toEqual([]);
    });

    it("says where an earlier version may be left", async () => {
      const s = source();
      await notes.of(PHONE).put({
        key: "n1",
        text: { title: "Secret", body: "plan", files: [] },
        updatedAt: 1,
        moving: { place: "gone.example", onlyYou: false, state: {} },
      });
      const view = await show({ place: PHONE, noteKey: "n1" }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      await fireEvent.press(screen.getByTestId("note-move-only-you"));
      await waitFor(() => expect(view.shell.nav).toHaveBeenCalled());
      expect(view.shell.toast).toHaveBeenCalledWith("The note was sent. An earlier version may still be on the source; look there.");
    });

    it("is not sent to a source older than notes", async () => {
      const s = source(2, ["editing"]);
      await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\nplan");
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      await fireEvent.press(screen.getByTestId("note-move-go"));
      expect(await screen.findByText(/Home runs a version older than 0.3.7, which doesn't support notes/)).toBeTruthy();
      expect(s.server.saves()).toHaveLength(0);
      expect(publishes(s)).toHaveLength(0);
      expect(await notes.of(PHONE).list()).toHaveLength(1);
    });

    it("is not published by a source that went back to an older server", async () => {
      noteMocks.flags.set(notesFeatureKey(HOME.id), "1");
      const s = source(2, []);
      await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\ntext");
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      await fireEvent.press(screen.getByTestId("note-move-only-you"));
      expect(await screen.findByText(/older than 0.3.7/)).toBeTruthy();
      expect(s.server.saves()).toHaveLength(0);
      expect(publishes(s)).toHaveLength(0);
    });

    it("takes no typing while it moves", async () => {
      const s = source();
      await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\nplan");
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      await fireEvent.press(screen.getByTestId("note-move-go"));
      await waitFor(() => expect(s.server.versions("t_1")).toEqual(["plan"]));
      expect(notePage.got.filter((m) => m.type === "readOnly")).toContainEqual({ type: "readOnly", on: true });
    });

    it("sends nothing to the next person who signs in while a refreshed token is saved during Move", async () => {
      const [first, next] = [source(), source()];
      let now = 0;
      let token: SourceToken = { kind: "app", access: "first", refresh: "test", expiresAt: 900_000 };
      const auth = sourceAuth({
        origin: "https://home.test",
        now: () => now,
        get: () => token,
        async save(t) {
          token = t;
          await notes.forget(HOME.id);
          token = { kind: "password", token: "next" };
        },
        async fetch(input, init) {
          if (String(input).endsWith("/token"))
            return new Response(JSON.stringify({ access_token: "fresh", refresh_token: "test2", expires: 2_000_000 }));
          const to = new Headers(init?.headers).get("Authorization") === "Bearer next" ? next : first;
          return to.server.fetch(input, init);
        },
      });
      const client = createClient({ token: auth.token, fetch: auth.fetch });
      await askServerHas(client, "notes");
      await show({ place: PHONE }, undefined, client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\nphonePrivate");
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      await screen.findByText("On Home, your agents will see its title.");
      now = 890_000;
      await fireEvent.press(screen.getByTestId("note-move-only-you"));
      expect(await screen.findByText(/You signed out/)).toBeTruthy();
      expect(next.server.saves().map((d) => d.body)).toEqual([]);
    });

    it("asks nothing for the next person when somebody else signs in while Move waits", async () => {
      const disks = { [PHONE]: memoryDisk(), [HOME.id]: memoryDisk() };
      noteMocks.notes = new Notes((place) => disks[place]!);
      const s = source();
      // An earlier try with other readers: it is asked about before anything is sent.
      await notes.of(PHONE).put({
        key: "n1",
        text: { title: "Secret", body: "plan", files: [] },
        updatedAt: 1,
        moving: { place: HOME.id, onlyYou: false, state: new NoteHold(s.client).snapshot({ title: "Secret", body: "plan", files: [] }) },
      });
      await show({ place: PHONE, noteKey: "n1" }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      let written = () => {};
      disks[PHONE]!.hold = new Promise((open) => (written = open));
      await act(async () => notePage.type("Secret\nplan and more"));
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      const before = s.server.calls.length;
      await fireEvent.press(screen.getByTestId("note-move-only-you"));
      await act(async () => notes.forget(HOME.id));
      await act(async () => written());
      expect(await screen.findByText(/You signed out of this source/)).toBeTruthy();
      expect(s.server.calls.slice(before).map((c) => `${c.method} ${c.path}`)).toEqual([]);
      expect((await notes.of(PHONE).get("n1"))?.text.body).toBe("plan and more");
      expect(await notes.of(HOME.id).list()).toEqual([]);
    });

    it("doesn't ask another source about an earlier try once somebody else signed in there", async () => {
      const work = aSource("https://work.test", "Work");
      const disks: Record<string, ReturnType<typeof memoryDisk>> = { [PHONE]: memoryDisk() };
      noteMocks.notes = new Notes((place) => (disks[place] ??= memoryDisk()));
      const s = source();
      const text = { title: "Secret", body: "plan", files: [] };
      const state = new NoteHold(s.client).snapshot(text);
      await notes.of(PHONE).put({ key: "n1", text, updatedAt: 1, moving: { place: work.id, onlyYou: false, state } });
      const shell = shellOf([HOME, work], { signedIn: [HOME.id, work.id], client: s.client });
      await render(<NoteScreen at={{ place: PHONE, noteKey: "n1" }} />, { wrapper: shell.Wrapper });
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      let written = () => {};
      disks[PHONE]!.hold = new Promise((open) => (written = open));
      await act(async () => notePage.type("Secret\nplan and more"));
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      await fireEvent.press(screen.getByText("Home"));
      const before = s.server.calls.length;
      await fireEvent.press(screen.getByTestId("note-move-go"));
      await act(async () => notes.forget(work.id));
      await act(async () => written());
      expect(await screen.findByText(/You signed out/)).toBeTruthy();
      expect(s.server.calls.slice(before).filter((c) => c.path.includes("/drafts"))).toEqual([]);
      expect((await notes.of(PHONE).get("n1"))?.text.body).toBe("plan and more");
    });

    it("stays on the phone when the source can't take it", async () => {
      const s = source();
      await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\nplan");
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-move"));
      s.server.state.down = true;
      await fireEvent.press(screen.getByTestId("note-move-only-you"));
      expect(await screen.findByTestId("note-not-moved")).toBeTruthy();
      expect(screen.queryByText(/older than/)).toBeNull();
      expect(await notes.of(PHONE).list()).toHaveLength(1);
      expect(await notes.of(HOME.id).list()).toEqual([]);
    });
  });
});
