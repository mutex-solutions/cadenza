import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { mai, sent } from "./fixtures.ts";
import { PersonDialog } from "./PersonDialog.tsx";

describe("PersonDialog (the person sheet)", () => {
  it("lists what you sent and takes one or all back with the shared endpoints", async () => {
    const page = {
      person: mai,
      sent: [sent({ id: "c1", title: "Plan" }), sent({ id: "c2", title: "Notes" })],
      received: [],
      always: false,
      blocked: false,
    };
    const { services, f } = makeServices({
      "GET /api/v1/people/o_mai": () => ({ body: page }),
      "DELETE /api/v1/copies/c1": () => ({ body: {} }),
      "DELETE /api/v1/people/o_mai/copies": () => ({ body: {} }),
    });
    const changed = vi.fn();
    renderWith(<PersonDialog person={mai} onClose={() => {}} onChanged={changed} />, services);
    expect(await screen.findByText("You sent Mai")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Take back Plan" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/copies/c1")).toHaveLength(1));
    await waitFor(() => expect(changed).toHaveBeenCalled());
    expect(services.toaster.getState()?.text).toBe("This copy was taken back.");
    fireEvent.click(screen.getByRole("button", { name: "Remove from all 2" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/people/o_mai/copies")).toHaveLength(1));
    await waitFor(() => expect(changed).toHaveBeenCalledTimes(2));
  });
});
