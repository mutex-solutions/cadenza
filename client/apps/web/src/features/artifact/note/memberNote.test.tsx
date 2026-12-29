// Writing in somebody else's note: its page, and what waits in this browser between two versions.
import { noteServer } from "@cadenza/app-state/test/notes";
import { MEMBER_SAVE_AFTER_MS } from "@cadenza/app-state";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { forgetWords, hasUnsentNotes } from "../../../app/unsentWords.ts";
import { ClosedNoteLine } from "./ClosedNoteLine.tsx";
import { sendUnsentNotes } from "./noteSending.ts";
import NotePage from "./NotePage.tsx";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

const long = { id: "", handle: "long", name: "Long", server: "" };
const lea = { id: "", handle: "lea", name: "Lea", server: "" };

async function open(role = "edit", ...versions: string[]) {
  const now = { role, limited: 0, onSave: () => {} };
  const server = noteServer(({ method, path }) => {
    const refused = { status: 404, body: { error: { kind: "not_found", message: "not found" } } };
    if (now.role === "out" && (path.startsWith("/api/v1/artifacts/t_1/") || path === "/api/v1/threads/t_1")) return refused;
    if (now.role === "view" && method === "POST" && path.endsWith("/note")) return refused;
    if (method === "POST" && path.endsWith("/note")) now.onSave();
    if (now.limited && method === "POST" && path.endsWith("/note"))
      return { status: 429, body: { error: { kind: "rate_limited", message: "too many attempts", retry_after: now.limited } } };
    if (path === "/api/v1/version") return { body: { features: ["notes", "share", "put-back"] } };
    if (path === "/api/v1/artifacts/t_1/sharing") return { body: { role: now.role, owner: long, people: [], links: [], copies: [] } };
    return undefined;
  });
  server.note("t_1", ...versions);
  for (const v of server.notes.get("t_1")!.versions) v.by = { kind: "owner" };
  const { services } = makeServices({}, { fetch: server.fetch });
  const listeners = new Set<() => void>();
  services.onChange = (f) => {
    listeners.add(f);
    return () => listeners.delete(f);
  };
  const news = () => act(async () => listeners.forEach((f) => f()));
  const before = made.length;
  const view = renderWith(<NotePage id="t_1" />, services);
  const editor = async () => {
    await waitFor(() => expect(made.length).toBe(before + 1));
    const it = made.at(-1) as FakeEditor;
    await waitFor(() => expect(it.box.closest("[hidden]")).toBeNull());
    return it;
  };
  return { server, view, editor, now, services, news };
}
const type = (e: FakeEditor, text: string) => act(() => e.type(text));
const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  history.replaceState(null, "", "/edit/t_1");
});
afterEach(() => {
  vi.useRealTimers();
  forgetWords();
});

it("shows the title over the text, whose it is, and nothing about the owner's agents", async () => {
  const { editor } = await open("edit", "one");
  expect((await editor()).text()).toBe("one");
  expect(screen.getByRole("heading", { level: 1 }).className).not.toContain("sr-only");
  expect(screen.getByText(/you can edit/).textContent?.replace(/\s/g, " ")).toBe("Long's · you can edit");
  expect(screen.queryByText(/Only you|agents/i)).toBeNull();
  expect(await screen.findByRole("button", { name: "Versions, now v1 · Long" })).toBeTruthy();
});

it("keeps what is typed in this browser and makes a version of it after a longer pause", async () => {
  const { server, editor } = await open("edit", "one");
  const e = await editor();
  await type(e, "one, and mine");
  await wait(2_000);
  expect(screen.getByText("Saved in this browser")).toBeTruthy();
  expect(hasUnsentNotes()).toBe(true);
  expect(server.memberSaves()).toEqual([]);
  await wait(MEMBER_SAVE_AFTER_MS);
  expect(server.memberSaves()).toEqual([{ base_version: 1, body: "one, and mine", files: [] }]);
  expect(server.saves()).toEqual([]);
  expect(screen.getByText("Saved")).toBeTruthy();
  expect(await screen.findByRole("button", { name: "Versions, now v2 · you" })).toBeTruthy();
});

