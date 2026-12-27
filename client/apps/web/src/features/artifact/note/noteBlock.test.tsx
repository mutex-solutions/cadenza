// A block of a person's own goes from the picker into a note.
import { heardFeatures } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import NotePage from "./NotePage.tsx";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));
beforeEach(() => {
  made.length = 0;
  vi.useFakeTimers({ shouldAdvanceTime: true });
  history.replaceState(null, "", "/new");
});
afterEach(() => vi.useRealTimers());

it("inserts a filled block at the caret and saves its file", async () => {
  const entry = { kind: "block", name: "week-card", version: 1, source: "agent", group: "yours" };
  const file = {
    name: "week-card-1.block.html",
    type: "text/html",
    size: 128,
    sha256: "abc",
    block: { name: "week-card", version: 1, data: {} },
  };
  const server = noteServer((call) => {
    if (call.path === "/api/v1/catalog") return { body: { items: [entry], recent: [] } };
    if (call.path === "/api/v1/catalog/block/week-card") return { body: { entry, definition: { fields: [] } } };
    if (call.path === "/api/v1/blocks/week-card/fill") return { body: file };
    if (call.path === "/api/v1/access") return { body: { level: 2, new_readers: 0 } };
    return undefined;
  });
  const { services } = makeServices({}, { fetch: server.fetch });
  heardFeatures(services.client, ["templates", "notes"]);
  renderWith(<NotePage />, services);
  await waitFor(() => expect(made.length).toBe(1));
  const editor = made[0] as FakeEditor;
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  const add = await screen.findByRole("button", { name: "Add a block" }, { timeout: 1600 });
  // The buttons of the row look alike: none has a sign of its own.
  expect(add.closest("[role=toolbar]")?.textContent).not.toContain("+");
  add.focus();
  fireEvent.click(add);
  fireEvent.click(await screen.findByText("Week card"));
  fireEvent.click(await screen.findByText("Insert block"));
  await waitFor(() => expect(editor.box.value).toContain("![Week card](week-card-1.block.html)"));
  // What is typed next goes on in the text, not into the button that opened the picker.
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(document.activeElement).toBe(editor.box);
  await act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));
  expect(server.saves().at(-1)?.files).toEqual([file]);
  await waitFor(() => expect(typeof editor.options.pictureUrl?.(file.name)).toBe("function"), { timeout: 1200 });
});

it("draws the block of somebody else's note through that note", async () => {
  const picture = { name: "shot.png", type: "image/png", size: 9, sha256: "shot" };
  const file = {
    name: "photo-card-1.block.html",
    type: "text/html",
    size: 128,
    sha256: "page",
    block: { name: "photo-card", version: 1, data: {}, pictures: [picture] },
  };
  const server = noteServer(({ path }) => {
    if (path === "/api/v1/version") return { body: { features: ["notes", "share", "templates"] } };
    if (path === "/api/v1/artifacts/t_1/sharing")
      return { body: { role: "edit", owner: { id: "", handle: "long", name: "Long", server: "" }, people: [], links: [], copies: [] } };
    return undefined;
  });
  server.note("t_1", "![Photo](photo-card-1.block.html)");
  Object.assign(server.notes.get("t_1")!.versions[0]!, { by: { kind: "owner" }, files: [file] });
  const { services } = makeServices({}, { fetch: server.fetch });
  // The server gives a file of Long's only through the note that has it.
  const asked: string[] = [];
  services.resolveFile = async (sha, _name, of) => {
    asked.push(`${of} ${sha}`);
    if (of !== "t_1") throw new Error("404");
    return "data:text/html,<b>Photo</b>";
  };
  renderWith(<NotePage id="t_1" />, services);
  await waitFor(() => expect(made.length).toBe(1));
  const editor = made[0] as FakeEditor;
  const source = () => editor.options.pictureUrl?.(file.name);
  await waitFor(() => expect(typeof source()).toBe("function"));
  const box = document.body.appendChild(document.createElement("div"));
  const stop = (source() as (box: HTMLElement) => () => void)(box);
  await waitFor(() => expect(asked.length).toBeGreaterThan(0), { timeout: 5000 });
  expect(asked[0]).toBe("t_1 page");
  await act(() => vi.advanceTimersByTimeAsync(100));
  expect(box.textContent).not.toContain("Page unavailable");
  stop();
  box.remove();
});
