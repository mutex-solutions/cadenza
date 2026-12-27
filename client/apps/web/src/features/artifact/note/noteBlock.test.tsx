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
  fireEvent.click(add);
  fireEvent.click(await screen.findByText("Week card"));
  fireEvent.click(await screen.findByText("Insert block"));
  await waitFor(() => expect(editor.box.value).toContain("![Week card](week-card-1.block.html)"));
  await act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));
  expect(server.saves().at(-1)?.files).toEqual([file]);
  await waitFor(() => expect(typeof editor.options.pictureUrl?.(file.name)).toBe("function"), { timeout: 1200 });
});
