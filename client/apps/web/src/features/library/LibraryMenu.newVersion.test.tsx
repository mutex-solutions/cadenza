import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { LibraryMenu } from "./LibraryMenu.tsx";

const menu = (role: string) => {
  const { services, f } = makeServices({
    "GET /api/v1/me": () => ({ body: { owner_id: "o", role } }),
    "GET /api/v1/admin/update-check": () => ({ body: { state: "on", new_version: "0.4.1" } }),
  });
  renderWith(<LibraryMenu />, services);
  fireEvent.click(screen.getByRole("button", { name: /more/i }));
  return f;
};

describe("LibraryMenu → Admin", () => {
  it("tells the owner about a newer version", async () => {
    menu("owner");
    expect(await screen.findByText("Version 0.4.1 is out")).toBeTruthy();
  });

  it("asks and tells members nothing", async () => {
    const f = menu("member");
    await screen.findByRole("menuitem", { name: /Archived/ });
    expect(screen.queryByText(/is out/)).toBeNull();
    expect(f.of("GET", "/api/v1/admin/update-check")).toHaveLength(0);
  });
});
