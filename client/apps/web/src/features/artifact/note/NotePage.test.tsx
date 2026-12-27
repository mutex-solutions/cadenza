import { putBackWords } from "@cadenza/app-state";
import { CODEX, noteServer, type Call } from "@cadenza/app-state/test/notes";
import { ApiError } from "@cadenza/app-transport";
import type { ArtifactAccess, Event as ChangeEvent, SentCopy } from "@cadenza/app-transport/api";
import { ToastView } from "@cadenza/ui-web";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { everythingSeenPref, notesStartPref, notesVimPref } from "../../../app/notePrefs.ts";
import type { Services } from "../../../app/services.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { forgetWords, hasUnsentNotes } from "../../../app/unsentWords.ts";
import NotePage from "./NotePage.tsx";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

const world = {
  level: 2,
  access: { artifact_id: "t_1", rule: "follow", hidden: false, grants: [], editors: [], readers: 0 } as ArtifactAccess,
  copies: [] as SentCopy[],
  /** Who is in the note, on a server that names sharing; undefined on one that does not. */
  people: undefined as object[] | undefined,
  updated: [] as string[],
  uploads: 0,
  put: [] as unknown[],
  refuse: false,
};

function others(call: Call) {
  const { method, path } = call;
  const body = (b: unknown) => ({ body: b });
  if (world.refuse && method === "POST" && path === "/api/v1/drafts")
    return { status: 400, body: { error: { kind: "invalid", message: "the title is longer than 200 characters" } } };
  if (path === "/api/v1/artifacts/t_1/sharing" && world.people) return body({ role: "owner", owner: {}, people: world.people });
  if (path === "/api/v1/version" && world.people) return body({ features: ["editing", "notes", "share"] });
  if (path === "/api/v1/events") return body({ events: [], last: 1 });
  if (path === "/api/v1/access") return body({ level: world.level, new_readers: 0 });
  if (path === "/api/v1/artifacts/t_1/access") return body(world.access);
  if (path === "/api/v1/artifacts/t_1/copies") return body({ copies: world.copies });
  if (path === "/api/v1/access-requests") return body({ requests: [] });
  if (path === "/api/v1/machines") return body({ machines: [] });
  if (path === "/api/v1/sessions") return body({ sessions: [] });
  if (method === "POST" && /^\/api\/v1\/copies\/[^/]+\/update$/.test(path)) {
    world.updated.push(path.split("/")[4] ?? "");
    return body({});
  }
  if (method === "POST" && path === "/api/v1/artifacts/t_1/put-back") {
    world.put.push(call.body);
    return { status: 201, body: { artifact_id: "t_1", post_id: "p_4", version: 4 } };
  }
  return undefined;
}

let server = noteServer(others);

/** Opens the note page as the app does, and gives the editor inside it. */
async function open(at: { id?: string; draftId?: string } = {}, over: Partial<Services> = {}) {
  const { services } = makeServices({}, { fetch: server.fetch });
  const heard = new Set<(e: ChangeEvent) => void>();
  services.onChange = (f) => {
    heard.add(f);
    return () => heard.delete(f);
  };
  services.upload = (files) =>
    Promise.resolve(files.map((f) => ({ sha256: `sha${++world.uploads}`, size: f.size, type: f.type, name: f.name })));
  services.resolveFile = (sha) => Promise.resolve(`blob:${sha}`);
  Object.assign(services, over);
  const before = made.length;
  const view = renderWith(
    <>
      <NotePage {...at} />
      <ToastView toaster={services.toaster} />
    </>,
    services,
  );
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  // On a busy machine the page shows it only later, and nobody types or pastes into what isn't there.
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  const news = (kind: string, about: Partial<ChangeEvent> = { thread: at.id }) =>
    act(() => heard.forEach((f) => f({ seq: 9, kind, at: 1, ...about })));
  return { editor, news, services, view };
}

const type = (editor: FakeEditor, text: string) => act(() => editor.type(text));
const pause = () => act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  server = noteServer(others);
  Object.assign(world, { level: 2, copies: [], updated: [], uploads: 0, put: [], refuse: false });
  world.access = { artifact_id: "t_1", rule: "follow", hidden: false, grants: [], editors: [], readers: 0 };
  history.replaceState(null, "", "/new");
});
afterEach(() => {
  vi.useRealTimers();
  notesStartPref.set("level");
  notesVimPref.set(false);
  everythingSeenPref.set(false);
});

