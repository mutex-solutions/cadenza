import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { mai } from "./fixtures.ts";
import { PeopleSection } from "./PeopleSection.tsx";

describe("PeopleSection", () => {
  it("changes who can send and unblocks someone", async () => {
    const people = { handle: "long", name: "Long", who_can_send: "approve", contacts: [], blocked: [mai] };
    const { services, f } = makeServices({
      "GET /api/v1/people": () => ({ body: people }),
      "POST /api/v1/people": () => ({ body: { ...people, who_can_send: "nobody" } }),
      "DELETE /api/v1/people/o_mai/block": () => ({ body: {} }),
    });
    renderWith(<PeopleSection />, services);
    fireEvent.change(await screen.findByLabelText(/Who can send to you/), { target: { value: "nobody" } });
    await waitFor(() => expect(f.of("POST", "/api/v1/people")[0]?.body).toEqual({ who_can_send: "nobody" }));
    expect(screen.getByText(/No one yet/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Unblock" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/people/o_mai/block")).toHaveLength(1));
  });
});
