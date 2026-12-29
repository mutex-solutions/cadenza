import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { AccessRequestCard } from "../artifact/cards/AccessRequestCard.tsx";
import { AgentPublishNotice } from "./AgentPublishNotice.tsx";
import { AlsoLinks } from "./AlsoLinks.tsx";
import { host, sent } from "./fixtures.ts";
import { SourcesSection } from "./SourcesSection.tsx";

const place = { id: "h1", name: "Mutex", url: "https://mutex.test", agents_may_publish: true };
const LINE = /can also publish/;
const ONE_REQUEST = "It can also publish pages anyone can open.";

function server(state: { on?: boolean; notice?: boolean } = {}, more: Routes = {}): Routes {
  return {
    "GET /api/v1/version": () => ({ body: { features: ["agent-publishing"] } }),
    "GET /api/v1/agent-publishing": () => ({ body: { on: true, notice: true, hosts: [place], ...state } }),
    ...more,
  };
}

describe("the notice after the update", () => {
  it("turns publishing off for a place, and OK hides it for good", async () => {
    const { services, f } = makeServices(
      server({}, { "POST /api/v1/share-hosts/h1": () => ({ body: host() }), "POST /api/v1/agent-publishing/seen": () => ({}) }),
    );
    renderWith(<AgentPublishNotice />, services);
    expect(await screen.findByRole("heading", { name: "Agents can now publish" })).toBeTruthy();
    const sw = screen.getByRole("switch", { name: "Agents can publish to Mutex" });
    expect(sw.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(sw);
    await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("false"));
    expect(f.of("POST", "/api/v1/share-hosts/h1")[0]?.body).toEqual({ agents_may_publish: false });
    fireEvent.click(screen.getByRole("button", { name: "OK" }));
    await waitFor(() => expect(screen.queryByRole("heading")).toBeNull());
    expect(f.of("POST", "/api/v1/agent-publishing/seen")).toHaveLength(1);
  });

  it("lets nothing else be pressed while a switch saves, and stays with the error if that fails", async () => {
    let fail: () => void = () => undefined;
    const { services, f } = makeServices(
      server(
        {},
        {
          "POST /api/v1/share-hosts/h1": () => new Promise((resolve) => (fail = () => resolve({ status: 500, body: {} }))),
          "POST /api/v1/agent-publishing/seen": () => ({}),
        },
      ),
    );
    renderWith(<AgentPublishNotice />, services);
    const sw = await screen.findByRole("switch");
    const ok = screen.getByRole<HTMLButtonElement>("button", { name: "OK" });
    fireEvent.click(sw);
    await waitFor(() => expect(f.of("POST", "/api/v1/share-hosts/h1")).toHaveLength(1));
    expect(ok.disabled).toBe(true);
    fireEvent.click(ok);
    fail();
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(sw.getAttribute("aria-checked")).toBe("true");
    expect(ok.disabled).toBe(false);
    expect(f.of("POST", "/api/v1/agent-publishing/seen")).toHaveLength(0);
  });

  it("stays when OK didn't reach the server", async () => {
    const { services } = makeServices(server());
    renderWith(<AgentPublishNotice />, services);
    fireEvent.click(await screen.findByRole("button", { name: "OK" }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByRole("heading")).toBeTruthy();
  });

  it("isn't shown once seen, nor for an older server", async () => {
    const seen = makeServices(server({ notice: false }));
    const a = renderWith(<AgentPublishNotice />, seen.services);
    await waitFor(() => expect(seen.f.of("GET", "/api/v1/agent-publishing")).toHaveLength(1));
    expect(a.container.textContent).toBe("");
    const old = makeServices({ "GET /api/v1/version": () => ({ body: {} }) });
    const b = renderWith(<AgentPublishNotice />, old.services);
    await waitFor(() => expect(old.f.of("GET", "/api/v1/version")).toHaveLength(1));
    expect(b.container.textContent).toBe("");
    expect(old.f.of("GET", "/api/v1/agent-publishing")).toHaveLength(0);
  });
});

describe("the line beside Allow", () => {
  const req = { id: "ar1", artifact_id: "t_1", session_id: "s1", machine_id: "m1", status: "open", created_at: 0, expires_at: 0 } as never;
  const names = { machines: [{ id: "m1", name: "laptop" }], sessions: [] } as never;
  const card = <AccessRequestCard req={req} names={names} notify={{ done: () => undefined, changed: () => undefined } as never} />;

  it("says reading includes publishing", async () => {
    renderWith(card, makeServices(server()).services);
    expect(await screen.findByText(ONE_REQUEST)).toBeTruthy();
  });

  it("isn't there when agents may publish nowhere", async () => {
    const { services, f } = makeServices(server({ on: false }));
    renderWith(card, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/agent-publishing")).toHaveLength(1));
    expect(screen.queryByText(LINE)).toBeNull();
  });

  it("is there from the start the next time, so the buttons don't move", async () => {
    const { services } = makeServices(server());
    const first = renderWith(<AlsoLinks about="artifact" className="x" />, services);
    await screen.findByText(LINE);
    first.unmount();
    renderWith(<AlsoLinks about="many" className="x" />, services);
    expect(screen.getByText("Agents that can read something can also publish it.")).toBeTruthy();
    await waitFor(() => expect(screen.getByText(LINE)).toBeTruthy());
  });
});

describe("Settings → Sharing", () => {
  const settings: Routes = { "GET /api/v1/share-hosts": () => ({ body: { hosts: [host()] } }) };

  it("lists the links agents made and removes one after asking", async () => {
    let copies = [sent({ sent_by: "codex", machine_id: "m1", version: 7 })];
    const { services, f } = makeServices(
      server(
        {},
        {
          ...settings,
          "GET /api/v1/agent-links": () => ({ body: { copies } }),
          "GET /api/v1/machines": () => ({ body: { machines: [{ id: "m1", name: "laptop" }] } }),
          "DELETE /api/v1/copies/sc1": () => {
            copies = [];
            return {};
          },
        },
      ),
    );
    renderWith(<SourcesSection name="Home" publicMode={false} />, services);
    expect(await screen.findByText("Codex · laptop · version 7")).toBeTruthy();
    expect(screen.getByText(/anything they can open online/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Unpublish Plan" }));
    expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Unpublish" }));
    expect(await screen.findByText("No agent has published anything.")).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(1);
  });

  it("opens a link an agent made only when it is a web address", async () => {
    const copies = [sent({ sent_by: "codex", link: "tel:123" }), sent({ id: "sc2", sent_by: "codex", link: "https://mutex.test/p/y" })];
    const { services } = makeServices(server({}, { ...settings, "GET /api/v1/agent-links": () => ({ body: { copies } }) }));
    renderWith(<SourcesSection name="Home" publicMode={false} />, services);
    expect((await screen.findByText("tel:123")).getAttribute("href")).toBeNull();
    expect(screen.getByText("https://mutex.test/p/y").getAttribute("href")).toBe("https://mutex.test/p/y");
  });

  it("drops a link removed under its place from the list too", async () => {
    let copies = [sent({ sent_by: "codex" })];
    const { services } = makeServices(
      server(
        {},
        {
          "GET /api/v1/share-hosts": () => ({ body: { hosts: [host({ copies })] } }),
          "GET /api/v1/agent-links": () => ({ body: { copies } }),
          "GET /api/v1/machines": () => ({ body: { machines: [] } }),
          "DELETE /api/v1/copies/sc1": () => {
            copies = [];
            return {};
          },
        },
      ),
    );
    renderWith(<SourcesSection name="Home" publicMode={false} />, services);
    await screen.findByRole("button", { name: "Unpublish Plan" });
    fireEvent.click(screen.getByText("Copies on Mutex"));
    fireEvent.click(screen.getByRole("button", { name: "Unpublish: Plan" }));
    fireEvent.click(screen.getByRole("button", { name: "Unpublish" }));
    expect(await screen.findByText("No agent has published anything.")).toBeTruthy();
  });

  it("takes the line beside Allow away when the last switch goes off", async () => {
    let on = true;
    const { services } = makeServices({
      ...server(),
      "GET /api/v1/agent-publishing": () => ({ body: { on, notice: false, hosts: [place] } }),
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [host({ agents_may_publish: on })] } }),
      "GET /api/v1/agent-links": () => ({ body: { copies: [] } }),
      "GET /api/v1/machines": () => ({ body: { machines: [] } }),
      "POST /api/v1/share-hosts/h1": () => {
        on = false;
        return { body: host() };
      },
    });
    renderWith(
      <>
        <AlsoLinks about="many" className="x" />
        <SourcesSection name="Home" publicMode={false} />
      </>,
      services,
    );
    await screen.findByText(LINE);
    fireEvent.click(await screen.findByRole("switch", { name: "Agents can publish to Mutex" }));
    await waitFor(() => expect(screen.queryByText(LINE)).toBeNull());
  });

  it("keeps the old words and no list on an older server", async () => {
    const { services } = makeServices(settings);
    renderWith(<SourcesSection name="Home" publicMode={false} />, services);
    expect(await screen.findByText(/Agents can publish what they made/)).toBeTruthy();
    expect(screen.queryByText("Pages agents published")).toBeNull();
  });
});
