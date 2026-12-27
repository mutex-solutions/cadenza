// A filled-in form this browser has no room for is not left without a word.
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { navigate } from "../../app/router.tsx";
import { fullStorage } from "../../app/test/helpers.tsx";
import { editPage, newPage, post, saves } from "./test/forms.tsx";

beforeEach(() => history.replaceState(null, "", "/templates/new/block/week-card"));
afterEach(() => vi.unstubAllGlobals());
const definition = { fields: [{ name: "day", type: "text", required: true }] };
const type = (el: Element, value: string) => fireEvent.change(el, { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const TITLE = "Your changes aren't saved";

it("asks before a new page's form goes, and lets the words be copied", async () => {
  const copied = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue();
  newPage("block", "week-card", definition, {}, "agent");
  const day = await screen.findByLabelText("Day", {}, { timeout: 3000 });
  const room = fullStorage();
  type(day, "Monday");
  type(screen.getByLabelText(/^Title/), "My week");
  const unload = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(unload);
  expect(unload.defaultPrevented).toBe(true);
  act(() => navigate("/settings"));
  await screen.findByRole("dialog", { name: TITLE });
  expect(location.pathname).toBe("/templates/new/block/week-card");
  press("Copy text");
  await screen.findByText("Copied");
  expect(copied).toHaveBeenCalledWith("My week\nDay: Monday");
  // Room again: it is kept, so it may go.
  room();
  press("Try again");
  await waitFor(() => expect(location.pathname).toBe("/settings"));
});

it("goes at once where the form is kept", async () => {
  newPage("block", "week-card", definition, {}, "agent");
  type(await screen.findByLabelText("Day", {}, { timeout: 3000 }), "Monday");
  act(() => navigate("/settings"));
  expect(location.pathname).toBe("/settings");
});

it("asks before Esc closes a part's form", async () => {
  editPage(post("plan", [{ name: "summary", label: "Summary", block: "text", value: { md: "One", html: "One" } }]), saves);
  fireEvent.click(await screen.findByRole("button", { name: "Edit Summary" }, { timeout: 3000 }));
  const words = await screen.findByRole("textbox", { name: "Summary" });
  fullStorage();
  type(words, "Mine");
  fireEvent.keyDown(words, { key: "Escape" });
  await screen.findByRole("dialog", { name: TITLE });
  expect(screen.getByDisplayValue("Mine")).toBeTruthy();
  press("Leave without them");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});