describe("editing without a keyboard", () => {
  it("offers Undo and Redo only when the editor has a step", async () => {
    const { editor } = await open();
    const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name });
    expect(button("Undo").disabled).toBe(true);
    expect(button("Redo").disabled).toBe(true);
    const undo = vi.spyOn(editor, "undo");
    const redo = vi.spyOn(editor, "redo");
    act(() => editor.options.onHistory?.(true, false));
    fireEvent.click(button("Undo"));
    expect(undo).toHaveBeenCalledOnce();
    act(() => editor.options.onHistory?.(false, true));
    expect(button("Undo").disabled).toBe(true);
    fireEvent.click(button("Redo"));
    expect(redo).toHaveBeenCalledOnce();
  });

  function paste(editor: FakeEditor, html: string, plain?: string) {
    const clipboardData = new DataTransfer();
    clipboardData.setData("text/html", html);
    if (plain !== undefined) clipboardData.setData("text/plain", plain);
    return fireEvent.paste(editor.box, { clipboardData });
  }

  it("pastes HTML alone as paragraphs and lines without scripts or styles", async () => {
    const { editor } = await open();
    paste(editor, "<style>hidden</style><p>One &amp; <b>two</b></p>\n<p>Three<br>Four<script>bad()</script></p>");
    expect(editor.text()).toBe("\nOne & two\n\nThree\nFour");
  });

  it("leaves a plain copy to the editor, even if it is empty", async () => {
    const { editor } = await open();
    for (const plain of ["", "  plain\n"]) expect(paste(editor, "<b>other</b>", plain)).toBe(true);
    expect(editor.text()).toBe("\n");
  });

  it("explains an HTML paste with no words", async () => {
    const { editor } = await open();
    paste(editor, "<img alt='picture'><script>bad()</script>");
    expect(screen.getByText("No text to paste.")).toBeTruthy();
  });
});

