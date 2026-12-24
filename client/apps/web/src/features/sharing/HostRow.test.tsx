import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { HostRow } from "./HostRow.tsx";

describe("HostRow", () => {
  it("renames, switches and removes a host after asking", async () => {
    const { services, f } = makeServices({
      "POST /api/v1/share-hosts/h1": () => ({ body: host() }),
      "DELETE /api/v1/share-hosts/h1": () => ({ body: {} }),
    });
    const changed = vi.fn();
    renderWith(
      <HostRow host={host({ copies: [sent(), sent({ id: "sc2" }), sent({ id: "sc3" })] })} here="Home" onChanged={changed} />,
      services,
    );
    const name = screen.getByLabelText("Name of https://mutex.test");
    fireEvent.change(name, { target: { value: "Team" } });
    fireEvent.blur(name);
    await waitFor(() => expect(f.of("POST", "/api/v1/share-hosts/h1")[0]?.body).toEqual({ name: "Team" }));
    expect(screen.getByRole("switch", { name: "Home publishes copies to Mutex" })).toBeTruthy();
    expect(screen.queryByText(/This server/)).toBeNull();
    expect(await screen.findByText("Name saved")).toBeTruthy();
    fireEvent.change(name, { target: { value: "" } });
    fireEvent.blur(name);
    expect(screen.getByRole("alert").textContent).toBe("Enter a name. It is still called Mutex.");
    expect(f.of("POST", "/api/v1/share-hosts/h1")).toHaveLength(1);
    fireEvent.click(screen.getByRole("switch", { name: /^Agents may publish to / }));
    await waitFor(() => expect(f.of("POST", "/api/v1/share-hosts/h1")[1]?.body).toEqual({ agents_may_publish: false }));
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    let ask = screen.getByRole("dialog", { name: "Remove Mutex?" });
    expect(ask.textContent).toContain("Home stops publishing there. The 3 copies already on Mutex stay until you remove them there.");
    fireEvent.click(within(ask).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(f.of("DELETE", "/api/v1/share-hosts/h1")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    ask = screen.getByRole("dialog", { name: "Remove Mutex?" });
    fireEvent.click(within(ask).getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/share-hosts/h1")).toHaveLength(1));
    await waitFor(() => expect(changed).toHaveBeenCalled());
  });
  it("says a source disconnected this one, and leaves only Remove", () => {
    const { services } = makeServices({});
    renderWith(<HostRow host={host({ disconnected: true, copies: [sent()] })} here="Home" onChanged={vi.fn()} />, services);
    expect(screen.getByText("Mutex disconnected Home, so nothing goes there any more. Connect it again, or remove it here.")).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.getByRole("button", { name: "Remove" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Remove the copy of Plan" }));
    expect(screen.getByRole("dialog", { name: "Remove this copy?" }).textContent).toContain("so the page stays public");
  });
  it("names this source itself, with nothing to rename or remove", () => {
    const { services } = makeServices({});
    renderWith(
      <HostRow host={host({ name: "localhost:18801", url: "http://localhost:18801", here: true })} here="Home" onChanged={vi.fn()} />,
      services,
    );
    expect(screen.getByText("Public links can live on Home itself · 0 copies")).toBeTruthy();
    expect(screen.queryByText(/localhost/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Remove" })).toBeNull();
    expect(screen.queryByLabelText(/^Name of/)).toBeNull();
    expect(screen.getByRole("switch", { name: "Agents may publish to Home" })).toBeTruthy();
  });
});
