// What somebody filled in outlives Back, a reload and a click beside the dialog, until it is saved or thrown away.
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import { lostHere } from "../../app/useAskSignOut.tsx";
import { forgetWords, HOME } from "../../app/unsentWords.ts";
import { keptForm } from "./keptForm.ts";
import { editPage, entry, newPage, post, saves, threadOf } from "./test/forms.tsx";

beforeEach(() => {
  localStorage.clear();
  history.replaceState(null, "", "/");
});
const definition = { fields: [{ name: "day", type: "text", required: true }] };
const open = () => newPage("block", "week-card", definition, {}, "agent");
const day = () => screen.findByLabelText<HTMLInputElement>("Day", {}, { timeout: 3000 });
const type = (el: Element, value: string) => fireEvent.change(el, { target: { value } });

it("keeps a new page's form through Back and a reload", async () => {
  const first = open();
  type(await day(), "Monday");
  type(screen.getByLabelText(/^Title/), "My week");
  first.unmount();
  const second = open();
  expect((await day()).value).toBe("Monday");
  expect(screen.getByLabelText<HTMLInputElement>(/^Title/).value).toBe("My week");
  expect(screen.getByText(/What you filled in before is still here/)).toBeTruthy();
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(second.f.of("POST", "/api/v1/artifacts/pages")).toHaveLength(1));
  second.unmount();
  open();
  expect((await day()).value).toBe("");
});
const PAGES = "/api/v1/artifacts/pages";
const ids = (...forms: ReturnType<typeof open>[]) =>
  forms.flatMap(({ f }) => f.of("POST", PAGES).map((c) => (c.body as { retry_id: string }).retry_id));