it("makes it on leaving, without the pause", async () => {
  const { server, view, editor } = await open("edit", "one");
  await type(await editor(), "mine");
  view.unmount();
  await wait(0);
  expect(server.versions("t_1")).toEqual(["one", "mine"]);
});

it("brings in what somebody else wrote and names them where both changed a line", async () => {
  const { server, editor } = await open("edit", "a\nb");
  const e = await editor();
  server.personPost("t_1", "a from Lea\nb", lea);
  await type(e, "a from me\nb");
  await wait(MEMBER_SAVE_AFTER_MS);
  expect(await screen.findByText("Lea changed lines you were writing. Yours were kept.")).toBeTruthy();
  expect(e.text()).toContain("a from me");
});

it("says that the owner is writing, keeps the text, and saves it later by itself", async () => {
  const { server, editor } = await open("edit", "one");
  const e = await editor();
  server.state.ownerWrites = true;
  await type(e, "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.queryByRole("button", { name: /retry/i })).toBeNull();
  expect(screen.getByText("Long is editing now. Your changes will be sent automatically.")).toBeTruthy();
  expect(hasUnsentNotes()).toBe(true);
  server.state.ownerWrites = false;
  await wait(6_000);
  expect(server.versions("t_1")).toEqual(["one", "mine"]);
  expect(screen.queryByRole("alert")).toBeNull();
});

it("saves again by itself once the wait the server asked for is over, and not before", async () => {
  const { server, editor, now } = await open("edit", "one");
  const e = await editor();
  now.limited = 42;
  await type(e, "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  const asked = () => server.memberSaves().length;
  const before = asked();
  now.limited = 0;
  await wait(41_000);
  expect(asked()).toBe(before);
  expect(hasUnsentNotes()).toBe(true);
  await wait(2_000);
  expect(server.versions("t_1")).toEqual(["one", "mine"]);
  expect(screen.queryByRole("alert")).toBeNull();
});

it("typing on doesn't end the wait the server asked for", async () => {
  const { server, editor, now } = await open("edit", "one");
  const e = await editor();
  now.limited = 42;
  await type(e, "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  const before = server.memberSaves().length;
  now.limited = 0;
  await type(e, "mine too");
  await wait(41_000);
  expect(server.memberSaves().length).toBe(before);
  await wait(2_000);
  expect(server.memberSaves().length).toBe(before + 1);
  expect(server.versions("t_1")).toEqual(["one", "mine too"]);
});

it("two tabs whose text is refused and changes all the time stay far below what the server takes in a minute", async () => {
  const { server, editor, news } = await open("edit", "one");
  const e = await editor();
  server.state.ownerWrites = true;
  await type(e, "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  const before = server.memberSaves().length;
  // Somebody comments or saves every two seconds, and each time the waiting text is offered again.
  for (let s = 0; s < 60; s += 2) {
    await news();
    await wait(2_000);
  }
  const perTab = server.memberSaves().length - before;
  expect(perTab).toBeGreaterThan(0);
  expect(2 * perTab).toBeLessThan(120);
});

it("says that you can only view it now, and where your words wait, until they are thrown away", async () => {
  const { view, editor, now, services } = await open("edit", "one");
  const e = await editor();
  now.role = "view";
  await type(e, "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  expect(screen.getByRole("alert").textContent).toContain("You can only view this. Long can let you edit it.");
  expect.soft(screen.queryByRole("toolbar")).toBeNull();
  expect.soft(screen.queryByRole("button", { name: /retry/i })).toBeNull();
  expect(screen.getByText("Not saved")).toBeTruthy();
  expect(screen.getByText("Your text is still here to copy.")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Copy" }).classList.contains("primary")).toBe(true);
  expect(screen.queryByText(/no longer shares/)).toBeNull();
  expect(
    screen
      .getByText(/^Long's/)
      .closest("p")
      ?.textContent?.replace(/\s/g, " "),
  ).toBe("Long's · you can view");
  view.unmount();
  await wait(0);
  renderWith(<ClosedNoteLine id="t_1" />, services);
  expect(screen.getByRole("link", { name: "Show my text" }).getAttribute("href")).toBe("/a/t_1/edit");
  expect(screen.getByRole("status").textContent).toBe("Not saved · Show my text");
});

it("keeps refused words read-only even if edit access returns before leaving", async () => {
  const { editor, now, server, view } = await open("edit", "one");
  const e = await editor();
  now.role = "view";
  await type(e, "private words");
  await wait(MEMBER_SAVE_AFTER_MS);
  expect.soft(e.box.readOnly).toBe(true);
  now.role = "edit";
  await wait(6_000);
  view.unmount();
  await wait(0);
  expect(server.versions("t_1")).toEqual(["one"]);
  expect(hasUnsentNotes()).toBe(true);
});

it("does not automatically publish refused words when edit access returns while the page stays open", async () => {
  const { server, editor, now } = await open("edit", "one");
  const e = await editor();
  await type(e, "mine");
  now.role = "view";
  await wait(MEMBER_SAVE_AFTER_MS);
  expect(screen.getByText("Your text is still here to copy.")).toBeTruthy();
  now.role = "edit";
  await wait(6_000);
  expect(server.versions("t_1")).toEqual(["one"]);
  expect(hasUnsentNotes()).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await wait(0);
  expect(server.versions("t_1")).toEqual(["one", "mine"]);
});

it("checks a reopened note's role without sending refused words", async () => {
  const { server, editor, now, view, services } = await open("edit", "one");
  await type(await editor(), "mine");
  now.role = "view";
  await wait(MEMBER_SAVE_AFTER_MS);
  view.unmount();
  await wait(0);
  renderWith(<NotePage id="t_1" />, services);
  await screen.findByRole("heading", { level: 1 });
  await wait(0);
  expect(
    screen
      .queryByText(/^Long's/)
      ?.closest("p")
      ?.textContent?.replace(/\s/g, " "),
  ).toBe("Long's · you can view");
  expect(server.versions("t_1")).toEqual(["one"]);
});

it("requires Save after leaving and reopening a refused note", async () => {
  const { server, editor, now, view, services } = await open("edit", "one");
  await type(await editor(), "mine");
  now.role = "view";
  await wait(MEMBER_SAVE_AFTER_MS);
  view.unmount();
  await wait(0);
  now.role = "edit";
  renderWith(<NotePage id="t_1" />, services);
  await screen.findByRole("heading", { level: 1 });
  await wait(6_000);
  expect(server.versions("t_1")).toEqual(["one"]);
  expect(screen.getByRole("button", { name: "Copy" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await wait(0);
  expect(server.versions("t_1")).toEqual(["one", "mine"]);
});

it("stops editing a fully saved note as soon as the owner removes you", async () => {
  const { editor, now, news } = await open("edit", "one");
  const e = await editor();
  now.role = "out";
  await news();
  await wait(0);
  expect(e.box.readOnly).toBe(true);
  expect(screen.getByRole("alert").textContent).toContain("Long no longer shares this with you");
  expect(screen.queryByText(/you can edit/)).toBeNull();
  expect(screen.queryByRole("toolbar")).toBeNull();
  expect(screen.queryByText("Not saved")).toBeNull();
  expect(hasUnsentNotes()).toBe(false);
});

for (const [role, says] of [
  ["view", "You can only view this. Long can let you edit it."],
  ["out", "Long no longer shares this with you"],
] as const)
  it(`says at once that the right is gone while something is typed, and keeps the words to copy: ${role}`, async () => {
    const { editor, now, news, server } = await open("edit", "one");
    const e = await editor();
    await type(e, "one\nmine");
    now.role = role;
    await news();
    await wait(0);
    expect(screen.getByRole("alert").textContent).toContain(says);
    expect(e.box.readOnly).toBe(true);
    expect(e.text()).toBe("one\nmine");
    expect(screen.getByRole("button", { name: "Copy" })).toBeTruthy();
    expect(screen.queryByText(/you can edit/)).toBeNull();
    // Given back, the words still wait for the person.
    now.role = "edit";
    await news();
    await wait(MEMBER_SAVE_AFTER_MS);
    expect(server.memberSaves()).toEqual([]);
    expect(e.box.readOnly).toBe(true);
    expect(hasUnsentNotes()).toBe(true);
  });

it("locks a saved note when it is only to be viewed, and opens it again when it may be edited", async () => {
  const { editor, now, news } = await open("edit", "one");
  const e = await editor();
  now.role = "view";
  await news();
  await wait(0);
  expect(e.box.readOnly).toBe(true);
  expect(screen.getByText(/you can view/)).toBeTruthy();
  expect(screen.queryByText("Your text is still here to copy.")).toBeNull();
  now.role = "edit";
  await news();
  await wait(0);
  expect(e.box.readOnly).toBe(false);
  expect(screen.getByText(/you can edit/)).toBeTruthy();
});

it("goes on typing when the right could not be asked for", async () => {
  const { editor, news, server } = await open("edit", "one");
  const e = await editor();
  await type(e, "one\nmine");
  server.state.down = true;
  await news();
  await wait(0);
  expect(e.box.readOnly).toBe(false);
  expect(screen.queryByRole("alert")).toBeNull();
});

it("sends waiting words as soon as the owner's version arrives", async () => {
  const { server, editor, news } = await open("edit", "one");
  const e = await editor();
  server.state.ownerWrites = true;
  await type(e, "one\nmine");
  await wait(MEMBER_SAVE_AFTER_MS);
  expect(screen.getByText("Long is editing now. Your changes will be sent automatically.")).toBeTruthy();
  server.personPost("t_1", "zero\none");
  server.state.ownerWrites = false;
  await news();
  await wait(0);
  expect(server.versions("t_1")).toEqual(["one", "zero\none", "zero\none\nmine"]);
});

it("throws away the words of a note that is closed to you, with Undo", async () => {
  const { editor, now, services } = await open("edit", "one");
  renderWith(<ClosedNoteLine id="t_1" />, services);
  const e = await editor();
  expect(screen.queryByRole("button", { name: "Discard" })).toBeNull();
  now.role = "out";
  await type(e, "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  expect(screen.getByRole("alert").textContent).toContain("Long no longer shares this with you");
  expect(screen.queryByText(/you can edit/)).toBeNull();
  expect.soft(screen.queryByRole("button", { name: /Versions/ })).toBeNull();
  expect.soft(screen.queryByRole("button", { name: /retry/i })).toBeNull();
  expect.soft(screen.queryByRole("toolbar")).toBeNull();
  expect(e.text()).toBe("mine");
  expect(screen.getByRole("link", { name: "Show my text" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Discard" }));
  expect(hasUnsentNotes()).toBe(false);
  expect(screen.queryByRole("link", { name: "Show my text" })).toBeNull();
  act(() => services.toaster.undo());
  expect(hasUnsentNotes()).toBe(true);
  expect(screen.getByRole("link", { name: "Show my text" })).toBeTruthy();
});

it("does not call words lost that only wait", async () => {
  const { server, editor, services } = await open("edit", "one");
  renderWith(<ClosedNoteLine id="t_1" />, services);
  server.state.ownerWrites = true;
  await type(await editor(), "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  expect(hasUnsentNotes()).toBe(true);
  expect(screen.queryByRole("link", { name: "Show my text" })).toBeNull();
});

it("does not open for who can only view", async () => {
  await open("view", "one");
  expect(await screen.findByText(/You can only view this\. Long can let you edit it\./)).toBeTruthy();
});

/**
 * The page goes away while its save is on its way: what the browser keeps then is all the next page has. arrives: the
 * server still gets that save.
 */
async function goneWhileSaving(arrives: boolean) {
  const it = await open("edit", "one");
  const e = await it.editor();
  const { client } = it.services;
  await type(e, "one\nmine");
  let kept = "";
  const asked = () => {
    kept ||= JSON.stringify({ ...localStorage });
    if (arrives) return;
    it.server.state.before = asked;
    throw new TypeError("network");
  };
  it.server.state.before = asked;
  it.server.state.loseAnswer = arrives;
  window.dispatchEvent(new Event("pagehide"));
  await wait(0);
  it.view.unmount();
  await wait(0);
  it.server.state.before = undefined;
  expect(kept).not.toBe("");
  localStorage.clear();
  for (const [k, v] of Object.entries(JSON.parse(kept) as Record<string, string>)) localStorage.setItem(k, v);
  return { ...it, client };
}

it("leaves no row for words that arrived as the page went away, and saves them once", async () => {
  const { server, client, services } = await goneWhileSaving(true);
  renderWith(<ClosedNoteLine id="t_1" />, services);
  expect(screen.queryByText(/Not saved/)).toBeNull();
  await act(() => sendUnsentNotes(client, "home"));
  expect(server.versions("t_1")).toEqual(["one", "one\nmine"]);
  expect(hasUnsentNotes()).toBe(false);
});

it("sends waiting words of a page that is gone once the owner stopped", async () => {
  const { server, client, services } = await goneWhileSaving(false);
  renderWith(<ClosedNoteLine id="t_1" />, services);
  server.state.ownerWrites = true;
  expect(await sendUnsentNotes(client, "home")).toBe(1);
  expect(screen.queryByText(/Not saved/)).toBeNull();
  server.state.ownerWrites = false;
  expect(await sendUnsentNotes(client, "home")).toBe(0);
  expect(server.versions("t_1")).toEqual(["one", "one\nmine"]);
});

it("does not add words again that the owner put back after the page went away", async () => {
  const { server, client } = await goneWhileSaving(true);
  server.personPost("t_1", "one");
  await sendUnsentNotes(client, "home");
  expect(server.versions("t_1")).toEqual(["one", "one\nmine", "one"]);
  expect(hasUnsentNotes()).toBe(false);
});

it("keeps words of a page that is gone when the right is gone too, and never sends them", async () => {
  const { server, client, now, services } = await goneWhileSaving(false);
  now.role = "view";
  await sendUnsentNotes(client, "home");
  renderWith(<ClosedNoteLine id="t_1" />, services);
  expect(screen.getByRole("link", { name: "Show my text" })).toBeTruthy();
  now.role = "edit";
  await sendUnsentNotes(client, "home");
  expect(server.versions("t_1")).toEqual(["one"]);
  expect(hasUnsentNotes()).toBe(true);
});

it("typing during a save respects the wait in its reply", async () => {
  const { server, editor, now } = await open("edit", "one");
  const e = await editor();
  now.limited = 42;
  now.onSave = () => e.type("latest");
  await type(e, "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  now.limited = 0;
  await wait(41_000);
  expect(server.memberSaves()).toHaveLength(1);
  await wait(2_000);
  expect(server.versions("t_1")).toEqual(["one", "latest"]);
});

it("coming back online does not end the wait for a save", async () => {
  const { server, editor, now } = await open("edit", "one");
  now.limited = 42;
  await type(await editor(), "mine");
  await wait(MEMBER_SAVE_AFTER_MS);
  now.limited = 0;
  fireEvent(window, new Event("online"));
  await wait(41_000);
  expect(server.memberSaves()).toHaveLength(1);
  await wait(2_000);
  expect(server.versions("t_1")).toEqual(["one", "mine"]);
});
