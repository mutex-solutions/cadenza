import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { shareDestPref } from "../../app/prefs.ts";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { ShareDialog } from "./ShareDialog.tsx";

const hosted = host({ id: "h1", name: "This server", url: "https://cadenza.mutex.solutions" });

function open(routes: Routes, props: { version?: number; latest?: number; note?: string } = {}) {
  const made = makeServices({
    "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }),
    "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: [] } }),
    "GET /api/v1/version": () => ({ body: { version: "1", api: "1", mode: "local", web_sources: true } }),
    ...routes,
  });
  renderWith(<ShareDialog id="t_1" title="Plan" link="http://c.test/a/t_1" {...props} onClose={() => {}} />, made.services);
  return made;
}

describe("ShareDialog", () => {
  it("asks where the link should live, with the private link first and Cadenza Hosted to connect", async () => {
    open({});
    expect(await screen.findByRole("heading", { name: "Links" })).toBeTruthy();
    expect(screen.getByText("Link on Home")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Link on Home" }) as HTMLInputElement).value).toBe("http://c.test/a/t_1");
    expect(await screen.findByRole("button", { name: "Publish: Connect Cadenza Hosted" })).toBeTruthy();
    expect(screen.getByText("cadenza.mutex.solutions")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Connect another source" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Send a copy" })).toBeTruthy();
    expect(screen.queryByText(/This server/)).toBeNull();
    expect(screen.queryByText(/^Version \d/)).toBeNull();
  });

  it("says that every page is shared when the version has pages", async () => {
    open({}, { note: "All 9 pages are shared, including collapsed parts." });
    expect(await screen.findByText("All 9 pages are shared, including collapsed parts.")).toBeTruthy();
  });

  it("doesn't say which version when there is only one", async () => {
    open({}, { version: 1, latest: 1 });
    expect(await screen.findByText("Link on Home")).toBeTruthy();
    expect(screen.queryByText(/^Version \d/)).toBeNull();
  });

  it("never offers Cadenza Hosted when the operator turned it off", async () => {
    open({ "GET /api/v1/version": () => ({ body: { version: "1", api: "1", mode: "local", hosted_off: true, web_sources: true } }) });
    expect(await screen.findByRole("button", { name: "Publish: Connect a source" })).toBeTruthy();
    expect(screen.queryByText(/Cadenza Hosted/)).toBeNull();
  });

  it("names the connected place and creates the public link there", async () => {
    let copies = [] as ReturnType<typeof sent>[];
    const { f } = open(
      {
        "GET /api/v1/share-hosts": () => ({ body: { hosts: [hosted] } }),
        "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies } }),
        "POST /api/v1/artifacts/t_1/copies": () => {
          copies = [sent({ host: "This server", link: "https://cadenza.mutex.solutions/p/x", version: 2 })];
          return { body: copies[0] };
        },
      },
      { version: 2, latest: 2 },
    );
    expect(await screen.findByText("Version 2 of 2")).toBeTruthy();
    expect(await screen.findByText("Publish on Cadenza Hosted")).toBeTruthy();
    expect(
      screen.getByText(
        "A public page goes on Cadenza Hosted (cadenza.mutex.solutions). Anyone with the link can view it without signing in.",
      ),
    ).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Publish on Cadenza Hosted" }));
    expect(
      await screen.findByText(
        /^A public page is on Cadenza Hosted \(cadenza\.mutex\.solutions\)\. Anyone with the link can view it without signing in/,
      ),
    ).toBeTruthy();
    expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toEqual({ host_id: "h1", sync: false, version: 2 });
    expect((screen.getByRole("textbox", { name: "Published on Cadenza Hosted" }) as HTMLInputElement).value).toBe(
      "https://cadenza.mutex.solutions/p/x",
    );
    // One card for the link: no second Create, one Keep up to date.
    expect(screen.queryByRole("button", { name: /^Publish on/ })).toBeNull();
    expect(screen.getAllByRole("switch")).toHaveLength(1);
    expect(screen.getAllByText("Keep up to date")).toHaveLength(1);
    expect(screen.queryByText(/This server/)).toBeNull();
  });

  it("shows a link that is behind with Update to version and Unpublish side by side", async () => {
    open({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [hosted] } }),
      "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: [sent({ version: 1, behind: 2 })] } }),
    });
    expect(await screen.findByText("version 1 · 2 versions behind")).toBeTruthy();
    const acts = screen.getByRole("button", { name: "Update to version 3" }).parentElement as HTMLElement;
    expect(within(acts).getByRole("button", { name: "Unpublish" })).toBeTruthy();
  });

  it("lets a link its source never confirmed be shared again, as its card says", async () => {
    const { f } = open({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [hosted] } }),
      "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: [sent({ link: "", state: "unconfirmed" })] } }),
      "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }),
    });
    expect(await screen.findByText(/Try again to finish it, or unpublish it\./)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /try again|publish on/i }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")).toHaveLength(1));
  });

  it("refreshes an open Share window when a copy is removed elsewhere", async () => {
    const source = host();
    let copy = sent();
    const { services, f } = makeServices({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [source] } }),
      "GET /api/v1/artifacts/t_1/copies": () => ({ body: { copies: [copy] } }),
      "GET /api/v1/version": () => ({ body: { mode: "local" } }),
    });
    const changes = vi.spyOn(services.sync, "onChange");
    renderWith(<ShareDialog id="t_1" title="Plan" link="http://c.test/a/t_1" onClose={() => {}} />, services);
    expect(await screen.findByRole("textbox", { name: "Published on Mutex" })).toBeTruthy();
    copy = { ...copy, state: "removed" };
    await act(async () => changes.mock.calls[0]?.[0]({ seq: 1, at: 1, kind: "copy.changed", thread: "t_1" }));
    expect(f.of("GET", "/api/v1/artifacts/t_1/copies")).toHaveLength(2);
    expect(await screen.findByRole("button", { name: "Publish on Mutex" })).toBeTruthy();
    expect(screen.queryByRole("textbox", { name: "Published on Mutex" })).toBeNull();
  });

  it("on a Public source, makes the link on the source itself", async () => {
    const { f } = open({
      "GET /api/v1/version": () => ({ body: { version: "1", api: "1", mode: "public", web_sources: true } }),
      "POST /api/v1/share-hosts/here": () => ({ body: host({ id: "h_here", url: location.origin }) }),
      "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Publish on Home" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toMatchObject({ host_id: "h_here" }));
  });

  it("connects Cadenza Hosted from the dialog, then offers the link there", async () => {
    const pending = { id: "cs_1", code: "KQ7-4XM", confirm_url: "https://hosted.test/connect?code=KQ7-4XM", expires: 0, status: "pending" };
    let hosts = [] as ReturnType<typeof host>[];
    const { f } = open({
      "GET /api/v1/share-hosts": () => ({ body: { hosts } }),
      "POST /api/v1/connections": () => ({ body: pending }),
      "GET /api/v1/connections/cs_1": () => {
        hosts = [hosted];
        return { body: { ...pending, status: "connected", host_id: "h1" } };
      },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Publish: Connect Cadenza Hosted" }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    expect(f.of("POST", "/api/v1/connections")[0]?.body).toEqual({ url: "https://cadenza.mutex.solutions" });
    expect(await screen.findByRole("button", { name: "Publish on Cadenza Hosted" }, { timeout: 5000 })).toBeTruthy();
  });

  it("starts on the first place a public link can be made, and remembers where one was made", async () => {
    open({
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [hosted] } }),
      "POST /api/v1/artifacts/t_1/copies": () => ({ body: sent() }),
    });
    const create = await screen.findByRole("button", { name: "Publish on Cadenza Hosted" });
    await waitFor(() => expect(document.activeElement).toBe(create));
    expect(create.className).toContain("pri");
    expect(screen.queryByText("Last used")).toBeNull();
    fireEvent.click(create);
    await waitFor(() => expect(shareDestPref.get()).toBe("cadenza.mutex.solutions"));
    shareDestPref.set("");
  });

  it("starts on the place used last on this browser, and says so", async () => {
    shareDestPref.set("private");
    open({ "GET /api/v1/share-hosts": () => ({ body: { hosts: [hosted] } }) });
    const create = await screen.findByRole("button", { name: "Publish on Cadenza Hosted" });
    const card = screen.getByText("Link on Home").closest("li") as HTMLElement;
    expect(within(card).getByText("Last used")).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(within(card).getByRole("button", { name: "Copy" })));
    expect(create.className).not.toContain("pri");
    shareDestPref.set("");
  });

  it("remembers the private link once it is copied", async () => {
    open({});
    fireEvent.click(await screen.findByRole("button", { name: "Copy" }));
    await waitFor(() => expect(shareDestPref.get()).toBe("private"));
    shareDestPref.set("");
  });

  it("still shows the private link when the destinations can't be read", async () => {
    open({ "GET /api/v1/share-hosts": () => ({ status: 500, body: { error: { kind: "internal", message: "It broke" } } }) });
    const alert = await screen.findByRole("alert");
    // The error stands where Loading… was, over the same private link: nothing turns into the older sheet.
    expect(alert.nextElementSibling?.textContent).toContain("Link for people with access");
    expect(screen.getByRole("button", { name: "Copy: Link for people with access" })).toBeTruthy();
    expect(screen.queryByText("Loading…")).toBeNull();
    expect(screen.queryByRole("heading", { name: "Links" })).toBeNull();
  });
});
