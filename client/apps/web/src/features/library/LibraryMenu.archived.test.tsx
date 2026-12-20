import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { LibraryMenu } from "./LibraryMenu.tsx";

describe("LibraryMenu → Archived", () => {
  it("shows only what you archived", async () => {
    const { services } = makeServices({ "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "owner" } }) });
    renderWith(<LibraryMenu />, services);
    fireEvent.click(screen.getByRole("button", { name: /more/i }));
    fireEvent.click(await screen.findByRole("menuitem", { name: /Archived/ }));
    expect(services.library.getState().filters.also).toEqual(["archived"]);
  });
});
