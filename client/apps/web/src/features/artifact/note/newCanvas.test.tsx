// A new canvas in the whole app: its address changes when it is first saved, and nothing else on the screen may.
import { noteServer, type Call } from "@cadenza/app-state/test/notes";
import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "../../../app/App.tsx";
import { navigate } from "../../../app/router.tsx";
import { libPage, makeServices, renderWith } from "../../../app/test/helpers.tsx";
import "../../../app/test/screens.ts";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

const answers: Record<string, unknown> = {
  "/api/v1/version": { server: "1.0.0", api: 1, min_cli_version: "1.0.0", setup_needed: false },
  "/api/v1/auth/methods": { passkey: false, email_link: false, password: true },
  "/api/v1/me": { owner_id: "ana", email: "ana@acme.dev", role: "member" },
  "/api/v1/threads": { threads: [] },
  "/api/v1/library": libPage([]).body,
  "/api/v1/notifications": { items: [] },
  "/api/v1/access": { level: 2, new_readers: 0 },
  "/api/v1/events": { events: [], last: 1 },
};
const others = ({ method, path }: Call) => (method === "GET" && path in answers ? { body: answers[path] } : undefined);
let server = noteServer(others);
const pause = () => act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  server = noteServer(others);
  history.replaceState(null, "", "/new");
});
afterEach(() => void vi.useRealTimers());

it("keeps its editor and caret over the first save, and asks for no version yet", async () => {
  const before = made.length;
  renderWith(<App />, makeServices({}, { fetch: server.fetch }).services);
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  await waitFor(() => expect(document.activeElement).toBe(editor.box));
  await act(() => editor.type("Hôm nay\nđi"));
  await pause();
  const [draft] = [...server.drafts.keys()];
  expect(location.pathname).toBe(`/new/${draft}`);
  await act(() => editor.type("Hôm nay\nđi chợ"));
  await pause();
  expect(made.length).toBe(before + 1);
  expect(editor.destroyed).toBe(false);
  expect(document.activeElement).toBe(editor.box);
  expect(server.saves().map((s) => s.body)).toEqual(["đi", "đi chợ"]);
  expect(server.calls.some((c) => c.query.get("keep") === "true")).toBe(false);

  // New note once more is another one, and the first is kept.
  act(() => navigate("/new"));
  await waitFor(() => expect(made.length).toBe(before + 2));
  await waitFor(() => expect(server.versions("t_1")).toEqual(["đi chợ"]));
  expect((made.at(-1) as FakeEditor).box.value).toBe("\n");
  expect(screen.getAllByRole("textbox", { name: "Note text" })).toHaveLength(1);
});
