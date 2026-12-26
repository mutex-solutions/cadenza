import { StrictMode } from "react";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { own } from "@cadenza/app-state/test/names";
import { notFree } from "../names/fixtures.ts";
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
  it("keeps the version and page a link names", async () => {
    const { services, f } = makeServices({ "GET /api/v1/links/resolve": () => resolution("open") });
    expect(await resolveLink(services, "c.example.com/a/t_1?x=1&post=p_1&page=plan&part=steps")).toEqual({
      path: "/a/t_1?post=p_1&page=plan&part=steps",
    });
    expect(new URL(f.calls[0]!.url, "http://x").searchParams.get("url")).toBe("https://c.example.com/a/t_1");
    const copy = makeServices({
      "GET /api/v1/links/resolve": () => ({ body: { ...resolution("read_only", "public").body, url: "https://c.example.com/p/t_1" } }),
    });
    expect(await resolveLink(copy.services, "c.example.com/p/t_1#plan/steps")).toEqual({
      href: "https://c.example.com/p/t_1#plan/steps",
      title: "Checkout",
    });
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
  it("says how the others will see you before such an Accept, which goes under that name; Decline makes nothing live", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/links/resolve": () => ({
        body: { state: "pending", kind: "share", host: "c.example.com", id: "x", url: "u", share_id: "sh_1", title: "Plan" },
      }),
      "GET /api/v1/people": () => ({ body: own() }),
      "POST /api/v1/shared/sh_1/decide": ({ body }) =>
        (body as { as?: string }).as === "mai.tran" ? notFree("mai.tran", "mai.47") : { body: {} },
    });
    renderWith(<OpenLinkPage initial="https://c.example.com/s/abcdefgh" />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    await screen.findByText("@mai.tran");
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    fireEvent.click(await screen.findByRole("button", { name: "@mai.47" }));
    expect(screen.queryByText(/^Accepted/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    await screen.findByText(/^Accepted/);
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    fireEvent.click(await screen.findByRole("button", { name: "Decline" }));
    await screen.findByText("Declined.");
    expect(f.of("POST", "/api/v1/shared/sh_1/decide").map((c) => c.body)).toEqual([
      { decision: "once", as: "mai.tran" },
      { decision: "once", as: "mai.47" },
      { decision: "decline" },
    ]);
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

describe("a link that is no longer the one asked about", () => {
  const share = (title: string) => ({
    body: { state: "pending", kind: "share", host: "c.example.com", id: "x", url: "u", share_id: "sh_1", title },
  });
  const type = (value: string) => fireEvent.change(screen.getByLabelText("Link"), { target: { value } });
  const open = () => fireEvent.click(screen.getByRole("button", { name: "Open" }));
  /** A server that answers each link when told to. */
  function slow() {
    const answers: ((r: object) => void)[] = [];
    const made = makeServices({ "GET /api/v1/links/resolve": () => new Promise((done) => answers.push((r) => done(r))) });
    return { ...made, answer: (i: number, r: object) => act(async () => answers[i]?.(r)), asked: () => answers.length };
  }

  it("takes Accept and Decline away as soon as the link is edited", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => share("Plan") });
    renderWith(<OpenLinkPage initial="https://c.example.com/s/abcdefgh" />, services);
    open();
    expect(await screen.findByRole("button", { name: "Accept" })).toBeTruthy();
    type("https://work.example/s/other");
    expect(screen.queryByRole("button", { name: "Accept" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Decline" })).toBeNull();
  });

  it("keeps only the answer about the newest link, and Open works while one is on its way", async () => {
    const { services, answer, asked } = slow();
    renderWith(<OpenLinkPage initial="https://c.example.com/a/t_1" />, services);
    open();
    await waitFor(() => expect(asked()).toBe(1));
    type("https://c.example.com/s/abcdefgh");
    open();
    await waitFor(() => expect(asked()).toBe(2));
    await answer(0, resolution("open"));
    expect(location.pathname).toBe("/");
    await answer(1, share("Newest"));
    expect(await screen.findByText("“Newest”")).toBeTruthy();
  });

  it("goes nowhere and keeps the search once it is closed", async () => {
    const { services, answer, asked } = slow();
    const q = "https://c.example.com/a/t_1";
    services.library.setFilters((f) => ({ ...f, q }));
    renderWith(<SearchAddress q={q} />, services);
    fireEvent.click(screen.getByRole("button", { name: "Open this link" }));
    await waitFor(() => expect(asked()).toBe(1));
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await answer(0, resolution("open"));
    expect(location.pathname).toBe("/");
    expect(services.library.getState().filters.q).toBe(q);
    services.library.stop();
  });

  it("still opens at once under React's strict mode, which mounts twice", async () => {
    const { services } = makeServices({ "GET /api/v1/links/resolve": () => resolution("open") });
    renderWith(
      <StrictMode>
        <OpenLinkPage initial="https://c.example.com/a/t_1" start />
      </StrictMode>,
      services,
    );
    await waitFor(() => expect(location.pathname).toBe("/a/t_1"));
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
  it("hands over the page on screen when it is pressed", () => {
    let page = "";
    render(<OpenInCadenza path="/a/t_1" ua={iphone} origin="https://c.example.com" place={() => page} />);
    page = "?post=p_1&page=plan";
    const link = screen.getByRole("link", { name: "Open in Cadenza" });
    fireEvent.click(link);
    expect(new URL(link.getAttribute("href")!).searchParams.get("url")).toBe("https://c.example.com/a/t_1?post=p_1&page=plan");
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

it("opens a pasted original at its acceptance page", async () => {
  const { services } = makeServices({});
  const href = "https://c.example.com/l/abc123_xyz";
  expect(await resolveLink(services, href)).toEqual({ href });
  const go = vi.fn();
  renderWith(<OpenLinkPage initial={href} go={go} />, services);
  fireEvent.click(screen.getByRole("button", { name: "Open" }));
  await waitFor(() => expect(go).toHaveBeenCalledWith(href));
  expect(services.recent.getState().entries).toEqual([]);
});
