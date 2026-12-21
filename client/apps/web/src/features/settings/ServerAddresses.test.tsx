// Discovery and the QR code share the same Local-mode address list.
import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ServerAddresses } from "./ServerAddresses.tsx";

const lan = { kind: "lan", url: "http://192.168.1.20:23010" };
const mdns = { kind: "mdns", url: "http://vm2.local:23010" };
const local = { kind: "this_computer", url: "http://localhost:23010" };

function show(body: object) {
  const { services } = makeServices({ "GET /api/v1/version": () => ({ body }) });
  renderWith(<ServerAddresses />, services);
}

describe("Server addresses", () => {
  it("shows the subnet requirement and switches the QR code to the mDNS name", async () => {
    show({ addresses: [lan, mdns, local], discovery: { on: true } });
    expect(await screen.findByText("LAN discovery is on.")).toBeTruthy();
    expect(screen.getByText(/Phones on the same Wi-Fi \(same subnet\) can find this server/)).toBeTruthy();
    expect(screen.queryByText(local.url)).toBeNull();
    const qr = screen.getByRole("img");
    expect(qr.getAttribute("src")).toContain(encodeURIComponent(lan.url));
    const byName = screen.getByRole("button", { name: /vm2\.local.*mDNS/ });
    fireEvent.click(byName);
    expect(byName.getAttribute("aria-pressed")).toBe("true");
    expect(qr.getAttribute("src")).toContain(encodeURIComponent(mdns.url));
    expect(qr.getAttribute("alt")).toContain(mdns.url);
  });

  it("explains loopback-only even without an address a phone can use", async () => {
    show({ addresses: [local], discovery: { on: false, reason: "Only this computer can reach the server." } });
    expect(await screen.findByText("LAN discovery is off.")).toBeTruthy();
    expect(screen.getByText(/Only this computer/)).toBeTruthy();
    expect(screen.queryByRole("img")).toBeNull();
  });

  it("still offers the LAN QR code with discovery disabled", async () => {
    show({ addresses: [lan], discovery: { on: false, reason: "CADENZA_DISCOVERY is set to off." } });
    expect(await screen.findByText(/CADENZA_DISCOVERY/)).toBeTruthy();
    expect(screen.getByRole("img").getAttribute("alt")).toContain(lan.url);
  });

  it("does not guess the discovery status of older servers", async () => {
    show({ addresses: [lan] });
    expect(await screen.findByText(lan.url)).toBeTruthy();
    expect(screen.queryByText(/LAN discovery/)).toBeNull();
  });
});
