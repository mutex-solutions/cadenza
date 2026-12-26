import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { PeopleSection } from "../sharing/PeopleSection.tsx";
import { own } from "@cadenza/app-state/test/names";
import { notFree, oldOwn } from "./fixtures.ts";

const DAY = 86_400_000;
const live = own({ handle: "long.dinh", suggested: undefined, suggested_from: undefined });

async function show(people: PeopleSettings, routes: Routes = {}) {
  const s = makeServices({ "GET /api/v1/people": () => ({ body: people }), ...routes });
  renderWith(<PeopleSection />, s.services);
  await screen.findByRole("heading", { name: "People" });
  return { ...s, posts: () => s.f.of("POST", "/api/v1/people").map((c) => c.body) };
}
const change = () => screen.queryByRole("button", { name: "Change your @name" });
const field = (name: string) => screen.getByLabelText(name) as HTMLInputElement;

it("says a kept name is kept, and the first choice says it is live at once", async () => {
  const { posts } = await show(own(), { "POST /api/v1/people": () => ({ body: own({ handle: "mai", suggested: undefined }) }) });
  expect(screen.getByText("@mai.tran is kept for you. Nobody sees it until you share or accept something.")).toBeTruthy();
  fireEvent.click(change()!);
  expect(screen.getByRole("dialog", { name: "Choose your @name" })).toBeTruthy();
  expect(screen.queryByText(/stays yours for 90 days/)).toBeNull();
  expect(field("@name").value).toBe("mai.tran");
  fireEvent.change(field("@name"), { target: { value: "mai" } });
  fireEvent.click(screen.getByRole("button", { name: "Save name" }));
  expect(await screen.findByText(`@mai on ${location.host}`)).toBeTruthy();
  expect([posts(), screen.queryByRole("dialog")]).toEqual([[{ handle: "mai", handle_first: true }], null]);
});

it("says what a change does before it happens; Cancel changes nothing", async () => {
  const { posts } = await show(live);
  expect(screen.getByText(`@long.dinh on ${location.host}`)).toBeTruthy();
  fireEvent.click(change()!);
  const dialog = screen.getByRole("dialog", { name: "Change your @name" });
  expect(dialog.textContent).toContain("People you share with see the new name at once.");
  expect(dialog.textContent).toContain("@long.dinh stays yours for 90 days. Nobody else can take it, and you can take it back.");
  expect(dialog.textContent).toContain("You can change again in 30 days.");
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect([posts(), screen.queryByRole("dialog")]).toEqual([[], null]);
});

it("keeps the dialog open with the reason when the change didn't happen", async () => {
  let answer: () => object = () => notFree("long", "long.47");
  await show(live, { "POST /api/v1/people": () => answer() });
  fireEvent.click(change()!);
  fireEvent.change(field("New @name"), { target: { value: "long" } });
  const save = () => fireEvent.click(screen.getByRole("button", { name: "Change name" }));
  save();
  expect((await screen.findByRole("alert")).textContent).toBe("@long is not free here.");
  fireEvent.click(screen.getByRole("button", { name: "@long.47" }));
  answer = () => Promise.reject(new TypeError("Failed to fetch"));
  save();
  expect((await screen.findByRole("alert")).textContent).toMatch(/^Couldn't save\. /);
  expect(screen.getByRole("dialog")).toBeTruthy();
});

it("after a change shows until when the old name is kept, and from when the next change is possible", async () => {
  const old = [{ handle: "long.dinh", until: Date.now() + 87 * DAY }];
  await show(own({ handle: "long", suggested: undefined, handle_change_at: Date.now() + 27 * DAY, old_handles: old }));
  // A row of its own after the names, not a second line under the one that is live.
  const again = screen.getByText(/^You can change your @name again on \d+ \w+\.$/).closest("li")!;
  expect(again.textContent).not.toContain("@long");
  expect(again.previousElementSibling?.textContent).toMatch(/^@long\.dinhKept for you/);
  expect(screen.getByText(/^Kept for you until \d+ \w+\. Nobody else can take it\.$/)).toBeTruthy();
  expect([change(), screen.queryByRole("button", { name: /^Take it back/ })]).toEqual([null, null]);
});

it("takes an old name back through the same dialog once a change is possible", async () => {
  const old = [{ handle: "long.dinh", until: Date.now() + 40 * DAY }];
  const { posts } = await show(own({ handle: "long", suggested: undefined, old_handles: old }), {
    "POST /api/v1/people": () => ({ body: live }),
  });
  fireEvent.click(screen.getByRole("button", { name: "Take it back: @long.dinh" }));
  expect(field("New @name").value).toBe("long.dinh");
  fireEvent.click(screen.getByRole("button", { name: "Change name" }));
  await waitFor(() => expect(posts()).toEqual([{ handle: "long.dinh" }]));
});

it("says that an admin took the name away, and which one is kept now", async () => {
  await show(own({ suggested: "reader.4821", suggested_from: "nothing", handle_taken: "bad.word" }));
  expect(screen.getByText("An admin took @bad.word away. You are @reader.4821 now.")).toBeTruthy();
});

it("says what somebody you know was called before", async () => {
  const mai = { id: "o_mai", handle: "mai", name: "Mai", server: "c.test", was: "maip", was_until: Date.now() + 40 * DAY };
  await show({ ...live, contacts: [mai], sent_to: [mai] });
  expect(screen.getAllByText(/^was @maip until \d+ \w+$/)).toHaveLength(2);
});

it("keeps the old field and words for a server before v0.3.8", async () => {
  await show(oldOwn("long"));
  expect(screen.getByLabelText(/^Your handle/)).toBeTruthy();
  expect([change(), screen.queryByText("Your @name")]).toEqual([null, null]);
});

it("leaves a name chosen in another tab as it is, and says what changing it would do", async () => {
  const { posts } = await show(own(), { "POST /api/v1/people": () => ({ body: live }) });
  fireEvent.click(change()!);
  fireEvent.click(screen.getByRole("button", { name: "Save name" }));
  const dialog = await screen.findByRole("dialog", { name: "Change your @name" });
  expect(screen.getByRole("alert").textContent).toBe("You are @long.dinh here now. You chose it in another tab or app.");
  expect(dialog.textContent).toContain("@long.dinh stays yours for 90 days.");
  expect(posts()).toEqual([{ handle: "mai.tran", handle_first: true }]);
});

it("takes no letters while a name is being saved: they would be lost", async () => {
  const { posts } = await show(live, { "POST /api/v1/people": () => new Promise(() => undefined) });
  fireEvent.click(change()!);
  fireEvent.change(field("New @name"), { target: { value: "first" } });
  expect(field("New @name").readOnly).toBe(false);
  fireEvent.click(screen.getByRole("button", { name: "Change name" }));
  await waitFor(() => expect(posts()).toEqual([{ handle: "first" }]));
  expect(field("New @name").readOnly).toBe(true);
});
