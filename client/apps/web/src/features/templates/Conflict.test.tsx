// Somebody saved another version while a part was being changed: the same three ways on as a drawing has.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { editPage, entry, post, threadOf } from "./test/forms.tsx";

beforeEach(() => localStorage.clear());
const block = (name: string, day: string) => ({
  name,
  label: name,
  block: "webpage",
  value: { file: { sha256: day, size: 1, type: "text/html", name, block: { name: "week-card", version: 1, data: { day } } } },
});
const page = post("report", [block("First", "Monday"), block("Second", "Friday")]);
const newer = { ...post("report", [block("First", "Tuesday"), block("Second", "Sunday")], 2), author: { name: "An" } } as typeof page;
const card = entry("block", "week-card", "agent");
const definition = { fields: [{ name: "day", type: "text", required: true }] };
const routes = (latest: typeof page, later: (typeof page)[]) => ({
  "GET /api/v1/catalog/block/week-card": () => ({ body: { entry: card, definition, versions: [] } }),
  "GET /api/v1/threads/t1": () => threadOf(page, latest, ...later)["GET /api/v1/threads/t1"](),
  "POST /api/v1/artifacts/t1/page": (call: { body: unknown }) =>
    (call.body as { base_version: number }).base_version === latest.seq
      ? { body: { artifact_id: "t1", post_id: "p3", version: 3 } }
      : { status: 409, body: { error: { kind: "conflict", message: "a newer version is ready" } } },
});
async function meet(latest = newer, later: (typeof page)[] = []) {
  const refresh = vi.fn();
  const shown = editPage(page, routes(latest, later), refresh);
  fireEvent.click(await screen.findByRole("button", { name: "Edit First" }, { timeout: 3000 }));
  fireEvent.change(await screen.findByDisplayValue("Monday"), { target: { value: "Wednesday" } });
  fireEvent.click(screen.getByText("Save version"));
  expect(await screen.findByText("An saved version 2 while you were writing. Yours isn't saved yet.")).toBeTruthy();
  return { ...shown, refresh, bodies: () => shown.f.of("POST", "/api/v1/artifacts/t1/page").map((c) => c.body) };
}

it("keeps yours as the next version, with the other person's words in the parts you left alone", async () => {
  const { bodies, refresh } = await meet();
  expect(screen.getByDisplayValue("Wednesday")).toBeTruthy();
  fireEvent.click(screen.getByText("Keep mine as version 3"));
  await waitFor(() => expect(refresh).toHaveBeenCalled());
  expect(bodies()[1]).toEqual({
    save_id: expect.any(String),
    base_version: 2,
    data: { First: { day: "Wednesday" }, Second: { day: "Sunday" } },
  });
  expect(screen.queryByRole("dialog")).toBeNull();
});
it("looks at the other version beside yours, or goes on with it", async () => {
  const open = vi.spyOn(window, "open").mockReturnValue(null);
  const { bodies, refresh } = await meet();
  fireEvent.click(screen.getByText("Look at version 2"));
  expect(open).toHaveBeenCalledWith("/a/t1?post=p2", "_blank", "noopener");
  expect(screen.getByDisplayValue("Wednesday")).toBeTruthy();
  fireEvent.click(screen.getByText("Use version 2"));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(refresh).toHaveBeenCalled();
  expect(bodies()).toHaveLength(1);
});
it("asks anew when a newer version came before the other one was used", async () => {
  const later: (typeof page)[] = [];
  const { refresh } = await meet(newer, later);
  later.push({ ...newer, id: "p3", seq: 3 });
  fireEvent.click(screen.getByText("Use version 2"));
  expect(await screen.findByText("An saved version 3 while you were writing. Yours isn't saved yet.")).toBeTruthy();
  expect(screen.getByDisplayValue("Wednesday")).toBeTruthy();
  expect(refresh).not.toHaveBeenCalled();
  fireEvent.click(screen.getByText("Use version 3"));
  await waitFor(() => expect(refresh).toHaveBeenCalled());
});
it("says so when the other version is no longer the same form", async () => {
  const { bodies } = await meet({ ...newer, attachments: post("plan", [], 2).attachments });
  fireEvent.click(screen.getByText("Keep mine as version 3"));
  expect(await screen.findByText(/made from another template/)).toBeTruthy();
  expect(bodies()).toHaveLength(1);
  expect(screen.getByDisplayValue("Wednesday")).toBeTruthy();
});
