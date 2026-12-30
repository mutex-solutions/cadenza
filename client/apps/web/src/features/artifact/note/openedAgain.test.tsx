// A new note whose page is closed and opened again: its words and what it is called.
import { noteServer } from "@cadenza/app-state/test/notes";
import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import NotePage from "./NotePage.tsx";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

let server = noteServer();
const cut: typeof fetch = () => Promise.reject(new TypeError("cut"));

async function open(draftId?: string, fetch = server.fetch) {
  const before = made.length;
  const view = renderWith(<NotePage draftId={draftId} />, makeServices({}, { fetch }).services);
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  return { editor, view };
}
const type = (editor: FakeEditor, text: string) => act(() => editor.type(text));
const pause = () => act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));
const heading = () => screen.getByRole("heading", { level: 1 }).textContent;

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  server = noteServer();
  history.replaceState(null, "", "/new");
});
afterEach(() => void vi.useRealTimers());

it("is called by its first words when they stand below an empty first line", async () => {
  const { editor, view } = await open();
  await type(editor, "\nPlan\nfirst words");
  expect(heading()).toBe("Plan");
  await pause();
  const [draftId] = [...server.drafts.keys()];
  view.unmount();
  await open(draftId);
  expect(heading()).toBe("Plan");
});

it("has its words after a reload when the server was away, and New note once more is an empty one", async () => {
  const { editor, view } = await open(undefined, cut);
  await type(editor, "Plan\nfirst words");
  await pause();
  expect(location.pathname).toBe("/new");
  view.unmount();
  const { editor: again, view: second } = await open();
  expect(again.box.value).toBe("Plan\nfirst words");
  await pause();
  expect(server.saves()).toMatchObject([{ title: "Plan", body: "first words" }]);
  second.unmount();
  history.pushState({ depth: 1 }, "", "/new");
  expect((await open()).editor.box.value).toBe("\n");
});
