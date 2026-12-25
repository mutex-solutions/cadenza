import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it } from "vitest";
import LibraryPage from "./LibraryPage.tsx";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";

it("holds the place of Filter and Group by until their menus have loaded", async () => {
  const { services } = makeServices({ "GET /api/v1/library": () => libPage([libItem("t1")]) });
  renderWith(<LibraryPage />, services);
  const buttons = () => ["Filter", /^Group by/].map((name) => screen.getByRole<HTMLButtonElement>("button", { name }));
  expect(buttons().map((b) => b.disabled)).toEqual([true, true]);
  expect(buttons()[1]?.textContent).toBe("Client");
  await waitFor(() => expect(buttons().map((b) => b.disabled)).toEqual([false, false]));
  fireEvent.click(buttons()[1]!);
  expect(screen.getByRole("menuitemradio", { name: /^Author/ })).toBeTruthy();
});
