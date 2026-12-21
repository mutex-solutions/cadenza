import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { mai } from "./fixtures.ts";
import { PeopleSection } from "./PeopleSection.tsx";

describe("PeopleSection", () => {
  it("explains an invalid handle and confirms a save with Enter", async () => {
    const people = { handle: "long", who_can_send: "approve", contacts: [], blocked: [] };
    const { services, f } = makeServices({
      "GET /api/v1/people": () => ({ body: people }),
      "POST /api/v1/people": () => ({ body: { ...people, handle: "new.name" } }),
    });
    renderWith(<PeopleSection />, services);
    const input = await screen.findByLabelText(/Your handle/);
    input.focus();
    fireEvent.change(input, { target: { value: "Bad Handle!" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(screen.getByRole("alert").textContent).toMatch(/lowercase/);
    expect(f.of("POST", "/api/v1/people")).toHaveLength(0);
    input.focus();
    fireEvent.change(input, { target: { value: "new.name" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(await screen.findByText("Handle saved")).toBeTruthy();
    expect(f.of("POST", "/api/v1/people")).toHaveLength(1);
  });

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
