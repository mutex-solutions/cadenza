import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import * as Clipboard from "expo-clipboard";
import { AppState, Keyboard } from "react-native";
import { act, fireEvent, renderHook, screen, waitFor } from "@testing-library/react-native";
import { heldBack, MEMBER_SAVE_AFTER_MS } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ApiError, uploadFiles } from "@cadenza/app-transport";
import type { SourceConn } from "../../app/connections";
import { colorsFor } from "../../lib/palette";
import { phoneNoteRows } from "../../lib/notes/rows";
import { pickFiles, readFiles } from "../../native/files";
import { useNoteOutbox } from "./useNoteOutbox";
import { PHONE } from "../../lib/notes/store";
import { notesFeatureKey } from "../../lib/storeKeys";
import { NOTE_PAUSE_MS } from "../../lib/notes/timing";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { HOME, source } from "../../test/noteSource";
import { publishes, show, status, type } from "../../test/noteScreen";
import { tap, withClock } from "../../test/tap";
import { notes } from "./notes";

jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<typeof import("@cadenza/app-transport")>("@cadenza/app-transport"),
  uploadFiles: jest.fn(),
}));

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

describe("NoteScreen", () => {
  beforeEach(() => {
    jest.useFakeTimers();
    notePage.reset();
    noteMocks.reset();
  });
  afterEach(() => void jest.useRealTimers());

  it("saves a new note as it is written, with no Publish, and keeps a version on leaving", async () => {
    const s = source();
    const view = await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    expect(screen.getByText("In Home")).toBeTruthy();
    // Nothing was written yet, so it does not say Saved.
    expect(status()).toBe("");
    await type("Shopping\nmilk");
    await waitFor(() => expect(status()).toBe("Saved"));
    expect(s.server.saves()[0]).toMatchObject({ title: "Shopping", body: "milk", live: true });
    expect(screen.queryByText("Publish")).toBeNull();
    expect(publishes(s)).toHaveLength(0);

    await view.unmount();
    await waitFor(() => expect(publishes(s)).toHaveLength(1));
    expect(publishes(s)[0]!.query.get("keep")).toBe("true");
    expect(s.server.versions("t_1")).toEqual(["milk"]);
  });

  it.each([false, true])("hands a note to the outbox when it is left and its save lost the line (left at once: %s)", async (atOnce) => {
    const s = source();
    noteMocks.flags.set(notesFeatureKey(HOME.id), "1");
    const conns = { [HOME.id]: { ...s.place, source: HOME, signedIn: true } as unknown as SourceConn };
    await renderHook(() => useNoteOutbox(conns));
    const view = await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    s.server.state.down = true;
    await type("Shopping\nmilk");
    if (!atOnce) await act(async () => jest.advanceTimersByTimeAsync(NOTE_PAUSE_MS));
    await view.unmount();
    await act(async () => jest.advanceTimersByTimeAsync(10_000));
    s.server.state.down = false;
    await act(async () => jest.advanceTimersByTimeAsync(120_000));
    expect(s.server.versions("t_1")).toEqual(["milk"]);
    expect((await notes.of(HOME.id).list())[0]?.unsent).toBe(false);
  });

  it("says what is too long and by how much, offers no try that can't work, and saves once it is shorter", async () => {
    const s = source();
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    s.says.refuses = "title is too long (203 characters; the limit is 200)";
    await type("A long title\nmilk");
    await waitFor(() => expect(status()).toBe("Not saved"));
    expect(screen.getByTestId("note-status").props.accessibilityRole).toBe("text");
    expect(screen.getByTestId("note-error")).toHaveTextContent("The title has 203 of 200 characters. Shorten it by 3.");
    s.says.refuses = "";
    await type("A title\nmilk");
    await waitFor(() => expect(status()).toBe("Saved"));
    expect(screen.queryByTestId("note-error")).toBeNull();
  });

  it("is not left with words that neither the phone nor the source has, before the person says so", async () => {
    await show({ place: PHONE });
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    const store = notes.of(PHONE);
    const write = jest.spyOn(store, "write").mockRejectedValue(new Error("ENOSPC"));
    await type("Shopping\nmilk");
    const went = jest.fn();
    const leave = () => act(async () => void (heldBack(went) || went()));
    await leave();
    expect(screen.getByText(S.leaving.phoneOnly)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Copy text" }));
    expect(jest.mocked(Clipboard.setStringAsync)).toHaveBeenLastCalledWith("Shopping\nmilk");
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.getByText("Still not saved.")).toBeTruthy());
    expect(went).not.toHaveBeenCalled();
    write.mockRestore();
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(went).toHaveBeenCalledTimes(1));
    // On the phone by now: nobody is asked.
    await leave();
    expect(went).toHaveBeenCalledTimes(2);
  });

  describe("of somebody else", () => {
    async function theirs() {
      const s = source(4, ["editing", "notes", "share"]);
      s.says.sharing = { role: "edit", owner: { id: "", handle: "long", name: "Long", server: "home.test" } };
      s.server.note("t_1", "one\ntwo");
      const view = await show({ place: HOME.id, artifactId: "t_1" }, s.place);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      return { ...s, view };
    }
    const later = (ms: number) => act(async () => jest.advanceTimersByTimeAsync(ms));

    it("keeps the heading bounded, expands on tap and leaves the editor room above the keyboard", async () => {
      await theirs();
      const title = screen.getByRole("header", { name: "T" });
      expect(title.props.numberOfLines).toBe(2);
      await tap(title);
      expect(title.props.numberOfLines).toBeUndefined();
      expect(screen.getByTestId("note-heading")).toHaveStyle({ maxHeight: "30%" });
    });

    it("gives the keyboard the heading's space, not the editor's", async () => {
      const metrics = jest.spyOn(Keyboard, "metrics").mockReturnValue({ height: 300, width: 390, screenY: 544, screenX: 0 });
      try {
        await theirs();
        expect(screen.getByTestId("note-toolbar-on-keyboard")).toBeTruthy();
        expect(screen.queryByTestId("note-whose")).toBeNull();
        expect(screen.queryByRole("header", { name: "T" })).toBeNull();
        expect(screen.getByTestId("note-editor")).toBeTruthy();
      } finally {
        metrics.mockRestore();
      }
    });

    it("says whose it is, leaves its title and its readers to them, and saves versions, no draft", async () => {
      const s = await theirs();
      expect(screen.getByTestId("member-line")).toHaveAccessibleName("Long's, you can edit");
      // With large text it goes under the source's name in one piece.
      expect(screen.getByRole("header", { name: "T" })).toHaveStyle({ maxWidth: 720, alignSelf: "center" });
      expect(screen.getByTestId("member-name")).not.toHaveProp("numberOfLines");
      expect(screen.getByRole("header", { name: "T" })).toBeTruthy();
      expect(notePage.got.find((m) => m.type === "open")).toMatchObject({ text: "one\ntwo", titleLine: false });
      expect(screen.queryByTestId("note-who")).toBeNull();
      await type("one\ntwo\nthree");
      expect(status()).toBe("Saved on this phone");
      expect(s.server.memberSaves()).toEqual([]);
      await later(MEMBER_SAVE_AFTER_MS);
      await waitFor(() => expect(status()).toBe("Saved"));
      expect(s.server.memberSaves()).toEqual([{ base_version: 1, body: "one\ntwo\nthree", files: [] }]);
      expect(s.server.saves()).toEqual([]);
      await tap(screen.getByTestId("note-more"));
      expect(screen.queryByText("Agent access")).toBeNull();
    });

    it("opens the list of people from the shared note", async () => {
      await theirs();
      await tap(screen.getByTestId("member-line"));
      await later(1000);
      expect(screen.getByRole("header", { name: "Who can see it" })).toBeTruthy();
      expect(screen.getByText("Owner")).toBeTruthy();
    });

    it("calls the shared note a note in its menu", async () => {
      await theirs();
      await tap(screen.getByTestId("note-more"));
      await later(1000);
      expect(screen.getByRole("header", { name: "Note" })).toBeTruthy();
    });

    it("deletes only the local words when a note was closed", async () => {
      const s = await theirs();
      await type("mine");
      s.says.closed = true;
      await later(MEMBER_SAVE_AFTER_MS);
      await tap(screen.getByTestId("note-more"));
      await later(1000);
      await tap(screen.getByText("Delete"));
      await later(1000);
      expect(screen.getByText(/only your unsent text/i)).toBeTruthy();
      expect(screen.getByRole("header", { name: "Delete my text?" })).toBeTruthy();
    });

    it("brings the local words of a closed note back with Undo after they were deleted", async () => {
      const s = await theirs();
      await type("mine");
      s.says.closed = true;
      await later(MEMBER_SAVE_AFTER_MS);
      const [kept] = await notes.of(HOME.id).list();
      expect(kept).toMatchObject({ closed: true, text: { title: "T", body: "mine" } });
      await tap(screen.getByTestId("note-more"));
      await later(1000);
      await tap(screen.getByTestId("note-delete"));
      await later(1000);
      await tap(screen.getByTestId("confirm-action"));
      await later(1000);
      expect(s.view.shell.toast).toHaveBeenCalledWith("Deleted “T”", expect.any(Function));
      expect(s.view.shell.nav).toHaveBeenCalledWith({ type: "pop" });
      await s.view.unmount();
      expect(await notes.of(HOME.id).list()).toEqual([]);
      const undo = jest.mocked(s.view.shell.toast).mock.calls.at(-1)?.[1] as (() => void) | undefined;
      await act(async () => undo?.());
      expect(s.view.shell.toast).toHaveBeenLastCalledWith("“T” is back");
      expect(await notes.of(HOME.id).list()).toEqual([kept]);
      // Still closed: nothing of it goes to the note by itself.
      await later(60_000);
      expect(s.server.versions("t_1")).toEqual(["one\ntwo"]);
    });

    it("requires Save after leaving and reopening a refused note", async () => {
      const s = await theirs();
      await type("mine");
      s.says.closed = true;
      await later(MEMBER_SAVE_AFTER_MS);
      expect(await screen.findByText(/no longer shares/)).toBeTruthy();
      s.says.closed = false;
      await s.view.unmount();
      await later(60_000);
      expect(s.server.versions("t_1")).toEqual(["one\ntwo"]);
      const [row] = await notes.of(HOME.id).list();
      expect(row).toMatchObject({ closed: true, unsent: true });
      notePage.reset();
      await show({ place: HOME.id, noteKey: row!.key }, s.place);
      await later(60_000);
      expect(s.server.versions("t_1")).toEqual(["one\ntwo"]);
      expect(screen.getByText("Copy")).toBeTruthy();
      expect(screen.getByText("Discard")).toBeTruthy();
      await tap(screen.getByText("Save"));
      await waitFor(() => expect(s.server.versions("t_1")).toEqual(["one\ntwo", "mine"]));
    });

    it("hands a save that waits for the owner to the outbox when leaving", async () => {
      const s = await theirs();
      noteMocks.flags.set(notesFeatureKey(HOME.id), "1");
      const conns = { [HOME.id]: { ...s.place, source: HOME, signedIn: true } as unknown as SourceConn };
      await renderHook(() => useNoteOutbox(conns));
      s.server.state.ownerWrites = true;
      await type("mine");
      await s.view.unmount();
      await later(10_000);
      expect(s.server.memberSaves().length).toBeGreaterThan(0);
      s.server.state.ownerWrites = false;
      await later(600_000);
      expect(s.server.versions("t_1")).toEqual(["one\ntwo", "mine"]);
      expect((await notes.of(HOME.id).list())[0]?.unsent).toBe(false);
    });

    it("checks edit access when returning to an open note", async () => {
      jest.mocked(AppState.addEventListener).mockClear();
      const s = await theirs();
      s.says.sharing = { ...s.says.sharing, role: "view" };
      const listeners = jest.mocked(AppState.addEventListener).mock.calls;
      await act(async () =>
        listeners.forEach(([kind, f]) => {
          if (kind === "change") (f as (s: string) => void)("active");
        }),
      );
      expect(screen.getByText(/can only view/)).toBeTruthy();
      expect(screen.queryByTestId("note-attach")).toBeNull();
      expect(screen.queryByTestId("note-toolbar")).toBeNull();
    });

    it("stops editing on a change to view, even before the save timer fires", async () => {
      const s = await theirs();
      await type("mine");
      s.says.sharing = { ...s.says.sharing, role: "view" };
      await s.tell("", "t_1");
      await later(1000);
      expect(screen.getByText(/can only view/)).toBeTruthy();
      expect(screen.queryByText(/you can edit/)).toBeNull();
      expect(screen.queryByTestId("note-attach")).toBeNull();
      expect(screen.queryByTestId("note-toolbar")).toBeNull();
      expect(notePage.got).toContainEqual({ type: "readOnly", on: true });
      await s.view.unmount();
      await later(1000);
      const rows = await notes.of(HOME.id).list();
      expect(phoneNoteRows({ home: rows }, () => "Home")[0]?.line).toContain("only view");
      notePage.reset();
      await show({ place: HOME.id, noteKey: rows[0]!.key }, s.place);
      await waitFor(() => expect(screen.getByText(/can only view/)).toBeTruthy());
      expect(notePage.text).toBe("mine");
      expect(s.server.memberSaves()).toEqual([]);
    });

    const photo = { name: "new.png", type: "image/png", data: { size: 10 } as Blob };
    const ref = { name: photo.name, type: photo.type, size: 10, sha256: "a".repeat(64) };
    async function pick(withPdf: boolean, fails?: Error) {
      jest.mocked(pickFiles).mockResolvedValue([]);
      jest.mocked(readFiles).mockResolvedValue(withPdf ? [{ ...photo, name: "plan.pdf", type: "application/pdf" }, photo] : [photo]);
      jest.mocked(uploadFiles).mockReset().mockResolvedValue([ref]);
      if (fails) jest.mocked(uploadFiles).mockRejectedValue(fails);
      await later(1000);
      await tap(screen.getByTestId("note-attach"));
      await later(1000);
    }
    it("uploads only pictures in another person's note and saves the words", async () => {
      const s = await theirs();
      await type("mine");
      await pick(true);
      expect(uploadFiles).toHaveBeenCalledWith(s.client, [photo], expect.anything());
      expect(screen.getByText(/only pictures/i)).toBeTruthy();
      await later(MEMBER_SAVE_AFTER_MS);
      expect(s.server.memberSaves()[0]).toMatchObject({ body: "mine", files: [ref] });
    });
    it.each([
      ["live", /^The server didn't respond\. Add it again\.$/],
      ["offline", /^The picture wasn't added: there was no connection to the server/],
    ] as const)("says why a picture wasn't added while the connection is %s", async (connection, why) => {
      const s = await theirs();
      const state = s.place.sync.getState();
      jest.spyOn(s.place.sync, "getState").mockReturnValue({ ...state, connection });
      await pick(false, new ApiError("offline", "The server didn't answer, so this may have gone through.", 0));
      expect(screen.getByText(why)).toBeTruthy();
      expect(screen.queryByText(/may have gone through/)).toBeNull();
    });
    it("shows a fresh picture even when the shared note cannot serve it yet", async () => {
      const s = await theirs();
      s.place.files!.picture = async (_, of) => {
        if (of && !s.server.memberSaves().length) throw new Error("not in a version");
        return "data:image/png;base64,aaaa";
      };
      await pick(false);
      expect(uploadFiles).toHaveBeenCalledWith(s.client, [photo], expect.anything());
      expect(s.server.memberSaves()).toHaveLength(0);
      await later(MEMBER_SAVE_AFTER_MS);
      expect(s.server.memberSaves()[0]?.files).toEqual([ref]);
      expect(notePage.got).toContainEqual({ type: "pictures", urls: { "new.png": "data:image/png;base64,aaaa" } });
    });

    it("keeps both when its owner wrote meanwhile", async () => {
      const s = await theirs();
      await type("one mine\ntwo");
      s.server.personPost("t_1", "one\ntwo\nfrom Long");
      await later(MEMBER_SAVE_AFTER_MS);
      await waitFor(() => expect(status()).toBe("Saved"));
      expect(s.server.text("t_1")).toBe("one mine\ntwo\nfrom Long");
    });

    it("waits while its owner writes, says so, and goes out by itself afterwards", async () => {
      const s = await theirs();
      s.server.state.ownerWrites = true;
      await type("one\ntwo\nmine");
      await later(MEMBER_SAVE_AFTER_MS);
      const waiting = await screen.findByTestId("note-error");
      expect(waiting).toHaveStyle({ color: colorsFor("light", null).colors.muted });
      expect(waiting.parent).toHaveStyle({ maxWidth: 720, alignSelf: "center", paddingHorizontal: 16 });
      expect(waiting).toHaveTextContent("Long is editing now. Your changes will be sent automatically.");
      expect(status()).toBe("Saved on this phone");
      expect(screen.getByText(/automatically/)).toBeTruthy();
      s.server.state.ownerWrites = false;
      await later(60_000);
      await waitFor(() => expect(status()).toBe("Saved"));
      expect(s.server.text("t_1")).toBe("one\ntwo\nmine");
      expect(screen.queryByText(/is writing/)).toBeNull();
    });

    it("that is closed to you keeps your words, to copy or to delete", async () => {
      const s = await theirs();
      await type("one\ntwo\nmy words");
      s.says.closed = true;
      await later(MEMBER_SAVE_AFTER_MS);
      expect(await screen.findByText("Long no longer shares this with you. Your text is still here to copy.")).toHaveStyle({
        color: colorsFor("light", null).colors.danger,
      });
      expect(status()).toBe("Saved on this phone");
      expect(notePage.text).toBe("one\ntwo\nmy words");
      const discard = screen.getByRole("button", { name: "Discard" });
      const copy = screen.getByRole("button", { name: "Copy" });
      expect(discard.parent).toHaveStyle({ gap: 10 });
      expect(discard.parent?.children).toEqual([discard, copy]);
      for (const b of [discard, copy]) expect(b).toHaveStyle({ minHeight: 44 });
      const [file] = await notes.of(HOME.id).list();
      expect(screen.queryByText(/you can edit/)).toBeNull();
      expect(screen.queryByTestId("note-attach")).toBeNull();
      expect(screen.queryByTestId("note-toolbar")).toBeNull();
      expect(file).toMatchObject({ closed: true, unsent: true, text: { body: "one\ntwo\nmy words" } });
      expect(s.server.saves()).toEqual([]);
      await tap(screen.getByTestId("note-more"));
      await later(1000);
      await tap(screen.getByText("Delete"));
      await later(1000);
      expect(screen.getByText(/only your unsent text/i)).toBeTruthy();
      await tap(screen.getByTestId("confirm-action"));
      await waitFor(async () => expect(await notes.of(HOME.id).list()).toEqual([]));
    });

    it("that you may only view now says so, and not that it is no longer shared", async () => {
      const s = await theirs();
      await type("one\ntwo\nmy words");
      // Long lowered the level: reading goes on, saving is not found.
      s.says.sharing = { ...s.says.sharing, role: "view" };
      s.says.readOnly = true;
      await later(MEMBER_SAVE_AFTER_MS);
      await waitFor(() => expect(s.server.calls.some((c) => c.method === "POST" && c.path.endsWith("/note"))).toBe(true));
      await later(1000);
      expect(notePage.text).toBe("one\ntwo\nmy words");
      expect(screen.queryByText(/no longer shares this/)).toBeNull();
      expect(screen.getByText(/can only view/)).toBeTruthy();
    });

    it("that is closed to you while it is open and all is sent isn't called deleted, nor a new note", async () => {
      const s = await theirs();
      s.says.closed = true;
      await s.tell("", "t_1");
      await later(1000);
      expect(screen.queryByText(/was deleted somewhere else|becomes a new note/)).toBeNull();
      expect(screen.getByText(/no longer shares this with you/)).toBeTruthy();
      expect(await notes.of(HOME.id).list()).toEqual([]);
    });

    it("that was closed to you while the app was closed says so when it is opened, and keeps the words in a row", async () => {
      const s = await theirs();
      await s.reach(false);
      await type("one\ntwo\nmy words");
      await s.view.unmount();
      const [file] = await notes.of(HOME.id).list();
      expect(file).toMatchObject({ unsent: true });
      s.server.state.down = false;
      s.says.closed = true;
      notePage.reset();
      await show({ place: HOME.id, noteKey: file!.key }, s.place);
      await waitFor(() => expect(notePage.text).toBe("one\ntwo\nmy words"));
      await later(5000);
      expect(screen.queryByText(/no longer shares this with you/)).toBeTruthy();
      expect((await notes.of(HOME.id).list())[0]).toMatchObject({ closed: true, unsent: true });
    });
  });

  it("starts a new note as Only you when the person chose that", async () => {
    noteMocks.flags.set("cadenza.notes.start", "owner");
    const s = source();
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await type("Diary\ntoday");
    await waitFor(() => expect(status()).toBe("Saved"));
    expect(s.server.saves()[0]).toMatchObject({ only_you: true });
  });

  it("keeps what is written on the phone while the source is away and sends it when it is back", async () => {
    const s = source();
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await s.reach(false);
    await type("Trip\npack");
    await waitFor(() => expect(status()).toBe("Saved on this phone"));
    const [file] = await notes.of(HOME.id).list();
    expect(file).toMatchObject({ text: { title: "Trip", body: "pack" }, unsent: true });
    expect(s.server.saves()).toHaveLength(0);

    await s.reach(true);
    await waitFor(() => expect(status()).toBe("Saved"));
    expect(s.server.saves()).toHaveLength(1);
    expect((await notes.of(HOME.id).list())[0]?.unsent).toBeFalsy();
  });

  it("opens a note again after the app was closed before it was sent, and sends it", async () => {
    const s = source();
    const first = await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await s.reach(false);
    await act(async () => notePage.type("Half\nwritten"));
    // Closed in the middle: the pause never ended. Going to the background wrote the file.
    await first.unmount();
    await waitFor(async () => expect(await notes.of(HOME.id).list()).toHaveLength(1));
    const [file] = await notes.of(HOME.id).list();

    notePage.reset();
    s.server.state.down = false;
    await show({ place: HOME.id, noteKey: file!.key }, s.place);
    await waitFor(() => expect(notePage.text).toBe("Half\nwritten"));
    await waitFor(() => expect(s.server.saves()).toHaveLength(1));
    expect(s.server.saves()[0]).toMatchObject({ title: "Half", body: "written", live: true });
  });

  it("brings an agent's version into the open note", async () => {
    const s = source();
    s.server.note("t1", "one\ntwo");
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() => expect(notePage.text).toBe("T\none\ntwo"));
    expect(s.server.agentPost("t1", "one\ntwo\nthree")).toBe(true);
    await s.tell("t1");
    await waitFor(() => expect(notePage.text).toBe("T\none\ntwo\nthree"));
    expect(status()).toBe("Saved");
  });

  it("keeps my lines and takes the agent's when both wrote, and says so", async () => {
    const s = source();
    s.server.note("t1", "one\ntwo\nthree");
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() => expect(notePage.text).toBe("T\none\ntwo\nthree"));
    await type("T\nmine\ntwo\nthree");
    await waitFor(() => expect(status()).toBe("Saved"));
    s.server.state.before = () => void s.server.agentPost("t1", "theirs\ntwo\nthree\nfour");
    s.server.idle();
    await type("T\nmine too\ntwo\nthree");
    await waitFor(() => expect(notePage.text).toBe("T\nmine too\ntwo\nthree\nfour"));
    expect(await screen.findByText("Codex on vm-03 changed lines you were writing. Yours were kept.")).toBeTruthy();
    await waitFor(() => expect(s.server.text("t1")).toBe("mine too\ntwo\nthree\nfour"));
  });

  it("a double tap on Show does not press Use this text, which moves into its place", async () => {
    const s = source();
    s.server.note("t1", "published");
    s.server.oldDraft("d9", "t1", "from the old app");
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await screen.findByTestId("note-old");
    await withClock(async (later) => {
      later(1000);
      await tap(screen.getByText("Show"));
      expect(await screen.findByTestId("note-old-text")).toBeTruthy();
      later(150);
      await tap(screen.getByText("Use this text"));
      expect(notePage.text).not.toContain("from the old app");
      later(500);
      await tap(screen.getByText("Use this text"));
      await waitFor(() => expect(notePage.text).toBe("T\nfrom the old app"));
    });
  });

  it("asks about a draft an older app left: Use this text or Discard", async () => {
    const s = source();
    s.server.note("t1", "published");
    s.server.oldDraft("d9", "t1", "from the old app");
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    expect(await screen.findByTestId("note-old")).toBeTruthy();
    await fireEvent.press(screen.getByText("Use this text"));
    await waitFor(() => expect(notePage.text).toBe("T\nfrom the old app"));
    expect(screen.queryByTestId("note-old")).toBeNull();
  });

  it("offers Vim keys only once a keyboard with real keys was used", async () => {
    const s = source();
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await fireEvent.press(screen.getByTestId("note-more"));
    expect(screen.queryByTestId("note-vim")).toBeNull();
    await act(async () => notePage.say({ type: "hardwareKeyboard" }));
    await fireEvent.press(await screen.findByTestId("note-vim"));
    await waitFor(() => expect(notePage.got).toContainEqual({ type: "vim", on: true }));
  });

  it("goes back from the bar and from Vim's :q, and saves on :w", async () => {
    const s = source();
    const view = await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await act(async () => notePage.type("Vim\nnote"));
    await act(async () => notePage.say({ type: "vimCommand", command: "save" }));
    await waitFor(() => expect(s.server.versions("t_1")).toEqual(["note"]));
    await act(async () => notePage.say({ type: "vimCommand", command: "leave" }));
    await fireEvent.press(screen.getByTestId("note-back"));
    expect(jest.mocked(view.shell.nav).mock.calls).toEqual([[{ type: "pop" }], [{ type: "pop" }]]);
  });

  it("tells once that agents read notes as they are written, at access level Everything", async () => {
    noteMocks.flags.set("cadenza.notes.start", "level");
    const s = source(4);
    const view = await show({ place: HOME.id }, s.place);
    expect(await screen.findByTestId("note-notice")).toBeTruthy();
    await fireEvent.press(screen.getByText("Make new notes Only you"));
    expect(view.shell.toast).toHaveBeenCalledWith("New notes start as Only you. This note stays as it is.");
    expect(screen.queryByTestId("note-notice")).toBeNull();
    expect(noteMocks.flags.get("cadenza.notes.start")).toBe("owner");
  });

  it("lets an empty new note go to this phone only, and a written one stay where it is", async () => {
    const s = source();
    const view = await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await fireEvent.press(screen.getByTestId("note-place"));
    await fireEvent.press(screen.getByTestId("note-place-phone"));
    expect(view.shell.nav).toHaveBeenCalledWith({ type: "replace", screen: { name: "canvas", source: PHONE } });
    expect(s.server.saves()).toHaveLength(0);
    await type("Now\nwritten");
    expect(screen.queryByRole("button", { name: /Keep this note in/ })).toBeNull();
  });

  it("sends the last letters also when the source tells of my own save while I type them", async () => {
    const s = source();
    s.server.note("t1", "one");
    const view = await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() => expect(notePage.text).toBe("T\none"));
    await type("T\none, two");
    await waitFor(() => expect(status()).toBe("Saved"));
    await act(async () => notePage.type("T\none, two, three"));
    await s.tell("t1");
    expect(status()).toBe("Saving…");
    await act(async () => jest.advanceTimersByTimeAsync(NOTE_PAUSE_MS));
    expect([status(), s.server.text("t1")]).toEqual(["Saved", "one, two, three"]);
    // The same when the person leaves before the pause ends.
    await act(async () => notePage.type("T\none, two, three, four"));
    await s.tell("t1");
    await view.unmount();
    await waitFor(() => expect(s.server.text("t1")).toBe("one, two, three, four"));
    expect((await notes.of(HOME.id).list())[0]).toMatchObject({ text: { body: "one, two, three, four" }, unsent: false });
  });

  it("keeps what is typed when an older app's draft appears meanwhile", async () => {
    const s = source();
    s.server.note("t1", "one");
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() => expect(notePage.text).toBe("T\none"));
    await act(async () => notePage.type("T\none\nsecond"));
    s.server.oldDraft("d7", "t1", "private");
    await s.tell("t1");
    await act(async () => jest.advanceTimersByTimeAsync(NOTE_PAUSE_MS));
    expect(await screen.findByTestId("note-old")).toBeTruthy();
    expect(notePage.text).toBe("T\none\nsecond");
    await fireEvent.press(screen.getByText("Discard"));
    await waitFor(() => expect(s.server.text("t1")).toBe("one\nsecond"));
    expect(status()).toBe("Saved");
  });

  it("says who can read a new note once leaving the app gave it its first version", async () => {
    jest.mocked(AppState.addEventListener).mockClear();
    const s = source();
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await type("Plan\nsecret");
    await waitFor(() => expect(status()).toBe("Saved"));
    expect(screen.getByTestId("note-who")).toHaveTextContent("Only you");
    const heard = jest.mocked(AppState.addEventListener).mock.calls.flatMap(([kind, f]) => (kind === "change" ? [f] : []));
    await act(async () => heard.forEach((f) => (f as (s: string) => void)("background")));
    await waitFor(() => expect(s.server.versions("t_1")).toEqual(["secret"]));
    expect(await screen.findByText("All my agents")).toBeTruthy();
  });

  it("follows a new note the source kept by itself: who can read it, and an agent's version", async () => {
    const s = source();
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await type("Plan\none");
    await waitFor(() => expect(status()).toBe("Saved"));
    const [draft] = [...s.server.drafts.keys()];
    s.server.idle();
    await s.tell("t_1", draft);
    expect(await screen.findByText("All my agents")).toBeTruthy();
    expect(s.server.agentPost("t_1", "one\ntwo")).toBe(true);
    await s.tell("t_1", "p_2");
    await waitFor(() => expect(notePage.text).toBe("Plan\none\ntwo"));
  });

  it("asks a source that once took notes to keep nothing after it went back to an older server", async () => {
    noteMocks.flags.set(notesFeatureKey(HOME.id), "1");
    const s = source();
    const view = await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await type("Private\nthought");
    await waitFor(() => expect(status()).toBe("Saved"));
    s.says.features = ["editing"];
    await view.unmount();
    await waitFor(() => expect(noteMocks.flags.has(notesFeatureKey(HOME.id))).toBe(false));
    expect(publishes(s)).toHaveLength(0);
    expect((await notes.of(HOME.id).list())[0]?.text.body).toBe("thought");
  });

  it("sends nothing to a server older than what the phone remembers of it, and says why", async () => {
    noteMocks.flags.set(notesFeatureKey(HOME.id), "1");
    const s = source(2, ["editing"]);
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await type("Private\nthought");
    expect(await screen.findByText(/Home runs a version older than 0.3.7, which doesn't support notes/)).toBeTruthy();
    expect(s.server.saves()).toHaveLength(0);
    expect((await notes.of(HOME.id).list())[0]).toMatchObject({ text: { body: "thought" }, unsent: true });
  });

  it("opens the version its strip names, with the note underneath", async () => {
    const s = source();
    s.server.note("t1", "one\ntwo");
    const view = await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() => expect(notePage.text).toBe("T\none\ntwo"));
    s.server.agentPost("t1", "theirs\ntwo");
    await type("T\nmine\ntwo");
    await fireEvent.press(await screen.findByText("Show version 2"));
    expect(view.shell.nav).toHaveBeenCalledWith({
      type: "push",
      screen: { name: "artifact", source: HOME.id, id: "t1", version: 2 },
    });
  });

  it("doesn't call a note published while its page is switched off or ended", async () => {
    const s = source();
    s.server.note("t1", "one");
    const copy = { id: "c1", audience: "public", state: "public", sync: "manual", version: 1, behind: 0 };
    s.says.copies = [
      { ...copy, off: true },
      { ...copy, id: "c2", ended: true, ends_at: 1 },
    ];
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() => expect(s.server.calls.some((c) => c.path === "/api/v1/artifacts/t1/copies")).toBe(true));
    await waitFor(() => expect(screen.getByTestId("note-who")).not.toHaveTextContent("…"));
    expect(screen.getByTestId("note-who")).not.toHaveTextContent(/Published/);
  });

  it("shows the agent answer in the note menu", async () => {
    const s = source();
    s.server.note("t1", "one");
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() => expect(screen.getByTestId("note-who")).toHaveTextContent("All my agents"));
    await fireEvent.press(screen.getByTestId("note-more"));
    expect(screen.getByTestId("note-access")).toHaveAccessibleName("Agent access, All my agents");
  });

  it("says how many people can open the note once others are in", async () => {
    const s = source(2, ["editing", "notes", "share"]);
    s.server.note("t1", "one");
    s.says.people = [{ state: "in" }, { state: "invited" }];
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() =>
      expect(screen.getByTestId("note-who")).toHaveTextContent(`All my agents · ${S.member.count(2)} · ${S.member.invited(1)}`),
    );
  });

  it("says that a public page shows the note, when it takes new text, and updates it now", async () => {
    const s = source();
    s.server.note("t1", "one");
    const copy = { id: "c1", audience: "public", state: "live", sync: "auto", version: 1, behind: 0 };
    s.says.copies = [{ ...copy, waits_until: Date.now() + 60_000 }];
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    expect(await screen.findByText("Published · updates 10 min after the last change")).toBeTruthy();
    expect(screen.getByTestId("note-who")).toHaveTextContent("Published");
    s.says.copies = [copy];
    await fireEvent.press(screen.getByText("Update now"));
    expect(await screen.findByText("Published · up to date")).toBeTruthy();
    expect(s.server.calls.filter((c) => c.path === "/api/v1/copies/c1/update")).toHaveLength(1);
    expect(screen.queryByText("Update now")).toBeNull();
  });
});
