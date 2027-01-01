import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { DraftHold } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { fakeDisk } from "../../test/disk";
import { fakeLibrary, shellWith, sourceLib } from "../../test/library";
import { aSource, keptDrafts, shellOf } from "../../test/shellSources";
import { fakeClient } from "../../test/source";
import { canvasSaved, forgetUnsavedCanvases, unsavedCanvases } from "../canvas/unsavedCanvases";
import { PHONE } from "../../lib/notes/store";
import { noteMocks } from "../../test/noteMocks";
import { DraftRows } from "./DraftRows";
import { screenReaderProblems } from "../../test/a11y";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../note/notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);

const HOME = aSource("http://cz.local", "Home");

describe("DraftRows", () => {
  beforeEach(() => noteMocks.reset());

  it("lists the notes only this phone has, and not twice a new note the source lists too", async () => {
    const text = (title: string) => ({ title, body: "", files: [] });
    await noteMocks.notes.of(PHONE).put({ key: "n1", text: text("Secret"), updatedAt: 3 });
    await noteMocks.notes.of(HOME.id).put({ key: "n2", text: text("Trip, newer"), updatedAt: 2, unsent: true, draftId: "d7" });
    const { client } = fakeClient({
      drafts: { drafts: [{ id: "d7", title: "Trip", updated_at: 1, live: true }] },
      version: { features: ["notes"] },
    });
    const { shell, Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByRole("button", { name: "Secret, This phone only" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Trip, newer, Saved on this phone · goes to Home" })).toBeTruthy();
    expect(screen.queryByTestId("draft-d7")).toBeNull();
    await fireEvent.press(screen.getByTestId("note-n1"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "canvas", source: PHONE, note: "n1" } });
  });

  it("calls a note without a title by its first line, and finds it by the words in its text", async () => {
    const text = { title: "Secret", body: "oat milk", files: [] };
    await noteMocks.notes.of(PHONE).put({ key: "n1", text, updatedAt: 3 });
    const list = { drafts: [{ id: "d1", title: "", first_line: "Zebra1", updated_at: 1 }], searched: true };
    const { client, call } = fakeClient({ drafts: list, version: { features: ["notes"] } });
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    const { rerender } = await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByRole("button", { name: "Zebra1, note, only you" })).toBeTruthy();
    await rerender(<DraftRows now={60_000} query="Milk" />);
    expect(await screen.findByRole("button", { name: "Zebra1, note, only you" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Secret, This phone only" })).toBeTruthy();
    expect(call).toHaveBeenCalledWith("drafts", { query: { q: "milk" } });
    list.drafts = [];
    await rerender(<DraftRows now={60_000} query="eggs" />);
    expect(screen.queryByRole("button", { name: /only you/ })).toBeNull();
  });

  it("keeps other matches and retries only the limited source", async () => {
    const work = aSource("http://work.local", "Work");
    const searches = [0, 0];
    const source = (i: number) =>
      fakeClient({
        version: { features: ["notes"] },
        drafts: (o?: { query?: { q?: string } }) => {
          if (o?.query?.q) {
            const count = (searches[i] = (searches[i] ?? 0) + 1);
            if (i === 0 && count > 1) throw new Error("offline");
            if (i === 1 && count === 1) throw new ApiError("rate_limited", "wait", 429, undefined, undefined, { retryAfter: 2 });
          }
          return { drafts: [{ id: `d${i}`, title: `Zebra${i}`, updated_at: 1 }], searched: true };
        },
      }).client;
    const { Wrapper, sources } = shellOf([HOME, work], { signedIn: [HOME.id, work.id], client: source(0) });
    const client = source(1);
    Object.assign(sources.conns[work.id]!, { client, drafts: keptDrafts({ client }, work.id) });
    const { rerender } = await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    await screen.findByTestId("draft-d0");
    jest.useFakeTimers();
    try {
      await rerender(<DraftRows now={60_000} query="milk" />);
      await act(async () => jest.advanceTimersByTimeAsync(1500));
      expect(screen.getByTestId("draft-d0")).toBeTruthy();
      await act(async () => jest.advanceTimersByTimeAsync(1000));
      expect(searches).toEqual([1, 2]);
      expect(screen.getByTestId("draft-d0")).toBeTruthy();
      expect(screen.getByTestId("draft-d1")).toBeTruthy();
    } finally {
      jest.useRealTimers();
    }
  });

  it("searches again by itself when the source asked to wait", async () => {
    let searches = 0;
    const drafts = (o?: { query?: { q?: string } }) => {
      if (o?.query?.q && ++searches === 1)
        throw new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter: 2 });
      return { drafts: [{ id: "d1", title: "", first_line: "Zebra1", updated_at: 1 }], searched: true };
    };
    const { client } = fakeClient({ drafts, version: { features: ["notes"] } });
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    const { rerender } = await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    await screen.findByRole("button", { name: "Zebra1, note, only you" });
    jest.useFakeTimers();
    try {
      await rerender(<DraftRows now={60_000} query="milk" />);
      await act(async () => jest.advanceTimersByTimeAsync(1500));
      expect(searches).toBe(1);
      expect(screen.queryByRole("button", { name: "Zebra1, note, only you" })).toBeNull();
      await act(async () => jest.advanceTimersByTimeAsync(1000));
      expect(searches).toBe(2);
      expect(screen.getByRole("button", { name: "Zebra1, note, only you" })).toBeTruthy();
    } finally {
      jest.useRealTimers();
    }
  });

  it("calls nothing a draft on a source whose canvases save themselves", async () => {
    const { client } = fakeClient({
      drafts: {
        drafts: [
          { id: "d1", title: "New note", updated_at: 1, live: true },
          { id: "d2", title: "From an older app", updated_at: 2 },
          { id: "d3", artifact_id: "t1", title: "Kept", updated_at: 3, live: true },
        ],
      },
      version: { features: ["notes"] },
    });
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByRole("button", { name: "New note, note, only you" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "From an older app, note, only you" })).toBeTruthy();
    expect(screen.queryByText("Kept")).toBeNull();
    expect(screen.queryByText(/Draft|published/)).toBeNull();
  });

  it("lists drafts of new canvases, not of published ones, and goes on writing on tap", async () => {
    const { client } = fakeClient({
      drafts: {
        drafts: [
          { id: "d1", title: "", updated_at: 1 },
          { id: "d2", artifact_id: "t1", title: "Plan", updated_at: 2 },
        ],
      },
    });
    const { shell, Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByText("Untitled note")).toBeTruthy();
    expect(screen.queryByText("Plan")).toBeNull();
    await fireEvent.press(screen.getByTestId("draft-d1"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "canvas", source: HOME.id, draft: "d1" } });
    expect(screenReaderProblems()).toEqual([]);
    expect(screen.getByText("Draft · not published")).toBeTruthy();
  });

  it("says which source each draft is in when there are several", async () => {
    const work = aSource("http://work.local", "Work");
    const { client } = fakeClient({ drafts: { drafts: [{ id: "d1", title: "Plan", updated_at: 1 }] } });
    const { Wrapper } = shellOf([HOME, work], { signedIn: [HOME.id, work.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findAllByText("Plan")).toHaveLength(2);
    for (const name of ["Home", "Work"]) {
      expect(screen.getByRole("button", { name: `Plan, draft in ${name}, not published` })).toBeTruthy();
      expect(screen.getByText(`Draft in ${name} · not published`)).toBeTruthy();
    }
  });

  it("tells two sources of the same name apart by their address", async () => {
    const other = aSource("http://other.local", "Home");
    const { client } = fakeClient({ drafts: { drafts: [{ id: "d1", title: "Plan", updated_at: 1 }] } });
    const { Wrapper } = shellOf([HOME, other], { signedIn: [HOME.id, other.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByText("Draft in Home (cz.local) · not published")).toBeTruthy();
    expect(screen.getByText("Draft in Home (other.local) · not published")).toBeTruthy();
  });

  it("loads again when asked to, and keeps the rows of a source that can't be reached then", async () => {
    let answer = async () => ({ drafts: [{ id: "d1", title: "Plan", updated_at: 1 }] });
    const client = { call: () => answer() } as never;
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    const view = await render(<DraftRows now={60_000} again={0} />, { wrapper: Wrapper });
    expect(await screen.findByText("Plan")).toBeTruthy();
    answer = async () => ({ drafts: [{ id: "d2", title: "Made in the browser", updated_at: 2 }] });
    await view.rerender(<DraftRows now={60_000} again={1} />);
    expect(await screen.findByText("Made in the browser")).toBeTruthy();
    expect(screen.queryByText("Plan")).toBeNull();
    answer = async () => {
      throw new Error("offline");
    };
    await view.rerender(<DraftRows now={60_000} again={2} />);
    await act(async () => undefined);
    expect(screen.getByText("Made in the browser")).toBeTruthy();
  });

  it("shows a draft saved in the background", async () => {
    const answers = { drafts: { drafts: [] as { id: string; title: string; updated_at: number }[] } };
    const { client } = fakeClient(answers);
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    await act(async () => undefined);
    answers.drafts.drafts = [{ id: "d1", title: "Plan", updated_at: 1 }];
    await act(async () => canvasSaved());
    expect(await screen.findByText("Plan")).toBeTruthy();
  });

  it("follows drafts changed on another device, source by source, and keeps them while a source is out of reach", async () => {
    const work = aSource("http://work.local", "Work");
    let drafts: object[] | Error = [];
    const { client, call } = fakeClient({
      drafts: () => {
        if (drafts instanceof Error) throw drafts;
        return { drafts };
      },
    });
    const { sources, Wrapper } = shellOf([HOME, work], { signedIn: [HOME.id], client });
    let changed = (_id: string, _kind?: string) => {};
    Object.assign(sources, { onChange: (f: typeof changed) => ((changed = f), () => undefined) });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    await act(async () => undefined);

    drafts = [{ id: "d1", title: "From the web", updated_at: 1 }];
    await act(async () => changed(HOME.id, "post.added"));
    await act(async () => changed(work.id, "draft.changed"));
    expect(call).toHaveBeenCalledTimes(1);
    await act(async () => changed(HOME.id, "draft.changed"));
    expect(screen.getByText("From the web")).toBeTruthy();

    drafts = new Error("offline");
    await act(async () => changed(HOME.id));
    expect(screen.getByText("From the web")).toBeTruthy();
    drafts = [];
    await act(async () => changed(HOME.id));
    expect(screen.queryByText("From the web")).toBeNull();
  });

  const offline = () => Promise.reject(new Error("offline"));
  const PLAN = { id: "d1", title: "Plan", updated_at: 1 };

  it("shows the drafts it knew at once when the source can't be reached, for each source its own", async () => {
    const work = aSource("http://work.local", "Work");
    const { client } = fakeClient({ drafts: offline });
    const { Wrapper } = shellOf([HOME, work], {
      signedIn: [HOME.id, work.id],
      client,
      disks: { [HOME.id]: fakeDisk({ "drafts.json": JSON.stringify([PLAN]) }) },
    });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByText("Draft in Home · not published")).toBeTruthy();
    expect(screen.queryByText("Draft in Work · not published")).toBeNull();
  });

  it("asks again when a source that couldn't be reached is back", async () => {
    let drafts = [PLAN];
    const { client, call } = fakeClient({ drafts: () => ({ drafts }) });
    const library = fakeLibrary({ libs: [sourceLib("home", [], { reachable: false })] });
    const { Wrapper } = shellWith(library, undefined, { home: { signedIn: true, client } });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByText("Plan")).toBeTruthy();
    drafts = [PLAN, { id: "d2", title: "Made offline", updated_at: 2 }];
    await act(async () => library.emit({ libs: [sourceLib("home", [])] }));
    expect(await screen.findByText("Made offline")).toBeTruthy();
    // Besides the one question whether the source's canvases save themselves.
    expect(call.mock.calls.filter(([action]) => action === "drafts")).toHaveLength(2);
  });

  it("lists only the drafts whose name has the words searched for", async () => {
    const { client } = fakeClient({ drafts: { drafts: [PLAN, { id: "d2", title: "Notes", updated_at: 2 }] } });
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    await render(<DraftRows now={60_000} query=" plan" />, { wrapper: Wrapper });
    expect(await screen.findByText("Plan")).toBeTruthy();
    expect(screen.queryByText("Notes")).toBeNull();
  });

  describe("with text that is only on this phone", () => {
    afterEach(() => forgetUnsavedCanvases(HOME.id));
    const { client } = fakeClient({ drafts: offline });
    const typed = (key: string, title: string) =>
      unsavedCanvases.keep(unsavedCanvases.owner(HOME.id), key, {
        error: undefined,
        content: { title, body: "text", files: [] },
        hold: new DraftHold(client, undefined, (n) => new Uint8Array(n)),
      });

    it("lists it, not saved yet, in place of what the source has of the same draft", async () => {
      const { shell, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
      Object.assign(shell.sources.conns[HOME.id]!, {
        client,
        drafts: keptDrafts({ client, disks: { [HOME.id]: fakeDisk({ "drafts.json": JSON.stringify([PLAN]) }) } }, HOME.id),
      });
      typed("d:d1", "Plan, longer");
      typed("new", "Never saved");
      await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
      expect(await screen.findAllByText("Only on this phone · not saved yet")).toHaveLength(2);
      expect(screen.queryByText("Plan")).toBeNull();
      expect(screen.getByRole("button", { name: "Plan, longer, draft, not published, only on this phone, not saved yet" })).toBeTruthy();
      await fireEvent.press(screen.getByTestId("draft-unsaved"));
      expect(shell.nav).toHaveBeenLastCalledWith({ type: "push", screen: { name: "canvas", source: HOME.id, unsaved: true } });
      await fireEvent.press(screen.getByTestId("draft-d1"));
      expect(shell.nav).toHaveBeenLastCalledWith({
        type: "push",
        screen: { name: "canvas", source: HOME.id, draft: "d1", unsaved: true },
      });
      expect(screenReaderProblems()).toEqual([]);
    });

    it("doesn't list the text of a canvas that is published: its row is in the library", async () => {
      const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
      typed("a:t1", "A published canvas");
      await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
      await act(async () => undefined);
      expect(screen.queryByText("A published canvas")).toBeNull();
    });
  });
});