describe("a new note", () => {
  it("has no Publish and no Draft: it saves itself and says Saving, then Saved", async () => {
    const { editor } = await open();
    expect(screen.queryByRole("button", { name: /publish/i })).toBeNull();
    expect(document.body.textContent).not.toMatch(/draft|publish|autosave/i);
    expect(screen.getByText("Only you")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Untitled note");
    await type(editor, "Plan\nfirst words");
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Plan");
    expect(screen.getByText("Saving…")).toBeTruthy();
    // A long note is not read as a whole at every key, only when it is saved.
    const read = vi.spyOn(editor, "text");
    await type(editor, "Plan\nfirst words, and more");
    expect(read).not.toHaveBeenCalled();
    read.mockRestore();
    await pause();
    expect(screen.getByText("Saved")).toBeTruthy();
    expect(server.saves()).toMatchObject([{ title: "Plan", body: "first words, and more", live: true }]);
    expect(server.saves()[0]?.only_you).toBeUndefined();
  });

  it("does not say Saved before anything was written", async () => {
    const { editor } = await open();
    expect(screen.queryByText("Saved")).toBeNull();
    await type(editor, "First");
    await pause();
    expect(await screen.findByText("Saved")).toBeTruthy();
  });

  it("moves the address to the note once the server has it, so a reload opens it", async () => {
    const { editor } = await open();
    expect(location.pathname).toBe("/new");
    await type(editor, "Plan\nfirst words");
    await pause();
    const [draft] = [...server.drafts.keys()];
    expect(draft).toBeTruthy();
    expect(location.pathname).toBe(`/new/${draft}`);
  });

  it("starts as Only you when Settings says so", async () => {
    notesStartPref.set("owner");
    const { editor } = await open();
    await type(editor, "Plan\nprivate");
    await pause();
    expect(server.saves()[0]?.only_you).toBe(true);
  });

  it("says once, at level Everything, that agents read along, and Make new notes Only you does it for this one too", async () => {
    world.level = 4;
    const { editor } = await open();
    expect(await screen.findByText(/Your agents can read notes while you write them\./)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Make new notes Only you" }));
    expect(screen.queryByText(/Your agents can read notes/)).toBeNull();
    expect(notesStartPref.get()).toBe("owner");
    await type(editor, "Plan\nwords");
    await pause();
    expect(server.saves()[0]?.only_you).toBe(true);
  });

  it("does not say it below Everything, nor again after OK", async () => {
    await open();
    await act(() => vi.advanceTimersByTimeAsync(10));
    expect(screen.queryByText(/Your agents can read notes/)).toBeNull();
    world.level = 4;
    await open();
    fireEvent.click(await screen.findByRole("button", { name: "OK" }));
    await open();
    await act(() => vi.advanceTimersByTimeAsync(10));
    expect(screen.queryByText(/Your agents can read notes/)).toBeNull();
    expect(notesStartPref.get()).toBe("level");
  });

  it("can be deleted while it has no version", async () => {
    const { editor } = await open();
    await type(editor, "Plan\nnot wanted");
    await pause();
    expect(server.drafts.size).toBe(1);
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(server.drafts.size).toBe(0));
    expect(await screen.findByText("Deleted")).toBeTruthy();
    expect(hasUnsentNotes()).toBe(false);
  });
});

describe("a note with versions", () => {
  beforeEach(() => {
    server.note("t_1", "one", "two");
    server.notes.get("t_1")!.versions[1]!.by = CODEX;
  });

  it("opens at its text, names the version it was made from, and says who can read it", async () => {
    world.access = { ...world.access, rule: "agents", readers: 3 };
    const { editor } = await open({ id: "t_1" });
    expect(editor.box.value).toBe("T\ntwo");
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("T");
    expect(await screen.findByRole("button", { name: "Versions, now v2 · Codex on vm-03" })).toBeTruthy();
    expect(await screen.findByText("All your agents can read this")).toBeTruthy();
    expect(server.saves()).toEqual([]);
  });

  it("has no class of the viewer's captions, which would shrink everything on it once a version was opened", async () => {
    const { view } = await open({ id: "t_1" });
    expect(view.container.querySelector(".cz-note")).toBeNull();
  });

  it("explains the title on the selected access rule", async () => {
    await open({ id: "t_1" });
    fireEvent.click(await screen.findByRole("button", { name: /Agents see the title/ }));
    const rule = await screen.findByRole("radio", { checked: true });
    expect(rule.textContent).toContain("Agents see the title");
  });

  it("opens Agent access from the line under the title", async () => {
    await open({ id: "t_1" });
    fireEvent.click(await screen.findByRole("button", { name: /Agents see the title/ }));
    expect(await screen.findByRole("dialog")).toBeTruthy();
  });

  it("keeps the latest public page when an earlier answer arrives last", async () => {
    const { news, services } = await open({ id: "t_1" });
    await screen.findByText(/Agents see the title/);
    let release!: () => void;
    const old = new Promise<{ copies: SentCopy[] }>((resolve) => (release = () => resolve({ copies: [] })));
    vi.spyOn(services.client, "call").mockReturnValueOnce(old);
    news("copy.changed");
    world.copies = [{ audience: "public", state: "active", sync: "manual" } as SentCopy];
    news("copy.changed");
    await screen.findByText("Published");
    await act(async () => release());
    expect(screen.queryByText("Published")).toBeTruthy();
  });

  it("says a public link waits ten quiet minutes, and Update now sends at once", async () => {
    const copy = { id: "c_1", artifact_id: "t_1", audience: "public", sync: "auto", state: "active", version: 2, behind: 0 };
    world.copies = [{ ...copy, waits_until: Date.now() + 600_000 } as SentCopy];
    await open({ id: "t_1" });
    expect(await screen.findByText("Published")).toBeTruthy();
    expect(await screen.findByText(/Published · updates 10 min after the last change/)).toBeTruthy();
    world.copies = [copy as SentCopy];
    fireEvent.click(screen.getByRole("button", { name: "Update now" }));
    expect(await screen.findByText("Published · up to date")).toBeTruthy();
    expect(world.updated).toEqual(["c_1"]);
    expect(screen.queryByRole("button", { name: "Update now" })).toBeNull();
  });

  it("brings an agent's version into the editor while I hold unsent letters, and saves once from that version", async () => {
    const { editor, news } = await open({ id: "t_1" });
    await type(editor, "T\ntwo");
    await pause();
    server.agentPost("t_1", "two\nfrom codex");
    await type(editor, "T\nmine\ntwo");
    await news("post.added");
    await pause();
    expect(editor.box.value).toBe("T\nmine\ntwo\nfrom codex");
    expect(server.text("t_1")).toBe("mine\ntwo\nfrom codex");
    expect(server.saves().at(-1)).toMatchObject({ base_version: 3 });
    expect(screen.queryByText(/changed lines you were writing/)).toBeNull();
    expect(await screen.findByRole("button", { name: /now v3 · Codex on vm-03/ })).toBeTruthy();
  });

  it("waits with the agent's version while a word is being composed, and changes no letter of mine", async () => {
    const { editor, news } = await open({ id: "t_1" });
    server.agentPost("t_1", "two\nfrom codex");
    editor.busy = true;
    await news("post.added");
    await pause();
    expect(editor.box.value).toBe("T\ntwo");
    await type(editor, "T\ntwo plus a wor");
    await act(() => void (editor.busy = false));
    await pause();
    await pause();
    expect(editor.box.value).toBe("T\ntwo plus a wor\nfrom codex");
    expect(server.text("t_1")).toBe("two plus a wor\nfrom codex");
  });

  it("keeps my line when the agent changed the same one, and the strip shows the agent's version to put back", async () => {
    const { editor } = await open({ id: "t_1" });
    server.agentPost("t_1", "two by codex");
    await type(editor, "T\ntwo by me");
    await pause();
    expect(editor.box.value).toBe("T\ntwo by me");
    expect(screen.getByText(/Codex on vm-03 changed lines you were writing\. Yours were kept\./)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show version 3" }));
    expect(await screen.findByText("two by codex")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Restore this version" })).toBeTruthy();
    // The version is open: the strip that offers it waits until writing goes on.
    expect(screen.queryByText(/changed lines you were writing/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "‹ Back to writing" }));
    fireEvent.click(screen.getByRole("button", { name: "OK" }));
    expect(screen.queryByText(/changed lines you were writing/)).toBeNull();
  });

  it("lists the versions with who made each, and puts one back after keeping what I typed", async () => {
    const { editor } = await open({ id: "t_1" });
    await type(editor, "T\ntwo and mine");
    fireEvent.click(await screen.findByRole("button", { name: /Versions, now/ }));
    expect(await screen.findByRole("button", { name: /^v2 · Codex on vm-03 (just now|\d)/ })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /^v1 · you (just now|\d)/ }));
    expect(await screen.findByText("one")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Restore this version" }));
    await waitFor(() => expect(world.put.length).toBe(1));
    // What I typed was saved and kept as version 3 first, and the put-back names it as the newest it has seen.
    expect(server.versions("t_1")).toEqual(["one", "two", "two and mine"]);
    expect(world.put[0]).toEqual({ version: 1, base_version: 3 });
    expect(await screen.findByText("Restored version 1 as version 4")).toBeTruthy();
  });

  it("asks the server to keep a version when I go back, and when the tab is hidden", async () => {
    const { editor } = await open({ id: "t_1" });
    await type(editor, "T\ntwo\nleft at once");
    fireEvent.click(screen.getByRole("button", { name: "‹ Back" }));
    await waitFor(() => expect(server.versions("t_1").at(-1)).toBe("two\nleft at once"));
    const again = await open({ id: "t_1" });
    await type(again.editor, "T\ntwo\nleft at once\nhidden");
    Object.defineProperty(document, "visibilityState", { value: "hidden", configurable: true });
    document.dispatchEvent(new Event("visibilitychange"));
    await waitFor(() => expect(server.versions("t_1").at(-1)).toBe("two\nleft at once\nhidden"));
    Object.defineProperty(document, "visibilityState", { value: "visible", configurable: true });
  });
});

describe("the server away", () => {
  it("says Not saved. Try again, keeps the text in the browser, and has it when the page opens again", async () => {
    server.note("t_1", "one");
    const { editor, view } = await open({ id: "t_1" });
    server.state.down = true;
    await type(editor, "T\none\nwritten offline");
    await pause();
    const retry = screen.getByRole("button", { name: "Not saved. Try again" });
    expect(hasUnsentNotes()).toBe(true);
    view.unmount();
    const again = await open({ id: "t_1" });
    expect(again.editor.box.value).toBe("T\none\nwritten offline");
    server.state.down = false;
    fireEvent.click(await screen.findByRole("button", { name: "Not saved. Try again" }));
    await waitFor(() => expect(server.text("t_1")).toBe("one\nwritten offline"));
    expect(await screen.findByText("Saved")).toBeTruthy();
    expect(hasUnsentNotes()).toBe(false);
    expect(retry.isConnected).toBe(false);
  });

  it("sends the text by itself when the network is back", async () => {
    const { editor } = await open();
    server.state.down = true;
    await type(editor, "Plan\noffline");
    await pause();
    server.state.down = false;
    window.dispatchEvent(new Event("online"));
    await waitFor(() => expect(server.saves().length).toBe(1));
    expect(await screen.findByText("Saved")).toBeTruthy();
  });

  it("stores what was typed the moment the tab closes", async () => {
    const { editor } = await open();
    server.state.down = true;
    await type(editor, "Plan\nlast words");
    window.dispatchEvent(new Event("pagehide"));
    expect(localStorage.getItem(Object.keys(localStorage).find((k) => k.startsWith("cadenza.unsent/")) ?? "")).toContain("last words");
  });

  it("says so and offers Try again when a note can't be opened and nothing is kept here", async () => {
    server.note("t_1", "one");
    server.state.down = true;
    const { services } = makeServices({}, { fetch: server.fetch });
    renderWith(<NotePage id="t_1" />, services);
    expect(await screen.findByText(/Couldn't open this note\./)).toBeTruthy();
    expect(screen.queryByRole("textbox")).toBeNull();
    server.state.down = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect((made.at(-1) as FakeEditor).box.value).toBe("T\none"));
  });
});

it("opens by itself once the server is back, with nothing to press", async () => {
  server.note("t_1", "one");
  server.state.down = true;
  const { services } = makeServices({}, { fetch: server.fetch });
  const before = made.length;
  renderWith(<NotePage id="t_1" />, services);
  expect(await screen.findByText(/Couldn't open this note\./)).toBeTruthy();
  server.state.down = false;
  await act(() => vi.advanceTimersByTimeAsync(5_000));
  await waitFor(() => expect(made.length).toBe(before + 1));
  expect((made.at(-1) as FakeEditor).box.value).toBe("T\none");
  await waitFor(() => expect(screen.queryByText(/Couldn't open this note\./)).toBeNull());
});

describe("a draft from before notes saved themselves", () => {
  beforeEach(() => {
    server.note("t_1", "one", "two");
    server.oldDraft("d_old", "t_1", "one and private");
  });

  it("shows the note, makes typing wait, and Use this text goes on with the draft", async () => {
    const { editor } = await open({ id: "t_1" });
    expect(editor.box.value).toBe("T\ntwo");
    expect(editor.box.readOnly).toBe(true);
    expect(screen.getByText(/^Changes from .+ that agents haven't seen\./)).toBeTruthy();
    expect(screen.queryByRole("toolbar")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Show" }));
    expect(screen.getByText("one and private")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Use this text" }));
    await waitFor(() => expect(editor.box.value).toBe("T\none and private"));
    expect(editor.box.readOnly).toBe(false);
    expect(screen.queryByText(/that agents haven't seen/)).toBeNull();
    expect(server.drafts.get("d_old")?.live).toBe(true);
  });

  it("deletes the draft on Discard and typing goes on", async () => {
    const { editor } = await open({ id: "t_1" });
    fireEvent.click(screen.getByRole("button", { name: "Show" }));
    fireEvent.click(screen.getByRole("button", { name: "Discard" }));
    await waitFor(() => expect(server.drafts.size).toBe(0));
    await waitFor(() => expect(editor.box.readOnly).toBe(false));
    expect(editor.box.value).toBe("T\ntwo");
  });

  it("opens one that was never published with its text; its first save makes it a note for you only", async () => {
    server.oldDraft("d_new", undefined, "never published");
    const { editor } = await open({ draftId: "d_new" });
    expect(editor.box.value).toBe("T\nnever published");
    await type(editor, "T\nnever published, now a note");
    await pause();
    expect(server.saves()[0]).toMatchObject({ id: "d_new", live: true });
    expect(server.drafts.get("d_new")?.only_you).toBe(true);
  });
});

describe("the buttons over the text", () => {
  it("puts a picture at the caret, attaches it to the note, and draws it from the server only", async () => {
    const { editor } = await open();
    const file = new File(["x"], "shot.png", { type: "image/png" });
    fireEvent.change(await screen.findByLabelText("Choose pictures"), { target: { files: [file] } });
    await waitFor(() => expect(editor.box.value).toContain("![Picture](shot.png)"));
    await pause();
    expect(server.saves().at(-1)?.files).toEqual([{ sha256: "sha1", size: 1, type: "image/png", name: "shot.png" }]);
    await waitFor(() => expect(editor.options.pictureUrl?.("shot.png")).toBe("blob:sha1"));
    expect(editor.options.pictureUrl?.("https://example.com/x.png")).toBeNull();
    // A second file of the same name gets a name of its own.
    fireEvent.change(await screen.findByLabelText("Choose pictures"), { target: { files: [file] } });
    await waitFor(() => expect(editor.box.value).toContain("![Picture](shot-2.png)"));
  });

  it("says that a picture wasn't added when there was no connection, and keeps the words", async () => {
    const lost = new ApiError("offline", "The server didn't answer, so this may have gone through. Check before you try again.", 0);
    const { editor } = await open({}, { upload: () => Promise.reject(lost) });
    await type(editor, "Plan\nwords");
    const file = new File(["x"], "shot.png", { type: "image/png" });
    fireEvent.change(await screen.findByLabelText("Choose pictures"), { target: { files: [file] } });
    expect((await screen.findByRole("alert")).textContent).toMatch(/^The picture wasn't added: there was no connection to the server/);
    expect(screen.queryByText(/may have gone through/)).toBeNull();
    expect(editor.box.value).toBe("Plan\nwords");
  });

  it("a double click on Checklist starts the item and does not tick it", async () => {
    const { editor } = await open();
    const press = (name: string, detail: number) => {
      const button = screen.getByRole("button", { name });
      fireEvent.mouseDown(button, { detail });
      fireEvent.click(button, { detail });
    };
    press("Checklist", 1);
    await screen.findByRole("button", { name: "Tick" });
    press("Tick", 2);
    expect(editor.box.value).toContain("- [ ] ");
    press("Tick", 1);
    expect(editor.box.value).toContain("- [x] ");
  });

  it("starts a checklist, and ticks the item the caret is on", async () => {
    const { editor } = await open();
    fireEvent.click(screen.getByRole("button", { name: "Checklist" }));
    expect(editor.box.value).toContain("- [ ] ");
    fireEvent.click(await screen.findByRole("button", { name: "Tick" }));
    expect(editor.box.value).toContain("- [x] ");
    expect(await screen.findByRole("button", { name: "Untick" })).toBeTruthy();
  });

  it.each(["Checklist", "Table"])("puts the caret back in the text after %s, so what is typed next lands there", async (name) => {
    const { editor } = await open();
    const button = screen.getByRole("button", { name });
    button.focus();
    fireEvent.click(button);
    expect(document.activeElement).toBe(editor.box);
  });

  it("switches Vim keys with the setting, shows the mode, and :w keeps a version while :q goes back", async () => {
    notesVimPref.set(true);
    const { editor } = await open();
    expect(editor.options.vim).toBe(true);
    expect(await screen.findByText("-- NORMAL --")).toBeTruthy();
    await type(editor, "Plan\nvim words");
    act(() => editor.options.onVimCommand?.("save"));
    await waitFor(() => expect(server.versions("t_1")).toEqual(["vim words"]));
    await screen.findByRole("button", { name: "‹ Back" });
    act(() => editor.options.onVimCommand?.("leave"));
    expect(location.pathname).toBe("/a/t_1");
    act(() => notesVimPref.set(false));
    await waitFor(() => expect(screen.queryByText(/-- \w+ --/)).toBeNull());
  });
});

describe("the page over time", () => {
  it("has the caret in the text at once, in a new canvas and in one with text", async () => {
    const { editor } = await open();
    await waitFor(() => expect(document.activeElement).toBe(editor.box));
    server.note("t_1", "one");
    const old = await open({ id: "t_1" });
    await act(() => vi.advanceTimersByTimeAsync(10));
    expect(document.activeElement).toBe(old.editor.box);
  });

  it("starts under the title of a canvas with text, so the first words typed leave the title alone", async () => {
    const fresh = await open();
    expect(fresh.editor.box.selectionStart).toBe(0);
    server.note("t_1", "one");
    const { editor } = await open({ id: "t_1" });
    const { selectionStart: from, selectionEnd: to, value } = editor.box;
    expect([value.slice(0, from), value.slice(to)]).toEqual([value.slice(0, value.indexOf("\n") + 1), "one"]);
  });

  it("says who can read a new canvas once the server kept its first version, and offers Delete no more", async () => {
    const { editor, news } = await open();
    await type(editor, "Plan\nfirst words");
    await pause();
    expect(screen.getByText("Only you")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Delete" })).toBeTruthy();
    // Five quiet minutes later the server keeps it, and agents at this level read it.
    server.idle();
    world.access = { ...world.access, rule: "agents", readers: 3 };
    await news("thread.created", { thread: "t_1", ref: [...server.drafts.keys()][0] });
    await pause();
    expect(await screen.findByText("All your agents can read this")).toBeTruthy();
    expect(screen.queryByText("Only you")).toBeNull();
    expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
  });

  it("says Only you of the agents alone once people are in, and counts them again when somebody comes", async () => {
    server.note("t_1", "a");
    world.access = { ...world.access, rule: "owner", hidden: true };
    world.people = [{ state: "in" }, { state: "in" }];
    const { news } = await open({ id: "t_1" });
    expect(await screen.findByText("Agents: Only you")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Shared with 2" })).toBeTruthy();
    world.people = [...world.people, { state: "in" }];
    await news("sharing.changed", { thread: "t_1" });
    await pause();
    expect(await screen.findByRole("button", { name: "Shared with 3" })).toBeTruthy();
  });

  it("asks nothing when another canvas changed", async () => {
    const { editor, news } = await open();
    await type(editor, "Plan\nfirst words");
    await pause();
    const before = server.calls.length;
    await news("draft.changed", { thread: "t_7", ref: "d_other" });
    await pause();
    expect(server.calls.slice(before).filter((c) => c.path.includes("/drafts"))).toEqual([]);
  });

  it("brings a version into a canvas whose only line is its title", async () => {
    server.note("t_1", "a");
    const { editor, news } = await open({ id: "t_1" });
    await type(editor, "T");
    await pause();
    server.idle();
    server.agentPost("t_1", "added");
    await news("post.added");
    await pause();
    expect(editor.box.value).toBe("T\nadded");
    expect(screen.getByText("Saved")).toBeTruthy();
  });

  it("says why the server refuses a text, not only that it isn't saved", async () => {
    world.refuse = true;
    const { editor } = await open();
    await type(editor, `${"đ".repeat(201)}\nbody`);
    await pause();
    expect(screen.getByText("Not saved. Try again")).toBeTruthy();
    expect(screen.getByText(/title is longer than 200/)).toBeTruthy();
  });

  it("asks before closing only when neither the server nor this browser has the text", async () => {
    const closing = () => {
      const e = new Event("beforeunload", { cancelable: true });
      window.dispatchEvent(e);
      return e.defaultPrevented;
    };
    const { editor } = await open();
    server.state.down = true;
    await type(editor, "Title\nunsent");
    await pause();
    expect(closing()).toBe(false);
    const real = localStorage;
    vi.stubGlobal(
      "localStorage",
      new Proxy(real, {
        get: (_, k) => {
          if (k === "setItem") throw new Error("quota");
          const v: unknown = Reflect.get(real, k);
          return typeof v === "function" ? v.bind(real) : v;
        },
      }),
    );
    try {
      await type(editor, "Title\nunsent, and more");
      expect(closing()).toBe(true);
      server.state.down = false;
      await pause();
      expect(closing()).toBe(false);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("does not say up to date while the link is still behind", async () => {
    server.note("t_1", "one", "two");
    world.copies = [{ id: "c_1", artifact_id: "t_1", audience: "public", sync: "auto", state: "sent", version: 1, behind: 1 } as SentCopy];
    await open({ id: "t_1" });
    expect(await screen.findByText(/Published · .*not up to date yet/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Update now" })).toBeTruthy();
    expect(screen.queryByText("Published · up to date")).toBeNull();
  });

  it("puts no version back over one that appeared after the preview, and says so", async () => {
    server.note("t_1", "one", "two");
    await open({ id: "t_1" });
    fireEvent.click(await screen.findByRole("button", { name: /Versions, now/ }));
    fireEvent.click(await screen.findByRole("button", { name: /^v1 · you / }));
    await screen.findByText("one");
    server.agentPost("t_1", "unseen");
    fireEvent.click(screen.getByRole("button", { name: "Restore this version" }));
    await pause();
    expect(world.put).toEqual([]);
    expect(await screen.findByText(putBackWords.newer)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "All versions" }));
    expect(await screen.findByRole("button", { name: /^v3 · / })).toBeTruthy();
  });

  it("puts no version back over one with the same words and another picture", async () => {
    server.note("t_1", "one", "two ![](a.png)");
    const picture = (sha256: string) => ({ sha256, size: 1, type: "image/png", name: "a.png" });
    const { versions } = server.notes.get("t_1")!;
    versions[1]!.files = [picture("old")];
    await open({ id: "t_1" });
    fireEvent.click(await screen.findByRole("button", { name: /Versions, now/ }));
    fireEvent.click(await screen.findByRole("button", { name: /^v1 · you / }));
    await screen.findByText("one");
    server.personPost("t_1", "two ![](a.png)", { id: "o_2", handle: "mai", name: "Mai", server: "" });
    versions[2]!.files = [picture("new")];
    fireEvent.click(screen.getByRole("button", { name: "Restore this version" }));
    expect(await screen.findByText(putBackWords.newer)).toBeTruthy();
    expect(world.put).toEqual([]);
  });

  it("puts a version back over what was just typed here, which is a version of its own first", async () => {
    server.note("t_1", "one", "two");
    const { editor } = await open({ id: "t_1" });
    fireEvent.click(await screen.findByRole("button", { name: /Versions, now/ }));
    fireEvent.click(await screen.findByRole("button", { name: /^v1 · you / }));
    await screen.findByText("one");
    await type(editor, "T\ntwo and more");
    fireEvent.click(screen.getByRole("button", { name: "Restore this version" }));
    await waitFor(() => expect(world.put).toEqual([{ version: 1, base_version: 3 }]));
  });

  it("hides the strip about the agent's version once that version was put back", async () => {
    server.note("t_1", "one", "two");
    const { editor } = await open({ id: "t_1" });
    server.agentPost("t_1", "two by codex");
    await type(editor, "T\ntwo by me");
    await pause();
    fireEvent.click(screen.getByRole("button", { name: "Show version 3" }));
    fireEvent.click(await screen.findByRole("button", { name: "Restore this version" }));
    await waitFor(() => expect(world.put.length).toBe(1));
    await waitFor(() => expect(screen.queryByText(/changed lines you were writing/)).toBeNull());
  });

  it("goes on as a new canvas for you only when it was deleted elsewhere, with its own address", async () => {
    server.note("t_1", "one");
    history.replaceState(null, "", "/a/t_1/edit");
    const { editor } = await open({ id: "t_1" });
    expect(location.pathname).toBe("/a/t_1/edit");
    server.notes.get("t_1")!.deleted = true;
    await type(editor, "T\none and more");
    await pause();
    await pause();
    const [draft] = [...server.drafts.keys()];
    expect(server.saves().at(-1)).toMatchObject({ body: "one and more", only_you: true });
    expect(location.pathname).toBe(`/new/${draft}`);
    expect(screen.getByText("Only you")).toBeTruthy();
  });

  it("says at once that it was deleted elsewhere, and who can read it no more, until it is back", async () => {
    server.note("t_1", "one");
    const { news } = await open({ id: "t_1" });
    const readers = await screen.findByText(/Agents see the title/);
    server.notes.get("t_1")!.deleted = true;
    await news("artifact.deleted");
    await waitFor(() => expect(screen.queryByText(/was deleted somewhere else/)).toBeTruthy());
    expect(readers.isConnected).toBe(false);
    server.notes.get("t_1")!.deleted = false;
    await news("artifact.restored");
    await waitFor(() => expect(screen.queryByText(/was deleted somewhere else/)).toBeNull());
    expect(await screen.findByText(/Agents see the title/)).toBeTruthy();
  });

  it("looks again when news came while the page was still loading", async () => {
    const ears = new Set<(e: ChangeEvent) => void>();
    let read = false;
    server = noteServer((call) => {
      // Right after the page's read was answered, and before its editor is there.
      if (!read && call.path === "/api/v1/threads/t_1") {
        read = true;
        queueMicrotask(() => {
          server.agentPost("t_1", "one\ntwo");
          ears.forEach((f) => f({ seq: 9, kind: "post.added", thread: "t_1", at: 1 }));
        });
      }
      return others(call);
    });
    server.note("t_1", "one");
    const { editor } = await open({ id: "t_1" }, { onChange: (f) => (ears.add(f), () => ears.delete(f)) });
    await waitFor(() => expect(editor.box.value).toBe("T\none\ntwo"));
  });

  it("goes on in the canvas an older tab published a new one to", async () => {
    const { editor, news } = await open();
    await type(editor, "Plan\none");
    await pause();
    const [id = "", d] = [...server.drafts][0] ?? [];
    await server.fetch(`/api/v1/drafts/${id}/publish?revision=${d?.revision}`, { method: "POST" });
    news("draft.changed", { thread: "t_1", ref: id });
    await waitFor(() => expect(location.pathname).toBe("/a/t_1/edit"));
    await type(editor, "Plan\none and more");
    await pause();
    await pause();
    expect(server.text("t_1")).toBe("one and more");
    expect(server.notes.size).toBe(1);
  });

  it("does not name a public link that was taken down", async () => {
    server.note("t_1", "one", "two");
    world.copies = [
      { id: "c_1", artifact_id: "t_1", audience: "public", sync: "auto", state: "taken_down", version: 2, behind: 0 } as SentCopy,
    ];
    await open({ id: "t_1" });
    await screen.findByText(/Agents see the title/);
    await act(() => vi.advanceTimersByTimeAsync(10));
    expect(screen.queryByText(/Published/)).toBeNull();
  });

  it.each([
    ["switched off", { off: true }],
    ["past its end", { ends_at: 1, ended: true }],
  ])("doesn't say Published of a public page that is %s", async (_, state) => {
    server.note("t_1", "one", "two");
    const page = { id: "c_1", artifact_id: "t_1", audience: "public", sync: "auto", state: "active", version: 2, behind: 0 };
    world.copies = [{ ...page, ...state } as SentCopy];
    await open({ id: "t_1" });
    await screen.findByText(/Agents see the title/);
    await act(() => vi.advanceTimersByTimeAsync(10));
    expect(screen.queryByText(/Published/)).toBeNull();
  });

  it("offers Try again when the versions can't be read", async () => {
    server.note("t_1", "one", "two");
    const { news } = await open({ id: "t_1" });
    server.state.down = true;
    // The page asks for its mentions too, and has another Try again for those.
    await news("sharing.changed");
    await screen.findByRole("button", { name: "Try again" });
    fireEvent.click(await screen.findByRole("button", { name: /Versions, now/ }));
    const versions = within(await screen.findByRole("region", { name: "Versions" }));
    const again = await versions.findByRole("button", { name: "Try again" });
    server.state.down = false;
    fireEvent.click(again);
    expect(await screen.findByRole("button", { name: /^v1 · you / })).toBeTruthy();
  });

  it("stores and sends nothing after signing out, also when the page closes later", async () => {
    const { editor, view } = await open();
    server.state.down = true;
    await type(editor, "Title\nprivate");
    await pause();
    // What the app does first when the person signs out.
    forgetWords();
    expect(hasUnsentNotes()).toBe(false);
    view.unmount();
    await pause();
    expect(hasUnsentNotes()).toBe(false);
  });
});

describe("pictures over time", () => {
  const png = (name: string) => new File(["x"], name, { type: "image/png" });
  const paste = (editor: FakeEditor, name: string) =>
    act(() => {
      const e = new Event("paste", { bubbles: true, cancelable: true });
      Object.assign(e, { clipboardData: { files: [png(name)] } });
      editor.box.dispatchEvent(e);
    });

  it("attaches both when the second is pasted while the first uploads", async () => {
    server.note("t_1", "a");
    const waiting: (() => void)[] = [];
    const upload: Services["upload"] = (files) =>
      new Promise((done) => waiting.push(() => done(files.map((f) => ({ sha256: `sha-${f.name}`, size: 1, type: f.type, name: f.name })))));
    const { editor } = await open({ id: "t_1" }, { upload });
    await paste(editor, "one.png");
    await paste(editor, "two.png");
    await waitFor(() => expect(waiting.length).toBe(2));
    for (const go of waiting) await act(async () => go());
    await pause();
    expect(
      server
        .saves()
        .at(-1)
        ?.files?.map((f) => f.name),
    ).toEqual(["one.png", "two.png"]);
  });

  it("is drawn as soon as the canvas that has it is saved, though the server refused it before", async () => {
    server.note("t_1", "a");
    const resolveFile: Services["resolveFile"] = (sha) =>
      server.saves().some((s) => s.files?.some((f) => f.sha256 === sha))
        ? Promise.resolve(`blob:${sha}`)
        : Promise.reject(new Error("404"));
    const { editor } = await open({ id: "t_1" }, { resolveFile });
    await paste(editor, "teal.png");
    await waitFor(() => expect(editor.box.value).toContain("teal.png"));
    expect(editor.options.pictureUrl?.("teal.png")).toBeNull();
    // However long the upload and the save take on a busy machine: the picture is there once the save is.
    await waitFor(async () => {
      await pause();
      expect(editor.options.pictureUrl?.("teal.png")).toBe("blob:sha1");
    });
  });

  it("goes away with its place in the text, and is back when Undo brings the place back", async () => {
    server.note("t_1", "a");
    const { editor } = await open({ id: "t_1" });
    await paste(editor, "secret.png");
    await pause();
    const withIt = editor.box.value;
    expect(server.saves().at(-1)?.files?.length).toBe(1);
    await type(editor, "T\nnothing here");
    await pause();
    expect(server.saves().at(-1)?.files ?? []).toEqual([]);
    await type(editor, withIt);
    await pause();
    const files = server.saves().at(-1)?.files;
    expect(files?.map((f) => f.name)).toEqual(["secret.png"]);
  });
});
