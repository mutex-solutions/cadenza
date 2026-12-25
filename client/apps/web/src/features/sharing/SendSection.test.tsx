import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { SendSection } from "./SendSection.tsx";

const here = { name: "Home", url: "http://c.test" };
const route = { "POST /api/v1/artifacts/t_1/send": () => ({ body: sent({ audience: "person" }) }) };

describe("SendSection", () => {
  it.each(["hello world", "a@", "@bad!"])("shows a local error for %s without sending", (value) => {
    const { services, f } = makeServices(route);
    renderWith(<SendSection id="t_1" here={here} hosts={[]} copies={[]} onDone={vi.fn()} />, services);
    fireEvent.change(screen.getByLabelText("Email or @handle"), { target: { value } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(f.of("POST", "/api/v1/artifacts/t_1/send")).toHaveLength(0);
    expect(screen.getByRole("alert").textContent).toMatch(/@handle/);
  });

  it("brings its refusal into view at every press, and forgets the server's once the address changes", async () => {
    const scroll = vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(() => {});
    try {
      const { services } = makeServices({
        "POST /api/v1/artifacts/t_1/send": () => ({
          status: 404,
          body: { error: { kind: "not_found", message: "nobody is called @bao" } },
        }),
      });
      renderWith(
        <div role="dialog" aria-label="Share">
          <SendSection id="t_1" here={here} hosts={[]} copies={[]} onDone={vi.fn()} />
        </div>,
        services,
      );
      const type = (value: string) => fireEvent.change(screen.getByLabelText("Email or @handle"), { target: { value } });
      const press = () => fireEvent.click(screen.getByRole("button", { name: "Send" }));
      type("@bao");
      press();
      expect((await screen.findByRole("alert")).textContent).toBe("Nobody is called @bao.");
      // The server's answer shows first; the effect that brings it into view runs a moment later.
      await waitFor(() => expect(scroll).toHaveBeenCalledTimes(1));
      type("@!");
      expect(screen.queryByRole("alert")).toBeNull();
      press();
      expect(screen.getByRole("alert").textContent).toMatch(/^Enter an @handle/);
      expect(scroll).toHaveBeenCalledTimes(2);
      press();
      expect(scroll).toHaveBeenCalledTimes(3);
    } finally {
      scroll.mockRestore();
    }
  });

  it("sends to a handle from this source, with no Via when there is one place", async () => {
    const { services, f } = makeServices(route);
    const done = vi.fn();
    renderWith(<SendSection id="t_1" here={here} hosts={[]} copies={[]} onDone={done} />, services);
    expect(screen.getByRole("heading", { name: "Send to a person" })).toBeTruthy();
    expect(screen.queryByLabelText("Via")).toBeNull();
    fireEvent.change(screen.getByLabelText("Email or @handle"), { target: { value: " @bao " } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({ to: "@bao" });
  });
  it("names each place to send through when there is more than one, and sends the version chosen", async () => {
    const { services, f } = makeServices(route);
    const hosts = [host({ name: "This server", url: "https://cadenza.mutex.solutions" })];
    renderWith(<SendSection id="t_1" here={here} hosts={hosts} copies={[]} version={2} onDone={() => {}} />, services);
    const via = screen.getByLabelText("Via") as HTMLSelectElement;
    expect([...via.options].map((o) => o.text)).toEqual(["Home", "Cadenza Hosted"]);
    fireEvent.change(via, { target: { value: "h1" } });
    fireEvent.change(screen.getByLabelText("Email or @handle"), { target: { value: "@bao" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({ to: "@bao", host_id: "h1", version: 2 }));
  });
  it("starts on the connected source when this one is Local", async () => {
    const { services, f } = makeServices(route);
    const hosts = [host({ name: "Team", url: "https://team.test" })];
    renderWith(<SendSection id="t_1" here={{ ...here, mode: "local" }} hosts={hosts} copies={[]} onDone={() => {}} />, services);
    expect([...(screen.getByLabelText("Via") as HTMLSelectElement).options].map((o) => o.text)).toEqual(["Team"]);
    fireEvent.change(screen.getByLabelText("Email or @handle"), { target: { value: "@bao" } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toEqual({ to: "@bao", host_id: "h1" }));
  });
  it("lists the copies people have, a request never shown as declined", () => {
    const { services } = makeServices({});
    const copies = [
      sent(),
      sent({ id: "sc2", audience: "person", to: "@bao", state: "declined", link: undefined, host_id: undefined, host: undefined }),
      sent({ id: "sc3", audience: "person", to: "bob@acme.dev", state: "pending", link: undefined, host_id: undefined, host: undefined }),
    ];
    renderWith(<SendSection id="t_1" here={here} hosts={[]} copies={copies} onDone={() => {}} />, services);
    expect(screen.getByText("@bao")).toBeTruthy();
    expect(screen.getByText("Sent · version 1")).toBeTruthy();
    expect(screen.getByText("Sent as a request · version 1")).toBeTruthy();
    expect(screen.queryByText(/declined/i)).toBeNull();
    expect(screen.getAllByRole("switch")).toHaveLength(2);
    expect(screen.getByRole("switch", { name: "Keep the copy sent to @bao up to date" })).toBeTruthy();
  });
});
