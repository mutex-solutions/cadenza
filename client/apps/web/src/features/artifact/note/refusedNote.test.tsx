// A note whose text the server refuses says why.
import { noteServer } from "@cadenza/app-state/test/notes";
import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import NotePage from "./NotePage.tsx";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

/** What the server says to a note it does not take; empty when it takes it. */
let refuse = "";

async function open() {
  const server = noteServer(({ method, path }) =>
    refuse && method === "POST" && path === "/api/v1/drafts"
      ? { status: 400, body: { error: { kind: "invalid", message: refuse } } }
      : undefined,
  );
  const { services } = makeServices({}, { fetch: server.fetch });
  const before = made.length;
  renderWith(<NotePage />, services);
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  return { editor };
}
const type = (editor: FakeEditor, text: string) => act(() => editor.type(text));
const pause = () => act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  refuse = "";
  history.replaceState(null, "", "/new");
});
afterEach(() => vi.useRealTimers());

it("says why the server refuses a text, and offers no try that can't work when it is too long", async () => {
  refuse = "the note holds a file that is gone";
  const { editor } = await open();
  await type(editor, "Plan\nbody");
  await pause();
  expect(screen.getByText("Not saved. Try again")).toBeTruthy();
  expect(screen.getByText(/holds a file that is gone/)).toBeTruthy();
  refuse = "body is too long (101158 characters; the limit is 100000)";
  await type(editor, "Plan\na long text");
  await pause();
  expect(screen.getByRole("alert").textContent).toBe("The note has 101,158 of 100,000 characters. Shorten it by 1,158.");
  expect(screen.getByText("Not saved")).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Try again/ })).toBeNull();
  refuse = "";
  await type(editor, "Plan\na text");
  await pause();
  expect(screen.getByText("Saved")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});
