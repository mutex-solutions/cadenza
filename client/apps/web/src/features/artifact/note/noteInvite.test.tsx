// A name you wrote in a canvas that is not in it yet.
import { noteServer } from "@cadenza/app-state/test/notes";
import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import NotePage from "./NotePage.tsx";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

beforeEach(() => void vi.useFakeTimers({ shouldAdvanceTime: true }));
afterEach(() => void vi.useRealTimers());

it("offers Invite while writing in a kept note", async () => {
  const person = { id: "o_mai", name: "Mai", handle: "mai", server: "example.test" };
  const answers: Record<string, unknown> = {
    "/api/v1/artifacts/t_1/mentions": { items: [] },
    "/api/v1/version": { features: ["editing", "notes", "share"] },
    "/api/v1/artifacts/t_1/sharing": { role: "owner", owner: {}, people: [] },
  };
  const server = noteServer(({ path }) => (answers[path] ? { body: answers[path] } : undefined));
  server.note("t_1", "Ask @mai");
  const { services } = makeServices({}, { fetch: server.fetch });
  const heard = new Set<Parameters<typeof services.onChange>[0]>();
  services.onChange = (f) => {
    heard.add(f);
    return () => heard.delete(f);
  };
  const before = made.length;
  renderWith(<NotePage id="t_1" />, services);
  await waitFor(() => expect(made.length).toBe(before + 1));
  await act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));
  expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
  answers["/api/v1/artifacts/t_1/mentions"] = { items: [{ person, by_kind: "owner", excerpt: "Ask @mai" }] };
  act(() => heard.forEach((f) => f({ seq: 9, kind: "sharing.changed", at: 1, thread: "t_1" })));
  await act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));
  expect(screen.getByText("Your mention didn’t invite @mai")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Invite" })).toBeTruthy();
});
