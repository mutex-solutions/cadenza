import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { PHONE } from "../../lib/notes/store";
import { NOTE_PAUSE_MS } from "../../lib/notes/timing";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { HOME, source } from "../../test/noteSource";
import { InSource } from "../../test/source";
import { shellOf } from "../../test/shellSources";
import { NoteScreen, type NotePlace } from "./NoteScreen";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

async function show(at: Parameters<typeof NoteScreen>[0]["at"], place?: NotePlace) {
  const home = place ? { ...HOME, name: place.name } : HOME;
  const { Wrapper } = shellOf([home], { signedIn: [home.id], client: place?.client });
  await render(<NoteScreen at={at} place={place} />, { wrapper: Wrapper });
}

/** The person types and stops. */
async function write(text: string) {
  await act(async () => notePage.type(text));
  await act(async () => jest.advanceTimersByTimeAsync(NOTE_PAUSE_MS));
}

describe("Note readers", () => {
  beforeEach(() => {
    jest.useFakeTimers();
    notePage.reset();
    noteMocks.reset();
  });
  afterEach(() => {
    jest.useRealTimers();
  });

  it.each(["share", "mentions"])("keeps confirmed readers on a failed %s refresh", async (feature) => {
    const s = source(2, ["editing", "notes", feature]);
    s.server.note("t1", "one");
    s.says.people = [{ state: "in" }, { state: "invited" }];
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    const who = () => screen.getByTestId("note-who");
    await waitFor(() => expect(who()).toHaveTextContent(/Shared with 1/));
    s.says.sharingDown = true;
    const reads = () => s.server.calls.filter((c) => c.path.endsWith("/sharing")).length;
    const before = reads();
    await s.resync();
    expect(reads()).toBeGreaterThan(before);
    expect(who()).toHaveTextContent(/Shared with 1/);
    s.says.sharingDown = false;
    s.says.people = [];
    await s.resync();
    expect(who()).not.toHaveTextContent(/Shared with 1/);
  });

  it.each(["share", "mentions"])("does not claim a note is private after the first %s read fails", async (feature) => {
    const s = source(2, ["editing", "notes", feature]);
    s.says.access = { ...s.says.access, rule: "owner", hidden: true, readers: 0 };
    s.says.sharingDown = true;
    s.server.note("t1", "one");
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    expect(screen.getByTestId("note-who")).toHaveTextContent("Couldn't load sharing.");
  });

  it("counts readers on a source with mentions but no share flag", async () => {
    const s = source(2, ["editing", "notes", "mentions"]);
    s.says.access = { ...s.says.access, rule: "owner", hidden: true, readers: 0 };
    s.says.people = [
      { person: { id: "p2", name: "Mai Tran", handle: "mai", server: "home.test" }, state: "in", role: "view" },
      { state: "in", closed: true },
      { state: "invited" },
    ];
    s.server.note("t_1", "Talk to @mai");
    await show({ place: HOME.id, artifactId: "t_1" }, s.place);
    await waitFor(() => expect(notePage.got).toContainEqual(expect.objectContaining({ type: "mentions", names: { mai: "in" } })));
    expect(screen.getByTestId("note-who")).toHaveTextContent("Agents: Only you · Shared with 1 · 1 invited");
  });
  it("says that somebody was invited while only you can open it", async () => {
    const s = source(2, ["editing", "notes", "mentions"]);
    s.says.access = { ...s.says.access, rule: "owner", hidden: true, readers: 0 };
    s.says.people = [{ person: { id: "p2", name: "Mai Tran", handle: "mai", server: "home.test" }, state: "invited", role: "view" }];
    s.server.note("t_1", "Talk to @mai");
    await show({ place: HOME.id, artifactId: "t_1" }, s.place);
    await waitFor(() => expect(screen.getByTestId("note-who")).toHaveTextContent("Only you · 1 invited"));
  });
  it("gives the editor only the shared names to light for mentions", async () => {
    const s = source(4, ["editing", "notes", "mentions"]);
    s.says.people = [{ person: { id: "p2", name: "Mai Tran", handle: "mai", server: "home.test" }, state: "invited", role: "view" }];
    s.server.note("t_1", "Talk to @mai");
    await show({ place: HOME.id, artifactId: "t_1" }, s.place);
    await waitFor(() => expect(notePage.got).toContainEqual(expect.objectContaining({ type: "mentions", names: { mai: "invited" } })));
  });
  it("keeps mention requests in a sheet off the writing area", async () => {
    const s = source(4, ["editing", "notes", "share", "mentions"]);
    s.says.questions = [
      { person: { id: "p2", name: "Mai Tran", handle: "mai", server: "home.test" }, by_kind: "agent", by_id: "s1", excerpt: "Ask @mai." },
    ];
    s.server.note("t_1", "Ask @mai.");
    await show({ place: HOME.id, artifactId: "t_1" }, s.place);
    await fireEvent.press(await screen.findByText("Review mentions"));
    expect(screen.getByText(/Ask @mai/)).toBeTruthy();
  });

  it("starts a new note as Only you, says nothing of agents reading along, and tells the server", async () => {
    const s = source(4);
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await write("Plan");
    await waitFor(() => expect(s.server.saves()).toHaveLength(1));
    expect(s.server.saves()[0]?.only_you).toBe(true);
    expect(screen.queryByTestId("note-notice")).toBeNull();
  });

  it.each([
    [2, "Agents will see the title"],
    [4, "All my agents"],
  ])("says from the start what will be true of a new note that follows level %i", async (level, words) => {
    noteMocks.flags.set("cadenza.notes.start", "level");
    const s = source(level);
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await waitFor(() => expect(screen.getByTestId("note-who")).toHaveTextContent(words));
    expect(screen.queryByText("Only you")).toBeNull();
  });

  it("lets the person allow agents in one press, before the note had a version", async () => {
    const s = source();
    // As CanvasPage shows it: inside its source, which the access sheet asks.
    const shell = shellOf([HOME], { signedIn: [HOME.id], client: s.place.client });
    await render(
      <InSource client={s.place.client} sourceId={HOME.id}>
        <NoteScreen at={{ place: HOME.id }} place={s.place} />
      </InSource>,
      { wrapper: shell.Wrapper },
    );
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    await fireEvent.press(screen.getByRole("button", { name: "Only you" }));
    await waitFor(() => expect(shell.shell.toast).toHaveBeenCalledWith("Write something first, then choose who can read it."));
    expect(screen.queryByTestId("access-sheet")).toBeNull();
    await write("Plan");
    await fireEvent.press(screen.getByRole("button", { name: "Only you" }));
    expect(await screen.findByTestId("access-sheet")).toBeTruthy();
    expect(s.server.versions("t_1")).toHaveLength(1);
  });

  it.each(["Studio West", "NorthwestArchitectureStudioLongName", "This phone only"])(
    "keeps the readers together below %s when crowded",
    async (name) => {
      const local = name === "This phone only";
      await show({ place: local ? PHONE : HOME.id }, local ? undefined : { ...source().place, name });
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      const place = screen.getByTestId("note-place");
      expect(place).toHaveTextContent(local ? name : `In ${name}`);
      expect(place.parent).toHaveStyle({ flexWrap: "wrap" });
      const who = screen.getByTestId("note-who");
      expect(who).toHaveTextContent("Only you");
      const readers = who.parent?.parent;
      expect(readers?.parent).toBe(place.parent);
      expect(readers).toHaveStyle({ maxWidth: "100%", flexDirection: "row" });
      expect(screen.getByText("·", { includeHiddenElements: true }).parent).toBe(readers);
    },
  );

  it.each([false, true])("lets the readers action wrap beside its icon (saved: %s)", async (saved) => {
    const s = source();
    if (saved) s.server.note("t1", "one");
    await show({ place: HOME.id, artifactId: saved ? "t1" : undefined }, s.place);
    await waitFor(() => expect(screen.getByTestId("note-who")).toHaveTextContent(saved ? "All my agents" : "Only you"));
    expect(screen.getByTestId("note-who")).toHaveStyle({ flexShrink: 1 });
  });
});