const lost = { [`POST ${PAGES}`]: () => Promise.reject(new TypeError("Failed to fetch")) };
it("asks for the same page again after a lost answer and a reload, until the words change", async () => {
  const first = newPage("block", "week-card", definition, lost, "agent");
  type(await day(), "Monday");
  type(screen.getByLabelText(/^Title/), "My week");
  fireEvent.click(screen.getByText("Create"));
  await screen.findByRole("alert");
  first.unmount();
  const second = newPage("block", "week-card", definition, lost, "agent");
  await day();
  fireEvent.click(screen.getByText("Create"));
  await screen.findByRole("alert");
  expect(ids(second)).toEqual(ids(first));
  type(await day(), "Tuesday");
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(new Set(ids(first, second)).size).toBe(2));
});
/** A form whose Create waits for its answer. */
async function slow() {
  let answer = () => {};
  const made = new Promise<{ body: object }>((r) => (answer = () => r({ body: { artifact_id: "t_new" } })));
  const form = newPage("block", "week-card", definition, { [`POST ${PAGES}`]: () => made }, "agent");
  type(await day(), "Monday");
  type(screen.getByLabelText(/^Title/), "My week");
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(form.f.of("POST", PAGES)).toHaveLength(1));
  return { ...form, answer };
}
it("stays where you are when the page is made after you left, and offers to open it", async () => {
  history.replaceState(null, "", "/new");
  const { answer, unmount, services } = await slow();
  unmount();
  await act(async () => answer());
  await waitFor(() => expect(lostHere("Signing out")).toBe(""));
  expect(location.pathname).toBe("/new");
  expect(services.toaster.getState()?.text).toBe("Saved “My week”");
  services.toaster.getState()?.open?.();
  expect(location.pathname).toBe("/a/t_new");
});
it("leaves the words of another tab with the same template", async () => {
  const first = open();
  type(await day(), "Monday");
  type(screen.getByLabelText(/^Title/), "My week");
  // The other tab writes in its form after this one.
  keptForm(HOME, "page/block/week-card").keep({ values: { day: "Friday" }, title: "Theirs" });
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() => expect(location.pathname).toBe("/a/t_new"));
  first.unmount();
  open();
  expect((await day()).value).toBe("Friday");
});
it("gives words kept by an earlier version an id of their own", async () => {
  keptForm(HOME, "page/block/week-card").keep({ values: { day: "Monday" }, title: "My week" });
  const forms = [];
  for (let i = 0; i < 2; i++) {
    const form = newPage("block", "week-card", definition, lost, "agent");
    await day();
    fireEvent.click(screen.getByText("Create"));
    await screen.findByRole("alert");
    form.unmount();
    forms.push(form);
  }
  expect(new Set(ids(...forms)).size).toBe(1);
});
it("starts empty again when asked, and after Cancel", async () => {
  const first = open();
  type(await day(), "Monday");
  first.unmount();
  const second = open();
  await day();
  fireEvent.click(screen.getByText("Start empty"));
  expect((await day()).value).toBe("");
  type(await day(), "Friday");
  fireEvent.click(screen.getByText("Cancel"));
  second.unmount();
  open();
  expect((await day()).value).toBe("");
});
it("keeps a part's form through Esc and a click beside it", async () => {
  const file = { sha256: "a", size: 1, type: "text/html", name: "a", block: { name: "week-card", version: 1, data: { day: "Monday" } } };
  const page = post("report", [{ name: "week", label: "Week", block: "webpage", value: { file } }]);
  const card = { entry: entry("block", "week-card", "agent"), definition, versions: [] };
  editPage(page, { ...saves, "GET /api/v1/catalog/block/week-card": () => ({ body: card }) });
  const edit = async () => fireEvent.click(await screen.findByRole("button", { name: "Edit Week" }, { timeout: 3000 }));
  await edit();
  type(await day(), "Tuesday");
  fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
  expect(screen.queryByRole("dialog")).toBeNull();
  fireEvent.click(screen.getByText("Edit"));
  await edit();
  expect((await day()).value).toBe("Tuesday");
  const scrim = document.querySelector(".dlg-scrim")!;
  fireEvent.pointerDown(scrim);
  fireEvent.click(scrim);
  fireEvent.click(screen.getByText("Edit"));
  await edit();
  expect((await day()).value).toBe("Tuesday");
  fireEvent.click(screen.getByText("Save version"));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(lostHere("Signing out")).toBe("");
});
it("is named before a sign-out and goes with it", async () => {
  const first = open();
  type(await day(), "Monday");
  expect(lostHere("Signing out")).toBe("Not sent yet: 1 filled-in form. Signing out deletes it from this browser.");
  act(() => forgetWords());
  // A tab that is still open leaves nothing for the next person.
  type(await day(), "Monday again");
  expect(lostHere("Signing out")).toBe("");
  first.unmount();
  open();
  expect((await day()).value).toBe("");
});
it("opens a kept form whose field changed its kind since", async () => {
  const first = open();
  type(await day(), "Monday");
  first.unmount();
  newPage("block", "week-card", { fields: [{ name: "day", type: "list", fields: [{ name: "a", type: "text" }] }] }, {}, "agent");
  expect(await screen.findByText("Nothing yet", {}, { timeout: 3000 })).toBeTruthy();
});
it("asks which one to go on with when the part changed since the form was kept", async () => {
  const pageWith = (text: string, seq: number) =>
    post("plan", [{ name: "summary", label: "Summary", block: "text", value: { md: text, html: text } }], seq);
  const edit = async () => fireEvent.click(await screen.findByRole("button", { name: "Edit Summary" }, { timeout: 3000 }));
  const words = () => screen.findByRole<HTMLTextAreaElement>("textbox", { name: "Summary" });
  const first = editPage(pageWith("One", 1), saves);
  await edit();
  type(await words(), "Mine");
  first.unmount();
  const { f } = editPage(pageWith("Two", 2), { ...saves, ...threadOf(pageWith("One", 1), pageWith("Two", 2)) });
  await edit();
  expect((await words()).value).toBe("Mine");
  fireEvent.click(await screen.findByText("Keep mine as version 3"));
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/page")[0]?.body).toEqual({ base_version: 2, data: { summary: "Mine" } }));
});
