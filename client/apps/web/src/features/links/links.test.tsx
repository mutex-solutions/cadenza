import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { ServicesProvider } from "../../app/services.tsx";
import { AddMenu } from "../artifact/AddMenu.tsx";
import { isPhoneBrowser, OpenInCadenza } from "./OpenInCadenza.tsx";
import OpenLinkPage from "./OpenLink.tsx";
import { resolveLink } from "./resolveLink.ts";
import SearchAddress from "./SearchAddress.tsx";

const resolution = (state: string, kind = "artifact", host = "c.example.com") => ({
  body: { state, kind, host, id: "t_1", url: `https://${host}/a/t_1`, title: "Checkout" },
});

afterEach(() => {
  localStorage.clear();
  history.replaceState(null, "", "/");
});

/** This server with one more source, Work, signed in unless told otherwise. */
function withWork(routes: Routes, signedIn = true) {
  localStorage.setItem("cadenza.sources", JSON.stringify([{ id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 }]));
  if (signedIn) localStorage.setItem("cadenza.source-token.work.example", "ref1");
  const made = makeServices({
    "POST /api/v1/auth/app/token": () => ({ body: { access_token: "acc", refresh_token: "ref2", expires: 9e12 } }),
    ...routes,
  });
  act(() => {
    made.services.sources.setEnabled(true, "local");
    made.services.sources.start();
  });
  return made;
}

describe("resolveLink", () => {
  it("never asks the server about text that isn't a link", async () => {
    const { services, f } = makeServices({});
    expect(await resolveLink(services, "hello")).toEqual({ message: "That isn't a Cadenza link" });
    expect(f.of("GET", "/api/v1/links/resolve")).toHaveLength(0);
  });
  it("sends the canonical address and opens your own artifact here", async () => {
    const { services, f } = makeServices({ "GET /api/v1/links/resolve": () => resolution("open") });
    expect(await resolveLink(services, "c.example.com/t/t_1")).toEqual({ path: "/a/t_1" });
    expect(new URL(f.calls[0]!.url, "http://x").searchParams.get("url")).toBe("https://c.example.com/a/t_1");
  });
  it("sends public copies to their page", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("read_only", "public") });
    expect(await resolveLink(services, "c.example.com/p/t_1")).toEqual({ href: "https://c.example.com/a/t_1", title: "Checkout" });
  });
  it("asks the source a link is on, and opens its artifact on that source", async () => {
    const { services, f } = withWork({ "GET /api/v1/links/resolve": () => resolution("open", "artifact", "work.example") });
    expect(await resolveLink(services, "work.example/a/t_1")).toEqual({ path: "/sources/work.example/a/t_1" });
    expect(f.calls.filter((c) => c.url.includes("/links/resolve")).map((c) => new URL(c.url, "http://home").host)).toEqual([
      "work.example",
    ]);
    services.sources.stop();
  });
  it("leaves a signed-out source's link to the screen that asks to sign in", async () => {
    const { services, f } = withWork({}, false);
    expect(await resolveLink(services, "work.example/a/t_1")).toEqual({ path: "/sources/work.example/a/t_1" });
    expect(await resolveLink(services, "work.example/s/flow")).toEqual({ href: "https://work.example/s/flow" });
    expect(f.calls.filter((c) => c.url.includes("/links/resolve"))).toHaveLength(0);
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
    fireEvent.change(screen.getByLabelText("Link"), { target: { value: "https://c.example.com/a/t_1" } });
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    await waitFor(() => expect(location.pathname).toBe("/a/t_1"));
  });
  it("explains what it can't open, in plain words", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("other_host", "artifact", "other.io") });
    renderWith(<OpenLinkPage initial="https://other.io/a/t_1" />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect((await screen.findByRole("alert")).textContent).toBe("other.io isn't one of your sources. Add it in Settings → Sources");
  });
  it("offers to add the link's server, with its address filled in", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("other_host", "artifact", "other.io") });
    act(() => services.sources.setEnabled(true, "local"));
    renderWith(<OpenLinkPage initial="https://other.io/a/t_1" />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect((await screen.findByRole("alert")).textContent).toBe("other.io isn't one of your sources.");
    fireEvent.click(screen.getByRole("button", { name: "Add it as a source" }));
    expect(services.sources.getState()).toMatchObject({ adding: true, addingUrl: "https://other.io" });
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
  it("opens Open a link over the page, and closes it once the link opened", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("open") });
    renderWith(<AddMenu />, services);
    fireEvent.click(screen.getByRole("button", { name: "Add a canvas or files" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: /Open a link/ }));
    const dialog = await screen.findByRole("dialog", { name: "Open a link" });
    expect(location.pathname).toBe("/");
    const link = within(dialog).getByRole("textbox", { name: "Link" });
    expect(document.activeElement).toBe(link);
    fireEvent.change(link, { target: { value: "https://c.example.com/a/t_1" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Open" }));
    await waitFor(() => expect(location.pathname).toBe("/a/t_1"));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("an address in the library search", () => {
  it("opens a pasted link at once and clears the search", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("open") });
    services.library.setFilters((f) => ({ ...f, q: "https://c.example.com/a/t_1" }));
    renderWith(<SearchAddress q="https://c.example.com/a/t_1" />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open this link" }));
    await waitFor(() => expect(location.pathname).toBe("/a/t_1"));
    expect(services.library.getState().filters.q).toBe("");
    services.library.stop();
  });
  it("offers to add a server that isn't a source yet, and nothing for one that is", () => {
    const { services } = withWork({}, false);
    const { rerender } = renderWith(<SearchAddress q="other.io" />, services);
    fireEvent.click(screen.getByRole("button", { name: "Add other.io as a source" }));
    expect(services.sources.getState()).toMatchObject({ adding: true, addingUrl: "other.io" });
    for (const q of ["work.example", "notes.md", location.host]) {
      rerender(
        <ServicesProvider value={services}>
          <SearchAddress q={q} />
        </ServicesProvider>,
      );
      expect(screen.queryByRole("button")).toBeNull();
    }
  });
  it("only opens links where this server adds no other sources", () => {
    const { services } = makeServices({});
    renderWith(<SearchAddress q="other.io/p/retro" />, services);
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Open this link"]);
  });
});
