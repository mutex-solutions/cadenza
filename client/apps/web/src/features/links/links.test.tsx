import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AddMenu } from "../artifact/AddMenu.tsx";
import { isPhoneBrowser, OpenInCadenza } from "./OpenInCadenza.tsx";
import OpenLinkPage, { resolveLink } from "./OpenLink.tsx";

const resolution = (state: string, kind = "artifact", host = "c.example.com") => ({
  body: { state, kind, host, id: "t_1", url: `https://${host}/a/t_1`, title: "Checkout" },
});

afterEach(() => history.replaceState(null, "", "/"));

describe("resolveLink", () => {
  it("never asks the server about text that isn't a link", async () => {
    const { services, f } = makeServices({});
    expect(await resolveLink(services.client, "hello")).toEqual({ message: "That isn't a Cadenza link" });
    expect(f.of("GET", "/api/v1/links/resolve")).toHaveLength(0);
  });
  it("sends the canonical address and opens your own artifact here", async () => {
    const { services, f } = makeServices({ "GET /api/v1/links/resolve": () => resolution("open") });
    expect(await resolveLink(services.client, "c.example.com/t/t_1")).toEqual({ path: "/a/t_1" });
    expect(new URL(f.calls[0]!.url, "http://x").searchParams.get("url")).toBe("https://c.example.com/a/t_1");
  });
  it("sends public copies to their page", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("read_only", "public") });
    expect(await resolveLink(services.client, "c.example.com/p/t_1")).toEqual({ href: "https://c.example.com/a/t_1", title: "Checkout" });
  });
});

describe("Open a link", () => {
  it("offers Accept for a /s link sent to you that waits for your OK", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/links/resolve": () => ({
        body: { state: "pending", kind: "share", host: "c.example.com", id: "x", url: "u", share_id: "sh_1", title: "Plan" },
      }),
      "POST /api/v1/shared/sh_1/decide": () => ({ body: {} }),
    });
    renderWith(<OpenLinkPage initial="https://c.example.com/s/abcdefgh" />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    fireEvent.click(await screen.findByRole("button", { name: "Accept" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/shared/sh_1/decide")[0]?.body).toEqual({ decision: "once" }));
  });
  it("opens a pasted link to one of yours", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("open") });
    renderWith(<OpenLinkPage />, services);
    fireEvent.change(screen.getByLabelText("A Cadenza link someone sent you"), { target: { value: "https://c.example.com/a/t_1" } });
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    await waitFor(() => expect(location.pathname).toBe("/a/t_1"));
  });
  it("explains what it can't open, in plain words", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("other_host", "artifact", "other.io") });
    renderWith(<OpenLinkPage initial="https://other.io/a/t_1" />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect((await screen.findByRole("alert")).textContent).toBe("other.io isn't one of your sources. Add it in Settings → Sources");
  });
  it("goes to a copy's page on its server", async () => {
    const go = vi.fn();
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("read_only", "public") });
    renderWith(<OpenLinkPage initial="c.example.com/p/t_1" go={go} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("https://c.example.com/a/t_1"));
  });
  it("keeps a public link it opens in Recently viewed, with its title", async () => {
    const go = vi.fn();
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("read_only", "public") });
    renderWith(<OpenLinkPage initial="c.example.com/p/t_1" go={go} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    await waitFor(() => expect(go).toHaveBeenCalled());
    expect(services.recent.getState().entries[0]).toMatchObject({ url: "https://c.example.com/p/t_1", kind: "public", title: "Checkout" });
  });
});

describe("Open in Cadenza", () => {
  const iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1";
  const mac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 Safari/605.1.15";
  it("shows only on phone browsers", () => {
    expect(isPhoneBrowser(iphone)).toBe(true);
    expect(isPhoneBrowser("Mozilla/5.0 (Linux; Android 15) Chrome/140")).toBe(true);
    expect(isPhoneBrowser(mac)).toBe(false);
    const { container } = render(<OpenInCadenza path="/a/t_1" ua={mac} />);
    expect(container.textContent).toBe("");
  });
  it("hands the page's address to the app", () => {
    render(<OpenInCadenza path="/a/t_1" ua={iphone} origin="https://c.example.com" />);
    expect(screen.getByRole("link", { name: "Open in Cadenza" }).getAttribute("href")).toBe(
      "cadenza://open?url=https%3A%2F%2Fc.example.com%2Fa%2Ft_1",
    );
  });
});

describe("the + menu", () => {
  it("offers Open a link", async () => {
    const { services } = makeServices({});
    renderWith(<AddMenu />, services);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: /Open a link/ }));
    expect(location.pathname).toBe("/open");
  });
});
