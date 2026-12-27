import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { noteServer } from "@cadenza/app-state/test/notes";
import { keepUnsentNote } from "../../app/keptNotes.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import LibraryPage from "./LibraryPage.tsx";
import { loadLate } from "./lazy.tsx";

/** The library with one draft on a server that keeps notes. */
async function library() {
  const notes = noteServer();
  const save = (body: object) => notes.fetch("/api/v1/drafts", { method: "POST", body: JSON.stringify(body) });
  await save({ new_id: "d1", title: "Plan", body: "words", files: [], live: true });
  const { services } = makeServices({
    "GET /api/v1/library": () => ({ body: { items: [], sections: [], total: 0 } }),
  });
  const { client } = services;
  const call = client.call.bind(client);
  const { createClient } = await import("@cadenza/app-transport");
  const real = createClient({ fetch: notes.fetch });
  client.call = ((action: string, ...rest: unknown[]) =>
    (/^draft/.test(action) ? real.call : call)(action as never, ...(rest as never[]))) as typeof client.call;
  await loadLate();
  renderWith(<LibraryPage />, services);
  const row = await screen.findByRole("link", { name: "Plan, Only you" });
  return { notes, save, services, row, said: () => services.toaster.getState()?.text };
}

describe("a draft row's menu", () => {
  beforeEach(() => localStorage.clear());
  afterEach(() => localStorage.clear());

  it("opens on right-click, and Delete asks first and has Undo", async () => {
    const l = await library();
    fireEvent.contextMenu(l.row);
    expect((await screen.findAllByRole("menuitem")).map((m) => m.textContent)).toEqual([
      expect.stringMatching(/^Rename/),
      expect.stringMatching(/^Delete/),
    ]);
    fireEvent.click(screen.getByRole("menuitem", { name: /^Delete/ }));
    expect(screen.getByRole("dialog", { name: "Delete “Plan”?" })).toBeTruthy();
    expect(l.notes.drafts.size).toBe(1);
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(l.said()).toBe("Deleted “Plan”"));
    expect(l.notes.drafts.size).toBe(0);
    await waitFor(() => expect(screen.queryByRole("link", { name: "Plan, Only you" })).toBeNull());
    l.services.toaster.undo();
    expect(await screen.findByRole("link", { name: "Plan, Only you" })).toBeTruthy();
    expect([...l.notes.drafts.values()]).toMatchObject([{ title: "Plan", body: "words", live: true, only_you: true }]);
  });

  it("renames it, with Undo", async () => {
    const l = await library();
    fireEvent.click(screen.getByRole("button", { name: "More for Plan" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: /^Rename/ }));
    fireEvent.change(screen.getByRole("textbox", { name: "Name" }), { target: { value: "Better" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("link", { name: "Better, Only you" })).toBeTruthy();
    expect(l.notes.drafts.get("d1")).toMatchObject({ title: "Better", body: "words" });
    l.services.toaster.undo();
    expect(await screen.findByRole("link", { name: "Plan, Only you" })).toBeTruthy();
  });

  it.each(["another device wrote in it", "this browser has unsent words for it"])("deletes nothing when %s", async (why) => {
    const l = await library();
    fireEvent.contextMenu(l.row);
    fireEvent.click(await screen.findByRole("menuitem", { name: /^Delete/ }));
    if (why.startsWith("another")) await l.save({ id: "d1", title: "Plan", body: "newer", files: [], revision: 1, live: true });
    else keepUnsentNote("e1", { scope: "home", note: "d:d1", kept: { text: { title: "Plan" }, state: {} }, at: 1 });
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    expect(await screen.findByText(/was written in just now/)).toBeTruthy();
    expect(l.notes.drafts.size).toBe(1);
  });
});
