import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host } from "./fixtures.ts";
import { HostRow } from "./HostRow.tsx";

describe("HostRow", () => {
  it("renames, switches and removes a host", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/share-hosts/h1": () => ({ body: host() }),
      "DELETE /api/v1/share-hosts/h1": () => ({ body: {} }),
    });
    const changed = vi.fn();
    renderWith(<HostRow host={host()} onChanged={changed} />, services);
    const name = screen.getByLabelText("Name of https://mutex.test");
    fireEvent.change(name, { target: { value: "Team" } });
    fireEvent.blur(name);
    await waitFor(() => expect(f.of("POST", "/api/v1/share-hosts/h1")[0]?.body).toEqual({ name: "Team" }));
    fireEvent.click(screen.getByRole("switch", { name: /^Agents may publish to / }));
    await waitFor(() => expect(f.of("POST", "/api/v1/share-hosts/h1")[1]?.body).toEqual({ agents_may_publish: false }));
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/share-hosts/h1")).toHaveLength(1));
  });
});
