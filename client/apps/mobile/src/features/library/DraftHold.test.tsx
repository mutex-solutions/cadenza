// Holding a row at the top of the library: a menu for each kind of writing there, and what its Delete and Rename do.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import * as Haptics from "expo-haptics";
import { DraftHold, type DraftText } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { createClient } from "@cadenza/app-transport";
import { PHONE } from "../../lib/notes/store";
import { screenReaderProblems } from "../../test/a11y";
import { libItem } from "../../test/library";
import { noteMocks } from "../../test/noteMocks";
import { aSource, shellOf } from "../../test/shellSources";
import { forgetUnsavedCanvases, unsavedCanvases } from "../canvas/unsavedCanvases";
import { openNotes } from "../note/openNotes";
import { sourceLink } from "../note/sourceLink";
import { DraftRows } from "./DraftRows";
import { ItemRow } from "./ItemRow";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../note/notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("expo-haptics", () => ({
  impactAsync: jest.fn(async () => undefined),
  ImpactFeedbackStyle: { Medium: "medium" },
}));

const HOME = aSource("http://cz.local", "Home");
const text = (title: string, body = "words"): DraftText => ({ title, body, files: [] });
const store = (place: string) => noteMocks.notes.of(place);

async function library() {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  const { shell, Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
  const toast = shell.toast as jest.Mock;
  const show = () => render(<DraftRows now={60_000} />, { wrapper: Wrapper });
  /** Presses Undo in the newest message. */
  const undo = () => act(async () => (toast.mock.calls.at(-1) as unknown as [string, () => void])[1]());
  const said = () => (toast.mock.calls.at(-1) as unknown[] | undefined)?.[0];
  const link = (state?: unknown) => sourceLink({ id: HOME.id, name: "Home", client }, state ? { state } : {}, () => true);
  return { server, client, shell, show, undo, said, link };
}

const hold = async (id: string) => fireEvent(await screen.findByTestId(id), "longPress");
const menu = () => screen.getAllByRole("menuitem").map((m) => String(m.props.accessibilityLabel).split(",")[0]);
/** Held, Delete, and Delete again in the question. */
async function remove(id: string) {
  await hold(id);
  await fireEvent.press(screen.getByTestId("row-delete"));
  await fireEvent.press(screen.getByTestId("confirm-action"));
}

describe("holding a row of something written", () => {
  beforeEach(() => {
    noteMocks.reset();
    jest.clearAllMocks();
  });
  afterEach(() => act(async () => forgetUnsavedCanvases(HOME.id)));

  it("holds as every row of the library does: the same wait, buzz, hint and screen reader action", async () => {
    await store(PHONE).put({ key: "n1", text: text("Secret"), updatedAt: 3 });
    const l = await library();
    await l.show();
    const row = await screen.findByTestId("note-n1");
    const { accessibilityHint, accessibilityActions } = row.props;
    await fireEvent(row, "accessibilityAction", { nativeEvent: { actionName: "longpress" } });
    expect(screen.getByTestId("row-menu")).toBeTruthy();
    expect(Haptics.impactAsync).not.toHaveBeenCalled();
    await fireEvent(row, "longPress");
    expect(Haptics.impactAsync).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
    await screen.unmount();
    await render(<ItemRow item={libItem("a1")} place={{ first: true, last: true }} now={1} onOpen={jest.fn()} onMenu={jest.fn()} />);
    expect(screen.getByTestId("row-a1").props).toMatchObject({ accessibilityHint, accessibilityActions });
  });

  describe("a note on this phone only", () => {
    const note = { key: "n1", text: text("Secret"), updatedAt: 3, versions: [{ at: 1, text: text("Older") }] };

    it("opens, is renamed, moved or deleted, and never archived", async () => {
      await store(PHONE).put(note);
      const l = await library();
      await l.show();
      await hold("note-n1");
      expect(screen.getByRole("header", { name: "Secret" })).toBeTruthy();
      expect(menu()).toEqual(["Open", "Rename", "Move to a source", "Delete"]);
      await fireEvent.press(screen.getByTestId("row-open"));
      expect(l.shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "canvas", source: PHONE, note: "n1" } });
      expect(l.server.calls.filter((c) => c.method !== "GET")).toEqual([]);
    });

    it("goes with its earlier texts, and nothing else does; Undo brings all of it back", async () => {
      await store(PHONE).put(note);
      await store(PHONE).put({ key: "n2", text: text("Other"), updatedAt: 2 });
      const l = await library();
      await l.show();
      await hold("note-n1");
      await fireEvent.press(screen.getByTestId("row-delete"));
      expect(screen.getByRole("header", { name: "Delete this note?" })).toBeTruthy();
      expect(await store(PHONE).get("n1")).toBeTruthy();
      await fireEvent.press(screen.getByTestId("confirm-action"));
      await waitFor(() => expect(l.said()).toBe("Deleted “Secret”"));
      expect((await store(PHONE).list()).map((r) => r.key)).toEqual(["n2"]);
      expect(screen.queryByTestId("confirm-sheet")).toBeNull();
      await l.undo();
      expect(await store(PHONE).get("n1")).toEqual(note);
      expect(l.said()).toBe("“Secret” is back");
    });

    it("is renamed on the phone, with Undo", async () => {
      await store(PHONE).put(note);
      const l = await library();
      await l.show();
      await hold("note-n1");
      await fireEvent.press(screen.getByTestId("row-rename"));
      await fireEvent.changeText(screen.getByTestId("rename-title"), " Plan ");
      await fireEvent.press(screen.getByTestId("rename-save"));
      expect(await screen.findByText("Plan")).toBeTruthy();
      expect(await store(PHONE).get("n1")).toMatchObject({ text: text("Plan"), versions: note.versions });
      await l.undo();
      expect(await store(PHONE).get("n1")).toMatchObject({ text: text("Secret") });
    });

    it("moves to a source from its row", async () => {
      await store(PHONE).put(note);
      const l = await library();
      await l.show();
      await hold("note-n1");
      await fireEvent.press(screen.getByTestId("row-move"));
      await fireEvent.press(screen.getByTestId("note-move-only-you"));
      await waitFor(() => expect(l.said()).toBe("Moved to Home."));
      expect(await store(PHONE).list()).toEqual([]);
      expect(l.server.saves()[0]).toMatchObject({ title: "Secret", only_you: true });
      expect(screen.queryByTestId("note-move-sheet")).toBeNull();
    });

    it("stays while it is being moved, or its page still writes it", async () => {
      await store(PHONE).put(note);
      const l = await library();
      await l.show();
      let moved: () => void = () => undefined;
      void store(PHONE).request("n1", () => new Promise((r) => (moved = r)));
      await remove("note-n1");
      expect(await screen.findByText(/still being saved/)).toBeTruthy();
      expect(await store(PHONE).get("n1")).toEqual(note);
      await act(async () => moved());
      openNotes.add(PHONE, "n1");
      await fireEvent.press(screen.getByTestId("confirm-action"));
      expect(await store(PHONE).get("n1")).toEqual(note);
      openNotes.remove(PHONE, "n1");
      await fireEvent.press(screen.getByTestId("confirm-action"));
      await waitFor(async () => expect(await store(PHONE).list()).toEqual([]));
      expect(l.said()).toBe("Deleted “Secret”");
    });
  });

  describe("a note with words waiting to be sent", () => {
    const waiting = (l: Awaited<ReturnType<typeof library>>, more: object = {}) => ({
      key: "n2",
      text: text("Trip"),
      updatedAt: 2,
      unsent: true,
      state: l.link().snapshot(text("Trip")),
      ...more,
    });

    it("has no Move, and is deleted without a connection: nothing is sent any more. Undo waits again", async () => {
      const l = await library();
      const record = waiting(l);
      await store(HOME.id).put(record);
      l.server.state.down = true;
      await l.show();
      await hold("note-n2");
      expect(menu()).toEqual(["Open", "Rename", "Delete"]);
      const waits = jest.fn();
      const stop = openNotes.onWaiting(waits);
      await fireEvent.press(screen.getByTestId("row-delete"));
      await fireEvent.press(screen.getByTestId("confirm-action"));
      await waitFor(() => expect(l.said()).toBe("Deleted “Trip”"));
      expect(await store(HOME.id).list()).toEqual([]);
      await l.undo();
      expect(await store(HOME.id).list()).toEqual([record]);
      expect(waits).toHaveBeenCalledWith(HOME.id);
      stop();
    });

    it("takes what the source has of it, too, and can be sent again after Undo", async () => {
      const l = await library();
      const link = l.link();
      await link.save(text("Trip", "sent"));
      const { draftId } = link.snapshot();
      await store(HOME.id).put(waiting(l, { text: text("Trip", "sent, and more"), state: link.snapshot(), draftId }));
      await l.show();
      await remove("note-n2");
      await waitFor(() => expect(l.said()).toBe("Deleted “Trip”"));
      expect(l.server.drafts.size).toBe(0);
      expect(await store(HOME.id).list()).toEqual([]);
      await l.undo();
      const back = (await store(HOME.id).get("n2"))!;
      expect(back.text.body).toBe("sent, and more");
      await l.link(back.state).save(back.text);
      expect([...l.server.drafts.values()]).toMatchObject([{ body: "sent, and more", only_you: true }]);
    });

    it("stays when its source has it and can't be asked", async () => {
      const l = await library();
      const link = l.link();
      await link.save(text("Trip"));
      await store(HOME.id).put(waiting(l, { state: link.snapshot(), draftId: link.snapshot().draftId }));
      await l.show();
      l.server.state.down = true;
      await remove("note-n2");
      expect(await screen.findByText(/Home has this note too and can't be reached now/)).toBeTruthy();
      expect(await store(HOME.id).list()).toHaveLength(1);
    });

    it("stays while it is being sent at that moment", async () => {
      const l = await library();
      await store(HOME.id).put(waiting(l));
      await l.show();
      let sent: () => void = () => undefined;
      void store(HOME.id).request("n2", () => new Promise((r) => (sent = r)));
      await remove("note-n2");
      expect(await screen.findByText(/still being saved/)).toBeTruthy();
      expect(await store(HOME.id).list()).toHaveLength(1);
      await act(async () => sent());
    });

    it("offers for words in a closed note only to open and to delete them", async () => {
      const l = await library();
      await store(HOME.id).put(waiting(l, { closed: true, artifactId: "t_9" }));
      await l.show();
      await hold("note-n2");
      expect(menu()).toEqual(["Open", "Delete"]);
      await fireEvent.press(screen.getByTestId("row-delete"));
      expect(screen.getByRole("header", { name: "Delete my words?" })).toBeTruthy();
      l.server.calls.length = 0;
      await fireEvent.press(screen.getByTestId("confirm-action"));
      await waitFor(async () => expect(await store(HOME.id).list()).toEqual([]));
      expect(l.server.calls.filter((c) => c.method !== "GET")).toEqual([]);
    });
  });

  describe("a draft on a source", () => {
    async function drafted() {
      const l = await library();
      const link = l.link();
      await link.save(text("Plan"));
      const id = link.snapshot().draftId!;
      return { ...l, link, id };
    }

    it("is deleted there and on this phone, and Undo brings its text back for you only", async () => {
      const l = await drafted();
      await store(HOME.id).put({ key: "n3", text: text("Plan"), updatedAt: 1, unsent: false, state: l.link.snapshot(), draftId: l.id });
      await l.show();
      await hold(`draft-${l.id}`);
      expect(menu()).toEqual(["Open", "Rename", "Delete"]);
      await fireEvent.press(screen.getByTestId("row-delete"));
      await fireEvent.press(screen.getByTestId("confirm-action"));
      await waitFor(() => expect(l.said()).toBe("Deleted “Plan”"));
      expect(l.server.drafts.size).toBe(0);
      expect(await store(HOME.id).list()).toEqual([]);
      await waitFor(() => expect(screen.queryByText("Plan")).toBeNull());
      await l.undo();
      expect(await screen.findByText("Plan")).toBeTruthy();
      expect([...l.server.drafts.values()]).toMatchObject([{ title: "Plan", body: "words", live: true, only_you: true }]);
    });

    it("stays when another device wrote in it since the row was read", async () => {
      const l = await drafted();
      await l.show();
      await hold(`draft-${l.id}`);
      await l.link.save(text("Plan", "words from the laptop"));
      await fireEvent.press(screen.getByTestId("row-delete"));
      await fireEvent.press(screen.getByTestId("confirm-action"));
      expect(await screen.findByText(/was written in just now/)).toBeTruthy();
      expect(l.server.drafts.get(l.id)?.body).toBe("words from the laptop");
    });

    it("is renamed there, with Undo", async () => {
      const l = await drafted();
      await l.show();
      await hold(`draft-${l.id}`);
      await fireEvent.press(screen.getByTestId("row-rename"));
      await fireEvent.changeText(screen.getByTestId("rename-title"), "Better");
      await fireEvent.press(screen.getByTestId("rename-save"));
      expect(await screen.findByText("Better")).toBeTruthy();
      expect(l.server.drafts.get(l.id)).toMatchObject({ title: "Better", body: "words", live: true });
      await l.undo();
      await waitFor(() => expect(l.server.drafts.get(l.id)?.title).toBe("Plan"));
    });
  });

  describe("text that was not saved yet", () => {
    const typed = (l: Awaited<ReturnType<typeof library>>, body: string) =>
      unsavedCanvases.keep(unsavedCanvases.owner(HOME.id), "new", {
        error: undefined,
        content: text("Never saved", body),
        hold: new DraftHold(l.client, undefined, (n) => new Uint8Array(n)),
      });
    const bodies = (l: Awaited<ReturnType<typeof library>>) =>
      unsavedCanvases.waiting(unsavedCanvases.owner(HOME.id), l.client).map((k) => k.draft.content.body);

    it("offers Open and Delete; Delete takes the one the row shows, and Undo brings it back", async () => {
      const l = await library();
      l.server.state.down = true;
      typed(l, "first");
      typed(l, "second");
      await l.show();
      await hold("draft-unsaved");
      expect(menu()).toEqual(["Open", "Delete"]);
      await fireEvent.press(screen.getByTestId("row-delete"));
      await fireEvent.press(screen.getByTestId("confirm-action"));
      await waitFor(() => expect(l.said()).toBe("Deleted “Never saved”"));
      expect(bodies(l)).toEqual(["first"]);
      await l.undo();
      expect(bodies(l)).toEqual(["first", "second"]);
    });

    it("stays while it is being saved", async () => {
      const l = await library();
      typed(l, "first");
      unsavedCanvases.waiting(unsavedCanvases.owner(HOME.id), l.client)[0]!.saving = Promise.resolve();
      await l.show();
      await remove("draft-unsaved");
      expect(await screen.findByText(/is being saved/)).toBeTruthy();
      expect(bodies(l)).toEqual(["first"]);
    });
  });
});
