import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, press, renderWith } from "../../app/test/helpers.tsx";
import { LibraryMenu } from "./LibraryMenu.tsx";

describe("LibraryMenu → Theme", () => {
  it("opens the choices after a double click and picks none of them", async () => {
    const { services } = makeServices({ "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "owner" } }) });
    renderWith(<LibraryMenu />, services);
    press(screen.getByRole("button", { name: /more/i }));
    press(await screen.findByRole("menuitem", { name: /Theme/ }));
    const picked = () => screen.getAllByRole("menuitemradio", { checked: true }).map((el) => el.textContent);
    const before = picked();
    const other = screen.getAllByRole("menuitemradio", { checked: false })[0]!;
    press(other, 2);
    expect(picked()).toEqual(before);
    press(other);
    expect(picked()).not.toEqual(before);
  });

  it("goes back to the menu after a double click on Back and opens nothing in it", async () => {
    history.replaceState(null, "", "/");
    const { services } = makeServices({ "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "owner" } }) });
    renderWith(<LibraryMenu />, services);
    press(screen.getByRole("button", { name: /more/i }));
    press(await screen.findByRole("menuitem", { name: /Theme/ }));
    press(screen.getByRole("menuitem", { name: /Back/ }));
    press(screen.getByRole("menuitem", { name: /Pair a CLI/ }), 2);
    expect(location.pathname).toBe("/");
    expect(screen.getByRole("menuitem", { name: /Theme/ })).toBeTruthy();
  });
});
