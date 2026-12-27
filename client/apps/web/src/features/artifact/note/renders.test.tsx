// The editor owns the body; the surrounding page only needs the title, status and controls.
import { act, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { makeServices } from "../../../app/test/helpers.tsx";
import { renderCounts } from "../../../app/test/renderCounts.tsx";
import NotePage from "./NotePage.tsx";
import { made } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

afterEach(() => void vi.useRealTimers());

it("keeps typing in the editor between the first change and autosave", async () => {
  history.replaceState(null, "", "/new");
  const app = makeServices({ "GET /api/v1/access": () => ({ body: { level: 2 } }) });
  const measure = renderCounts(<NotePage />, app);
  await screen.findByRole("heading", { level: 1 });
  await act(async () => {});
  vi.useFakeTimers();
  const editor = made.at(-1)!;
  expect(await measure(() => editor.type("Plan\na"))).toEqual({ commits: 1, calls: [] });
  expect(screen.getByText("Saving…")).toBeTruthy();
  expect(await measure(() => editor.type("Plan\nab"))).toEqual({ commits: 0, calls: [] });
  expect(await measure(() => editor.type("Changed\nab"))).toEqual({ commits: 1, calls: [] });
  expect(screen.getByRole("heading", { name: "Changed" })).toBeTruthy();
  expect(await measure(() => editor.type("Changed\n- [ ] ab"))).toEqual({ commits: 1, calls: [] });
  expect(screen.getByRole("button", { name: "Tick" })).toBeTruthy();
});
