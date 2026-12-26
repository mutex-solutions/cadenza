import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { AppState } from "react-native";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { askServerHas, NoteHold } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { createClient, type SyncEngine } from "@cadenza/app-transport";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Notes, PHONE } from "../../lib/notes/store";
import { sourceAuth } from "../../lib/sourceAuth";
import type { SourceToken } from "../../lib/sourceStore";
import { notesFeatureKey } from "../../lib/storeKeys";
import { NOTE_PAUSE_MS } from "../../lib/notes/session";
import { memoryDisk } from "../../test/noteDisk";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { aSource, shellOf } from "../../test/shellSources";
import { tap, withClock } from "../../test/tap";
import { NoteScreen, type NotePlace } from "./NoteScreen";
import { notes } from "./notes";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

const HOME = aSource("https://home.test", "Home");

const EVERYONE = { artifact_id: "t", rule: "agents", hidden: false, readers: 2, editors: [], grants: [] };

/** A source: the stand-in server, a client to it, and a sync engine the test speaks through. */
function source(level = 2, features = ["editing", "notes"]) {
  const says = { features, copies: [] as Partial<SentCopy>[] };
  const server = noteServer((call) => {
    if (/\/artifacts\/[^/]+\/access$/.test(call.path)) return { body: EVERYONE };
    if (/\/artifacts\/[^/]+\/copies$/.test(call.path)) return { body: { copies: says.copies } };
    if (/\/copies\/[^/]+\/update$/.test(call.path)) return { body: {} };
    if (call.path.endsWith("/access")) return { body: { level, new_readers: 0, readers: 0, agents: [] } };
    if (call.path === "/api/v1/version") return { body: { version: "0.3.5", features: says.features } };
    return undefined;
  });
  const client = createClient({ fetch: server.fetch });
  const heard = { state: new Set<() => void>(), events: new Set<(e?: Told) => void>() };
  let connection = "live";
  const sync = {
    getState: () => ({ connection }),
    subscribe: (f: () => void) => (heard.state.add(f), () => heard.state.delete(f)),
    onChange: (f: (e?: Told) => void) => (heard.events.add(f), () => heard.events.delete(f)),
  } as unknown as SyncEngine;
  const files = { picture: async (f: { sha256: string }) => `data:image/png;base64,${f.sha256.slice(0, 4)}` };
  const place: NotePlace = { id: HOME.id, name: "Home", client, sync, files };
  return {
    server,
    says,
    client,
    place,
    /** The source is away, or back. */
    async reach(up: boolean) {
      server.state.down = !up;
      connection = up ? "live" : "offline";
      await act(async () => heard.state.forEach((f) => f()));
    },
    /** The source tells of a change to a note. */
    async tell(thread: string, ref?: string) {
      await act(async () => heard.events.forEach((f) => f({ kind: "draft.changed", thread, ref })));
    },
  };
}

type Told = { kind: string; thread?: string; ref?: string };

async function show(at: Parameters<typeof NoteScreen>[0]["at"], place?: NotePlace, client = place?.client) {
  const s = shellOf([HOME], { signedIn: [HOME.id], client });
  const view = await render(<NoteScreen at={at} place={place} />, { wrapper: s.Wrapper });
  return { ...s, ...view };
}

/** The person types and stops. */
async function type(text: string) {
  await act(async () => notePage.type(text));
  await act(async () => jest.advanceTimersByTimeAsync(NOTE_PAUSE_MS));
}

const status = () => screen.getByTestId("note-status").props.accessibilityLabel as string;
const publishes = (s: ReturnType<typeof source>) => s.server.calls.filter((c) => c.path.endsWith("/publish"));

describe("NoteScreen", () => {
  beforeEach(() => {
    jest.useFakeTimers();
    notePage.reset();
    noteMocks.reset();
  });
  afterEach(() => {
    jest.useRealTimers();
  });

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
    expect(await screen.findByText("Codex on vm-03 changed lines you were writing. Yours stayed.")).toBeTruthy();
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

  it("shows Tick on a checklist line only", async () => {
    const s = source();
    await show({ place: HOME.id }, s.place);
    await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
    expect(screen.queryByTestId("note-tick")).toBeNull();
    await act(async () => notePage.select({ from: 3, to: 3, task: "open" }));
    await fireEvent.press(screen.getByLabelText("Tick"));
    expect(notePage.got.at(-1)).toEqual({ type: "do", action: "tick" });
    await act(async () => notePage.select({ from: 3, to: 3, task: "done" }));
    expect(screen.getByLabelText("Untick")).toBeTruthy();
    await act(async () => notePage.select({ from: 0, to: 0, task: null }));
    expect(screen.queryByTestId("note-tick")).toBeNull();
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
    const s = source(4);
    await show({ place: HOME.id }, s.place);
    expect(await screen.findByTestId("note-notice")).toBeTruthy();
    await fireEvent.press(screen.getByText("Make new notes Only you"));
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
    expect(await screen.findByText("All your agents can read this")).toBeTruthy();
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
    expect(await screen.findByText("All your agents can read this")).toBeTruthy();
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
    expect(await screen.findByText(/Home is older than 0.3.7 and can't take notes yet/)).toBeTruthy();
    expect(s.server.saves()).toHaveLength(0);
    expect((await notes.of(HOME.id).list())[0]).toMatchObject({ text: { body: "thought" }, unsent: true });
  });

  it("gives the page the note's pictures by their names, and no other file", async () => {
    const s = source();
    s.server.note("t1", "![plan](plan.png)");
    const file = (name: string, type: string, c: string) => ({ sha256: c.repeat(64), name, type, size: 3 });
    s.server.notes.get("t1")!.versions[0]!.files = [file("plan.png", "image/png", "a"), file("notes.pdf", "application/pdf", "b")];
    await show({ place: HOME.id, artifactId: "t1" }, s.place);
    await waitFor(() => expect(notePage.got).toContainEqual({ type: "pictures", urls: { "plan.png": "data:image/png;base64,aaaa" } }));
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

  describe("on this phone only", () => {
    it("is deleted from the phone after the person agrees", async () => {
      const s = source();
      const view = await show({ place: PHONE }, undefined, s.client);
      await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
      await type("Secret\nplan");
      await fireEvent.press(screen.getByTestId("note-more"));
      await fireEvent.press(screen.getByTestId("note-delete"));
      expect(await notes.of(PHONE).list()).toHaveLength(1);
      await fireEvent.press(screen.getByText("Delete"));
      await waitFor(() => expect(view.shell.nav).toHaveBeenCalledWith({ type: "pop" }));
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
      expect(await screen.findByText(/Home is older than 0.3.7 and can't take notes yet/)).toBeTruthy();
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
