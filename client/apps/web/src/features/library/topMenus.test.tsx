import { fireEvent, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import LibraryPage from "./LibraryPage.tsx";

// Nothing here may load the two menus before the page is drawn: the test is about that moment, so it is one test.
it("+ and ⋯ are one button each from the start, and a press before the menu has loaded opens it", async () => {
  const { services } = makeServices({ "GET /api/v1/library": () => ({ body: libPage([]) }) });
  renderWith(<LibraryPage />, services);
  const named = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name });
  const names = ["Add a canvas or files", "More"];
  const first = names.map(named);
  expect(first.map((b) => b.disabled)).toEqual([false, false]);

  fireEvent.click(first[0]!);
  expect(screen.queryByRole("menu")).toBeNull();
  const upload = await screen.findByRole("menuitem", { name: /New canvas/ });
  expect(document.activeElement).toBe(upload);
  fireEvent.keyDown(upload, { key: "Escape" });
  expect(document.activeElement).toBe(first[0]);

  fireEvent.click(first[1]!);
  expect(await screen.findByRole("menuitem", { name: /Settings/ })).toBeTruthy();
  names.forEach((name, i) => expect(named(name)).toBe(first[i]));
});
