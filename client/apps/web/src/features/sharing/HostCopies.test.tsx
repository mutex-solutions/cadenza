import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { sent } from "./fixtures.ts";
import { HostCopies } from "./HostCopies.tsx";

describe("HostCopies", () => {
  it("shows an address that isn't a web address as text only", () => {
    renderWith(<HostCopies copies={[sent({ link: "tel:123" })]} name="Mutex" onChanged={vi.fn()} />, makeServices({}).services);
    expect(screen.getByText("tel:123").getAttribute("href")).toBeNull();
  });

  it("lists the copies on a source and removes one after asking", async () => {
    const { services, f } = makeServices({ "DELETE /api/v1/copies/sc1": () => ({ body: {} }) });
    const changed = vi.fn();
    const person = sent({ id: "sc2", title: "Notes", audience: "person", to: "@bao", state: "sent" });
    renderWith(<HostCopies copies={[sent(), person]} name="Mutex" onChanged={changed} />, services);
    fireEvent.click(screen.getByText("Copies on Mutex"));
    expect(screen.getByRole("link", { name: "https://mutex.test/p/x" }).getAttribute("href")).toBe("https://mutex.test/p/x");
    expect(screen.getByText("@bao via Mutex")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Unpublish: Plan" }));
    const ask = screen.getByRole("dialog", { name: "Unpublish this page?" });
    expect(ask.textContent).toContain("Unpublish “Plan” from Mutex? The link stops working.");
    expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(0);
    fireEvent.click(within(ask).getByRole("button", { name: "Unpublish" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(1));
    await waitFor(() => expect(changed).toHaveBeenCalled());
  });

  it("links only to a copy's page, and shows any other address as text", () => {
    const links = ["https://other.test/login", "cadenza://add-source?url=https://other.test", "javascript:x()"];
    const copies = links.map((link, i) => sent({ id: `sc${i}`, link }));
    renderWith(<HostCopies copies={copies} name="Mutex" onChanged={vi.fn()} />, makeServices({}).services);
    fireEvent.click(screen.getByText("Copies on Mutex"));
    for (const link of links) expect(screen.getByText(link)).toBeTruthy();
    expect(screen.queryAllByRole("link")).toEqual([]);
  });

  it("says that a copy was not confirmed", () => {
    const { services } = makeServices({});
    renderWith(<HostCopies copies={[sent({ link: "", state: "unconfirmed" })]} name="Mutex" onChanged={vi.fn()} />, services);
    fireEvent.click(screen.getByText("Copies on Mutex"));
    expect(screen.getByText("Published on Mutex · not confirmed")).toBeTruthy();
  });

  it("shows nothing for a source without copies", () => {
    renderWith(<HostCopies copies={[]} name="Mutex" onChanged={vi.fn()} />, makeServices({}).services);
    expect(screen.queryByText(/Copies on/)).toBeNull();
  });
});
